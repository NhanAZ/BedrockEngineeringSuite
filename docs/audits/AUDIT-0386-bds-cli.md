# AUDIT-0386 - Managed BDS in the Golem CLI

- Commit subject: `feat(cli): use managed BDS test instances`

The existing Golem network and MCP connection workflows accept
`bds:INSTANCE_DIR`. The suite validates and starts the selected managed
instance, connects through authenticated local NetherNet signaling, and stops
the owned process on failure or session close. The instance and its logs are
preserved. Ordinary host and experience selectors retain their behavior.
Lifecycle errors retain their typed code.

The BDS 1.26.71.1 test exposed a TCP signaling port and the distribution's
enabled, empty allow-list. Allocation and preflight now check the TCP port as
well as UDP. The suite preserves the allow-list setting. The disposable live
test disables the list only in its own instance.

The opt-in Windows test completed authenticated spawn with client
`stable-1.26.71` / protocol 2259, closed the canonical capture and stopped
the server. A synthetic occupied-TCP test covers the lifecycle failure.
Linux and older server versions remain untested for this workflow.
