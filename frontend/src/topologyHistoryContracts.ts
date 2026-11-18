// Bounded retained topology history responses. Retained source observations
// only: publication revisions order snapshots; recorded timestamps may tie or
// regress. A missing selected row, TTL zero, age or an incomplete batch never
// proves physical link removal, device failure or neighbor absence. Counts
// cover currently authorized observations only. Every response is validated
// strictly before it reaches the UI; malformed bodies are read failures.

const id = (value: unknown): value is string =>
  typeof value === "string" && /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/.test(value);
const hash = (value: unknown): value is string =>
  typeof value === "string" && /^[a-f0-9]{64}$/.test(value);
const stamp = (value: unknown): value is string =>
  typeof value === "string" && value.trim() === value && value !== "" && Number.isFinite(Date.parse(value));
const text = (value: unknown, max: number): value is string =>
  typeof value === "string" && value.trim() === value && value.length > 0 && [...value].length <= max && !/[\x00-\x1f\x7f]/.test(value);

export type TopologyHistoryOrigin = { kind: "batch" | "profile"; resource_id: string; site: string };
export type TopologyHistorySnapshot = {
  snapshot_id: string; revision: number; recorded_at: string; origin: TopologyHistoryOrigin;
};

export type TopologyHistoryIdentity = { kind: string; value: string };
export type TopologyHistoryObservation = {
  source_row_id: string; protocol: string;
  local_chassis: TopologyHistoryIdentity; local_port: TopologyHistoryIdentity;
  remote_chassis: TopologyHistoryIdentity; remote_port: TopologyHistoryIdentity;
  ttl_seconds?: number; age_seconds?: number;
};
export type TopologyHistoryRow = {
  link_id: string; connector_id: string; observer_asset_id: string; profile_id: string;
  profile_version: number; profile_hash: string; payload_hash: string; batch_id: string;
  item_ordinal: number; site: string; observed_at: string; received_at: string;
  complete: boolean; observation: TopologyHistoryObservation;
};
export type TopologyHistoryChangeKind =
  "added" | "no_longer_selected" | "observation_changed" | "evidence_refreshed" | "unchanged";
export type TopologyHistoryChange = {
  profile_id: string; source_row_id: string; kind: TopologyHistoryChangeKind;
  before: TopologyHistoryRow | null; after: TopologyHistoryRow | null; changed_fields: string[];
};
export type TopologyHistoryCounts = Record<TopologyHistoryChangeKind, number>;

export type TopologyHistorySnapshotPage = {
  schema_version: 1; items: TopologyHistorySnapshot[]; limit: number;
  as_of: string; expires_at: string; next_cursor: string | null; limitations: string;
};
export type TopologyHistoryComparePage = {
  schema_version: 1; from_snapshot: TopologyHistorySnapshot; to_snapshot: TopologyHistorySnapshot;
  items: TopologyHistoryChange[]; counts: TopologyHistoryCounts; limit: number;
  as_of: string; expires_at: string; next_cursor: string | null; limitations: string;
};

export const topologyHistoryChangeKinds: TopologyHistoryChangeKind[] = [
  "added", "no_longer_selected", "observation_changed", "evidence_refreshed", "unchanged",
];

const identity = (value: unknown): value is TopologyHistoryIdentity => {
  if (typeof value !== "object" || value === null) return false;
  const record = value as Record<string, unknown>;
  return Object.keys(record).length === 2 && text(record.kind, 32) && text(record.value, 256);
};

const observation = (value: unknown): value is TopologyHistoryObservation => {
  if (typeof value !== "object" || value === null) return false;
  const record = value as Record<string, unknown>;
  const keys = Object.keys(record);
  if (!keys.every(key => ["source_row_id", "protocol", "local_chassis", "local_port", "remote_chassis", "remote_port", "ttl_seconds", "age_seconds"].includes(key))) return false;
  if (!text(record.source_row_id, 128) || !text(record.protocol, 16)) return false;
  if (!identity(record.local_chassis) || !identity(record.local_port) || !identity(record.remote_chassis) || !identity(record.remote_port)) return false;
  for (const key of ["ttl_seconds", "age_seconds"]) {
    if (key in record && !(typeof record[key] === "number" && Number.isInteger(record[key]) && record[key]! >= 0)) return false;
  }
  return true;
};

const row = (value: unknown): value is TopologyHistoryRow => {
  if (typeof value !== "object" || value === null) return false;
  const record = value as Record<string, unknown>;
  return Object.keys(record).length === 14 &&
    id(record.link_id) && id(record.connector_id) && id(record.observer_asset_id) &&
    id(record.profile_id) && id(record.batch_id) && hash(record.profile_hash) && hash(record.payload_hash) &&
    typeof record.profile_version === "number" && Number.isInteger(record.profile_version) && record.profile_version >= 1 &&
    typeof record.item_ordinal === "number" && Number.isInteger(record.item_ordinal) && record.item_ordinal >= 0 &&
    text(record.site, 128) && stamp(record.observed_at) && stamp(record.received_at) &&
    typeof record.complete === "boolean" && observation(record.observation);
};

