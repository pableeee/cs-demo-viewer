package demo

import (
	"archive/tar"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"

	"github.com/parquet-go/parquet-go"
)

// ── Local structs matching the .csraw2.tar archive ───────────────────────────
// A .csraw2.tar holds header.json plus one parquet file per stream (spec:
// go-cs-metrics/docs/csraw-v2-spec.md). Only the columns the viewer needs are
// declared; a column the file does not have reads as zero.

const csraw2Version = 2

type raw2Header struct {
	Version     int               `json:"csraw_version"`
	Map         string            `json:"map"`
	Players     []raw2Player      `json:"players"`
	Rounds      []raw2Round       `json:"rounds"`
	WeaponTable map[string]string `json:"weapon_table"`
}

type raw2Player struct {
	Slot    int    `json:"slot"`
	SteamID string `json:"steam_id"`
	Name    string `json:"name"`
}

type raw2Round struct {
	N             int    `json:"n"`
	FreezeEndTick int    `json:"freeze_end_tick"`
	BombPlantTick int    `json:"bomb_plant_tick"`
	EndTick       int    `json:"end_tick"`
	Winner        string `json:"winner"`
	CTScoreAfter  int    `json:"ct_score_after"`
	TScoreAfter   int    `json:"t_score_after"`
}

type raw2Kill struct {
	Tick            int32 `parquet:"tick"`
	Round           int16 `parquet:"round"`
	KillerSlot      int8  `parquet:"killer_slot"` // -1 = world
	VictimSlot      uint8 `parquet:"victim_slot"`
	AssisterSlot    int8  `parquet:"assister_slot"` // -1 = none
	WeaponID        uint8 `parquet:"weapon_id"`
	IsHeadshot      bool  `parquet:"is_headshot"`
	IsWallbang      bool  `parquet:"is_wallbang"`
	IsNoScope       bool  `parquet:"is_no_scope"`
	IsThroughSmoke  bool  `parquet:"is_through_smoke"`
	IsAttackerBlind bool  `parquet:"is_attacker_blind"`
	FlashAssist     bool  `parquet:"flash_assist"`
	KillerPosX      int16 `parquet:"killer_pos_x"`
	KillerPosY      int16 `parquet:"killer_pos_y"`
	VictimPosX      int16 `parquet:"victim_pos_x"`
	VictimPosY      int16 `parquet:"victim_pos_y"`
}

type raw2Damage struct {
	Tick         int32  `parquet:"tick"`
	Round        int16  `parquet:"round"`
	AttackerSlot int8   `parquet:"attacker_slot"` // -1 = world
	VictimSlot   uint8  `parquet:"victim_slot"`
	HealthDamage uint16 `parquet:"health_damage"`
}

type raw2Fire struct {
	Tick        int32 `parquet:"tick"`
	Round       int16 `parquet:"round"`
	ShooterSlot uint8 `parquet:"shooter_slot"`
}

type raw2Flash struct {
	Tick            int32  `parquet:"tick"`
	Round           int16  `parquet:"round"`
	AttackerSlot    uint8  `parquet:"attacker_slot"`
	VictimSlot      uint8  `parquet:"victim_slot"`
	FlashDurationMS uint16 `parquet:"flash_duration_ms"`
}

type raw2Throw struct {
	Tick         int32  `parquet:"tick"`
	Round        int16  `parquet:"round"`
	ThrowerSlot  uint8  `parquet:"thrower_slot"`
	GrenadeType  uint8  `parquet:"grenade_type"`
	ProjectileID uint32 `parquet:"projectile_id"`
}

type raw2Detonation struct {
	Tick         int32  `parquet:"tick"`
	Round        int16  `parquet:"round"`
	ProjectileID uint32 `parquet:"projectile_id"` // 0 for fires
	GrenadeType  uint8  `parquet:"grenade_type"`
	PosX         int16  `parquet:"pos_x"`
	PosY         int16  `parquet:"pos_y"`
}

