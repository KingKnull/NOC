# Runtime database role admission

SEC-002 bounded security correction, 17 November 2026. The production connection
admission in `backend/internal/platform/database.go` previously checked
superuser/BYPASSRLS membership and ownership of `assets`. Those checks did not
cover CREATEDB/CREATEROLE/REPLICATION, ownership of another operational object,
public-schema creation, server-file/program roles, global-write grants, or a
privileged authenticated login hidden by a startup `SET ROLE`.

Keep schema030, existing grants, PostgreSQL/pgx, APIs and data unchanged. Reject
unsafe runtime credentials rather than altering roles or relaxing RLS. Use both
`current_user` and `session_user`; recursively follow membership SET and ADMIN
options, then evaluate automatically inherited object privileges. PostgreSQL role
attributes are not inherited: a membership with INHERIT but no SET/ADMIN is not
enough by itself to confer CREATEROLE or BYPASSRLS. Ordinary inherited application
grants remain supported. No-role-access membership to an owner is also allowed.

Apply read-only admission in both ordinary and developer runtime startup, before
schema readiness. Close failed pools. The commissioning/migration identity stays
separate and this check neither changes credentials nor authorizes SQL administration.

Acceptance uses new disposable PG17 databases and roles: direct role attributes,
SET/ADMIN options, inaccessible and inherited ownership, non-assets ownership,
schema CREATE, predefined server-access/global-write roles, startup-role masking,
and positive least-privilege connection reuse. A single physical pooled connection
must see only each transaction's workspace and no rows with missing scope. Retain
source identities, actual command outcomes, explicit skips and owned cleanup.

No migration or data rollback is required. Code rollback restores previous startup
behavior but reopens the admission gaps; keep restricted credentials and current
runtime grants. Existing installations that used elevated runtime credentials
need separately approved operator role/grant correction before startup, not an
automatic application repair. This is startup admission, not defense against a
trusted administrator changing roles later or compromise of the running process.

Implemented and executed evidence is recorded in
[the bounded admission report](../reports/RUNTIME-DATABASE-ADMISSION.md).
Frozen installed004 passes27 race events/zero skips, platform vet and owned
cluster cleanup on PG17.12/schema030. Independent verification checks533 source
identities/nine artifact hashes and current owned inputs. No full SEC-002 or
production gate is closed.
