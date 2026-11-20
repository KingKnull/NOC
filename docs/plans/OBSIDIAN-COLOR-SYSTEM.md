# UI-COLOR-009 — Obsidian Intelligence

User-authorized global color standard, 20 November 2026. This adds presentation
scope to the ongoing Command Center V2 work; it does not authorize other feature
changes. Preserve React, CSS layers, existing light theme and every operation.

The audit found centralized tokens already used throughout components, but the
palette was inconsistent with the requested standard, raw browser-theme constants
duplicated CSS, and repeated surface gradients/glows over-emphasized panels.

Apply exact requested dark surfaces, base semantic hues and module-accent tokens
in `tokens.css`; reuse semantic foreground/background/border roles. Raw muted,
critical and low hues cannot safely serve as small text on every surface. Provide
accessible `*-fg` variants, replace text consumers, keep base status markers and
chart colors, and measure their actual contrast. Unknown/offline receive distinct
presentation tokens. Module accents are restrained contextual cues; interaction
highlights remain cyan. Future module tokens do not imply those modules exist.

Remove decorative surface gradients/glow shadows without changing layout or data
flows. Preserve neutral elevation, keyboard focus, hover, active, selected and
disabled behavior. Resolve browser chrome from CSS and preserve the functioning
light palette with independent contrast checks. No dependency/API/schema change.

Verify expanded global contrast/token lint, typography/assets, frontend
types/tests/production build and browser route/interaction/accessibility coverage
in both themes. Evidence is retained with the Command Center
[report](../reports/COMMAND-CENTER-V2.md). No production deployment.
