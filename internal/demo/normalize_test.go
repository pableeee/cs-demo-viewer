package demo

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestDedupeFlashes(t *testing.T) {
	flash := func(tick, x, y, thrower int) Grenade {
		return Grenade{StartTick: tick, Type: 1, X: x, Y: y, ThrowerIdx: thrower}
	}
	he := Grenade{StartTick: 100, Type: 2, X: 10, Y: 20, ThrowerIdx: 3}
	in := []Grenade{
		flash(100, 10, 20, 3),
		flash(100, 10, 20, 3), // identical repeat
		he,
		he, // other types are never merged
		flash(200, 50, 60, 4),
		flash(200, 50, 60, 5), // same tick, another thrower
		flash(300, 70, 80, 6),
		he,
		flash(300, 71, 79, 6),   // repeat a unit off, not adjacent
		flash(400, 0, 0, -1),    // unknown thrower
		flash(400, 2000, 0, -1), // unknown thrower, same tick, elsewhere
		flash(500, 10, 20, 3),   // same thrower, later tick
		flash(500, 10, 2000, 3), // same thrower and tick, elsewhere
		flash(500, 12, 2003, 3), // repeat of the previous one
		flash(100, 10, 20, 3),   // late repeat of the first one
		{StartTick: 100, Type: 3, X: 10, Y: 20, ThrowerIdx: 3},
	}
	want := []Grenade{
		in[0], he, he, in[4], in[5], in[6], he, in[9], in[10], in[11], in[12], in[15],
	}
	if got := dedupeFlashes(in); !reflect.DeepEqual(got, want) {
		t.Errorf("dedupeFlashes:\n got %v\nwant %v", got, want)
	}
	if got := dedupeFlashes(nil); len(got) != 0 {
		t.Errorf("dedupeFlashes(nil) = %v", got)
	}
}

func TestFixMolotovThrowers(t *testing.T) {
	trail := func(end, typ, thrower, x, y int) GrenadeTrail {
		return GrenadeTrail{StartTick: end - 90, EndTick: end, Type: typ, ThrowerIdx: thrower, Points: [][3]int{{0, 0, 0}, {90, x, y}}}
	}
	fire := func(tick, x, y, thrower int) Grenade {
		return Grenade{StartTick: tick, EndTick: tick + 448, Type: 3, X: x, Y: y, ThrowerIdx: thrower}
	}
	r := Round{
		Grenades: []Grenade{
			fire(1000, 100, 100, -1), // unknown → 2
			fire(2000, 500, 500, 7),  // wrong → 3
			fire(3000, 900, 900, -1), // two trails on the tick: nearest → 5
			fire(3000, 100, 900, 5),  // ... and the other → 4
			fire(4000, 0, 0, 6),      // no trail on that tick: kept
			fire(5000, 0, 0, 6),      // trail too far: kept
			fire(6000, 0, 0, 6),      // trail with unknown thrower: kept
			{StartTick: 1000, Type: 2, X: 100, Y: 100, ThrowerIdx: -1}, // not a fire
		},
		Trails: []GrenadeTrail{
			trail(1000, 2, 9, 100, 100), // HE trail on the same tick is ignored
			trail(1000, 3, 2, 110, 95),
			trail(2000, 3, 3, 480, 520),
			trail(3000, 3, 4, 120, 880),
			trail(3000, 3, 5, 890, 910),
			trail(5000, 3, 8, 400, 0),
			trail(6000, 3, -1, 5, 5),
			{StartTick: 3900, EndTick: 4000, Type: 3, ThrowerIdx: 8}, // no points
		},
	}
	fixMolotovThrowers(&r)
	want := []int{2, 3, 5, 4, 6, 6, 6, -1}
	for i, g := range r.Grenades {
		if g.ThrowerIdx != want[i] {
			t.Errorf("grenade %d: thrower %d, want %d", i, g.ThrowerIdx, want[i])
		}
	}
}

