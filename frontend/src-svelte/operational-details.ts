import type { Entity } from "./api";

type Data = Record<string, unknown>;
const object = (value: unknown): value is Data => !!value && typeof value === "object" && !Array.isArray(value);
const positive = (value: unknown): value is number => Number.isSafeInteger(value) && Number(value) > 0;
const timestamp = (value: unknown): value is string => typeof value === "string" && Number.isFinite(Date.parse(value));
const identifier = (value: unknown): value is string => typeof value === "string" && value.length > 0;
function uniqueRows(value: unknown, limit: number): value is Data[] {
  if (!Array.isArray(value) || value.length > limit) return false;
  const ids = new Set<string>();
  return value.every(row => {
    if (!object(row) || !identifier(row.id) || ids.has(row.id)) return false;
    ids.add(row.id);
    return true;
  });
}

export type AssetServiceLink = Entity & {
  asset_id: string; service_id: string; service_name: string;
  component: Data; scope_conflict: boolean; catalog_qualification_current: boolean;
};
export type AssetRelationshipPage = {
  as_of: string; items: AssetServiceLink[]; next_cursor: string; scope_limited: boolean; definition: string;
};

// serviceRelationships, service_context.go: each page is authorized against both parents.
export function parseAssetRelationships(value: unknown, assetID: string): AssetRelationshipPage {
  if (!object(value) || !timestamp(value.as_of) || typeof value.next_cursor !== "string" ||
      typeof value.scope_limited !== "boolean" || typeof value.definition !== "string" ||
      !uniqueRows(value.items, 50) || !value.items.every(row => positive(row.version) &&
        row.asset_id === assetID && identifier(row.service_id) && typeof row.service_name === "string" &&
        object(row.component) && row.component.id === assetID && typeof row.scope_conflict === "boolean" &&
        typeof row.catalog_qualification_current === "boolean")) {
    throw new Error("The relationship response is malformed or belongs to another asset; dependencies remain unknown.");
  }
  return value as AssetRelationshipPage;
}

export type CoordinationEntry = Data & {
  id: string; incident_id: string; incident_version: number; action: string; author: string; at: string;
};
export type IncidentCoordination = {
  incident_id: string; incident_version: number; major: Data; workstreams: Entity[];
  items: CoordinationEntry[]; next_cursor: string; as_of: string;
};

// incidentCoordination, major_incidents.go: major/workstreams/items are distinct evidence.
export function parseIncidentCoordination(value: unknown, incident: Pick<Entity, "id" | "version">): IncidentCoordination {
  if (!object(value) || value.incident_id !== incident.id || !positive(value.incident_version) ||
      value.incident_version < incident.version || !timestamp(value.as_of) || !object(value.major) ||
      typeof value.next_cursor !== "string" || (value.next_cursor !== "" && !/^[1-9]\d*$/.test(value.next_cursor)) ||
      !uniqueRows(value.workstreams, 200) || !value.workstreams.every(row => positive(row.version) && row.incident_id === incident.id) ||
      !uniqueRows(value.items, 200) || !value.items.every(row => row.incident_id === incident.id &&
        positive(row.incident_version) && row.incident_version <= Number(value.incident_version) &&
        typeof row.action === "string" && typeof row.author === "string" && timestamp(row.at))) {
    throw new Error("The coordination response is malformed, stale or belongs to another incident; command evidence remains unknown.");
  }
  return value as IncidentCoordination;
}
