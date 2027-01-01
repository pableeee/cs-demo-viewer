package demo

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"

	"github.com/pableeee/csraw"
)

// ── LoadCSRaw2 ───────────────────────────────────────────────────────────────
// A .csraw2.tar holds header.json plus one parquet file per stream. The format, its
// types and its reader are the csraw module (spec: docs/csraw-v2-spec.md there).

// raw2Streams are the streams the viewer draws from; the others are not read.
var raw2Streams = []string{
	csraw.StreamKills, csraw.StreamDamages, csraw.StreamWeaponFires, csraw.StreamFlashes,
	csraw.StreamGrenadeThrows, csraw.StreamGrenadeDetonations, csraw.StreamBombActions,
	csraw.StreamItemPickups, csraw.StreamPlayerSamples, csraw.StreamProjectileSamples,
	csraw.StreamInventory, // absent before schema 2.5.0
}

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

// readRaw2 decodes the streams of raw2Streams. One the archive does not have is empty.
func readRaw2(r io.Reader) (*csraw.Match, error) {
	a, err := csraw.Open(r, raw2Streams...)
	var version *csraw.VersionError
	switch {
	case errors.Is(err, csraw.ErrNoHeader):
		return nil, errors.New("missing header.json")
	case errors.As(err, &version):
		return nil, fmt.Errorf("unsupported csraw version %d (expected %d)", version.Got, csraw.Version)
	case err != nil:
		return nil, err
	}
	return a.Match()
}

// ── Conversion ───────────────────────────────────────────────────────────────

