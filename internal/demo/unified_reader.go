package demo

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

// ── Local structs matching the .csdem.gz JSON schema ─────────────────────────
// These mirror the Unified* types in go-cs-metrics/internal/model/unified.go.
// Only fields consumed by the viewer are declared; unknown JSON fields are ignored.

const unifiedMatchFileVersion = 1

type csdemFile struct {
	Version int         `json:"version"`
	Tier    string      `json:"tier"`
	Match   *csdemMatch `json:"match"`
}

type csdemMatch struct {
	MapName  string         `json:"map"`
	Players  []csdemPlayer  `json:"players"`
	Rounds   []csdemRound   `json:"rounds"`
	Kills    []csdemKill    `json:"kills"`
	Frames   []csdemFrame   `json:"frames"`
	Bombs    []csdemBomb    `json:"bombs"`
	Grenades []csdemGrenade `json:"grenades"`
	Trails   []csdemTrail   `json:"trails"`
	Shots    []csdemShot    `json:"shots"`
	Flashes  []csdemFlash   `json:"flashes"` // may be absent
}

type csdemPlayer struct {
	SteamID string `json:"id"` // stored as string in JSON
	Name    string `json:"name"`
}

type csdemRound struct {
	Number        int `json:"n"`
	FreezeEndTick int `json:"freeze_end_tick"`
	Winner        int `json:"winner"` // 2=T, 3=CT

	Void bool `json:"-"` // set by the .csraw2.tar reader only
}

// csdemKill mirrors UnifiedKill — viewer uses positions and player indices.
type csdemKill struct {
	Tick     int    `json:"tick"`
	Round    int    `json:"round"`
	Killer   string `json:"killer"` // SteamID as string
	Victim   string `json:"victim"`
	Assister string `json:"assister,omitempty"`
	Weapon   string `json:"weapon"`
	HS       bool   `json:"hs,omitempty"`
	FA       bool   `json:"flash_assist,omitempty"`
	NS       bool   `json:"no_scope,omitempty"`
	TS       bool   `json:"through_smoke,omitempty"`
	AB       bool   `json:"attacker_blind,omitempty"`
	KX       int    `json:"kx"`
	KY       int    `json:"ky"`
	VX       int    `json:"vx"`
	VY       int    `json:"vy"`

	WB bool `json:"-"` // wallbang; set by the .csraw2.tar reader only
}

// csdemFrame holds one 16-tick position keyframe.
type csdemFrame struct {
	Tick   int                `json:"tick"`
	Round  int                `json:"round"`
	States []csdemPlayerState `json:"p"`
}

// csdemPlayerState is the compact 10-element array: [idx, flags, hp, x, y, z, yaw, weapon, utility, money]
type csdemPlayerState struct {
	Idx     int
	Flags   int
	HP      int
	X, Y, Z int
	Yaw     int
	Weapon  string
	Utility int
	Money   int
}

func (ps *csdemPlayerState) UnmarshalJSON(data []byte) error {
	var arr [10]any
	if err := json.Unmarshal(data, &arr); err != nil {
		return err
	}
	ps.Idx = int(asFloat(arr[0]))
	ps.Flags = int(asFloat(arr[1]))
	ps.HP = int(asFloat(arr[2]))
	ps.X = int(asFloat(arr[3]))
	ps.Y = int(asFloat(arr[4]))
	ps.Z = int(asFloat(arr[5]))
	ps.Yaw = int(asFloat(arr[6]))
	if s, ok := arr[7].(string); ok {
		ps.Weapon = s
	}
	ps.Utility = int(asFloat(arr[8]))
	ps.Money = int(asFloat(arr[9]))
	return nil
}

func asFloat(v any) float64 {
	if f, ok := v.(float64); ok {
		return f
	}
	return 0
}

