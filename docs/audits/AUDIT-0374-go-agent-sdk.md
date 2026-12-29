# AUDIT-0374 - Typed Go agent SDK

- Commit subject: `feat(api): add typed Go agent SDK`
- Change type: public Go package and tests
- Runtime impact: no change to the suite CLI

## Scope

The v1 SDK wraps capture verification, analysis and finite Golem network
scenarios through the existing CLI contracts. Session selection is explicit.
The SDK retains partial results and typed process and response errors.
Subprocess output and scenario size are bounded. Cancellation can leave
incomplete evidence or effects from a request already processed.

## Validation

Unit tests exercise argument construction, schema rejection, partial errors,
selection, cancellation and buffer limits with a synthetic process.
A freshly built suite executable passed verification and analysis of a
synthetic capture and a loopback network form, chat and quit scenario.
The project quality gate covers the package and its tests. No public server
or real account was used.
