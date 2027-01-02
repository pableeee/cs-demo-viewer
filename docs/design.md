# cs-demo-viewer — Design Document

## Overview

`demoview` parses a CS2 `.dem`, `.csraw2.tar` or `.csdem.gz` file and produces a single self-contained `.html`
file that replays each round on the map radar. The HTML file embeds all data and
assets — no server or network requests are needed at view time.

The pipeline has three stages:

```
.dem / .csraw2.tar / .csdem.gz  →  parser.go or a reader (DemoData)  →  viewer.go (HTML)  →  template.html (JS renderer)
```

---

## Data Pipeline

### Stage 1: Parsing (`internal/demo/parser.go`)

Uses `demoinfocs-golang v5` (event-driven model). The parser registers handlers
for each relevant event type and drives them with a `ParseNextFrame()` loop.

**Key state variables:**

| Variable | Purpose |
|---|---|
| `cur *Round` | Round being built; nil outside rounds |
| `inRound bool` | True between RoundStart and RoundEnd |
| `roundNum int` | Monotonically increasing round counter |
| `roundsPlayed []int` | Parallel to `data.Rounds`: the game's count of rounds played when each stored round ended |
| `freezeEndTick int` | Tick when buy/freeze time ended; no frames sampled before this |
| `lastSampledTick int` | Last tick at which a frame was captured (deduplication guard) |
| `lastShot map[int]int` | playerIdx → last WeaponFire tick (shot deduplication) |
| `roundVicDmg map[int]map[int]int` | attIdx → vicIdx → accumulated HP damage this round. Filled but no longer part of the output |
| `pendingThrows map[int64]throwInfo` | grenade uniqueID → throw tick, thrower, thrower's team and round (for trajectory recording) |
| `bombX, bombY int` | Last known bomb world position |
| `bombSite string` | Last known bomb site ("A", "B", or "") |

**Event handlers registered:**

| Event | Action |
|---|---|
| `RoundStart` | Create new `cur`, reset per-round state |
| `RoundFreezetimeEnd` | Set `freezeEndTick`, store in `cur.FreezeEnd` |
| `RoundEnd` | Set winner, mark the stored rounds this one replaces as `void`, capture final frame, drop repeated flashes, clean the blind events and fix their throwers, append round if ≥5 frames |
| `Kill` | Append kill with the assist and its flags (no-scope, through smoke, blind attacker, wallbang), update match stats |
| `PlayerHurt` | Accumulate `roundVicDmg`, append to `cur.Dmg`, accumulate match DMG stat |
| `BombPlantBegin` | Action 0: record player position as bomb position, site from event |
| `BombPlanted` | Action 1: update bomb position from player |
| `BombDefuseStart` | Action 2: use last known `bombX/Y/Site` |
| `BombDefused` | Action 3 |
| `BombExplode` | Action 4 |
| `BombDropped` | Action 5: update bomb position from player |
| `BombPickup` | Action 6 |
| `SmokeStart` | Fixed-duration grenade (type 4=CT, 5=T), `EndTick = tick + 1152` (~18 s) |
| `HeExplode` | Instant grenade (type 2), `EndTick = 0` |
| `FlashExplode` | Instant grenade (type 1), `EndTick = 0`. Fires twice per flashbang; the repeat is dropped at `RoundEnd` |
| `PlayerFlashed` | Append a `Blind` to `cur.Flashes`: tick, victim, duration from the victim's `FlashDuration` (seconds → ticks), thrower. Fires once per blinded player. Skipped when the victim is nil, has no SteamID, is already dead or is not on a side |
| `InfernoStart` | Fixed-duration grenade (type 3), `EndTick = tick + 448` (~7 s); position from `e.Inferno.Entity.Position()`, thrower from `e.Inferno.Thrower()` |
| `GrenadeProjectileThrow` | Record `pendingThrows[uid]` |
| `GrenadeProjectileDestroy` | Build `GrenadeTrail` from `Trajectory`, subsample to ≤80 points, store it in the round of the throw (the projectile can outlive that round) |
| `WeaponFire` | Append `Shot` if > `SampleTicks` since last shot for this player |

**Frame sampling loop:**

The main loop calls `p.ParseNextFrame()` after each event dispatch.
Frames are captured at regular tick intervals:

```
if freezeEndTick > 0 && tick >= freezeEndTick
   && tick > lastSampledTick           // DEM_FullPacket deduplication
   && tick % SampleTicks == 0
```

`SampleTicks = 16` → 4 keyframes/second at 64 tick/s.

### DEM_FullPacket Deduplication (Critical Fix)

