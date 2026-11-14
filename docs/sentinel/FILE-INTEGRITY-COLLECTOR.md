# Explicit-file integrity collector

15 November 2026. Implementation: **IMPLEMENTED** for the bounded local collector, typed payload and optional configuration/local-scope guard. Verification: **PASSED** for the final scoped race/configuration/payload/runtime tests, vet and documentation checks below. Qualification: **UNQUALIFIED** for the complete Linux release; this local record makes no installed-workflow qualification claim. This slice creates no migration, central route, baseline, incident, acquired file content or production action.

[ADR-020](../decisions/SENTINEL_FILE_INTEGRITY.md) and the [integration plan](../plans/SENTINEL-FILE-INTEGRITY.md) govern root's separate daemon/queue/API/database/baseline/console work. This collector reports observations only. A hash is neither a reviewed baseline nor complete forensic evidence or recovery proof.

## Interfaces and configuration

Source: [collector and scope guard](../../backend/internal/sentinel/file_integrity.go), [typed payload](../../backend/internal/sentinelrecords/file_integrity.go) and [configuration](../../backend/internal/sentinel/config.go).

```go
DefaultFileIntegrityConfig() FileIntegrityConfig
(FileIntegrityConfig).Validate() error
(FileIntegrityConfig).ScopeSHA256() string
ValidateFileIntegrityScope(managed, local Config) error
CollectFileIntegrity(context.Context, FileIntegrityConfig) (sentinelrecords.FileIntegritySnapshot, error)

sentinelrecords.ValidateFIMEntry(FIMEntry) error
sentinelrecords.ValidateFileIntegrity(FileIntegritySnapshot) error
sentinelrecords.CloneFileIntegrity(FileIntegritySnapshot) FileIntegritySnapshot
sentinelrecords.FileIntegrityGeneration(FileIntegritySnapshot) string
```

Defaults: disabled, `sha256`, interval `1h`, timeout `10s`, per-file budget 16 MiB, total budget 64 MiB and no selected files. The profile supports at most 256 explicit files; there is no recursive traversal, wildcard, script, command, watch or upload option.

```yaml
file_integrity:
  enabled: true
  hash_algorithm: sha256
  interval: 1h
  timeout: 10s
  max_file_bytes: 16777216
  max_total_bytes: 67108864
  files:
    - id: application-config
      path: /etc/example/application.conf
```

IDs match `^[a-z][a-z0-9_.-]{0,63}$`. Paths must be canonical absolute UTF-8 strings of at most 1024 bytes, without control characters; `/`, `/proc`, `/sys`, `/dev` and descendants of those system roots are rejected. Duplicate IDs/paths are rejected. Per-file budget is 1 byte–64 MiB and total budget 1 byte–256 MiB. Budgets are independent; an aggregate limit may be lower than the per-file maximum. Empty regular files still have a valid SHA256. Interval is 1 second–1 hour; timeout is at least 100 ms and no greater than interval.

Endpoint-owned authorization must additionally list the exact files:

```yaml
file_integrity_paths:
  - /etc/example/application.conf
```

This local list never grants permission to capture a directory's descendants. `ValidateFileIntegrityScope` requires validated local control-plane/sample/records storage and exact local path membership before enabled capture. It refuses overlap with identity, sample, log and typed-record storage, even if that file was listed locally. The list is JSON/hash excluded and rejected in managed configuration, including an explicitly empty list. Root's `ManagedYAML` clears it before export; root invokes the scope guard before daemon activation.

Absent `file_integrity` preserves legacy/software hashes. The policy digest normalizes file order by ID and covers IDs, paths, algorithm and byte budgets only. Interval, timeout and enabled state remain in the managed configuration hash, while excluded from this policy digest. Schedule changes therefore do not silently redefine the selected file baseline scope. Unsupported/unknown/duplicate YAML settings and scalar coercion are rejected.

## Safe reads and observation states

Collection opens the immediate parent through anchored no-follow directory descriptors. Missing or unsafe ancestors are **unreadable**, never confirmed file absence. It verifies the parent filesystem is one of the existing supported local filesystem types. Unsupported/remote/FUSE parent filesystems are disclosed as unreadable; they are not qualified by this profile.

