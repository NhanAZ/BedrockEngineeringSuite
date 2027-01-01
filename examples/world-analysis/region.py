"""Capture and compare bounded regions from `inspect --format world-blocks`.

Inputs must be exports of closed, authorized world saves. Coordinates in the
output are relative to the requested origin. Missing sections remain unknown.
"""
import argparse
import hashlib
import json
from pathlib import Path

SCHEMA = "bedrock-engineering-suite.world-region.v1"
DIFF = "bedrock-engineering-suite.world-region-diff.v1"
MAX_CELLS = 262144
MAX_LINE = 16 << 20


def canonical(value):
    return json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=True)


def capture(path, dimension, origin, size):
    if any(n <= 0 for n in size) or size[0] * size[1] * size[2] > MAX_CELLS:
        raise ValueError("region must contain 1 to 262144 cells")
    end = tuple(a + b for a, b in zip(origin, size))
    cells, source, complete = {}, None, False
    section_sources = set()
    with Path(path).open("rb") as stream:
        while line := stream.readline(MAX_LINE + 1):
            if len(line) > MAX_LINE:
                raise ValueError("input line exceeds 16 MiB")
            row = json.loads(line)
            if complete:
                raise ValueError("data after block report")
            if row["kind"] == "world.block_report":
                report = row["report"]
                source = report["read"].get("source_id")
                if report["read"].get("status") != "complete" or not source:
                    raise ValueError("incomplete world export")
                if section_sources - {source}:
                    raise ValueError("mixed world sources")
                if report.get("issues") or report.get("omitted_issues"):
                    raise ValueError("world export has unresolved section issues")
                complete = True
                continue
            if row["kind"] != "world.block_section":
                raise ValueError("unexpected input record")
            section = row["section"]
            section_sources.add(section["source_id"])
            if len(section_sources) > 1:
                raise ValueError("mixed world sources")
            a = section["address"]
            if a["dimension"] != dimension or "section_y" not in a:
                continue
            base = (a["x"] * 16, a["section_y"] * 16, a["z"] * 16)
            lo = tuple(max(b, o) for b, o in zip(base, origin))
            hi = tuple(min(b + 16, e) for b, e in zip(base, end))
            if any(l >= h for l, h in zip(lo, hi)):
                continue
            layers = section["layers"]
            if not layers:
                continue
            for x in range(lo[0], hi[0]):
                for z in range(lo[2], hi[2]):
                    for y in range(lo[1], hi[1]):
                        index = ((x - base[0]) << 8) | ((z - base[2]) << 4) | (y - base[1])
                        states = []
                        for layer in layers:
                            indices = layer.get("indices")
                            i = indices[index] if indices else 0
                            if not 0 <= i < len(layer["palette"]):
                                raise ValueError("invalid palette index")
                            state = layer["palette"][i]
                            if state.get("status") != "recorded":
                                break
                            states.append({"name": state["name"], "states": state.get("states", {}),
                                           "version": state["version"]})
                        else:
                            key = (x - origin[0], y - origin[1], z - origin[2])
                            if key in cells:
                                raise ValueError("duplicate section coordinates")
                            cells[key] = states
    if not complete:
        raise ValueError("missing block report")
    return {"schema": SCHEMA, "source_id": source, "dimension": dimension,
            "origin": list(origin), "size": list(size),
            "unknown_cells": size[0] * size[1] * size[2] - len(cells),
            "cells": [[*key, cells[key]] for key in sorted(cells)]}


def cells_of(snapshot):
    if snapshot["schema"] != SCHEMA:
        raise ValueError("unsupported region schema")
    size = snapshot["size"]
    if len(size) != 3 or any(type(n) is not int or n <= 0 for n in size) or size[0] * size[1] * size[2] > MAX_CELLS:
        raise ValueError("invalid region size")
    cells = {}
    for x, y, z, states in snapshot["cells"]:
        key = (x, y, z)
        if any(type(v) is not int or not 0 <= v < n for v, n in zip(key, size)) or key in cells:
            raise ValueError("invalid or duplicate cell")
        cells[key] = states
    return cells


