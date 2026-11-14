import type { SentinelAgent } from "./sentinelEvidence";

export const SOFTWARE_PACKAGE_LIMIT = 16384;
export const SOFTWARE_HISTORY_LIMIT = 16;
const uuid = /^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$/;
const digest = /^[a-f0-9]{64}$/;
export const softwareRecord = (value: unknown): value is Record<string, unknown> => typeof value === "object" && value !== null && !Array.isArray(value);
export const softwareText = (value: unknown, limit: number, empty = false): value is string => typeof value === "string" && (empty || value.length > 0) && new TextEncoder().encode(value).length <= limit && !/[\u0000\r\n]/.test(value);
export const softwareID = (value: unknown): value is string => typeof value === "string" && uuid.test(value);
export const softwareDigest = (value: unknown): value is string => typeof value === "string" && digest.test(value);
export const softwareCount = (value: unknown, maximum: number, minimum = 0): value is number => Number.isSafeInteger(value) && (value as number) >= minimum && (value as number) <= maximum;
export const softwareClock = (value: unknown): value is string => typeof value === "string" && /^\d{4}-\d{2}-\d{2}T/.test(value) && Number.isFinite(Date.parse(value));

export type SentinelSoftwarePackage = { manager: string; name: string; architecture: string; version: string; status: string };
export type SentinelSoftwareScope = Pick<SentinelAgent, "id" | "workspace_id" | "asset_id" | "site">;
export type SentinelSoftwareSummary = {
  id: string; workspace_id: string; agent_id: string; asset_id: string; site: string; version: number;
  observed_at: string; received_at: string; manager: "dpkg"; source_generation: string;
  collection_state: "complete" | "partial" | "unavailable"; reason?: string;
  sha256: string; package_count: number; state: "pending" | "published" | "stale" | "quarantined";
  config_revision: string; config_sha256: string; configuration_proposed_by: string; configuration_approved_by: string;
  reviewed_by?: string; reviewed_at?: string;
};
export type SentinelSoftwareSnapshot = SentinelSoftwareSummary & { packages: SentinelSoftwarePackage[] };
export type SentinelSoftwareList = {
  workspace_id: string; agent_id: string; asset_id: string; site: string;
  snapshots: SentinelSoftwareSummary[]; published_snapshot_id: string; limitations: string;
};
export type SentinelSoftwareDelta = {
  basis_snapshot_id: string; state: "available" | "not_available";
  added: SentinelSoftwarePackage[]; changed: { before: SentinelSoftwarePackage; after: SentinelSoftwarePackage }[];
  absent: SentinelSoftwarePackage[]; reason?: string;
};
export type SentinelSoftwareDetail = { snapshot: SentinelSoftwareSnapshot; delta: SentinelSoftwareDelta; published_snapshot_id?: string };
const revision = (value: unknown): value is string => typeof value === "string" && /^[1-9][0-9]{0,19}$/.test(value) && BigInt(value) <= 18446744073709551615n;
const optionalReason = (value: unknown) => value === undefined || softwareText(value, 256, true);
const optionalID = (value: unknown) => value === "" || softwareID(value);

