# AUDIT-0351 - Choose the versioned runtime model

- Commit subject: `research: choose Bedrock version runtime model`
- Change type: research and tooling
- Runtime impact: no

## Intent and scope

Resolve P0-C02 with a measured comparison of embedded codecs and separate signed suite runtimes. Add a disposable [experiment](../../tools/measure-runtime-model.ps1), its [results](../research/bedrock-runtime-model.md) and the [architecture decision](../decisions/0027-versioned-suite-runtimes.md).

## Evidence and provenance

The experiment uses the suite's current patched codec and a pinned MIT-licensed upstream 1.26.50 codec. It checks packet round trips, role selection, test signatures, tamper rejection, staged installation and rollback. The role labels model interface selection and do not exercise the actual interfaces.

## Validation

The experiment passed on Windows amd64 with Go 1.27.5. The research note records measured sizes and startup times. `tools/format.ps1`, `tools/quality.ps1 -LowMemory` and `git diff --check` passed. Static analysis and the vulnerability scan reported no findings.

## Limitations and follow-up

No live server was contacted. The prototype uses an ephemeral test key and does not implement production trust, crash-safe activation or the suite runtime manager. P1-A and P1-B track implementation and compatibility validation. No product runtime behavior changed.
