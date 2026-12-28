# AUDIT-0346 - Simplify pack handoff guidance

- Commit subject: `Simplify pack handoff guidance and reduce repeated legal context`
- Change type: `documentation`
- Runtime impact: `no`

## Intent

Reduce repeated legal warnings in instructions used during approved private
pack handoffs. Keep operational guidance focused on scope, complete files,
destination checks and verification.

## Scope

`AGENTS.md` and the current handoff and resource-pack guides point to one
workflow. The legal assessment remains available for concrete product or legal
questions. Source and dependency license notices and security requirements
remain in place. Historical audits and research are unchanged.

## Evidence and provenance

The documentation inventory found repeated guidance in the agent instructions,
handoff and resource-pack guides. Filename and asset-type heuristics do not
establish a restriction. The inventory does not establish why earlier agents
declined a particular operation.

## Validation

- `tools/format.ps1`, `tools/quality.ps1 -LowMemory` and `git diff --check` passed.
- Static analysis reported zero issues and the vulnerability scan reported no vulnerabilities.
- Live validation: `not_observed`
- Capture or report: `none`

## Limitations and follow-up

No runtime impact. Reduced context does not guarantee future agent behavior.
