import { useEffect, useRef, useState, type FormEvent } from "react";
import { dateLabel, request, type Entity, type Membership, type User } from "./api";
import { TopologyOriginal } from "./TopologyPanel";
import { chassisIdentityKinds, identityLabel, parseTopologyBatch, parseTopologyBatches, parseTopologyProfile, parseTopologyProfilePage, type Identity, type ProfileProposal, type TopologyBatch, type TopologyProfile } from "./topology";

type Mutation = { kind: "propose" | "approve" | "revoke"; path: string; key: string; body: ProfileProposal | { reason: string }; version?: number; profile?: TopologyProfile };
export function TopologySources({ base, user, member, authorityKey, assets, connectors, revalidateKey, onChanged }: {
  base: string; user: User; member: Membership; authorityKey: string; assets: Entity[]; connectors: Entity[]; revalidateKey: string; onChanged: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [profiles, setProfiles] = useState<TopologyProfile[]>([]);
  const [profileError, setProfileError] = useState("");
  const [reading, setReading] = useState(false);
  const [epoch, setEpoch] = useState(0);
  const [profileCursor, setProfileCursor] = useState("");
  const [profilePage, setProfilePage] = useState(1);
  const [profileTotal, setProfileTotal] = useState(0);
  const [profileNext, setProfileNext] = useState<string | null>(null);
  const [aliases, setAliases] = useState<Identity[]>([{ kind: "mac", value: "" }]);
  const [selectedConnector, setSelectedConnector] = useState("");
  const [selectedAsset, setSelectedAsset] = useState("");
  const [confirmation, setConfirmation] = useState<{ profile: TopologyProfile; action: "approve" | "revoke" } | null>(null);
  const [attempt, setAttempt] = useState<Mutation | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [status, setStatus] = useState("");
  const [sourceFilter, setSourceFilter] = useState("");
  const [batches, setBatches] = useState<TopologyBatch[]>([]);
  const [batchesError, setBatchesError] = useState("");
  const [batchesBusy, setBatchesBusy] = useState(false);
  const [batchID, setBatchID] = useState("");
  const [original, setOriginal] = useState<TopologyBatch | null>(null);
  const [originalError, setOriginalError] = useState("");
  const mounted = useRef(true), submitting = useRef(false);
  const scope = `${base}:${authorityKey}:${user.csrf_token}`;
  const current = useRef(scope); current.current = scope;
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
  const canPropose = member.state === "active" && ["engineer", "lead", "admin"].includes(member.role);
  const canApprove = member.state === "active" && ["lead", "admin"].includes(member.role);
  const frozen = busy || attempt !== null;
  function refreshSources() { setProfileCursor(""); setProfilePage(1); setEpoch(value => value + 1); }
  useEffect(() => {
    setProfiles([]); setProfileError(""); setProfileNext(null); setProfileTotal(0);
    if (!open) return;
    const controller = new AbortController(); setReading(true);
    request<unknown>(`${base}/topology/profiles${profileCursor ? `?cursor=${encodeURIComponent(profileCursor)}` : ""}`, { signal: controller.signal })
      .then(response => { if (!controller.signal.aborted && current.current === scope) { const page = parseTopologyProfilePage(response); setProfiles(page.items); setProfileTotal(page.total); setProfileNext(page.next_cursor); } })
      .catch(cause => { if (!controller.signal.aborted && current.current === scope) setProfileError((cause as Error).message); })
      .finally(() => { if (!controller.signal.aborted && current.current === scope) setReading(false); });
    return () => controller.abort();
  }, [base, scope, epoch, open, profileCursor, revalidateKey]);
  useEffect(() => {
    setBatches([]); setBatchesError(""); setBatchID(""); setOriginal(null);
    if (!open) return;
    const controller = new AbortController(); setBatchesBusy(true);
    request<unknown>(`${base}/topology/batches${sourceFilter ? `?connector_id=${encodeURIComponent(sourceFilter)}` : ""}`, { signal: controller.signal })
      .then(response => { if (!controller.signal.aborted && current.current === scope) setBatches(parseTopologyBatches(response)); })
      .catch(cause => { if (!controller.signal.aborted && current.current === scope) setBatchesError((cause as Error).message); })
      .finally(() => { if (!controller.signal.aborted && current.current === scope) setBatchesBusy(false); });
    return () => controller.abort();
  }, [base, scope, epoch, open, sourceFilter, revalidateKey]);
  useEffect(() => {
    setOriginal(null); setOriginalError("");
    if (!batchID) return;
    const controller = new AbortController();
    request<unknown>(`${base}/topology/batches/${encodeURIComponent(batchID)}`, { signal: controller.signal })
      .then(response => { if (!controller.signal.aborted && current.current === scope) setOriginal(parseTopologyBatch(response, batchID)); })
      .catch(cause => { if (!controller.signal.aborted && current.current === scope) setOriginalError((cause as Error).message); });
    return () => controller.abort();
  }, [base, scope, batchID, revalidateKey]);
  async function mutate(next: Mutation) {
    if (submitting.current) return;
    submitting.current = true; setAttempt(next); setBusy(true); setError(""); setStatus("");
    let confirmed = false;
    try {
      const response = await request<unknown>(next.path, { method: "POST", body: next.body, csrf: user.csrf_token, idempotencyKey: next.key, version: next.version });
      if (!mounted.current || current.current !== scope) return;
      const profile = parseTopologyProfile(response);
      if (next.kind === "propose") {
        const body = next.body as ProfileProposal;
        if (profile.state !== "proposed" || profile.requested_by !== user.id || profile.connector_id !== body.connector_id || profile.observer_asset_id !== body.observer_asset_id || profile.name !== body.name || profile.reason !== body.reason || profile.freshness_seconds !== body.freshness_seconds || profile.max_observation_age_seconds !== body.max_observation_age_seconds || JSON.stringify(profile.local_chassis) !== JSON.stringify(body.local_chassis) || JSON.stringify(profile.protocols) !== JSON.stringify(body.protocols)) throw new Error("The response did not establish the submitted profile proposal.");
      } else if (profile.id !== next.profile?.id || profile.state !== (next.kind === "approve" ? "approved" : "revoked") || profile.version <= (next.version || 0) || profile.profile_hash !== next.profile?.profile_hash) throw new Error("The response did not establish the requested profile transition.");
      confirmed = true; setAttempt(null); setConfirmation(null); setAliases([{ kind: "mac", value: "" }]); setSelectedConnector(""); setSelectedAsset("");
      setStatus(`Profile ${next.kind === "propose" ? "proposal recorded; independent approval is required before ingestion" : next.kind === "approve" ? "approval recorded" : "revocation recorded"}.`);
      refreshSources(); onChanged();
    } catch (cause) {
      if (mounted.current && current.current === scope) setError(`${(cause as Error).message} The exact submitted review and identity are retained for retry; inspect current profiles if the outcome is uncertain.`);
    } finally {
      submitting.current = false;
      if (mounted.current) {
        setBusy(false);
        if (!confirmed && current.current !== scope) setError("The session changed while the review was pending. Inspect current profiles before retrying; the exact submitted review is retained.");
      }
    }
  }
  function propose(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (submitting.current) return;
    if (attempt) { void mutate(attempt); return; }
    const data = new FormData(event.currentTarget);
    const body: ProfileProposal = { connector_id: selectedConnector, observer_asset_id: selectedAsset, name: String(data.get("name") || ""), reason: String(data.get("reason") || ""), local_chassis: aliases.map(alias => ({ ...alias })), protocols: data.getAll("protocol").map(item => item as "lldp" | "cdp"), freshness_seconds: Number(data.get("freshness")), max_observation_age_seconds: Number(data.get("age")) };
    if (!body.protocols.length || aliases.some(alias => !alias.value || alias.kind === "mac" && !/^(?:[0-9a-f]{2}:){5}[0-9a-f]{2}$/.test(alias.value)) || new Set(aliases.map(identityLabel)).size !== aliases.length) { setError("Choose at least one protocol and unique exact chassis identities. MAC values require six lowercase colon-separated octets."); return; }
    const connector = connectors.find(row => row.id === body.connector_id), asset = assets.find(row => row.id === body.observer_asset_id);
    if (!connector || !asset || connector.site !== asset.site || asset.connector_id !== connector.id) { setError("The current connector and observer asset must belong to the same authorized site."); return; }
    void mutate({ kind: "propose", path: `${base}/topology/profiles`, key: crypto.randomUUID(), body: structuredClone(body) });
  }
  function transition(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (submitting.current) return;
    if (attempt) { void mutate(attempt); return; }
    if (!confirmation) return;
    const reason = String(new FormData(event.currentTarget).get("reason") || "");
    void mutate({ kind: confirmation.action, path: `${base}/topology/profiles/${confirmation.profile.id}/${confirmation.action}`, key: crypto.randomUUID(), body: { reason }, version: confirmation.profile.version, profile: { ...confirmation.profile } });
  }
  return <details className="topology-sources" open={open} onToggle={event => setOpen(event.currentTarget.open)} aria-busy={busy}>
    <summary>Source profiles and retained batches</summary><p>Bind one approved inventory observer to exact typed chassis aliases. A different authorized reviewer must approve the profile. This controls reported-neighbor admission; it does not perform device acquisition or configuration changes.</p>
    {status && <p role="status" className="context-note">{status}</p>}
    {error && <p role="alert" className="form-error">{error}</p>}
    {profileError && <p role="alert" className="form-error">{status ? "The profile operation was recorded, but the current profile list could not be read. " : ""}{profileError}</p>}
    <button className="button" disabled={busy || reading} onClick={refreshSources}>Refresh source records</button>
    {reading && <p role="status">Reading current source profiles…</p>}
    {!reading && !profileError && !profiles.length && <p>No approved or proposed topology profiles are visible in the current scope.</p>}
    <ul className="topology-profile-list">{profiles.map(profile => <li key={profile.id}><div><strong>{profile.name}</strong><span>{profile.state} · version {profile.version} · {profile.site}</span></div><dl><dt>Observer</dt><dd>{assets.find(row => row.id === profile.observer_asset_id)?.name || profile.observer_asset_id}</dd><dt>Source connector</dt><dd>{connectors.find(row => row.id === profile.connector_id)?.name || profile.connector_id}</dd><dt>Chassis authority</dt><dd>{profile.local_chassis.map(identityLabel).join("; ")}</dd><dt>Profile digest</dt><dd className="technical-value" dir="ltr">{profile.profile_hash}</dd><dt>Protocols / freshness budget</dt><dd>{profile.protocols.join(", ").toUpperCase()} · {profile.freshness_seconds}s · max observation age {profile.max_observation_age_seconds}s</dd><dt>Review reason</dt><dd>{profile.reason}</dd><dt>Requested by</dt><dd className="technical-value" dir="ltr">{profile.requested_by} · {dateLabel(profile.created_at)}</dd>{profile.approved_by && <><dt>Approved by</dt><dd className="technical-value" dir="ltr">{profile.approved_by} · {dateLabel(profile.approved_at)}</dd></>}</dl>
      {!!profile.history.length && <details><summary>Profile review history</summary><ol>{profile.history.map((entry, index) => <li key={index}><strong>{entry.action}</strong> · {dateLabel(entry.at)} · <bdi dir="ltr" className="technical-value">{entry.actor_id}</bdi><p>{entry.reason}</p></li>)}</ol></details>}
      {profile.state === "approved" && <TopologyNativeIntake profile={profile} />}
      {profile.state === "proposed" && canApprove && <button className="button" disabled={frozen || profile.requested_by === user.id} onClick={() => { setConfirmation({ profile, action: "approve" }); setError(""); setStatus(""); }}>Review approval for {profile.name}</button>}
      {profile.state === "proposed" && profile.requested_by === user.id && <p>Independent approval required; you requested this profile.</p>}
      {profile.state !== "revoked" && canApprove && <button className="button danger" disabled={frozen} onClick={() => { setConfirmation({ profile, action: "revoke" }); setError(""); setStatus(""); }}>Review revocation for {profile.name}</button>}
    </li>)}</ul>
    {!profileError && !reading && <div className="topology-pagination"><span>Profile page {profilePage} · {profiles.length} of {profileTotal} currently visible records</span><button className="button" disabled={!profileNext || frozen} onClick={() => { setProfileCursor(profileNext!); setProfilePage(value => value + 1); setConfirmation(null); }}>Next profile page</button><span>Approval is a retained governance state; admission checks current source and credential usability.</span></div>}
    {confirmation && <form className="topology-confirmation" onSubmit={transition} aria-label={`${confirmation.action === "approve" ? "Approve" : "Revoke"} topology profile`}><h3>{confirmation.action === "approve" ? "Approve" : "Revoke"} {confirmation.profile.name}</h3><p>Version {confirmation.profile.version}. {confirmation.action === "approve" ? "Confirm the connector, observer, exact identities and collection budgets above. The server rechecks independent current authority." : "Revocation stops this profile from admitting or authorizing current graph evidence. Originals and history remain retained."}</p><fieldset disabled={frozen}><label>Profile transition reason<textarea name="reason" required maxLength={4000} rows={3} /></label></fieldset><button className="button primary" disabled={busy}>{busy ? "Recording profile transition…" : attempt ? "Retry same profile review" : `Confirm ${confirmation.action}`}</button>{!attempt && <button className="button" type="button" disabled={busy} onClick={() => setConfirmation(null)}>Cancel review</button>}</form>}
    {canPropose && !confirmation && <form className="topology-proposal" onSubmit={propose} aria-label="Propose topology source profile"><h3>Propose an observer profile</h3><fieldset disabled={frozen}>
      <div className="topology-form-grid"><label>Profile name<input name="name" required maxLength={128} /></label><label>Source connector<select aria-label="Source connector" required value={selectedConnector} onChange={event => { setSelectedConnector(event.target.value); setSelectedAsset(""); }}><option value="">Choose authorized connector</option>{connectors.map(row => <option key={row.id} value={row.id}>{row.name || row.id} · {row.site}</option>)}</select></label><label>Observer asset<select aria-label="Observer asset" required value={selectedAsset} onChange={event => setSelectedAsset(event.target.value)}><option value="">Choose approved inventory asset</option>{assets.filter(row => !selectedConnector || row.site === connectors.find(item => item.id === selectedConnector)?.site && row.connector_id === selectedConnector).map(row => <option key={row.id} value={row.id}>{row.name || row.id} · {row.site}</option>)}</select></label><label>Freshness budget (seconds)<input name="freshness" type="number" min={1} max={86400} step={1} required defaultValue={300} /></label><label>Maximum observation age (seconds)<input name="age" type="number" min={1} max={86400} step={1} required defaultValue={3600} /></label></div>
      <fieldset><legend>Allowed reported-neighbor protocols</legend><label className="topology-checkbox"><input type="checkbox" name="protocol" value="lldp" defaultChecked /> LLDP</label><label className="topology-checkbox"><input type="checkbox" name="protocol" value="cdp" /> CDP</label></fieldset>
      <fieldset><legend>Exact local chassis aliases ({aliases.length} / 8)</legend><p>Identity types and values are exact; MAC uses lowercase colon-separated octets. Names, addresses and interface numbers are not inferred.</p>{aliases.map((alias, index) => <div className="topology-alias" key={index}><label>Chassis type {index + 1}<select aria-label={`Chassis type ${index + 1}`} value={alias.kind} onChange={event => setAliases(items => items.map((item, n) => n === index ? { ...item, kind: event.target.value as Identity["kind"] } : item))}>{chassisIdentityKinds.map(kind => <option key={kind}>{kind}</option>)}</select></label><label>Chassis value {index + 1}<input required maxLength={256} value={alias.value} onChange={event => setAliases(items => items.map((item, n) => n === index ? { ...item, value: event.target.value } : item))} /></label><button type="button" className="button" disabled={aliases.length === 1} onClick={() => setAliases(items => items.filter((_, n) => n !== index))}>Remove alias {index + 1}</button></div>)}<button className="button" type="button" disabled={aliases.length >= 8} onClick={() => setAliases(items => [...items, { kind: "local", value: "" }])}>Add chassis alias</button></fieldset>
      <label>Profile proposal reason<textarea name="reason" required maxLength={4000} rows={3} /></label></fieldset><button className="button primary" disabled={busy}>{busy ? "Recording profile proposal…" : attempt ? "Retry same profile review" : "Record profile proposal"}</button></form>}
    {attempt && !busy && <button className="button" onClick={() => { setAttempt(null); setConfirmation(null); setError("Local pending review released. The previous operation may have committed; refresh and inspect profiles before creating a new review."); refreshSources(); }}>Release pending review and inspect profiles</button>}
    <h3>Retained observation batches</h3><label>Batch source filter<select aria-label="Batch source filter" value={sourceFilter} onChange={event => setSourceFilter(event.target.value)}><option value="">All authorized sources</option>{connectors.map(row => <option key={row.id} value={row.id}>{row.name || row.id}</option>)}</select></label>
    {batchesError && <p role="alert" className="form-error">{batchesError}</p>}
    {batchesBusy && <p role="status">Reading retained observation batches…</p>}
    {!batchesBusy && !batchesError && !batches.length && <p>No retained batches are visible for this source filter.</p>}
    <p>Up to 20 recent admitted batches. Retained originals require current source and observer authorization.</p><ul className="topology-batch-list">{batches.map(batch => <li key={batch.id}><button className="button" onClick={() => setBatchID(batch.id)}>Inspect batch {batch.id}</button><span>{batch.item_count} observations · {batch.complete ? "Complete" : "Incomplete"} · {dateLabel(batch.observed_at)}</span></li>)}</ul>
    {batchID && !original && !originalError && <p role="status">Reading admitted original…</p>}{originalError && <p role="alert" className="form-error">{originalError}</p>}{original && <TopologyOriginal batch={original} />}
  </details>;
}

export function TopologyNativeIntake({ profile }: { profile: TopologyProfile }) {
  return <details className="topology-native-intake" aria-label={`Native intake guidance for ${profile.name}`}>
    <summary>Passive collector intake values</summary>
    <p>Use this retained profile binding when preparing the Linux passive neighbor collector's protected local configuration. Approval is historical; delivery rechecks current workspace, source, observer, profile and credential authority.</p>
    <p>Native batch time is the end of the collection window. Reported age accounts for local holding time since frame receipt; it is not a remote device clock or cache age.</p>
    <dl><dt>Connector ID</dt><dd><bdi className="technical-value" dir="ltr">{profile.connector_id}</bdi></dd><dt>Observer asset ID</dt><dd><bdi className="technical-value" dir="ltr">{profile.observer_asset_id}</bdi></dd><dt>Profile ID / governance version</dt><dd><bdi className="technical-value" dir="ltr">{profile.id}</bdi> / {profile.version}</dd><dt>Profile digest</dt><dd><bdi className="technical-value" dir="ltr">{profile.profile_hash}</bdi></dd><dt>Site binding</dt><dd>{profile.site}</dd><dt>Exact local chassis aliases</dt><dd>{profile.local_chassis.map(alias => <div key={identityLabel(alias)}><bdi className="technical-value" dir="ltr">{identityLabel(alias)}</bdi></div>)}</dd><dt>Allowed reported protocols</dt><dd>{profile.protocols.map(protocol => protocol.toUpperCase()).join(", ")}</dd><dt>Freshness / admission age budgets</dt><dd>{profile.freshness_seconds}s / {profile.max_observation_age_seconds}s</dd></dl>
    <ol><li>Follow the installed operator runbook <code>docs/TOPOLOGY_NATIVE_CAPTURE.md</code>. Bind the capture interface and typed local port explicitly, using one exact local chassis alias from this profile; host interface names and remote port names do not establish that mapping.</li><li>On the approved collector host, <code>noc-neighbor-capture capture</code> queues a bounded passive window using the protected configuration; <code>drain</code> retries retained bytes and <code>status</code> reports local spool metadata. Keep credentials, TLS trust and raw frame provenance in the protected local configuration/spool. The console does not start host capture or receive collector secrets.</li><li>Review retained receipts and original rows here after delivery. Passive windows remain incomplete; no advertisement or an expired TTL does not establish neighbor absence or a device failure.</li></ol>
  </details>;
}
