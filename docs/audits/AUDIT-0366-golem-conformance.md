# AUDIT-0366 - Add the Golem adapter conformance suite

- Commit subject: `test(golem): add adapter conformance suite`
- Change type: adapter conformance and mailbox reliability
- Runtime impact: bounded retry of Windows sharing violations when reading replies

## Evidence and scope

The previous quality run observed a Windows sharing violation while a
fixture opened a newly published request. The fixture and client now retry
that specific transient error within their existing deadlines. Other errors
remain visible. See [FIX-0154](../fix-history.md#fix-0154---retry-transient-windows-mailbox-sharing-violations).

Go fixtures cover negotiated and legacy handshakes, supported and unsupported
replies, identity mismatches, timeout, disconnect and a reply from a new boot.
The PHP fixture calls the actual mailbox dispatcher with a synthetic server
stub and checks request claiming, failure codes and ordered journal events.
No real server or player session was used.

## Validation

The focused Go suite passed ten consecutive runs, the PHP fixture passed and
the focused static analysis reported no findings. The canonical quality
gate covers the same fixtures. P1-B04 addresses the pinned PMMP runtime
and its existing server scenarios.

## Live validation

On a disposable PMMP server, run the companion's capabilities and list
requests, then exercise a bounded wait and cancellation. Verify the boot
identity, typed replies and journal order. Retain the journal and server log
if the flow fails.
