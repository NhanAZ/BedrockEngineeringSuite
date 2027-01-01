# Region analysis

This example compares bounded regions from authorized, closed Bedrock world
saves. It uses the existing `world-blocks` export. The original saves remain
unchanged. Stop the server or obtain a consistent copy before exporting.
Keep exports and results private.

```powershell
bedrock-engineering-suite inspect --format world-blocks "<BEFORE_WORLD>" > before.jsonl
if ($LASTEXITCODE -ne 0) { throw "Export failed" }
bedrock-engineering-suite inspect --format world-blocks "<AFTER_WORLD>" > after.jsonl
if ($LASTEXITCODE -ne 0) { throw "Export failed" }
python examples/world-analysis/region.py capture before.jsonl --dimension 0 --origin 100 64 100 --size 37 60 37 > before-region.json
python examples/world-analysis/region.py capture after.jsonl --dimension 0 --origin 100 64 100 --size 37 60 37 > after-region.json
python examples/world-analysis/region.py diff before-region.json after-region.json --clusters > changes.json
python examples/world-analysis/region.py saturation changes.json other-changes.json --positions-only
```

Capture preserves named states and layers at relative coordinates. Missing or
unresolved cells remain unknown. A diff only compares cells known in both
snapshots. Boundary changes indicate possible clipping. `--name` filters by
exact block name and may be repeated. `--limit-per-chunk` limits returned
changes per chunk. Counts and omitted changes remain visible. Clusters use
face adjacency and are calculated before the output limit.

Saturation compares relative change sets across equally sized regions in the
same dimension. `--positions-only` ignores state differences at changed cells.
Samples must be complete and unfiltered. The curve describes observed novelty
and does not establish that every possible structure was sampled. It does not
normalize rotations or reflections. Choose matching origins relative to each
experiment's anchor. Verify seed, version, world settings and generation order
separately before interpreting world-generation comparisons. Biome data is
outside the `world-blocks` export and is not compared here.

Run the synthetic tests with `python -B -m unittest discover -s examples/world-analysis`.
