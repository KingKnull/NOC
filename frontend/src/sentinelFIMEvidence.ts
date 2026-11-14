import type { SentinelAgent } from "./sentinelEvidence";
import { softwareClock, softwareCount, softwareDigest, softwareID, softwareRecord, softwareText, type SentinelSoftwareScope } from "./sentinelSoftwareEvidence";

export const FIM_ENTRY_LIMIT = 256;
export const FIM_HISTORY_LIMIT = 16;
export type FIMEntry = {
  id: string; path: string; state: "present" | "missing" | "unreadable" | "unstable" | "unsupported"; reason?: string;
  parent_device: string; parent_inode: string; device: string; inode: string; size: string; uid: string; gid: string; link_count: string;
  mode: string; modified_at: string; changed_at: string; sha256: string;
};
export type FIMSummary = {
  id: string; workspace_id: string; agent_id: string; asset_id: string; site: string; version: number;
  observed_at: string; received_at: string; hash_algorithm: "sha256"; source_generation: string; policy_sha256: string;
  collection_state: "complete" | "partial" | "unavailable"; reason?: string; sha256: string; file_count: number;
  state: "pending" | "baselined"; config_revision: string; config_sha256: string;
  configuration_proposed_by: string; configuration_approved_by: string; reviewed_by?: string; reviewed_at?: string;
};
export type FIMSnapshot = FIMSummary & { files: FIMEntry[] };
export type FIMChangeKind = "created" | "missing" | "replaced" | "content_changed" | "metadata_changed";
export type FIMChange = { id: string; path: string; kinds: FIMChangeKind[]; before: FIMEntry; after: FIMEntry };
export type FIMComparison = { baseline_snapshot_id: string; state: "available" | "not_available"; reason?: string; changes: FIMChange[] };
export type FIMDetail = { snapshot: FIMSnapshot; comparison: FIMComparison; baseline_snapshot_id?: string };
export type FIMList = { workspace_id: string; agent_id: string; asset_id: string; site: string; snapshots: FIMSummary[]; baseline_snapshot_id: string; limitations: string };
const uint = (value: unknown, maximum = 18446744073709551615n): value is string => typeof value === "string" && /^(0|[1-9][0-9]{0,19})$/.test(value) && BigInt(value) <= maximum;
const revision = (value: unknown): value is string => uint(value) && value !== "0";
const optionalID = (value: unknown) => value === "" || softwareID(value);
const reasonCode = (value: unknown) => typeof value === "string" && /^[a-z][a-z0-9_]{0,127}$/.test(value);
const optionalReason = (value: unknown) => value === undefined || value === "" || reasonCode(value);
const entryMetadata = ["device", "inode", "size", "uid", "gid", "link_count", "mode", "modified_at", "changed_at", "sha256"] as const;
const emptyMetadata = (row: Record<string, unknown>) => entryMetadata.every(key => row[key] === "");
function fimTimestamp(value: unknown): value is string {
  if (typeof value !== "string") return false;
  const match = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.([0-9]{1,9}))?Z$/.exec(value);
  if (!match || match[7]?.endsWith("0")) return false;
  const [year, month, day, hour, minute, second] = match.slice(1, 7).map(Number);
  const leap = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0);
  return year >= 1 && month >= 1 && month <= 12 && day >= 1 && day <= [31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31][month - 1] && hour <= 23 && minute <= 59 && second <= 59;
}
function presentMetadata(row: Record<string, unknown>): boolean {
  return uint(row.device) && revision(row.link_count) && revision(row.inode) && uint(row.size, 9223372036854775807n) && uint(row.uid, 4294967295n) && uint(row.gid, 4294967295n) && typeof row.mode === "string" && /^[0-7]{4}$/.test(row.mode) && fimTimestamp(row.modified_at) && fimTimestamp(row.changed_at) && softwareDigest(row.sha256);
}
export function fimEntryCurrent(value: unknown): value is FIMEntry {
  if (!softwareRecord(value) || typeof value.id !== "string" || !/^[a-z][a-z0-9_.-]{0,63}$/.test(value.id) || !softwareText(value.path, 1024) || !value.path.startsWith("/") || value.path === "/" || value.path.endsWith("/") || /[\u0000-\u001f\u007f-\u009f]/.test(value.path) || value.path.split("/").slice(1).some(part => part === "" || part === "." || part === "..") || /^\/(proc|sys|dev)(\/|$)/.test(value.path) || !["present", "missing", "unreadable", "unstable", "unsupported"].includes(String(value.state)) || !optionalReason(value.reason)) return false;
  const parent = uint(value.parent_device) && revision(value.parent_inode);
  if (!parent && (value.parent_device !== "" || value.parent_inode !== "")) return false;
  if (value.state === "present") return parent && presentMetadata(value) && (value.reason === undefined || value.reason === "");
  if (value.state === "missing") return parent && emptyMetadata(value) && (value.reason === undefined || value.reason === "");
  if (!reasonCode(value.reason)) return false;
  return emptyMetadata(value);
}
export function fimEntriesCurrent(value: unknown): value is FIMEntry[] {
  return Array.isArray(value) && value.length <= FIM_ENTRY_LIMIT && value.every(fimEntryCurrent) && new Set(value.map(row => row.id)).size === value.length && new Set(value.map(row => row.path)).size === value.length;
}
export function fimScopeCurrent(value: unknown, scope: SentinelSoftwareScope): value is Record<string, unknown> {
  return softwareRecord(value) && value.workspace_id === scope.workspace_id && value.agent_id === scope.id && value.asset_id === scope.asset_id && value.site === scope.site;
}
export function fimSummaryCurrent(value: unknown, scope: SentinelSoftwareScope): value is FIMSummary {
  if (!fimScopeCurrent(value, scope) || !softwareID(value.id) || !softwareCount(value.version, Number.MAX_SAFE_INTEGER, 1) || !softwareClock(value.observed_at) || !softwareClock(value.received_at) || value.hash_algorithm !== "sha256" || !softwareDigest(value.policy_sha256) || !softwareDigest(value.sha256) || !softwareCount(value.file_count, FIM_ENTRY_LIMIT) || !["complete", "partial", "unavailable"].includes(String(value.collection_state)) || !["pending", "baselined"].includes(String(value.state)) || !optionalReason(value.reason) || !revision(value.config_revision) || !softwareDigest(value.config_sha256) || !softwareID(value.configuration_proposed_by) || !softwareID(value.configuration_approved_by) || value.configuration_proposed_by === value.configuration_approved_by) return false;
  if (value.collection_state === "complete" ? !softwareDigest(value.source_generation) || value.reason !== undefined && value.reason !== "" : value.source_generation !== "" && !softwareDigest(value.source_generation) || !reasonCode(value.reason)) return false;
  if (value.collection_state === "complete" && value.file_count === 0) return false;
  const reviewed = value.reviewed_by !== undefined || value.reviewed_at !== undefined;
  if (reviewed && (!softwareID(value.reviewed_by) || !softwareClock(value.reviewed_at) || value.reviewed_by === value.configuration_proposed_by || value.reviewed_by === value.configuration_approved_by)) return false;
  return value.state !== "baselined" || reviewed && value.collection_state === "complete";
}
export function fimListCurrent(value: unknown, scope: SentinelSoftwareScope): value is FIMList {
  if (!fimScopeCurrent(value, scope) || !Array.isArray(value.snapshots) || value.snapshots.length > FIM_HISTORY_LIMIT || !value.snapshots.every(row => fimSummaryCurrent(row, scope) && !Object.hasOwn(row, "files")) || new Set(value.snapshots.map(row => row.id)).size !== value.snapshots.length || !optionalID(value.baseline_snapshot_id) || !softwareText(value.limitations, 4096, true)) return false;
  const baseline = value.snapshots.find(row => row.id === value.baseline_snapshot_id);
  return baseline === undefined || baseline.state === "baselined";
}
const sameEntry = (left: FIMEntry, right: FIMEntry) => ["id", "path", "state", "reason", "parent_device", "parent_inode", ...entryMetadata].every(key => left[key as keyof FIMEntry] === right[key as keyof FIMEntry]);
export function fimSameFiles(left: FIMEntry[], right: FIMEntry[]): boolean {
  const originals = new Map(left.map(row => [row.id, row]));
  return left.length === right.length && right.every(row => { const original = originals.get(row.id); return original !== undefined && sameEntry(original, row); });
}
export function fimComparisonCurrent(value: unknown, snapshot: FIMSnapshot): value is FIMComparison {
  if (!softwareRecord(value) || !optionalID(value.baseline_snapshot_id) || value.baseline_snapshot_id === snapshot.id || !Array.isArray(value.changes) || value.changes.length > FIM_ENTRY_LIMIT || !["available", "not_available"].includes(String(value.state))) return false;
  if (value.state === "not_available") return value.changes.length === 0 && ["baseline_missing", "incomplete_snapshot", "scope_changed", "parent_changed"].includes(String(value.reason)) && (value.reason !== "baseline_missing" || value.baseline_snapshot_id === "");
  if (!softwareID(value.baseline_snapshot_id) || snapshot.collection_state !== "complete" || value.reason !== undefined && value.reason !== "") return false;
  const entries = new Map(snapshot.files.map(row => [row.id, row]));
  const ids = new Set<string>();
  return value.changes.every(change => {
    if (!softwareRecord(change) || typeof change.id !== "string" || ids.has(change.id) || !Array.isArray(change.kinds) || change.kinds.length < 1 || change.kinds.length > 5 || new Set(change.kinds).size !== change.kinds.length || !change.kinds.every(kind => ["created", "missing", "replaced", "content_changed", "metadata_changed"].includes(String(kind))) || !fimEntryCurrent(change.before) || !fimEntryCurrent(change.after)) return false;
    const before = change.before, after = change.after, retained = entries.get(change.id);
    if (change.id !== before.id || change.id !== after.id || change.path !== before.path || change.path !== after.path || !retained || !sameEntry(after, retained) || before.parent_device !== after.parent_device || before.parent_inode !== after.parent_inode || !["present", "missing"].includes(before.state) || !["present", "missing"].includes(after.state)) return false;
    ids.add(change.id);
    const expected: string[] = [];
    if (before.state === "missing" && after.state === "present") expected.push("created");
    else if (before.state === "present" && after.state === "missing") expected.push("missing");
    else if (before.state === "present" && after.state === "present") {
      if (before.device !== after.device || before.inode !== after.inode) expected.push("replaced");
      if (before.sha256 !== after.sha256) expected.push("content_changed");
      if (["size", "uid", "gid", "link_count", "mode", "modified_at", "changed_at"].some(key => before[key as keyof FIMEntry] !== after[key as keyof FIMEntry])) expected.push("metadata_changed");
    }
    const kinds = change.kinds;
    return expected.length === kinds.length && expected.every(kind => kinds.includes(kind));
  });
}
export function fimDetailCurrent(value: unknown, scope: SentinelSoftwareScope, expected?: FIMSummary): value is FIMDetail {
  if (!softwareRecord(value) || !fimSummaryCurrent(value.snapshot, scope)) return false;
  const snapshot = value.snapshot as FIMSnapshot;
  if (!fimEntriesCurrent(snapshot.files) || snapshot.files.length !== snapshot.file_count) return false;
  const usable = snapshot.files.filter(row => row.state === "present" || row.state === "missing").length;
  if (snapshot.collection_state === "complete" ? usable !== snapshot.files.length : snapshot.collection_state === "unavailable" ? usable !== 0 : usable === 0 || usable === snapshot.files.length) return false;
  if (expected && (snapshot.id !== expected.id || snapshot.version < expected.version || ["observed_at", "received_at", "hash_algorithm", "source_generation", "policy_sha256", "collection_state", "reason", "sha256", "file_count", "config_revision", "config_sha256", "configuration_proposed_by", "configuration_approved_by"].some(key => snapshot[key as keyof FIMSummary] !== expected[key as keyof FIMSummary]))) return false;
  return (value.baseline_snapshot_id === undefined || optionalID(value.baseline_snapshot_id)) && fimComparisonCurrent(value.comparison, snapshot);
}
export function fimCanBaseline(snapshot: FIMSummary, agent: SentinelAgent, actorId: string, canApprove: boolean): boolean {
  return canApprove && agent.state === "active" && snapshot.state === "pending" && snapshot.collection_state === "complete" && snapshot.config_revision === agent.desired_config_revision && snapshot.config_sha256 === agent.desired_config_sha256 && actorId !== snapshot.configuration_proposed_by && actorId !== snapshot.configuration_approved_by;
}
export function filterFIMEntries(entries: FIMEntry[], query: string, state = ""): FIMEntry[] {
  const normalized = query.trim().toLocaleLowerCase();
  return entries.filter(row => (!state || row.state === state) && (!normalized || [row.path, row.id, row.state, row.reason || "", row.sha256, row.uid, row.gid, row.mode].some(value => value.toLocaleLowerCase().includes(normalized)))).sort((a, b) => a.path.localeCompare(b.path) || a.id.localeCompare(b.id));
}
export function fimEntryPage(entries: FIMEntry[], requested: number, size = 25) {
  const boundedSize = [25, 50, 100].includes(size) ? size : 25, pages = Math.max(1, Math.ceil(entries.length / boundedSize));
  const page = Number.isSafeInteger(requested) ? Math.max(1, Math.min(pages, requested)) : 1, start = (page - 1) * boundedSize;
  return { page, pages, size: boundedSize, total: entries.length, first: entries.length ? start + 1 : 0, last: Math.min(start + boundedSize, entries.length), items: entries.slice(start, start + boundedSize) };
}
