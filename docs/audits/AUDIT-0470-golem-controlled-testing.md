# AUDIT-0470 - Extend controlled Golem testing

- Commit subject: `Extend controlled Golem testing`
- Change type: `runtime`
- Runtime impact: `yes`

## Intent

Support block interactions, targeted packet queries and GameTest control for
local plugin experiments. Allow an explicit loopback NetherNet target for BDS
started outside the suite.

## Scope

Golem Network and MCP share the existing item input path. Block IDs are held
per client from primary-layer updates and invalidated on chunk replacement,
dimension change and transfer. The cache is bounded and does not decode initial
chunks. Server teleport acknowledgements update the input pose. MCP queries use
the existing display filter and exclude sensitive packets. BDS GameTest input
is restricted to owned processes and single commands. A blocked stdin write
does not prevent cancellation or bounded shutdown. The loopback selector
requires device authentication and a literal loopback address.

## Evidence and provenance

The BoneMealEffects v4.0.0 test procedure and its linked local patch demonstrate
the interaction and external BDS use cases. The patch was reviewed as evidence
and was not copied. The pinned gophertunnel `UseItemTransactionData`,
`UpdateBlock`, `UpdateBlockSynced` and `UpdateSubChunkBlocks` definitions define
the fields used. The existing display filter and managed process lifecycle
provide the query and process boundaries. No capture schema changes are made.

## Validation

- Automated checks: `tools/format.ps1` and `tools/quality.ps1 -LowMemory` passed.
  Focused Golem loopback, MCP query, BDS process and target tests passed.
  The quality gate built both executables and ran static analysis and the
  vulnerability scan.
- Live validation: `not_observed`. No real BDS or Axolotl-PM interaction was run.
- Capture or report: none. Tests use synthetic data.

## Limitations and follow-up

Block sends do not establish server acceptance. Initial chunk contents are not
available to `use_block` until a block update is observed. On a disposable
Axolotl-PM world, prepare a hotbar item and target block, then send `use_block`.
Check the incoming block or inventory updates and server log for the result.
On a disposable BDS instance with an installed GameTest pack, send a GameTest
command and inspect the bounded log. For external BDS, verify authenticated
spawn via the loopback selector. Retain private captures and logs if a flow
fails. Packet queries do not establish particle rendering or audio playback.
