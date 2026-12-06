#!/usr/bin/env python3
"""Build the installer's artwork from assets/icon-full.svg.

Writes (both are build outputs, not committed):

  dist/installer-sidebar.bmp   164x314, shown on the welcome and finish pages
  dist/installer-header.bmp    150x57, shown at the top of the other pages

NSIS needs 24-bit BMP files. Requires Python 3, Pillow (Debian/Ubuntu:
apt install python3-pil) and rsvg-convert. Run from the repository root:

  python3 tools/make_installer_art.py
"""
import os
import re
import subprocess
import tempfile

from PIL import Image

SLATE_TOP, SLATE_BOTTOM = "#3a4049", "#1b1f25"
ORANGE, BLUE, MUTED = "#f07c26", "#4fb3ff", "#b8c0ca"
FONT = "DejaVu Sans, Segoe UI, Arial, sans-serif"


def icon_body():
    """The drawing inside assets/icon-full.svg, to embed in other SVGs."""
    svg = open("assets/icon-full.svg", encoding="utf-8").read()
    body = re.search(r"<svg[^>]*>(.*)</svg>", svg, re.S).group(1)
    # Drop any <metadata> (such as embedded content credentials): it may use
    # namespaces declared on the outer <svg>, which isn't copied.
    return re.sub(r"<metadata>.*?</metadata>", "", body, flags=re.S)


def render(svg, width, height):
    with tempfile.TemporaryDirectory() as tmp:
        src, out = os.path.join(tmp, "art.svg"), os.path.join(tmp, "art.png")
        with open(src, "w", encoding="utf-8") as f:
            f.write(svg)
        subprocess.run(["rsvg-convert", "-w", str(width), "-h", str(height), src, "-o", out], check=True)
        return Image.open(out).convert("RGBA")


def save_bmp(img, path, background):
    flat = Image.new("RGB", img.size, background)
    flat.paste(img, mask=img.split()[3])
    flat.save(path, "BMP")


def sidebar():
    w, h = 164, 314
    return f"""<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}">
  <defs>
    <linearGradient id="bg" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="{SLATE_TOP}"/><stop offset="1" stop-color="{SLATE_BOTTOM}"/>
    </linearGradient>
  </defs>
  <rect width="{w}" height="{h}" fill="url(#bg)"/>
  <rect y="{h - 6}" width="{w}" height="6" fill="{ORANGE}"/>
  <g transform="translate(26 34) scale(0.4375)">{icon_body()}</g>
  <text x="{w / 2}" y="186" text-anchor="middle" font-family="{FONT}" font-size="17"
        font-weight="bold" fill="#ffffff">Slicer Handoff</text>
  <rect x="{w / 2 - 20}" y="196" width="40" height="3" rx="1.5" fill="{ORANGE}"/>
  <text x="{w / 2}" y="222" text-anchor="middle" font-family="{FONT}" font-size="11" fill="{MUTED}">Every .3mf, opened in</text>
  <text x="{w / 2}" y="238" text-anchor="middle" font-family="{FONT}" font-size="11" fill="{MUTED}">the right slicer.</text>
</svg>"""


def header():
    w, h = 150, 57
    return f"""<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}">
  <g transform="translate({w - 52} 6) scale(0.1758)">{icon_body()}</g>
</svg>"""


def main():
    os.makedirs("dist", exist_ok=True)
    save_bmp(render(sidebar(), 164, 314), "dist/installer-sidebar.bmp", SLATE_BOTTOM)
    save_bmp(render(header(), 150, 57), "dist/installer-header.bmp", "#ffffff")
    print("wrote dist/installer-sidebar.bmp and dist/installer-header.bmp")


if __name__ == "__main__":
    main()
