#!/usr/bin/env python3
"""Compare two chen screenshots and name the regions that changed.

This is the prototype for the design discussion (chen-tpt): text first, then
tiles, and only inside a tile the pixels. The output is one sentence per
changed region, because the reader hears it through a screen reader instead of
looking at a marked image.

Usage: shot-diff.py BEFORE.png AFTER.png [--tile 16] [--threshold 8]
Exit codes: 0 same, 1 different, 2 not comparable, 3 error.
"""

import argparse
import sys

from PIL import Image, ImageChops


def mean_difference(before, after):
    """Mean absolute channel difference of two equally sized tiles."""
    total = 0
    count = 0
    for p, q in zip(before.getdata(), after.getdata()):
        total += abs(p[0] - q[0]) + abs(p[1] - q[1]) + abs(p[2] - q[2])
        count += 3
    return total / count if count else 0.0


def changed_tiles(before, after, tile, threshold):
    """Return the grid positions whose mean colour difference exceeds threshold."""
    width, height = before.size
    out = []
    for y in range(0, height, tile):
        for x in range(0, width, tile):
            box = (x, y, min(x + tile, width), min(y + tile, height))
            if mean_difference(before.crop(box), after.crop(box)) > threshold:
                out.append((x, y, box[2], box[3]))
    return out


def merge(tiles):
    """Join tiles that touch into rectangles, so one area gives one sentence."""
    regions = []
    for t in tiles:
        merged = False
        for i, r in enumerate(regions):
            if not (t[2] < r[0] - 1 or t[0] > r[2] + 1 or t[3] < r[1] - 1 or t[1] > r[3] + 1):
                regions[i] = (min(r[0], t[0]), min(r[1], t[1]), max(r[2], t[2]), max(r[3], t[3]))
                merged = True
                break
        if not merged:
            regions.append(t)
    # A second pass catches regions that grew into each other.
    changed = True
    while changed:
        changed = False
        for i in range(len(regions)):
            for j in range(i + 1, len(regions)):
                a, b = regions[i], regions[j]
                if not (b[2] < a[0] - 1 or b[0] > a[2] + 1 or b[3] < a[1] - 1 or b[1] > a[3] + 1):
                    regions[i] = (min(a[0], b[0]), min(a[1], b[1]), max(a[2], b[2]), max(a[3], b[3]))
                    del regions[j]
                    changed = True
                    break
            if changed:
                break
    return sorted(regions, key=lambda r: (r[1], r[0]))


def where(x, y, width, height):
    """Turn a position into words a listener can follow."""
    third_x = width / 3
    if x < third_x:
        side = "links"
    elif x < 2 * third_x:
        side = "in der Mitte"
    else:
        side = "rechts"
    if y < height / 4:
        return "oben " + side
    if y < 3 * height / 4:
        return "mittig " + side
    return "unten " + side


def describe(before, after, tile, threshold):
    width, height = before.size
    tiles = changed_tiles(before, after, tile, threshold)
    if not tiles:
        return 0, ["vergleich: keine Unterschiede."]
    regions = merge(tiles)
    pixels = sum((r[2] - r[0]) * (r[3] - r[1]) for r in regions)
    share = 100.0 * pixels / (width * height)
    lines = ["vergleich: %d Region%s geaendert, %.1f %% der Flaeche."
             % (len(regions), "" if len(regions) == 1 else "en", share)]
    for i, r in enumerate(regions, 1):
        lines.append("- Region %d, %s (x %d-%d, y %d-%d), %dx%d Pixel."
                     % (i, where((r[0] + r[2]) // 2, (r[1] + r[3]) // 2, width, height),
                        r[0], r[2], r[1], r[3], r[2] - r[0], r[3] - r[1]))
    return len(regions), lines


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("before")
    ap.add_argument("after")
    ap.add_argument("--tile", type=int, default=16)
    ap.add_argument("--threshold", type=float, default=8.0)
    ap.add_argument("--crop", default="",
                    help="x,y,w,h - compare only this rectangle, e.g. the document body")
    args = ap.parse_args()

    before = Image.open(args.before).convert("RGB")
    after = Image.open(args.after).convert("RGB")
    if args.crop:
        # The window frame, ribbon and status bar are not the document. Their
        # differences (title, page number, tooltips) would drown the real change,
        # so the caller passes the body rectangle from --pick --coords.
        try:
            x, y, w, h = (int(v) for v in args.crop.split(","))
        except ValueError:
            print("crop must be x,y,w,h")
            return 3
        box = (x, y, x + w, y + h)
        before = before.crop(box)
        after = after.crop(box)
    if before.size != after.size:
        print("nicht vergleichbar: Bild vorher %dx%d, nachher %dx%d."
              % (before.size[0], before.size[1], after.size[0], after.size[1]))
        return 2

    regions, lines = describe(before, after, args.tile, args.threshold)
    for line in lines:
        print(line)
    return 0 if regions == 0 else 1


if __name__ == "__main__":
    sys.exit(main())
