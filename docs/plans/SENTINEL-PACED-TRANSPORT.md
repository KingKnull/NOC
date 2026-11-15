# SEN-TRANSPORT-001 — paced uploads with bounded network time

15 November 2026. Continue the Linux reliability objective alongside the existing
[metric replay plan](SENTINEL-METRIC-REPLAY.md). Scope: the existing native HTTPS
client, without changing admission, immutable originals, identity or receipts.

The configured request timeout currently includes intentional local byte pacing.
A valid payload larger than rate × timeout can therefore fail every retry.

Acceptance:

1. A restarted encrypted spool sends an unchanged multi-second payload at the
   minimum valid 1024 B/s rate with a one-second network budget. Only the matching
   durable receipt permits local removal.
2. Deliberate pacing waits consume a finite, size/rate-derived wall-clock budget,
   but do not consume the configured network budget. Socket acquisition, dialing,
   TLS, writes, response headers and response reads remain bounded. Caller
   cancellation and certificate expiry terminate requests. Early responses cannot
   leave a response reader with its network timer paused.
3. Keep one telemetry request and one control request eligible concurrently on
   the same bounded transport. Logs, metrics and typed records share the telemetry
   slot; busy/cancelled requests remain unconfirmed and preserve their originals.
   Heartbeat and configuration must progress during a slow upload.
4. Keep the existing global chunk/rate limit, CA/hostname verification, TLS 1.3,
   redirect/header restrictions and strict matching receipt checks.
5. Retain a baseline reproduction, actual socket/mTLS component regressions,
   races, relevant library regressions, vet/build and source-bound evidence.
   No short component exercise qualifies fleet/long-outage resources, installed
   stores, a standalone API/proxy or production.

Implementation: `IMPLEMENTED`. Verification: `PASSED` — named component races and
bounded installed pressure/restart regression in [the report](../reports/SENTINEL-PACED-TRANSPORT.md).
Qualification: `UNQUALIFIED` for sustained low-rate native/store replay; the
existing-bandwidth pressure regression is separately `PILOT_VALIDATED`. Blocker:
`NONE`. Next: actual low-rate native/store replay with concurrent collection,
control traffic and measured service/arrival/resource bounds.

No database migration, API endpoint/envelope, new storage or transport service is
required. This is a timeout correction within the existing transport. It does not
establish fair service between log/typed/metric families or spare queue capacity.