CS2 demos periodically emit a `DEM_FullPacket` (full game state snapshot) alongside
the normal delta frames, roughly every 64 ticks. When `ParseNextFrame()` processes
such a packet, `p.GameState().IngameTick()` returns the **same tick** as the
preceding delta frame. Without a guard, the sampling loop would capture two identical
frames at the same tick, producing a 1-frame freeze visible every ~1 second during
playback.

Fix: `lastSampledTick` tracks the last tick at which a frame was captured.
The condition `tick > lastSampledTick` prevents duplicate captures.
`lastSampledTick` is reset to 0 at each `RoundStart`.

### Clean-up shared by all inputs (`internal/demo/normalize.go`)

`Parse` (`.dem`), `LoadUnified` (`.csdem.gz`) and `LoadCSRaw2` (`.csraw2.tar`) finish with the same steps, so the
viewer sees one meaning for the data whatever the input:

- **Repeated flashes** (`dedupeFlashes`): each flashbang detonation is reported twice.
  Within a round, a flash by the same thrower on the same tick at practically the same
  spot as an earlier one is dropped.
- **Blind events** (`normalizeBlinds`): events that last no whole tick are dropped, of
  several for the same player on the same tick only the longest is kept, and the list is
  put in tick order. Neither input is known to repeat a blind event, so the second rule is
  only a guard. Events on different ticks are never merged, however close: flashbangs do go
  off a tick apart.
- **Blind throwers** (`fixBlindThrowers`): the thrower that comes with a blind event is the
  one of the oldest flashbang the source believed to be in the air. That bookkeeping can
  fall a flashbang behind, and then every blind event for the rest of the round names the
  previous thrower. The detonation in the round's grenades carries its own thrower, and
  blind events share its tick, so after the repeated flashes are dropped each blind event
  takes the thrower of the flash detonation on its tick when there is exactly one known
  thrower there. With no detonation on the tick, or several by different players, the
  event keeps the thrower it came with.
- **Teams, side swaps and score** (`normalizeScores`): the side of every player in every
  round is the majority of the side bit over the round's frames. Players who share a side
  form a team; each round then tells which team plays CT by majority vote of its players,
  which gives `swap` for every real side swap (half-time, overtime, after a knife round).
  The score is counted per team from the round winners and written to `cts` / `ts` for the
  team playing each side. A leading round in which nobody holds anything but a knife is
  flagged `knife` and not counted. Rounds with half the players or fewer (restarts, broken
  recordings) neither vote on sides nor count, and are flagged `void`; so are the rounds the
  caller already marked `void`.

`.dem` only: when a backup is restored or the match is restarted, the game takes back rounds
it had already counted and they are played again. At every `RoundEnd` with a winner the parser
reads the game's count of rounds played; the rounds stored earlier with a count that is not
lower are marked `void`, since the round that just ended replaces them. `.csdem.gz` does not
carry that count, so there such rounds are still counted unless they have half the players or
fewer.

`.csdem.gz` only: the file has its own list of blind events for the whole match, with the
round number, the two players as SteamIDs and the duration in nanoseconds.
`addCsdemFlashes` gives it the meaning of the `.dem` events: the round is found by its
number, the players by SteamID (an unknown thrower becomes `-1`), and the duration is
converted to ticks. The file also lists players who were already dead or not playing, which
the `.dem` path skips, so an entry is dropped unless the victim is alive in the round's last
frame at or before its tick, and also when a kill on them falls between that frame and the
entry (frames are 16 ticks apart). A kill from before that frame does not count by itself:
a player can be killed before the freeze time ends and still play the round. Entries after
the round's last frame, or with an unknown round or victim, are dropped too. A file without
the list gives rounds with no blind events.

`.csdem.gz` only: the thrower stored with a molotov fire is unreliable, so
`fixMolotovThrowers` takes it from the molotov trail that ends on the tick and at the place
where the fire starts. The `.dem` parser reads the thrower from the fire itself.

### `.csraw2.tar` input (`internal/demo/csraw2_reader.go`)

The archive is read with the `csraw` module (`github.com/pableeee/csraw`, which owns the
format and its spec), asking only for the eleven streams the viewer draws from. It is
then turned into the unified match and goes through the same conversion as `.csdem.gz`,
plus what that format does not carry: wallbangs, damage, and void rounds (from the
scoreboard after each round, with the rule used for `.dem`).

- **Frames** take each player's latest sample on every 16th tick. The archive has no rows for
  dead players, who stay at the last position seen.
- **Fires** have no projectile in the detonation stream. Each is tied to the molotov of the
  round whose path ended closest to it, within 32 ticks and 150 units.
- **Utility in hand** comes from the inventory snapshots (schema 2.5.0 on), followed by pickups
  and throws. A pair of flashbangs counts as two; the `.dem` parser sees it as one.
