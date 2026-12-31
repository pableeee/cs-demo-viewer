package demo

import (
	"testing"

	"github.com/pableeee/csraw"
)

// raw2Fixture is a one-round match: T slot 0 carries the bomb and throws a molotov,
// CT slot 5 kills them.
func raw2Fixture() *csraw.Match {
	m := &csraw.Match{Header: csraw.Header{
		CSRawVersion: csraw.Version, Map: "de_mirage",
		WeaponTable: map[string]string{"1": "AK-47", "2": "C4", "3": "Molotov", "4": "M4A4", "5": "Flashbang"},
		Rounds:      []csraw.Round{{N: 1, FreezeEndTick: 100, EndTick: 400, Winner: "CT", CTScoreAfter: 1}},
	}}
	for slot := 0; slot < 10; slot++ {
		m.Header.Players = append(m.Header.Players, csraw.Player{Slot: uint8(slot), SteamID: string(rune('a' + slot))})
	}
	for tick := 80; tick <= 400; tick += 4 {
		for slot := 0; slot < 10; slot++ {
			if slot == 0 && tick > 300 {
				continue // no rows after death
			}
			s := csraw.PlayerSample{Tick: int32(tick), Round: 1, PlayerSlot: uint8(slot), Team: 1, HP: 100,
				PosX: int16(tick), YawDeg: -9000, ActiveWeaponID: 1}
			if slot >= 5 {
				s.Team, s.ActiveWeaponID = 2, 4
			}
			m.PlayerSamples = append(m.PlayerSamples, s)
		}
	}
	m.ItemPickups = []csraw.ItemPickup{
		{Tick: 50, Round: 1, PlayerSlot: 0, ItemID: 2},
		{Tick: 60, Round: 1, PlayerSlot: 0, ItemID: 3},
		{Tick: 60, Round: 1, PlayerSlot: 0, ItemID: 5},
		{Tick: 61, Round: 1, PlayerSlot: 0, ItemID: 5},
	}
	m.GrenadeThrows = []csraw.GrenadeThrow{{Tick: 150, Round: 1, ThrowerSlot: 0, GrenadeType: 4, ProjectileID: 7}}
	m.ProjectileSamples = []csraw.ProjectileSample{
		{Tick: 150, ProjectileID: 7, PosX: 0}, {Tick: 180, ProjectileID: 7, PosX: 300}, {Tick: 200, ProjectileID: 7, PosX: 500},
	}
	m.GrenadeDetonations = []csraw.GrenadeDetonate{{Tick: 202, Round: 1, GrenadeType: 4, PosX: 510}}
	m.Kills = []csraw.Kill{{Tick: 298, Round: 1, KillerSlot: 5, VictimSlot: 0, AssisterSlot: -1, WeaponID: 4, IsWallbang: true}}
	m.Damages = []csraw.Damage{
		{Tick: 298, Round: 1, AttackerSlot: 5, VictimSlot: 0, HealthDamage: 100},
		{Tick: 298, Round: 1, AttackerSlot: 5, VictimSlot: 6, HealthDamage: 30}, // teammate
	}
	return m
}

func TestRaw2ToDemoData(t *testing.T) {
	d := raw2ToDemoData(raw2Fixture())
	if len(d.Rounds) != 1 {
		t.Fatalf("rounds = %d, want 1", len(d.Rounds))
	}
	r := d.Rounds[0]
	if r.Frames[0].Tick != 112 || r.Frames[len(r.Frames)-1].Tick != 400 {
		t.Errorf("frames go from %d to %d, want 112 to 400", r.Frames[0].Tick, r.Frames[len(r.Frames)-1].Tick)
	}
	first := r.Frames[0].Players[0]
	if first.Flags != 2|4 || first.Utility != 2<<2|16 || first.Yaw != 270 || first.X != 112 {
		t.Errorf("first state = %+v, want T with the bomb, two flashes and a molotov", first)
	}
	last := r.Frames[len(r.Frames)-1].Players
	if len(last) != 10 || last[0].Flags != 3 || last[0].HP != 0 || last[0].X != 300 {
		t.Errorf("dead player on the last frame = %+v, want kept at x=300", last[0])
	}
	if len(r.Kills) != 1 || !r.Kills[0].Wallbang || r.Kills[0].AssisterIdx != -1 {
		t.Errorf("kills = %+v", r.Kills)
	}
	if len(r.Grenades) != 1 || r.Grenades[0].Type != 3 || r.Grenades[0].ThrowerIdx != 0 {
		t.Errorf("grenades = %+v, want a fire by player 0", r.Grenades)
	}
	if len(r.Trails) != 1 || r.Trails[0].EndTick != 202 {
		t.Errorf("trails = %+v, want one ending at 202", r.Trails)
	}
	if len(r.Bomb) != 2 || r.Bomb[0].Action != 6 || r.Bomb[1].Action != 5 || r.Bomb[1].X != 300 {
		t.Errorf("bomb = %+v, want carried, then dropped at the death", r.Bomb)
	}
	if d.Stats[5].DMG != 100 {
		t.Errorf("damage = %d, want 100 (team damage left out)", d.Stats[5].DMG)
	}
}

func TestRaw2InventorySnapshot(t *testing.T) {
	m := raw2Fixture()
	// The snapshot wins over the pickups: one flash was given away.
	m.Inventory = []csraw.InventoryItem{{Tick: 100, Round: 1, PlayerSlot: 0, Reason: 1, WeaponID: 5, Count: 1}}
	if u := raw2ToDemoData(m).Rounds[0].Frames[0].Players[0].Utility; u != 1<<2 {
		t.Errorf("utility = %b, want one flash", u)
	}
}

func TestKeepRound(t *testing.T) {
	d := &DemoData{Rounds: []Round{{Num: 1, Knife: true}, {Num: 2, Winner: "T"}, {Num: 3, Void: true}, {Num: 4, Winner: "CT", CTScore: 1}}}
	if d.KeepRound(3) {
		t.Error("there is no round 3")
	}
	if !d.KeepRound(2) || len(d.Rounds) != 1 || d.Rounds[0].Num != 4 || d.Rounds[0].Label != 2 || d.Rounds[0].CTScore != 1 {
		t.Errorf("kept %+v, want the round stored as 4, shown as 2", d.Rounds)
	}
}
