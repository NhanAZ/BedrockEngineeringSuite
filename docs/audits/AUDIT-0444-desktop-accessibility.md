# AUDIT-0444 — Desktop accessibility regressions

P3-A09 restores focus to the opening control when the tool palette closes.
The workspace navigation and task log have accessible names. At narrow CSS
viewport widths the navigation scrolls horizontally and forms use one column.

Chromium tests exercise keyboard opening, search, tab, Escape, focus return,
named controls, light and dark navigation contrast, and a 420 by 305 CSS-pixel
viewport representing a 200 percent zoom of the minimum desktop window.
All nine desktop browser tests and the frontend build passed. The existing
viewer browser suite covers packet navigation and focus restoration.
Physical screen-reader and native OS zoom testing remain unobserved.
