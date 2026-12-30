# Testing Bedrock plugins in CI

The [Golem CI example](../examples/golem-ci/README.md) starts a disposable
server for each scenario, runs the suite's existing Golem CLI, checks the
responses and exports a sanitized result. The [workflow](../.github/workflows/golem-ci.yml)
runs on pushes to `main` and on manual dispatch. It tests pinned PocketMine-MP
and Axolotl-PM builds, a separate PowerNukkitX adapter, and local Bedrock
network fixtures.

## What each check proves

| Check | Evidence | Limits |
| --- | --- | --- |
| PHP server scenarios | Server-side simulated players, form response, permission result, subscribed event | No network login, resource-pack negotiation or retail rendering |
| PowerNukkitX conformance | Supported Java adapter actions, player state, event order and restart | The Java adapter does not advertise forms or inventory |
| Loopback network | Actual Bedrock protocol login, spawn, synthetic pack exchange, archive hash and capture integrity, and text/form observations | A minimal local fixture is not a complete game server. The packs-only check ends before spawn. |
| Authorized BDS job | Authenticated local BDS login, spawn and pack negotiation | Requires a matching build/profile, network access and a cached account |

Routine jobs need no Minecraft account or public server. The BDS job runs only
on manual dispatch from `main` when its input is enabled. Configure an
authorized self-hosted runner with the `bedrock-bds-authorized` label, protect
the `bedrock-bds` environment, and set its `BES_BDS_TEST_CATALOG` variable to
the path of a locally verified catalog. The suite's default cached account
must already be authorized and current. The test may download an official
server build and contact authentication services. See [BDS instances](bds-test-instances.md)
and [compatibility](bds-test-compatibility.md). Do not run untrusted code on
that runner or expose its account cache to ordinary jobs.

## Local plugin run

Install Go as specified by `go.mod`, PowerShell 7, Git, PHP 8.4, Composer,
and Python 3.11 or newer. For the server process, PHP must include the
PocketMine-MP extensions. The preparation step uses Composer's locked
dependencies and builds the pinned server and Golem PHARs. It needs network
access to their upstream sources.

```powershell
./tools/prepare-golem-ci.ps1 -Directory C:/test/golem-prepared -Target pmmp
go build -o C:/test/bedrock-engineering-suite.exe ./cmd/bedrock-engineering-suite
python examples/golem-ci/run.py `
  --server C:/test/golem-prepared/server-source/PocketMine-MP.phar `
  --plugins C:/test/golem-prepared/plugins `
  --suite C:/test/bedrock-engineering-suite.exe `
  --php C:/path/to/pocketmine/php.exe `
  --target pmmp --output C:/test/golem-result
```

Use new preparation and output directories. Select `axolotl` in both commands
for the second PHP server. On Linux, the workflow downloads and verifies a
PocketMine PHP runtime. Follow its `PHPRC` and `LD_LIBRARY_PATH` settings when
using that distribution locally.

The runner exits 0 when all cases pass, 1 when a case fails, and 2 when
preflight fails. Each case starts a fresh server and world. It waits for the
adapter identity, runs the scenario with deadlines, checks every response and
the process exit, then stops the server. A failed scenario may stop before its
last reset action. Server cleanup still runs. The output directory contains
`report.json` and `journal-summary.jsonl`. Only fixed event kinds and numeric
metadata are exported from journals. Server logs, responses and full journals
are private. Use `--keep-work` only when you need to inspect them locally.

## Scenarios and external plugins

The [suite manifest](../examples/golem-ci/suite.json) names independent JSONL
scenarios and optional event checks. Each scenario needs unique IDs and at
least one `assert` or `waitFor`. The example checks a form response and a
permission denial and grant. The event checks verify an uncancelled and a
cancelled instance of the subscribed class in sequence. Checks for the same
response are evaluated in manifest order. Subscriptions observe events at the
adapter's monitor priority. See [Golem](golem.md) for action semantics and
limitations.

To test another plugin, build its PHAR and supply it with `--plugin`. Repeat
the option for additional plugins. This replaces the example fixture. Provide
your own manifest and scenarios in the same directory tree.

```sh
python3 suite/examples/golem-ci/run.py \
  --server /tmp/golem-prepared/server-source/PocketMine-MP.phar \
  --plugins /tmp/golem-prepared/plugins --suite /tmp/bedrock-engineering-suite \
  --php /path/to/pocketmine/php --target pmmp \
  --plugin "$PWD/build/MyPlugin.phar" --manifest "$PWD/ci/suite.json" \
  --output /tmp/my-plugin-result
