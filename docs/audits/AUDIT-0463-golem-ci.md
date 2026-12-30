# AUDIT-0463 — Add Golem CI testing

- Commit subject: `ci: add Golem plugin and network test workflows`
- Change type: tooling
- Runtime impact: no change to the suite's protocol or capture implementation

## Intent

Provide a repeatable way to test Bedrock plugins and client protocol behavior
from a local command or a push-triggered GitHub Actions workflow.

## Scope

The example runner prepares a fresh world per scenario, checks Golem responses
and subscribed events, bounds execution and stops its owned server. It exports
sanitized result and journal summaries. The workflow covers pinned PHP servers,
PowerNukkitX conformance and loopback network tests. An explicitly authorized
self-hosted job can run the existing BDS integration test. The Java build helper
now locates JDK tools on both Windows and Linux.

The standalone plugin example includes a workflow and a scenario. No product
CLI command or capture schema was added. Raw server logs, messages, journals
and authentication data remain outside the published artifacts.

## Evidence and provenance

- [PocketMine-MP](https://github.com/pmmp/PocketMine-MP/commit/6a7cc02e9dff59b69241aa0bcffdb9903ce86beb)
  and [Axolotl-PM](https://github.com/axolotl-pm/PocketMine-MP/commit/31a62bd1ae75f2a41dc98f2b18da5fe367bf4f21)
  are built from their pinned revisions and locked Composer dependencies.
  Both server projects declare LGPL-3.0. No server source is included here.
- [PowerNukkitX](https://github.com/PowerNukkitX/PowerNukkitX/commit/64b5204606ac803d2289c6b04a067c99c2fb0868)
  is built with Java 25 and its adapter is compiled against the stamped JAR.
  Its supported operations differ from the PHP adapter.
- [PocketMine PHP build 524](https://github.com/pmmp/PHP-Binaries/releases/tag/php-build-524)
  provides the pinned Linux runtime. The workflow verifies its SHA-256.
  The [build script](https://github.com/pmmp/PHP-Binaries/blob/3296ff36d9957b97733d71d2774fd6747d04c994/compile.sh)
  identifies the bundled extension versions. Runtime prerequisites are checked
  before starting the scenarios.
- [The support ledger](../research/golem-server-support-ledger.md) records the
  existing adapter evidence. The new runner uses the existing Golem CLI and
  mailbox contract.

## Validation

- Local Windows runs passed form, permission and event scenarios on both pinned
  PHP server targets. Preparation built the server and verified Golem PHARs.
- A fresh PowerNukkitX source build and the pinned adapter conformance test
  passed. The test covers supported actions, event evidence and restart.
- Python unit tests cover malformed and incomplete responses, event checks,
  sanitized journal and log summaries, and unavailable ports. Live negative
  tests cover assertion failure, a missing companion and startup and scenario
  timeouts. Each confirms the runner removes its disposable work directory.
- A standalone copy of the consumer example built its plugin and passed its
  greeting scenario locally. The workflow files passed actionlint 1.7.7.
- Loopback tests cover no-pack and synthetic-pack login and spawn, form/text
  observations, cancellation and disconnect. The packs-only capture test checks
  the archive hash and capture integrity. That test stops before world spawn.
- The opt-in BDS test passed on Windows with stable 1.26.71.1 and client profile
  `stable-1.26.71` using an authorized cached account. Both no-pack and synthetic
  pack flows reached spawn.

- The canonical formatting command and `tools/quality.ps1 -LowMemory` passed, including static analysis, vulnerability scanning, builds and whitespace checks. The first quality run encountered a TypeScript SDK test timeout during concurrent builds; the isolated test and subsequent full run passed.

## Limitations and follow-up

The GitHub Actions workflow and its artifact downloads have not run on hosted
Linux yet. Verify the first push or manual dispatch, including failure
propagation and artifact access. The authenticated BDS job requires a separately
configured authorized runner and protected environment. Local simulation does
not establish retail-client rendering or full gameplay compatibility.

The roadmap keeps dependent checkboxes open until CI-10 is verified on a hosted runner. The local implementation and tests for those tasks are recorded above.
