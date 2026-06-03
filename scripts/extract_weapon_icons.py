#!/usr/bin/env python3
"""Extract CS2 equipment icon SVGs from pak01_dir.vpk and embed them in template.html.

The icons live at panorama/images/icons/equipment/<name>.vsvg_c inside the VPK.
Each vsvg_c file has a Source 2 resource header followed by the raw SVG text.

Usage:
    # Just extract SVG files to inspect them
    python3 extract_weapon_icons.py --extract-only [--out <dir>]

    # Extract AND patch template.html in-place
    python3 extract_weapon_icons.py [--game-dir <path>] [--template <path>]

Defaults:
    game-dir: /mnt/c/Program Files (x86)/Steam/steamapps/common/Counter-Strike Global Offensive
    template: ../internal/viewer/template.html
"""

import argparse
import re
import struct
import sys
from pathlib import Path

DEFAULT_GAME_DIR = "/mnt/c/Program Files (x86)/Steam/steamapps/common/Counter-Strike Global Offensive"
DEFAULT_TEMPLATE = Path(__file__).parent.parent / "internal" / "viewer" / "template.html"

# Map VPK icon filenames → JS key names used in WEP_IMGS / wepIcon()
ICON_MAP = {
    # Rifles
    "ak47":            "AK-47",
    "aug":             "AUG",
    "famas":           "FAMAS",
    "galilar":         "Galil AR",
    "m4a1":            "M4A4",
    "m4a1_silencer":   "M4A1-S",
    "sg556":           "SG 553",
    # Snipers
    "awp":             "AWP",
    "ssg08":           "SSG 08",
    "scar20":          "SCAR-20",
    "g3sg1":           "G3SG1",
    # SMGs
    "mac10":           "MAC-10",
    "mp9":             "MP9",
    "mp5sd":           "MP5-SD",
    "ump45":           "UMP-45",
    "p90":             "P90",
    "bizon":           "PP-Bizon",
    "mp7":             "MP7",
    # Shotguns
    "nova":            "Nova",
    "xm1014":          "XM1014",
    "mag7":            "MAG-7",
    "sawedoff":        "Sawed-Off",
    # Heavy
    "m249":            "M249",
    "negev":           "Negev",
    # Pistols
    "deagle":          "Desert Eagle",
    "glock":           "Glock-18",
    "usp_silencer":    "USP-S",
    "hkp2000":         "P2000",
    "fiveseven":       "Five-SeveN",
    "tec9":            "Tec-9",
    "cz75a":           "CZ75 Auto",
    "elite":           "Dual Berettas",
    "revolver":        "R8 Revolver",
    "p250":            "P250",
    # Grenades
    "smokegrenade":    "Smoke Grenade",
    "flashbang":       "Flashbang",
    "hegrenade":       "HE Grenade",
    "molotov":         "Molotov Cocktail",
    "incgrenade":      "Incendiary Grenade",
    "decoy":           "Decoy Grenade",
    # Melee / misc
    "knife":           "Knife_CT",
    "knife_t":         "Knife_T",
    "taser":           "Zeus x27",
    "c4":              "C4",
}


def read_cstring(f):
    b = b""
    while True:
        c = f.read(1)
        if c in (b"\x00", b""):
            return b.decode("utf-8", errors="replace")
        b += c


def scan_vpk(vpk_dir_path: str, path_filter: str, ext_filter: str) -> dict:
    """Return {name: (archive_index, offset, length, preload)} for matching entries."""
    found = {}
    with open(vpk_dir_path, "rb") as f:
        f.read(28)  # skip header
        while True:
            ext = read_cstring(f)
            if not ext:
                break
            while True:
                path = read_cstring(f)
                if not path:
                    break
                while True:
                    name = read_cstring(f)
                    if not name:
                        break
                    _crc          = f.read(4)
                    preload_bytes = struct.unpack("<H", f.read(2))[0]
                    archive_index = struct.unpack("<H", f.read(2))[0]
                    entry_offset  = struct.unpack("<I", f.read(4))[0]
                    entry_length  = struct.unpack("<I", f.read(4))[0]
                    _term         = struct.unpack("<H", f.read(2))[0]
                    preload       = f.read(preload_bytes)
                    if ext == ext_filter and path == path_filter:
                        found[name] = (archive_index, entry_offset, entry_length, preload)
    return found


def extract_entry(vpk_dir_path: str, archive_index: int, offset: int, length: int, preload: bytes) -> bytes:
    data = preload
    if length > 0:
        pak = vpk_dir_path.replace("_dir.vpk", f"_{archive_index:03d}.vpk")
        with open(pak, "rb") as f:
            f.seek(offset)
            data += f.read(length)
    return data


