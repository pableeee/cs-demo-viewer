# cs-demo-viewer

Generates a **self-contained HTML round-replay viewer** from a CS2 `.dem`, `.csraw2.tar` or `.csdem.gz` file.
Open the output in any modern browser — no server, no dependencies.

See [CHANGELOG.md](CHANGELOG.md) for release notes.

## Build

```sh
cd cs-demo-viewer
go build -o demoview ./cmd/demoview/    # or: make install, to put it in ~/go/bin
```

Requires Go 1.24+.

The `.csraw2.tar` reader is the [`csraw`](https://github.com/pableeee/csraw) module, which `go build`
downloads like any other.

## Usage

```sh
# Output alongside the demo file (match.html)
./demoview match.dem
./demoview match.csdem.gz
./demoview match.csraw2.tar

# Specify output path
./demoview -o /tmp/replay.html match.dem
./demoview -o /tmp/replay.html match.csdem.gz

# A page with a single round, by its number in the viewer (about 1 MB)
./demoview -round 18 -o /tmp/round18.html match.csraw2.tar

# Every demo and archive of a directory (not its subdirectories)
./demoview -dir ~/demos/event/ -o ~/replays/
```

Flags must come **before** the positional argument (standard Go `flag` behavior).

| Flag | Default | Description |
|---|---|---|
| `-o` | next to the input | Output file; with `-dir`, the output directory |
| `-round` | all rounds | Keep only this round, by its number in the viewer. Not with `-dir` |
| `-dir` | | Process every input file of a directory. Two files with the same date and map get different names |

With `-dir` the pages are named `<date>_<map>.html`, where the date is the modification time
of the input file.

### Input files

| File | Made by | Notes |
|---|---|---|
| `.dem` | the game, or a demo download | The recording itself |
| `.csraw2.tar` | `convert` of [go-cs-metrics](https://github.com/pableeee/go-cs-metrics) | Much smaller and faster to read; the replay is the same. Archives of every schema version work |
| `.csdem.gz` | go-cs-metrics before May 2026 | Still read, no longer written |

Archives older than schema 2.5.0 do not record who carries the bomb or what is in each
inventory. The viewer works both out, and can miss an item dropped for a teammate. Converting
the `.dem` again fixes that: see
[Upgrading old archives](https://github.com/pableeee/go-cs-metrics/blob/master/docs/upgrading-archives.md).

A page is finished once written. To get the features of a newer `demoview`, make it again
from the demo or the archive.

## Supported Maps

| Map | Multi-level |
|---|---|
| de_ancient | — |
| de_anubis | — |
| de_cache | — |
| de_dust2 | — |
| de_inferno | — |
| de_mirage | — |
| de_nuke | Upper / Lower |
| de_overpass | — |
| de_train | Upper / Lower |
| de_vertigo | Upper / Lower |

## Viewer Features

### Playback Controls

| Control | Action |
|---|---|
| **Play / Pause** button | Start or pause playback |
| **◀ ▶** round buttons | Previous / next round |
| **Round strip** (numbered buttons above the timeline) | Jump directly to any round; underline color shows the winning side, a divider marks every side swap (half-time, overtime, after a knife round); a knife round is labelled `K` and not numbered; a round that does not count (see **Score**) is labelled `–`, with no number and no underline |
| **Timeline scrubber** | Jump to any point in the round |
| **0.5× 1× 2× 4× 8×** speed buttons | Change playback speed |
| **Upper / Lower** button | Toggle radar level (multi-floor maps only) |
| **Filter** button / `F` key | Show or clear the round filter (see **Round Filter**) |
| **Stack** button / `S` key | Toggle stacked rounds mode (see **Stacked Rounds**) |
| **Stats** button | Toggle the per-round stats panel |

### Mouse Controls (Map Canvas)

| Input | Action |
|---|---|
| Scroll wheel | Zoom in/out centered on cursor |
| Click + drag | Pan the map |
| Double-click | Reset zoom and pan to default |
| Hover over player dot | Show tooltip with player name and HP |

### Drawing Overlay

Freehand annotations drawn on top of the map (bottom-left toolbar). Strokes stay
anchored to the map across zoom, pan and window resize. They are not saved.

| Input | Action |
|---|---|
| **Draw** button / `D` key | Toggle draw mode (click + drag draws instead of panning) |
| Color swatches | Pick stroke color (shown while draw mode is active) |
| **Clear** button / `C` key | Remove all strokes |
| `Esc` | Exit draw mode |

### Round Filter

The **Filter** button at the end of the round strip (`F` key) opens a row of buttons that
keep only some rounds. Buttons of one group are alternatives (`Plant A` + `Plant B` = the
bomb was planted at either site); different groups add up (`T won` + `Plant A`).

| Group | Normal view | Stacked rounds |
|---|---|---|
| Result | **CT won**, **T won** | **Won**, **Lost**, for the chosen player |
| Bomb | **Plant A**, **Plant B**, **No plant** | the same |
| AWP | **CT AWP**, **T AWP**: someone on that side | **AWP**: the chosen player |

- In the normal view the other rounds are dimmed in the strip and skipped by **◀ ▶** and
  `←` `→`; clicking one still opens it.
- In stacked rounds the other rounds leave the map and the list, in every view of the mode.
- The button shows how many rounds match. An option that no round has is disabled.
- Closing the filter clears it. Going into or out of stacked rounds keeps the result and the
  bomb choices; each view has its own AWP choice.
- "AWP" means the AWP was in hand at some point in the first 20 seconds after freeze time, so
  one picked up later in the round does not count. Knife rounds and rounds that do not count
  never match.

### Stacked Rounds

Shows **one player on one side in every round at once**, on a shared clock that starts at
each round's freeze end. It is meant for reviewing one match: where the player goes by
default, which routes and timings repeat, and which utility is thrown from where.

| Input | Action |
|---|---|
| **Stack** button / `S` key | Enter or leave the mode. The first time, the right panel asks for a player: click a player row and the mode opens for that player, on the side they are playing in the current round. Later it reopens the last player and side |
| Player selector, **CT** / **T** buttons (right panel) | Change the player or the side; each button shows how many rounds the player has on that side (with a filter on, how many match) |
| **Play / Pause**, `Space`, speed buttons, timeline scrubber | Drive the shared clock; its length is the longest round shown |
| **◀ ▶** buttons, `←` `→` keys | Step the clock 2 s back / forward |
| **Round strip**, or a round in the right-panel list | Switch a round on or off; in the strip, rounds on the other side, knife rounds, rounds that do not count and rounds the player did not play are dimmed and inert |
| Click a dot or a death mark on the map | Leave the mode and open that round at the same round time |
| **Upper / Lower** button | Choose which level is drawn solid (multi-floor maps only) |
| `Esc` | Leave the mode, or cancel picking a player (draw mode first, if it is active) |

What the map shows:

- One dot per round in the side color, labelled with the **round number**, with a short
  fading tail (~3.5 s of path) and a facing line
- The dot's outline is the round result for the player's team: **solid bright = won**,
  **dashed = lost** (thin plain outline if the round has no winner)
- When the player dies the dot disappears and a faint `✕` stays on the spot until the end
  of the clock; when a round ends its dot disappears
- The player's own grenades: the throw arc while in flight, then the smoke / fire circle or
  the HE / flash burst, in the usual grenade colors but fainter so that repeated spots add
  up. Other players' utility is not drawn
- On multi-floor maps a dot on the level that is not shown is drawn hollow (dark, without
  the side color) instead of being hidden; its round number and outline stay readable

The right panel lists the player's rounds on the chosen side, each with the same dot as on
the map, `won` / `lost` and its state at the current time: HP, `✕` and the time of death, or
`survived`. Every time is read on the round clock, which counts down from 1:55 as in the
normal view: the header timer shows the shared time and the round label the number of
rounds shown. The alive counter, score, C4 timer, kill feed, timeline event marks, bomb and
the other players are hidden. Drawing, zoom and pan work as usual.

The mode opens at the round time that was on screen (at 1:55 if the player would be on the
map in no round at that time). Switching rounds off does not move the clock, and changing
the player or the side does not stop it. Leaving the mode with `Esc`, `S` or the **Stack**
button returns to the round and moment that were on screen before. `Esc` and `S` also work
right after clicking a button or dragging the timeline.

#### Utility view

The **Rounds / Utility / Duels** switch in the right panel changes to a still picture of **every
grenade the player threw** in the rounds switched on: a line from the throw to where it
landed, and the smoke or fire at its real size (a small ring for flash and HE). Color is the
grenade type, as everywhere else. The player, the side and the rounds are chosen as above and
are shared by all views; the round list shows how many throws of each round are visible.

| Input | Action |
|---|---|
| **Smoke / Flash / HE / Molotov** (right panel) | Show or hide a grenade type |
| Two handles in place of the timeline | Show only grenades thrown between those two round times |
| Hover a line or a landing spot | Highlight that throw; the tooltip gives round, type and round clock at the throw |
| Click it | Leave the mode and open that round 2 s before the throw |
| Hover a number (`×7`) | Highlight a repeated throw; the tooltip lists its rounds and the span of throw times |
| Click a number | Keep only those rounds switched on, in every view; click it again to switch all rounds back on |

A number marks a **repeated throw**: grenades of one type that landed on practically the same
spot in three rounds or more, wherever they were thrown from. It counts rounds, so two in the
same round are one. Repeated smokes and fires share a single circle at the middle of their
landing spots. The numbers follow the filters and the rounds switched on.

The number of throws shown and the time window are written next to the handles. Nothing plays
in this view, so the play, step and speed controls are hidden. A line that ends in a plain dot
is a grenade with no recorded effect, such as a molotov that burned out in the air. On
multi-floor maps throws made from the level that is not shown are dimmed; the level is the
player's at the throw, since the data has no height for the landing. A grenade whose flight is
missing from the input is not shown.

#### Duel view

The third position of the switch, **Duels**, shows **every kill and death of the player** in
the rounds switched on: a line from a dot (who got the kill) to a cross (who died). The color
is the side that got the kill, as in the kill feed, so the player's kills have the color of
their side and their deaths the other one.

| Input | Action |
|---|---|
| **Kills / Deaths** (right panel) | Show or hide each |
| **Openings only** | Keep only the duels that were the first kill of their round |
| Two handles in place of the timeline | Show only duels between those two round times (shared with the utility view) |
| Hover a line | Highlight it; the tooltip gives round, opponent, weapon, headshot, round clock and whether it was the opening |
| Click it | Leave the mode and open that round 2 s before the kill |

The kills and deaths shown are counted next to the handles and per round in the list. Only
kills between the two sides count: suicides, falls, the bomb and team kills are left out, so the
numbers can be lower than on the scoreboard. On multi-floor maps duels with the player on the
level that is not shown are dimmed.

### Header Bar

- **Map name** — top-left
- **Round label** — current round number, winning side, and round time (`M:SS` from freeze-end)
- **Alive counter** — `CT 5 v T 5` (living players per side, updates live)
- **Score** — `CT N — T N` rounds won at the start of each round by the team playing each side.
  The score follows the teams, so the two numbers trade places at every side swap. Knife rounds
  are not counted, and neither are restarted rounds with half the players or fewer nor, with
  `.dem` input, rounds the game took back and replayed (backup restore, match restart). The
  round total in the top bar and in the round label leaves the same rounds out. A demo holding
  only part of a match starts at 0 — 0.

### Map Overlays

**Players**
- Color-coded dots: blue = CT, orange = T
- **Health** is how full the dot is: the side color fills it from the bottom up to the
  player's HP and the rest is dark, inside an outline in the side color. The right panel
  still shows the exact number
- **Blinded** players: the fill turns white when a flashbang blinds the player and fades
  back to the side color as the blindness wears off. Only a long blindness (2.5 s or more
  left) is fully white; a short or nearly spent one is just a lighter tint. Fill level and
  fill color read together: a half-full white dot is a blinded player at half health. The
  dark part turns grey in step with the white, so a blinded player with almost no health
  left still stands out
- Direction indicator line (facing direction)
- Name label above each dot (truncated at 9 chars)
- Shoot flash: expanding ring briefly appears when a player fires
- C4 carrier badge: small yellow square on the carrier's dot
- Dead players shown as a grey `✕`

**Bomb (C4)**
- Visible at all times once dropped or picked up
- Yellow blinking `B` = planting in progress
- Solid yellow `B` = planted, with countdown timer
- Blue `B` = defuse in progress
- Green `B` = defused
- Red `B` = exploded

**Grenades**
- CT smokes: blue translucent circle (~18 s duration)
- T smokes: amber translucent circle (~18 s duration)
- Molotov / incendiary: orange-red circle (~7 s duration)
- HE grenade: expanding burst ring (orange)
- Flashbang: expanding burst ring (white)

**Grenade Trajectories (throw arcs)**
- Colored line traces the grenade's path from throw to landing
- Animates progressively during flight
- Fades out ~1.5 s after landing
- Color matches grenade type: blue = CT smoke, amber = T smoke, green = HE, orange = molotov, yellow = flash

### Kill Feed (top-right)

Shows the last 8 events in the round:
- **Kills**: attacker, assister, weapon and victim, with icons for headshot, no-scope, through smoke, blind attacker, wallbang and flash assist
- **Bomb events**: plant, defuse, explode, drop, pickup
- **Grenade events**: smoke, flash, HE, molotov detonations
- Each entry shows a round timestamp (e.g. `0:47`)

### Stats Panel (right sidebar)

Click **Stats** to open. Shows **per-round** stats for all players:
- K / D / HS% / DMG for the current round
- Updates automatically as you change rounds

### Timeline Event Markers

Small colored marks on the scrubber bar indicate kill events — useful for quickly finding clutch moments.

## Output Format

A single `.html` file, typically 2–5 MB. Everything is embedded:
- Map radar PNG(s) as base64 data URIs
- All demo data as JSON, compressed with gzip and encoded as base64, inside the `<script>` tag
- No external requests at runtime

Each round carries, besides its frames, kills, bomb events, grenades, shots and throw arcs,
the list of players blinded by a flashbang as `flashes`: compact arrays
`[tick, victimIdx, durationTicks, attackerIdx]`. `durationTicks` is how long the blindness
lasts from `tick` at 64 ticks/s, and `attackerIdx` is the thrower (`-1` if unknown), who can
be a teammate or the victim. The key is omitted when nobody was blinded in the round. Both
inputs give the list the same meaning: with `.dem` it comes from the demo's blind events,
with `.csdem.gz` from the file's own list (a file without one just shows nobody blinded).
Players already dead when the flashbang goes off are left out, and the thrower is taken
from the flashbang that went off on that tick when there is exactly one. See
[docs/design.md](docs/design.md) for the full data format.

## Architecture

```
cmd/demoview/main.go          CLI: flag parsing, file I/O
internal/demo/parser.go       .dem → DemoData (uses demoinfocs-golang v5)
internal/demo/unified_reader.go .csdem.gz → DemoData
internal/demo/csraw2_reader.go .csraw2.tar → DemoData (read with the csraw module)
internal/demo/normalize.go    clean-up shared by all inputs (teams, side swaps, score, repeated flashes, blind events)
internal/maps/maps.go         map metadata + go:embed radar PNGs
internal/viewer/viewer.go     DemoData + map → HTML
internal/viewer/template.html self-contained HTML/JS viewer
internal/maps/overviews/*.png pre-extracted radar images
```

## Tests

```sh
go test ./...
```

The tests read one real round, kept as `.dem` and `.csraw2.tar` in
[internal/demo/testdata](internal/demo/testdata/README.md), which also says what it does not
cover and how to cut another one out of a demo. They also open the generated page in a headless
Chrome or Chromium, go through its views and fail on any script error or external request. With
no browser installed those tests are skipped; `DEMOVIEW_CHROME` gives the path of one, and then
they fail instead. GitHub Actions runs everything on each pull request
(`.github/workflows/ci.yml`).

## Updating Radar Images

The bundled PNGs in `internal/maps/overviews/` were extracted from the CS2 game files
(`game/csgo/pak01_dir.vpk`). Re-extract them when Valve updates a map's radar:

```sh
python3 scripts/extract_overviews.py
```

## Dependencies

| Package | Purpose |
|---|---|
| `github.com/markus-wa/demoinfocs-golang/v5` | CS2 demo parsing |
