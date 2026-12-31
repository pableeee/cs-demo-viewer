# Changelog

All notable changes to `cs-demo-viewer`. Dates are commit dates.

## Unreleased

### Added
- **Tests that open real files and the page itself** — one round of a public match, as `.dem`
  and `.csraw2.tar`, is read and checked, and the generated page is used in a headless Chrome,
  failing on any script error or external request. GitHub Actions runs build, vet and tests on
  every pull request. (2026-12-25)
- **`.csraw2.tar` input**, alone or with `-dir`, so demos whose `.dem` is gone can be watched.
  Rounds, score, kills, grenades, throw arcs and shots match those of the `.dem`. Archives
  older than schema 2.5.0 do not say what a player holds or who carries the bomb: both are
  worked out from pickups, throws and deaths, so a drop for a teammate can be missed.
  (2026-12-25)
- **`-round N`** — writes a page with a single round, which keeps its number and score.
  (2026-12-25)
- **Duel view** in stacked rounds mode — `Duels`, next to `Rounds` and `Utility`, shows every
  kill and death of the chosen player at once, as a line from the killer to the victim in the
  color of the side that got the kill. Kills and deaths can be hidden, `Openings only` keeps
  the first kill of each round, and the round-time window is shared with the utility view.
  Hovering a line gives the round, opponent, weapon and time; clicking opens that round 2 s
  before it. (2026-12-25)
- **Round filter** — the `Filter` button at the end of the round strip, or `F`, keeps only
  the rounds with a given result, plant site (or no plant) or AWP. In the normal view the
  other rounds are dimmed and skipped by ◀ ▶; in stacked rounds mode they leave the map and
  the list, and the result and the AWP are those of the chosen player. The button shows how
  many rounds match, and closing the filter clears it. (2026-12-22)
- **Utility view** in stacked rounds mode — a `Rounds` / `Utility` switch shows every grenade
  the chosen player threw in the rounds switched on as one still picture: throw line plus
  landing spot, colored by type. Grenade types can be hidden and two handles in place of the
  timeline limit the round time of the throw. Hovering a throw highlights it and gives its
  round, type and time; clicking opens that round 2 s before it. (2026-12-22)
- **Repeated throws** in the utility view — grenades of one type that land on the same spot
  in three rounds or more get a number (`×7`), and repeated smokes and fires share one circle.
  Hovering the number highlights them and lists their rounds and times; clicking it keeps
  only those rounds switched on, and clicking again brings the rest back. (2026-12-22)
- **Health and blindness on the player dot** — in the single-round view a dot is now filled
  with its side color from the bottom up to the player's HP, the rest dark, and its fill
  turns white while the player is blinded by a flashbang, fading back as the blindness
  wears off (fully white only with 2.5 s or more left); the dark part turns grey with it,
  so blindness also shows on a player with almost no health. No icon or number is added. Round
  data gains `flashes`, the players blinded in the round as
  `[tick, victimIdx, durationTicks, attackerIdx]`, read from the demo's blind events with
  `.dem` input and from the file's own list with `.csdem.gz`, with the same meaning for
  both. Stacked rounds mode is unchanged. (2026-12-21)
- **Stacked rounds mode** — one player on one side in every round at once, on a shared
  clock that starts at each round's freeze end, to compare positions, routes, timings and
  utility across a match. The `Stack` button / `S` asks for a player (click their row in
  the right panel) and later reopens the last one; the right panel changes the player and
  the side. Each round is a dot labelled with its round number; the outline shows the
  result (solid = won, dashed = lost), a faint `✕` stays where the player died, and the
  player's own grenades are drawn. The round strip and the round list switch rounds on and
  off, clicking a dot opens that round in the normal view at the same round time, and
  `Esc` leaves the mode. (2026-12-21)
- **Drawing overlay** — freehand annotations on top of the map. `Draw` button or `D` toggles
  draw mode with five color swatches; `Clear` or `C` removes all strokes; `Esc` exits draw
  mode. Strokes are stored in normalized map coordinates so they stay anchored across
  zoom, pan and window resize. (2026-09-10)
- **Round selector strip** — one numbered button per round above the timeline. The
  underline color shows the winning side and a divider marks half-time. Clicking a button
  jumps straight to that round; the ◀ ▶ arrows still work. (2026-09-10)

### Changed
- `.csraw2.tar` archives are read with the `csraw` module instead of a reader of the
  viewer's own. The generated page is the same; building now needs a `csraw` checkout next
  to this repository. (2026-12-31)
- **C4 timer** — shown beside the round timer instead of under it, so the header, and with it
  the map, keeps its size when the bomb is planted. (2026-12-25)
- The outline of a player dot is now in the side color, over a thin dark edge, instead of
  white. (2026-12-21)
- Player name labels on the map are now truncated by rendered width instead of character
  count, so names made of very wide glyphs no longer stretch across the map. The hover
  tooltip also has a maximum width. (2026-12-19)
- Upgraded `demoinfocs-golang` v5.2.0 → v5.3.0 to parse demos recorded from 2026-11-12
  onward, which failed on v5.2.0 with `nextByte: insufficient buffer`. (2026-11-15)
- Upgraded `demoinfocs-golang` v4 → v5.2.0 to parse demos from the July 2026 CS2 build
  (Animation Graph 2 networking), which panicked on v4 with
  `unable to find existing entity N`. Map name is now read from `CSVCMsg_ServerInfo`
  and grenade trajectories use the merged v5 `Trajectory` field. (2026-07-24)
- Weapon-icon extraction tooling and a `Makefile` for the viewer assets. (2026-06-03)

### Fixed
- An empty or damaged `.dem`, or a damaged stream in a `.csraw2.tar`, gives an error instead of
  crashing, so a `-dir` run skips the file and goes on. (2026-12-25)
- The M4A1-S and the molotov show their icon, not the name `M4A1` or `Molotov`. (2026-12-25)
- **Side swaps and score** — the round strip divider now marks every real side swap
  (half-time, each overtime swap, after a knife round) instead of guessing half-time from
  the score, which was one round early for `.csdem.gz` input. The header score is now
  counted per team and follows the teams when they swap sides; it used to count per side
  and never swapped. Knife rounds are labelled `K`, not numbered and not counted. Rounds
  that are not part of the result (restarts with half the players or fewer and, with `.dem`
  input, rounds the game took back and replayed) are labelled `–`, not numbered and not
  counted, and the round totals leave them out. Both inputs now give `cts` / `ts` the same
  meaning, the rounds won by the team playing each side at the start of the round, and round
  data gains `swap`, `knife` and `void`. (2026-12-21)
- Every flashbang detonation was stored twice, so its burst was drawn twice. (2026-12-21)
- Molotov / incendiary fires now carry their real thrower; it was often missing or
  belonged to another molotov of the round. (2026-12-21)
- Throw arcs were lost for grenades whose projectile outlives the round (smokes thrown
  late in a round, last-second HE) with `.dem` input. (2026-12-21)
- Grenade trajectory landing point for demos with corrupt CS2 timestamps. (2026-06-03)
- HE / flash grenade trail rendering, and corrected `.csdem.gz` docs. (2026-03-26)
- Freeze-time frame skip. (2026-03-23)

## Earlier

- Wallbang kill flag in the kill feed. (2026-03-23)
- `.csdem.gz` (converted demo) input support. (2026-03-01)
- Radar extraction script no longer hardcodes a local Steam path. (2026-02-26)