- **Older archives** have neither snapshots nor a bomb carrier flag. Utility then follows
  pickups and throws alone, emptied on death and when the teams swap sides, and the carrier is
  the last living player to pick up the C4. Items dropped by hand are missed.

### Stage 2: HTML Generation (`internal/viewer/viewer.go`)

Marshals `DemoData` to JSON, compresses it with gzip, encodes it as base64 and injects it into
the template via a literal string replacement of the `/*INJECT_DATA*/` placeholder. The page
decompresses it when it loads. Radar PNGs are base64-encoded
and inlined as `data:image/png;base64,...` URIs.

```go
html := strings.Replace(templateHTML, "/*INJECT_DATA*/", b64, 1)
```

The HTML template is compiled into the binary at build time via `//go:embed`.

### Stage 3: JS Renderer (`internal/viewer/template.html`)

Single-file HTML/JS. All rendering is on a `<canvas>` element using
the 2D Canvas API. No external libraries.

---

## Data Format Reference

All types use custom `MarshalJSON` to emit compact arrays rather than objects,
minimizing output size.

### Top-level: `ViewerData`

```json
{
  "map":        "de_mirage",
  "meta":       { "pos_x": -3230, "pos_y": 1713, "scale": 5.0 },
  "radar":      "data:image/png;base64,...",
  "radar_lower": "",
  "has_lower":  false,
  "lower_z_max": 0,
  "players":    [ ... ],
  "rounds":     [ ... ],
  "stats":      [ ... ]
}
```

**`meta`**: CS2 overview coordinate origin and scale.
World coordinate → radar pixel: `px = (world - pos_x) / scale * (canvasSize / 1024)`.

### `PlayerInfo`

```json
{ "id": "76561198XXXXXXXXX", "name": "PlayerName" }
```

Players are stored in a flat array. All other data references them by index.

### `PlayerStat`

```json
{ "k": 25, "d": 14, "hs": 10, "dmg": 3124, "r": 24 }
```

Parallel to the `players` array. `r` = rounds played, used to compute ADR.

### `Round`

```json
{
  "n":    5,
  "w":    "CT",
  "cts":  3,
  "ts":   1,
  "swap": true,
  "knife": true,
  "void": true,
  "no":   5,
  "fe":   12288,
  "frames":   [ ... ],
  "kills":    [ ... ],
  "bomb":     [ ... ],
  "grenades": [ ... ],
  "shots":    [ ... ],
  "dmg":      [ ... ],
  "trails":   [ ... ],
  "flashes":  [ ... ]
}
```

