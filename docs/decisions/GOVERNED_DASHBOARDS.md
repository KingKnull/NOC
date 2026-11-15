# Governed dashboard definitions and bounded widget queries

15 November 2026. Accepted for the user-authorized UI-009/UI-008 increment.

Reuse `shared_views` and immutable `shared_view_versions`, current membership
locks, ownership/site lifecycle and audit/cursor transactions. A dashboard uses
a version-2 definition, while row schema and existing version-1 queue definitions
remain unchanged. Dedicated `/dashboards` routes expose dashboard definitions;
existing `/shared-views` routes expose queue definitions only. No migration or
additional database, collector, authentication or frontend framework.

Capabilities are explicit server-owned versions: record counts and bounded
attention lists from existing operational sources. At most12 widgets, eight
metadata rows/list, approved identifiers/layout/refresh values and a bounded
request deadline. No user SQL/scripts/remote widgets or stored observations.
Widget results disclose exact source/scope/time and distinguish valid zero from
unavailable. Site dashboards intersect their site with current user membership;
workspace dashboards use the current reader's permitted sites. Opens and all
definition mutations reauthorize current identity and retain exact revision audit.

Alternative: new dashboard/widget tables and query engine. Rejected for this
increment because existing governed definition/history storage supplies the
needed ownership, RLS, budgets and recovery preservation without overlapping
state. New measurement families require their own contracts before registry
admission. Fixed views and existing queue APIs stay compatible.

Rollback removes additive routes/UI while preserving version-2 stored definitions
and history. Older readers refuse unsupported definition versions; rollback
does not delete data or bypass current authorization. Full backups already
enumerate these public tables; no schema-version gate changes are required.
Component, disposable installed and current local-data evidence remain distinct;
production deployment/identity changes are outside this authorization.
