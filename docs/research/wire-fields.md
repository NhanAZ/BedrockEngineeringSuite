# Byte provenance in native observations

The tooling comparison and FIX-0189 cover offset navigation and hex highlighting. A decoded JSON value does not supply its original byte boundaries. Re-encoding or searching for a value is ambiguous for repeated values, optional fields and noncanonical integers. This is a missing capability.

Use the local protocol 2259 reader and each selected packet's actual Marshal method in the MIT gophertunnel adapter, as reviewed in [the protocol baseline](protocol-1.26.70.md). Register addressable packet fields by their declared names, matching internal/packetview/encode.go. Observe the reader position before and after each supported method. Attribute bytes only when the destination identifies a field of that packet. A temporary count, helper value or unsupported nested object can leave gaps. Do not infer names for these bytes. A length-prefixed field includes its prefix. Each position or vector is one field when the codec reads the whole vector in one operation. Use the recorded direction to choose a packet pool. Limit this derived view to reviewed packet types and native captures. The trace adds no protocol definitions or capture fields.

For UDP, [ADR 0023](../decisions/0023-raknet-datagrams.md) identifies the adapter and sources. Local go-raknet packet.go reads a flag byte and a big-endian bit length, with little-endian 24-bit message, sequence and order indices as applicable. Order channel follows the order index. Split metadata consists of big-endian count, identifier and index. Handle the adapter's five reliability classes only. Stop on non-byte lengths, unknown variants and short input. Preserve fragment coordinates in the field trace. No third-party code has been copied.

Imported link-layer frames use the same RakNet field reader after bounded
link, IP and UDP parsing. The [IANA link-type registry](https://www.iana.org/assignments/pcap)
identifies the supported link types. The
[libpcap 1.10.5 cooked-header definition](https://github.com/the-tcpdump-group/libpcap/blob/libpcap-1.10.5/pcap/sll.h)
documents Linux SLL and SLL2 offsets. [RFC 791](https://www.rfc-editor.org/rfc/rfc791)
and [RFC 8200](https://www.rfc-editor.org/rfc/rfc8200) describe IP framing,
and [RFC 768](https://www.rfc-editor.org/rfc/rfc768) defines UDP length.
The source frame reference and offsets remain visible. Fragmented IP,
unsupported encapsulations and invalid lengths stop interpretation. A
connected RakNet flag or offline magic identifies a candidate only. No
endpoint role, connection identity or successful delivery is inferred.

## Nested wire destinations

The initial reader at dfaf96a records top-level addresses before decoding. A controlled SubChunk with one all-air entry linked only 14 of its 25 bytes. The in-tree MIT protocol/io.go allocates slices during reading, then passes element addresses to the declared methods. OptionalFunc reads the presence bool and the value into separate members of protocol.Optional. The first-pass address table cannot identify either class. This is a coverage limitation, separate from the FIX-0189 rendering correction.

Use the actual read destinations after allocation. Match typed pointer identity while retaining the observed destinations, never by searching for bytes or re-encoding. Resolve only exported structures, bounded arrays and slices, plus the adapter's Optional presence and value destinations. The presence suffix is a wire annotation. Decoded event JSON can omit the optional internals. The adapter's packet/client_cache_blob_status.go, client_cache_miss_response.go, sub_chunk_request.go, protocol/blob_cache.go, block.go and sub_chunk.go expose these paths with explicit length bounds. Counts decoded through temporaries still lack a field destination. Limit the walk and pending measurements independently. The client_bound_map_item_data.go pixel loop passes individual addresses to BEARGB in protocol/reader.go. Trace each measured four-byte read using the codec's RGBA result. The wire layout and codec remain unchanged.

## Ordered message reconstruction

The field trace exposes split coordinates. The MIT adapter at 0d1fd09e2cf6 in
third_party/go-raknet/conn.go assigns one order index to the message in
Conn.write. Message indices are per reliable fragment. The split reader
combines in index order and uses a limit of 512 when limits are enabled.
packet.go identifies reliable ordered mode 3. A synthetic native Golem
exchange independently exhibited both four-part and 31-part messages.

The archived RakNet [reliability definitions](https://github.com/facebookarchive/RakNet/blob/1a169895a900c9fc4841c556e16514182b75faf8/Source/PacketPriority.h)
and [ReliabilityLayer](https://github.com/facebookarchive/RakNet/blob/1a169895a900c9fc4841c556e16514182b75faf8/Source/ReliabilityLayer.cpp)
were inspected on 2026-12-30. The BSD-style source upgrades unreliable
split sends to reliable classes and copies the packet header state into each
fragment. This supports observing reliable (2), reliable ordered (3) and
reliable sequenced (4) layouts in the local wire reader. Mode 2 has no order
index. Mode 4 includes both order and sequence indices. This is structural
evidence from RakNet, not proof that a particular Bedrock server emits every
class. No source code was copied.

Group split frames only on a named connection with both endpoints and matching
direction, hop, channel, stage, session, reliability and split ID. Include
order channel and index for ordered or sequenced classes, and sequence index
for sequenced classes. A shared listener cannot establish that a tuple belongs
to just one connection. Preserve duplicate evidence and refuse inconsistent
counts or contents even after seeing all indices. The finite identifiers can
wrap, and a complete wrap may be invisible in the selection.

The local go-raknet `acknowledge.go` reads inclusive ranges of datagram
sequence numbers. `conn.go` handles ACK and NACK in the recovery queue.
The offline view links only a unique earlier observed datagram on the reverse
endpoint tuple with the same connection, session, channel, stage and hop.
Duplicate sequence numbers, overlapping ranges and missing scope remain
diagnostics. An ACK or NACK is a transport observation and cannot establish
game-level delivery. No additional collection or transport behavior is needed.
