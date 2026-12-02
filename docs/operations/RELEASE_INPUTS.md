# Release image inputs and remaining reproducibility gates

2 December 2026, HA-007. This is a source/build-input control, not an installed
release, vulnerability clearance or production approval.

`deployment/release-images.lock.json` records immutable manifest identities for
the existing Node, Go, Debian, PostgreSQL, Keycloak and Caddy image names. The
Dockerfile and default Compose references use those exact digests. Registry
manifest bodies were checked against their SHA-256 response identities; named
versions were not upgraded by this change. The resolved evidence is retained in
the [remediation report](../reports/HARD-AUDIT-REMEDIATION-2026-12-02.md).

## Checks

```sh
python3 scripts/check-release-inputs.py
```

This read-only check runs in `make check` and CI. It requires the three build
bases and three default service images to match the reviewed lock, and requires
`npm ci` to reject frontend manifest/lockfile drift. It does not contact a daemon
or registry and does not build, start, stop or redeploy a service.

Before a separately authorized release, check its explicit resolved deployment
environment as well:

```sh
python3 scripts/check-release-inputs.py --env /path/to/private/resolved-compose.env
```

That file must name an immutable `NOC_APP_IMAGE`; any supplied PostgreSQL,
Keycloak or Caddy overrides must also contain immutable SHA-256 image digests.
The checker bounds input, refuses symlinks/non-regular files and never prints
environment values. Development `make configure` still produces a local app tag;
it deliberately does not satisfy the release override check. Digest syntax does
not authenticate an image, prove registry trust or establish artifact provenance.

## Remaining gates

- Distribution packages installed by APT still need a reviewed immutable
  repository snapshot/package set. A pinned Debian base does not pin a later
  `apt-get update` against a moving repository.
- Produce and verify the actual application artifact, build provenance, SBOM,
  third-party notices and current vulnerability/compatibility results in the
  controlled release environment. No container was built in this increment.
- Record deployment-owned overrides and independently approved release trust.
  Source defaults cannot authorize an arbitrary override or a production change.
- Verify staged upgrade, rollback, schema compatibility, backup/recovery and the
  intended installed topology. A source check or Compose rendering is not a drill.

To refresh a pin, retain the approved registry/tag/manifest identity and verify
the returned bytes; update the lock and matching source references together.
Run the source check and isolated composition/build acceptance before release.
Preserve prior release identities. Do not replace this process with automatic
tag refresh or label the development image as a qualified release.
