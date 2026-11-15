# Signed offline Debian lifecycle

Use the independently trusted repository tool `scripts/sentinel-release.py` with
a separately provisioned `nocctl` executable and Ed25519 publisher key. The
publisher is independent of endpoint CA/enrollment/token authority. The package
contains only the native executable and systemd unit; configuration, account,
permissions, enrollment, keys and queues are explicitly provisioned. Installation
does not start, stop, enable or reload a service.

The current qualified laboratory profile is Debian13/amd64, dpkg1.22.22 and Linux
filesystems supporting O_TMPFILE/linkat and renameat2. Linux/arm64 metadata is
recognized but has no installed evidence. Other platforms, package formats,
arbitrary dpkg/media/power interruption, account commissioning, production key
custody and fleet behavior remain unqualified. See [decision](../decisions/SENTINEL_SIGNED_RELEASES.md)
and [evidence report](../reports/SENTINEL-SIGNED-RELEASES.md).

## Prepare and verify

On a trusted release workstation, use explicit installed toolchain/cache paths
and private scratch with sufficient byte/inode headroom. `nocctl`/Go must be
non-writable by group/others and be real ELF files, not symlinks or shell wrappers.
New output directories and keys are never overwritten. These are development
publisher commands; production publisher custody is a separate commissioning step.

```bash
nocctl bundle-keygen --private /private/publisher.pem --public /private/publisher-public.pem

TMPDIR=/private/scratch GOMODCACHE=/path/to/module-cache GOCACHE=/path/to/build-cache \
python3 scripts/sentinel-release.py --nocctl /trusted/nocctl build \
  --version 1.0.0 --output /private/sentinel-1.0.0 \
  --private-key /private/publisher.pem --go /trusted/go --source-date-epoch 0

TMPDIR=/private/scratch python3 scripts/sentinel-release.py --nocctl /trusted/nocctl verify \
  --release /private/sentinel-1.0.0 --public-key /trusted/publisher-public.pem
```

The directory must contain exactly `aether-sentinel.deb`, `release.json`,
`manifest.json` and `manifest.sig`. Verification checks signature, canonical
metadata, exact Debian control/payload paths, owners/modes/hashes, version,
architecture and the native binary's reported state contract. Scripts, triggers,
relationships that could alter other packages, extra files and links are rejected.
Signatures establish publisher/content identity; they do not qualify release
behavior or constitute production approval.

If a build fails after creating its output, preserve that incomplete directory and
use a new output path. Never install an incomplete/unsigned artifact. Compression
and other child tools inherit the bounded task scratch environment; `/tmp` space
is not assumed. Source-date epoch controls package timestamps; signature creation
time and source/toolchain provenance still need recording.

## Install, update, rollback and remove

Production execution requires explicit approval under [AGENTS.md](../../AGENTS.md).
First prepare verified artifacts, a backup/recovery plan for mutable state, the
currently retained signed package and a concrete downtime window. An administrator
must stop the service, wait for its processes to exit, and then invoke the tool.
The live path requires root, independently trusted root-owned tooling/publisher
files, inactive/dead system-manager state, no populated retained service cgroup,
and existing safe identity/queue locks. An active lock or changed/unknown used
state fails preserved. The tool never creates endpoint state locks.

```bash
python3 scripts/sentinel-release.py --nocctl /trusted/nocctl install \
  --root / --public-key /trusted/publisher-public.pem \
  --release /private/sentinel-1.0.0 --apply

python3 scripts/sentinel-release.py --nocctl /trusted/nocctl rollback \
  --root / --public-key /trusted/publisher-public.pem \
  --release /private/retained-sentinel-release --apply

python3 scripts/sentinel-release.py --nocctl /trusted/nocctl uninstall \
  --root / --public-key /trusted/publisher-public.pem --apply
```

Initial installation normally precedes account/configuration/enrollment
provisioning; a configured endpoint must already have its identity lock. Missing
unused queue directories are allowed only while holding that identity lock. A
missing configuration with retained default state is refused. For an enrolled
endpoint, the read-only `inspect-installation --config PATH` command validates
policy and lists required locks without opening credentials or queue state.

An update must increase the installed version and meet the retained maximum
version. Uninstall retains that maximum, preventing a silent lower-version
reinstallation. Explicit rollback must select an exactly retained, signed,
compatible older release while preserving the maximum. Publisher changes or new
local-state contracts require separate reviewed recovery/migration work. The
current contract is `aether/sentinel-local-state/approved-v1-bootstrap-v2`;
pre-contract binaries cannot be adopted by this workflow.

Configuration, identity/keys, approved cache, originals and ciphertext remain
outside package ownership. Uninstall uses removal, never purge, and retains
`/var/lib/aether-sentinel-release` receipts/history/cache. The database, installed
file list, absence of installed control scripts and exact installed payload are
checked before mutation; installed bytes and dpkg status are checked afterwards.
After an approved successful operation, administrators perform any required
daemon reload/start and verify actual enrollment, authorization and delivery.

## An interrupted operation

`pending.json` is published completely and synced before dpkg mutation. It binds
the prior receipt, target signed cache, publisher, operation ID and retained
maximum version. A failed/ambiguous operation returns `confirmed:false` and
preserves pending state. New operations are refused until explicit resume.

```bash
python3 scripts/sentinel-release.py --nocctl /trusted/nocctl resume \
  --root / --public-key /trusted/publisher-public.pem --apply
```

Resume re-verifies signed old/new releases, their cache identities and publisher,
checks locks/service/database again, and accepts only absent or exact signed
old/new payload bytes. It can finish a committed receipt whose history cleanup
was interrupted. Unknown bytes, conflicting receipts, installed scripts or an
unsafe database require independent reconciliation; no forced cleanup, signature
bypass or state reset is provided. Preserve caches, staging residue, operation
records and endpoint state for inspection. Cache retention is bounded to64
entries; exhaustion requires a reviewed retention decision. Multi-file dpkg
installation is recoverable at the tested boundaries, not an atomic transaction.

## Disposable qualification

Build development versions `0.1.0` and `0.1.1` into a new owned mode0700 lab with
`nocctl`, `publisher-private.pem` and `publisher-public.pem`. The suite refuses
root and validates the private lab. It invokes only dpkg with private roots,
never host systemd. Mutable preservation data are labelled opaque fixtures;
native build/configuration inspection is actual, while enrollment is not exercised.

```bash
TMPDIR=/private/scratch SENTINEL_SIGNED_LAB=/private/new-sentinel-lab \
python3 -m unittest discover -s tests/integration \
  -p test_sentinel_signed_release.py -v
```

The normal suite without that environment runs two validation tests and explicitly
skips13 installed tests. Do not count those skips as installed acceptance.