type csdemBomb struct {
	Tick   int    `json:"tick"`
	Round  int    `json:"round"`
	Action int    `json:"action"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Site   string `json:"site,omitempty"`
}

type csdemGrenade struct {
	StartTick  int `json:"t0"`
	EndTick    int `json:"t1"`
	Round      int `json:"round"`
	Type       int `json:"type"`
	X          int `json:"x"`
	Y          int `json:"y"`
	ThrowerIdx int `json:"thrower"`
}

type csdemTrail struct {
	StartTick  int      `json:"t0"`
	EndTick    int      `json:"t1"`
	Round      int      `json:"round"`
	Type       int      `json:"type"`
	ThrowerIdx int      `json:"thrower"`
	Points     [][3]int `json:"pts"`
}

type csdemShot struct {
	Tick  int `json:"tick"`
	Round int `json:"round"`
	Idx   int `json:"i"`
}

// csdemFlash is one player blinded by a flashbang.
type csdemFlash struct {
	Tick       int    `json:"tick"`
	Round      int    `json:"round"`    // round number, as in csdemRound.Number
	Attacker   string `json:"attacker"` // SteamID as string
	Victim     string `json:"victim"`
	DurationNS int64  `json:"duration_ns"`
}

// ── LoadUnified ───────────────────────────────────────────────────────────────

// LoadUnified reads a .csdem.gz file and returns a DemoData ready for rendering.
// It maps the unified format to the same DemoData produced by Parse, so the
// viewer template requires no changes.
func LoadUnified(path string) (*DemoData, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("gzip reader: %w", err)
	}
	defer gz.Close()

	var uf csdemFile
	if err := json.NewDecoder(gz).Decode(&uf); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}
	if uf.Version != unifiedMatchFileVersion {
		return nil, fmt.Errorf("unsupported version %d (expected %d)", uf.Version, unifiedMatchFileVersion)
	}
	if uf.Match == nil {
		return nil, fmt.Errorf("nil match in %s", path)
	}
	return csdemToDemoData(uf.Match), nil
}

// csdemToDemoData converts a csdemMatch to the viewer's DemoData.
func csdemToDemoData(m *csdemMatch) *DemoData {
	data := &DemoData{
		MapName: m.MapName,
	}

	// Build player roster and steamID → idx map.
	pidx := make(map[string]int, len(m.Players))
	for _, p := range m.Players {
		i := len(data.Players)
		pidx[p.SteamID] = i
		data.Players = append(data.Players, PlayerInfo{ID: p.SteamID, Name: p.Name})
		data.Stats = append(data.Stats, PlayerStat{})
	}

	// Build round index: round number → slice index.
	roundIdx := make(map[int]int, len(m.Rounds))
	data.Rounds = make([]Round, len(m.Rounds))
	for i, r := range m.Rounds {
		roundIdx[r.Number] = i
		winner := ""
		switch r.Winner {
		case 3:
			winner = "CT"
		case 2:
			winner = "T"
		}
		data.Rounds[i] = Round{
			Num:       r.Number,
			Winner:    winner,
			FreezeEnd: r.FreezeEndTick,
			Void:      r.Void,
		}
	}

	// Frames → Rounds[].Frames
	for _, f := range m.Frames {
		ri, ok := roundIdx[f.Round]
		if !ok {
			continue
		}
		// Skip frames recorded during freeze time.
		if fe := data.Rounds[ri].FreezeEnd; fe > 0 && f.Tick < fe {
			continue
		}
		states := make([]PlayerState, 0, len(f.States))
		for _, s := range f.States {
			states = append(states, PlayerState{
				Idx:     s.Idx,
				Flags:   s.Flags,
				HP:      s.HP,
				X:       s.X,
				Y:       s.Y,
				Z:       s.Z,
				Yaw:     s.Yaw,
				Weapon:  s.Weapon,
				Utility: s.Utility,
				Money:   s.Money,
			})
		}
		data.Rounds[ri].Frames = append(data.Rounds[ri].Frames, Frame{
			Tick:    f.Tick,
			Players: states,
		})
	}

	// Kills → Rounds[].Kills + Stats
	for _, k := range m.Kills {
		ai, aok := pidx[k.Killer]
		vi, vok := pidx[k.Victim]
		if !aok || !vok {
			continue
		}
		asi := -1
		if k.Assister != "" && k.Assister != "0" {
			if i, ok := pidx[k.Assister]; ok {
				asi = i
			}
		}
		ri, ok := roundIdx[k.Round]
		if !ok {
			continue
		}
		data.Rounds[ri].Kills = append(data.Rounds[ri].Kills, Kill{
			Tick:          k.Tick,
			AtkIdx:        ai,
			VicIdx:        vi,
			Weapon:        k.Weapon,
			HS:            k.HS,
			AtkX:          k.KX,
			AtkY:          k.KY,
			VicX:          k.VX,
			VicY:          k.VY,
			AssisterIdx:   asi,
			FlashAssist:   k.FA,
			NoScope:       k.NS,
			ThroughSmoke:  k.TS,
			AttackerBlind: k.AB,
			Wallbang:      k.WB,
		})
		if ai < len(data.Stats) {
			data.Stats[ai].K++
			if k.HS {
				data.Stats[ai].HS++
			}
		}
		if vi < len(data.Stats) {
			data.Stats[vi].D++
		}
	}

	addCsdemFlashes(m, pidx, roundIdx, data.Rounds)

	// Bombs → Rounds[].Bomb
	for _, b := range m.Bombs {
		ri, ok := roundIdx[b.Round]
		if !ok {
			continue
		}
		data.Rounds[ri].Bomb = append(data.Rounds[ri].Bomb, BombAction{
			Tick:   b.Tick,
			Action: b.Action,
			X:      b.X,
			Y:      b.Y,
			Site:   b.Site,
		})
	}

	// Grenades → Rounds[].Grenades
	for _, g := range m.Grenades {
		ri, ok := roundIdx[g.Round]
		if !ok {
			continue
		}
		data.Rounds[ri].Grenades = append(data.Rounds[ri].Grenades, Grenade{
			StartTick:  g.StartTick,
			EndTick:    g.EndTick,
			Type:       g.Type,
			X:          g.X,
			Y:          g.Y,
			ThrowerIdx: g.ThrowerIdx,
		})
	}

	// Trails → Rounds[].Trails
	for _, t := range m.Trails {
		ri, ok := roundIdx[t.Round]
		if !ok {
			continue
		}
		data.Rounds[ri].Trails = append(data.Rounds[ri].Trails, GrenadeTrail{
			StartTick:  t.StartTick,
			EndTick:    t.EndTick,
			Type:       t.Type,
			ThrowerIdx: t.ThrowerIdx,
			Points:     t.Points,
		})
	}

	// Shots → Rounds[].Shots
	for _, s := range m.Shots {
		ri, ok := roundIdx[s.Round]
		if !ok {
			continue
		}
		data.Rounds[ri].Shots = append(data.Rounds[ri].Shots, Shot{
			Tick: s.Tick,
			PIdx: s.Idx,
		})
	}

	// Stats.DMG and Stats.R from kills and frame data.
	// DMG is not stored in the unified format per-player (Damages are metrics-only),
	// so DMG stays 0. R (rounds played) is derived from which players appear
	// in the first frame of each round.
	for _, round := range data.Rounds {
		if len(round.Frames) == 0 {
			continue
		}
		for _, ps := range round.Frames[0].Players {
			if ps.Idx >= 0 && ps.Idx < len(data.Stats) {
				data.Stats[ps.Idx].R++
			}
		}
	}

	// Filter out rounds with too few frames (warmup / abandoned rounds).
	filtered := data.Rounds[:0]
	for _, r := range data.Rounds {
		if len(r.Frames) >= 5 {
			filtered = append(filtered, r)
		}
	}
	data.Rounds = filtered

	for i := range data.Rounds {
		fixMolotovThrowers(&data.Rounds[i])
		data.Rounds[i].Grenades = dedupeFlashes(data.Rounds[i].Grenades)
		data.Rounds[i].Flashes = normalizeBlinds(data.Rounds[i].Flashes)
		fixBlindThrowers(data.Rounds[i].Flashes, data.Rounds[i].Grenades)
	}
	// The stored scores are per side and taken after the round; recompute them.
	normalizeScores(data)

	return data
}

// addCsdemFlashes fills Rounds[].Flashes from the match's blind events, giving them
// the meaning they have with .dem input. The file also lists players who were
// already dead and flashbangs that went off after the round's last frame; both
// are left out, as are entries with an unknown victim or round. rounds must
// already hold its frames. A file without the list adds nothing.
func addCsdemFlashes(m *csdemMatch, pidx map[string]int, roundIdx map[int]int, rounds []Round) {
	if len(m.Flashes) == 0 {
		return
	}
	// Ticks of the kills on each player in each round, from every kill in the
	// file (also those with an unknown killer).
	type roundVictim struct {
		round  int
		victim string
	}
	killed := make(map[roundVictim][]int, len(m.Kills))
	for _, k := range m.Kills {
		key := roundVictim{k.Round, k.Victim}
		killed[key] = append(killed[key], k.Tick)
	}
	for _, f := range m.Flashes {
		ri, ok := roundIdx[f.Round]
		if !ok {
			continue
		}
		vi, ok := pidx[f.Victim]
		if !ok {
			continue
		}
		r := &rounds[ri]
		n := len(r.Frames)
		if n == 0 || f.Tick > r.Frames[n-1].Tick {
			continue
		}
		// Already dead: the last frame at or before the entry does not have the
		// victim alive, or a kill falls between that frame and the entry. Kills
		// before that frame do not count by themselves: a player can be killed
		// before the freeze time ends and still play the round. An entry before
		// the first frame has only kills to go by.
		dead, from := false, 0
		if i := sort.Search(n, func(i int) bool { return r.Frames[i].Tick > f.Tick }) - 1; i >= 0 {
			dead, from = true, r.Frames[i].Tick
			for _, ps := range r.Frames[i].Players {
				if ps.Idx == vi {
					dead = ps.Flags&1 != 0
					break
				}
			}
		}
		for _, t := range killed[roundVictim{f.Round, f.Victim}] {
			dead = dead || (t >= from && t <= f.Tick)
		}
		if dead {
			continue
		}
		ai, ok := pidx[f.Attacker]
		if !ok {
			ai = -1
		}
		r.Flashes = append(r.Flashes, Blind{
			Tick:   f.Tick,
			VicIdx: vi,
			Dur:    blindTicks(float64(f.DurationNS) / 1e9),
			AtkIdx: ai,
		})
	}
}

// molotovTrailDist is the largest distance, in world units, between the last
// point of a molotov trail and the origin of the fire it started.
const molotovTrailDist = 150

// fixMolotovThrowers sets the thrower of each fire in a round to the thrower of
// the molotov trail that ends when and where the fire starts. The thrower stored
// with the fire is often missing or belongs to another molotov of the round,
// while the one stored with the trail is reliable. A fire with no such trail
// keeps its stored thrower.
func fixMolotovThrowers(r *Round) {
	used := make([]bool, len(r.Trails))
	for gi := range r.Grenades {
		g := &r.Grenades[gi]
		if g.Type != 3 {
			continue
		}
		best, bestD := -1, molotovTrailDist*molotovTrailDist+1
		for ti, t := range r.Trails {
			if used[ti] || t.Type != 3 || t.EndTick != g.StartTick || len(t.Points) == 0 {
				continue
			}
			last := t.Points[len(t.Points)-1]
			dx, dy := last[1]-g.X, last[2]-g.Y
			if d := dx*dx + dy*dy; d < bestD {
				best, bestD = ti, d
			}
		}
		if best < 0 {
			continue
		}
		used[best] = true
		if ti := r.Trails[best].ThrowerIdx; ti >= 0 {
			g.ThrowerIdx = ti
		}
	}
}