type raw2Bomb struct {
	Tick   int32 `parquet:"tick"`
	Round  int16 `parquet:"round"`
	Action uint8 `parquet:"action"` // 1 plant begin … 5 explode
	PosX   int16 `parquet:"pos_x"`
	PosY   int16 `parquet:"pos_y"`
	Site   uint8 `parquet:"site"` // 0 = A, 1 = B, 255 = none
}

type raw2Pickup struct {
	Tick       int32 `parquet:"tick"`
	Round      int16 `parquet:"round"`
	PlayerSlot uint8 `parquet:"player_slot"`
	ItemID     uint8 `parquet:"item_id"`
}

type raw2Sample struct {
	Tick           int32  `parquet:"tick"`
	Round          int16  `parquet:"round"`
	PlayerSlot     uint8  `parquet:"player_slot"`
	Team           uint8  `parquet:"team"` // 1 = T, 2 = CT
	PosX           int16  `parquet:"pos_x"`
	PosY           int16  `parquet:"pos_y"`
	PosZ           int16  `parquet:"pos_z"`
	YawDeg         int16  `parquet:"yaw_deg"` // 1/100 degree
	HP             uint8  `parquet:"hp"`
	Armor          uint8  `parquet:"armor"`
	Flags          uint16 `parquet:"flags"`
	ActiveWeaponID uint8  `parquet:"active_weapon_id"`
	Money          uint16 `parquet:"money"`
}

type raw2Projectile struct {
	Tick         int32  `parquet:"tick"`
	ProjectileID uint32 `parquet:"projectile_id"`
	Kind         uint8  `parquet:"kind"` // 0 = grenade, 1 = bomb
	PosX         int16  `parquet:"pos_x"`
	PosY         int16  `parquet:"pos_y"`
}

type raw2Item struct {
	Tick       int32 `parquet:"tick"`
	Round      int16 `parquet:"round"`
	PlayerSlot uint8 `parquet:"player_slot"`
	Reason     uint8 `parquet:"reason"` // 1 = freeze end, 2 = buy time end
	WeaponID   uint8 `parquet:"weapon_id"`
	Count      uint8 `parquet:"count"`
}

// raw2Match is the decoded content of one archive.
type raw2Match struct {
	header      raw2Header
	kills       []raw2Kill
	damages     []raw2Damage
	fires       []raw2Fire
	flashes     []raw2Flash
	throws      []raw2Throw
	detonations []raw2Detonation
	bombs       []raw2Bomb
	pickups     []raw2Pickup
	samples     []raw2Sample
	projectiles []raw2Projectile
	items       []raw2Item // absent before schema 2.5.0
}

const (
	raw2FlagHelmet  = 1 << 2
	raw2FlagCarrier = 1 << 9 // always 0 before schema 2.5.0
)

// ── LoadCSRaw2 ───────────────────────────────────────────────────────────────

// LoadCSRaw2 reads a .csraw2.tar archive and returns a DemoData ready for rendering.
func LoadCSRaw2(path string) (*DemoData, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	m, err := readRaw2(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return raw2ToDemoData(m), nil
}

func readRaw2(r io.Reader) (*raw2Match, error) {
	files := map[string][]byte{}
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("tar: %w", err)
		}
		if files[h.Name], err = io.ReadAll(tr); err != nil {
			return nil, fmt.Errorf("tar %s: %w", h.Name, err)
		}
	}
	m := &raw2Match{}
	if files["header.json"] == nil {
		return nil, errors.New("missing header.json")
	}
	if err := json.Unmarshal(files["header.json"], &m.header); err != nil {
		return nil, fmt.Errorf("header.json: %w", err)
	}
	if m.header.Version != csraw2Version {
		return nil, fmt.Errorf("unsupported csraw version %d (expected %d)", m.header.Version, csraw2Version)
	}
	var err error
	read := func(e error) {
		if err == nil {
			err = e
		}
	}
	read(readParquet(files, "kills", &m.kills))
	read(readParquet(files, "damages", &m.damages))
	read(readParquet(files, "weapon_fires", &m.fires))
	read(readParquet(files, "flashes", &m.flashes))
	read(readParquet(files, "grenade_throws", &m.throws))
	read(readParquet(files, "grenade_detonations", &m.detonations))
	read(readParquet(files, "bomb_actions", &m.bombs))
	read(readParquet(files, "item_pickups", &m.pickups))
	read(readParquet(files, "player_samples", &m.samples))
	read(readParquet(files, "projectile_samples", &m.projectiles))
	read(readParquet(files, "inventory", &m.items))
	return m, err
}

