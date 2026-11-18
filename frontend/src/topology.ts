// Reported neighbor evidence only. Layout positions and observation stubs are
// presentation; neither establishes cable, device, interface or health facts.
export const identityKinds = ["mac", "network_address", "local", "interface_name", "interface_alias", "port_component", "chassis_component"] as const;
export const chassisIdentityKinds = ["mac", "network_address", "local", "chassis_component"] as const;
export type Identity = { kind: typeof identityKinds[number]; value: string };
export type TopologyNode = { id: string; kind: "asset" | "unresolved"; label: string; asset_id?: string; site?: string };
export type RelationState = "one_sided" | "reciprocal" | "conflict" | "unresolved";
export type Freshness = "fresh" | "stale" | "unknown";
export type EvidenceReference = { batch_id: string; item_ordinal: number };
export type TopologyLink = {
  id: string; local_node_id: string; remote_node_id: string; protocol: "lldp" | "cdp";
  local_port: Identity; remote_port: Identity; remote_chassis: Identity;
  relation_state: RelationState; freshness: Freshness; complete: boolean;
  observed_at: string; received_at: string; ttl_seconds?: number; age_seconds?: number;
  evidence: EvidenceReference; corroboration?: EvidenceReference;
  resolution: "resolved" | "unresolved" | "ambiguous";
};
export type TopologyGraph = {
  generation_id: string; revision: number; as_of: string; expires_at: string;
  nodes: TopologyNode[]; links: TopologyLink[]; next_cursor: string | null;
  total: number; limitations: string[];
};
export type TopologyDetail = { generation_id: string; as_of: string; link: TopologyLink; nodes: TopologyNode[] };
export type TopologyProfile = {
  id: string; connector_id: string; observer_asset_id: string; site: string;
  name: string; reason: string; local_chassis: Identity[]; protocols: ("lldp" | "cdp")[];
  freshness_seconds: number; max_observation_age_seconds: number; profile_hash: string;
  state: "proposed" | "approved" | "revoked"; version: number; requested_by: string;
  approved_by?: string; created_at: string; approved_at?: string; revoked_at?: string;
  history: { action: "proposed" | "approved" | "revoked"; actor_id: string; at: string; reason: string }[];
};
export type ProfileProposal = Pick<TopologyProfile, "connector_id" | "observer_asset_id" | "name" | "reason" | "local_chassis" | "protocols" | "freshness_seconds" | "max_observation_age_seconds">;
export type TopologyObservation = {
  source_row_id: string; protocol: "lldp" | "cdp";
  local_chassis: Identity; local_port: Identity; remote_chassis: Identity; remote_port: Identity;
  ttl_seconds?: number; age_seconds?: number;
};
export type TopologyBatchOriginal = {
  schema_version: 1; batch_id: string; profile_hash: string; observed_at: string;
  complete: boolean; observations: TopologyObservation[];
};
export type TopologyBatch = {
  id: string; connector_id: string; observer_asset_id: string; site: string;
  observed_at: string; received_at: string; complete: boolean; item_count: number;
  profile_hash: string; payload_hash: string;
  receipt: { batch_id: string; received_at: string; accepted_count: number; profile_hash: string; payload_hash: string };
  original?: TopologyBatchOriginal;
};
export type TopologyFilters = { site: string; relation: RelationState | ""; freshness: Freshness | "" };
export type TopologyPosition = { cursor: string; previous: string[] };
export function nextTopologyPosition(position: TopologyPosition, graph: TopologyGraph): TopologyPosition {
  const current = position.cursor || graph.generation_id, next = graph.next_cursor;
  if (!current || !next || !graph.links.length || position.previous.length >= 999 || next === current || position.previous.includes(next)) throw new Error("The topology page cursor does not advance within the retained generation.");
  // generation_id is the server's signed offset-zero cursor. An omitted cursor
  // would create a new snapshot instead of rereading the first evidence page.
  return { cursor: next, previous: [...position.previous, current] };
}
export function previousTopologyPosition(position: TopologyPosition): TopologyPosition {
  if (!position.previous.length) throw new Error("There is no previous topology evidence page.");
  return { cursor: position.previous.at(-1)!, previous: position.previous.slice(0, -1) };
}
export const topologyZoomBounds = { min: .02, max: 4 };
export function boundTopologyZoom(value: number): number {
  if (!Number.isFinite(value)) throw new Error("The graph zoom must be finite.");
  return Math.max(topologyZoomBounds.min, Math.min(topologyZoomBounds.max, value));
}
export function fitTopologyZoom(bounds: { width: number; height: number }, viewport: { width: number; height: number }): number {
  if (![bounds.width, bounds.height, viewport.width, viewport.height].every(value => Number.isFinite(value) && value > 0)) throw new Error("The graph viewport must have positive finite dimensions.");
  return boundTopologyZoom(Math.min(viewport.width / bounds.width, viewport.height / bounds.height, 1));
}
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const hash = /^[0-9a-f]{64}$/i;
function object(input: unknown): Record<string, unknown> {
  if (!input || typeof input !== "object" || Array.isArray(input)) throw new Error("The topology response is malformed.");
  return input as Record<string, unknown>;
}
function text(input: unknown, bound = 4096): string {
  if (typeof input !== "string" || input.length > bound || input.includes("\0")) throw new Error("The topology response contains invalid text.");
  return input;
}
function id(input: unknown): string { const result = text(input, 36); if (!uuid.test(result)) throw new Error("The topology response contains an invalid identity."); return result; }
function sha(input: unknown): string { const result = text(input, 64); if (!hash.test(result)) throw new Error("The topology response contains an invalid digest."); return result; }
function integer(input: unknown, max: number, min = 0): number {
  if (!Number.isSafeInteger(input) || Number(input) < min || Number(input) > max) throw new Error("The topology response contains an invalid bound.");
  return Number(input);
}
function boolean(input: unknown): boolean { if (typeof input !== "boolean") throw new Error("The topology response omits observation completeness."); return input; }
function clock(input: unknown): string { const result = text(input, 64); if (!Number.isFinite(Date.parse(result))) throw new Error("The topology response contains an invalid clock."); return result; }
function choice<T extends string>(input: unknown, choices: readonly T[]): T {
  if (!choices.includes(input as T)) throw new Error("The topology response contains an unknown state.");
  return input as T;
}
function list(input: unknown, bound: number): unknown[] {
  if (!Array.isArray(input) || input.length > bound) throw new Error("The topology response contains an invalid collection.");
  return input;
}
export function parseIdentity(input: unknown): Identity {
  const row = object(input); return { kind: choice(row.kind, identityKinds), value: text(row.value, 256) };
}
function reference(input: unknown): EvidenceReference { const row = object(input); return { batch_id: id(row.batch_id), item_ordinal: integer(row.item_ordinal, 99) }; }
function parseNode(input: unknown): TopologyNode {
  const row = object(input), kind = choice(row.kind, ["asset", "unresolved"] as const);
  // A malformed hidden endpoint must not become an asset-open action.
  if (kind === "unresolved" && (row.asset_id || row.site)) throw new Error("An unresolved topology endpoint unexpectedly contains asset metadata.");
  return { id: text(row.id, 256), kind, label: text(row.label, 1024), ...(kind === "asset" ? { asset_id: id(row.asset_id), site: text(row.site, 256) } : {}) };
}
function parseLink(input: unknown): TopologyLink {
  const row = object(input);
  return {
    id: id(row.id), local_node_id: text(row.local_node_id, 256), remote_node_id: text(row.remote_node_id, 256), protocol: choice(row.protocol, ["lldp", "cdp"] as const),
    local_port: parseIdentity(row.local_port), remote_port: parseIdentity(row.remote_port), remote_chassis: parseIdentity(row.remote_chassis),
    relation_state: choice(row.relation_state, ["one_sided", "reciprocal", "conflict", "unresolved"] as const), freshness: choice(row.freshness, ["fresh", "stale", "unknown"] as const),
    complete: boolean(row.complete), observed_at: clock(row.observed_at), received_at: clock(row.received_at), evidence: reference(row.evidence),
    resolution: choice(row.resolution, ["resolved", "unresolved", "ambiguous"] as const),
    ...(row.ttl_seconds != null ? { ttl_seconds: integer(row.ttl_seconds, 604800) } : {}),
    ...(row.age_seconds != null ? { age_seconds: integer(row.age_seconds, 604800) } : {}),
    ...(row.corroboration ? { corroboration: reference(row.corroboration) } : {}),
  };
}
function validateEdges(nodes: TopologyNode[], links: TopologyLink[]) {
  const ids = new Set(nodes.map(node => node.id));
  if (ids.size !== nodes.length || new Set(links.map(link => link.id)).size !== links.length || links.some(link => !ids.has(link.local_node_id) || !ids.has(link.remote_node_id))) throw new Error("The topology response has inconsistent graph bindings.");
}
export function parseTopologyGraph(input: unknown, previous?: TopologyGraph): TopologyGraph {
  const row = object(input);
  const result: TopologyGraph = { generation_id: text(row.generation_id, 4096), revision: integer(row.revision, Number.MAX_SAFE_INTEGER), as_of: clock(row.as_of), expires_at: clock(row.expires_at), nodes: list(row.nodes, 2000).map(parseNode), links: list(row.links, 1000).map(parseLink), next_cursor: row.next_cursor == null || row.next_cursor === "" ? null : text(row.next_cursor, 4096), total: integer(row.total, 1000), limitations: typeof row.limitations === "string" ? [text(row.limitations, 4096)] : list(row.limitations, 32).map(item => text(item, 4096)) };
  validateEdges(result.nodes, result.links);
  if (result.links.length > result.total || result.links.length > 0 && !result.generation_id || Date.parse(result.expires_at) <= Date.parse(result.as_of)) throw new Error("The topology response has inconsistent generation bounds.");
  if (previous && (previous.generation_id !== result.generation_id || previous.revision !== result.revision || previous.as_of !== result.as_of || previous.expires_at !== result.expires_at || previous.total !== result.total)) throw new Error("The retained topology generation changed. Refresh to read a new generation.");
  return result;
}
export function parseTopologyDetail(input: unknown, graph: TopologyGraph, linkID: string): TopologyDetail {
  const row = object(input), result = { generation_id: text(row.generation_id, 4096), as_of: clock(row.as_of), link: parseLink(row.link), nodes: list(row.nodes, 2).map(parseNode) };
  validateEdges(result.nodes, [result.link]);
  if (result.generation_id !== graph.generation_id || result.as_of !== graph.as_of || result.link.id !== linkID) throw new Error("The topology detail does not belong to the selected generation.");
  return result;
}
export function parseTopologyProfile(input: unknown): TopologyProfile {
  const row = object(input);
  return { id: id(row.id), connector_id: id(row.connector_id), observer_asset_id: id(row.observer_asset_id), site: text(row.site, 256), name: text(row.name, 128), reason: text(row.reason), local_chassis: list(row.local_chassis, 8).map(parseIdentity), protocols: list(row.protocols, 2).map(item => choice(item, ["lldp", "cdp"] as const)), freshness_seconds: integer(row.freshness_seconds, 86400, 1), max_observation_age_seconds: integer(row.max_observation_age_seconds, 86400, 1), profile_hash: sha(row.profile_hash), state: choice(row.state, ["proposed", "approved", "revoked"] as const), version: integer(row.version, Number.MAX_SAFE_INTEGER, 1), requested_by: id(row.requested_by), created_at: clock(row.created_at), ...(row.approved_by ? { approved_by: id(row.approved_by) } : {}), ...(row.approved_at ? { approved_at: clock(row.approved_at) } : {}), ...(row.revoked_at ? { revoked_at: clock(row.revoked_at) } : {}), history: list(row.history ?? [], 3).map(item => { const entry = object(item); return { action: choice(entry.action, ["proposed", "approved", "revoked"] as const), actor_id: id(entry.actor_id), at: clock(entry.at), reason: text(entry.reason) }; }) };
}
export function parseTopologyProfiles(input: unknown): TopologyProfile[] { return list(object(input).items, 50).map(parseTopologyProfile); }
export function parseTopologyProfilePage(input: unknown): { items: TopologyProfile[]; total: number; next_cursor: string | null } {
  const row = object(input), items = parseTopologyProfiles(row);
  const total = integer(row.total, Number.MAX_SAFE_INTEGER);
  const next_cursor = row.next_cursor ? id(row.next_cursor) : null;
  if (items.length > total || next_cursor && (!items.length || next_cursor !== items.at(-1)?.id)) throw new Error("The topology profile page contains inconsistent bindings.");
  return { items, total, next_cursor };
}
export function parseTopologyBatch(input: unknown, expectedID?: string): TopologyBatch {
  const row = object(input), receipt = object(row.receipt);
  const result: TopologyBatch = { id: id(row.id), connector_id: id(row.connector_id), observer_asset_id: id(row.observer_asset_id), site: text(row.site, 256), observed_at: clock(row.observed_at), received_at: clock(row.received_at), complete: boolean(row.complete), item_count: integer(row.item_count, 100), profile_hash: sha(row.profile_hash), payload_hash: sha(row.payload_hash), receipt: { batch_id: id(receipt.batch_id), received_at: clock(receipt.received_at), accepted_count: integer(receipt.accepted_count, 100), profile_hash: sha(receipt.profile_hash), payload_hash: sha(receipt.payload_hash) } };
  if (expectedID && result.id !== expectedID || result.receipt.batch_id !== result.id || result.receipt.accepted_count !== result.item_count || result.receipt.received_at !== result.received_at || result.receipt.profile_hash !== result.profile_hash || result.receipt.payload_hash !== result.payload_hash) throw new Error("The retained topology receipt does not match its batch.");
  if (expectedID || row.original !== undefined) {
    const original = object(row.original);
    if (original.schema_version !== 1 || original.batch_id !== result.id || original.profile_hash !== result.profile_hash || original.complete !== result.complete || original.observed_at !== result.observed_at || list(original.observations, 100).length !== result.item_count) throw new Error("The topology original does not match its receipt.");
    const seen = new Set<string>();
    for (const input of original.observations as unknown[]) {
      const observation = object(input), sourceID = text(observation.source_row_id, 128);
      if (!sourceID.trim() || /[\u0000-\u001f\u007f-\u009f]/u.test(sourceID) || seen.has(sourceID)) throw new Error("The topology original contains an invalid or duplicate source row identity.");
      seen.add(sourceID);
      choice(observation.protocol, ["lldp", "cdp"] as const);
      for (const key of ["local_chassis", "local_port", "remote_chassis", "remote_port"] as const) {
        const identity = parseIdentity(observation[key]);
        if (!identity.value.trim() || /[\u0000-\u001f\u007f-\u009f]/u.test(identity.value) || key.endsWith("chassis") && !chassisIdentityKinds.includes(identity.kind as typeof chassisIdentityKinds[number])) throw new Error("The topology original contains an invalid typed identity.");
      }
      for (const key of ["ttl_seconds", "age_seconds"] as const) if (observation[key] !== undefined) integer(observation[key], 604800);
    }
    // Keep the authorized original JSON intact after validation. Displayed
    // source identities are source assertions, not proof of native provenance.
    result.original = original as TopologyBatchOriginal;
  }
  return result;
}
export function parseTopologyBatches(input: unknown): TopologyBatch[] { return list(object(input).items, 20).map(item => parseTopologyBatch(item)); }
export function topologyQuery(filters: TopologyFilters, cursor = ""): string {
  const query = new URLSearchParams({ limit: "50" });
  if (filters.site) query.set("site", filters.site);
  if (filters.relation) query.set("relation_state", filters.relation);
  if (filters.freshness) query.set("freshness", filters.freshness);
  if (cursor) query.set("cursor", cursor);
  return query.toString();
}
export const identityLabel = (identity: Identity) => `${identity.kind}: ${identity.value}`;
export const relationLabel = (state: RelationState) => ({ one_sided: "One-sided", reciprocal: "Reciprocal", conflict: "Conflict", unresolved: "Unresolved" })[state];
export function topologyLifetimeNote(ttl?: number, age?: number): string {
  if (ttl === 0) return "Reported TTL is zero; the server treats this advertisement lifetime as expired. This does not establish a device or link failure.";
  if (ttl === undefined || age === undefined) return "Missing TTL or observation age stays unknown. The server may still mark the observation stale when the approved profile freshness budget is exceeded.";
  return "TTL and age are source assertions. Server freshness also includes elapsed time since observation and the approved profile freshness budget; expiry does not establish a device or link failure.";
}
export function layoutTopology(nodes: TopologyNode[], links: TopologyLink[] = []): Map<string, { x: number; y: number }> {
  // Deterministic breadth-first tiers group reported connected components.
  // Layout never creates edges or assigns operational meaning to position.
  const sorted = [...nodes].sort((a, b) => a.id.localeCompare(b.id));
  const neighbors = new Map(sorted.map(node => [node.id, new Set<string>()]));
  for (const link of links) if (link.local_node_id !== link.remote_node_id && neighbors.has(link.local_node_id) && neighbors.has(link.remote_node_id)) {
    neighbors.get(link.local_node_id)!.add(link.remote_node_id); neighbors.get(link.remote_node_id)!.add(link.local_node_id);
  }
  const remaining = new Set(sorted.map(node => node.id)), positions = new Map<string, { x: number; y: number }>();
  let rowOffset = 0;
  while (remaining.size) {
    const root = [...remaining].sort((a, b) => neighbors.get(b)!.size - neighbors.get(a)!.size || a.localeCompare(b))[0];
    const tiers: string[][] = [[root]]; remaining.delete(root);
    for (let depth = 0; depth < tiers.length; depth++) {
      const next = new Set<string>();
      for (const id of tiers[depth]) for (const neighbor of neighbors.get(id)!) if (remaining.has(neighbor)) next.add(neighbor);
      const tier = [...next].sort();
      if (tier.length) { tier.forEach(id => remaining.delete(id)); tiers.push(tier); }
    }
    const height = Math.max(...tiers.map(tier => tier.length));
    tiers.forEach((tier, depth) => tier.forEach((id, index) => positions.set(id, { x: 120 + depth * 300, y: 75 + (rowOffset + index + (height - tier.length) / 2) * 140 })));
    rowOffset += height + 1;
  }
  return positions;
}