func TestBlindTicks(t *testing.T) {
	for sec, want := range map[float64]int{0: 0, 0.007: 0, 0.008: 1, 1: 64, 1.5: 96, 5.2: 333} {
		if got := blindTicks(sec); got != want {
			t.Errorf("blindTicks(%v) = %d, want %d", sec, got, want)
		}
	}
}

func TestNormalizeBlinds(t *testing.T) {
	in := []Blind{
		{Tick: 300, VicIdx: 1, Dur: 64, AtkIdx: 5},
		{Tick: 100, VicIdx: 1, Dur: 96, AtkIdx: 5},  // out of order
		{Tick: 100, VicIdx: 2, Dur: 96, AtkIdx: 5},  // same tick, another player
		{Tick: 100, VicIdx: 1, Dur: 200, AtkIdx: 6}, // same tick and player: the longest wins
		{Tick: 100, VicIdx: 2, Dur: 10, AtkIdx: 7},  // same tick and player, shorter: dropped
		{Tick: 101, VicIdx: 1, Dur: 30, AtkIdx: 8},  // a tick later: another flashbang, kept
		{Tick: 200, VicIdx: 3, Dur: 0, AtkIdx: 5},   // lasts no tick
		{Tick: 200, VicIdx: 4, Dur: -3, AtkIdx: 5},  // negative
		{Tick: 300, VicIdx: 2, Dur: 1, AtkIdx: -1},  // unknown thrower
	}
	want := []Blind{
		{Tick: 100, VicIdx: 1, Dur: 200, AtkIdx: 6},
		{Tick: 100, VicIdx: 2, Dur: 96, AtkIdx: 5},
		{Tick: 101, VicIdx: 1, Dur: 30, AtkIdx: 8},
		{Tick: 300, VicIdx: 1, Dur: 64, AtkIdx: 5},
		{Tick: 300, VicIdx: 2, Dur: 1, AtkIdx: -1},
	}
	if got := normalizeBlinds(in); !reflect.DeepEqual(got, want) {
		t.Errorf("normalizeBlinds:\n got %v\nwant %v", got, want)
	}
	if got := normalizeBlinds(nil); len(got) != 0 {
		t.Errorf("normalizeBlinds(nil) = %v", got)
	}
}

func TestBlindJSON(t *testing.T) {
	r := Round{Flashes: []Blind{{Tick: 100, VicIdx: 2, Dur: 96, AtkIdx: -1}}}
	var got map[string]json.RawMessage
	b, _ := json.Marshal(r)
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if string(got["flashes"]) != "[[100,2,96,-1]]" {
		t.Errorf("flashes = %s", got["flashes"])
	}
	// A round without blind events has no key at all.
	got = nil
	b, _ = json.Marshal(Round{})
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["flashes"]; ok {
		t.Errorf("empty list was written: %s", b)
	}
}

