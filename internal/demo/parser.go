package demo

import (
	"encoding/json"
	"fmt"
	"io"
	"math"

	demoinfocs "github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs"
	common "github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/common"
	"github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/events"
	"github.com/markus-wa/demoinfocs-golang/v5/pkg/demoinfocs/msg"
)

func iround(f float64) int { return int(math.Round(f)) }

// SampleTicks is how many ticks between sampled player-position frames.
// At 64 ticks/sec, 16 ticks = 4 fps keyframes, interpolated to 60 fps in the viewer.
const SampleTicks = 16

// DemoData is the full parsed representation of a demo.
type DemoData struct {
	MapName string       `json:"map"`
	Players []PlayerInfo `json:"players"`
	Rounds  []Round      `json:"rounds"`
	Stats   []PlayerStat `json:"stats"` // parallel to Players, indexed by player index
}

// PlayerInfo is the static info for a player (referenced by index in frames/kills).
type PlayerInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PlayerStat accumulates per-player match stats across all rounds.
type PlayerStat struct {
	K   int `json:"k"`   // kills
	D   int `json:"d"`   // deaths
	HS  int `json:"hs"`  // headshot kills
	DMG int `json:"dmg"` // damage dealt (excluding team damage)
	R   int `json:"r"`   // rounds played (for ADR = DMG/R)
}

// Round contains all sampled frames and kills for one round.
type Round struct {
	Num       int            `json:"n"`
	Winner    string         `json:"w"`               // "CT", "T", or ""
	CTScore   int            `json:"cts"`             // rounds won, at START of this round, by the team playing CT in it
	TScore    int            `json:"ts"`              // rounds won, at START of this round, by the team playing T in it
	Swap      bool           `json:"swap,omitempty"`  // the teams changed sides before this round
	Knife     bool           `json:"knife,omitempty"` // knife round (not counted in the score)
	Void      bool           `json:"void,omitempty"`  // not a real round: restart, broken recording or round replayed later (not counted in the score)
	Label     int            `json:"no,omitempty"`    // number to show, set when the page holds only this round
	FreezeEnd int            `json:"fe"`              // tick when freeze time ended
	Frames    []Frame        `json:"frames"`
	Kills     []Kill         `json:"kills"`
	Bomb      []BombAction   `json:"bomb"`
	Grenades  []Grenade      `json:"grenades"`
	Shots     []Shot         `json:"shots"`
	Dmg       [][2]int       `json:"dmg,omitempty"`     // per-player damage: [playerIdx, healthDamage]
	Trails    []GrenadeTrail `json:"trails,omitempty"`  // grenade throw arcs
	Flashes   []Blind        `json:"flashes,omitempty"` // players blinded by a flashbang, in tick order
}

// Frame is one sampled tick's snapshot of all player states.
type Frame struct {
	Tick    int           `json:"tick"`
	Players []PlayerState `json:"p"`
}

// PlayerState is one player's state at a sampled tick, serialized as a compact JSON array:
// [idx, flags, hp, x, y, z, yaw, weapon, utility, money]
// flags bits: 0=dead, 1=T(vs CT), 2=bomb carrier, 3=has kevlar, 4=has helmet
// utility bits: 0=smoke, 1=HE, 2-3=flash count (0-2), 4=molotov/incendiary, 5=decoy
type PlayerState struct {
	Idx     int
	Flags   int
	HP      int
	X       int
	Y       int
	Z       int
	Yaw     int
	Weapon  string
	Utility int
	Money   int
}

func (ps PlayerState) MarshalJSON() ([]byte, error) {
	return json.Marshal([]any{ps.Idx, ps.Flags, ps.HP, ps.X, ps.Y, ps.Z, ps.Yaw, ps.Weapon, ps.Utility, ps.Money})
}