// readParquet decodes <name>.parquet into out. A missing file leaves out empty.
func readParquet[T any](files map[string][]byte, name string, out *[]T) (err error) {
	// The library panics on a damaged file.
	defer func() {
		if e := recover(); e != nil {
			err = fmt.Errorf("%s.parquet: %v", name, e)
		}
	}()
	data := files[name+".parquet"]
	if len(data) == 0 {
		return nil
	}
	pr := parquet.NewGenericReader[T](bytes.NewReader(data))
	defer pr.Close()
	rows := make([]T, pr.NumRows())
	n := 0
	for n < len(rows) {
		k, err := pr.Read(rows[n:])
		n += k
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("%s.parquet: %w", name, err)
		}
	}
	*out = rows[:n]
	return nil
}

// ── Conversion ───────────────────────────────────────────────────────────────

// raw2ToDemoData converts an archive to the viewer's DemoData. It goes through the
// unified match, whose conversion does the filtering and clean-up, and adds what
// that format does not carry: void rounds, wallbangs and damage.
func raw2ToDemoData(m *raw2Match) *DemoData {
	u := &csdemMatch{MapName: m.header.Map}

	idx := map[int]int{} // slot → player index
	for i, p := range m.header.Players {
		idx[p.Slot] = i
		u.Players = append(u.Players, csdemPlayer{SteamID: p.SteamID, Name: p.Name})
	}
	pi := func(slot int) int {
		if i, ok := idx[slot]; ok {
			return i
		}
		return -1
	}
	id := func(slot int) string {
		if i, ok := idx[slot]; ok {
			return u.Players[i].SteamID
		}
		return ""
	}
	weapon := func(wid uint8) string { return m.header.WeaponTable[strconv.Itoa(int(wid))] }

	rounds := map[int]raw2Round{}
	for i, r := range m.header.Rounds {
		rounds[r.N] = r
		w := map[string]int{"T": 2, "CT": 3}[r.Winner]
		// A later round that ends with no more rounds on the scoreboard than this one
		// replaces it (backup restored, match restarted), as in Parse.
		void := false
		for _, l := range m.header.Rounds[i+1:] {
			played := l.CTScoreAfter + l.TScoreAfter
			void = void || (played > 0 && (l.Winner == "T" || l.Winner == "CT") &&
				r.CTScoreAfter+r.TScoreAfter >= played)
		}
		u.Rounds = append(u.Rounds, csdemRound{Number: r.N, FreezeEndTick: r.FreezeEndTick, Winner: w, Void: void})
	}
	// Events after the end of their round are left out, as in Parse.
	live := func(round int16, tick int32) bool {
		r, ok := rounds[int(round)]
		return ok && int(tick) <= r.EndTick
	}

	for _, k := range m.kills {
		if !live(k.Round, k.Tick) {
			continue
		}
		u.Kills = append(u.Kills, csdemKill{
			Tick: int(k.Tick), Round: int(k.Round),
			Killer: id(int(k.KillerSlot)), Victim: id(int(k.VictimSlot)), Assister: id(int(k.AssisterSlot)),
			Weapon: weapon(k.WeaponID), HS: k.IsHeadshot, FA: k.FlashAssist, NS: k.IsNoScope,
			TS: k.IsThroughSmoke, AB: k.IsAttackerBlind, WB: k.IsWallbang,
			KX: int(k.KillerPosX), KY: int(k.KillerPosY), VX: int(k.VictimPosX), VY: int(k.VictimPosY),
		})
	}
	for _, f := range m.flashes {
		if live(f.Round, f.Tick) {
			u.Flashes = append(u.Flashes, csdemFlash{
				Tick: int(f.Tick), Round: int(f.Round),
				Attacker: id(int(f.AttackerSlot)), Victim: id(int(f.VictimSlot)),
				DurationNS: int64(f.FlashDurationMS) * 1e6,
			})
		}
	}
	lastShot := map[int]int32{}
	for _, s := range m.fires {
		i := pi(int(s.ShooterSlot))
		last, seen := lastShot[i]
		if i < 0 || !live(s.Round, s.Tick) || (seen && s.Tick >= last && s.Tick-last < SampleTicks) {
			continue
		}
		lastShot[i] = s.Tick
		u.Shots = append(u.Shots, csdemShot{Tick: int(s.Tick), Round: int(s.Round), Idx: i})
	}

	team := raw2Teams(m)
	raw2Frames(m, u, rounds, pi, weapon)
	raw2Grenades(m, u, live, team, pi)
	raw2Bombs(m, u, live)

	d := csdemToDemoData(u)
	ri := map[int]int{}
	for i, r := range d.Rounds {
		ri[r.Num] = i
	}
	for _, h := range m.damages {
		i, ok := ri[int(h.Round)]
		a := pi(int(h.AttackerSlot))
		if !ok || a < 0 || !live(h.Round, h.Tick) ||
			team[roundSlot{h.Round, uint8(h.AttackerSlot)}] == team[roundSlot{h.Round, h.VictimSlot}] {
			continue
		}
		d.Stats[a].DMG += int(h.HealthDamage)
		d.Rounds[i].Dmg = append(d.Rounds[i].Dmg, [2]int{a, int(h.HealthDamage)})
	}
	return d
}