- `w`: winner `"CT"`, `"T"`, or `""` (draw / incomplete)
- `cts`, `ts`: rounds won at the **start** of this round (before this round's result) by the
  team playing CT / T in this round. The score is counted per team and follows the teams across
  side swaps. Knife rounds and `void` rounds are not counted; only the rounds present in the
  file are.
- `swap`: present and `true` when the teams changed sides between the previous round and this one
- `knife`: present and `true` for a leading knife round
- `void`: present and `true` for a round that is not part of the match result: half the players
  or fewer (restart, broken recording) or, with `.dem` input, taken back by the game and played
  again. The viewer neither numbers it nor shows its winner in the round strip
- `no`: the number to show, present only on a page made with `-round`
- `fe`: freeze-end tick; used for round-elapsed-time display and frame sampling start
- `flashes`: the players blinded by a flashbang in this round (see `Blind`), in tick order.
  Omitted when there are none; the viewer reads a missing list as nobody blinded, so HTML
  data written before the list existed still loads

### `Frame`

```json
{ "tick": 13056, "p": [ [2, 8, 87, 512, -340, 64, 180, "AK-47", 5, 2300], ... ] }
```

### `PlayerState` — compact 10-element array

```
[idx, flags, hp, x, y, z, yaw, weapon, utility, money]
```

| Field | Type | Description |
|---|---|---|
| `idx` | int | Index into `players` array |
| `flags` | int | Bitmask: bit 0 = dead, bit 1 = T-side, bit 2 = bomb carrier, bit 3 = kevlar, bit 4 = helmet |
| `hp` | int | Current health (0–100) |
| `x`, `y`, `z` | int | World coordinates (rounded to nearest integer) |
| `yaw` | int | View direction in degrees (0–360) |
| `weapon` | string | Name of the weapon in hand |
| `utility` | int | Grenades carried: bit 0 = smoke, bit 1 = HE, bits 2–3 = number of flashbangs (0–2), bit 4 = molotov / incendiary, bit 5 = decoy |
| `money` | int | Money in USD |

**Flags combinations** (without the armor bits):
- `0` = CT + alive
- `1` = CT + dead
- `2` = T + alive
- `3` = T + dead
- `4` = CT + alive + bomb carrier
- `6` = T + alive + bomb carrier

### `Kill` — compact 15-element array

```
[tick, atkIdx, vicIdx, weapon, hs, atkX, atkY, vicX, vicY, assisterIdx, flashAssist, noScope, throughSmoke, attackerBlind, wallbang]
```

| Field | Description |
|---|---|
| `tick` | Game tick of the kill |
| `atkIdx` | Attacker's index in `players` |
| `vicIdx` | Victim's index in `players` |
| `weapon` | Weapon name string (e.g. `"AK-47"`) |
| `hs` | 1 = headshot, 0 = body |
| `atkX/Y` | Attacker world position at kill time |
| `vicX/Y` | Victim world position at kill time |
| `assisterIdx` | Assister's index in `players`, `-1` without an assist |
| `flashAssist`, `noScope`, `throughSmoke`, `attackerBlind`, `wallbang` | 1 or 0 |

### `BombAction` — compact 5-element array

```
[tick, action, x, y, site]
```

| `action` | Meaning |
|---|---|
| 0 | Plant begin |
| 1 | Planted (C4 armed) |
| 2 | Defuse begin |
| 3 | Defused |
| 4 | Exploded |
| 5 | Dropped |
| 6 | Picked up |

Position (`x`, `y`) is the last known bomb world position.
`site` is `"A"`, `"B"`, or `""` (not applicable for drop/pickup events).

### `Grenade` — compact 6-element array

```
[startTick, endTick, type, x, y, throwerIdx]
```

`throwerIdx` is `-1` when the thrower is unknown.

| `type` | Grenade | Duration |
|---|---|---|
| 0 | Smoke (generic/unknown team) | `endTick - startTick` |
| 1 | Flash | instant (`endTick = 0`) |
| 2 | HE | instant (`endTick = 0`) |
| 3 | Molotov / Incendiary | `endTick - startTick` |
| 4 | Smoke — CT thrower | 1152 ticks (~18 s) |
| 5 | Smoke — T thrower | 1152 ticks (~18 s) |

`endTick = 0` means instant — the JS renderer uses `GREN_FADE_TICKS` (64) for
display duration.

### `Shot` — compact 2-element array

```
[tick, playerIdx]
```

Shots are deduplicated: at most one per player per `SampleTicks` (16 tick) window.
Used to drive the muzzle-flash ring on firing players.

### `GrenadeTrail` — compact 5-element array

```
[startTick, endTick, type, throwerIdx, [[tickOffset, x, y], ...]]
```

- `startTick`: tick of `GrenadeProjectileThrow`
- `endTick`: tick of `GrenadeProjectileDestroy` (when nade hits/explodes)
- `type`: same constants as `Grenade` (4/5 for CT/T smokes)
- Points: up to 80 `[tickOffset, worldX, worldY]` triples, subsampled from
  `Trajectory`. `tickOffset` is `time.Duration.Seconds() * 64` — elapsed ticks
  from throw, not absolute game ticks.

### `Blind` — compact 4-element array

```
[tick, victimIdx, durationTicks, attackerIdx]
```

One entry of a round's `flashes`: a player blinded by a flashbang.

| Field | Description |
|---|---|
| `tick` | Game tick at which the player was blinded |
| `victimIdx` | Blinded player's index in `players`. Always alive and on a side at `tick` |
| `durationTicks` | How long the blindness lasts, counted from `tick`, at 64 ticks/s. Always > 0 |
| `attackerIdx` | Index of the player who threw the flashbang, `-1` if unknown. It can be a teammate of the victim or the victim |

A flashbang that blinds three players gives three entries on the same tick. A player who is
blinded again while still blind gets a new entry whose duration is normally at least what
was left of the earlier one; the viewer takes the longest time left over all entries that
have started, so it does not depend on that. The thrower is that of the flashbang that went
off on `tick` when the round's grenades name exactly one (see `fixBlindThrowers`); when two
flashbangs by different players go off on the same tick it is whichever the source named,
which can be the wrong one of the two.

### `Dmg` — array of `[2]int`

```
[[playerIdx, hpDamage], ...]
```

Per-damage-event log for the round. Used by the stats panel to compute per-round
damage totals. Does not include team damage.

---

## Coordinate System

CS2 world coordinates use a right-handed Z-up system. The radar image maps
world X→right and world Y→up (screen Y is inverted).

**World to canvas pixel:**

```js
function w2c(wx, wy) {
  const m = DEMO.meta, cs = canvas.width / RADAR_SIZE;
  const bx = ((wx - m.pos_x) / m.scale) * cs;
  const by = ((m.pos_y - wy)  / m.scale) * cs;   // Y flipped
  const cx = canvas.width / 2, cy = canvas.height / 2;
  return [(bx - cx) * zoom + cx + panX,
          (by - cy) * zoom + cy + panY];
}
```

**World radius to canvas pixels:**

```js
function worldRToPx(worldR) {
  return zoom * (worldR / DEMO.meta.scale) * (canvas.width / RADAR_SIZE);
}
```

---

## Zoom and Pan

State: `zoom` (default 1), `panX`, `panY` (default 0).

**Zoom to mouse cursor** (scroll wheel handler):

```js
const mx = e.offsetX, my = e.offsetY;
panX = mx - (mx - canvas.width/2 - panX) * (newZoom / zoom) - canvas.width/2;
panY = my - (my - canvas.height/2 - panY) * (newZoom / zoom) - canvas.height/2;
zoom = newZoom;
clampPan();
```

**Pan clamping** (prevents dragging map fully off screen):

```js
function clampPan() {
  const maxPan = canvas.width / 2 * (zoom - 1);
  panX = Math.max(-maxPan, Math.min(maxPan, panX));
  panY = Math.max(-maxPan, Math.min(maxPan, panY));
}
```

**Radar image position under zoom:**

```js
const imgX = canvas.width/2  * (1 - zoom) + panX;
const imgY = canvas.height/2 * (1 - zoom) + panY;
ctx.drawImage(img, imgX, imgY, sz * zoom, sz * zoom);
```

Double-click resets `zoom = 1, panX = 0, panY = 0`.

---

## Playback and Interpolation

Frames are sampled at 4 fps (every 16 ticks). The JS renderer runs at up to 60 fps
via `requestAnimationFrame`. A float `framePos` tracks the sub-frame position:

```
framePos += (deltaTime_s * speed * SAMPLE_FPS)
```

Player positions are linearly interpolated between `floor(framePos)` and
`ceil(framePos)`:

```js
const t = framePos - Math.floor(framePos);
const px = ps0[PS_X] + (ps1[PS_X] - ps0[PS_X]) * t;
```

Yaw is interpolated with shortest-arc logic to handle the 0/360 wrap.

`speed` values available: 0.5×, 1×, 2×, 4×, 8×.

---

## Stacked Rounds Mode

A second view of the same data: one player, one side, every round at once. It needs
nothing from the Go side. All of it lives in `template.html` as mode state (`stack`), a
separate `renderStack()` chosen by `render()`, and branches in the animation loop, the
scrub handler, round navigation, the round strip and the keyboard handler. The
single-round draw code (`renderScene()`) is not shared with it, and `roundIdx` /
`framePos` are not touched while the mode is on, so leaving it returns to the same round
and moment.

**Shared clock.** `stack.t` is a float number of ticks since freeze end
(`tick - round.fe`), advanced by `dt * 64 * speed`. Its length `stack.len` is the longest
round among the rounds shown. `stack.t` is not cut when rounds are switched off, so the
position comes back when they are switched on again; everything that shows or moves the
clock reads it through `stackT()`, which holds it inside `0..stack.len`. On entry the clock
takes the round time of the single-round view, or 0 if no dot would be on the map at that
time. Times are always written as the round timer writes them (`stackClock()`: 1:55 minus
the elapsed seconds, not below 0:00).

**Tracks.** Entering the mode for a player builds one track per round, for both sides:

```
{ ri, num, side, base, endT, won, s, deathT, dx, dy, dz, nades }
```

- A round is skipped when it is a knife round, a `void` round, or the player has no alive
  frame in it. `side` is the side the player has in most of their frames of the round.
- `base` is `round.fe` (the first frame's tick if it is missing); `endT` is the round's last
  frame, relative to `base`.
- `s` holds the alive samples `[t, x, y, z, yaw, hp]`, `t` relative to `base`.
- `won` is `round.w === side`, or `null` when the round has no winner.

**Lookup by tick.** A round's first frame is 0–15 ticks after its freeze end and its last
frame is off the 16-tick grid, so the position at clock time `t` is found by binary search
on the sample times and interpolated between the two neighbours (yaw along the shortest
arc), never by frame index. A hole of more than 64 ticks between two samples is held, not
interpolated. Before the first sample and after the last one the nearest sample is held for
at most 64 ticks; beyond that the player was not connected and nothing is drawn. Past
`endT` the track draws nothing but its death mark.

**Death.** The kill event with the player as victim gives the tick and the spot: the dead
flag only shows in the next sample and the body can slide after it. Only a kill event whose
tick lies between `base` and the round's last frame is used, the last one if there are
several: a round can carry a kill dated before its freeze end or after its last frame, and
the player is alive in every frame of such a round. Samples from the kill tick on are
dropped and a closing sample is added at the kill spot, so the dot walks up to it. A death
without a kill event (bomb, fall) uses the first dead sample and the last alive position,
and so does a kill event dated more than one sample before the player's last alive sample.
With neither, the player survived the round.

**Grenades.** A throw is a `trails` entry whose thrower is the player. Its effect is the
`grenades` entry of the same kind (smoke, flash, HE, molotov) that starts between the
throw and the end of the projectile (plus one sample) and lies nearest to the trail's
resting point, within 150 world units; each effect is paired once. The thrower stored on
the effect is not used. When a pair is found the arc is cut at the effect's start and its
last waypoint pinned to the effect's position; otherwise (a molotov that burns out in the
air) the arc ends at its resting point and no effect is drawn.

**Drawing order.** Radar → effects of the player's utility (fainter fills than in the
single-round view, so repeated spots add up) → throw arcs → death marks → tails → dots.
A dot is labelled with `roundNumber()`; its outline is the round result (solid bright =
won, dashed over a dark ring = lost), which does not rely on hue. On multi-level maps a
dot or a death mark on the level not shown is not skipped: the dot is drawn hollow (dark
translucent fill, dimmed facing line, outline and number at full strength, the number in a
light color) and the death mark dimmer.