// Kill is serialized as a compact JSON array:
// [tick, atkIdx, vicIdx, weapon, headshot(0/1), atkX, atkY, vicX, vicY, assisterIdx, flashAssist(0/1), noScope(0/1), throughSmoke(0/1), attackerBlind(0/1), wallbang(0/1)]
// assisterIdx: -1 if no assist; flashAssist: 1 if the assist was via flashbang
type Kill struct {
	Tick          int
	AtkIdx        int
	VicIdx        int
	Weapon        string
	HS            bool
	AtkX          int
	AtkY          int
	VicX          int
	VicY          int
	AssisterIdx   int
	FlashAssist   bool
	NoScope       bool
	ThroughSmoke  bool
	AttackerBlind bool
	Wallbang      bool
}

func (k Kill) MarshalJSON() ([]byte, error) {
	b := func(v bool) int {
		if v {
			return 1
		}
		return 0
	}
	return json.Marshal([]any{k.Tick, k.AtkIdx, k.VicIdx, k.Weapon, b(k.HS), k.AtkX, k.AtkY, k.VicX, k.VicY, k.AssisterIdx, b(k.FlashAssist), b(k.NoScope), b(k.ThroughSmoke), b(k.AttackerBlind), b(k.Wallbang)})
}

// BombAction is serialized as a compact JSON array: [tick, action, x, y, site]
// action: 0=plant_begin, 1=planted, 2=defuse_begin, 3=defused, 4=exploded, 5=dropped, 6=pickup
type BombAction struct {
	Tick   int
	Action int
	X      int
	Y      int
	Site   string
}

func (b BombAction) MarshalJSON() ([]byte, error) {
	return json.Marshal([]any{b.Tick, b.Action, b.X, b.Y, b.Site})
}

// Grenade is serialized as a compact JSON array: [startTick, endTick, type, x, y, throwerIdx]
// type: 0=smoke, 1=flash, 2=HE, 3=molotov, 4=smoke-CT, 5=smoke-T; endTick=0 means instant
// throwerIdx: index into Players slice (-1 if unknown)
type Grenade struct {
	StartTick  int
	EndTick    int
	Type       int
	X          int
	Y          int
	ThrowerIdx int
}

func (g Grenade) MarshalJSON() ([]byte, error) {
	return json.Marshal([6]int{g.StartTick, g.EndTick, g.Type, g.X, g.Y, g.ThrowerIdx})
}

// Shot is serialized as a compact JSON array: [tick, playerIdx]
type Shot struct {
	Tick int
	PIdx int
}

func (s Shot) MarshalJSON() ([]byte, error) {
	return json.Marshal([2]int{s.Tick, s.PIdx})
}

// GrenadeTrail is the throw arc of a grenade, serialized as: [startTick, endTick, type, throwerIdx, [[tickOffset,x,y],...]]
// tickOffset is the elapsed ticks from startTick at each sampled point.
type GrenadeTrail struct {
	StartTick  int
	EndTick    int
	Type       int
	ThrowerIdx int
	Points     [][3]int // [tickOffset, x, y]
}

func (gt GrenadeTrail) MarshalJSON() ([]byte, error) {
	return json.Marshal([]any{gt.StartTick, gt.EndTick, gt.Type, gt.ThrowerIdx, gt.Points})
}

// Blind is one player blinded by a flashbang, serialized as a compact JSON array:
// [tick, victimIdx, durationTicks, attackerIdx]
// durationTicks: how long the blindness lasts, counted from tick, at 64 ticks/s. A player
// blinded again while still blind gets a new entry; the longest time left is what counts.
// attackerIdx: thrower of the flashbang (-1 if unknown); it can be a teammate or the victim.
type Blind struct {
	Tick   int
	VicIdx int
	Dur    int
	AtkIdx int
}

func (b Blind) MarshalJSON() ([]byte, error) {
	return json.Marshal([4]int{b.Tick, b.VicIdx, b.Dur, b.AtkIdx})
}

