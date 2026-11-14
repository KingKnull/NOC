# Local Sentinel API log enrollment

Scope: user-authorized local development setup, collecting AETHER ATLAS API logs
only. Keep existing PostgreSQL, VictoriaLogs, Telegraf, credentials and retained
work. No OS service installation, LAN listener, authentication-log collection,
production deployment or backend authorization bypass is part of this increment.

Prepare a dedicated development issuer/server certificate and native original
storage key in private `.local/sentinel-dev`; publish an exact loopback runtime
profile. The ordinary development launcher captures its API output in a private,
bounded append-only source file, starts native TLS and, after enrollment, owns
the Sentinel child alongside the API/store/console. Persist endpoint identity,
local transport trust, managed log input and separate encrypted queues.

Reuse the existing local host asset and development operator/reviewer identities
where eligible. Submit and approve an exact logs-only configuration through the
existing authenticated API. Separate test identities exercise separation of
duties; their use is not independent human production approval. Preserve tokens,
pending state and certificates on ambiguous failures instead of replacing them.

Acceptance: actual issuer-pinned TLS1.3 enrollment, applied configuration,
heartbeat and authenticated log receipt/index search; exact protected original
for a clearly labeled smoke marker; unchanged existing login/storage keys;
private bounded files; normal launcher restart resumes the same endpoint without
duplicate logs; shutdown closes all owned services. Capture commands, hashes,
actual outcomes and failed prerequisites in the existing task/build records.

Native source and release evidence remains bounded to this localhost setup;
host-loss, coordinated stores/keys recovery, signed packages and production
distribution/fleet/capacity qualification remain open. The API source file cap
preserves existing content and stops on exhaustion; it does not silently rotate
or delete originals. A later deployment needs reviewed archival/lifecycle policy.