const origin = (value: unknown): value is TopologyHistoryOrigin => {
  if (typeof value !== "object" || value === null) return false;
  const record = value as Record<string, unknown>;
  return Object.keys(record).length === 3 &&
    (record.kind === "batch" || record.kind === "profile") && id(record.resource_id) && text(record.site, 128);
};

const snapshot = (value: unknown): value is TopologyHistorySnapshot => {
  if (typeof value !== "object" || value === null) return false;
  const record = value as Record<string, unknown>;
  return Object.keys(record).length === 4 &&
    id(record.snapshot_id) && typeof record.revision === "number" && Number.isInteger(record.revision) &&
    record.revision >= 1 && stamp(record.recorded_at) && origin(record.origin);
};

const pageEnvelope = (record: Record<string, unknown>, keys: string[], limit: number): boolean => {
  if (!Object.keys(record).every(key => keys.includes(key))) return false;
  if (record.schema_version !== 1 || typeof record.limit !== "number" || record.limit !== limit) return false;
  return stamp(record.as_of) && stamp(record.expires_at) &&
    (record.next_cursor === null || (typeof record.next_cursor === "string" && record.next_cursor.length > 0 && record.next_cursor.length <= 4096)) &&
    typeof record.limitations === "string" && record.limitations.length > 0;
};

export function parseTopologyHistorySnapshotPage(value: unknown, limit = 50): TopologyHistorySnapshotPage {
  if (typeof value !== "object" || value === null) throw new Error("The topology history page is not an object.");
  const record = value as Record<string, unknown>;
  const keys = ["schema_version", "items", "limit", "as_of", "expires_at", "next_cursor", "limitations"];
  if (!pageEnvelope(record, keys, limit) || !Array.isArray(record.items) || record.items.length > limit || !record.items.every(snapshot)) {
    throw new Error("The topology history page is not a bounded authorized snapshot page.");
  }
  return value as TopologyHistorySnapshotPage;
}

const change = (value: unknown): value is TopologyHistoryChange => {
  if (typeof value !== "object" || value === null) return false;
  const record = value as Record<string, unknown>;
  if (Object.keys(record).length !== 6 || !id(record.profile_id) || !text(record.source_row_id, 128)) return false;
  if (!topologyHistoryChangeKinds.includes(record.kind as TopologyHistoryChangeKind)) return false;
  const beforeOK = record.before === null || row(record.before);
  const afterOK = record.after === null || row(record.after);
  if (!beforeOK || !afterOK || record.before === null && record.after === null) return false;
  return Array.isArray(record.changed_fields) && record.changed_fields.length <= 8 &&
    record.changed_fields.every((field: unknown) => text(field, 32));
};

export function parseTopologyHistoryComparePage(value: unknown, limit = 50): TopologyHistoryComparePage {
  if (typeof value !== "object" || value === null) throw new Error("The topology history comparison is not an object.");
  const record = value as Record<string, unknown>;
  const keys = ["schema_version", "from_snapshot", "to_snapshot", "items", "counts", "limit", "as_of", "expires_at", "next_cursor", "limitations"];
  if (!pageEnvelope(record, keys, limit) || !snapshot(record.from_snapshot) || !snapshot(record.to_snapshot) ||
    !Array.isArray(record.items) || record.items.length > limit || !record.items.every(change)) {
    throw new Error("The topology history comparison is not a bounded authorized comparison page.");
  }
  const counts = record.counts;
  if (typeof counts !== "object" || counts === null) throw new Error("The topology history comparison counts are missing.");
  const countRecord = counts as Record<string, unknown>;
  if (Object.keys(countRecord).length !== topologyHistoryChangeKinds.length ||
    !topologyHistoryChangeKinds.every(kind => Number.isInteger(countRecord[kind]) && (countRecord[kind] as number) >= 0)) {
    throw new Error("The topology history comparison counts are malformed.");
  }
  return value as TopologyHistoryComparePage;
}

export function topologyHistoryPageQuery(site: string, connectorID: string, cursor?: string | null): string {
  const query = new URLSearchParams();
  if (site !== "") query.set("site", site);
  if (connectorID !== "") query.set("connector_id", connectorID);
  query.set("limit", "50");
  if (cursor) query.set("cursor", cursor);
  return query.toString();
}

export function topologyHistoryCompareQuery(
  fromSnapshotID: string, toSnapshotID: string,
  site: string, connectorID: string, cursor?: string | null,
): string {
  const query = new URLSearchParams();
  if (site !== "") query.set("site", site);
  if (connectorID !== "") query.set("connector_id", connectorID);
  query.set("from_snapshot_id", fromSnapshotID);
  query.set("to_snapshot_id", toSnapshotID);
  query.set("limit", "50");
  if (cursor) query.set("cursor", cursor);
  return query.toString();
}