// equipToGrenadeType maps equipment type to the Grenade type constant.
// Returns -1 for non-tracked types.
func equipToGrenadeType(t common.EquipmentType) int {
	switch t {
	case common.EqSmoke:
		return 0
	case common.EqFlash:
		return 1
	case common.EqHE:
		return 2
	case common.EqMolotov, common.EqIncendiary:
		return 3
	}
	return -1
}

// Parse reads a CS2 demo from r and returns the structured DemoData.
func Parse(r io.Reader) (_ *DemoData, err error) {
	// The library panics on an empty file and on some damaged ones.
	defer func() {
		if e := recover(); e != nil {
			err = fmt.Errorf("parse demo: %v", e)
		}
	}()
	p := demoinfocs.NewParser(r)
	defer p.Close()

	data := &DemoData{}
	pidx := make(map[uint64]int) // steamID64 → Players index

	// v5 removed Parser.Header(); the map name arrives via CSVCMsg_ServerInfo.
	var mapName string
	p.RegisterNetMessageHandler(func(m *msg.CSVCMsg_ServerInfo) {
		mapName = m.GetMapName()
	})

	var cur *Round
	var inRound bool
	var roundNum int
	var roundsPlayed []int               // parallel to data.Rounds: the game's count of rounds played when each one ended
	var freezeEndTick int                // only sample frames after freeze ends
	var lastSampledTick int              // deduplicate frames caused by full-snapshot packets
	lastShot := map[int]int{}            // playerIdx → last shot tick (dedup)
	roundVicDmg := map[int]map[int]int{} // attIdx → vicIdx → accumulated hp-dmg this round
	// throwInfo is what is known about a grenade when it is thrown.
	type throwInfo struct {
		tick, throwerIdx, round int
		team                    common.Team // thrower's team at that moment
	}
	pendingThrows := map[int64]throwInfo{} // grenade uniqueID → throw info
	var bombX, bombY int
	var bombSite string

	// getIdx returns the Players-slice index for a player, growing the slice if needed.
	// data.Stats is kept parallel to data.Players.
	getIdx := func(pl *common.Player) int {
		if pl == nil {
			return -1
		}
		id := pl.SteamID64
		if i, ok := pidx[id]; ok {
			data.Players[i].Name = pl.Name
			return i
		}
		i := len(data.Players)
		pidx[id] = i
		data.Players = append(data.Players, PlayerInfo{
			ID:   fmt.Sprintf("%d", id),
			Name: pl.Name,
		})
		data.Stats = append(data.Stats, PlayerStat{}) // keep parallel
		return i
	}

	captureFrame := func(tick int) Frame {
		frame := Frame{Tick: tick}
		bomb := p.GameState().Bomb()
		var carrierID uint64
		if bomb != nil && bomb.Carrier != nil {
			carrierID = bomb.Carrier.SteamID64
		}
		for _, pl := range p.GameState().Participants().Playing() {
			if pl == nil || pl.SteamID64 == 0 {
				continue
			}
			pos := pl.Position()
			flags := 2 // T+alive
			if pl.Team == common.TeamCounterTerrorists {
				flags = 0 // CT+alive
			}
			if !pl.IsAlive() {
				flags++ // CT+dead=1, T+dead=3
			}
			if pl.SteamID64 == carrierID {
				flags |= 4 // bomb carrier
			}
			if pl.Armor() > 0 {
				flags |= 8 // has kevlar
				if pl.HasHelmet() {
					flags |= 16 // has helmet
				}
			}
			var wep string
			if aw := pl.ActiveWeapon(); aw != nil && aw.Type != common.EqUnknown {
				wep = aw.Type.String()
			}
			var util int
			for _, w := range pl.Weapons() {
				if w == nil {
					continue
				}
				switch w.Type {
				case common.EqSmoke:
					util |= 1
				case common.EqHE:
					util |= 2
				case common.EqFlash:
					if fl := (util >> 2) & 3; fl < 2 {
						util = (util &^ (3 << 2)) | ((fl + 1) << 2)
					}
				case common.EqMolotov, common.EqIncendiary:
					util |= 16
				case common.EqDecoy:
					util |= 32
				}
			}
			frame.Players = append(frame.Players, PlayerState{
				Idx:     getIdx(pl),
				Flags:   flags,
				HP:      pl.Health(),
				X:       iround(pos.X),
				Y:       iround(pos.Y),
				Z:       iround(pos.Z),
				Yaw:     iround(float64(pl.ViewDirectionX())),
				Weapon:  wep,
				Utility: util,
				Money:   pl.Money(),
			})
		}
		return frame
	}

	p.RegisterEventHandler(func(e events.RoundStart) {
		if p.GameState().IsWarmupPeriod() {
			return
		}
		roundNum++
		cur = &Round{Num: roundNum}
		freezeEndTick = 0
		lastSampledTick = 0
		inRound = true
		lastShot = map[int]int{}
		roundVicDmg = map[int]map[int]int{}
		pendingThrows = map[int64]throwInfo{}
	})

	p.RegisterEventHandler(func(e events.RoundFreezetimeEnd) {
		if cur == nil {
			return
		}
		freezeEndTick = p.GameState().IngameTick()
		cur.FreezeEnd = freezeEndTick
	})

	p.RegisterEventHandler(func(e events.RoundEnd) {
		if cur == nil {
			return
		}
		switch e.Winner {
		case common.TeamCounterTerrorists:
			cur.Winner = "CT"
		case common.TeamTerrorists:
			cur.Winner = "T"
		}
		// When a backup is restored or the match is restarted, the game takes back
		// rounds it had already counted and its count of rounds played stops growing.
		// The stored rounds it no longer counts are void: this round replaces them.
		played := p.GameState().TotalRoundsPlayed()
		if played > 0 && cur.Winner != "" {
			for i := len(data.Rounds) - 1; i >= 0 && roundsPlayed[i] >= played; i-- {
				data.Rounds[i].Void = true
			}
		}
		// Capture a final frame at the round-end tick so the last kill flash renders.
		tick := p.GameState().IngameTick()
		if f := captureFrame(tick); len(f.Players) > 0 {
			cur.Frames = append(cur.Frames, f)
		}
		// Only keep rounds with meaningful live-play data.
		if len(cur.Frames) >= 5 {
			// Count rounds played for each participant (use first frame).
			if len(cur.Frames) > 0 {
				for _, ps := range cur.Frames[0].Players {
					if ps.Idx >= 0 && ps.Idx < len(data.Stats) {
						data.Stats[ps.Idx].R++
					}
				}
			}
			cur.Grenades = dedupeFlashes(cur.Grenades)
			cur.Flashes = normalizeBlinds(cur.Flashes)
			fixBlindThrowers(cur.Flashes, cur.Grenades)
			data.Rounds = append(data.Rounds, *cur)
			roundsPlayed = append(roundsPlayed, played)
		}
		cur = nil
		inRound = false
	})

	p.RegisterEventHandler(func(e events.Kill) {
		if cur == nil || e.Killer == nil || e.Victim == nil {
			return
		}
		tick := p.GameState().IngameTick()
		ap := e.Killer.Position()
		vp := e.Victim.Position()
		var wep string
		if e.Weapon != nil {
			wep = e.Weapon.Type.String()
		}
		ai := getIdx(e.Killer)
		vi := getIdx(e.Victim)
		asi := -1
		if e.Assister != nil {
			asi = getIdx(e.Assister)
		}
		cur.Kills = append(cur.Kills, Kill{
			Tick:          tick,
			AtkIdx:        ai,
			VicIdx:        vi,
			Weapon:        wep,
			HS:            e.IsHeadshot,
			AtkX:          iround(ap.X),
			AtkY:          iround(ap.Y),
			VicX:          iround(vp.X),
			VicY:          iround(vp.Y),
			AssisterIdx:   asi,
			FlashAssist:   e.AssistedFlash,
			NoScope:       e.NoScope,
			ThroughSmoke:  e.ThroughSmoke,
			AttackerBlind: e.AttackerBlind,
			Wallbang:      e.IsWallBang(),
		})
		// Accumulate match stats.
		if ai >= 0 && ai < len(data.Stats) {
			data.Stats[ai].K++
			if e.IsHeadshot {
				data.Stats[ai].HS++
			}
		}
		if vi >= 0 && vi < len(data.Stats) {
			data.Stats[vi].D++
		}
	})

	p.RegisterEventHandler(func(e events.PlayerHurt) {
		if cur == nil || e.Attacker == nil || e.Player == nil {
			return
		}
		if e.Attacker.Team == e.Player.Team {
			return // skip self and team damage
		}
		ai := getIdx(e.Attacker)
		vi := getIdx(e.Player)
		if ai >= 0 && ai < len(data.Stats) {
			data.Stats[ai].DMG += e.HealthDamage
			cur.Dmg = append(cur.Dmg, [2]int{ai, e.HealthDamage})
		}
		if ai >= 0 && vi >= 0 {
			if roundVicDmg[ai] == nil {
				roundVicDmg[ai] = map[int]int{}
			}
			roundVicDmg[ai][vi] += e.HealthDamage
		}
	})

	// ── Bomb events ──────────────────────────────────────────────────────────

	p.RegisterEventHandler(func(e events.BombPlantBegin) {
		if cur == nil || e.Player == nil {
			return
		}
		tick := p.GameState().IngameTick()
		pos := e.Player.Position()
		bombX, bombY = iround(pos.X), iround(pos.Y)
		bombSite = string(rune(e.Site))
		cur.Bomb = append(cur.Bomb, BombAction{Tick: tick, Action: 0, X: bombX, Y: bombY, Site: bombSite})
	})

	p.RegisterEventHandler(func(e events.BombPlanted) {
		if cur == nil || e.Player == nil {
			return
		}
		tick := p.GameState().IngameTick()
		pos := e.Player.Position()
		bombX, bombY = iround(pos.X), iround(pos.Y)
		bombSite = string(rune(e.Site))
		cur.Bomb = append(cur.Bomb, BombAction{Tick: tick, Action: 1, X: bombX, Y: bombY, Site: bombSite})
	})

	p.RegisterEventHandler(func(e events.BombDefuseStart) {
		if cur == nil || e.Player == nil {
			return
		}
		tick := p.GameState().IngameTick()
		cur.Bomb = append(cur.Bomb, BombAction{Tick: tick, Action: 2, X: bombX, Y: bombY, Site: bombSite})
	})

	p.RegisterEventHandler(func(e events.BombDefused) {
		if cur == nil || e.Player == nil {
			return
		}
		tick := p.GameState().IngameTick()
		cur.Bomb = append(cur.Bomb, BombAction{Tick: tick, Action: 3, X: bombX, Y: bombY, Site: string(rune(e.Site))})
	})

	p.RegisterEventHandler(func(e events.BombExplode) {
		if cur == nil {
			return
		}
		tick := p.GameState().IngameTick()
		cur.Bomb = append(cur.Bomb, BombAction{Tick: tick, Action: 4, X: bombX, Y: bombY, Site: bombSite})
	})

	p.RegisterEventHandler(func(e events.BombDropped) {
		if cur == nil || e.Player == nil {
			return
		}
		tick := p.GameState().IngameTick()
		pos := e.Player.Position()
		bombX, bombY = iround(pos.X), iround(pos.Y)
		cur.Bomb = append(cur.Bomb, BombAction{Tick: tick, Action: 5, X: bombX, Y: bombY, Site: bombSite})
	})

	p.RegisterEventHandler(func(e events.BombPickup) {
		if cur == nil {
			return
		}
		tick := p.GameState().IngameTick()
		cur.Bomb = append(cur.Bomb, BombAction{Tick: tick, Action: 6, X: bombX, Y: bombY, Site: bombSite})
	})

	// ── Grenade events ───────────────────────────────────────────────────────

	p.RegisterEventHandler(func(e events.SmokeStart) {
		if cur == nil {
			return
		}
		tick := p.GameState().IngameTick()
		smokeType := 0 // generic / unknown team
		if e.Thrower != nil {
			if e.Thrower.Team == common.TeamCounterTerrorists {
				smokeType = 4 // CT smoke
			} else if e.Thrower.Team == common.TeamTerrorists {
				smokeType = 5 // T smoke
			}
		}
		cur.Grenades = append(cur.Grenades, Grenade{
			StartTick:  tick,
			EndTick:    tick + 1152, // ~18 s at 64 ticks/s
			Type:       smokeType,
			X:          iround(e.Position.X),
			Y:          iround(e.Position.Y),
			ThrowerIdx: getIdx(e.Thrower),
		})
	})

	p.RegisterEventHandler(func(e events.HeExplode) {
		if cur == nil {
			return
		}
		tick := p.GameState().IngameTick()
		cur.Grenades = append(cur.Grenades, Grenade{
			StartTick:  tick,
			EndTick:    0,
			Type:       2,
			X:          iround(e.Position.X),
			Y:          iround(e.Position.Y),
			ThrowerIdx: getIdx(e.Thrower),
		})
	})

	p.RegisterEventHandler(func(e events.FlashExplode) {
		if cur == nil {
			return
		}
		tick := p.GameState().IngameTick()
		cur.Grenades = append(cur.Grenades, Grenade{
			StartTick:  tick,
			EndTick:    0,
			Type:       1,
			X:          iround(e.Position.X),
			Y:          iround(e.Position.Y),
			ThrowerIdx: getIdx(e.Thrower),
		})
	})

	// One event per blinded player. The duration is read from the player, not through
	// e.FlashDuration(), which needs a non-nil player. Players who are already dead
	// (the game still reports them) or not on a side are skipped.
	p.RegisterEventHandler(func(e events.PlayerFlashed) {
		if cur == nil || e.Player == nil || e.Player.SteamID64 == 0 || !e.Player.IsAlive() {
			return
		}
		if e.Player.Team != common.TeamCounterTerrorists && e.Player.Team != common.TeamTerrorists {
			return
		}
		cur.Flashes = append(cur.Flashes, Blind{
			Tick:   p.GameState().IngameTick(),
			VicIdx: getIdx(e.Player),
			Dur:    blindTicks(float64(e.Player.FlashDuration)),
			AtkIdx: getIdx(e.Attacker),
		})
	})

	p.RegisterEventHandler(func(e events.InfernoStart) {
		if cur == nil {
			return
		}
		tick := p.GameState().IngameTick()
		pos := e.Inferno.Entity.Position()
		cur.Grenades = append(cur.Grenades, Grenade{
			StartTick:  tick,
			EndTick:    tick + 448, // ~7 s at 64 ticks/s
			Type:       3,
			X:          iround(pos.X),
			Y:          iround(pos.Y),
			ThrowerIdx: getIdx(e.Inferno.Thrower()),
		})
	})

	// ── Grenade trajectory (throw arc) ──────────────────────────────────────

	p.RegisterEventHandler(func(e events.GrenadeProjectileThrow) {
		if cur == nil || e.Projectile == nil {
			return
		}
		pi := -1
		team := common.TeamUnassigned
		if e.Projectile.Thrower != nil {
			pi = getIdx(e.Projectile.Thrower)
			team = e.Projectile.Thrower.Team
		}
		pendingThrows[e.Projectile.UniqueID()] = throwInfo{p.GameState().IngameTick(), pi, cur.Num, team}
	})

	// storeTrail saves the throw arc of a projectile in the round it was thrown in.
	storeTrail := func(proj *common.GrenadeProjectile) {
		if proj == nil || proj.WeaponInstance == nil {
			return
		}
		gt := equipToGrenadeType(proj.WeaponInstance.Type)
		if gt < 0 {
			return
		}
		uid := proj.UniqueID()
		info, ok := pendingThrows[uid]
		if !ok {
			return // no recorded throw, skip
		}
		delete(pendingThrows, uid)
		// Team-coloured smokes. The team is the one at throw time: the teams may
		// have swapped sides by the time the projectile is removed.
		if gt == 0 {
			if info.team == common.TeamCounterTerrorists {
				gt = 4
			} else if info.team == common.TeamTerrorists {
				gt = 5
			}
		}
		// A projectile can outlive its round: the smoke entity lives until the smoke
		// fades, and an HE one for a few seconds after exploding. By then RoundEnd has
		// already moved the round into data.Rounds, so pick the round by number.
		var trails *[]GrenadeTrail
		if cur != nil && cur.Num == info.round {
			trails = &cur.Trails
		} else if n := len(data.Rounds); n > 0 && data.Rounds[n-1].Num == info.round {
			trails = &data.Rounds[n-1].Trails
		} else {
			return // the round of the throw was discarded
		}
		startTick := info.tick
		traj := proj.Trajectory
		if len(traj) < 2 {
			return
		}
		// Subsample to at most 80 points
		step := 1
		if len(traj) > 80 {
			step = len(traj) / 80
		}
		points := make([][3]int, 0, 80)
		for i := 0; i < len(traj); i += step {
			te := traj[i]
			tickOff := int(math.Round(te.Time.Seconds()*64)) - startTick
			if tickOff < 0 {
				tickOff = 0
			}
			points = append(points, [3]int{tickOff, iround(te.Position.X), iround(te.Position.Y)})
		}
		// Always include the final point
		last := traj[len(traj)-1]
		lastOff := int(math.Round(last.Time.Seconds()*64)) - startTick
		if lastOff < 0 {
			lastOff = 0
		}
		if points[len(points)-1][0] != lastOff {
			points = append(points, [3]int{lastOff, iround(last.Position.X), iround(last.Position.Y)})
		}
		*trails = append(*trails, GrenadeTrail{
			StartTick:  startTick,
			EndTick:    p.GameState().IngameTick(),
			Type:       gt,
			ThrowerIdx: info.throwerIdx,
			Points:     points,
		})
	}

	p.RegisterEventHandler(func(e events.GrenadeProjectileDestroy) {
		storeTrail(e.Projectile)
	})

	// ── Weapon fire (deduplicated per player per SampleTicks window) ─────────

	p.RegisterEventHandler(func(e events.WeaponFire) {
		if cur == nil || e.Shooter == nil {
			return
		}
		tick := p.GameState().IngameTick()
		pi := getIdx(e.Shooter)
		if last, ok := lastShot[pi]; ok && tick-last < SampleTicks {
			return
		}
		cur.Shots = append(cur.Shots, Shot{Tick: tick, PIdx: pi})
		lastShot[pi] = tick
	})

	for {
		ok, err := p.ParseNextFrame()
		if err != nil {
			return nil, fmt.Errorf("parse demo: %w", err)
		}

		if inRound && cur != nil {
			tick := p.GameState().IngameTick()
			// Skip freeze time; freezeEndTick == 0 means freeze hasn't ended yet.
			// Also skip if tick hasn't advanced — full-snapshot (DEM_FullPacket) packets
			// replay the same tick and would create duplicate frames, causing a periodic
			// 1-frame freeze in playback every ~64 ticks (1 s).
			if freezeEndTick > 0 && tick >= freezeEndTick && tick > lastSampledTick && tick%SampleTicks == 0 {
				if f := captureFrame(tick); len(f.Players) > 0 {
					cur.Frames = append(cur.Frames, f)
					lastSampledTick = tick
				}
			}
		}

		if !ok {
			break
		}
	}

	// Projectiles still alive when the demo ends were never destroyed.
	for _, proj := range p.GameState().GrenadeProjectiles() {
		storeTrail(proj)
	}

	data.MapName = mapName
	normalizeScores(data)
	return data, nil
}
