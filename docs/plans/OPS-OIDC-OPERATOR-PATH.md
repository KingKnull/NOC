# OPS Phase 1 — OIDC operator path and paging-evidence browser

16 November 2026. Slice of OPS-BACKLOG-001 / [ROADMAP-OPS-BACKLOG](ROADMAP-OPS-BACKLOG.md).
Does not rebuild the PILOT_VALIDATED nine-stage monitoring loop. Does not touch
concurrent Sentinel/PITR dirty files. No production identity change.

## Acceptance

1. Exercise installed OIDC/session current-authority against operator workflow
   surfaces used for acknowledgement, incident coordination and closure, reusing
   IDENTITY-004 lab patterns and/or `scripts/qualify-pilot-components.py
   --suite operations` plus related live PGX browser tests.
2. Run native Chrome paging-evidence component smoke
   (`scripts/smoke-paging-evidence.mjs`); retain JSON/DOM/log artifacts.
3. Identify missing URL history/reload and concurrent-edit/request-race coverage
   for queue views; implement the smallest failing tests first.
4. When a timed browser operator path runs, record ack→page-verify→incident→close
   task times without claiming UX readiness.
5. Update OPS-BACKLOG-001 fields with exact commands, skips, failures and
   limitations. Independent recipient delivery and named estate remain open.

## Explicit non-goals

- GOV-001 / full G1 exit
- AD/LDAP, MFA, production Keycloak
- NetBox/topology/SLO greenfield modules
- Editing in-flight Sentinel fair-delivery or physical PITR proof sources
