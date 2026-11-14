# Native dpkg software inventory collector

14 November 2026. Implementation: **IMPLEMENTED** for the bounded local collector and optional configuration/storage glue. Verification: **PASSED** for the scoped race/configuration checks, actual-host comparison, static analysis and documentation checks below. Qualification: **UNQUALIFIED** for the enrolled inventory workflow and Linux release. This collector alone grants no receipt, asset ownership, publication, package operation or vulnerability finding.

The [typed inventory decision](../decisions/SENTINEL_TYPED_SOFTWARE_INVENTORY.md) governs central integration. The [remaining-family plan](../plans/SENTINEL-NEXT-FAMILIES.md) retains the broader scope. Root owns typed transport/queue/daemon/central admission and reviewed publication; this delegated slice adds the collector, its tests, optional `software_inventory`/local `records_queue` configuration and the export-clear line in `ManagedYAML`.

## API and approved scope

Source: [software_inventory.go](../../backend/internal/sentinel/software_inventory.go). Public APIs:

```go
DefaultSoftwareInventoryConfig() SoftwareInventoryConfig
(SoftwareInventoryConfig).Validate() error
CollectSoftwareInventory(context.Context, SoftwareInventoryConfig) (sentinelrecords.SoftwareSnapshot, error)
```

The config contains `Enabled`, `Manager`, `Interval`, `Timeout`, `MaxSourceBytes` and `MaxPackages`. It defaults to disabled, manager `dpkg`, interval `1h`, timeout `10s`, source budget `67108864` bytes and `8192` packages. Only dpkg is supported. Source budget is 4096 bytes through 64 MiB; package bound is 1 through 16384; interval is 1 second through 1 hour, timeout at least 100 ms and no greater than interval.

```yaml
software_inventory:
  enabled: true
  manager: dpkg
  interval: 1h
  timeout: 10s
  max_source_bytes: 67108864
  max_packages: 8192
```

The production collector reads only `/var/lib/dpkg/status`. Paths, commands, package repositories, install scripts and credentials are not configurable. No shell or package-manager process is invoked by collection. An unexported instance-local path/after-read helper supports deterministic filesystem tests; there is no mutable shared test hook or runtime path override.

Optional absent collectors preserve the frozen schema1 managed hash `c90566f824537094364de25cd177a9bec8d613045d2b0806ef43d160e4e31fda`. Present defaults normalize consistently. Strict YAML rejects unknown/duplicate fields, coercion, unsupported manager, malformed duration and out-of-range budgets.

`records_queue` is independently provisioned endpoint storage, like the existing sample/log queues. When present, it requires local control-plane/sample-queue configuration, a safe absolute directory separate from identity/sample/log directories, 8 MiB–16 GiB byte limit, 1–100000 events and 1 MiB–1 TiB reserve. Its paths/limits are excluded from managed hashes, rejected by `ParseManagedConfig` and removed by `ManagedYAML`. Managed `software_inventory` can be valid without local queues; enrolled daemon activation separately requires provisioned records storage. No implicit storage directory is manufactured by the config parser.

## Source, parsing and coverage

All path components are opened without following symlinks. The final source uses no-follow/nonblocking read-only access and must be a regular file without group/other write permissions. Directories, FIFOs, symlinks, unsafe modes, missing/empty sources and permission failures produce unavailable coverage. Reads and generation hashing check cancellation in bounded chunks. Parsing limits individual lines to 1 MiB as well as the total source/package budgets.

Before/after descriptor metadata includes device, inode, size, owner/group, mode, modification time and change time. Fresh no-follow resolution of the path before and after parsing detects atomic replacement or changed parent resolution; checking only the original descriptor would miss dpkg's replacement. Changed source returns partial coverage with no package claims. Source generation is SHA256 over the domain-separated source identity/timestamps and exact source bytes, not a monotonic package revision.

The deb822 parser permits continuations in ignored fields. Package, Status, Architecture and Version cannot fold, repeat or repeat under different case. Installed entries require valid bounded identities/versions. Versions remain exact strings, including epoch, release and architecture-specific identity; no float conversion or version ordering is performed. Duplicate installed manager/name/architecture identities are rejected.

Only exact `Status: install ok installed` records are included with typed status `installed`. Held, removed/config-files, unpacked, broken and other statuses are excluded by this declared first-profile contract, including `hold ok installed`; this is not all installed-state/patch coverage. Package descriptions, conffile paths/hashes and other ignored fields are not emitted. Complete results sort by package name and architecture.

dpkg's blank-line-terminated paragraphs are required for complete coverage; an unfinished paragraph/line returns partial `source_truncated`. Invalid source returns partial `malformed_source`; no parsed package or empty result is promoted to full coverage. A syntactically valid, stable file truncated exactly at a complete paragraph boundary cannot be distinguished from a smaller valid database by this read-only observation. A compromised administrator can also forge source metadata; generation hashes do not prove host truth.