The leaf is pinned with Linux `O_PATH|O_NOFOLLOW` before any content access. Symlinks, FIFOs, directories and device types are inspected without opening their content. A verified regular inode is reopened through this process's numeric `/proc/<pid>/fd` directory after verifying procfs magic; the only followed magic link names that still-live private descriptor. A leaf replacement cannot redirect this read to a device or another file. Procfs availability is an explicit Linux runtime prerequisite.

Before/after checks compare device, inode, type/mode, size, owner/group, link count, modification/change times on the descriptor and fresh anchored path. Parent descriptors and fresh parent resolution must also remain stable. Atime is excluded because a read may update it. Changing/replaced sources are **unstable**, with no retained hash or claimed stable file metadata. Successful hashing is bounded in 32 KiB chunks; actual bytes read, including failed attempts, count against the aggregate budget. No file content is retained in the payload.

| Entry state | Meaning and metadata |
| --- | --- |
| `present` | Stable regular file with SHA256 and all required parent/file metadata; no reason field |
| `missing` | The final leaf is absent on repeated anchored checks under a stable validated immediate parent; parent device/inode only |
| `unreadable` | Permission/source/ancestor/cancellation/budget failure; no hash or file metadata; parent identity only when it was validated stable |
| `unstable` | File or parent changed/reappeared during capture; no hash or stable file metadata |
| `unsupported` | Refused type or unrepresentable timestamp; no hash or stable file metadata |

All payload fields except optional reasons remain explicit strings. Parent/file device and inode identities retain canonical uint64 decimal strings. Size is bounded to signed int64; UID/GID to uint32. Mode is four octal digits; modification/change times are canonical UTC RFC3339Nano. A present empty file has size `"0"`, distinct from unknown empty metadata. Non-present entries intentionally clear all file metadata rather than suggesting the pre-failure values are stable.

A snapshot is **complete** only when every selected entry is present or validated missing. Mixed usable/failed observations are **partial**; no usable observations are **unavailable**. Arrays are nonnil and preserve every configured entry, including cancellation failures. Errors accompany useful failure coverage; consumers must not discard those observations merely because the returned error is nonnil. Disabled collection returns unavailable/disabled with an empty nonnil array and nil error.

Complete source generation hashes the sorted policy and observed metadata/digests. Validation recomputes it. It is neither a monotonic revision nor evidence that every intermediate change was observed. Incomplete snapshots leave it empty. Capture alone never updates a baseline, attributes an actor, infers a deletion from ancestor failure or sends a success notification.

The profile performs read-only operations; it does not change content, permissions or filesystem configuration. Kernel reads/open/stat calls can still block despite nonblocking flags, and Go context cannot forcibly interrupt a blocked kernel call. The source checks provide a bounded observation, not a filesystem-wide atomic snapshot or integrity proof against a host administrator. Recursive watches, event actor attribution, every intermediate transition, FUSE/fleet/resource guarantees and acquired contents remain outside this slice.

## Verification and continuity

Environment: Go1.26.10, Linux UID1000, workspace scratch/cache, `GOPROXY=off`, `GOMAXPROCS=2`, `-p=2`. Actual temporary files exercised content/mode changes, same-content inode replacement, stable-parent absence, reappearance, permission failures and safe source reads. Fixtures are isolated test data. No production file, credentials, firewall or deployment was changed.

From `backend/`, with the supported toolchain and workspace `TMPDIR`, `GOTMPDIR`, `GOCACHE`:

```bash
go test -race -p=2 -json ./internal/sentinel ./internal/sentinelrecords -run '^TestFileIntegrity|^TestTyped|^TestStrictYAMLConfiguration|^TestOptionalCollectors|^TestSoftwareInventoryStrictManagedConfig|^TestSoftwareInventoryRecordsQueue' -count=1 -timeout=2m
go vet -p=2 ./internal/sentinel ./internal/sentinelrecords
```

