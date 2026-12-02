# Aether Atlas NOC Agent

Independent Telegraf-based distribution under active development. The imported
engine, original CLI, plugin APIs and license are preserved. This is not an
official InfluxData product or a production-qualified agent release.

Read the [audit](FORK_AUDIT.md), [architecture](ARCHITECTURE.md),
[upstream compatibility strategy](UPSTREAM_STRATEGY.md), [verification](VERIFICATION.md)
and [full execution plan](../../../docs/plans/AETHER-AGENT-FORK.md). The exact
user [master specification](MASTER_SPECIFICATION.md) and
[recommendations](RECOMMENDATIONS.md) are retained without rewriting their scope.

## Developer foundation

Use the compiler selected by `go.mod` (Go1.27.0 for this imported snapshot), with
`go`/`gofmt` on PATH. Build the additive command from the agent directory:

```sh
make -f Makefile.aether build
build/aether/aether-agent help
build/aether/aether-agent version
build/aether/aether-agent collectors list
build/aether/aether-agent validate --config /path/to/reviewed-telegraf.conf
build/aether/aether-agent run --config /path/to/reviewed-telegraf.conf --state-dir /path/to/private-state
build/aether/aether-agent status --state-dir /path/to/private-state
```

This is a developer build, not an offline installer. It requires dependencies
available locally or reachable during the build; runtime collection has no
mandatory cloud connection. For the bounded fixture binary used in the report:

```sh
make -f Makefile.aether build \
  BUILDTAGS='custom inputs.file outputs.file parsers.influx serializers.influx' \
  UPSTREAM_COMMIT=a88640e356fc1e35a10f63eb30f4a3a108a113b8
```

The developer target binds the real Telegraf core version/commit as well as the
Aether version. `-buildvcs=false` prevents automatic stamping with the unrelated
parent NOC repository revision until standalone fork ancestry is established.
The pinned source marker is unreleased source identity, not a signed release.

A custom build lists only its actually compiled plugins and is not an all-plugin
compatibility result. The original `cmd/telegraf` remains available for its
existing config/test/once/secret-store/migration/reload/service commands. The
foundation command does not yet implement enrollment, remote configuration,
network discovery, upgrade orchestration or a Windows private-state runtime.

## State and security

Linux `run` creates a missing state directory with mode0700. Existing directories
must already be owned by the service user with mode0700; records use0600. Unsafe
permissions/symlinks/corrupt identities fail without automatic repair or identity
replacement. Provision state using the eventual service account. Do not point a
developer command at an installed/live collector's state or WAL.

`producer.json` is a persistent random local producer UUID, not a server-issued
agent identity or a site/tenant/device authorization. `run.lock` uses an actual
kernel lease; a stale PID/file is not proof of a running process. `health.json`
is private, bounded and atomically replaced. `status` separates retained evidence,
current lease ownership and snapshot freshness. Readiness/export acceptance are
unknown, enrollment is explicitly absent, and configured collectors' measured
errors/timeouts/counters are independent of process lifecycle. Durations report
the last native observation (null before one exists); health reads preserve
Telegraf's own averaging windows. Preserve unknowns.

Configuration is a regular local file, read once with a4MiB bound; validation and
startup use those same bytes. Parse validation uses discard output buffers and
does not run collectors or open live WAL. It can read referenced TLS/secret
configuration and is not a sandbox for untrusted plugins/configuration. At most
512 configured runtime plugins are admitted by this foundation. Loading the real
runtime occurs only after acquiring the state lease. Configured plugin startup
or network calls can still block up to their own deadlines; no universal shutdown
deadline is claimed. Runtime failure is not automatically retried inside the
process, and state/WAL/originals are never deleted to obtain a successful start.

Signal-driven shutdown waits for Telegraf. Existing host/disk/repair fences remain
the authority for managed Telegraf deployments; this command does not replace or
silently bypass them. No unauthenticated health/administration listener is added.
Diagnostics currently expose no config body/credential or raw runtime error in
the health file. Upstream plugins still own their configured logging behavior;
full plugin secret-redaction review remains a release gate.

## Verification commands

```sh
python3 scripts/aether/source_inventory.py
make -f Makefile.aether test
make -f Makefile.aether vet
go test ./...
go vet ./...
```

Full commands require all upstream dependencies/fixtures/platform prerequisites.
Read [actual results and limits](VERIFICATION.md) before interpreting a build or
test as support. Offline recovery, central health/auth, signed release,
Debian/systemd/Windows installation and representative devices remain separate
acceptance requirements; none follows from this local foundation alone.
