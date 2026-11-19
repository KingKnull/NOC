# Enterprise typography implementation

AETHER ATLAS uses centralized semantic typography roles, self-hosted SIL Open
Font License WOFF2 fonts (`Inter`, `JetBrains Mono`, primary
`IBM Plex Sans Arabic` 400/500/600/700, and secondary fallback `Cairo`
400/500/600/700), metric-matched local fallback faces (`Inter Fallback`,
`JetBrains Mono Fallback`), an enforced 11px information floor, fluid wallboard
and KPI roles, and LTR bidi isolation on technical values. The English operator
console runs left-to-right while preserving CSS logical layout and `[lang|="ar"]`
Arabic script rules. Independent human/production qualification remains separate
from local automated verification.

## Architecture and enforcement

`frontend/src/console.css` establishes the `@layer reset, tokens, base,
components, typography, utilities` cascade before importing `tokens.css`,
`fonts.css`, workspace component stylesheets, centralized `typography.css`, and
accessibility/density utilities.

- `scripts/check-console-assets.mjs` enforces that no stylesheet declares
  `font`, `font-size`, `font-weight`, `font-family`, or numeric `line-height`
  outside `tokens.css`, `fonts.css`, and `typography.css`; forbids remote CSS
  and font URLs across source and `dist/`; enforces the `11px` (`0.6875rem`)
  font-size floor; and verifies every entry in `frontend/public/fonts/manifest.json`
  (WOFF2 header, byte length, SHA-256 digest, `@font-face` reference, and SIL
  OFL 1.1 copyright notice, including `--dist` and `--require-arabic`).
- `scripts/check-console-colors.mjs` verifies WCAG contrast across dark and
  light themes (`>= 4.5:1` text and state foregrounds, `>= 3:1` control and
  state borders) and forbids literal `#hex`, `rgb()`, and `hsl()` colors outside
  `tokens.css`.

## Tokens and component roles

Sizes use `rem` against the browser's unmodified `16px` root so user font-size
preferences and browser zoom work natively.

| Role token | Default size (16px root) | Family | Weight | Leading |
| --- | --- | --- | --- | --- |
| `--type-display` | `36px` (`2.25rem`) | UI (`--font-ui`) | 600 | 1.25 |
| `--type-page-title` | `24px` (`1.5rem`) | UI (`--font-ui`) | 600 | 1.25 |
| `--type-section-title` | `18px` (`1.125rem`) | UI (`--font-ui`) | 600 | 1.25 |
| `--type-subsection` | `15px` (`0.9375rem`) | UI (`--font-ui`) | 600 | 1.25 |
| `--type-component-title` | `14px` (`0.875rem`) | UI (`--font-ui`) | 600 | 1.25 |
| `--type-body` | `13px` (`0.8125rem`) | UI (`--font-ui`) | 400 | 1.5 |
| `--type-body-emphasized` | `13px` (`0.8125rem`) | UI (`--font-ui`) | 500 | 1.5 |
| `--type-navigation` | `13px` (`0.8125rem`) | UI (`--font-ui`) | 500 | 1.5 |
| `--type-table` | `13px` (`0.8125rem`) | UI (`--font-ui`) | 400 | 1.4 |
| `--type-table-header` | `12px` (`0.75rem`) | UI (`--font-ui`) | 600 | 1.4 |
| `--type-secondary` | `12px` (`0.75rem`) | UI (`--font-ui`) | 400 | 1.5 |
| `--type-metadata` | `11px` (`0.6875rem`) | UI (`--font-ui`) | 500 | 1.4 |
| `--type-button` | `13px` (`0.8125rem`) | UI (`--font-ui`) | 500 | 1.5 |
| `--type-kpi` | `28px–36px` (`clamp(1.75rem, 2vw, 2.25rem)`) | Mono (`--font-mono`) | 600 | 1.25 |
| `--type-metric` | `24px` (`1.5rem`) | Mono (`--font-mono`) | 600 | 1.25 |
| `--type-code` | `12px` (`0.75rem`) | Mono (`--font-mono`) | 400 | 1.6 |

`Inter` serves descriptive UI text with tabular numerals (`"tnum" 1`) and
`cv05`/`cv08` character disambiguation. `JetBrains Mono` serves KPI values,
code, technical identifiers, IPv4/IPv6 addresses, hashes, measurement readouts,
explicit `<time>` elements, numeric rules JSON, and generated configuration
with ligatures disabled so operators and network syntax remain unambiguous.

## Local font bundle

`frontend/public/fonts/` packages 21 verified SIL OFL WOFF2 files totaling
537,900 bytes (see [frontend/public/fonts/README.md](../frontend/public/fonts/README.md)):

- `Inter` variable `100 900` normal (7 script subsets, `inter-OFL.txt`)
- `JetBrains Mono` variable `100 800` normal (6 script subsets, `jetbrains-mono-OFL.txt`)
- `IBM Plex Sans Arabic` static `400`, `500`, `600`, `700` normal (`ibm-plex-sans-arabic-OFL.txt`)
- `Cairo` static `400`, `500`, `600`, `700` normal secondary fallback (`cairo-OFL.txt`)

## Arabic and bidirectional text

- Arabic content (`[lang|="ar"]`) selects `IBM Plex Sans Arabic` (falling back
  to `Cairo`) and expands line-height to `1.8` (body), `1.5` (headings), and
  `1.7` (tables). Nested `lang="en"` elements restore the Latin UI stack.
- Technical tokens (`code`, `kbd`, `samp`, `time`, `.technical-value`,
  `.resource-id`) enforce `direction: ltr; unicode-bidi: isolate;` so technical
  identifiers, timestamps, and network notation never reverse inside mixed-script
  text.

## Verification

```sh
npm run lint:typography
npm run check:ui-colors
npm run check
npm run build
node scripts/check-console-assets.mjs --dist --require-arabic
npm --prefix frontend run test
```