type roundSlot struct {
	round int16
	slot  uint8
}

// raw2Teams returns the side of each player in each round (1 = T, 2 = CT).
func raw2Teams(m *raw2Match) map[roundSlot]uint8 {
	out := map[roundSlot]uint8{}
	for _, s := range m.samples {
		if s.Team == 1 || s.Team == 2 {
			out[roundSlot{s.Round, s.PlayerSlot}] = s.Team
		}
	}
	return out
}

// raw2Frames builds the position frames and, from who holds the bomb in them, its
// drops and pickups. The archive has no rows for dead players; they keep the last
// position they were seen at.
func raw2Frames(m *raw2Match, u *csdemMatch, rounds map[int]raw2Round, pi func(int) int, weapon func(uint8) string) {
	byRound := map[int][]raw2Sample{}
	for _, s := range m.samples {
		if s.Team == 1 || s.Team == 2 {
			byRound[int(s.Round)] = append(byRound[int(s.Round)], s)
		}
	}
	deaths := map[roundSlot]int32{}
	for _, k := range m.kills {
		// A player can die before the freeze time ends and still play the round.
		if int(k.Tick) >= rounds[int(k.Round)].FreezeEndTick {
			if _, ok := deaths[roundSlot{k.Round, k.VictimSlot}]; !ok {
				deaths[roundSlot{k.Round, k.VictimSlot}] = k.Tick
			}
		}
	}
	util := newRaw2Utility(m, weapon)
	flagged := false // the samples say who carries the bomb
	for _, s := range m.samples {
		if s.Flags&raw2FlagCarrier != 0 {
			flagged = true
			break
		}
	}
	bombPickups := map[int][]raw2Pickup{}
	for _, p := range m.pickups {
		if weapon(p.ItemID) == "C4" {
			bombPickups[int(p.Round)] = append(bombPickups[int(p.Round)], p)
		}
	}

	for _, hr := range m.header.Rounds {
		r := rounds[hr.N]
		ss := byRound[r.N]
		if r.FreezeEndTick <= 0 || len(ss) == 0 {
			continue
		}
		sort.SliceStable(ss, func(i, j int) bool { return ss[i].Tick < ss[j].Tick })
		var slots []uint8
		cur := map[uint8]raw2Sample{}
		for _, s := range ss {
			if _, ok := cur[s.PlayerSlot]; !ok {
				cur[s.PlayerSlot] = s
				slots = append(slots, s.PlayerSlot)
			}
		}
		sort.Slice(slots, func(i, j int) bool { return slots[i] < slots[j] })
		dead := func(slot uint8, tick int) bool {
			t, ok := deaths[roundSlot{int16(r.N), slot}]
			return cur[slot].HP == 0 || (ok && int(t) <= tick)
		}

		next, nextC4, carrier, holder := 0, 0, -1, -1
		planted := false
		frame := func(tick int) {
			for next < len(ss) && int(ss[next].Tick) <= tick {
				cur[ss[next].PlayerSlot] = ss[next]
				next++
			}
			for c4 := bombPickups[r.N]; nextC4 < len(c4) && int(c4[nextC4].Tick) <= tick; nextC4++ {
				carrier = int(c4[nextC4].PlayerSlot)
			}
			planted = planted || (r.BombPlantTick > 0 && tick >= r.BombPlantTick)
			f := csdemFrame{Tick: tick, Round: r.N}
			now := -1
			for _, slot := range slots {
				s, gone := cur[slot], dead(slot, tick)
				st := csdemPlayerState{
					Idx: pi(int(slot)), HP: int(s.HP),
					X: int(s.PosX), Y: int(s.PosY), Z: int(s.PosZ),
					Yaw: iround(float64(s.YawDeg) / 100), Money: int(s.Money),
				}
				if st.Yaw < 0 {
					st.Yaw += 360
				}
				if st.Idx < 0 {
					continue
				}
				if s.Team == 1 {
					st.Flags = 2
				}
				if gone {
					st.Flags |= 1
					st.HP = 0
				} else {
					st.Weapon = weapon(s.ActiveWeaponID)
					st.Utility = util.at(roundSlot{int16(r.N), slot}, tick)
					if s.Armor > 0 {
						st.Flags |= 8
						if s.Flags&raw2FlagHelmet != 0 {
							st.Flags |= 16
						}
					}
					has := s.Flags&raw2FlagCarrier != 0
					if !flagged {
						has = int(slot) == carrier
					}
					if has && !planted {
						st.Flags |= 4
						now = int(slot)
					}
				}
				f.States = append(f.States, st)
			}
			if !planted && now != holder {
				if holder >= 0 {
					p := cur[uint8(holder)]
					u.Bombs = append(u.Bombs, csdemBomb{Tick: tick, Round: r.N, Action: 5, X: int(p.PosX), Y: int(p.PosY)})
				}
				if now >= 0 {
					p := cur[uint8(now)]
					u.Bombs = append(u.Bombs, csdemBomb{Tick: tick, Round: r.N, Action: 6, X: int(p.PosX), Y: int(p.PosY)})
				}
				holder = now
			}
			u.Frames = append(u.Frames, f)
		}
		last := 0
		for t := (r.FreezeEndTick + SampleTicks - 1) / SampleTicks * SampleTicks; t < r.EndTick; t += SampleTicks {
			frame(t)
			last = t
		}
		if last > 0 {
			frame(r.EndTick) // the last kill shows on the closing frame
		}
	}
}

