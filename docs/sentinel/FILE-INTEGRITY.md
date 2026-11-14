# Operating explicit-file integrity

This optional enrolled collector reads hashes and metadata for selected files.
File contents are not uploaded or stored centrally. The collector never changes
files or automatically approves a baseline. The [integration report](../reports/SENTINEL-FILE-INTEGRITY.md) records
the bounded installed pilot and remaining release gates.

Use the existing [enrollment and transport setup](TRANSPORT.md). Provision a
private `records_queue` independently from samples/logs. Add exact file paths to
the endpoint-owned `file_integrity_paths` list. Approve the same IDs/paths and
budgets through managed configuration with an independent configuration reviewer.
The following is a configuration example, not an observed host or deployment:

```yaml
file_integrity:
  enabled: true
  hash_algorithm: sha256
  interval: 1h
  timeout: 10s
  max_file_bytes: 16777216
  max_total_bytes: 67108864
  files:
    - {id: atlas-config, path: /etc/aether/atlas.conf}
```

Local configuration additionally contains `file_integrity_paths:
[/etc/aether/atlas.conf]` and the existing private records queue settings.
Managed proposals/export exclude local storage, trust and path authority.
`check-config` validates configuration syntax/bounds; enrolled `run` validates
the actual managed scope against local authority before applying it. Numeric
`collect-once` and `observe` do not produce FIM records.

Maximum scope is256 unique files, maximum64MiB per file/256MiB total. Defaults
are16MiB/64MiB. An allowlisted directory grants no descendant access. Identity
and sample/log/record queue storage are excluded even if listed. Symlinks,
special files, forbidden pseudo-filesystem paths and unsupported source filesystems
are refused. Linux procfs descriptor reopening is required; timeout checks cannot
forcibly interrupt a stuck kernel filesystem operation. See the
[collector contract](FILE-INTEGRITY-COLLECTOR.md).

In the existing Sentinel agent detail, inspect the
[file integrity panel](FILE-INTEGRITY-CONSOLE.md). Read exact hashes/metadata and
coverage before review. A current authorized lead/admin different from both
configuration actors can establish a complete newer baseline with a reason.
Initial review has no comparison basis. Subsequent normal captures retain the
baseline until another explicit review. Changed scope/parent identity and partial
or unavailable coverage display no inferred missing changes. Approved history
retains its prior basis; a matching lost-reply retry reconciles the exact review.
The [review contract](FILE-INTEGRITY-REVIEW.md) explains permissions and conflicts.

For an available nonempty comparison, a current engineer/lead/admin can explicitly
open an ordinary investigation incident with a summary, priority and reason. The
[incident contract](FILE-INTEGRITY-INCIDENTS.md) explains source references, exact
retry and current-authority checks. This separate decision does not advance the
baseline or acquire file contents.

Source errors preserve explicit failed file observations. Queue pressure retains
unacknowledged encrypted originals; integrity/publication ambiguity stops capture.
Investigate current health, timestamps and retained originals before recovery.
Both typed categories share a FIFO, so an inadmissible old head can block another
category. Do not erase or rewrite it. Disable/revoke denies new receipts/review
while keeping evidence readable under current operator scope.

Apply030 using existing backed-up migration procedures and a compatible receiver
before sending the new category. Preserve database, original journal and endpoint
keys/queues together. Older binaries reject FIM records; a database downgrade is
unsupported. SQL archive verification alone does not restore actual file originals,
endpoint authority, external stores or customer data. No production recovery,
recursive-watch coverage, attributed actor or automatic response is claimed.
