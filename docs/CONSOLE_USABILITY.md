# Operator console usability increment

14 November 2026. This increment retains the React 19/TypeScript/Vite console,
local Inter/Arabic font stacks, semantic typography tokens and AETHER ATLAS
dark teal identity. Browser fixtures exercise the actual rendered application;
they do not establish installed device, identity or screen-reader qualification.

## Design direction

The audience is an operator triaging a dense queue on a workstation or small
screen. The interface uses restrained dark surfaces, explicit boundaries and
readable operational state. Navigation and primary actions keep stable targets
as the viewport shrinks. The existing type hierarchy and numeric alignment remain
shared across modules. Motion communicates state and respects reduced-motion
preferences. A separate mobile connection-state row is the signature cue: its
status stays readable alongside reachable actions rather than disappearing into
an icon. No external component inspiration was needed.

## Findings and changes

Actual Chrome measurements at 1440, 900, 390 and 320 CSS-pixel widths found:

| Finding | Resulting behavior |
| --- | --- |
| Navigation rows approximately 39.5 px high and workspace picker 35 px high | Navigation and workspace controls retain a 44 px minimum target |
| Mobile Refresh approximately 33.5 px high and palette trigger only 25 px wide | Primary actions and palette trigger retain 44 px targets |
| Personal/shared view inputs and controls 40 px high | Queue view controls retain the same 44 px target floor |
| Mobile header distributed controls across inconsistent rows | Connection state has a readable row; actions wrap together within the viewport |
| Focus outlines can meet clipped table edges | Table controls and keyboard-focusable scrolling regions show inset focus |
| Fixed viewport height bounds do not track mobile browser chrome | Dialogs use dynamic viewport bounds and internal scrolling |
| Mobile palette icon had no name after responsive text was hidden | The integrated trigger requires an explicit accessible name at every viewport |
| Creation dialog returned focus to the document body after Escape | The integrated dialog must preserve and restore its opening control after removal |

[console-usability.css](../frontend/src/console-usability.css) loads after the
shared typography and feature styles. It adds constrained wrapping, target sizes,
viewport-aware dialog bounds, safe-area spacing, forced-colors focus and reduced
motion. Application integration owns the accessible palette name, main-content
skip focus, focusable table region and native dialog restoration.

The existing responsive tables preserve their columns through a separately
scrollable region. Keyboard users can focus that region and use arrow keys;
whole-page horizontal scrolling is unnecessary. Long source text and IPv6 values
retain the existing direction isolation and wrapping rules.

## Verification

[console-usability.spec.ts](../frontend/e2e/console-usability.spec.ts) defines four
reproducible browser scenarios: 320 px reflow and independent keyboard table
scrolling with an accessible header; 900 px RTL sidebar/control bounds; a
320×640 px native creation dialog with Escape focus restoration; and explicit
focus under forced colors and reduced motion. The scenarios use scoped API
fixtures, long workspace/source text, and real Chrome layout and focus behavior.

Run with the supported Node toolchain and an installed Chrome:

```sh
NOC_CHROME_BIN=/opt/google/chrome/chrome \
  npm --prefix frontend run e2e -- console-usability.spec.ts --workers=1
```

Before/after screenshots are retained in `artifacts/ui-usability/`. Baseline
captures demonstrate the target-size findings; the final integrated captures and
browser exit result establish only their recorded application snapshot. Full
screen-reader/operator task-time acceptance, real mobile Safari, poor-link
commissioning and every console workflow remain separate release gates.
