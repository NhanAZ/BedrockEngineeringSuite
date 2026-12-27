# AUDIT-0340 - Update the Node.js setup action

## Intent and scope

Update both Windows and browser quality jobs to actions/setup-node v7.2.0. Node 24 and npm caching remain configured. Product runtime behavior is unchanged.

## Evidence and provenance

[PR #17](https://github.com/NhanAZ/BedrockEngineeringSuite/pull/17) proposed commit `bb2f4a63768208eec1e2266ba54a2e13575aa98d`. The upstream [v7.2.0 tag](https://github.com/actions/setup-node/tree/8fccf151e3ba8038c300f83b40c8fd1e94f9c5ce) resolves to the pinned MIT-licensed commit. The [version comparison](https://github.com/actions/setup-node/compare/v7.1.0...v7.2.0) includes Node manifest resolution and dependency fixes.

The PR's Linux quality job failed in the existing datagram listener test. The pong can arrive before the UDP write is recorded, and the test immediately stops capture. The action update does not alter that code path.

## Validation

The canonical quality gate passed on the combined dependency review candidate, including tests, build, static analysis with zero issues, vulnerability scanning and whitespace checks. The exact pushed revision is subject to the GitHub Actions checks.

## Live validation

No product runtime code changes. Live Bedrock validation is inapplicable.
