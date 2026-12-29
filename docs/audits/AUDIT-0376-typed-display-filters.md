# AUDIT-0376 - Typed nested event filters

- Commit subject: `feat(analysis): filter on typed nested event fields`
- Change type: CLI and viewer filtering
- Runtime impact: local inspection only

The shared display parser accepts bounded JSON Pointer predicates over
recorded event data. It distinguishes missing and null values, checks
literal types and compares decimal numbers without floating-point rounding.
Array length and scalar membership are supported. Data outside the
documented size limit cannot satisfy a structured predicate.

The viewer reads indexed event data only for filters that need it. The
event list and traffic report use the same evaluator as the CLI.
Capture contents and producer formats are unchanged.

## Validation

Focused tests covered escaped pointers, invalid input, large arrays,
numeric precision and CLI/viewer/traffic parity. The rebuilt embedded
viewer passed a Chromium test applying a typed filter and rejecting an
invalid replacement while retaining the current results. The browser
test checked for console and page errors. The project quality gate covers
the remaining automated checks.
