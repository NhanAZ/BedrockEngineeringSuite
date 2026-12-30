# Golem CI example

See the [CI guide](../../docs/golem-ci.md) for setup, external plugin usage,
result interpretation and the optional authenticated BDS job.

The example runs `form.jsonl` and `permission.jsonl` in independent worlds.
The form scenario also checks the fixture's event through `suite.json`.
The deliberately failing scenario is available through
`--manifest examples/golem-ci/failure-suite.json`.

Run the runner's unit tests with

```sh
python3 -m unittest discover -s examples/golem-ci -p 'test_run.py' -v
```

The opt-in live failure tests use the same runner. Set `BES_GC_SERVER`,
`BES_GC_PLUGINS`, `BES_GC_SUITE`, and optionally `BES_GC_PHP`,
`BES_GC_TARGET` and `BES_GC_WORK`, then run the same command with
`test_live.py` as the pattern.
