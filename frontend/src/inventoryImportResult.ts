export type ReviewedInventoryDevice = {
  candidate_id: string;
  version: number;
  name: string;
  ip: string;
  type: string;
  owner: string;
  service: string;
};
export type InventoryReview = ReviewedInventoryDevice & { site: string };
export type InventoryImportAttempt = {
  key: string;
  body: { items: ReviewedInventoryDevice[]; reason: string };
  // Retained review context only; never sent as an unrecognised API field.
  sites: Record<string, string>;
};
export type InventoryImportResult = {
  imported: number;
  completed_at: string;
  items: { candidate_id: string; candidate_version: number; asset_id: string; site: string }[];
};

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const positiveVersion = (value: unknown): value is number => Number.isSafeInteger(value) && (value as number) > 0 && (value as number) < Number.MAX_SAFE_INTEGER;
const bounded = (value: string, bytes: number, required = false) => (!required || !!value.trim()) && !value.includes("\0") && new TextEncoder().encode(value).length <= bytes;
const invalid = () => new Error("The response did not establish the complete import of the submitted devices.");
function record(value: unknown): Record<string, unknown> {
  if (!value || typeof value !== "object" || Array.isArray(value)) throw invalid();
  return value as Record<string, unknown>;
}

export function createInventoryImportAttempt(reviews: InventoryReview[], reason: string, key: string): InventoryImportAttempt {
  if (!reviews.length || reviews.length > 50 || !key.trim() || !bounded(key, 128) || !bounded(reason, 4000, true) ||
      new Set(reviews.map(item => item.candidate_id)).size !== reviews.length || reviews.some(item => !uuid.test(item.candidate_id) || !positiveVersion(item.version) ||
        !bounded(item.name, 256, true) || !bounded(item.ip, 45) || !bounded(item.type, 128, true) || !bounded(item.owner, 256, true) || !bounded(item.service, 256) || !item.site)) {
    throw new Error("Review 1–50 unique current device versions, their name, type, accountable owner and a bounded batch reason.");
  }
  return {
    key,
    body: { items: reviews.map(({ candidate_id, version, name, ip, type, owner, service }) => ({ candidate_id, version, name, ip, type, owner, service })), reason },
    sites: Object.fromEntries(reviews.map(item => [item.candidate_id, item.site])),
  };
}

// The existing endpoint is atomic, including cached replay: every original
// candidate binding is returned, or the request fails. A bare success/count,
// partial cohort or changed version/site cannot release a possibly committed
// attempt. Ignore extra fields rather than importing untrusted record bodies.
export function parseInventoryImportResult(value: unknown, attempt: InventoryImportAttempt): InventoryImportResult {
  const result = record(value);
  const count = attempt.body.items.length;
  if (count < 1 || count > 50 || result.imported !== count || !Array.isArray(result.items) || result.items.length !== count ||
      typeof result.completed_at !== "string" || !/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,9})?Z$/.test(result.completed_at)) throw invalid();
  const completed = new Date(result.completed_at);
  if (!Number.isFinite(completed.getTime()) || completed.toISOString().slice(0, 19) !== result.completed_at.slice(0, 19)) throw invalid();
  const expected = new Map(attempt.body.items.map(item => [item.candidate_id, item.version]));
  if (expected.size !== count) throw invalid();
  const assets = new Set<string>();
  const items: InventoryImportResult["items"] = result.items.map(value => {
    const item = record(value);
    if (typeof item.candidate_id !== "string" || !expected.has(item.candidate_id) ||
        !Number.isSafeInteger(item.candidate_version) || item.candidate_version !== expected.get(item.candidate_id)! + 1 ||
        typeof item.asset_id !== "string" || !uuid.test(item.asset_id) || assets.has(item.asset_id) ||
        typeof item.site !== "string" || !item.site || item.site !== attempt.sites[item.candidate_id]) throw invalid();
    expected.delete(item.candidate_id);
    assets.add(item.asset_id);
    return { candidate_id: item.candidate_id, candidate_version: item.candidate_version as number, asset_id: item.asset_id, site: item.site };
  });
  return { imported: count, completed_at: result.completed_at, items };
}
