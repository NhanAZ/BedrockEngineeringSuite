# AUDIT-0377 - Observed endpoint filters

- Commit subject: `feat(analysis): filter by source and destination endpoints`
- Change type: CLI and viewer filtering
- Runtime impact: local inspection only

The capture endpoint stores the observed network address string.
The shared filter compares this string or parses its IP and port components.
The viewer index retains the observed endpoint for filtering. No data is
inferred from packet payloads and the capture schema is unchanged.

Focused tests cover IPv4, IPv6, bare addresses, invalid ports, missing
endpoints and boolean combinations. CLI and viewer results agree on a
synthetic capture. Chromium checks exercised the endpoint filter and
the previous typed filter without console or page errors.
