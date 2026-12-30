# AUDIT-0456 — Release build identity gate

- Commit subject `test(release): check report build identity`
- Runtime impact none

## Findings

The release gate checks the profile, configured protocol and version, runtime
ID, decoder revision and server-build record when identity fields are present.
Older reports without either field retain their historical interpretation.
The gate cannot verify an operator's external evidence or infer a public
server build. The [build evidence record](../release-build-evidence.md)
continues to mark the six historical builds unobserved.

## Validation

Synthetic release reports cover matching identity, mismatched protocol,
missing runtime, invalid decoder revision, inconsistent build status, unsafe
evidence URL and missing profile. The focused Go test,
`tools/format.ps1`, `tools/quality.ps1 -LowMemory` and
`git diff --check` passed on Windows.