func TestAddCsdemFlashes(t *testing.T) {
	// Two rounds whose numbers are not their positions. Round 7 has frames up to
	// tick 1064, round 8 up to tick 2064.
	const src = `{
		"players": [{"id": "111", "name": "a"}, {"id": "222", "name": "b"}, {"id": "333", "name": "c"}],
		"rounds": [{"n": 7}, {"n": 8}],
		"kills": [
			{"tick": 1040, "round": 7, "killer": "0", "victim": "222"},
			{"tick": 2050, "round": 8, "killer": "111", "victim": "333"}
		],
		"flashes": [
			{"tick": 1010, "round": 7, "attacker": "111", "victim": "222", "attacker_team": 2, "victim_team": 3, "duration_ns": 1500000000},
			{"tick": 1010, "round": 7, "attacker": "111", "victim": "111", "duration_ns": 250000000},
			{"tick": 1039, "round": 7, "attacker": "999", "victim": "222", "duration_ns": 5000000000},
			{"tick": 1040, "round": 7, "attacker": "111", "victim": "222", "duration_ns": 1000000000},
			{"tick": 1050, "round": 7, "attacker": "111", "victim": "222", "duration_ns": 1000000000},
			{"tick": 1050, "round": 7, "attacker": "111", "victim": "333", "duration_ns": 1000000},
			{"tick": 1060, "round": 7, "attacker": "111", "victim": "999", "duration_ns": 1000000000},
			{"tick": 1064, "round": 7, "attacker": "222", "victim": "333", "duration_ns": 1000000000},
			{"tick": 1065, "round": 7, "attacker": "222", "victim": "333", "duration_ns": 1000000000},
			{"tick": 1050, "round": 9, "attacker": "111", "victim": "333", "duration_ns": 1000000000},
			{"tick": 2010, "round": 8, "attacker": "333", "victim": "222", "duration_ns": 2000000000}
		]
	}`
	var m csdemMatch
	if err := json.Unmarshal([]byte(src), &m); err != nil {
		t.Fatal(err)
	}
	pidx := map[string]int{"111": 0, "222": 1, "333": 2}
	roundIdx := map[int]int{7: 0, 8: 1}
	alive := []PlayerState{{Idx: 0}, {Idx: 1}, {Idx: 2}}
	newRounds := func() []Round {
		return []Round{
			{Num: 7, Frames: []Frame{{Tick: 1000, Players: alive}, {Tick: 1064, Players: alive}}},
			{Num: 8, Frames: []Frame{{Tick: 2000, Players: alive}, {Tick: 2064, Players: alive}}},
		}
	}
	rounds := newRounds()
	addCsdemFlashes(&m, pidx, roundIdx, rounds)
	want := [][]Blind{
		{
			{Tick: 1010, VicIdx: 1, Dur: 96, AtkIdx: 0},
			{Tick: 1010, VicIdx: 0, Dur: 16, AtkIdx: 0},   // own flash
			{Tick: 1039, VicIdx: 1, Dur: 320, AtkIdx: -1}, // unknown thrower, a tick before dying
			// 1040 and 1050 on "222": already dead (also when the killer is unknown)
			{Tick: 1050, VicIdx: 2, Dur: 0, AtkIdx: 0}, // too short: dropped by normalizeBlinds
			// 1060: unknown victim
			{Tick: 1064, VicIdx: 2, Dur: 64, AtkIdx: 1}, // on the last frame
			// 1065: after the last frame; round 9: unknown round
		},
		{
			{Tick: 2010, VicIdx: 1, Dur: 128, AtkIdx: 2}, // "222" died in round 7 only
		},
	}
	for i := range rounds {
		if !reflect.DeepEqual(rounds[i].Flashes, want[i]) {
			t.Errorf("round %d:\n got %v\nwant %v", i, rounds[i].Flashes, want[i])
		}
	}

	// A round without frames takes none, and a file without the list adds nothing.
	rounds = newRounds()
	rounds[0].Frames = nil
	addCsdemFlashes(&m, pidx, roundIdx, rounds)
	if len(rounds[0].Flashes) != 0 || len(rounds[1].Flashes) != 1 {
		t.Errorf("round without frames: got %v and %v", rounds[0].Flashes, rounds[1].Flashes)
	}
	m.Flashes = nil
	rounds = newRounds()
	addCsdemFlashes(&m, pidx, roundIdx, rounds)
	if rounds[0].Flashes != nil || rounds[1].Flashes != nil {
		t.Errorf("no list: got %v and %v", rounds[0].Flashes, rounds[1].Flashes)
	}
}

