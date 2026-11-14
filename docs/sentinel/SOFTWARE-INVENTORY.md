# Native software inventory

15 November 2026. The enrolled Linux daemon collects bounded read-only dpkg
metadata, retains encrypted typed originals and receives exact committed receipts.
An independent operator can inspect and publish a complete snapshot in the existing
Sentinel console. [ADR-017](../decisions/SENTINEL_TYPED_SOFTWARE_INVENTORY.md),
[the collector contract](SOFTWARE-INVENTORY-COLLECTOR.md) and
[the integration report](../reports/SENTINEL-SOFTWARE-INVENTORY.md) define scope.
The complete native release and platform remain unqualified.

## Provisioning and operation

Enable the managed collector explicitly:

```yaml
software_inventory:
  enabled: true
  manager: dpkg
  interval: 1h
  timeout: 10s
  max_source_bytes: 67108864
  max_packages: 8192
```

Alongside the existing local `control_plane` and sample `queue`, provision a
separate private directory for typed records in the endpoint's local YAML:

```yaml
records_queue:
  directory: /var/lib/aether-sentinel/records
  max_bytes: 16777216
  max_events: 64
  reserve_bytes: 1048576
```

The directory must be separate from identity/sample/log storage. These example
budgets require commissioning against actual payload size and offline duration;
they are not fleet capacity guarantees. Local queue settings are excluded from
managed hashes and refused in centrally delivered configuration. A software-enabled
configuration cannot be applied without locally provisioned typed storage.
Use the enrolled `run --config /path/to/sentinel.yaml` command; local numeric
`collect-once` and `observe` commands do not emit typed inventory.

Collection opens only `/var/lib/dpkg/status`; it runs no shell, installs no
packages and contacts no repository. Exact `install ok installed` package records
retain manager/name/architecture/version identity, including epochs and releases.
Held, unpacked and config-files records are outside this first profile. Partial,
changing, truncated, unsafe or unreadable sources preserve explicit coverage
states; they never become an empty complete inventory by inference.

## Originals, receipts and review

`aether/sentinel-record/v1` uses category `software_inventory` and stream `events`.
Typed records share the enrolled sample producer but maintain a separate persistent
sequence. One canonical record is at most 4 MiB and 16,384 unique packages.
The original binds event/agent/producer/sequence, capture certificate, approved
configuration and observation clock. Versions remain strings.

The endpoint queue retains encrypted bytes until every receipt identity/hash field
matches. Restart and same-agent certificate rebinding preserve existing ciphertext.
Typed transport failures back off independently from one second to one minute,
with jitter; healthy numeric delivery continues. Corrupt/ambiguous local state
fails closed. Queue-full and source coverage are reported in software health;
heartbeat contact does not prove complete collection or delivery.

The server checks actual current mTLS and workspace/site/asset/source authority,
historical capture eligibility and retained approved configuration. Current software
scope must still be enabled and match capture scope. Original fsync precedes the
transaction committing receipt, snapshot metadata and audit/cursor changes. A SQL
failure retains an unacknowledged original for exact retry. Accepted receipt means
durable capture, not publication. Disabling a collector or revoking an agent denies
new admission/replay while preserving existing originals.

Migration 029 adds forced-RLS `sentinel_records`, `sentinel_software_snapshots`
and `sentinel_software_publications`. Deferred constraints require a receipt's
snapshot and a newly reviewed snapshot's current pointer to commit together.
Runtime callers cannot rewrite receipt provenance or delete history. Retention is
bounded at 100,000 records per workspace and 4,096 per agent; exhaustion rejects
new admission without erasing the pending endpoint head. Reclamation/batching
remain unfinished.

The console exposes the latest 16 summaries and selected exact originals. A current
pointer may refer to an older retained summary. Publication requires a current
site-authorized lead/admin different from **both** the configuration proposer and
approver, an expected snapshot version and a reason. The configuration actors must
also remain eligible. Current scope and original integrity are checked again.
Matching actor/reason/version/current-pointer retries reconcile lost replies;
conflicting or superseded requests require refresh.

The first complete publication lists initial added observations with no previous
basis. Later complete snapshots compare exact package versions against the reviewed
same-scope basis. Partial/unavailable or changed-scope results expose no absence
comparison. Older snapshots cannot replace the current publication. Published
details retain their original comparison basis. Presence/absence is an endpoint
observation; publication does not change host packages, asset ownership, vulnerability
state, patch compliance or incident severity.

The [generated API contract](../../api/openapi.json) documents native `POST
/api/v1/sentinel/{ws}/agents/{id}/records` and operator software list/detail/publish
routes. All operator mutations require session authorization and CSRF. Hidden UI
controls grant no authority; backend permissions are decisive.

## Upgrade, recovery and limits

Migration 029 is additive and advances complete migration-ledger/recovery guards.
Prior schema 028 qualification remains historical. Back up PostgreSQL, central
protected originals and keys, endpoint identity/history, sample/typed/log queue
state and keys before production upgrade. Rollback requires a compatible binary
or verified recovery; database downgrade and dropping retained history are unsupported.
The schema 029 archive/restore test preserves typed database metadata with explicitly
unusable original references. It does not restore actual endpoint/original keys,
authenticated identity or VictoriaMetrics/VictoriaLogs.

The installed pilot uses a real native child process, actual host dpkg metadata,
mTLS and non-owner PostgreSQL17. Delta/partial/order changes are explicitly synthetic
test fixtures; no host packages were altered. Browser checks use intercepted offline
fixtures, separately from installed API evidence. Packaging/least privilege,
multi-distro managers, held-package expansion, broad-estate batching, long offline
fairness, ENOSPC/EDQUOT/inodes/power/host loss, fleet resource measurements, signed
updates, coordinated key/store recovery and production acceptance remain open.
