# Display filters

The CLI's `inspect --display-filter` and the viewer's Display filter use
the same parser. Combine predicates with `and`, `or`, `not` and parentheses.
The existing metadata fields include packet ID, name, direction, sequence,
length and decode status. See the [metadata study](research/display-filters.md).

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