func TestAddCsdemFlashesDead(t *testing.T) {
	// "111" is killed before the first frame and plays the round; "222" is dead in
	// the frame at 1032 with no kill on record; "333" is killed at 1040, between
	// two frames; "444" is in no frame.
	const src = `{
		"kills": [
			{"tick": 990, "round": 1, "killer": "111", "victim": "111"},
			{"tick": 1040, "round": 1, "killer": "111", "victim": "333"}
		],
		"flashes": [
			{"tick": 1010, "round": 1, "attacker": "222", "victim": "111", "duration_ns": 1000000000},
			{"tick": 1020, "round": 1, "attacker": "111", "victim": "222", "duration_ns": 1000000000},
			{"tick": 1036, "round": 1, "attacker": "111", "victim": "222", "duration_ns": 1000000000},
			{"tick": 1039, "round": 1, "attacker": "111", "victim": "333", "duration_ns": 1000000000},
			{"tick": 1044, "round": 1, "attacker": "111", "victim": "333", "duration_ns": 1000000000},
			{"tick": 1050, "round": 1, "attacker": "222", "victim": "111", "duration_ns": 1000000000},
			{"tick": 1060, "round": 1, "attacker": "111", "victim": "333", "duration_ns": 1000000000},
			{"tick": 1060, "round": 1, "attacker": "111", "victim": "444", "duration_ns": 1000000000}
		]
	}`
	var m csdemMatch
	if err := json.Unmarshal([]byte(src), &m); err != nil {
		t.Fatal(err)
	}
	frame := func(tick int, flags ...int) Frame {
		f := Frame{Tick: tick}
		for i, fl := range flags {
			f.Players = append(f.Players, PlayerState{Idx: i, Flags: fl})
		}
		return f
	}
	rounds := []Round{{Num: 1, FreezeEnd: 1000, Frames: []Frame{
		frame(1000, 0, 2, 2), frame(1016, 0, 2, 2), frame(1032, 0, 3, 2), frame(1048, 0, 3, 3), frame(1064, 0, 3, 3),
	}}}
	addCsdemFlashes(&m, map[string]int{"111": 0, "222": 1, "333": 2, "444": 3}, map[int]int{1: 0}, rounds)
	want := []Blind{
		{Tick: 1010, VicIdx: 0, Dur: 64, AtkIdx: 1}, // the kill at 990 is before the round's frames
		{Tick: 1020, VicIdx: 1, Dur: 64, AtkIdx: 0},
		// 1036 on "222": dead in the frame at 1032
		{Tick: 1039, VicIdx: 2, Dur: 64, AtkIdx: 0},
		// 1044 on "333": killed at 1040, after the frame at 1032
		{Tick: 1050, VicIdx: 0, Dur: 64, AtkIdx: 1},
		// 1060 on "333": dead in the frame at 1048; on "444": not in the frames, so not playing
	}
	if !reflect.DeepEqual(rounds[0].Flashes, want) {
		t.Errorf("got %v\nwant %v", rounds[0].Flashes, want)
	}
}

func TestFixBlindThrowers(t *testing.T) {
	gs := []Grenade{
		{StartTick: 100, Type: 1, ThrowerIdx: 3},
		{StartTick: 100, Type: 2, ThrowerIdx: 9}, // not a flashbang
		{StartTick: 200, Type: 1, ThrowerIdx: 4},
		{StartTick: 200, Type: 1, ThrowerIdx: 5}, // two throwers on one tick
		{StartTick: 300, Type: 1, ThrowerIdx: -1},
		{StartTick: 400, Type: 1, ThrowerIdx: 6},
		{StartTick: 400, Type: 1, ThrowerIdx: 6}, // the same thrower twice
	}
	bs := []Blind{
		{Tick: 100, VicIdx: 1, Dur: 64, AtkIdx: 7},  // the one flashbang on the tick wins
		{Tick: 100, VicIdx: 2, Dur: 64, AtkIdx: -1}, // also over an unknown thrower
		{Tick: 101, VicIdx: 1, Dur: 64, AtkIdx: 7},  // no flashbang on the tick
		{Tick: 200, VicIdx: 1, Dur: 64, AtkIdx: 7},  // two candidates
		{Tick: 300, VicIdx: 1, Dur: 64, AtkIdx: 7},  // unknown thrower of the flashbang
		{Tick: 400, VicIdx: 1, Dur: 64, AtkIdx: 7},
	}
	want := []int{3, 3, 7, 7, 7, 6}
	fixBlindThrowers(bs, gs)
	for i, b := range bs {
		if b.AtkIdx != want[i] {
			t.Errorf("event %d: thrower %d, want %d", i, b.AtkIdx, want[i])
		}
	}
	fixBlindThrowers(nil, gs)
	fixBlindThrowers(bs, nil)
}

