# Initial enrollment publication and retained intent

Part of [SEN-STORAGE-007](SENTINEL-INTERRUPTED-PUBLICATION.md). Implementation
IMPLEMENTED; scoped verification PASSED; qualification UNQUALIFIED; blocker NONE.

Inspection finds initial `pending.json` and `identity.json` use named staging;
enrollment ignores unknown files before generating a new key, and persisted
pending CSR/key correspondence is not checked before the server consumes a token.
A completed initial identity can retain its pending intent after a process death.
Renewal replacements and applied configuration use separate authority and remain
outside this increment.

Reuse anonymous exclusive publication for initial intent/identity, keeping their
finished format and existing HTTPS enrollment API. No telemetry key grants
identity authority. Inspect the private locked directory before generation or
network activity. Preserve unknown/legacy staging and contradictory files.
Validate the exact token hash/origin/workspace/hostname and signed CSR against
the persisted Ed25519 key before sending a retry. Before exposing a loaded initial
identity, reconcile only a matching retained initial pending intent; a renewed
identity, additional applied/renewal state or a different key must fail preserved.
Sync exact validated initial files before removing only that matching pending
intent. Never replace an existing identity or recover by generating a new key
after a durable intent exists.

Acceptance: negative malformed/foreign/key-mismatched/unsafe/unknown state tests
must preserve files and perform no enrollment request; ordinary lost reply retries
keep exact CSR/key; controlled initial writer deaths retain/replay the same issued
identity and stable second restart. Use frozen test-only syscall overlays, owned
reaped children, actual kernel byte/inode failures, relevant race/vet/build checks
and existing platform enrollment/renewal/configuration compatibility checks.
Distinguish component TLS fixtures from installed database/store qualification.
No new endpoint, dependency, database migration or production operation.


[Final evidence](../reports/SENTINEL-ENROLLMENT-PUBLICATION.md) records17 controlled
SIGKILL cases, six actual kernel pressure cases,447 library/CLI and five API/domain
races, scoped vet/builds and9 parser checks. The full parent task remains partial;
no new installed database/store or production qualification.
