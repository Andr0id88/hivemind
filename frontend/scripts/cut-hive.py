#!/usr/bin/env python3
"""Cut the live hive's pieces out of Agent Hive (assets/terminal-agent-hive.png).

A dev-time tool, not part of `make test`; needs Pillow. Run from anywhere:
    python3 frontend/scripts/cut-hive.py [hub node floor logo]
It writes frontend/src/assets/hive/{hub,node,floor,logo}.webp. The boxes and
outlines in assets/hive/cuts.json are in the picture's own pixels;
lib/hive/layout.ts reads the same boxes to place and fit the pieces.
"""
import argparse
import json
from pathlib import Path
from PIL import Image, ImageDraw, ImageFilter

ASSETS = Path(__file__).resolve().parent.parent / "src" / "assets"
SRC = ASSETS / "terminal-agent-hive.png"
OUT = ASSETS / "hive"
CUTS = json.loads((OUT / "cuts.json").read_text())


def polygon_cut(im, name):
    """Keep the source pixels inside the traced casing, antialiasing its edge.

    The dark lower casing is opaque too: using brightness as alpha would
    let animated cables shine through it. Supersampling smooths the outline
    without the broad feather that used to soften/erase the metal rims.
    """
    box, outline = CUTS[name]["box"], CUTS[name]["outline"]
    c = im.crop(box)
    scale = 4
    m = Image.new("L", (c.width * scale, c.height * scale))
    ImageDraw.Draw(m).polygon([(round((x - box[0]) * scale), round((y - box[1]) * scale)) for x, y in outline], fill=255)
    c.putalpha(m.resize(c.size, Image.Resampling.LANCZOS))
    return c


def hub(im):
    # The frame, the core and the base with its lit sockets; the cables that
    # leave it are cut off at its edge (the app draws its own).
    return polygon_cut(im, "hub")


def node(im):
    # The top node: lid, screen, body and its cable sockets. Its white >_ is
    # painted out so each session can light its own in its agent's colour.
    box = CUTS["node"]["box"]
    sprite = polygon_cut(im, "node")
    rgb, alpha = sprite.convert("RGB"), sprite.getchannel("A")
    # Cover just the two glyphs and their glow. A bright-pixel threshold over the
    # whole display also caught and blurred its lower-left metallic bevel.
    glyph = Image.new("L", sprite.size)
    draw = ImageDraw.Draw(glyph)
    for x0, y0, x1, y1 in ((1082, 119, 1111, 151), (1106, 138, 1134, 153)):
        draw.rounded_rectangle((x0 - box[0], y0 - box[1], x1 - box[0], y1 - box[1]), radius=4, fill=255)
    glyph = glyph.filter(ImageFilter.GaussianBlur(2))
    screen = rgb.filter(ImageFilter.MedianFilter(21)).filter(ImageFilter.GaussianBlur(3))
    clean = Image.composite(screen, rgb, glyph)
    clean.putalpha(alpha)
    return clean


def floor(im):
    # Hex tiles with no node among them, faded in at the top and the sides.
    f = im.crop(CUTS["floor"]["box"])
    w, h = f.size
    m = Image.new("L", f.size)
    for y in range(h):
        for x in range(w):
            m.putpixel((x, y), int(255 * min(1, y / 90) * min(1, x / 70, (w - 1 - x) / 70)))
    f.putalpha(m)
    return f


def logo(im):
    # On near-black: brightness is how much of it there is.
    c = im.crop(CUTS["logo"]["box"])
    out = Image.new("RGBA", c.size)
    src, dst = c.load(), out.load()
    for y in range(c.size[1]):
        for x in range(c.size[0]):
            r, g, b = src[x, y]
            a = max(0, min(255, int((0.3 * r + 0.59 * g + 0.11 * b - 14) * 3.2)))
            if a:
                dst[x, y] = (min(255, r * 255 // a), min(255, g * 255 // a), min(255, b * 255 // a), a)
    return out


def main():
    cuts = {"hub": hub, "node": node, "floor": floor, "logo": logo}
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("pieces", nargs="*", choices=list(cuts), help="pieces to rebuild (default: all)")
    args = parser.parse_args()
    im = Image.open(SRC).convert("RGB")
    assert list(im.size) == CUTS["source"], f"{SRC} is {im.size}, the outlines are for {CUTS['source']}"
    OUT.mkdir(exist_ok=True)
    for name in args.pieces or cuts:
        path = OUT / f"{name}.webp"
        # These sprites are also the cable-light occlusion masks. Preserve
        # their original detail and exact alpha, including the black casing.
        cuts[name](im).save(path, "WEBP", lossless=name in ("hub", "node"), quality=90, method=6)
        print(f"{path.relative_to(ASSETS.parent.parent)}  {path.stat().st_size // 1024} KiB")


if __name__ == "__main__":
    main()
