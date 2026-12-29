# BDS test compatibility

The server build and client profile are separate selections. The table records
observations for the exact combinations tested. A reachable download or a
matching-looking version number does not establish protocol compatibility.

| BDS build | Platform | Client profile | Observed flow |
| --- | --- | --- | --- |
| 1.26.71.1 stable | Windows amd64 | `stable-1.26.71`, protocol 2259 | Official build installed and started. Authenticated NetherNet login and spawn passed with no custom pack and with one synthetic pack. The latter observed pack identity, version, data information and chunks. The CLI also closed its capture and stopped the server. MCP managed the server lifecycle. |
| 1.26.71.1 stable | Linux | Not tested | Official link returned a matching length to HEAD during source review. Installation, startup and client flow remain untested. |
| 1.27.0.22 preview | Windows and Linux | Not tested | Official preview links returned matching lengths to HEAD. No preview client or server session was exercised. |
| 1.21.0.03 stable | Linux | Not tested | Historical link returned a matching length to HEAD. No archive or client flow was tested. |
| 1.6.0.15 stable | Windows | Not tested | Historical link returned a matching length to HEAD. No archive or client flow was tested. |
| 1.19.50.21 preview | Windows and Linux | Not tested | Historical links returned matching lengths to HEAD. No archive or client flow was tested. |

The Windows desktop control flow was tested with a browser bridge mock. It uses
the same manager as MCP. Native dialogs were not exercised. The live Windows
network test did not test a retail client or a server-side Golem adapter.
See [network evidence](audits/AUDIT-0385-bds-network.md),
[CLI evidence](audits/AUDIT-0386-bds-cli.md),
[MCP evidence](audits/AUDIT-0387-bds-mcp.md) and
[desktop evidence](audits/AUDIT-0388-bds-desktop.md).

## Historical downloads

The official current-links endpoint does not enumerate history. The
[pinned source review](research/bds-version-sources-2026-12-29.md) records the
community index and its provenance. Additional HEAD checks of the historical
rows above returned HTTP 200 with the recorded lengths. HEAD does not verify
archive contents or guarantee future availability. No unavailable historical
download was confirmed in this sample. Other historical entries are unverified.

Mark a build **unavailable** if its official URL cannot be obtained or the
download fails, and record the observed status and date. Leave its client
combination **untested** until an exact profile and an actual session have
been verified. Do not substitute a mirror or infer compatibility from the
catalog. Verify archive integrity during installation.