```

In a separate project, check out Bedrock Engineering Suite at a reviewed
commit, build its executable, prepare the matching server and plugins, then
run the command above after building your plugin. Use the
[workflow](../.github/workflows/golem-ci.yml) for runtime setup and result
upload. Keep the suite revision, server revision and toolchain pinned. The
[standalone consumer example](../examples/golem-ci/consumer/README.md) includes
a plugin, scenario and workflow. The
optional `--suite-revision` records the caller-supplied Git SHA and
`--summary "$GITHUB_STEP_SUMMARY"` appends a sanitized result table.
The binary and plugin SHA-256 values are recorded independently in the report.

## Troubleshooting

- `startup_timeout` or `server_exit` means the companion never became ready.
  Rerun with `--keep-work` and inspect the private server log, PHP extensions
  and plugin compatibility.
- `assertion_failed` identifies the failed scenario step. Inspect the local
  response and journal before changing expected values.
- `event_failed` means the requested event class, cancellation state or
  sequence was absent. Subscribe before triggering the action.
- `scenario_timeout` and `resource_limit` indicate bounded execution or
  output limits. Inspect the private work directory for the underlying cause.
- `unsupported` means the adapter did not advertise the operation. Check
  capabilities and use a supported scenario for that server.

For failed jobs, download only the sanitized result artifact. Full journals
can include plugin data and must not be uploaded to public CI artifacts.

To verify GitHub's failure propagation, manually dispatch Golem CI on `main`
with `failure_probe` set to `assertion`, `startup` or `timeout`. The
PocketMine job is expected to fail. Check its step summary and downloaded
artifact for `assertion_failed`, `startup_timeout` or `scenario_timeout`.
Normal runs use `none`. The ordinary jobs also exercise these failures in
isolated tests and verify cleanup.

The network job exports `network-report.json` with the checked-out revision,
test source hashes, UTC times, test outcomes and capture verification results.
The canonical capture test records the observed bundled client profile. Other
cases do not claim a selected profile. Raw Go test output and captures are
excluded. To reproduce the network job locally, run

```sh
python3 examples/golem-ci/run-network.py --revision "$(git rev-parse HEAD)" --output /tmp/golem-network-result
```

Use a new output directory. The report records whether the worktree was
modified. To investigate a failure, rerun the named Go test with `-v` and
`-count=1` in its package. Inspect the local output before sharing it.

## Pins and maintenance

Server revisions and expected identities are in
[`targets.json`](../examples/golem-ci/targets.json). The PHP runtime comes
from [PocketMine PHP build 524](https://github.com/pmmp/PHP-Binaries/releases/tag/php-build-524).
The Linux x86-64 PHP archive SHA-256 is
`5b9a1a8f103f7b91670336495b531d9a75c05cca3bd544251a7b63d2124bcc6c`.
The [support ledger](research/golem-server-support-ledger.md) records server
source revisions, licenses and adapter boundaries. PowerNukkitX is pinned in
[`prepare-golem-ci-pnx.ps1`](../tools/prepare-golem-ci-pnx.ps1).

When changing a pin, rebuild from the exact revision, verify the runtime
identity and capabilities, run the positive and deliberate failure cases, and
review the resulting artifacts. Investigate timing failures using the recorded
step and local journal. Avoid adding fixed sleeps to hide missing events.

For protocol updates, follow [protocol updates](protocol-updates.md), update
the relevant dependency and profile evidence, then rerun the network report
and the pack capture checks. For server updates, change the revision and
expected identity together in `targets.json`, rebuild the server and rerun
both PHP scenarios and the negative tests. Update the PowerNukkitX revision
in its preparation script and rerun its conformance test separately. Record
the tested revision and any unsupported operations in the audit.
