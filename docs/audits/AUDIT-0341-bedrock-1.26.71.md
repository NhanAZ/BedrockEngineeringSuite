# AUDIT-0341 - Select Bedrock 1.26.71 metadata

## Intent and scope

Resolve the local review triggered by issue #18. Select the stable 1.26.71
client version while retaining protocol 2259 and the existing packet codecs.
The official schema diff adds skin image constraint descriptions and changes no
field types or ordering. See the [protocol review](../research/protocol-1.26.71.md)
for the immutable sources and limitations.

## Compatibility

The proxy and Golem fixtures verify the selected version and protocol in
capture evidence. Existing skin validation is covered with valid and malformed
synthetic images. The capture schema and resource-pack events remain unchanged.
BedrockPackArchive continues to use the existing archive, manifest and key
references. Its current-producer fixture and stamped version check cover the
new metadata.

## Automated validation

The clean baseline quality gate passed. The canonical formatter and quality gate
passed for the update, including tests, build, static analysis with zero issues,
vulnerability scanning, license inventory and whitespace checks. The Mojang
watcher reported no newer release after the baseline update.

The stamped producer compatibility check uses the revision containing this
audit. It runs the archive importer tests with the producer binary and Golem MCP
enabled, including the synthetic archive and metadata fixtures.

## Live validation

Live interoperability remains pending. The same protocol number does not prove
that servers treat the new client version identically. On an owner-controlled
Bedrock Dedicated Server and the applicable Featured, Creator and other server
categories, complete login and pack negotiation, reach spawn, observe traffic in
both directions, close and verify the capture and analysis. Retain the closed
capture privately if the flow diverges. No live or retail-client result is
claimed here.