func TestCsdemToDemoDataFlashes(t *testing.T) {
	m := &csdemMatch{
		Players: []csdemPlayer{{SteamID: "111"}, {SteamID: "222"}},
		Rounds:  []csdemRound{{Number: 3, FreezeEndTick: 1000}},
		Flashes: []csdemFlash{
			{Tick: 1050, Round: 3, Attacker: "111", Victim: "222", DurationNS: 2e9},
			{Tick: 1020, Round: 3, Attacker: "222", Victim: "111", DurationNS: 5e8},
			{Tick: 1030, Round: 3, Attacker: "222", Victim: "111", DurationNS: 1e6}, // lasts no tick
		},
	}
	for i := 0; i < 5; i++ {
		m.Frames = append(m.Frames, csdemFrame{Tick: 1000 + 16*i, Round: 3, States: []csdemPlayerState{{Idx: 0}, {Idx: 1, Flags: 2}}})
	}
	want := []Blind{{Tick: 1020, VicIdx: 0, Dur: 32, AtkIdx: 1}, {Tick: 1050, VicIdx: 1, Dur: 128, AtkIdx: 0}}
	d := csdemToDemoData(m)
	if len(d.Rounds) != 1 || !reflect.DeepEqual(d.Rounds[0].Flashes, want) {
		t.Fatalf("got %+v, want one round with %v", d.Rounds, want)
	}

	m.Flashes = nil // a file without the list
	d = csdemToDemoData(m)
	if len(d.Rounds) != 1 || len(d.Rounds[0].Flashes) != 0 {
		t.Fatalf("no list: got %+v", d.Rounds)
	}
}

// testRound builds a round with enough frames in which the listed players are
// on each side, all alive and holding weapon.
func testRound(num int, winner string, ct, tr []int, weapon string) Round {
	r := Round{Num: num, Winner: winner}
	for f := 0; f < 5; f++ {
		fr := Frame{Tick: 1000*num + 16*f}
		for _, i := range ct {
			fr.Players = append(fr.Players, PlayerState{Idx: i, Flags: 0, HP: 100, Weapon: weapon})
		}
		for _, i := range tr {
			fr.Players = append(fr.Players, PlayerState{Idx: i, Flags: 2, HP: 100, Weapon: weapon})
		}
		r.Frames = append(r.Frames, fr)
	}
	return r
}