def diff(before, after, names=(), limit_per_chunk=0, clusters=False):
    a, b = cells_of(before), cells_of(after)
    if any(before[k] != after[k] for k in ("dimension", "origin", "size")):
        raise ValueError("regions must share dimension, origin and size")
    if limit_per_chunk < 0:
        raise ValueError("chunk limit must be nonnegative")
    changes = [[*p, a[p], b[p]] for p in sorted(a.keys() & b.keys()) if a[p] != b[p]
               and (not names or any(s["name"] in names for s in a[p] + b[p]))]
    size = before["size"]
    total = len(changes)
    groups = change_clusters(changes) if clusters else None
    if limit_per_chunk:
        counts, selected = {}, []
        for row in changes:
            chunk = ((before["origin"][0] + row[0]) // 16, (before["origin"][2] + row[2]) // 16)
            if counts.get(chunk, 0) < limit_per_chunk:
                selected.append(row)
                counts[chunk] = counts.get(chunk, 0) + 1
        changes = selected
    result = {"schema": DIFF, "dimension": before["dimension"], "origin": before["origin"],
            "size": size, "sources": [before["source_id"], after["source_id"]],
            "unknown_before": size[0] * size[1] * size[2] - len(a),
            "unknown_after": size[0] * size[1] * size[2] - len(b),
            "known_in_both": len(a.keys() & b.keys()),
            "boundary_changes": sum(any(p[i] in (0, size[i] - 1) for i in range(3)) for p in changes),
            "filtered_names": list(names), "matching_changes": total,
            "omitted_changes": total - len(changes), "changes": changes}
    if clusters:
        result["clusters"] = groups
    return result


def change_clusters(changes):
    remaining = {tuple(row[:3]) for row in changes}
    groups = []
    for start in sorted(remaining):
        if start not in remaining:
            continue
        remaining.remove(start)
        stack, points = [start], []
        while stack:
            p = stack.pop()
            points.append(p)
            for axis in range(3):
                for step in (-1, 1):
                    q = list(p)
                    q[axis] += step
                    q = tuple(q)
                    if q in remaining:
                        remaining.remove(q)
                        stack.append(q)
        groups.append({"count": len(points), "min": [min(p[i] for p in points) for i in range(3)],
                       "max": [max(p[i] for p in points) for i in range(3)]})
    return groups


def saturation(diffs, positions_only=False):
    seen, curve, layout = set(), [], None
    for sample in diffs:
        if sample["schema"] != DIFF:
            raise ValueError("unsupported diff schema")
        # Fingerprints use relative coordinates. Unknown cells invalidate a sample.
        if sample["unknown_before"] or sample["unknown_after"]:
            raise ValueError("saturation requires fully observed regions")
        if sample.get("omitted_changes") or sample.get("filtered_names"):
            raise ValueError("saturation requires unfiltered changes")
        current = (sample["dimension"], sample["size"])
        if layout is not None and current != layout:
            raise ValueError("samples must share dimension and size")
        layout = current
        if len(curve) >= 10000:
            raise ValueError("sample limit exceeded")
        changes = sample["changes"]
        values = [row[:3] if positions_only else row[:5] for row in changes]
        fingerprint = hashlib.sha256(canonical(sorted(values, key=lambda r: r[:3])).encode()).hexdigest()
        novel = fingerprint not in seen
        seen.add(fingerprint)
        curve.append({"sample": len(curve) + 1, "new": novel, "unique": len(seen)})
    return {"mode": "change_positions" if positions_only else "exact_changes", "curve": curve,
            "limitation": "Observed diversity only. No statistical proof of saturation or rotation invariance."}


def read_json(path):
    if path.stat().st_size > 256 << 20:
        raise ValueError("JSON input exceeds 256 MiB")
    return json.loads(path.read_bytes())


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="operation", required=True)
    c = sub.add_parser("capture")
    c.add_argument("input", type=Path)
    c.add_argument("--dimension", type=int, required=True)
    c.add_argument("--origin", nargs=3, type=int, required=True)
    c.add_argument("--size", nargs=3, type=int, required=True)
    d = sub.add_parser("diff")
    d.add_argument("before", type=Path)
    d.add_argument("after", type=Path)
    d.add_argument("--name", action="append", default=[])
    d.add_argument("--limit-per-chunk", type=int, default=0)
    d.add_argument("--clusters", action="store_true")
    s = sub.add_parser("saturation")
    s.add_argument("samples", nargs="+", type=Path)
    s.add_argument("--positions-only", action="store_true")
    args = parser.parse_args()
    try:
        if args.operation == "capture":
            result = capture(args.input, args.dimension, args.origin, args.size)
        elif args.operation == "diff":
            result = diff(read_json(args.before), read_json(args.after), args.name, args.limit_per_chunk, args.clusters)
        else:
            result = saturation((read_json(p) for p in args.samples), args.positions_only)
        print(canonical(result))
    except (ValueError, KeyError, IndexError, TypeError, OSError) as error:
        parser.exit(1, f"region analysis failed: {error}\n")


if __name__ == "__main__":
    main()