**Controls.** The round strip and the rows of the round list toggle membership in
`stack.off` (kept across a side change, cleared when the player changes); rounds without a
track on the chosen side, or left out by the round filter, are inert. Dots and death marks drawn in a frame are kept in
`stack.hits` (canvas pixels) for the hover tooltip and for the click that opens a round:
`framePosAtTick()` converts `base + t` back to a frame position, the inverse of
`currentTick()`. Entering pauses the single-round playback; changing the player or the side
inside the mode leaves playback alone.

**Still views.** `stack.view` is `'rounds'`, `'util'` or `'duel'`. The last two draw everything at
once with no clock: `stillOn()` is true in both (class `stack-still` on `<body>`, which hides the
playback controls and the timeline), `utilOn()` / `duelOn()` in one. They share the round-time
window (`util.from`, `util.to`), `stack.hits` with a `line` per entry, `utilHitAt()` and the click.

**Utility view.** `renderUtil()` draws every throw in `nades` of the tracks shown, at once and
without a clock: `stack.t` is neither used nor changed. The filters live in `util` and are
kept across player, side and view changes: `offKinds`, and a window of whole seconds since
freeze end, both ends included, compared with the second of the throw. The scale of the
window is the longest round of the side, switched off or filtered out or not, so the handles do not move with
the rounds; the last position is stored as `Infinity`. Smokes and fires are drawn at their
world radius, flash and HE as a small ring of fixed size, a throw with no paired effect as a
dot at the end of its trail. Color only encodes the type. Detonations and trails have no `z`,
so on multi-level maps a throw belongs to the level the player threw from (`stackZAt()`) and
is dimmed when that level is not shown. `stack.hits` holds the throws here: `utilHitAt()`
takes the nearest line among those within 7 px of the pointer or whose effect contains it. A
click opens the round 128 ticks before the throw, not before freeze end.

