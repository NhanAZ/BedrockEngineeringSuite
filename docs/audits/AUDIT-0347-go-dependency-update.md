# AUDIT-0347 - Update Go dependencies

- Commit subject: `Update Go dependencies and synchronize desktop modules`
- Change type: `dependency maintenance`
- Runtime impact: `yes`

## Scope

Pull request [#19](https://github.com/NhanAZ/BedrockEngineeringSuite/pull/19)
updates WebSocket from 1.8.16 to 1.8.17, go-nethernet from the pinned
1.0.27 snapshot to 1.0.28, compress from 1.20.2 to 1.21.0, x/sys from
0.50.0 to 0.51.0 and x/term from 0.48.0 to 0.49.0. The root module
files match the proposed files. The desktop module also imports the
root module, so its module files were synchronized with `go mod tidy`.
The original PR's quality and Windows checks failed the desktop tidy check.

## Evidence

The upstream [go-nethernet 1.0.28 revision](https://github.com/df-mc/go-nethernet/commit/0bc476b7a75838bdbf2654e986dd7faa3d6cd58d)
includes the [previously reviewed SDP fix](https://github.com/df-mc/go-nethernet/commit/60826b5e5a8f13498de588eacbbefcc9402883).
Its [module definition](https://github.com/df-mc/go-nethernet/blob/0bc476b7a75838bdbf2654e986dd7faa3d6cd58d/go.mod)
selects Pion WebRTC v5 and ICE v5 release candidates, along with
DTLS v4, STUN v5 and TURN v6. The [upstream comparison](https://github.com/df-mc/go-nethernet/compare/v1.0.27...v1.0.28)
also changes connection negotiation and discovery. The project continues
to use the upstream dependency without copying its source.

The existing NetherNet loopback regression now also checks payloads in
both directions after negotiation, alongside the SDP candidate check.
The synthetic PCAP2 import test uses `EncodeSnappy` for its short blocks
because the upstream S2 encoder used by the test was deprecated.
No packet definitions, capture schema or CLI behavior were changed.

## Validation

- `tools/format.ps1`, `tools/quality.ps1 -LowMemory` and
  `git diff --check` passed.
- The NetherNet SDP and bidirectional loopback test passed three times.
- `tools/build-desktop.ps1 -Version dev` passed, including desktop
  module tidiness, vet, tests and the three Windows executable builds.
- Static analysis reported zero issues and the vulnerability scan found
  no vulnerabilities.
- The stamped producer at `9a1ae672e02a4dbd20f8f17f57c9851bc7d4c031`
  passed the archive compatibility test with
  `BPA_TEST_GOLEM_MCP=1`. The synthetic import and MCP checks passed.
  The importer contract is unchanged.

## Limitations

The local signaling loopback exercises WebRTC negotiation and data transfer.
It does not establish compatibility with a public server. For a live check,
use The Hive's NetherNet route when the maintainer requests that session.
Observe `ResourcePacksInfo`, the pack responses and any data chunks through
completion, with bidirectional traffic expected. Retain the closed capture
and report any failure without publishing credentials or private pack data.
No public-server session was run for this update.