// raw2Utility answers which grenades a player holds at a tick. Archives from
// schema 2.5.0 on have inventory snapshots; between them, and in older archives
// throughout, the count follows the pickups (purchases included) and the throws.
// A grenade dropped for a teammate is not recorded and stays with the first owner
// until the next snapshot.
type raw2Utility struct {
	steps map[roundSlot][]raw2UtilStep
}

type raw2UtilStep struct {
	tick int
	bits int
}

var raw2NadeKind = map[string]int{ // weapon name → index in the counts below
	"Smoke Grenade": 0, "HE Grenade": 1, "Flashbang": 2,
	"Molotov": 3, "Incendiary Grenade": 3, "Decoy Grenade": 4,
}

func newRaw2Utility(m *raw2Match, weapon func(uint8) string) *raw2Utility {
	type event struct {
		tick, order int // order within a tick: pickup, throw, snapshot
		kind, n     int
		snap        []raw2Item
	}
	evs := map[roundSlot][]event{}
	for _, p := range m.pickups {
		if k, ok := raw2NadeKind[weapon(p.ItemID)]; ok {
			key := roundSlot{p.Round, p.PlayerSlot}
			evs[key] = append(evs[key], event{tick: int(p.Tick), kind: k, n: 1})
		}
	}
	throwKind := map[uint8]int{1: 0, 2: 2, 3: 1, 4: 3, 5: 4}
	for _, t := range m.throws {
		if k, ok := throwKind[t.GrenadeType]; ok {
			key := roundSlot{t.Round, t.ThrowerSlot}
			evs[key] = append(evs[key], event{tick: int(t.Tick), order: 1, kind: k, n: -1})
		}
	}
	type snapKey struct {
		roundSlot
		tick int32
	}
	snaps := map[snapKey][]raw2Item{}
	for _, it := range m.items {
		if it.Reason == 1 || it.Reason == 2 {
			k := snapKey{roundSlot{it.Round, it.PlayerSlot}, it.Tick}
			snaps[k] = append(snaps[k], it)
		}
	}
	for k, items := range snaps {
		evs[k.roundSlot] = append(evs[k.roundSlot], event{tick: int(k.tick), order: 2, snap: items})
	}

	team := raw2Teams(m)
	died := map[roundSlot]bool{}
	for _, k := range m.kills {
		died[roundSlot{k.Round, k.VictimSlot}] = true
	}
	u := &raw2Utility{steps: map[roundSlot][]raw2UtilStep{}}
	for _, p := range m.header.Players {
		var have [5]int
		prev := roundSlot{-1, uint8(p.Slot)}
		for _, r := range m.header.Rounds {
			key := roundSlot{int16(r.N), uint8(p.Slot)}
			// Nothing is kept after a death or when the teams swap sides.
			if died[prev] || team[prev] != team[key] {
				have = [5]int{}
			}
			prev = key
			es := evs[key]
			sort.SliceStable(es, func(i, j int) bool {
				return es[i].tick < es[j].tick || (es[i].tick == es[j].tick && es[i].order < es[j].order)
			})
			steps := []raw2UtilStep{{0, raw2UtilBits(have)}}
			for _, e := range es {
				if e.snap != nil {
					have = [5]int{}
					for _, it := range e.snap {
						if k, ok := raw2NadeKind[weapon(it.WeaponID)]; ok {
							have[k] += max(1, int(it.Count))
						}
					}
				} else {
					have[e.kind] = max(0, have[e.kind]+e.n)
				}
				steps = append(steps, raw2UtilStep{e.tick, raw2UtilBits(have)})
			}
			u.steps[key] = steps
		}
	}
	return u
}

