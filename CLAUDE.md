# CLAUDE.md — cs-demo-viewer

## Purpose

Generates a self-contained HTML round-replay viewer from a CS2 `.dem`, `.csraw2.tar` or `.csdem.gz` file.

## Build

```sh
cd cs-demo-viewer
go build -o demoview ./cmd/demoview/
```

The `.csraw2.tar` format (types, reader, spec) is the `github.com/pableeee/csraw` module, a
repository of its own; `go.mod` names the version used. Format changes are made and tagged
there, never here.

## Usage

```sh
./demoview match.dem                     # outputs match.html alongside the demo
./demoview match.csdem.gz                # also accepts .csdem.gz (converted demos)
./demoview match.csraw2.tar              # and .csraw2.tar (current converted format)
./demoview -round 18 -o r18.html match.dem  # only that round, by its number in the viewer
./demoview -dir ~/demos/event/ -o ~/replays/  # every input file of a directory
./demoview -o /path/to/output.html match.dem
./demoview -o /path/to/output.html match.csdem.gz
```

Flags must come **before** the positional argument (Go standard flag behavior).

## Output

A single `.html` file with everything embedded (map radar PNG as base64, demo data as gzipped JSON in base64).
Open in any modern browser — no server required.

## Supported maps

de_ancient, de_anubis, de_cache, de_dust2, de_inferno, de_mirage, de_nuke, de_overpass, de_train, de_vertigo

Multi-level maps (de_nuke, de_train, de_vertigo) include both upper and lower radars.
The viewer's Upper/Lower toggle shows the appropriate level.

## Architecture

```
cmd/demoview/main.go          entry point, flag parsing
internal/demo/parser.go       .dem → DemoData (demoinfocs-golang v5)
internal/demo/unified_reader.go .csdem.gz → DemoData
internal/demo/csraw2_reader.go .csraw2.tar → DemoData (read with the csraw module, then through the .csdem.gz conversion)
internal/demo/normalize.go    clean-up shared by all inputs (teams, side swaps, score, flashes)
internal/maps/maps.go         map metadata + go:embed radar PNGs
internal/viewer/viewer.go     DemoData + map → self-contained HTML
internal/viewer/template.html HTML/JS viewer (injected with JSON data)
internal/maps/overviews/*.png pre-extracted radar images (from CS2 VPK)
```

## JSON data format (embedded in HTML)

Full reference: `docs/design.md`. Compact arrays:

PlayerState is a 10-element array: `[idx, flags, hp, x, y, z, yaw, weapon, utility, money]`
- flags bits: 0=dead, 1=T (else CT), 2=bomb carrier, 3=has kevlar, 4=has helmet
  (so the low two bits are 0=CT+alive, 1=CT+dead, 2=T+alive, 3=T+dead)
- x, y, z: world coordinates (integer); yaw: degrees (integer)
- weapon: active weapon name; utility bits: 0=smoke, 1=HE, 2-3=flash count (0-2), 4=molotov/incendiary, 5=decoy

Kill is a 15-element array: `[tick, atkIdx, vicIdx, weapon, hs, atkX, atkY, vicX, vicY, assisterIdx, flashAssist, noScope, throughSmoke, attackerBlind, wallbang]`
- flag fields are 0/1; assisterIdx is -1 if there is no assist

Grenade is a 6-element array: `[startTick, endTick, type, x, y, throwerIdx]`
- type: 0=smoke, 1=flash, 2=HE, 3=molotov, 4=smoke-CT, 5=smoke-T; endTick=0 means instant

GrenadeTrail: `[startTick, endTick, type, throwerIdx, [[tickOffset, x, y], ...]]`

Blind (round key `flashes`, omitted when empty) is a 4-element array: `[tick, victimIdx, durationTicks, attackerIdx]`
- durationTicks at 64 ticks/s; attackerIdx is the flashbang's thrower, -1 if unknown

BombAction: `[tick, action, x, y, site]`; Shot: `[tick, playerIdx]`

Round also carries `cts` / `ts` (rounds won at round start by the team playing each side),
`no` (the number to show, only on a page made with `-round`)
and the optional flags `swap` (teams changed sides before this round), `knife` and `void`
(not part of the result); knife and void rounds are not numbered or counted.

## Sampling

Positions are sampled every 16 ticks (4 fps at 64 tick/s). The JS viewer interpolates
between keyframes for smooth 60 fps playback.

## Radar image extraction

The bundled PNGs in `internal/maps/overviews/` were extracted from the CS2 game files
(`game/csgo/pak01_dir.vpk`) using the `scripts/extract_overviews.py` script.
Re-extract when Valve updates a map's radar.

## Documentation rule

Any change to flags, data formats, or supported maps must be reflected in `README.md`.
