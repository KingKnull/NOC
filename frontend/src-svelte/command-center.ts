import type { Entity } from "./api";

export const commandGroups = {
  priority_alerts: { label: "Active alerts", route: "alerts", kinds: ["alerts"] },
  critical_unacknowledged: { label: "Critical unacknowledged", route: "alerts", kinds: ["alerts"] },
  unacknowledged: { label: "Unacknowledged alerts", route: "alerts", kinds: ["alerts"] },
  active_incidents: { label: "Active incidents", route: "incidents", kinds: ["incidents"] },
  major_incidents: { label: "Major incidents", route: "incidents", kinds: ["incidents"] },
  overdue_acknowledgements: { label: "Overdue acknowledgements", route: "notifications", kinds: ["notifications"] },
  failed_pages: { label: "Failed or ambiguous pages", route: "notifications", kinds: ["notifications"] },
  unowned: { label: "Unowned alerts", route: "alerts", kinds: ["alerts"] },
  monitoring_failures: { label: "Monitoring failures", route: "collection_dashboard", kinds: ["alerts"] },
  stale_collectors: { label: "Collector evidence gaps", route: "connectors", kinds: ["connectors"] },
  service_health: { label: "Services requiring assessment", route: "services", kinds: ["services"] },
  recent_changes: { label: "Recent record updates", route: "audit", kinds: ["alerts", "incidents"] },
} as const;
export type CommandGroupKey = keyof typeof commandGroups;
export type CommandRecord = Entity & { kind: string; evidence_status: string };
export type CommandGroup = { total: number; items: CommandRecord[]; limit: number; more_available: boolean };
export const healthKeys = ["healthy", "degraded", "critical", "unavailable", "unknown"] as const;
export const collectorKeys = ["connected", "disconnected", "stale", "unseen", "unverified", "disabled"] as const;
export type EstateRecord = { id: string; kind: string; name: string; site: string; state: string; owner: string; last_seen: string; [key: string]: string };
export type AvailableEstate = { status: "available"; limit: number; asset_total: number; service_total: number;
  health: Record<typeof healthKeys[number], number>; collectors: Record<typeof collectorKeys[number] | "total", number>;
  coverage: Record<"profiled_assets" | "unprofiled_assets" | "covered_assets" | "expected_checks" | "current_checks", number> & { states: Record<string, number> };
  types: Record<string, number>; assets: EstateRecord[]; services: EstateRecord[]; definition: string };
export type CommandProjection = { workspace_id: string; workspace_state: string; as_of: string; site_scope: string[] | null;
  recent_window_seconds: number; impact_model: string; measurement_note: string;
  groups: Record<CommandGroupKey, CommandGroup>; estate: AvailableEstate | { status: "unavailable"; reason: string; limit: number } };

type ObjectValue = Record<string, unknown>;
function object(value: unknown): value is ObjectValue { return !!value && typeof value === "object" && !Array.isArray(value); }
function text(value: unknown, max = 4000): value is string { return typeof value === "string" && value.length <= max; }
function count(value: unknown): value is number { return typeof value === "number" && Number.isSafeInteger(value) && value >= 0; }
function counts(value: unknown): value is Record<string, number> { return object(value) && Object.entries(value).length <= 2000 && Object.entries(value).every(([key, value]) => text(key, 600) && count(value)); }
function require(condition: unknown, message: string): asserts condition { if (!condition) throw new Error(message); }
function checkSite(site: string, scope: string[] | null, shared: boolean) { return !scope?.length || scope.includes(site) || (shared && site === ""); }
const recordFields = ["summary", "name", "site", "state", "severity", "priority", "owner", "service", "created_at", "updated_at", "observed_at", "last_seen", "ack_deadline_at", "delivery_state", "ack_state", "recipient_name", "routing", "asset_id", "asset_name", "connector_id", "origin", "condition_key", "detected_at", "detection_clock", "signal_kind", "next_update_at", "commander_name", "evidence_status"];

export function parseCommandGroup(group: unknown, key: CommandGroupKey, scope: string[] | null): CommandGroup {
  require(object(group) && count(group.total) && group.limit === 8 && Array.isArray(group.items) && group.items.length <= 8 && group.total >= group.items.length && group.more_available === (group.total > group.items.length), `The ${commandGroups[key].label.toLowerCase()} projection has invalid totals or bounds.`);
  const ids = new Set<string>();
  const items = group.items.map(row => {
    require(object(row) && text(row.id, 128) && !!row.id && !ids.has(row.id) && count(row.version) && row.version >= 1 && text(row.kind, 40) && (commandGroups[key].kinds as readonly string[]).includes(row.kind), "Command metadata contains a duplicate, invalid or unexpected record.");
    ids.add(row.id);
    require(recordFields.every(field => row[field] === undefined || text(row[field], 600)), "Command metadata contains malformed text.");
    require(typeof row.site === "string" && checkSite(row.site, scope, row.kind === "services"), "Command metadata is outside the returned site scope.");
    require(["recorded", "not_observed", "future_clock"].includes(String(row.evidence_status)) && typeof row.acknowledged === "boolean", "Command observation provenance is missing.");
    const result: CommandRecord = { id: row.id, version: row.version, kind: row.kind, evidence_status: String(row.evidence_status), acknowledged: row.acknowledged };
    for (const field of recordFields) if (typeof row[field] === "string") result[field] = row[field];
    return result;
  });
  return { total: group.total, limit: 8, more_available: group.more_available, items };
}

