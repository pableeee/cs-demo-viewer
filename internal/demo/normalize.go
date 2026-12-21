package demo

// Clean-up steps shared by both input paths (.dem and .csdem.gz).

// flashDupDist is the largest per-axis distance, in world units, between the two
// reports of one flashbang detonation.
const flashDupDist = 64

// dedupeFlashes drops repeated flash detonations from one round's grenades.
// Each flashbang is reported twice (once when it detonates and once when its
// projectile is removed), usually with identical values but sometimes a few
// units apart and not always next to each other. Two flashes by the same thrower
// on the same tick at practically the same spot are therefore one: the first is
// kept. Other grenade types and the order are left untouched.
func dedupeFlashes(gs []Grenade) []Grenade {
	out := gs[:0]
	for _, g := range gs {
		dup := false
		if g.Type == 1 {
			for _, o := range out {
				if o.Type == 1 && o.StartTick == g.StartTick && o.ThrowerIdx == g.ThrowerIdx &&
					iabs(o.X-g.X) <= flashDupDist && iabs(o.Y-g.Y) <= flashDupDist {
					dup = true
					break
				}
			}
		}
		if !dup {
			out = append(out, g)
		}
	}
	return out
}

func iabs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// normalizeScores derives the two teams and every side swap from the side bit of
// the sampled frames, then fills CTScore, TScore, Swap, Knife and Void of each
// round (see Round). The score is counted per team and follows the teams when
// they swap sides, so it is right after half-time and in overtime. It only counts
// the rounds present in d: a demo holding part of a match starts at 0-0. Rounds
// already marked Void by the caller stay void; a knife round is never void.
func normalizeScores(d *DemoData) {
	n := len(d.Rounds)
	if n == 0 {
		return
	}

	// Side of each player in each round: majority over the round's frames.
	sides := make([]map[int]bool, n) // player idx → true if T
	maxPlayers := 0
	for i := range d.Rounds {
		cnt := map[int][2]int{} // player idx → frames seen as [CT, T]
		for _, f := range d.Rounds[i].Frames {
			for _, ps := range f.Players {
				c := cnt[ps.Idx]
				c[(ps.Flags>>1)&1]++
				cnt[ps.Idx] = c
			}
		}
		sides[i] = make(map[int]bool, len(cnt))
		for idx, c := range cnt {
			sides[i][idx] = c[1] > c[0]
		}
		if len(cnt) > maxPlayers {
			maxPlayers = len(cnt)
		}
	}
	// Rounds with at most half the players are restarts or broken recordings:
	// they say nothing reliable about sides and are not real rounds.
	partial := func(i int) bool { return 2*len(sides[i]) <= maxPlayers }

	// Team A is the CT side of the first round with the most players. From there,
	// every round tells which team plays CT by majority of the players already
	// assigned to a team; players seen for the first time join the team of their side.
	ref := 0
	for i := range sides {
		if len(sides[i]) > len(sides[ref]) {
			ref = i
		}
	}
	teamA := map[int]bool{} // player idx → true if team A
	for idx, isT := range sides[ref] {
		teamA[idx] = !isT
	}
	aIsCT := make([]bool, n)
	orient := func(i int, neighbour bool) bool {
		if partial(i) {
			return neighbour
		}
		agree, against := 0, 0
		for idx, isT := range sides[i] {
			a, known := teamA[idx]
			if !known {
				continue
			}
			if a == !isT {
				agree++
			} else {
				against++
			}
		}
		o := neighbour
		if agree != against {
			o = agree > against
		}
		for idx, isT := range sides[i] {
			if _, known := teamA[idx]; !known {
				teamA[idx] = !isT == o
			}
		}
		return o
	}
	aIsCT[ref] = true
	for i := ref + 1; i < n; i++ {
		aIsCT[i] = orient(i, aIsCT[i-1])
	}
	for i := ref - 1; i >= 0; i-- {
		aIsCT[i] = orient(i, aIsCT[i+1])
	}

	a, b := 0, 0 // rounds won by each team so far
	knife := true
	for i := range d.Rounds {
		r := &d.Rounds[i]
		knife = knife && isKnifeRound(r)
		r.Knife = knife
		r.Void = !r.Knife && (r.Void || partial(i))
		r.Swap = i > 0 && aIsCT[i] != aIsCT[i-1]
		if aIsCT[i] {
			r.CTScore, r.TScore = a, b
		} else {
			r.CTScore, r.TScore = b, a
		}
		if r.Knife || r.Void || r.Winner == "" {
			continue
		}
		if (r.Winner == "CT") == aIsCT[i] {
			a++
		} else {
			b++
		}
	}
}

// isKnifeRound reports whether the living players only ever held a knife.
func isKnifeRound(r *Round) bool {
	seen := false
	for _, f := range r.Frames {
		for _, ps := range f.Players {
			if ps.Flags&1 != 0 || ps.Weapon == "" {
				continue
			}
			if ps.Weapon != "Knife" {
				return false
			}
			seen = true
		}
	}
	return seen
}
