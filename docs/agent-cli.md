# Agent CLI formats

The [v1 JSON Schema document](schemas/agent-cli-v1.json) describes the
structured CLI formats listed below. Its identity is
`urn:bedrock-engineering-suite:agent-cli:1`. Select a definition using a
JSON Schema reference such as `agent-cli-v1.json#/$defs/networkResponse`.
The document is a collection of definitions. Validate against the selected
definition rather than the document root.

## Streams and results

| Command | Format | Schema definition |
| --- | --- | --- |
| `golem --data DIR` | One request and response per JSON line | `golemRequest`, `golemResponse` |
| `golem network --server TARGET` | JSON Lines requests and responses, including an initial connection response | `networkRequest`, `networkResponse` |
| `golem network --report FILE` | One JSON report | `networkReport` |
| `inspect --format jsonl DIR` | One full capture event per line | `captureEvent` |
| `inspect --format summary DIR` | One metadata record per line | `inspectionSummary` |
| `verify DIR` | One JSON result | `verifyResult` |
| `analyze DIR` | One JSON result | `analysisSummary` |
| `import` and `export` | One JSON result on success | `importResult`, `exportResult` |

The schema describes the outer structure and commonly consumed fields.
Packet data, plugin results and some derived analysis details remain open
objects. Their contents depend on the observation. The [capture format](capture-format.md)
and [analysis guide](analysis-and-export.md) describe those fields and their
limitations. Other inspect formats have their own layouts or binary output.
MCP uses its own JSON-RPC transport and tool schemas. See the
[MCP guide](golem-mcp.md).

Read stdout as the selected format and keep stderr separate. JSON Lines
contains one JSON value per line. The scenario clients process requests in
order. A failed request can produce a response before the process exits.
Blank input lines are ignored. The simulation CLI accepts a single
`--request` or a JSON Lines input. The network CLI emits its connection
response before scenario responses. An interrupted or failed stream may
contain useful partial output. Check the process exit code and the last
complete record before continuing.

## Errors and limits

| Exit | Meaning for structured CLI commands |
| --- | --- |
| 0 | The command completed successfully under its own checks. |
| 1 | Runtime, transport, integrity, assertion or output failure. A result may already have been written. |
| 2 | Invalid command arguments or scenario input. Earlier records may already have been written. |

These are process outcomes. Individual commands can have more specific
conditions. For example, a failed session can pass `verify` when its capture
is internally consistent. A scenario input read failure exits with 2 for
the simulation CLI and 1 for the network CLI. The simulation response has `ok`, a legacy
`error` string and, with the v2 adapter, a `failure` containing `code` and
`message`. Known codes are documented in the [adapter contract](golem-adapter.md).
Unknown codes should be preserved. Network scenario failures carry an
`error` string. CLI diagnostics on stderr are human-readable and are not a
stable JSON error envelope.

Both scenario readers bound a line to 1 MiB. Simulation mailbox messages
also have a 1 MiB limit and require a per-request deadline of at most ten
minutes. Network scenario durations are positive and at most ten minutes.
See the [simulation](golem.md) and [network](golem-network.md) guides for
connection and field limits. An interrupted simulation request may already
have had effects. Inspect its retained journal before deciding whether to
submit another request.

## Pagination and ordering

`inspect` uses inclusive `--from-sequence` and `--to-sequence` bounds.
`--limit` bounds the number of matching events and zero keeps all matches.
For the next page, start at the last returned sequence plus one and retain
the same filters and upper bound. Sequence numbers belong to one capture.
An empty page ends a scan of a closed capture.

MCP `packet_find` uses an exclusive `after` cursor and returns `next_after`.
The default page size is 25 and the maximum is 100. Continue with
`next_after` and the same filters. `limit_reached` means the page filled,
and a later page may still be empty. See the MCP guide for live waits and
tool limits.

## Version policy

The schema document has its own version. Capture events and analysis carry
the capture schema identity. Network Golem responses carry the network
schema identity. Simulation responses carry the negotiated adapter schema.
The verification, import, export and inspection summary formats have no
separate wire version field. Their documented shapes are associated with
this document version.

Consumers should check identity fields where present, tolerate additional
output fields and preserve unknown event kinds and error codes. Requests
reject unknown top-level fields in the scenario readers. Incompatible
changes to a documented format require a new schema version and migration
notes. Do not infer a format version from the executable version alone.
The current document does not change the CLI wire format.