// raw2UtilBits packs grenade counts the way PlayerState.Utility expects them.
func raw2UtilBits(n [5]int) int {
	return min(n[0], 1) | min(n[1], 1)<<1 | min(n[2], 2)<<2 | min(n[3], 1)<<4 | min(n[4], 1)<<5
}

func (u *raw2Utility) at(k roundSlot, tick int) int {
	st := u.steps[k]
	i := sort.Search(len(st), func(i int) bool { return st[i].tick > tick }) - 1
	if i < 0 {
		return 0
	}
	return st[i].bits
}

// raw2Grenades fills the grenade effects and throw arcs. Fires carry no projectile
// id in the detonation stream, so each is tied to the molotov in flight that ended
// closest to it.
func raw2Grenades(m *raw2Match, u *csdemMatch, live func(int16, int32) bool, team map[roundSlot]uint8, pi func(int) int) {
	path := map[uint32][]raw2Projectile{}
	for _, p := range m.projectiles {
		if p.Kind == 0 {
			path[p.ProjectileID] = append(path[p.ProjectileID], p)
		}
	}
	throws := map[uint32]raw2Throw{}
	for _, t := range m.throws {
		throws[t.ProjectileID] = t
	}

	ended := map[uint32]raw2Detonation{} // projectile → its first detonation
	for _, g := range m.detonations {
		pid := g.ProjectileID
		if g.GrenadeType == 4 && pid == 0 {
			const maxTicks = 32
			bestD := molotovTrailDist*molotovTrailDist + 1
			for _, t := range m.throws {
				ps := path[t.ProjectileID]
				if _, used := ended[t.ProjectileID]; used || t.GrenadeType != 4 || t.Round != g.Round || len(ps) == 0 {
					continue
				}
				last := ps[len(ps)-1]
				dx, dy := int(last.PosX)-int(g.PosX), int(last.PosY)-int(g.PosY)
				if d := dx*dx + dy*dy; iabs(int(last.Tick-g.Tick)) <= maxTicks && d < bestD {
					pid, bestD = t.ProjectileID, d
				}
			}
		}
		if pid != 0 {
			if _, ok := ended[pid]; !ok {
				ended[pid] = g
			}
		}
		if !live(g.Round, g.Tick) {
			continue
		}
		thrower := -1
		t, ok := throws[pid]
		if ok {
			thrower = pi(int(t.ThrowerSlot))
		}
		o := csdemGrenade{StartTick: int(g.Tick), Round: int(g.Round), X: int(g.PosX), Y: int(g.PosY), ThrowerIdx: thrower}
		switch g.GrenadeType {
		case 1:
			o.EndTick = o.StartTick + 1152 // ~18 s, as in Parse
			if ok {
				o.Type = raw2SmokeType(team[roundSlot{t.Round, t.ThrowerSlot}])
			}
		case 2:
			o.Type = 1
		case 3:
			o.Type = 2
		case 4:
			o.Type = 3
			o.EndTick = o.StartTick + 448 // ~7 s, as in Parse
		default:
			continue
		}
		u.Grenades = append(u.Grenades, o)
	}

	for _, t := range m.throws {
		gt := map[uint8]int{1: 0, 2: 1, 3: 2, 4: 3}
		typ, ok := gt[t.GrenadeType]
		if !ok || !live(t.Round, t.Tick) {
			continue
		}
		if typ == 0 {
			typ = raw2SmokeType(team[roundSlot{t.Round, t.ThrowerSlot}])
		}
		ps := path[t.ProjectileID]
		if len(ps) == 0 {
			continue
		}
		end, hit := ps[len(ps)-1].Tick, false
		g, detonated := ended[t.ProjectileID]
		if detonated {
			end, hit = g.Tick, true
		}
		var pts [][3]int
		for _, p := range ps {
			if p.Tick > end {
				break
			}
			pts = append(pts, [3]int{max(0, int(p.Tick-t.Tick)), int(p.PosX), int(p.PosY)})
		}
		if hit {
			pts = append(pts, [3]int{int(end - t.Tick), int(g.PosX), int(g.PosY)})
		}
		if len(pts) < 2 {
			continue
		}
		u.Trails = append(u.Trails, csdemTrail{
			StartTick: int(t.Tick), EndTick: int(end), Round: int(t.Round),
			Type: typ, ThrowerIdx: pi(int(t.ThrowerSlot)), Points: thinPoints(pts, 80),
		})
	}
}

