# AUDIT-0457 — Desktop selectors and narrow controls

## Scope and evidence

The review covered desktop changes in `96389ce`, `290a984`, `bb285d5`,
`0a9e36e`, `2289afb`, `4079f0b`, `018d2b6` and `c3ff60b`. The profile,
installed BDS build and map capture fields bypassed the shared Radix menu.
Chromium also showed a split BDS status and a second row of window buttons
at 420 × 305 CSS pixels.

The desktop controls, Settings, BDS and live map now use the existing
select primitives with bounded menu dimensions. Empty choices round-trip
to the existing empty string. The desktop stylesheet wraps BDS actions
and keeps the title bar compact at narrow widths. The Open capture button
retains its accessible name when only its icon fits. CLI and bridge
contracts are unchanged.

## Validation

The desktop frontend build and Chromium workspace tests exercise selection,
unavailable profiles, MCP configuration, BDS actions, map reset, theme
changes and keyboard focus. Visual checks used the built assets and a
synthetic desktop bridge at 840 × 610 and 420 × 305. The latter simulates
200 percent zoom. No browser console errors appeared. No public server,
native display scaling or physical screen reader was tested.

All 11 Chromium tests passed, including keyboard selection at the end of a
51-entry capture menu. The production desktop build and vet checks,
`tools/format.ps1`, `tools/quality.ps1 -LowMemory` and whitespace checks
passed on Windows. Recheck native controls on the packaged application.