export function parseCommandProjection(value: unknown, workspaceId: string, allowedSites: string[] | null): CommandProjection {
  require(object(value) && value.workspace_id === workspaceId && text(value.workspace_state, 80) && !!value.workspace_state, "The command projection does not match the selected workspace.");
  require(text(value.as_of, 80) && !!value.as_of && Number.isFinite(Date.parse(value.as_of)), "The command projection clock is missing or invalid.");
  const scope = value.site_scope;
  require(scope === null || (Array.isArray(scope) && scope.length <= 1000 && scope.every(site => text(site, 600) && !!site) && new Set(scope).size === scope.length), "The command projection site scope is malformed.");
  require(!allowedSites?.length || (Array.isArray(scope) && !!scope.length && scope.every(site => allowedSites.includes(site))), "The command projection exceeds the current session site scope. Refresh the session before continuing.");
  require(object(value.groups), "Command attention groups are missing; no empty queue can be established.");
  const groups = {} as Record<CommandGroupKey, CommandGroup>;
  for (const key of Object.keys(commandGroups) as CommandGroupKey[]) {
    groups[key] = parseCommandGroup(value.groups[key], key, scope);
  }
  require(value.recent_window_seconds === 900 && value.impact_model === "recorded_service_context_only" && text(value.measurement_note) && !!value.measurement_note, "Command measurement definitions are missing or incompatible.");
  const estate = value.estate;
  require(object(estate) && count(estate.limit) && estate.limit > 0 && estate.limit <= 2000, "The estate aggregate budget is invalid.");
  const health = estate.health, collectors = estate.collectors;
  let parsedEstate: CommandProjection["estate"];
  if (estate.status === "unavailable") {
    require(text(estate.reason) && !!estate.reason, "The unavailable estate aggregate has no explanation.");
    parsedEstate = { status: "unavailable", reason: estate.reason, limit: estate.limit };
  } else {
    require(estate.status === "available" && count(estate.asset_total) && estate.asset_total <= estate.limit && count(estate.service_total) && estate.service_total <= estate.limit, "The estate inventory totals are invalid.");
    require(counts(health) && healthKeys.every(key => count(health[key])) && healthKeys.reduce((sum, key) => sum + health[key], 0) === estate.asset_total, "Estate health buckets do not match the scoped asset total.");
    require(counts(collectors) && count(collectors.total) && collectors.total <= estate.limit && collectorKeys.every(key => count(collectors[key])) && collectorKeys.reduce((sum, key) => sum + collectors[key], 0) === collectors.total, "Collector buckets are incomplete or inconsistent.");
    const coverage = estate.coverage;
    require(object(coverage) && ["profiled_assets", "unprofiled_assets", "covered_assets", "expected_checks", "current_checks"].every(key => count(coverage[key])) && counts(coverage.states), "Periodic-check coverage is incomplete.");
    require(Number(coverage.profiled_assets) + Number(coverage.unprofiled_assets) === estate.asset_total && Number(coverage.covered_assets) <= Number(coverage.profiled_assets) && Number(coverage.current_checks) <= Number(coverage.expected_checks), "Periodic-check coverage totals are inconsistent.");
    require(counts(estate.types) && Object.values(estate.types).reduce((sum, value) => sum + value, 0) === estate.asset_total, "Asset type totals are inconsistent.");
    const records = (value: unknown, kind: "assets" | "services", total: number): EstateRecord[] => {
      require(Array.isArray(value) && value.length <= 6 && value.length <= total, "Estate summaries exceed their bounded sample.");
      const ids = new Set<string>();
      return value.map(row => {
        require(object(row) && row.kind === kind && text(row.id, 128) && !!row.id && !ids.has(row.id), "An estate summary has an invalid or duplicate identity."); ids.add(row.id);
        const fields = kind === "assets" ? ["name", "type", "site", "owner", "service", "state", "observed_state", "last_seen", "freshness", "coverage_state"] : ["name", "state", "site", "owner", "last_seen", "updated_at"];
        require(fields.every(field => text(row[field], 600)) && checkSite(String(row.site), scope, kind === "services"), "Estate metadata is malformed or outside its site scope.");
        if (kind === "assets") require((healthKeys as readonly string[]).includes(String(row.state)), "An estate health assessment is unsupported.");
        return Object.fromEntries([["id", row.id], ["kind", kind], ...fields.map(field => [field, row[field]])]) as EstateRecord;
      });
    };
    require(text(estate.definition) && !!estate.definition, "The estate measurement definition is missing.");
    parsedEstate = { status: "available", limit: estate.limit, asset_total: estate.asset_total, service_total: estate.service_total,
      health: health as AvailableEstate["health"], collectors: collectors as AvailableEstate["collectors"], coverage: coverage as AvailableEstate["coverage"], types: estate.types,
      assets: records(estate.assets, "assets", estate.asset_total), services: records(estate.services, "services", estate.service_total), definition: estate.definition };
  }
  return { workspace_id: workspaceId, workspace_state: value.workspace_state, as_of: value.as_of, site_scope: scope,
    groups, estate: parsedEstate, recent_window_seconds: 900, impact_model: value.impact_model, measurement_note: value.measurement_note };
}

export function deadlineState(value: unknown, asOf: string): string {
  if (value === "" || value === undefined || value === null) return "Deadline not recorded";
  if (typeof value !== "string" || !Number.isFinite(Date.parse(value)) || !Number.isFinite(Date.parse(asOf))) return "Deadline clock unknown";
  return Date.parse(value) <= Date.parse(asOf) ? "Overdue at projection" : "Due after projection";
}
export function commandTone(value: string): "critical" | "warning" | "healthy" | "unknown" {
  if (["critical", "down", "unavailable"].includes(value)) return "critical";
  if (["major", "high", "warning", "degraded"].includes(value)) return "warning";
  if (value === "healthy") return "healthy";
  return "unknown";
}