func TestNormalizeScores(t *testing.T) {
	a := []int{0, 1, 2, 3, 4} // team A
	b := []int{5, 6, 7, 8, 9} // team B
	// spec of one round: which team plays CT ('a' or 'b'), and who wins ('a', 'b' or '-').
	type spec struct {
		ct, win byte
		mod     func(r *Round)
	}
	rep := func(n int, s spec) []spec {
		out := make([]spec, n)
		for i := range out {
			out[i] = s
		}
		return out
	}
	cat := func(parts ...[]spec) []spec {
		var out []spec
		for _, p := range parts {
			out = append(out, p...)
		}
		return out
	}
	knife := func(r *Round) {
		for f := range r.Frames {
			for p := range r.Frames[f].Players {
				r.Frames[f].Players[p].Weapon = "Knife"
			}
		}
		r.Frames[0].Players[0].Weapon = "" // weapon switch in progress
	}
	build := func(firstNum int, specs []spec) *DemoData {
		d := &DemoData{}
		for i, s := range specs {
			ct, tr := a, b
			if s.ct == 'b' {
				ct, tr = b, a
			}
			w := ""
			if s.win != '-' {
				w = "T"
				if s.win == s.ct {
					w = "CT"
				}
			}
			r := testRound(firstNum+i, w, ct, tr, "AK-47")
			r.CTScore, r.TScore = 99, 99 // must be overwritten
			if s.mod != nil {
				s.mod(&r)
			}
			d.Rounds = append(d.Rounds, r)
		}
		return d
	}
	type score struct{ ct, t int }

	tests := []struct {
		name      string
		firstNum  int
		specs     []spec
		wantSwaps []int // indexes of rounds with Swap
		wantKnife []int // indexes of rounds with Knife
		wantVoid  []int // indexes of rounds with Void
		wantLast  score // CTScore, TScore of the last round
		check     func(t *testing.T, d *DemoData)
	}{
		{
			name:      "regulation",
			firstNum:  1,
			specs:     cat(rep(8, spec{ct: 'a', win: 'a'}), rep(4, spec{ct: 'a', win: 'b'}), rep(5, spec{ct: 'b', win: 'a'})),
			wantSwaps: []int{12},
			wantLast:  score{4, 12}, // B plays CT with 4, A plays T with 12 before its 13th
			check: func(t *testing.T, d *DemoData) {
				if r := d.Rounds[0]; r.CTScore != 0 || r.TScore != 0 {
					t.Errorf("first round starts at %d-%d", r.CTScore, r.TScore)
				}
				if r := d.Rounds[11]; r.CTScore != 8 || r.TScore != 3 {
					t.Errorf("round before the swap: %d-%d, want 8-3", r.CTScore, r.TScore)
				}
				if r := d.Rounds[12]; r.CTScore != 4 || r.TScore != 8 {
					t.Errorf("round after the swap: %d-%d, want 4-8", r.CTScore, r.TScore)
				}
			},
		},
		{
			name:     "overtime",
			firstNum: 1,
			specs: cat(
				rep(6, spec{ct: 'a', win: 'a'}), rep(6, spec{ct: 'a', win: 'b'}), // 6-6
				rep(6, spec{ct: 'b', win: 'a'}), rep(6, spec{ct: 'b', win: 'b'}), // 12-12
				rep(3, spec{ct: 'b', win: 'a'}), // overtime, no swap at its start
				rep(3, spec{ct: 'a', win: 'b'}), // 15-15
				rep(3, spec{ct: 'a', win: 'a'}), // second overtime
				rep(1, spec{ct: 'b', win: 'a'}), // 19-15
			),
			wantSwaps: []int{12, 27, 33},
			wantLast:  score{15, 18},
		},
		{
			name:      "knife round followed by a swap",
			firstNum:  1,
			specs:     cat([]spec{{ct: 'b', win: 'a', mod: knife}}, rep(12, spec{ct: 'a', win: 'a'}), rep(2, spec{ct: 'b', win: 'b'})),
			wantSwaps: []int{1, 13},
			wantKnife: []int{0},
			wantLast:  score{1, 12},
			check: func(t *testing.T, d *DemoData) {
				if r := d.Rounds[1]; r.CTScore != 0 || r.TScore != 0 {
					t.Errorf("first live round starts at %d-%d", r.CTScore, r.TScore)
				}
			},
		},
		{
			name:      "knife round without a swap",
			firstNum:  1,
			specs:     cat([]spec{{ct: 'a', win: 'b', mod: knife}}, rep(12, spec{ct: 'a', win: 'b'}), rep(1, spec{ct: 'b', win: 'b'})),
			wantSwaps: []int{13},
			wantKnife: []int{0},
			wantLast:  score{12, 0},
		},
		{
			name:     "only a leading round can be a knife round",
			firstNum: 1,
			specs:    []spec{{ct: 'a', win: 'a'}, {ct: 'a', win: 'a', mod: knife}, {ct: 'a', win: 'b'}},
			wantLast: score{2, 0},
		},
		{
			name:      "part of a match with late round numbers",
			firstNum:  8,
			specs:     cat(rep(3, spec{ct: 'a', win: 'a'}), rep(2, spec{ct: 'a', win: 'b'}), rep(4, spec{ct: 'b', win: 'b'})),
			wantSwaps: []int{5},
			wantLast:  score{5, 3},
		},
		{
			name:     "missing players and a substitute",
			firstNum: 1,
			specs: cat(
				rep(2, spec{ct: 'a', win: 'a'}),
				[]spec{{ct: 'a', win: 'b', mod: func(r *Round) { // 9 players
					for f := range r.Frames {
						r.Frames[f].Players = r.Frames[f].Players[1:]
					}
				}}},
				[]spec{{ct: 'b', win: 'a', mod: func(r *Round) { // 8 players, one of them new, sides swapped
					for f := range r.Frames {
						ps := r.Frames[f].Players[2:]
						ps[0].Idx = 10
						r.Frames[f].Players = ps
					}
				}}},
				rep(2, spec{ct: 'b', win: 'b'}),
			),
			wantSwaps: []int{3},
			wantLast:  score{2, 3},
		},
		{
			name:     "round with half the players on swapped sides",
			firstNum: 1,
			specs: cat(
				rep(3, spec{ct: 'a', win: 'a'}),
				[]spec{{ct: 'b', win: 'b', mod: func(r *Round) { // restart: 5 players, not a real round
					for f := range r.Frames {
						r.Frames[f].Players = r.Frames[f].Players[3:8]
					}
				}}},
				rep(2, spec{ct: 'a', win: 'b'}),
			),
			wantVoid: []int{3},
			wantLast: score{3, 1},
		},
		{
			name:     "rounds marked void by the caller",
			firstNum: 1,
			specs: cat(
				[]spec{{ct: 'b', win: 'a', mod: func(r *Round) { knife(r); r.Void = true }}}, // a knife round is never void
				rep(2, spec{ct: 'a', win: 'a'}),
				[]spec{{ct: 'a', win: 'b', mod: func(r *Round) { r.Void = true }}}, // replayed in the next round
				rep(2, spec{ct: 'a', win: 'a'}),
			),
			wantSwaps: []int{1},
			wantKnife: []int{0},
			wantVoid:  []int{3},
			wantLast:  score{3, 0},
		},
		{
			name:     "round without a winner",
			firstNum: 1,
			specs:    []spec{{ct: 'a', win: 'a'}, {ct: 'a', win: '-'}, {ct: 'a', win: 'b'}},
			wantLast: score{1, 0},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := build(tc.firstNum, tc.specs)
			normalizeScores(d)
			var swaps, knives, voids []int
			for i, r := range d.Rounds {
				if r.Swap {
					swaps = append(swaps, i)
				}
				if r.Knife {
					knives = append(knives, i)
				}
				if r.Void {
					voids = append(voids, i)
				}
			}
			if !reflect.DeepEqual(swaps, tc.wantSwaps) {
				t.Errorf("swaps at %v, want %v", swaps, tc.wantSwaps)
			}
			if !reflect.DeepEqual(knives, tc.wantKnife) {
				t.Errorf("knife rounds at %v, want %v", knives, tc.wantKnife)
			}
			if !reflect.DeepEqual(voids, tc.wantVoid) {
				t.Errorf("void rounds at %v, want %v", voids, tc.wantVoid)
			}
			last := d.Rounds[len(d.Rounds)-1]
			if got := (score{last.CTScore, last.TScore}); got != tc.wantLast {
				t.Errorf("last round starts at %v, want %v", got, tc.wantLast)
			}
			if tc.check != nil {
				tc.check(t, d)
			}
		})
	}

	normalizeScores(&DemoData{}) // no rounds: must not panic
}
