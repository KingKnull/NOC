# Native Sentinel service provisioning

[aether-sentinel.service](../../deployment/aether-sentinel.service) is prepared
for an explicitly provisioned Linux system account. Signed package installation,
update and rollback are still release work; copying a development binary is not
a qualified distribution. [Current installed evidence](../reports/SENTINEL-INSTALLED-TRANSPORT-SYSTEMD.md)
covers hardened transient user services, not installation of this system account.

Provision a separate `aether-sentinel` account/group without interactive login.
Keep `/etc/aether-sentinel` administrator-owned, readable only by that group;
`sentinel.yaml` must be a regular unchanged file,0640 or stricter, with no group/
other write permission. Provision the pinned server CA separately. Give only the
account access to its0700 `/var/lib/aether-sentinel` state directory. Identity,
metric/log/typed queue directories and private transport token belong to that
account and must not overlap. Keep all mutable state across executable updates.

The unit starts only after `sentinel.yaml` exists, using the enrolled `run` command.
It does not enroll automatically, supply test credentials, install a CA, fetch
updates or change approved collection. Use the existing
[enrollment instructions](TRANSPORT.md#explicit-enrollment-and-operation) with a
protected one-use token file before enabling operation. Run enrollment/token
generation as the service account so identity/token ownership is correct. Inspect
actual configuration/identity errors before starting a service; never delete locks
or queues to obtain a successful start.

Use endpoint-owned paths such as `/var/lib/aether-sentinel/identity`, `metrics`,
`logs` and `records` for the appropriate local YAML sections. The service makes
host filesystems read-only, hides home directories and private devices, has no
capabilities and uses ordinary file permissions. Explicitly unavailable process,
file, journal or hardware sources remain unavailable; a healthy unit does not
prove collection coverage. Kernel calls on stalled storage may exceed graceful
shutdown budgets; systemd kills the owned control group after30 seconds.

System journal access requires explicit locally reviewed read permission, commonly
an administrator-provisioned `SupplementaryGroups=systemd-journal` drop-in. This
grants journal read access; it is not inferred from an approved source selector.
Do not broaden host permissions to hide source errors. Journal `units` selects
system units, `user_units` selects journalctl's current-user units, and `all_units`
requires a separate explicit whole-journal approval. The combined selector limit
is32. A changed source selector needs a new input ID to preserve cursor meaning.
The service account's current user is distinct from the operator's account.

The shipped unit never starts/stops monitored services. Its only helper operations
are fixed read-only `systemctl show` and `journalctl` queries through root-owned
descriptor-pinned ELF files. Native collection cannot supply executable commands
or environment-controlled D-Bus/pager paths. Backend scope and independent approval
remain mandatory regardless of local service visibility.

For development verification, use an unused disposable lab name:

```sh
python3 scripts/run-sentinel-installed-release.py \
  --name sentinel-config-systemd-lab \
  --go /absolute/path/to/supported/go \
  --disposable-lab --authentication both --systemd
```

This non-root runner creates its own PostgreSQL17 cluster and uniquely named user
services. It preserves evidence, rejects reused names and stops only its own
resources. The actual journal/system-manager tests require
`NOC_TEST_SENTINEL_SYSTEMD=disposable-user-unit`, a running user manager and the
existing trusted helpers. Run them with a private disposable `TMPDIR/GOTMPDIR`
and supported Go toolchain. These opt-in tests do not certify a production estate.