`utilGroups()` finds repeated throws among those drawn: per grenade type and level, it takes
the throw with most rounds within `UTIL_GROUP_R` of its landing spot, makes those throws a
group, and repeats with the rest while a group has `UTIL_GROUP_MIN` distinct rounds. A throw
with no effect has no landing spot and is never grouped. The group is drawn at the mean of
its spots, one circle for all in the case of smokes and fires, and its number goes in the
first free place around it (`utilPlaceBadges()`). `utilIsolate()` switches off, through
`stack.off`, the rounds that are not in the group.

**Duel view.** `stackBuildDuels()` gives each track the kill events of its round, from freeze end to
the last frame, that have the player as attacker or victim and the two on different sides at that
tick. `opening` marks the round's first kill between sides, whoever took part in it. `renderDuel()`
draws them in the colour of the attacker's side over a dark edge, with a dot at the attacker and a
cross at the victim. Kills have no `z`, so the level is the player's own (`stackZAt()`).

**Picking the player.** Player rows do nothing in the single-round view. `toggleStack()`
with no player yet sets `stack.pick` (class `stack-pick` on `<body>`: a prompt above the
rows, pointer cursor and hover on them) while the single-round view goes on; the next
`pointerdown` on a row enters the mode for that player on the row's side. Rows are
rewritten on every frame, hence one delegated listener and a `data-pidx` attribute on the
row element. Once a player is set, `toggleStack()` reopens it directly and the dropdown of
the mode's panel changes it.

**Keyboard.** The key handler ignores keys whose target is not `<body>`, and a clicked
button or a dragged timeline keeps the focus. `S`, and `Esc` while the mode is on or a
player is being picked, are therefore handled before that check, for every target except
the dropdown (which uses both keys itself). The other keys are unchanged.

