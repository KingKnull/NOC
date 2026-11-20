# Existing console route inventory — UI-SYSTEM-012

20 November 2026. 34 registered destinations. All retain their existing
URL IDs, workspace membership and backend contracts. Navigation groups remain
familiar to operators; domain identification supplements rather than duplicates them.

| Navigation group | Destination | View ID | Domain/workflow |
| --- | --- | --- | --- |
| Command center | Command center | `overview` | NOC |
| Command center | Dashboard directory | `dashboards` | NOC |
| Command center | Saved dashboards | `custom_dashboards` | NOC |
| Operations | Alert queue | `alerts` | NOC / SOC response |
| Operations | Incidents | `incidents` | NOC / SOC response |
| Operations | Response overview | `response_dashboard` | NOC / SOC response |
| Operations | Paging outbox | `notifications` | NOC / SOC response |
| Operations | On-call coverage | `oncall_schedules` | NOC / SOC response |
| Operations | Shift handover | `handovers` | NOC / SOC response |
| Operations | Maintenance | `maintenance` | NOC / SOC response |
| Operations | Paging routes | `notification_routes` | NOC / SOC response |
| Infrastructure | Asset inventory | `assets` | NOC |
| Infrastructure | Infrastructure metrics | `infrastructure` | NOC |
| Infrastructure | Discovery review | `inventory_candidates` | NOC |
| Infrastructure | Flow analytics | `flows` | NOC |
| Infrastructure | Network security | `network` | SOC / endpoint and network evidence |
| Observability | Metric explorer | `metrics` | SIEM / observability |
| Observability | Log Intelligence | `logs` | SIEM / observability |
| Observability | Collection health | `collection_dashboard` | SIEM / observability |
| Observability | Collectors & integrations | `connectors` | SIEM / observability |
| Observability | Sentinel fleet | `sentinel` | SOC / endpoint and network evidence |
| Observability | Monitoring templates | `monitoring_templates` | SIEM / observability |
| Observability | Event quarantine | `quarantine` | SIEM / observability |
| Service intelligence | Service overview | `service_dashboard` | NOC |
| Service intelligence | Services | `services` | NOC |
| Service intelligence | Topology | `topology` | NOC |
| Knowledge & governance | Runbooks | `runbooks` | Response / administration |
| Knowledge & governance | Problems & known errors | `problems` | Response / administration |
| Knowledge & governance | Evidence reports | `reports` | Response / administration |
| Knowledge & governance | Audit trail | `audit` | Response / administration |
| Knowledge & governance | Classification policies | `policies` | Response / administration |
| Knowledge & governance | Evidence retention | `retention` | Response / administration |
| Knowledge & governance | Workspace lifecycle | `lifecycle` | Response / administration |
| Knowledge & governance | Local platform | `platform` | Response / administration |

## Boundaries

`navigation.ts` registers destinations and retention visibility; `consoleLocation.ts`
validates URL state and workspace/role/site scope. `App.tsx` gates existing mutations
and mounts domain modules. The backend remains authoritative for authorization.

Collections use `/api/v1/workspaces/{workspace}/{collection}` and cursor paging.
Specialized endpoints retain their existing metric/flow/network/topology/Sentinel,
logs/search/analytics/rules/evidence and response contracts. No new API or route
is introduced. Search, saved views, source selection and time ranges keep their
current backend-supported behavior. The paging bell opens the actual outbox.

The proposed IA's standalone traces, geographic maps, threat-intelligence screens,
users/roles editor and environment/tenant switcher are not invented. Workspace
selection uses actual permitted memberships; environment comes from installation
configuration. Existing evidence and response views supply the available workflows.
