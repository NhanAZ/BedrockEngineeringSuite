# GameTest experiments

This example runs GameTest steps on existing disposable instances managed by
the suite. Prepare each instance with the required behavior pack, world seed,
settings and test fixtures before running. GameTest scripts perform setup and
record results. Do not use production worlds. The runner uses the existing BDS
MCP lifecycle and stops each owned instance after its case.

```json
{
  "schema": "bedrock-engineering-suite.bds-experiments.v1",
  "cases": [
    {
      "instance": "oaktest",
      "steps": [
        {"command": "gametest run example:oak", "expect": "OAK_RESULT", "equals": {"/grown": true}}
      ]
    }
  ]
}
```

```powershell
python examples/bds-experiments/run.py --suite ./bedrock-engineering-suite.exe `
  --root C:/test/bds-managed --manifest experiment.json --report result.json
```

The root must already contain managed instances. Use `bds_create_instance` to
create them from installed builds, then prepare their disposable worlds and
packs while stopped. Each case requires a distinct stopped instance. The runner
waits up to `--timeout` seconds per marker. The marker must occur in newly
appended log text. A changed or exhausted log window fails the case. Choose
markers emitted only after the test has finished. A marker alone does not
prove that growth, consumption or any other action succeeded. Have the test
record and assert those observations explicitly. When `equals` is present,
the text following the marker must start with a JSON value. The runner checks
the specified scalar JSON Pointer values and fails on a mismatch.

The report records executable and manifest hashes, BDS archive hashes and case
status. `--resume` skips completed cases only when these identities match.
An interrupted case is marked incomplete. Reset its disposable world before
using `--resume --retry-failed`. Keep the original manifest and report private.
The runner does not reset worlds, install packs or enforce OS CPU and memory
quotas. Use host resource controls when needed. World seed and server settings
remain the operator's responsibility and should be recorded with the experiment.

Run synthetic tests with `python -B -m unittest discover -s examples/bds-experiments`.
