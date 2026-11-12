#!/usr/bin/env python3
"""Report for the JSON lines of `chen latency`.

One statement per line, because the reader is a screen reader. No tables, no
bars, no live updates.

    scripts/latency-report.py latency.jsonl
    scripts/latency-report.py before.jsonl after.jsonl
"""

import json
import statistics
import sys


def load(path):
    rows = []
    with open(path, "r", encoding="utf-8") as fh:
        for line in fh:
            line = line.strip()
            if not line:
                continue
            try:
                rows.append(json.loads(line))
            except json.JSONDecodeError:
                continue
    return rows


def pct(values, p):
    if not values:
        return 0
    ordered = sorted(values)
    idx = max(0, min(len(ordered) - 1, int(round((p / 100.0) * len(ordered) + 0.4999)) - 1))
    return ordered[idx]


def by_window(rows):
    groups = {}
    for r in rows:
        key = r.get("window") or "(unknown)"
        groups.setdefault(key, []).append(r)
    return groups


def describe(path, rows):
    print(f"{path}: {len(rows)} Runden")
    if not rows:
        return
    print(f"  Zeitraum {rows[0].get('time','?')} bis {rows[-1].get('time','?')}")
    groups = by_window(rows)
    for name in sorted(groups, key=lambda n: -len(groups[n]))[:8]:
        vals = [r.get("ms", 0) for r in groups[name]]
        errors = sum(1 for r in groups[name] if r.get("error"))
        line = (f"  {name}: {len(vals)} Runden, p50 {pct(vals,50)} ms, "
                f"p95 {pct(vals,95)} ms, max {max(vals)} ms")
        if errors:
            line += f", {errors} ohne Fenster"
        print(line)
    peaks = sorted(rows, key=lambda r: -r.get("ms", 0))[:5]
    print("  Spitzen:")
    for r in peaks:
        print(f"    {r.get('time','?')} {r.get('ms',0)} ms, {r.get('window','?')}, "
              f"{r.get('nodes',0)} Knoten")
    nodes = [r.get("nodes", 0) for r in rows]
    if nodes:
        print(f"  Knoten: Median {int(statistics.median(nodes))}")


def compare(path_a, rows_a, path_b, rows_b):
    ga, gb = by_window(rows_a), by_window(rows_b)
    shared = sorted(set(ga) & set(gb))
    print("")
    print(f"Vergleich {path_a} gegen {path_b}:")
    if not shared:
        print("  keine gemeinsamen Fenster")
        return
    for name in shared[:8]:
        a = [r.get("ms", 0) for r in ga[name]]
        b = [r.get("ms", 0) for r in gb[name]]
        pa, pb = pct(a, 50), pct(b, 50)
        delta = pb - pa
        sign = "langsamer" if delta > 0 else "schneller"
        print(f"  {name}: p50 {pa} auf {pb} ms, also {abs(delta)} ms {sign}")


def main():
    if len(sys.argv) < 2:
        print("Aufruf: latency-report.py DATEI [DATEI2]", file=sys.stderr)
        return 2
    paths = sys.argv[1:3]
    runs = [(p, load(p)) for p in paths]
    for p, rows in runs:
        describe(p, rows)
        print("")
    if len(runs) == 2:
        compare(runs[0][0], runs[0][1], runs[1][0], runs[1][1])
    return 0


if __name__ == "__main__":
    sys.exit(main())