func raw2SmokeType(team uint8) int {
	switch team {
	case 1:
		return 5
	case 2:
		return 4
	}
	return 0
}

// thinPoints keeps about n of the points, always with the last one.
func thinPoints(pts [][3]int, n int) [][3]int {
	if len(pts) <= n {
		return pts
	}
	step := len(pts) / n
	var out [][3]int
	for i := 0; i < len(pts)-1; i += step {
		out = append(out, pts[i])
	}
	return append(out, pts[len(pts)-1])
}

// raw2Bombs adds the plant, defuse and explosion events, which stay at the spot of
// the plant, and puts each round's bomb events in tick order.
func raw2Bombs(m *raw2Match, u *csdemMatch, live func(int16, int32) bool) {
	x, y, site := 0, 0, ""
	for _, b := range m.bombs {
		if !live(b.Round, b.Tick) || b.Action < 1 || b.Action > 5 {
			continue
		}
		if b.Action <= 2 {
			x, y, site = int(b.PosX), int(b.PosY), ""
			if b.Site <= 1 {
				site = string(rune('A' + b.Site))
			}
		}
		u.Bombs = append(u.Bombs, csdemBomb{
			Tick: int(b.Tick), Round: int(b.Round), Action: int(b.Action) - 1, X: x, Y: y, Site: site,
		})
	}
	sort.SliceStable(u.Bombs, func(i, j int) bool { return u.Bombs[i].Tick < u.Bombs[j].Tick })
}
