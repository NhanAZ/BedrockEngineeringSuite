# AUDIT-0373 - Publish agent API guidance

- Commit subject: `docs: publish versioned agent API`
- Change type: documentation
- Runtime impact: no

The guide links the existing CLI schema and MCP contract. It documents
wire identities, additive output handling, incompatible changes and
migration. The Go SDK is tracked in P1-B11 and internal packages have
no public compatibility guarantee. The guide distinguishes the suite
release from the Bedrock and agent contract versions.

The project quality gate and whitespace checks validate the change.
