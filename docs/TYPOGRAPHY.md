# Enterprise typography implementation

AETHER ATLAS uses centralized semantic typography roles, self-hosted SIL Open
Font License WOFF2 fonts (`Inter`, `JetBrains Mono`, primary
`IBM Plex Sans Arabic`, and secondary fallback `Cairo`), metric-matched local
fallback faces (`Inter Fallback`, `JetBrains Mono Fallback`), an enforced 11px
information floor, fluid 10-foot wallboard roles, and LTR bidi isolation on
technical spans.

## Architecture and enforcement

`frontend/src/tokens.css` owns every primitive scale step, line-height, weight,
and semantic role token. `frontend/src/fonts.css` declares all local `@font-face`
rules. `frontend/src/typography.css` assigns roles to component selectors across
every console workspace, including topology, Sentinel, log intelligence, flow
and network investigation, metrics, dashboards, and the operations wallboard.

`scripts/check-console-assets.mjs` enforces in CI that:

- No stylesheet declares `font`, `font-size`, `font-weight`, `font-family`, or
  numeric `line-height` outside `tokens.css`, `fonts.css`, and `typography.css`.
- No remote CSS/font URL appears in source or production bundles.
- No declared `font-size` or `--font-size-*` token drops below `11px`
  (`0.6875rem`).
- Every entry in `frontend/public/fonts/manifest.json` has a valid WOFF2 header,
  exact byte length, SHA-256 digest, `@font-face` declaration, and packaged SIL
  OFL 1.1 copyright notice (including `--dist` and `--require-arabic`).

## Tokens and component roles

Sizes use `rem` against the browser's unmodified `16px` root so user font-size
preferences and page zoom scale naturally.

| Role token | Default size (at 16px root) | Family | Weight | Leading |
| --- | --- | --- | --- | --- |
| `--type-display` | `28px–36px` (`clamp(1.75rem, 2.5vw, 2.25rem)`) | UI (`--font-ui`) | 600 | 1.25 |
| `--type-page-title` | `24px` (`1.5rem`) | UI (`--font-ui`) | 600 | 1.25 |
| `--type-section-title` | `20px` (`1.25rem`) | UI (`--font-ui`) | 600 | 1.25 |
| `--type-subsection` | `17px` (`1.0625rem`) | UI (`--font-ui`) | 600 | 1.25 |
| `--type-component-title` | `15px` (`0.9375rem`) | UI (`--font-ui`) | 600 | 1.25 |
| `--type-body` | `14px` (`0.875rem`) | UI (`--font-ui`) | 400 | 1.5 |
| `--type-body-emphasized` | `14px` (`0.875rem`) | UI (`--font-ui`) | 500 | 1.5 |
| `--type-navigation` | `13px` (`0.8125rem`) | UI (`--font-ui`) | 500 | 1.5 |
| `--type-table` | `13px` (`0.8125rem`) | UI (`--font-ui`) | 400 | 1.4 |
| `--type-table-header` | `12px` (`0.75rem`) | UI (`--font-ui`) | 600 | 1.4 |
| `--type-secondary` | `12px` (`0.75rem`) | UI (`--font-ui`) | 400 | 1.5 |
| `--type-metadata` | `11px` (`0.6875rem`) | UI (`--font-ui`) | 500 | 1.4 |
| `--type-button` | `12px` (`0.75rem`) | UI (`--font-ui`) | 600 | 1.5 |
| `--type-kpi` | `28px–36px` (`clamp(1.75rem, 2.2vw, 2.25rem)`) | Mono (`--font-mono`) | 600 | 1.25 |
| `--type-metric` | `24px` (`1.5rem`) | Mono (`--font-mono`) | 600 | 1.25 |
| `--type-code` | `12px` (`0.75rem`) | Mono (`--font-mono`) | 400 | 1.6 |
| `--type-wallboard-title` | `24px–36px` (`clamp(1.5rem, 2vw, 2.25rem)`) | UI (`--font-ui`) | 600 | 1.25 |
| `--type-wallboard-panel` | `16px–22px` (`clamp(1rem, 1.2vw, 1.375rem)`) | UI (`--font-ui`) | 600 | 1.25 |
| `--type-wallboard-kpi` | `36px–68px` (`clamp(2.25rem, 3.8vw, 4.25rem)`) | Mono (`--font-mono`) | 700 | 1.25 |
| `--type-wallboard-record` | `18px–26px` (`clamp(1.125rem, 1.35vw, 1.625rem)`) | UI (`--font-ui`) | 600 | 1.4 |
| `--type-wallboard-body` | `14px–18px` (`clamp(0.875rem, 1vw, 1.125rem)`) | UI (`--font-ui`) | 400 | 1.5 |

`Inter` serves Latin UI copy, labels, headings, and descriptive table columns.
`JetBrains Mono` serves KPI counters, metric readouts, timestamps, code, IPv4/
IPv6 addresses, hashes, identifiers, and configuration blocks with strict
tabular numerals (`"tnum" 1`) and disabled ligatures (`"liga" 0, "calt" 0`) so
network and query syntax stay unambiguous. Both Latin normal variable faces are
preloaded in `frontend/index.html` and backed by metric-matched local fallback
rules (`size-adjust`, `ascent-override`, `descent-override`).

## Local font bundle

`frontend/public/fonts/` packages 20 verified WOFF2 files totaling 523,948
bytes (see [frontend/public/fonts/README.md](../frontend/public/fonts/README.md)):

- `Inter` variable `100 900` normal (7 script subsets, `inter-OFL.txt`)
- `JetBrains Mono` variable `100 800` normal (6 script subsets, `jetbrains-mono-OFL.txt`)
- `IBM Plex Sans Arabic` static `400`, `500`, `600`, `700` normal (`ibm-plex-sans-arabic-OFL.txt`)
- `Cairo` static `400`, `500`, `600` normal secondary Arabic fallback (`cairo-OFL.txt`)

Unused italic WOFF2 subsets and superseded non-variable IBM Plex Sans/Mono
binaries were removed to minimize offline distribution weight.

## Arabic, bidirectional text and accessibility

- Arabic content (`lang="ar"` or `lang|="ar"`) selects `IBM Plex Sans Arabic`
  first (with `Cairo` as offline fallback) and expands line-height to `1.8`
  (body), `1.5` (headings), and `1.7` (tables). Nested `lang="en"` boundaries
  restore the Latin UI stack automatically.
- The RTL layout switch sets `dir="rtl"` on both `<html>` and `.app-shell`
  without misrepresenting English prose as Arabic. All stylesheets use CSS
  logical properties (`inline-start`/`inline-end`, `inset-inline`, `text-align:
  start`), and directional icons (`chevron`, `arrow`, `logout`) mirror under
  `[dir="rtl"]`.
- Inline `code`, `kbd`, `samp`, `time`, `.technical-value`, and `.resource-id`
  enforce `direction: ltr; unicode-bidi: isolate;` without forcing inline-block
  boxes that break sentence wrapping.
- Dark and light semantic palettes in `tokens.css` maintain WCAG 2.2 AA (`>=
  4.5:1`) text contrast and WCAG 1.4.11 (`>= 3:1`) interactive boundary
  contrast (`--border-strong`) across both themes.

## Verification

Run:

```sh
npm run check:ui-assets
npm run build
node scripts/check-console-assets.mjs --dist --require-arabic
npm --prefix frontend run test
```

Full browser visual/axe qualification additionally requires `npm run test:ui`
in an environment that permits local browser launching and loopback binding.
