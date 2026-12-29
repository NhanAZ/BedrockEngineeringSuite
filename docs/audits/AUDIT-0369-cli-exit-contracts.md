# AUDIT-0369 - Test CLI error and exit contracts

- Commit subject: `test(cli): cover agent error and exit contracts`
- Change type: contract tests and documentation
- Runtime impact: none

## Evidence and scope

The simulation CLI is exercised through a synthetic mailbox. Tests check
successful responses, typed unsupported-action failures, invalid input
after a successful response, and cancellation of an in-flight request.
The cancellation marker remains available to the companion.

A child process with an isolated empty account store and noninteractive
stdin checks the network CLI's authentication-required exit. No device
login or external connection is attempted. Network scenario tests cover
invalid requests and runtime errors. Interrupted input tests record the
different existing exit codes of the two scenario readers.

## Validation

The focused tests passed three runs and focused static analysis reported
no findings. The canonical quality gate covers the same tests. No live
server or account was used.