---

## Round Filter

Works in the single-round view and in stacked rounds mode, from data the page already has.
`filt` holds one set of values per group (`res`, `site`, `awp`); `filterChips()` lists the
buttons of the current view and `filterMatch(ri)` is true when, for every group with a value
on, the round has one of them. Only values with a button in the current view count.

- **Result.** Stored as the winner (`'CT'` / `'T'`) in the single-round view and as `'won'` /
  `'lost'` in the mode; `enterStack()` and `exitStack()` translate one into the other with
  the player's side.
- **Plant site.** The site of the round's first `planted` action.
- **AWP.** The data has the weapon in hand, not the inventory. A player counts if the AWP is
  their active weapon in a frame of the first `AWP_START_SEC` seconds after freeze end: most
  buyers have taken it out by then, and nearly all first sightings after that are pick-ups.
  The single-round view asks for anyone on a side, the mode for the stacked player.

`roundFact()` computes the last two once per round. In the single-round view a round that does
not match only gets the class `f-out` and is skipped by `stepRound()`. In the mode
`stackPickTracks()` leaves it out of `stack.tracks`, so the map, the list, the clock's length
and the repeated throws follow with no code of their own; `stack.off` is a separate choice
and survives the filter. Closing the filter clears it, so none is ever on without being seen.

`changeRound(delta)` is not used by the viewer itself: it is for pages that show it in a frame.
They read the current round from `#round-lbl` (`Round X/Y`) and pass the difference to the round
they want. It counts numbered rounds and ignores the filter, so keep both the label's format and
its meaning.

The filter can add a line to the controls, so the canvas is resized by a `ResizeObserver` on
its container instead of the window's `resize` event.

---

## Rendering Order

