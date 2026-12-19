# Changelog

All notable changes to `cs-demo-viewer`. Dates are commit dates.

## Unreleased

### Added
- **Drawing overlay** — freehand annotations on top of the map. `Draw` button or `D` toggles
  draw mode with five color swatches; `Clear` or `C` removes all strokes; `Esc` exits draw
  mode. Strokes are stored in normalized map coordinates so they stay anchored across
  zoom, pan and window resize. (2026-09-10)
- **Round selector strip** — one numbered button per round above the timeline. The
  underline color shows the winning side and a divider marks half-time. Clicking a button
  jumps straight to that round; the ◀ ▶ arrows still work. (2026-09-10)

### Changed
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
- Grenade trajectory landing point for demos with corrupt CS2 timestamps. (2026-06-03)
- HE / flash grenade trail rendering, and corrected `.csdem.gz` docs. (2026-03-26)
- Freeze-time frame skip. (2026-03-23)

## Earlier

- Wallbang kill flag in the kill feed. (2026-03-23)
- `.csdem.gz` (converted demo) input support. (2026-03-01)
- Radar extraction script no longer hardcodes a local Steam path. (2026-02-26)
