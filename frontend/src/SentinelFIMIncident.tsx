import { useEffect, useRef, useState } from "react";
import { request, type Entity, generateId } from "./api";
import type { FIMDetail } from "./sentinelFIMEvidence";
import { softwareClock, softwareCount, softwareDigest, softwareID, softwareRecord } from "./sentinelSoftwareEvidence";

export type FIMIncidentRequest = { expected_version: number; basis_snapshot_id: string; summary: string; priority: string; reason: string };
type FIMIncidentReference = { format: string; workspace_id: string; agent_id: string; asset_id: string; site: string; snapshot_id: string; snapshot_version: number; snapshot_sha256: string; basis_snapshot_id: string; basis_sha256: string; policy_sha256: string; changed_path_count: number; reviewed_by: string; reviewed_at: string; baseline_reviewed_by: string; observed_at: string; basis_observed_at: string; request_sha256: string; scope: string };
export function fimIncidentReference(value: unknown): value is FIMIncidentReference {
  return softwareRecord(value) && value.format === "aether/sentinel-fim-incident/v1" && ["workspace_id", "agent_id", "asset_id", "snapshot_id", "basis_snapshot_id", "reviewed_by", "baseline_reviewed_by"].every(key => softwareID(value[key])) && value.snapshot_id !== value.basis_snapshot_id && ["snapshot_sha256", "basis_sha256", "policy_sha256", "request_sha256"].every(key => softwareDigest(value[key])) && ["reviewed_at", "observed_at", "basis_observed_at"].every(key => softwareClock(value[key])) && softwareCount(value.snapshot_version, Number.MAX_SAFE_INTEGER, 1) && softwareCount(value.changed_path_count, 256, 1) && typeof value.site === "string" && value.site.length > 0 && value.site.length <= 128 && typeof value.scope === "string" && value.scope.length <= 512;
}
export function fimIncidentReply(value: unknown, detail: FIMDetail, body: FIMIncidentRequest, actorId: string): value is { incident: Entity; reference: FIMIncidentReference; replayed: boolean } {
  if (!softwareRecord(value) || typeof value.replayed !== "boolean" || !softwareRecord(value.incident) || !softwareID(value.incident.id) || !softwareCount(value.incident.version, Number.MAX_SAFE_INTEGER, 1) || !fimIncidentReference(value.reference)) return false;
  const ref = value.reference, snapshot = detail.snapshot, incident = value.incident;
  return ref.workspace_id === snapshot.workspace_id && ref.agent_id === snapshot.agent_id && ref.asset_id === snapshot.asset_id && ref.site === snapshot.site && ref.snapshot_id === snapshot.id && ref.snapshot_version === body.expected_version && ref.snapshot_sha256 === snapshot.sha256 && ref.basis_snapshot_id === body.basis_snapshot_id && ref.policy_sha256 === snapshot.policy_sha256 && ref.changed_path_count === detail.comparison.changes.length && ref.reviewed_by === actorId && ref.observed_at === snapshot.observed_at && incident.site === snapshot.site && fimIncidentReference(incident.sentinel_fim_reference) && Object.entries(ref).every(([key, field]) => (incident.sentinel_fim_reference as unknown as Record<string, unknown>)[key] === field);
}
export function SentinelFIMIncident({ detail, endpoint, actorId, csrf, permitted, authorityKey }: { detail: FIMDetail; endpoint: string; actorId: string; csrf: string; permitted: boolean; authorityKey: string }) {
  return <FIMIncidentForm key={`${authorityKey}:${actorId}:${permitted}:${endpoint}:${detail.snapshot.id}:${detail.snapshot.version}:${detail.comparison.baseline_snapshot_id}`} {...{detail, endpoint, actorId, csrf, permitted}} />;
}
function FIMIncidentForm({ detail, endpoint, actorId, csrf, permitted }: Omit<Parameters<typeof SentinelFIMIncident>[0], "authorityKey">) {
  const [summary, setSummary] = useState("File integrity observations require investigation"), [priority, setPriority] = useState("P3"), [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false), [error, setError] = useState(""), [result, setResult] = useState<{id: string; number: string} | null>(null);
  const [pending, setPending] = useState<{ key: string; body: FIMIncidentRequest } | null>(null);
  const mounted = useRef(true), lock = useRef(false);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
  const eligible = permitted && detail.comparison.state === "available" && detail.comparison.changes.length > 0;
  async function create() {
    if (lock.current || !eligible || result || !summary.trim() || !reason.trim()) return;
    const attempt = pending || { key: generateId(), body: { expected_version: detail.snapshot.version, basis_snapshot_id: detail.comparison.baseline_snapshot_id, summary: summary.trim(), priority, reason: reason.trim() } };
    lock.current = true; setBusy(true); setError(""); setPending(attempt);
    try {
      const value = await request<unknown>(`${endpoint}/${detail.snapshot.id}/incidents`, { method: "POST", csrf, idempotencyKey: attempt.key, body: attempt.body });
      if (!mounted.current) return;
      if (!fimIncidentReply(value, detail, attempt.body, actorId)) throw new Error("The incident reply did not match the selected file comparison.");
      setResult({ id: value.incident.id, number: String(value.incident.number || "Incident") }); setPending(null);
    } catch (cause) { if (mounted.current) setError(`${(cause as Error).message} The request may have committed. Retry sends the same key and comparison; do not open another request until the outcome is checked.`); }
    finally { lock.current = false; if (mounted.current) setBusy(false); }
  }
  if (!permitted) return null;
  return <section className="sentinel-evidence" aria-label="File comparison incident review">
    <h5>Investigate these file observations</h5>
    <p>An incident records your investigation decision and references retained hashes and metadata. It does not approve a new baseline, identify an actor, acquire file contents or send a notification.</p>
    {!eligible ? <p>A complete comparison with at least one change and a reviewed baseline is required.</p> : result ? <p role="status">{result.number} recorded for this comparison. <a href={`?${new URLSearchParams({workspace: detail.snapshot.workspace_id, view: "incidents", record: result.id})}`}>Open incident</a></p> : <form className="sentinel-form" onSubmit={event => {event.preventDefault(); void create();}}>
      <label>Investigation summary<input required maxLength={256} value={summary} disabled={busy || Boolean(pending)} onChange={event => setSummary(event.target.value)} /></label>
      <label>Investigation priority<select value={priority} disabled={busy || Boolean(pending)} onChange={event => setPriority(event.target.value)}>{["P1", "P2", "P3", "P4"].map(value => <option key={value}>{value}</option>)}</select></label>
      <label>Investigation reason<textarea required maxLength={4000} value={reason} disabled={busy || Boolean(pending)} onChange={event => setReason(event.target.value)} /></label>
      {error && <p className="inline-error" role="alert">{error}</p>}
      <button className="button primary" disabled={busy || !summary.trim() || !reason.trim()}>{busy ? "Checking incident outcome…" : pending ? "Retry exact incident request" : "Open investigation incident"}</button>
    </form>}
  </section>;
}

export function SentinelFIMIncidentSource({ value }: { value: unknown }) {
  if (!fimIncidentReference(value)) return null;
  return <section className="detail-section" aria-label="Retained file comparison source"><h3>File integrity source</h3><p>This incident was explicitly opened from {value.changed_path_count} changed file observations. The source contains hashes and metadata; it does not prove an attributed cause or preserve file contents.</p><dl className="detail-facts"><div><dt>Native agent</dt><dd><code>{value.agent_id}</code></dd></div><div><dt>Observation / original SHA-256</dt><dd><code style={{overflowWrap:"anywhere"}}>{value.snapshot_id}<br />{value.snapshot_sha256}</code></dd></div><div><dt>Reviewed basis / original SHA-256</dt><dd><code style={{overflowWrap:"anywhere"}}>{value.basis_snapshot_id}<br />{value.basis_sha256}</code></dd></div></dl></section>;
}
