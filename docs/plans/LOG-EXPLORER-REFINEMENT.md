# UI-LOG-011 — Log explorer visual refinement

User-authorized scope, 20 November 2026: refine the existing React/Vite Log
Intelligence explorer, preserving its API, data, authorization, search, streaming,
export, filtering, pagination and evidence workflows. No backend/schema,
dependency, migration or deployment change.

Use the existing dark surfaces and teal for search, active tabs and toggles;
neutral technical data and controls; 24/16/13/12 typography; consistent 8px cards
and 24px section insets. Consolidate update controls, connection, clock and duty
in the shell status bar. Remove the repeated module tab and title slash. Keep
exact/unknown totals and incomplete outcomes explicit in one result summary;
retain applied interval/order metadata in a disclosure. Put cursor paging below
the table. Replace the zero-issue availability card with a truthful chip.

Clamp messages and distribution values to two lines without breaking paths;
retain complete text in accessible event details and independently expandable
field values. Make the histogram use its available width without SVG letterbox
space; retain pointer/keyboard interval selection and severity information.
Use subtle severity row tints, neutral hover and visible focus.

Acceptance: type/build and shared typography/font checks; log component checks;
production-build browser query/export/filter/authorization/evidence, histogram
interval, clipping/expansion, keyboard and desktop/mobile/light/dark/200% density
regressions. Retain screenshots and actual results under
`artifacts/verification/log-explorer-20261120/`. These fixtures establish frontend
behavior only; representative installed-data operator acceptance remains open.

Shared App/typography files had unrelated user changes at session start; preserve
them and recheck current contents before edits. Significant remaining limitations
and executed verification belong in task.md and docs/BUILD_STATUS.md.
