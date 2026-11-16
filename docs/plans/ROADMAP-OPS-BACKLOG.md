# Operator and release backlog campaign

Authorized 16 November 2026. User request: execute unfinished
[task.md](../../task.md) operator/integration and real-infrastructure checklists
(lines 592–629) as a sequenced campaign. Disposable local lab only; no
production deploy. Sentinel/concurrent recovery/PITR work is out of scope for
this plan's edits. AI product scope remains retired under ADR-011.

## Acceptance for this plan document

1. Map every open checkbox to catalogue/gate IDs and current code posture.
2. Keep G0→G1 qualification ahead of greenfield P1 modules.
3. Record the active first increment and exit fields in [task.md](../../task.md)
   as **OPS-BACKLOG-001**.
4. Do not invent device/IdP/gateway estate rows; mark unknowns unqualified.

## Gate order

G0 pilot matrix → G1 qualify existing ops loop (OIDC/browser/paging UI) →
G2 RLS/restore/a11y depth → G3 B-31… integrations → G4 HA/PITR/offline/load →
G5 selected connectors → G6 remediation/Arabic differentials.

## Operator and integration map (task 592–612)

| Backlog item | Catalogue / F | Gate | Code posture |
| --- | --- | --- | --- |
| B-31 topology/redundancy impact | F-024; NET-008/009 missing; INT-008 partial | G3 / G1 if pilot needs | Manual impact only; no path-impact engine |
| B-32 NetBox/IPAM sync | F-025; NET-016/021 missing | G3 | No adapter |
| B-33 device config backup/diff/restore | F-026; CFG-* missing | G3 | No device-config path |
| B-34 log/trace/flow (+ later gNMI) | F-027; TEL-009–017 stale missing | G3 | Logs substantial; flows partial; no tracing/gNMI |
| B-35/B-27 SLI/SLO/error budget | F-028/F-042; INT-009–012, REP-003 missing | G3 | Metrics foundation only |
| B-36 local ITSM sync | F-023; INTEG-006 missing; OPS-007 absent | G5 | No ITSM adapter |
| B-37 privileged diagnostics sessions | F-043; AUT-001–007, SEC-008 missing | G6 | No device gateway |
| B-38 approved remediation | F-029; AUT-008/009 missing; AUT-012 retired | G6 | None |
| Investigation cockpit gaps | PAG-005–012/020; UI investigation; GOV-001 | G1 | Paging evidence implemented; browser/recipient qual open |
| URL/workflow continuity | UI-002/012–014; QUEUE_VIEWS | G1 | Personal views exist; history/reload/race tests open |
| Saved dashboards/wallboard | UI-008/009/010 | G3 | Partial wallboard; custom widgets missing |
| Mobile/on-call poor-link | UI mobile | G5 | Unqualified |
| Teams/Slack/Telegram | notification adapters | G5 | Missing |
| Stakeholder directories/status page | B-14 remainder | G5 | Missing |
| Outbound webhooks/service accounts | integration SA | G5 | Local APIs exist; general webhooks open |
| Arabic/RTL | G6 localization | G6 | Missing |
| Training/simulation lifecycle | training | G5 | Synthetic only |
| Carrier tickets/recurrence analytics | OPS | G5 | Missing |
| Capacity/forecast/retention enforcement | TEL/DEP retention | G4 | Partial admission; full enforcement open |

## Real infrastructure map (task 614–629)

| Backlog item | IDs | Gate | Notes |
| --- | --- | --- | --- |
| Complete installed stack start/verify | DEP / GOV-001 | G0–G2 | `make verify` ≠ commissioned install |
| Live PostgreSQL/pgx/RLS/pooling/isolation | SEC-001–005 | G2 | Component labs exist; full concurrent suite open |
| Real OIDC/AD/LDAP/revocation/emergency | IDENTITY | G2 | Keycloak lab PILOT_VALIDATED; AD/LDAP open |
| Telegraf→NOC→VM real targets | TEL / B-40 | G1 | Controlled loop passed; named devices open |
| Collector outage/disk/power/credential | TEL-003–007/020 | G1–G2 | Runners exist; estate drills open |
| Real paging + watchdog failure domains | PAG / B-12/B-17 | G1–G2 | Fixture callbacks ≠ recipient proof |
| Browser smoke/a11y/large queue | UI | G2 | Partial console checks |
| Signed offline install/SBOM/rollback | DEP offline | G4 | Sentinel packaging advances; platform offline open |
| Backup/PITR/independent recovery release | DEP-012 | G4 | Bounded PITR/multistore pilots; production open |
| HA failover/fencing measured RPO/RTO | DEP HA | G4 | Open |
| Load 10k devices / 100 operators | DEP-019 | G4 | Unproven |
| Security review / trust-boundary abuse | SEC | G4 | Open |
| Named owners/matrix/sign-off | GOV / pilot matrix | G0 | Sanad designated; estate models unsupplied |
| F-001–F-045 / AC-01–AC-44 full evidence | requirements | G0–G6 | Track; no full milestone claim |

## Active first increment (Phase 1)

1. Refresh disposable-lab rows in [PILOT_SUPPORT_MATRIX.md](../PILOT_SUPPORT_MATRIX.md).
2. Qualify installed OIDC/session on the operator path (extend IDENTITY-004 /
   operations suite); fix related defects only.
3. Run paging-evidence browser smoke (`scripts/smoke-paging-evidence.mjs`).
4. Add URL history/reload and concurrent-edit/request-race tests where missing.
5. Record operator task-time measurements when the browser path runs.
6. Re-run the 9-stage monitoring loop only as regression if contracts change.

Exit: scoped PASSED / disposable PILOT_VALIDATED; GOV-001 and production remain
UNQUALIFIED until named devices and independent recipient delivery exist.

## Out of scope for this plan's concurrent tree

Do not modify in-flight Sentinel fair-delivery, physical PITR proof, or other
unrelated dirty/untracked recovery files owned by parallel work. Record
cross-dependencies only.
