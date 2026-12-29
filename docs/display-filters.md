# Display filters

The CLI's `inspect --display-filter` and the viewer's Display filter use
the same parser. Combine predicates with `and`, `or`, `not` and parentheses.
The existing metadata fields include packet ID, name, direction, sequence,
length and decode status. See the [metadata study](research/display-filters.md).

Use `session == "session-2"` to select one logical proxy client in a
concurrent capture. The `connection` field selects an individual connection
within that session. The viewer offers both fields in the selected event's
metadata filter suggestions.

Endpoint predicates use the source and destination recorded on the event.
`source.address` and `destination.address` compare the original address
strings using `==`, `!=` or `contains`. The `.ip` fields compare parsed
IPv4 or IPv6 addresses using `==` or `!=`. The `.port` fields compare
observed ports from a host-and-port address using unsigned values from
0 through 65535. A bare IP has no port. An absent or unparseable
component cannot satisfy a comparison, including `!=`. No DNS lookup or
packet-payload inference is performed.

```text
source.ip == "192.0.2.1" and destination.port == 19132
destination.ip == "2001:db8::1" or source.address contains "example"
```

Structured predicates address the event's `data` value using JSON Pointer.
For a decoded proxy packet, the fields are commonly under `/fields`.
Other event producers may use a different data shape. Inspect the event
before choosing a path.

```text
exists("/fields")
missing("/fields/Name")
field("/fields/Name") contains "Player"
field("/fields/Position/0") >= -1.25
field("/fields/Optional") == null
length("/fields/Items") > 0
field("/fields/Items") contains 42
```

Pointers use `~1` for a slash and `~0` for a tilde. Array indexes are
zero-based decimal values without leading zeros. An empty pointer selects
the data root. A present null satisfies `exists`. A missing path satisfies
`missing`. Comparisons against a missing path return false, including
inequality. String comparisons are case sensitive. Numeric comparisons use
decimal values without rounding to floating point. Strings and booleans
do not compare as numbers. Null equality checks for a null value, and null
inequality matches any present non-null value. `contains` checks a string
substring or scalar array membership. `length` counts array elements only.
Invalid operator and literal combinations are rejected when the filter
is parsed.

Filters are limited to 4096 UTF-8 bytes and 256 tokens. Pointers are limited
to 1024 bytes and 32 segments. Numeric literals are limited to 128 characters
and an absolute exponent of 1024. Structured data larger than 8 MiB,
missing data and invalid JSON cannot satisfy a structured predicate,
including `missing`. Boolean negation still follows ordinary boolean
logic. The filter operates on the recorded decoded view, which may have
documented truncation or notices. It does not read blobs or alter captures.

In the viewer, **Apply event metadata as filter** adds a predicate for the
selected observation. A measured scalar in **Decoded wire packet** can also
be used as a filter for recorded decoded packets with the same packet name.
This does not establish a relationship between separate raw and decoded
events. The expression addresses the recorded `/fields` view and may not
match if that view is unavailable or differs. Existing display expressions
are combined with the new predicate and validated by the shared Go parser
before application. Invalid expressions leave the active filter unchanged.
The **Exact filters** panel also offers bounded metadata suggestions from
the verified capture. Suggestions are unavailable while verification is
pending or failed.
