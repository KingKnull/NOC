# Aether agent Stage4 delivery implementation

2 December2026; AGENT-FORK-001/ADR-056. Full seven-stage mandate remains active.

Implement the existing authenticated metric protocol using an additive native
output, existing Telegraf JSON/TLS/secrets/WAL, and no new collector/storage/PKI.
Exact204 acknowledgement, verified HTTPS, no redirects/environment proxies,
bounded requests/responses/timeouts, safe diagnostic categories, backoff/jitter
and measured acknowledgement/latency are mandatory. Refused/ambiguous samples
stay in native buffering; never translate rejection into success.

Existing backend default export and authorization/approval/hash/site/credential/
capacity/operational-commit fences must remain. An explicit native export option
adds no mutation/activation authority. Bound gzip wire and inflated bytes, reject
corrupt/trailing/multi-member input and keep actual-wire admission accounting.
No schema migration. Existing unsafe/wrong runtime/profile combinations fail.

Acceptance: unit TLS/URL/token/format/bounds/error/backoff/secret tests; receiver
compression and exact current authority regressions; native Telegraf WAL replay
across backend outage and process restart; actual compiled binary using current
NOC handlers. Tests use owned local endpoints/stores and labelled fixture data,
never intrusive discovery or shared production changes. Record failures/skips,
source/binary identities and all changed files. Run race/vet and original
collector compatibility regressions. Full real PG/VM persistence, quota/full
disk/retention/priority/pressure fences and fleet qualification remain mandatory
open work until their own evidence exists; component fixtures cannot close them.

Switching plugin/configuration/credentials may change upstream output WAL IDs.
Keep old queued originals and require drain or reviewed migration before a live
switch. Automatic config/identity/upgrade control belongs to Stage6. The full
parent plan remains the authority for all fourteen production-candidate gates.
