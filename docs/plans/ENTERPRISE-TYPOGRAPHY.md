# Enterprise operational typography — UI-TYPE-002

Date: 16 November 2026. Scope: React 19/Vite console typography and presentation only.

## Direction and acceptance

- Audience: operators comparing faults, evidence, identifiers and measurements during sustained workstation use.
- Tone: precise, restrained, authoritative; preserve the existing charcoal/teal identity.
- Layout: retain working panels and routing; use a compact heading hierarchy and predictable table leading without shrinking targets.
- Typography: self-hosted Inter for interface/prose, JetBrains Mono for technical values; tabular numerals and no code ligatures.
- Surfaces: existing dark/light semantic palettes, with measured corrections for text contrast.
- Motion: existing interaction transitions only; no new decorative animation.
- Distinctive treatment: a clear visual separation between operational prose and aligned, isolated technical evidence.

Audit all source modules, CSS imports, reusable tables/forms/dialogs, navigation destinations, fonts, formatting and themes before implementation. Extend `tokens.css`/`typography.css`; do not create a competing system. Heading targets: page24, section18, subsection15, card14; body13, secondary12, supporting11, table13/header11, navigation13, button12, technical12, metric24/KPI30 (rem units). Essential evidence stays at least12; preserve expanded Arabic leading/Cairo fallback.

Centralize remaining typography/tracking. Keep ordinary prose sans, logs/code mono, numeric columns aligned, identifiers intact in scrollable tables, and long unbounded content accessible through wrapping outside tables. Use shared presentation formatting with documented precision; retain exact originals/raw metric readings and integer flow contracts. No backend/API/state changes, dependency, migration or production deployment.

## Verification and failure risks

Risks: CSS specificity, reset shorthands losing numeric features, longer UTC timestamps, long IPv6 identifiers, chart scaling, mixed-language shaping, high-density tables and light-theme hardcoded colors. Capture baseline first; measure actual rendered roles, contrast, font requests, console errors and reflow. Cover all29 destinations at1366×768,1920×1080,2560×1440 in both themes, plus existing mobile/RTL/dialog/log/metric tests. Browser data is explicitly fixture evidence; it cannot certify production data or identity.

Run frontend type/test/build, existing CSS/font integrity and production packaging gates, browser regressions and meaningful formatting tests. Record skipped/failed attempts, source identities, before/after artifacts and accessibility limits in the report and existing registries. Preserve concurrent backend/recovery and documentation work.