export const topologyLabelSize = { width: 152, height: 24 };
type Point = { x: number; y: number };
export type TopologyEdgeGeometry = { path: string; label: Point };
export function topologyGeometry(nodes: TopologyNode[], links: TopologyLink[]) {
  const positions = layoutTopology(nodes, links), edges = new Map<string, TopologyEdgeGeometry>();
  const groups = new Map<string, TopologyLink[]>(), points: Point[] = [];
  for (const point of positions.values()) points.push({ x: point.x - 92, y: point.y - 24 }, { x: point.x + 92, y: point.y + 24 });
  for (const link of links) {
    const key = JSON.stringify([link.local_node_id, link.remote_node_id].sort());
    const group = groups.get(key) || []; group.push(link); groups.set(key, group);
  }
  const addLabel = (label: Point) => points.push({ x: label.x - topologyLabelSize.width / 2, y: label.y - topologyLabelSize.height / 2 }, { x: label.x + topologyLabelSize.width / 2, y: label.y + topologyLabelSize.height / 2 });
  for (const group of groups.values()) {
    group.sort((a, b) => a.id < b.id ? -1 : a.id > b.id ? 1 : 0);
    const endpoints = [group[0].local_node_id, group[0].remote_node_id].sort();
    const first = positions.get(endpoints[0])!, second = positions.get(endpoints[1])!;
    if (endpoints[0] === endpoints[1]) {
      group.forEach((link, index) => {
        const radius = (60 + index * (topologyLabelSize.height + 10)) / 1.5;
        const label = { x: first.x, y: first.y - 1.5 * radius };
        const point = (t: number) => ({ x: first.x + 3 * radius * t * (1 - t) * (2 * t - 1), y: first.y - 6 * radius * t * (1 - t) });
        points.push(point((3 - Math.sqrt(3)) / 6), point((3 + Math.sqrt(3)) / 6), point(.5)); addLabel(label);
        edges.set(link.id, { path: `M${first.x},${first.y}C${first.x - radius},${first.y - 2 * radius} ${first.x + radius},${first.y - 2 * radius} ${first.x},${first.y}`, label });
      });
      continue;
    }
    const length = Math.hypot(second.x - first.x, second.y - first.y), normal = { x: -(second.y - first.y) / length, y: (second.x - first.x) / length };
    // Axis-aligned labels need either horizontal or vertical clearance. Use
    // the actual SVG dimensions rather than recycling two lanes by parity.
    const step = Math.min(Math.abs(normal.x) > 1e-9 ? (topologyLabelSize.width + 10) / Math.abs(normal.x) : Infinity, Math.abs(normal.y) > 1e-9 ? (topologyLabelSize.height + 10) / Math.abs(normal.y) : Infinity);
    const startOffset = Math.max(46, step / 2 + 4);
    group.forEach((link, index) => {
      const start = positions.get(link.local_node_id)!, end = positions.get(link.remote_node_id)!;
      const offset = (index % 2 ? 1 : -1) * (startOffset + Math.floor(index / 2) * step);
      const middle = { x: (start.x + end.x) / 2, y: (start.y + end.y) / 2 };
      const control = { x: middle.x + normal.x * offset * 2, y: middle.y + normal.y * offset * 2 };
      const label = { x: middle.x + normal.x * offset, y: middle.y + normal.y * offset };
      const evaluate = (t: number) => ({ x: (1 - t) ** 2 * start.x + 2 * (1 - t) * t * control.x + t ** 2 * end.x, y: (1 - t) ** 2 * start.y + 2 * (1 - t) * t * control.y + t ** 2 * end.y });
      const tx = (start.x - control.x) / (start.x - 2 * control.x + end.x), ty = (start.y - control.y) / (start.y - 2 * control.y + end.y);
      points.push(evaluate(0), evaluate(1)); for (const t of [tx, ty]) if (Number.isFinite(t) && t > 0 && t < 1) points.push(evaluate(t)); addLabel(label);
      edges.set(link.id, { path: `M${start.x},${start.y}Q${control.x},${control.y} ${end.x},${end.y}`, label });
    });
  }
  const minX = Math.min(0, ...points.map(point => point.x)) - 24, minY = Math.min(0, ...points.map(point => point.y)) - 24;
  const maxX = Math.max(496, ...points.map(point => point.x)) + 24, maxY = Math.max(276, ...points.map(point => point.y)) + 24;
  return { positions, edges, bounds: { x: minX, y: minY, width: maxX - minX, height: maxY - minY } };
}