// raw2ToDemoData converts an archive to the viewer's DemoData. It goes through the
// unified match, whose conversion does the filtering and clean-up, and adds what
// that format does not carry: void rounds, wallbangs and damage.
func raw2ToDemoData(m *csraw.Match) *DemoData {
	u := &csdemMatch{MapName: m.Header.Map}

	idx := map[int]int{} // slot → player index
	for i, p := range m.Header.Players {
		idx[int(p.Slot)] = i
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
	weapon := m.Header.Weapon

	rounds := map[int]csraw.Round{}
	for i, r := range m.Header.Rounds {
		rounds[r.N] = r
		w := map[string]int{"T": 2, "CT": 3}[r.Winner]
		// A later round that ends with no more rounds on the scoreboard than this one
		// replaces it (backup restored, match restarted), as in Parse.
		void := false
		for _, l := range m.Header.Rounds[i+1:] {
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

	for _, k := range m.Kills {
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
	for _, f := range m.Flashes {
		if live(f.Round, f.Tick) {
			u.Flashes = append(u.Flashes, csdemFlash{
				Tick: int(f.Tick), Round: int(f.Round),
				Attacker: id(int(f.AttackerSlot)), Victim: id(int(f.VictimSlot)),
				DurationNS: int64(f.FlashDurationMS) * 1e6,
			})
		}
	}
	lastShot := map[int]int32{}
	for _, s := range m.WeaponFires {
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
	for _, h := range m.Damages {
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
func raw2Teams(m *csraw.Match) map[roundSlot]uint8 {
	out := map[roundSlot]uint8{}
	for _, s := range m.PlayerSamples {
		if s.Team == 1 || s.Team == 2 {
			out[roundSlot{s.Round, s.PlayerSlot}] = s.Team
		}
	}
	return out
}

// raw2Frames builds the position frames and, from who holds the bomb in them, its
// drops and pickups. The archive has no rows for dead players; they keep the last
// position they were seen at.
func raw2Frames(m *csraw.Match, u *csdemMatch, rounds map[int]csraw.Round, pi func(int) int, weapon func(uint8) string) {
	byRound := map[int][]csraw.PlayerSample{}
	for _, s := range m.PlayerSamples {
		if s.Team == 1 || s.Team == 2 {
			byRound[int(s.Round)] = append(byRound[int(s.Round)], s)
		}
	}
	deaths := map[roundSlot]int32{}
	for _, k := range m.Kills {
		// A player can die before the freeze time ends and still play the round.
		if int(k.Tick) >= rounds[int(k.Round)].FreezeEndTick {
			if _, ok := deaths[roundSlot{k.Round, k.VictimSlot}]; !ok {
				deaths[roundSlot{k.Round, k.VictimSlot}] = k.Tick
			}
		}
	}
	util := newRaw2Utility(m, weapon)
	flagged := false // the samples say who carries the bomb
	for _, s := range m.PlayerSamples {
		if s.Flags&csraw.FlagIsBombCarrier != 0 {
			flagged = true
			break
		}
	}
	bombPickups := map[int][]csraw.ItemPickup{}
	for _, p := range m.ItemPickups {
		if weapon(p.ItemID) == "C4" {
			bombPickups[int(p.Round)] = append(bombPickups[int(p.Round)], p)
		}
	}

	for _, hr := range m.Header.Rounds {
		r := rounds[hr.N]
		ss := byRound[r.N]
		if r.FreezeEndTick <= 0 || len(ss) == 0 {
			continue
		}
		sort.SliceStable(ss, func(i, j int) bool { return ss[i].Tick < ss[j].Tick })
		var slots []uint8
		cur := map[uint8]csraw.PlayerSample{}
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
						if s.Flags&csraw.FlagHasHelmet != 0 {
							st.Flags |= 16
						}
					}
					has := s.Flags&csraw.FlagIsBombCarrier != 0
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

func newRaw2Utility(m *csraw.Match, weapon func(uint8) string) *raw2Utility {
	type event struct {
		tick, order int // order within a tick: pickup, throw, snapshot
		kind, n     int
		snap        []csraw.InventoryItem
	}
	evs := map[roundSlot][]event{}
	for _, p := range m.ItemPickups {
		if k, ok := raw2NadeKind[weapon(p.ItemID)]; ok {
			key := roundSlot{p.Round, p.PlayerSlot}
			evs[key] = append(evs[key], event{tick: int(p.Tick), kind: k, n: 1})
		}
	}
	throwKind := map[uint8]int{1: 0, 2: 2, 3: 1, 4: 3, 5: 4}
	for _, t := range m.GrenadeThrows {
		if k, ok := throwKind[t.GrenadeType]; ok {
			key := roundSlot{t.Round, t.ThrowerSlot}
			evs[key] = append(evs[key], event{tick: int(t.Tick), order: 1, kind: k, n: -1})
		}
	}
	type snapKey struct {
		roundSlot
		tick int32
	}
	snaps := map[snapKey][]csraw.InventoryItem{}
	for _, it := range m.Inventory {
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
	for _, k := range m.Kills {
		died[roundSlot{k.Round, k.VictimSlot}] = true
	}
	u := &raw2Utility{steps: map[roundSlot][]raw2UtilStep{}}
	for _, p := range m.Header.Players {
		var have [5]int
		prev := roundSlot{-1, uint8(p.Slot)}
		for _, r := range m.Header.Rounds {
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
func raw2Grenades(m *csraw.Match, u *csdemMatch, live func(int16, int32) bool, team map[roundSlot]uint8, pi func(int) int) {
	path := map[uint32][]csraw.ProjectileSample{}
	for _, p := range m.ProjectileSamples {
		if p.Kind == 0 {
			path[p.ProjectileID] = append(path[p.ProjectileID], p)
		}
	}
	throws := map[uint32]csraw.GrenadeThrow{}
	for _, t := range m.GrenadeThrows {
		throws[t.ProjectileID] = t
	}

	ended := map[uint32]csraw.GrenadeDetonate{} // projectile → its first detonation
	for _, g := range m.GrenadeDetonations {
		pid := g.ProjectileID
		if g.GrenadeType == 4 && pid == 0 {
			const maxTicks = 32
			bestD := molotovTrailDist*molotovTrailDist + 1
			for _, t := range m.GrenadeThrows {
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

	for _, t := range m.GrenadeThrows {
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
func raw2Bombs(m *csraw.Match, u *csdemMatch, live func(int16, int32) bool) {
	x, y, site := 0, 0, ""
	for _, b := range m.BombActions {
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