The first race run passed source/payload/scope checks and existing strict YAML/software boundaries, but failed `TestFileIntegrityConfigScopeHashAndCompatibility`: shared `ManagedYAML` had not yet excluded the new local list. That privacy failure was reported to the daemon owner and not relabeled passing. A subsequent broad run included the newly added shared-runtime fixture; its two health cases failed because the fixture used a 1 MiB queue below the 8 MiB provisioned-health minimum. Root corrected the export exclusion and runtime fixture rather than weakening either security/storage requirement.

Final checks: runner exit0; **22 top-level tests, 169 passing test/subtest events, zero failures/skips**. Package elapsed: sentinel 1.383s, sentinelrecords 1.021s. This includes actual temporary-file/metadata observations, shared runtime capture/unavailable health, strict configuration/local authority and the existing typed software canonical-byte compatibility test. Scoped vet exited0. Local link/policy/hash/whitespace checks passed. Earlier failed broad transcript remains `.local/atlas-build/file-integrity-collector-tests.jsonl`; final transcript is `.local/atlas-build/file-integrity-collector-tests-final.jsonl`. These workspace diagnostics are not signed release artifacts.

Covered negatives: noncanonical/system/relative/overlong paths, duplicate IDs/paths and 257-file/list limits; local exact permission and private-store exclusion; byte limits, missing ancestors, parent symlinks, final symlinks/FIFOs/directories, permission denial, same-size modification with restored mtime, inode/parent replacement, reappearance during absence, cancellation/timeout and independent concurrent capture. Payload tests retain integers above2^53 and full uint64 inode identity through JSON, reject UID/GID/size overflow, malformed modes/timestamps/digests and inconsistent coverage, and verify copying/sorting never mutates originals.

No migration or common record/outbox/daemon/route edit belongs to this collector slice. Root owns local-path export exclusion and all actual enrolled transport, immutable originals/receipts, independently reviewed baselines, current-authority/revocation, UI and SQL/recovery acceptance. Source-bound installed evidence for those integrations is required separately before qualification changes.

### Source identities

| Collector input at verification | SHA256 |
| --- | --- |
| `backend/internal/sentinel/file_integrity.go` | `6c8ff0dde956c1a96e47d113921a5d77c5b106cc7a42259cf488507a97a2ca05` |
| `backend/internal/sentinel/file_integrity_test.go` | `69c3391dafdc751a08a801449ca69e3fdd78f97109360b274a48a750f4420229` |
| `backend/internal/sentinel/file_integrity_config_test.go` | `542a7c0f02f215752d105acbeb229771fe3a213266c035bb6a25a3bdf72c0ff3` |
| `backend/internal/sentinelrecords/file_integrity.go` | `63366be4accbb536a149200af27c19460ebca7046217ed0b2e62ca9571c257ef` |
| `backend/internal/sentinelrecords/file_integrity_test.go` | `28341dff5f9a0b47aa47284f134419ec3ceee60186d68d893353f2da7d08f866` |
| `backend/internal/sentinel/config.go` | `b8711c3c78be8cc22809cd22e5bf7af0818b229cc626cc6d699d3c68bc5ebdbb` |
| Shared input `backend/internal/sentinelrecords/records.go` | `3a0a2db85ea30be831c87555665835c2fdee7ec0ee29ffa45446aaae2f0a8713` |
| Shared input `backend/internal/sentinel/daemon.go` | `59a257b552b7fa874308660a5128f4ede3fd94d7b6eb599c888884652c4a156a` |
| Shared input `backend/internal/sentinel/file_integrity_runtime.go` | `641495f124d9f29807f7f644a72443cea47f11c5d056f8089f64ce980dd8b01d` |
| Shared input `backend/internal/sentinel/records_fim_test.go` | `7c3ed76780e0b2e52268c2a5b87be15a8b30e73b544b4e2570cf35d5de8b3984` |

Next action: root completes source-bound actual enrolled original/receipt/baseline acceptance and archives final shared source manifests. The complete Linux release and full ENG-002 build remain active and unqualified.
