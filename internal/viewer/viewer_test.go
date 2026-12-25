package viewer

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"io"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/pable/cs-demo-viewer/internal/demo"
	"github.com/pable/cs-demo-viewer/internal/maps"
)

// page renders d the way cmd/demoview does.
func page(t *testing.T, d *demo.DemoData) string {
	t.Helper()
	meta, ok := maps.GetMeta(d.MapName)
	if !ok {
		t.Fatalf("no map %q", d.MapName)
	}
	radar, err := maps.RadarPNG(d.MapName)
	if err != nil {
		t.Fatal(err)
	}
	lower, hasLower := maps.GetLower(d.MapName)
	var radarLower []byte
	if hasLower {
		if radarLower, err = maps.RadarPNGLower(d.MapName); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if err := Write(&buf, d, meta, radar, radarLower, lower, hasLower); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

// nukeRound is the real round in the demo package's test files.
func nukeRound(t *testing.T) *demo.DemoData {
	t.Helper()
	d, err := demo.LoadCSRaw2("../demo/testdata/nuke-round.csraw2.tar")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// madeUpMatch is a match on a map with one level that has what the real round lacks: several
// rounds, a side swap, a knife and a void round, every grenade type, blinded players, a defuse,
// an explosion, an AWP, every kill icon and names that need escaping.
func madeUpMatch() *demo.DemoData {
	d := &demo.DemoData{MapName: "de_mirage"}
	for _, n := range []string{"<b>tee</b>", `quo"te'`, "日本語の長い名前です", "four", "five", "six", "seven", "eight", "nine", ""} {
		d.Players = append(d.Players, demo.PlayerInfo{ID: "7656119800000000" + string(rune('0'+len(d.Players))), Name: n})
		d.Stats = append(d.Stats, demo.PlayerStat{K: 1, D: 1, HS: 1, DMG: 100, R: 8})
	}
	for n := 1; n <= 8; n++ {
		t0 := n * 10000
		r := demo.Round{Num: n, FreezeEnd: t0, Winner: "T", CTScore: n / 2, TScore: n / 3,
			Knife: n == 1, Void: n == 3, Swap: n == 2 || n == 6}
		if n%2 == 0 {
			r.Winner = "CT"
		}
		for f := range 81 { // 20 s
			frame := demo.Frame{Tick: t0 + f*demo.SampleTicks}
			for p := range d.Players {
				s := demo.PlayerState{Idx: p, HP: 100 - p, X: -500 + 100*p + 5*f, Y: -1000 + 8*f, Z: -160,
					Yaw: (f * 9) % 360, Weapon: "AK-47", Utility: 63 &^ 8, Money: 16000}
				if (p < 5) == (n < 6) {
					s.Flags = 2
				}
				if p%5 == 0 {
					s.Weapon, s.Flags = "AWP", s.Flags|8|16
				}
				if p%5 == 1 && s.Flags&2 != 0 && f < 40 {
					s.Flags |= 4
				}
				if p == 9 && f >= 30 {
					s.Flags, s.HP, s.Weapon = s.Flags&2|1, 0, ""
				}
				frame.Players = append(frame.Players, s)
			}
			r.Frames = append(r.Frames, frame)
		}
		r.Kills = []demo.Kill{
			{Tick: t0 + 480, AtkIdx: 0, VicIdx: 9, Weapon: "AWP", HS: true, AtkX: -350, AtkY: -760, VicX: 550, VicY: -760,
				AssisterIdx: 1, FlashAssist: true, NoScope: true, ThroughSmoke: true, AttackerBlind: true, Wallbang: true},
			{Tick: t0 + 600, AtkIdx: 5, VicIdx: 5, Weapon: "World", AssisterIdx: -1},
			{Tick: t0 + 610, AtkIdx: 2, VicIdx: 1, Weapon: "Molotov", AssisterIdx: 3},
			{Tick: t0 + 620, AtkIdx: 6, VicIdx: 2, Weapon: "A weapon with no icon", AssisterIdx: -1},
		}
		for typ := range 6 {
			end := 0
			if typ != 1 && typ != 2 {
				end = t0 + 700
			}
			r.Grenades = append(r.Grenades, demo.Grenade{StartTick: t0 + 200 + typ, EndTick: end, Type: typ, X: 100 * typ, Y: -900, ThrowerIdx: typ})
			r.Trails = append(r.Trails, demo.GrenadeTrail{StartTick: t0 + 100, EndTick: t0 + 200 + typ, Type: typ,
				ThrowerIdx: typ, Points: [][3]int{{0, -400, -990}, {50, 0, -950}, {100 + typ, 100 * typ, -900}}})
		}
		// One player throws one of each kind, so that the stacked views have repeats.
		for typ := range 4 {
			r.Grenades = append(r.Grenades, demo.Grenade{StartTick: t0 + 300, EndTick: t0 + 800, Type: typ, X: -300, Y: -800 + 200*typ, ThrowerIdx: 0})
			r.Trails = append(r.Trails, demo.GrenadeTrail{StartTick: t0 + 250, EndTick: t0 + 300, Type: typ,
				Points: [][3]int{{0, -400, -900}, {50, -300, -800 + 200*typ}}})
		}
		r.Grenades = append(r.Grenades, demo.Grenade{StartTick: t0 + 500, Type: 2, ThrowerIdx: -1})
		r.Flashes = []demo.Blind{{Tick: t0 + 201, VicIdx: 3, Dur: 300, AtkIdx: 9}, {Tick: t0 + 220, VicIdx: 9, Dur: 20, AtkIdx: -1}}
		r.Shots = []demo.Shot{{Tick: t0 + 478, PIdx: 0}, {Tick: t0 + 606, PIdx: 2}}
		r.Dmg = [][2]int{{0, 100}, {2, 40}}
		r.Bomb = []demo.BombAction{{Tick: t0, Action: 6, X: -400, Y: -1000}, {Tick: t0 + 300, Action: 5, X: -300, Y: -900},
			{Tick: t0 + 400, Action: 6, X: -300, Y: -900}, {Tick: t0 + 640, Action: 0, X: -300, Y: -2100, Site: "A"},
			{Tick: t0 + 840, Action: 1, X: -300, Y: -2100, Site: "A"}, {Tick: t0 + 900, Action: 2, X: -300, Y: -2100, Site: "A"},
			{Tick: t0 + 1100, Action: 3 + n%2, X: -300, Y: -2100, Site: "A"}}
		if n%4 == 0 { // no plant
			r.Bomb = r.Bomb[:3]
		}
		d.Rounds = append(d.Rounds, r)
	}
	return d
}

var payload = regexp.MustCompile(`const DEMO_GZ = "([^"]*)";`)

// decode reads back the data in a page.
func decode(t *testing.T, html string) map[string]any {
	t.Helper()
	m := payload.FindStringSubmatch(html)
	if m == nil {
		t.Fatal("no DEMO_GZ in the page")
	}
	gz, err := gzip.NewReader(base64.NewDecoder(base64.StdEncoding, strings.NewReader(m[1])))
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestWrite(t *testing.T) {
	html := page(t, nukeRound(t))
	if strings.Contains(html, "INJECT_DATA") {
		t.Error("the placeholder is still in the page")
	}
	if !strings.HasPrefix(html, "<!DOCTYPE html>") || !strings.HasSuffix(strings.TrimSpace(html), "</html>") {
		t.Error("not a whole HTML document")
	}
	v := decode(t, html)
	if v["map"] != "de_nuke" || v["has_lower"] != true || len(v["players"].([]any)) != 10 || len(v["stats"].([]any)) != 10 {
		t.Errorf("map %v, lower %v, %d players", v["map"], v["has_lower"], len(v["players"].([]any)))
	}
	for _, k := range []string{"radar", "radar_lower"} {
		if s, _ := v[k].(string); !strings.HasPrefix(s, "data:image/png;base64,") || len(s) < 10000 {
			t.Errorf("%s is not an image", k)
		}
	}
	// The template reads these arrays by position.
	r := v["rounds"].([]any)[0].(map[string]any)
	state := r["frames"].([]any)[0].(map[string]any)["p"].([]any)[1]
	if want := []any{1., 0., 100., 2552., -424., -352., 207., "USP-S", 0., 800.}; !slices.Equal(state.([]any), want) {
		t.Errorf("player state = %v, want %v", state, want)
	}
	kill := r["kills"].([]any)[1]
	if want := []any{16635., 3., 4., "Glock-18", 1., 149., -1220., 384., -1345., -1., 0., 0., 0., 0., 0.}; !slices.Equal(kill.([]any), want) {
		t.Errorf("kill = %v, want %v", kill, want)
	}
}

func TestWriteOneLevel(t *testing.T) {
	v := decode(t, page(t, madeUpMatch()))
	if v["has_lower"] != false || v["radar_lower"] != "" {
		t.Error("a map with one level has a lower radar")
	}
}
