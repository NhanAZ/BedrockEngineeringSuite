# AUDIT-0458 — Desktop workspace motion

## Scope and implementation

Add visual feedback for section changes, form interactions and task state.
The desktop entry point moves the active highlight between the existing
navigation buttons. The original dashboard SVG groups its blocks by column
for a staggered entrance. The workspace stylesheet uses the existing page
mount and shadcn/ui control states. The task panel uses the installed Radix
Collapsible primitive to measure its content and support both transitions.
Its closing content becomes inert immediately. The workspace honors
`prefers-reduced-motion`. No package, viewer API, CLI or capture change
is required.

## Evidence and validation

The baseline was `161887e`. Chromium checks exercised the built frontend
with the existing synthetic desktop bridge. Stopping animations midway
exposed a highlight covering intermediate navigation labels. Isolating the
navigation stacking context kept all labels above it. Visual checks covered
the dashboard, navigation, task panel and selectors in both themes, including
a 420 × 305 CSS viewport.

All 13 workspace tests passed, including normal and reduced motion, rapid
output toggles, keyboard focus, menu positioning and packet viewer navigation.
The browser runs reported no console errors. These tests do not measure
native WebView performance or OS accessibility settings. Check those on
the target desktop. No live game session is required for this visual change.

The first quality run failed in the separate loopback test
`TestMCPClientCompatibilityWindow/current/network` with a canceled packet
read. One of ten standalone repetitions failed and ten repetitions under
the low-memory settings passed. The fixture sends chat then immediately
quits before waiting for the server's acknowledgement. This may explain
the intermittent failure and merits separate investigation. No MCP code
or tests changed here.

The full `tools/quality.ps1 -LowMemory` rerun passed, as did
`tools/format.ps1`, desktop production vet and build, and
`git diff --check`.
