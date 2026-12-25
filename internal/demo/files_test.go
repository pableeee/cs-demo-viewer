package demo

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// These tests open real files. testdata/README.md says where they come from and what they
// do not have.

const (
	demFixture  = "testdata/nuke-round.dem.gz"
	raw2Archive = "testdata/nuke-round.csraw2.tar"
)

func demBytes(t *testing.T) []byte {
	t.Helper()
	f, err := os.Open(demFixture)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func parseDem(t *testing.T) *DemoData {
	t.Helper()
	d, err := Parse(bytes.NewReader(demBytes(t)))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func loadRaw2(t *testing.T) *DemoData {
	t.Helper()
	d, err := LoadCSRaw2(raw2Archive)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func playerName(d *DemoData, i int) string {
	if i < 0 {
		return "-"
	}
	return d.Players[i].Name
}

// checkNukeRound checks what both formats must say about the round.
func checkNukeRound(t *testing.T, d *DemoData) {
	t.Helper()
	if d.MapName != "de_nuke" || len(d.Players) != 10 || len(d.Stats) != 10 || len(d.Rounds) != 1 {
		t.Fatalf("map %q, %d players, %d stats, %d rounds; want de_nuke, 10, 10, 1",
			d.MapName, len(d.Players), len(d.Stats), len(d.Rounds))
	}
	r := d.Rounds[0]
	if r.Num != 1 || r.Winner != "T" || r.FreezeEnd != 14755 || r.Knife || r.Void || r.CTScore != 0 || r.TScore != 0 {
		t.Errorf("round %d won by %q, freeze end %d, knife %v, void %v, score %d-%d",
			r.Num, r.Winner, r.FreezeEnd, r.Knife, r.Void, r.CTScore, r.TScore)
	}

	// 14768 is the first multiple of SampleTicks after the freeze time; the last frame is
	// the end of the round.
	if n := len(r.Frames); n != 201 || r.Frames[0].Tick != 14768 || r.Frames[n-1].Tick != 17956 {
		t.Fatalf("%d frames from %d to %d, want 201 from 14768 to 17956", n, r.Frames[0].Tick, r.Frames[n-1].Tick)
	}
	var states []string
	for _, p := range r.Frames[0].Players {
		// Flags: 2 = T, 4 = has the bomb, 8 = kevlar.
		states = append(states, fmt.Sprintf("%s flags=%d hp=%d at %d,%d,%d %s $%d",
			playerName(d, p.Idx), p.Flags, p.HP, p.X, p.Y, p.Z, p.Weapon, p.Money))
	}
	slices.Sort(states)
	wantLines(t, "first frame", states, []string{
		"-Cr1t1cal flags=10 hp=100 at -1947,-1102,-416 Knife $150",
		"BISHAASH flags=14 hp=100 at -1791,-1034,-416 C4 $150",
		"ClarioNNNN flags=0 hp=100 at 2585,-344,-352 Knife $800",
		"FuRyy- flags=8 hp=100 at 2504,-344,-352 Knife $150",
		"HammyS1337X- flags=2 hp=100 at -1808,-1089,-416 Glock-18 $800",
		"ZoRoBeast flags=0 hp=100 at 2552,-424,-352 USP-S $800",
		"cARL- flags=10 hp=100 at -1874,-1093,-416 Knife $150",
		"high_sensei flags=8 hp=100 at 2584,-504,-352 Knife $150",
		"iBaaaaaaad flags=8 hp=100 at 2493,-503,-343 Decoy Grenade $100",
		"rayaN-_- flags=10 hp=100 at -1832,-1160,-416 Decoy Grenade $100",
	})
	var alive []string
	for _, p := range r.Frames[len(r.Frames)-1].Players {
		if p.Flags&1 == 0 {
			alive = append(alive, playerName(d, p.Idx))
		} else if p.HP != 0 {
			t.Errorf("%s is dead with %d HP", playerName(d, p.Idx), p.HP)
		}
	}
	slices.Sort(alive)
	wantLines(t, "alive at the end", alive, []string{"-Cr1t1cal", "BISHAASH", "rayaN-_-"})

	var kills []string
	for _, k := range r.Kills {
		kills = append(kills, fmt.Sprintf("%d %s %s %s hs=%v %d,%d -> %d,%d assist %s", k.Tick,
			playerName(d, k.AtkIdx), k.Weapon, playerName(d, k.VicIdx), k.HS, k.AtkX, k.AtkY, k.VicX, k.VicY,
			playerName(d, k.AssisterIdx)))
	}
	wantLines(t, "kills", kills, []string{
		"16445 iBaaaaaaad USP-S cARL- hs=true 364,-1350 -> -300,-1055 assist -",
		"16635 rayaN-_- Glock-18 iBaaaaaaad hs=true 149,-1220 -> 384,-1345 assist -",
		"16669 HammyS1337X- Glock-18 ClarioNNNN hs=true 362,-804 -> 869,-383 assist -",
		"16669 FuRyy- USP-S HammyS1337X- hs=true 875,-314 -> 362,-804 assist -",
		"16710 -Cr1t1cal Glock-18 FuRyy- hs=false 386,-820 -> 920,-311 assist -",
		"17251 BISHAASH Glock-18 high_sensei hs=true 429,-1360 -> 1065,-356 assist -",
		"17956 ZoRoBeast World ZoRoBeast hs=false 2552,-424 -> 2552,-424 assist -", // left the server
	})

	var plant []BombAction
	for _, b := range r.Bomb {
		if b.Action < 5 { // drops and pickups are worked out differently from each format
			plant = append(plant, b)
		}
	}
	if want := []BombAction{{17434, 0, 715, -771, "A"}, {17634, 1, 715, -771, "A"}}; !reflect.DeepEqual(plant, want) {
		t.Errorf("bomb = %v, want %v", plant, want)
	}

	var nades []string
	for _, g := range r.Grenades {
		nades = append(nades, fmt.Sprintf("type %d %d-%d at %d,%d by %s", g.Type, g.StartTick, g.EndTick, g.X, g.Y, playerName(d, g.ThrowerIdx)))
	}
	wantLines(t, "grenades", nades, []string{
		"type 2 16352-0 at 234,-1245 by cARL-",
		"type 5 16500-17652 at 646,-1521 by cARL-",
	})
	if len(r.Trails) != 2 || r.Trails[0].StartTick != 16248 || r.Trails[1].StartTick != 16376 {
		t.Errorf("trails = %+v, want throws at 16248 and 16376", r.Trails)
	}
	for _, tr := range r.Trails {
		if playerName(d, tr.ThrowerIdx) != "cARL-" || len(tr.Points) < 2 || len(tr.Points) > 82 {
			t.Errorf("throw at %d by %s with %d points", tr.StartTick, playerName(d, tr.ThrowerIdx), len(tr.Points))
		}
	}
	if len(r.Shots) != 36 {
		t.Errorf("%d shots, want 36", len(r.Shots))
	}

	var stats []string
	for i, s := range d.Stats {
		stats = append(stats, fmt.Sprintf("%s %+v", playerName(d, i), s))
	}
	slices.Sort(stats)
	wantLines(t, "stats", stats, []string{
		"-Cr1t1cal {K:1 D:0 HS:0 DMG:106 R:1}",
		"BISHAASH {K:1 D:0 HS:1 DMG:160 R:1}",
		"ClarioNNNN {K:0 D:1 HS:0 DMG:15 R:1}",
		"FuRyy- {K:1 D:1 HS:1 DMG:121 R:1}",
		"HammyS1337X- {K:1 D:1 HS:1 DMG:108 R:1}",
		"ZoRoBeast {K:1 D:1 HS:0 DMG:0 R:1}",
		"cARL- {K:0 D:1 HS:0 DMG:1 R:1}",
		"high_sensei {K:0 D:1 HS:0 DMG:0 R:1}",
		"iBaaaaaaad {K:1 D:1 HS:1 DMG:154 R:1}",
		"rayaN-_- {K:1 D:0 HS:1 DMG:110 R:1}",
	})
}

func wantLines(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n  %s\nwant:\n  %s", what, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func TestParseDemFile(t *testing.T) {
	d := parseDem(t)
	checkNukeRound(t, d)
	var bomb []int
	for _, b := range d.Rounds[0].Bomb {
		bomb = append(bomb, b.Action)
	}
	if want := []int{5, 6, 5, 6, 5, 6, 0, 1}; !slices.Equal(bomb, want) {
		t.Errorf("bomb actions = %v, want %v", bomb, want)
	}
}

func TestLoadCSRaw2File(t *testing.T) {
	checkNukeRound(t, loadRaw2(t))
}

// Both files are the same round, so the players must be in the same place all along.
func TestDemAndCSRaw2Agree(t *testing.T) {
	da, db := parseDem(t), loadRaw2(t)
	a, b := da.Rounds[0], db.Rounds[0]
	if len(a.Frames) != len(b.Frames) {
		t.Fatalf("%d and %d frames", len(a.Frames), len(b.Frames))
	}
	for i := range a.Frames {
		if a.Frames[i].Tick != b.Frames[i].Tick {
			t.Fatalf("frame %d at %d and %d", i, a.Frames[i].Tick, b.Frames[i].Tick)
		}
		byName := map[string]PlayerState{}
		for _, p := range b.Frames[i].Players {
			byName[playerName(db, p.Idx)] = p
		}
		for _, p := range a.Frames[i].Players {
			q, ok := byName[playerName(da, p.Idx)]
			// The archive is sampled at 16 Hz: 4 ticks at full speed are about 16 units.
			if !ok || p.Flags&3 != q.Flags&3 || iabs(p.X-q.X) > 24 || iabs(p.Y-q.Y) > 24 {
				t.Fatalf("tick %d, %s: %+v in the .dem, %+v in the archive", a.Frames[i].Tick, playerName(da, p.Idx), p, q)
			}
		}
	}
}

func TestParseBadDem(t *testing.T) {
	dem := demBytes(t)
	damaged := bytes.Clone(dem)
	for i := len(dem) / 2; i < len(dem)/2+4096; i++ {
		damaged[i] ^= 0xff
	}
	for name, in := range map[string][]byte{
		"cut short":  dem[:len(dem)/2],
		"CS:GO demo": append([]byte("HL2DEMO\x00"), dem[8:]...),
		"not a demo": []byte("this is just some text, not a demo"),
		"empty":      nil,
		"damaged":    damaged,
	} {
		if d, err := Parse(bytes.NewReader(in)); err == nil {
			t.Errorf("%s: no error, %d rounds", name, len(d.Rounds))
		}
	}
}

// editRaw2 writes a copy of the archive with some files replaced, or left out if nil.
func editRaw2(t *testing.T, edit map[string][]byte) string {
	t.Helper()
	in, err := os.ReadFile(raw2Archive)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	tr, tw := tar.NewReader(bytes.NewReader(in)), tar.NewWriter(&buf)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		if b, ok := edit[h.Name]; ok {
			if b == nil {
				continue
			}
			body = b
		}
		if err := tw.WriteHeader(&tar.Header{Name: h.Name, Mode: 0o644, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "edited.csraw2.tar")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadBadCSRaw2(t *testing.T) {
	if _, err := LoadCSRaw2(filepath.Join(t.TempDir(), "missing.csraw2.tar")); err == nil {
		t.Error("missing file: no error")
	}
	if _, err := LoadCSRaw2(demFixture); err == nil {
		t.Error("not a tar: no error")
	}
	for want, edit := range map[string]map[string][]byte{
		"kills.parquet":               {"kills.parquet": []byte("not parquet at all")},
		"missing header.json":         {"header.json": nil},
		"unsupported csraw version 3": {"header.json": []byte(`{"csraw_version": 3}`)},
	} {
		if _, err := LoadCSRaw2(editRaw2(t, edit)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error = %v, want %q", err, want)
		}
	}
	// A stream the archive does not have is empty, not an error.
	d, err := LoadCSRaw2(editRaw2(t, map[string][]byte{"weapon_fires.parquet": nil}))
	if err != nil || len(d.Rounds) != 1 || len(d.Rounds[0].Shots) != 0 {
		t.Errorf("without weapon_fires: %v", err)
	}
}

// writeUnified writes a .csdem.gz with a six-frame round. There is no real one at hand: the
// tool that wrote this format is gone, so the JSON here follows its schema.
func writeUnified(t *testing.T, version int) string {
	t.Helper()
	var frames []any
	for i := range 6 {
		frames = append(frames, map[string]any{"tick": 100 + 16*i, "round": 1, "p": []any{
			[]any{0, 2 | 4, 100, 10 * i, 20, 30, 90, "AK-47", 1 | 2<<2, 3200},
			[]any{1, 8 | 16, 80, -10 * i, -20, -30, 270, "M4A4", 0, 150},
		}})
	}
	b, err := json.Marshal(map[string]any{"version": version, "tier": "test", "match": map[string]any{
		"map":     "de_mirage",
		"players": []any{map[string]any{"id": "11", "name": "tee"}, map[string]any{"id": "22", "name": "ceetee"}},
		"rounds":  []any{map[string]any{"n": 1, "freeze_end_tick": 100, "winner": 2}},
		"frames":  frames,
		"kills": []any{map[string]any{"tick": 170, "round": 1, "killer": "11", "victim": "22", "weapon": "AK-47",
			"hs": true, "through_smoke": true, "kx": 50, "ky": 20, "vx": -50, "vy": -20}},
		"bombs":    []any{map[string]any{"tick": 150, "round": 1, "action": 1, "x": 1, "y": 2, "site": "B"}},
		"grenades": []any{map[string]any{"t0": 120, "t1": 1272, "round": 1, "type": 5, "x": 7, "y": 8, "thrower": 0}},
		"trails":   []any{map[string]any{"t0": 104, "t1": 120, "round": 1, "type": 5, "thrower": 0, "pts": [][3]int{{0, 1, 2}, {16, 7, 8}}}},
		"shots":    []any{map[string]any{"tick": 168, "round": 1, "i": 0}},
		"flashes":  []any{map[string]any{"tick": 130, "round": 1, "attacker": "11", "victim": "22", "duration_ns": 2e9}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	gz.Write(b)
	gz.Close()
	path := filepath.Join(t.TempDir(), "match.csdem.gz")
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadUnifiedFile(t *testing.T) {
	d, err := LoadUnified(writeUnified(t, 1))
	if err != nil {
		t.Fatal(err)
	}
	if d.MapName != "de_mirage" || len(d.Players) != 2 || len(d.Rounds) != 1 || len(d.Rounds[0].Frames) != 6 {
		t.Fatalf("read %+v", d)
	}
	r := d.Rounds[0]
	for what, c := range map[string][2]any{
		"state":    {r.Frames[1].Players[0], PlayerState{0, 6, 100, 10, 20, 30, 90, "AK-47", 9, 3200}},
		"kills":    {r.Kills, []Kill{{Tick: 170, AtkIdx: 0, VicIdx: 1, Weapon: "AK-47", HS: true, ThroughSmoke: true, AtkX: 50, AtkY: 20, VicX: -50, VicY: -20, AssisterIdx: -1}}},
		"bomb":     {r.Bomb, []BombAction{{150, 1, 1, 2, "B"}}},
		"grenades": {r.Grenades, []Grenade{{120, 1272, 5, 7, 8, 0}}},
		"trails":   {r.Trails, []GrenadeTrail{{104, 120, 5, 0, [][3]int{{0, 1, 2}, {16, 7, 8}}}}},
		"shots":    {r.Shots, []Shot{{168, 0}}},
		"flashes":  {r.Flashes, []Blind{{130, 1, 128, 0}}},
		"winner":   {r.Winner, "T"},
	} {
		if !reflect.DeepEqual(c[0], c[1]) {
			t.Errorf("%s = %+v, want %+v", what, c[0], c[1])
		}
	}
}

func TestLoadBadUnified(t *testing.T) {
	if _, err := LoadUnified(writeUnified(t, 2)); err == nil || !strings.Contains(err.Error(), "unsupported version 2") {
		t.Errorf("error = %v, want unsupported version 2", err)
	}
	if _, err := LoadUnified(raw2Archive); err == nil {
		t.Error("not a gzip file: no error")
	}
}
