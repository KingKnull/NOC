# Native LLDP/CDP acquisition implementation

17 November 2026; NET-TOPOLOGY-003 under ADR-038. Continue the existing authorized
roadmap after NET-TOPOLOGY-002. Preserve all pre-existing dirty source and evidence;
do not rerun the completed physical/recovery labs without a justified change.

1. Implement bounded strict Ethernet LLDP/CDP decoding and Linux passive capture
   in `backend/internal/neighborcapture`, with explicit local identity bindings,
   original frame hashes/receipt clocks, incomplete coverage and finite resources.
2. Implement `backend/internal/neighbordelivery` and `backend/cmd/noc-neighbor-capture`:
   protected configuration, exclusive durable bounded original/receipt spool,
   finite capture/drain/run, exact HTTPS retries and strict bound receipts. Reuse
   current file/publication helpers and the existing neighbors ingestion route.
3. Integrate console retained originals with exact per-row identity/TTL/age,
   selected/corroborating ordinal context and honest passive intake instructions.
   Preserve existing React components and authority/response fences.
4. Add build packaging and operator instructions; no automatically enabled service
   or network capability. Document every config field, credential/trust preparation,
   invocation, quota/error/retry, protection, backup and preserved rollback boundary.
5. Execute meaningful capture/parser races, real synthetic Ethernet in a dedicated
   user/network namespace, actual HTTPS failure/restart/receipt isolation and API
   admission/revocation, frontend type/unit/build/browser checks and related full
   backend regressions/vet. Record skips/blockers without claiming device coverage.

Acceptance: exact approved definition hash interoperability; selected protocol and
local identity restrictions; bounded malformed/VLAN/LLC/TLV/checksum/subtype handling;
TTL zero and local elapsed-age semantics; no outgoing effects; cancellation and
resource exhaustion; raw original and normalized batch bindings; exclusive/private
durable publication and restart; strict receipt identity/count/hash; byte-identical
retry on ambiguity; TLS/redirect/credential/unsafe file denials; retained acknowledged
originals; current source/profile/credential and site revocation; actual UI original
row context, loading/errors and keyboard access. Preserve source-history/census
semantics and current schema032.

Owners: backend agent capture; database agent schema-neutral delivery/CLI; frontend
agent original/detail/intake; principal decision/packaging/integration/evidence and
roadmap records. No production device operation, credential change or deployment.

Implementation: IMPLEMENTED. Verification: PASSED for the declared local
component/isolated synthetic Ethernet/durable HTTPS/PostgreSQL/browser scope;
[executed integration evidence](../reports/TOPOLOGY-NATIVE-INTEGRATION.md).
Qualification: UNQUALIFIED. Blocker: NONE for local implementation; actual approved
devices and accountable estate acceptance are unavailable. Evidence and exact next
action are recorded in `task.md`, `docs/reports/TOPOLOGY-NATIVE-INTEGRATION.md`
and `planning/CODEX_HANDOFF.md`. No full requirement or release gate is closed.