Each frame is rendered in this order (painter's algorithm — later items appear on top):

1. Radar image (with zoom/pan transform)
2. Active smokes (semi-transparent circles, drawn first so players appear on top)
3. Active molotovs
4. Grenade trails (throw arcs, fading)
5. HE / flash burst rings
6. Bomb marker (`B` text circle)
7. Kill flash markers (expanding ring at kill positions)
8. Players (alive, then dead — dead drawn first so alive appear on top)
   - For each alive player: direction line → circle → C4 badge → shoot flash ring → name label
   - The circle is a dark disc with a dark edge, then the health fill, then the outline in
     the side color. The fill is the circular segment from the bottom up to `hp`% of the
     height. Its color is the side color blended towards white by `left / BLIND_FULL_TICKS`
     (capped at 1), where `left` is the blindness the player has left at the current tick:
     the largest `tick + durationTicks − now` over the round's `flashes` for that player
     that have started. The dark disc is blended towards a mid grey by the same weight, so
     that blindness also shows when the fill is only a sliver; white over grey still gives
     the health level. Being a function of the current tick only, it is right after
     scrubbing in either direction. `hp` is the value of the keyframe being approached,
     the same one the right panel shows; dead players are drawn as before
   - Stacked rounds mode draws neither: its dots carry the round number and their outline
     is the round result, and a dark dot there already means "on the other level"
9. Kill feed (DOM overlay, not canvas)
10. Tooltip (DOM overlay)

---

## Kill Feed

The kill feed is a DOM overlay (not canvas), positioned absolute top-right.
It shows the last `KILL_FEED_MAX = 8` entries, merged from three event streams:

```js
const merged = [
  ...kills.map(k   => ({ t: k[K_TICK],  type: 'kill', data: k  })),
  ...bombEvts.map(b => ({ t: b[BA_TICK], type: 'bomb', data: b  })),
  ...nadeEvts.map(g => ({ t: g[GR_ST],  type: 'nade', data: g  })),
].sort((a, b) => a.t - b.t)
 .filter(ev => ev.t <= currentTick)
 .slice(-KILL_FEED_MAX);
```

The feed re-renders only when the set of visible events changes (tracked by a
signature string), avoiding DOM thrashing on every frame.

---

## Stats Panel

The stats panel is a right-side collapsible panel showing a table of:
`Player | K | D | HS% | DMG` for the **current round**.

Stats are derived at render time from `round.kills` (for K/D/HS) and `round.dmg`
(for damage totals), not from the global `data.stats` (which are match totals).
The panel header reads "Round N Stats" and updates when the round changes.

---

## Multi-Level Maps

For maps with multiple vertical levels (de_nuke, de_train, de_vertigo), two radar
images are embedded. The JS viewer determines which level to use based on the
player's `z` coordinate relative to `lower_z_max`:

```js
const onLower = ps[PS_Z] < DEMO.lower_z_max;
```

A toggle button (Upper/Lower) also allows manual override.
The appropriate image is drawn before player rendering.

---

## Map Coordinate Metadata

From `internal/maps/maps.go`:

| Map | PosX | PosY | Scale |
|---|---|---|---|
| de_ancient | -2953 | 2164 | 5.0 |
| de_anubis | -2796 | 3328 | 5.22 |
| de_cache | -2000 | 3250 | 5.5 |
| de_dust2 | -2476 | 3239 | 4.4 |
| de_inferno | -2087 | 3870 | 4.9 |
| de_mirage | -3230 | 1713 | 5.0 |
| de_nuke | -3453 | 2887 | 7.0 |
| de_overpass | -4831 | 1781 | 5.2 |
| de_train | -2308 | 2078 | 4.082077 |
| de_vertigo | -3168 | 1762 | 4.0 |

Lower level Z thresholds:

| Map | ZMax |
|---|---|
| de_nuke | -495 |
| de_train | -130 |
| de_vertigo | 11700 |

---

## Constants Reference

| Constant | Value | Meaning |
|---|---|---|
| `SampleTicks` | 16 | Ticks between frame captures (parser) |
| `RADAR_SIZE` | 1024 | Radar image width/height in pixels |
| `SAMPLE_FPS` | 4 | Keyframes per second |
| `PLAYER_R` | 8 | Player dot radius (canvas px at zoom=1) |
| `DIR_LEN` | 18 | Direction line length (canvas px at zoom=1) |
| `KILL_FLASH_TICKS` | 48 | Kill position flash duration (~0.75 s) |
| `KILL_FEED_MAX` | 8 | Max entries in kill feed |
| `SMOKE_WORLD_R` | 170 | Smoke world-unit radius |
| `MOLOTOV_WORLD_R` | 120 | Molotov world-unit radius |
| `GREN_FADE_TICKS` | 64 | HE/flash display duration (1 s at 64 tick/s) |
| `SHOOT_FLASH_TICKS` | 12 | Muzzle flash ring duration (~0.19 s) |
| `BLIND_FULL_TICKS` | 160 | Blindness left (2.5 s) from which a player dot is fully white |
| `BOMB_FLASH_PERIOD` | 32 | Bomb blink period when planting (~0.5 s) |
| `TRAIL_FADE_TICKS` | 96 | Grenade trail fade duration after landing (~1.5 s) |
| `STACK_TAIL_TICKS` | 224 | Stacked rounds: path kept behind each dot (3.5 s) |
| `STACK_GAP_TICKS` | 64 | Stacked rounds: longest hole between samples that is interpolated |
| `STACK_SEEK_TICKS` | 128 | Stacked rounds: ◀ ▶ step (2 s) |
| `STACK_NADE_R` | 150 | Stacked rounds: max world distance from a throw's resting point to its effect |
| `AWP_START_SEC` | 20 | Round filter: an AWP first in hand later than this does not count |
| `UTIL_LEAD_TICKS` | 128 | Utility view: a throw opens its round this long before it (2 s) |
| `UTIL_HIT_PX` | 7 | Utility view: pointer distance to a throw line that counts as hover |
| `UTIL_GROUP_R` | 80 | Utility view: world distance from the central landing spot within which throws are a repeat |
| `UTIL_GROUP_MIN` | 3 | Utility view: rounds a repeat needs to get a number |

Smoke/molotov durations (parser-side):

| Grenade | Parser ticks | Approx. duration |
|---|---|---|
| Smoke | 1152 | ~18 s |
| Molotov / Incendiary | 448 | ~7 s |

---

## Known Limitations and Trade-offs

**Grenade duration is fixed, not event-driven.** Smoke and molotov end-ticks are set
to `startTick + constant` rather than from `SmokeExpired` / `InfernoExpired` events.
This was chosen to avoid a cross-round boundary bug: the `Expired` events can fire
after `data.Rounds = append(data.Rounds, *cur)` copies the round, so mutations to
the round after appending would be lost. The fixed duration matches the in-game
durations closely enough for practical use.

**Shot deduplication caps rate at 1 shot per SampleTicks window.** Rapid-fire weapons
(e.g. SMGs) may show fewer flash rings than actual shots, but this prevents the
`shots` array from bloating with hundreds of entries per burst.

**Grenade trajectory uses `Trajectory[i].Time`**, a `time.Duration` field recording
elapsed real time from throw. Converting to ticks: `tickOffset = Time.Seconds() * 64`.
This is accurate for 64-tick demos; POV demos may behave differently.

**Only one player index per player.** If a player disconnects and reconnects with a
different `SteamID64` (rare in FACEIT/ESEA), they will appear as two separate entries
in the players array.

**Rounds with fewer than 5 frames are discarded.** This filters out warmup rounds and
knife rounds that end immediately.