def vsvg_to_svg(data: bytes) -> str | None:
    """Extract the raw SVG string from a compiled vsvg_c resource."""
    idx = data.find(b"<svg")
    if idx < 0:
        return None
    svg_bytes = data[idx:]
    # find closing tag
    end = svg_bytes.rfind(b"</svg>")
    if end >= 0:
        svg_bytes = svg_bytes[:end + 6]
    return svg_bytes.decode("utf-8", errors="replace")


def normalize_svg(svg: str) -> str:
    """Prepare SVG for inline embedding in HTML:
    - replace hardcoded fill/stroke colors with currentColor so CSS can tint them
    - strip XML declaration and unnecessary attributes
    - collapse whitespace
    """
    # Replace hardcoded white (#fff / white) fills with currentColor
    # CS2 icons are typically white-on-transparent; we want them to inherit color
    svg = re.sub(r'\bfill="white"', 'fill="currentColor"', svg)
    svg = re.sub(r'\bfill="#[Ff]{3,6}"', 'fill="currentColor"', svg)
    svg = re.sub(r'\bfill="#fff"', 'fill="currentColor"', svg, flags=re.IGNORECASE)
    svg = re.sub(r'\bstroke="white"', 'stroke="currentColor"', svg)
    svg = re.sub(r'\bstroke="#[Ff]{3,6}"', 'stroke="currentColor"', svg, flags=re.IGNORECASE)

    # Collapse whitespace between tags for smaller embedding
    svg = re.sub(r'>\s+<', '><', svg)
    svg = re.sub(r'\s{2,}', ' ', svg)
    svg = svg.strip()
    return svg


def build_js_block(icons: dict[str, str]) -> str:
    """Build the JS const WEP_SVG_ICONS = { ... }; block."""
    lines = ["const WEP_SVG_ICONS = {"]
    for js_key, svg in sorted(icons.items()):
        escaped = svg.replace("\\", "\\\\").replace("`", "\\`").replace("${", "\\${")
        lines.append(f'  {json_str(js_key)}:`{escaped}`,')
    lines.append("};")
    return "\n".join(lines)


def json_str(s: str) -> str:
    return '"' + s.replace('"', '\\"') + '"'