// Package versions remain opaque exact strings. Identity and display ordering
// never infer newer/older software, vulnerability, support or compliance.
export function softwarePackageKey(value: SentinelSoftwarePackage): string {
  return JSON.stringify([value.manager, value.name, value.architecture]);
}
export function softwarePackageCurrent(value: unknown, manager?: string): value is SentinelSoftwarePackage {
  return softwareRecord(value) && value.manager === "dpkg" && (manager === undefined || value.manager === manager) && typeof value.name === "string" && /^[a-z0-9][a-z0-9+.-]{0,255}$/.test(value.name) && typeof value.architecture === "string" && /^[a-z0-9][a-z0-9-]{0,63}$/.test(value.architecture) && typeof value.version === "string" && /^[0-9][A-Za-z0-9.+:~_-]{0,255}$/.test(value.version) && value.status === "installed";
}
export function softwarePackagesCurrent(value: unknown, manager?: string): value is SentinelSoftwarePackage[] {
  if (!Array.isArray(value) || value.length > SOFTWARE_PACKAGE_LIMIT || !value.every(row => softwarePackageCurrent(row, manager))) return false;
  return new Set(value.map(softwarePackageKey)).size === value.length;
}
export function softwareScopeCurrent(value: unknown, scope: SentinelSoftwareScope): value is Record<string, unknown> {
  return softwareRecord(value) && value.workspace_id === scope.workspace_id && value.agent_id === scope.id && value.asset_id === scope.asset_id && value.site === scope.site;
}
export function softwareSummaryCurrent(value: unknown, scope: SentinelSoftwareScope): value is SentinelSoftwareSummary {
  if (!softwareScopeCurrent(value, scope) || !softwareID(value.id) || !softwareCount(value.version, Number.MAX_SAFE_INTEGER, 1) || !softwareClock(value.observed_at) || !softwareClock(value.received_at) || value.manager !== "dpkg" || !["complete", "partial", "unavailable"].includes(String(value.collection_state)) || !optionalReason(value.reason) || !softwareDigest(value.sha256) || !softwareCount(value.package_count, SOFTWARE_PACKAGE_LIMIT) || !["pending", "published", "stale", "quarantined"].includes(String(value.state)) || !revision(value.config_revision) || !softwareDigest(value.config_sha256) || !softwareID(value.configuration_proposed_by) || !softwareID(value.configuration_approved_by) || value.configuration_proposed_by === value.configuration_approved_by) return false;
  if (value.collection_state === "complete" ? !softwareDigest(value.source_generation) : value.source_generation !== "" && !softwareDigest(value.source_generation)) return false;
  if (value.collection_state === "complete" ? value.reason !== undefined && value.reason !== "" : typeof value.reason !== "string" || !/^[a-z][a-z0-9_]{0,127}$/.test(value.reason)) return false;
  if (value.collection_state === "unavailable" && value.package_count !== 0) return false;
  const reviewed = value.reviewed_by !== undefined || value.reviewed_at !== undefined;
  if (reviewed && (!softwareID(value.reviewed_by) || !softwareClock(value.reviewed_at) || value.reviewed_by === value.configuration_proposed_by || value.reviewed_by === value.configuration_approved_by)) return false;
  return value.state !== "published" || reviewed && value.collection_state === "complete";
}
export function softwareListCurrent(value: unknown, scope: SentinelSoftwareScope): value is SentinelSoftwareList {
  if (!softwareScopeCurrent(value, scope) || !Array.isArray(value.snapshots) || value.snapshots.length > SOFTWARE_HISTORY_LIMIT || !value.snapshots.every(row => softwareSummaryCurrent(row, scope) && !Object.hasOwn(row, "packages")) || !optionalID(value.published_snapshot_id) || !softwareText(value.limitations, 4096, true)) return false;
  if (new Set(value.snapshots.map(row => row.id)).size !== value.snapshots.length) return false;
  const published = value.snapshots.find(row => row.id === value.published_snapshot_id);
  return published === undefined || published.state === "published";
}
export function softwareDeltaCurrent(value: unknown, snapshot: SentinelSoftwareSnapshot): value is SentinelSoftwareDelta {
  if (!softwareRecord(value) || !optionalID(value.basis_snapshot_id) || value.basis_snapshot_id === snapshot.id || !["available", "not_available"].includes(String(value.state)) || !optionalReason(value.reason) || !softwarePackagesCurrent(value.added, snapshot.manager) || !softwarePackagesCurrent(value.absent, snapshot.manager) || !Array.isArray(value.changed) || value.changed.length > SOFTWARE_PACKAGE_LIMIT) return false;
  const current = new Map(snapshot.packages.map(row => [softwarePackageKey(row), row]));
  if (!value.changed.every(row => softwareRecord(row) && softwarePackageCurrent(row.before, snapshot.manager) && softwarePackageCurrent(row.after, snapshot.manager) && softwarePackageKey(row.before) === softwarePackageKey(row.after) && row.before.version !== row.after.version)) return false;
  if (value.state === "not_available") return value.added.length === 0 && value.changed.length === 0 && value.absent.length === 0;
  if (snapshot.collection_state !== "complete") return false;
  const changed = value.changed as { before: SentinelSoftwarePackage; after: SentinelSoftwarePackage }[];
  if (value.added.length + changed.length > snapshot.package_count || !value.added.every(row => current.get(softwarePackageKey(row))?.version === row.version) || !changed.every(row => current.get(softwarePackageKey(row.after))?.version === row.after.version) || !value.absent.every(row => !current.has(softwarePackageKey(row)))) return false;
  const identities = [...value.added, ...value.absent, ...changed.map(row => row.after)].map(softwarePackageKey);
  if (new Set(identities).size !== identities.length) return false;
  // A first complete observation can establish the initial reviewed projection.
  // Its added rows must be the entire snapshot, with no invented prior state.
  return value.basis_snapshot_id !== "" || value.added.length === snapshot.package_count && changed.length === 0 && value.absent.length === 0;
}
export function softwareDetailCurrent(value: unknown, scope: SentinelSoftwareScope, expected?: SentinelSoftwareSummary): value is SentinelSoftwareDetail {
  if (!softwareRecord(value) || !softwareSummaryCurrent(value.snapshot, scope)) return false;
  const snapshot = value.snapshot as SentinelSoftwareSnapshot;
  if (!softwarePackagesCurrent(snapshot.packages, snapshot.manager) || snapshot.packages.length !== snapshot.package_count) return false;
  if (expected && (snapshot.id !== expected.id || snapshot.version < expected.version || ["sha256", "observed_at", "received_at", "manager", "source_generation", "collection_state", "reason", "package_count", "config_revision", "config_sha256", "configuration_proposed_by", "configuration_approved_by"].some(key => snapshot[key as keyof SentinelSoftwareSummary] !== expected[key as keyof SentinelSoftwareSummary]))) return false;
  return (value.published_snapshot_id === undefined || optionalID(value.published_snapshot_id)) && softwareDeltaCurrent(value.delta, snapshot);
}
export function softwareCanPublish(snapshot: SentinelSoftwareSummary, agent: SentinelAgent, actorId: string, canApprove: boolean): boolean {
  return canApprove && agent.state === "active" && snapshot.state === "pending" && snapshot.collection_state === "complete" && snapshot.config_revision === agent.desired_config_revision && snapshot.config_sha256 === agent.desired_config_sha256 && actorId !== snapshot.configuration_proposed_by && actorId !== snapshot.configuration_approved_by;
}
export function filterSoftwarePackages(packages: SentinelSoftwarePackage[], query: string, status = ""): SentinelSoftwarePackage[] {
  const normalized = query.trim().toLocaleLowerCase();
  return packages.filter(row => (!status || row.status === status) && (!normalized || [row.name, row.architecture, row.version, row.status].some(value => value.toLocaleLowerCase().includes(normalized))))
    .sort((a, b) => a.name.localeCompare(b.name) || a.architecture.localeCompare(b.architecture) || a.manager.localeCompare(b.manager));
}
export function softwarePackagePage(packages: SentinelSoftwarePackage[], requestedPage: number, size = 50) {
  const boundedSize = [25, 50, 100].includes(size) ? size : 50;
  const pages = Math.max(1, Math.ceil(packages.length / boundedSize));
  const page = Number.isSafeInteger(requestedPage) ? Math.max(1, Math.min(pages, requestedPage)) : 1;
  const start = (page - 1) * boundedSize;
  return { page, pages, size: boundedSize, total: packages.length, first: packages.length ? start + 1 : 0, last: Math.min(start + boundedSize, packages.length), items: packages.slice(start, start + boundedSize) };
}