Errors carry a bounded reason and a useful partial/unavailable snapshot with nonnil `Packages`, alongside a nonnil error. Disabled collection returns unavailable `disabled` with nil error. A consumer must preserve/report that state instead of discarding the snapshot solely because an error was returned. Only complete accepted and independently reviewed same-scope snapshots may support absence comparison in the central workflow.

Single typed snapshots are bounded by the 4 MiB record contract with 4 KiB reserved for envelope/metadata. Package/encoded-byte limits return partial `package_limit`/`snapshot_byte_limit` with a bounded observed subset, never inferred absence. Batching broad estates remains unimplemented. No source file is changed or checkpoint advanced by this collector.

This is an observation across a collection interval, not a database lock or atomic transaction with dpkg. Changes after the final identity check are outside that observation. Linux regular-file I/O can block in the kernel despite nonblocking flags; context cannot forcibly interrupt such a read. Remote/FUSE storage and hostile host administrators are not qualified by these tests.

## Executed verification

Environment: Go **1.26.10**, Linux, effective UID1000; workspace Go cache/tmp; `GOPROXY=off`, `GOMAXPROCS=2`, `-p=2`. Tests used disposable private files and the actual read-only host database. No production deployment, package change, credential operation or live firewall change occurred.

From `backend/`, using the supported Go toolchain with `TMPDIR`, `GOTMPDIR` and `GOCACHE` under the repository's `.local/atlas-build/`:

```bash
ATLAS_SOFTWARE_HOST_COMPARE=1 go test -race -p=2 -json ./internal/sentinel -run '^TestSoftwareInventory|^TestStrictYAMLConfiguration|^TestOptionalCollectors|^TestExampleConfigLoads|^TestLoadConfigRejectsUnsafeFiles' -count=1 -timeout=2m
go vet -p=2 ./internal/sentinel
```

| Check | Actual outcome |
| --- | --- |
| Final collector/configuration race suite | Exit0; 16 top-level tests, 108 passed test/subtest events, zero failures/skips; package elapsed 2.626s |
| Source and parser failures | Exact multiarch/epoch versions; critical duplicates/folds; missing fields; malformed/unterminated/overlong records; denied/missing/empty/unsafe source; package/typed byte limits all passed |
| Filesystem and scheduling negatives | Same-size change with restored mtime, atomic file replacement, deleted source, mode/parent replacement, symlink/FIFO refusal, cancellation/deadline and independent concurrent collectors all passed |
| Configuration/storage boundaries | Legacy hash, default/reordered normalization, managed export, local records queue hash exclusion, type/range/path-overlap rejection and managed local-setting refusal passed |
| Actual host comparison | 2039 exact `install ok installed` identities/versions matched fixed `/usr/bin/dpkg-query -W` read-only output; no source-generation change across comparison; typed payload validation passed |
| Static analysis | `go vet -p=2 ./internal/sentinel`: exit0 |
| Documentation/diff | Local links, policy, source-hash and whitespace review passed; no application-wide qualification claimed |

Actual host source was 2,015,558 bytes, mode0644. Comparison generation: `8b428a33694b1a1799dd1aa0ad239f3645dc59caa65068086e5aa569ca0fa3b4`. The query was an independent test comparison only, never a production collection dependency. The opt-in host test was enabled and executed; it was not skipped.

Raw local transcripts: `.local/atlas-build/software-inventory-collector-tests.jsonl` (prior collector/permission scope) and `.local/atlas-build/software-inventory-collector-queue-tests.jsonl` (final storage-glue scope). These workspace diagnostics are not signed release artifacts or installed central evidence.

| Source identity at final checks | SHA256 |
| --- | --- |
| `backend/internal/sentinel/software_inventory.go` | `55e6f55d4ea7696d7e4ab851985c5760d7dde8595167cf15d53b1ce8e1779a8a` |
| `backend/internal/sentinel/software_inventory_test.go` | `96ea6c8a09ed46e12f09d86b4009c99010528cfa8d743caab1a6ac2a42258dc7` |
| `backend/internal/sentinel/config.go` | `d36f8d7595f1c5fcacb8405bf6d5af103596915b560f4064cbbf5d7376c7e2d6` |
| Input `backend/internal/sentinelrecords/records.go` | `d5145cbc4bbed1540edda9de05552ff8a8cd0ae8b8a268fbe156bbbbdf7200d7` |

`daemon.go` was concurrently integrated by root; this slice adds only `cfg.RecordsQueue = nil` to managed export and does not identify its entire lifecycle source as collector-owned verification.

Next integration: retain actual enrolled typed original/receipt/current-authority/restart evidence, independently reviewed complete-snapshot publication and scoped operator presentation. Multi-distro/package-manager support, held-package expansion, batched estate coverage, vulnerability/patch integrations, installed least-privilege packaging, full storage/host-loss/restore and fleet/resource qualification remain separate unfinished requirements. No migrations were added by this collector slice.
