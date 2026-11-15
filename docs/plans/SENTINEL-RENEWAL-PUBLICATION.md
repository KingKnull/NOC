# Certificate renewal publication recovery

Part of [SEN-STORAGE-007](SENTINEL-INTERRUPTED-PUBLICATION.md). Implementation
IMPLEMENTED; scoped verification PASSED; qualification UNQUALIFIED; blocker NONE.

Initial renewal intent, issuance replacement and activated identity replacement
still use named staging. Central activation and local identity publication are
separate commits. Finish this entire renewal transition before configuration
publication: unnamed initial intent; authenticated complete issuance/activation
receipt replacements; exact activated-identity candidate recovery; all identity
entry points and explicit expired-issuance recovery; replay/cleanup and current
authorization compatibility.

Reuse the existing shared publication implementation, with a domain-separated key
derived from the retained next Ed25519 seed and an origin/workspace/agent/request/
previous-certificate/CSR binding. Never use a telemetry queue key. Preserve all
unknown legacy staging. Validate the exact current identity, retained immutable
intent, issuance and history before writes; record a matching activation response
durably before proposing a new local identity. Recovery validates every proposal
and its prior fence before promotion and cannot reset intent, roll back history,
invent issuance/activation, or discard unsafe candidates. Normal Renew rechecks
central activation even if a local receipt exists; revocation remains server-owned.

An optional activation receipt extends pending-renewal format1; older strict
readers refuse it and new unfinished candidate names. Record downgrade/recovery
restrictions in ADR-027's supporting design. Finished identity, telemetry and API
formats stay unchanged; no new store, endpoint, dependency or migration.

Acceptance: pending issuance/receipt/manifest boundary deaths, duplicate and stale
candidates, malformed/foreign/unsafe states, immutable request/key/history fences,
restart after old-certificate expiry, failed recovery writes under actual byte/
inode ENOSPC, stable subsequent restart, and actual API enrollment/renewal/revocation
compatibility. Retain frozen source, clean required exits, explicit skipped paths,
owned cleanup and evidence hashes. Component overlays do not qualify arbitrary
installed/native syscall interruption or production/filesystem estate.


[Final report](../reports/SENTINEL-RENEWAL-PUBLICATION.md) pins51 controlled crash
cases,14 actual kernel cases,479 library/CLI and five API/domain race passes,
vet/builds and three evidence-validator checks. Installed/production qualification
and the full parent task remain open.
