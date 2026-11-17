# Signed topology profile recovery implementation

17 November 2026; NET-TOPOLOGY-002, dependencies NET-TOPOLOGY-001 and
ROADMAP-PHYSICAL-009. Follow [ADR-037](../decisions/TOPOLOGY_PROFILE_RECOVERY.md).

1. Implement payload schema2, legacy-byte compatibility, bounded complete census,
   full profile/history/hash validation, signed capture and actual target inspection.
2. Implement additive032 checkpoint-bound owner-only profile import in the existing
   evidence transaction. Preserve normal governance, original connector content,
   credentials/quarantine, and exact receipt/audit/rollback/retry boundaries.
3. Integrate deterministic planning and current metadata/review validation. Add
   exact physical original connector transformations and baseline count verification.
4. Execute meaningful format, API, SQL isolation/negative/concurrency/replay,
   original-row and physical recovery checks on frozen current inputs. Run existing
   application regressions where affected. Retain failed attempts and exact skips.
5. Reconcile task/status/build/handoff/master crosswalk with executed evidence and
   next work. Full native topology, production recovery and remaining roadmap stay open.

Owners and detailed acceptance are in ADR-037. No production execution, destructive
downgrade, new store/dependency, AI feature or runtime recovery release is in scope.
