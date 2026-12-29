# AUDIT-0387 - BDS lifecycle through MCP

- Commit subject: `feat(mcp): manage BDS test instances`

The MCP BDS mode exposes versioned build and instance lists, creation,
start, stop and bounded log tails. It selects installations by ID and
instances by name inside an operator-selected trusted root. Process control
uses the shared BDS manager. The manager stops only processes it owns and
stops them when the MCP connection closes.

The tool contract limits log tails to 65536 bytes. The manager limits
directory entries to 256 and concurrent owned processes to eight. Instance
creation verifies the selected installation archive before extraction.
The root grants local execution authority and must be controlled by the
operator. Logs can contain private server information.

Synthetic tests cover selection, creation, ownership, shutdown, invalid
names, missing builds and tool schemas. The opt-in Windows test created,
started, inspected and stopped official BDS 1.26.71.1 through the MCP
transport. The symlink test was skipped on Windows because the current
account lacked symlink privileges. Linux live execution remains untested.
