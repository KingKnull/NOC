# Operator exploration refinements

User-authorized scope: all four refinements assessed in the Elastic reference review, including the additional Discover screenshot at23:32. Implementation starts14 November2026.

Design: existing React19/Vite graphite console, restrained teal for measured volume, neutral metric intensity, compact investigation controls and a field rail. Desktop rail collapses at narrow widths; every chart has a table/keyboard alternative. No AI controls.

1. Logs: expose normalized and page-observed structured fields, selectable columns and explicitly page-scoped value statistics. Bind exact stored-event analytics to the executed query/time/as-of. Show bucket duration and select a bucket or drag a range, with keyboard buttons. Preserve original/evidence access and query pagination.
2. Alerts: bounded, scoped rule health across log rules and numeric policies; configuration, execution errors, missing/stale evaluation are separate facts. Add rule/group queue filters using persisted identities, alongside existing filters.
3. Infrastructure: bounded paged collector-backed metric grid/table. Reuse strict telemetry query/readback verification. Select explicit total CPU idle (display busy=100-idle) or memory used percent; never average cores/devices. Show unsupported/ambiguous/missing/stale states, units and clocks. Metric intensity conveys value only.
4. Incidents: persist incident presets within existing versioned runbook records; draft, independent review and retirement actions, with immutable approved contents. Template application requires current version, site, reviewer authority and review expiry, and creates an ordinary incident with retained provenance. Add ownership, state and priority filters in SQL/memory paging, cursor binding, URL and saved-view contracts.

Security/failure: reuse authenticated workspace/site and role checks, transaction/audit/change boundaries and abort/stale-response fences. Bound scans, query concurrency, fields and returned values. Never store log bodies in browser preferences. No new store, collector or schema migration; new contracts documented under ADR018. Existing unrelated Sentinel changes remain intact.

Acceptance: meaningful backend API/domain/paging tests including cross-site, stale-version and self-review negatives; frontend behavior/typing/build; hydrated browser desktop/narrow-width checks. Installed checks use documented disposable localhost services only. Distinguish component evidence from pilot/production acceptance. Preserve pending human SEC503 worksheet.

Implementation is complete for these four bounded slices. The [verification report](../reports/OPERATOR-EXPLORATION-REFINEMENTS.md) and OPS-UI-001 in [task.md](../../task.md) retain source identities, executed results and limits. Next action: complete the independently reviewed SEC503 operator worksheet; native/fleet metric support, closure cohorts and general index rebuild keep their separate backlog scope.
