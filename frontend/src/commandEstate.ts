export const healthStates = ["healthy", "degraded", "critical", "unknown", "unavailable"] as const;
export type AssetHealth = typeof healthStates[number];
export type EstateRecord = { id: string; kind: "assets" | "services"; name: string; site: string; owner: string; state: string; last_seen: string; type?: string; service?: string; observed_state?: string; freshness?: string; coverage_state?: string; updated_at?: string };
export type CommandEstate = { status: "unavailable"; reason: string; limit: number } | {
  status: "available"; asset_total: number; service_total: number; limit: number; definition: string;
  health: Record<AssetHealth, number>;
  coverage: { profiled_assets: number; unprofiled_assets: number; covered_assets: number; expected_checks: number; current_checks: number; states: Record<string, number> };
  collectors: Record<"total" | "connected" | "disconnected" | "stale" | "unseen" | "unverified" | "disabled", number>;
  types: Record<string, number>; assets: EstateRecord[]; services: EstateRecord[];
};
const count = (n: unknown): n is number => Number.isSafeInteger(n) && (n as number) >= 0;
export function commandEstateValid(estate: CommandEstate | undefined, sites?: string[]): boolean {
  if (!estate) return true; // Compatibility: missing aggregates are unavailable.
  if (estate.limit !== 2000) return false;
  if (estate.status === "unavailable") return typeof estate.reason === "string";
  if (estate.status !== "available" || !count(estate.asset_total) || !count(estate.service_total) || estate.asset_total > 2000 || estate.service_total > 2000 || typeof estate.definition !== "string") return false;
  const { health, coverage, collectors, types } = estate;
  if (!health || !coverage || !collectors || !types || !coverage.states || !healthStates.every(s => count(health[s])) || healthStates.reduce((n, s) => n + health[s], 0) !== estate.asset_total) return false;
  if (!["profiled_assets", "unprofiled_assets", "covered_assets", "expected_checks", "current_checks"].every(s => count(coverage[s as keyof typeof coverage]))) return false;
  if (coverage.profiled_assets + coverage.unprofiled_assets !== estate.asset_total || coverage.covered_assets > coverage.profiled_assets || coverage.current_checks > coverage.expected_checks || (coverage.states.current || 0) !== coverage.current_checks || coverage.expected_checks > 32 * estate.asset_total) return false;
  if (!Object.values(coverage.states).every(count) || Object.values(coverage.states).reduce((a, b) => a + b, 0) !== coverage.expected_checks) return false;
  const buckets = ["connected", "disconnected", "stale", "unseen", "unverified", "disabled"] as const;
  if (!count(collectors.total) || collectors.total > 2000 || !buckets.every(s => count(collectors[s])) || buckets.reduce((n, s) => n + collectors[s], 0) !== collectors.total) return false;
  if (!Object.values(types).every(count) || Object.values(types).reduce((a, b) => a + b, 0) !== estate.asset_total) return false;
  return (["assets", "services"] as const).every(kind => Array.isArray(estate[kind]) && estate[kind].length <= Math.min(6, kind === "assets" ? estate.asset_total : estate.service_total) && estate[kind].every(row => row && row.kind === kind && [row.id, row.name, row.site, row.owner, row.state, row.last_seen].every(v => typeof v === "string") && [row.type, row.service, row.observed_state, row.freshness, row.coverage_state, row.updated_at].every(v => v === undefined || typeof v === "string") && (!sites?.length || sites.includes(row.site) || kind === "services" && !row.site) && (kind !== "assets" || healthStates.includes(row.state as AssetHealth))));
}

export const healthDefinitions: Record<AssetHealth, string> = {
  healthy: "Normal availability observed within 300s, verified enabled collector binding and all approved periodic checks current.",
  degraded: "Recent recorded degraded availability with a verified enabled collector binding.",
  critical: "Recent recorded critical asset state with a verified enabled collector binding. Alert severity is separate.",
  unknown: "Missing, stale or unverified availability/binding; normal state without complete approved check evidence is also unknown.",
  unavailable: "Recent confirmed down, unreachable or unavailable infrastructure with a verified enabled collector binding. A missing heartbeat is unknown.",
};
