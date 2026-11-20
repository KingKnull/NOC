import type { AttentionGroup, CommandSummary } from "./CommandCenter";
import { commandEstateValid } from "./commandEstate";

const kinds: Record<string, string[]> = {
  priority_alerts: ["alerts"], unacknowledged: ["alerts"], unowned: ["alerts"],
  overdue_acknowledgements: ["notifications"], failed_pages: ["notifications"],
  stale_collectors: ["connectors"], major_incidents: ["incidents"],
  service_health: ["services"], recent_changes: ["alerts", "incidents"],
  active_incidents: ["incidents"], critical_unacknowledged: ["alerts"], monitoring_failures: ["alerts"],
};
export function validAttentionGroup(group: AttentionGroup | undefined): group is AttentionGroup {
  return !!group && Number.isSafeInteger(group.total) && group.total >= 0 && Array.isArray(group.items) && group.items.length <= 8 && group.items.length <= group.total;
}

export function commandSummaryValid(value: CommandSummary, expectedWorkspace: string, expectedSites?: string[]): boolean {
  if (!value || value.workspace_id !== expectedWorkspace || !["active", "suspended", "archived"].includes(value.workspace_state) || typeof value.as_of !== "string" || !Number.isFinite(Date.parse(value.as_of)) || !value.groups || typeof value.groups !== "object" || Array.isArray(value.groups)) return false;
  if (value.site_scope !== null && (!Array.isArray(value.site_scope) || value.site_scope.length > 256 || value.site_scope.some(site => typeof site !== "string"))) return false;
  if (expectedSites && JSON.stringify([...new Set(value.site_scope || [])].sort()) !== JSON.stringify([...new Set(expectedSites)].sort())) return false;
  const fields = ["id", "kind", "summary", "name", "site", "state", "severity", "priority", "owner", "service", "commander_name", "recipient_name", "evidence_status", "ack_deadline_at", "next_update_at", "last_seen", "observed_at", "created_at", "updated_at", "delivery_state", "ack_state", "routing"] as const;
  return commandEstateValid(value.estate, expectedSites) && Object.entries(kinds).every(([key, allowed]) => {
    const group = value.groups[key];
    return group === undefined || validAttentionGroup(group) && group.items.every(row => row && typeof row.id === "string" && allowed.includes(row.kind) && (row.acknowledged === undefined || typeof row.acknowledged === "boolean") && fields.every(field => row[field] === undefined || typeof row[field] === "string"));
  });
}

export function summaryFreshness(asOf: string, now: number): "current" | "stale" | "unverified" {
  const timestamp = Date.parse(asOf);
  if (!Number.isFinite(timestamp) || timestamp > now + 60_000) return "unverified";
  return now - timestamp >= 90_000 ? "stale" : "current";
}