def patch_template(template_path: Path, icons: dict[str, str]) -> None:
    """Patch template.html:
    1. Replace/insert WEP_SVG_ICONS block (between markers or after WEP_SVGS).
    2. Update wepIcon() and nadeIcon() to check WEP_SVG_ICONS before WEP_SVGS fallback.
    3. Update player-panel ui() to check WEP_SVG_ICONS too.
    """
    html = template_path.read_text(encoding="utf-8")

    js_block = build_js_block(icons)

    # Insert/replace after the WEP_SVGS block (ends with decoy line then "};")
    marker_start = "// ── WEAPON_SVG_ICONS_START ──"
    marker_end   = "// ── WEAPON_SVG_ICONS_END ──"

    if marker_start in html:
        # Replace existing block
        pattern = re.escape(marker_start) + r".*?" + re.escape(marker_end)
        replacement = f"{marker_start}\n{js_block}\n{marker_end}"
        html = re.sub(pattern, replacement, html, flags=re.DOTALL)
        print("  Replaced existing WEP_SVG_ICONS block in template.")
    else:
        # Insert after WEP_SVGS closing brace
        insert_after = "};\nconst WEP_CAT ="
        if insert_after not in html:
            print("ERROR: Could not find insertion point in template. Check WEP_SVGS / WEP_CAT.")
            sys.exit(1)
        replacement = f"}};\n{marker_start}\n{js_block}\n{marker_end}\nconst WEP_CAT ="
        html = html.replace(insert_after, replacement, 1)
        print("  Inserted WEP_SVG_ICONS block into template.")

    # Patch wepIcon() to use WEP_SVG_ICONS before the generic WEP_SVGS category fallback
    old_wepicon = (
        "  const svg = cat ? WEP_SVGS[cat] : null;\n"
        "  return svg ? `<span class=\"kf-wico\">${svg}</span>` : `<span class=\"kf-weapon\">${esc(w)}</span>`;"
    )
    new_wepicon = (
        "  const svgIcon = WEP_SVG_ICONS[imgKey] || (cat ? null : null);\n"
        "  if (svgIcon) return `<span class=\"kf-wico\">${svgIcon}</span>`;\n"
        "  const svg = cat ? WEP_SVGS[cat] : null;\n"
        "  return svg ? `<span class=\"kf-wico\">${svg}</span>` : `<span class=\"kf-weapon\">${esc(w)}</span>`;"
    )
    if old_wepicon in html:
        html = html.replace(old_wepicon, new_wepicon, 1)
        print("  Patched wepIcon() to check WEP_SVG_ICONS.")
    else:
        print("  WARNING: wepIcon() fallback pattern not found — skipping patch.")

    # Patch nadeIcon() to use WEP_SVG_ICONS before WEP_SVGS
    old_nadeicon = (
        "  const svg = WEP_SVGS[NADE_TR_CAT[type]];\n"
        "  return svg ? `<span class=\"kf-wico\" style=\"color:${color}\">${svg}</span>` : '';"
    )
    new_nadeicon = (
        "  const svgIcon2 = WEP_SVG_ICONS[w];\n"
        "  if (svgIcon2) return `<span class=\"kf-wico\" style=\"color:${color}\">${svgIcon2}</span>`;\n"
        "  const svg = WEP_SVGS[NADE_TR_CAT[type]];\n"
        "  return svg ? `<span class=\"kf-wico\" style=\"color:${color}\">${svg}</span>` : '';"
    )
    if old_nadeicon in html:
        html = html.replace(old_nadeicon, new_nadeicon, 1)
        print("  Patched nadeIcon() to check WEP_SVG_ICONS.")
    else:
        print("  WARNING: nadeIcon() fallback pattern not found — skipping patch.")

    # Patch player-panel ui() to check WEP_SVG_ICONS
    old_ui = (
        "          const src = WEP_IMGS[name];\n"
        "          return src\n"
        "            ? `<span class=\"hp-uico\" title=\"${title}\"><img src=\"${src}\"></span>`\n"
        "            : `<span class=\"hp-uico\" style=\"color:${color}\" title=\"${title}\">${fallbackSvg}</span>`;"
    )
    new_ui = (
        "          const src = WEP_IMGS[name];\n"
        "          const svgIco = !src ? WEP_SVG_ICONS[name] : null;\n"
        "          return src\n"
        "            ? `<span class=\"hp-uico\" title=\"${title}\"><img src=\"${src}\"></span>`\n"
        "            : svgIco\n"
        "            ? `<span class=\"hp-uico\" style=\"color:${color}\" title=\"${title}\">${svgIco}</span>`\n"
        "            : `<span class=\"hp-uico\" style=\"color:${color}\" title=\"${title}\">${fallbackSvg}</span>`;"
    )
    if old_ui in html:
        html = html.replace(old_ui, new_ui, 1)
        print("  Patched player-panel ui() to check WEP_SVG_ICONS.")
    else:
        print("  WARNING: player-panel ui() pattern not found — skipping patch.")

    template_path.write_text(html, encoding="utf-8")
    print(f"  Written: {template_path}")


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--game-dir", default=DEFAULT_GAME_DIR)
    parser.add_argument("--template", default=str(DEFAULT_TEMPLATE))
    parser.add_argument("--extract-only", action="store_true",
                        help="Write SVG files to --out dir, do not patch template")
    parser.add_argument("--out", default="/tmp/cs2-weapon-icons",
                        help="Output directory for --extract-only mode")
    args = parser.parse_args()

    game_dir = Path(args.game_dir)
    vpk_path = str(game_dir / "game" / "csgo" / "pak01_dir.vpk")

    print(f"Scanning {vpk_path} ...")
    found = scan_vpk(vpk_path, "panorama/images/icons/equipment", "vsvg_c")
    print(f"Found {len(found)} equipment vsvg_c entries.\n")

    icons: dict[str, str] = {}  # JS key → normalized SVG string

    for vpk_name, (arch, off, length, preload) in sorted(found.items()):
        js_key = ICON_MAP.get(vpk_name)
        raw = extract_entry(vpk_path, arch, off, length, preload)
        svg = vsvg_to_svg(raw)
        if svg is None:
            print(f"  SKIP {vpk_name}: no <svg found")
            continue
        svg = normalize_svg(svg)

        if args.extract_only:
            out_dir = Path(args.out)
            out_dir.mkdir(parents=True, exist_ok=True)
            (out_dir / f"{vpk_name}.svg").write_text(svg, encoding="utf-8")

        if js_key:
            icons[js_key] = svg
            print(f"  ✓ {vpk_name}.vsvg_c  →  \"{js_key}\"  ({len(svg)} chars)")
        else:
            if args.extract_only:
                print(f"  ? {vpk_name}.vsvg_c  (not in ICON_MAP, saved to file)")
            # else silently skip unmapped entries

    print(f"\n{len(icons)} icons ready for embedding.\n")

    if args.extract_only:
        print(f"SVGs written to {args.out}/")
        return

    template_path = Path(args.template)
    print(f"Patching {template_path} ...")
    patch_template(template_path, icons)
    print("\nDone. Rebuild demoview to pick up changes:")
    print("  cd ~/git/cs/cs-demo-viewer && go build -o demoview ./cmd/demoview/")


if __name__ == "__main__":
    main()
