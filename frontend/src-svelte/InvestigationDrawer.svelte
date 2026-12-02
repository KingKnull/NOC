<script lang="ts">
  import { onMount, onDestroy, untrack } from "svelte";
  import { formatTime, label, request, type Entity } from "./api";

  type Props = {
    entity: Entity; kind?: string; base?: string; csrf?: string; canWrite?: boolean;
    onClose?: () => void; onChanged?: () => Promise<void>;
  };
  let { entity, kind = "alerts", base = "", csrf = "", canWrite = false,
    onClose = () => undefined, onChanged = async () => undefined }: Props = $props();

  type ResponseContext = { workspace_id?: string; workspace_state?: string; record_id?: string; record_version?: number; as_of?: string; owner?: { id?: string; name?: string; status?: string }; can_assign?: boolean; can_claim_self?: boolean; eligible_members?: { items?: Array<{ id: string; name: string; role?: string }>; more_available?: boolean }; groups?: Record<string, { total?: number; items?: Entity[]; more_available?: boolean }>; measurement_note?: string };
  let detail = $state.raw<Entity>(untrack(() => entity));
  let context = $state.raw<ResponseContext | null>(null);
  let loading = $state(true);
  let error = $state("");
  let action = $state(untrack(() => kind === "alerts" ? "acknowledge" : "transition"));
  let targetState = $state("investigating");
  let owner = $state("");
  let reason = $state("");
  let audience = $state("operational");
  let busy = $state(false);
  let actionMessage = $state("");
  let actionError = $state("");
  let pending = $state.raw<{ path: string; body: Record<string, unknown>; version: number; key: string } | null>(null);
  let dialog: HTMLDialogElement;
  const read = new AbortController();
  onDestroy(() => read.abort());

  let current = $derived(detail.id === entity.id && detail.version === entity.version);
  let members = $derived(context?.eligible_members?.items || []);
  let writeAllowed = $derived(canWrite && context?.workspace_state === "active" && current);

  onMount(() => {
    const previous = document.activeElement;
    dialog.showModal();
    void load();
    return () => { dialog.close(); if (previous instanceof HTMLElement && previous.isConnected) previous.focus(); };
  });

  async function load() {
    loading = true; error = ""; actionError = ""; context = null;
    try {
      const record = await request<Entity>(`${base}/${kind}/${encodeURIComponent(entity.id)}`, { signal: read.signal, cache: "no-store" });
      if (read.signal.aborted) return;
      if (!record || record.id !== entity.id || !Number.isSafeInteger(record.version) || record.version < 1) throw new Error("The detail response does not match the selected record.");
      detail = record;
      if (kind === "alerts" || kind === "incidents") {
        const response = await request<ResponseContext>(`${base}/${kind}/${encodeURIComponent(entity.id)}/response`, { signal: read.signal, cache: "no-store" });
        if (read.signal.aborted) return;
        if (!response || response.record_id !== detail.id) throw new Error("Response context does not match this record.");
        if (response.record_version !== detail.version) throw new Error("Response context is stale. Refresh the record before acting.");
        context = response;
      }
    } catch (cause) { if (!read.signal.aborted) error = cause instanceof Error ? cause.message : "The investigation read failed."; }
    finally { if (!read.signal.aborted) loading = false; }
  }

  function key() { const bytes = new Uint8Array(16); crypto.getRandomValues(bytes); return [...bytes].map((value) => value.toString(16).padStart(2, "0")).join(""); }

  async function submitAction() {
    if (!writeAllowed || busy || (!pending && !reason.trim())) return;
    busy = true; actionError = ""; actionMessage = "";
    let body: Record<string, unknown> = { reason: reason.trim() };
    if (action === "assign-owner") body = { owner_id: owner, reason: reason.trim() };
    if (action === "transition") body = { state: targetState, evidence: reason.trim() };
    if (action === "note") body = { body: reason.trim(), audience };
    pending ||= { path: `${base}/${kind}/${encodeURIComponent(detail.id)}/${action}`, body, version: detail.version, key: key() };
    const submission = pending;
    try {
      const result = await request<Entity>(submission.path, { method: "POST", body: submission.body, csrf, version: submission.version, idempotencyKey: submission.key, signal: read.signal });
      if (read.signal.aborted) return;
      if (!result || result.id !== entity.id || !Number.isSafeInteger(result.version) || result.version <= submission.version) throw new Error("The API did not confirm the submitted record revision.");
      detail = result; pending = null;
      actionMessage = `${action.replaceAll("-", " ")} recorded. Refreshing current evidence.`;
      reason = "";
      await load();
    } catch (cause) { if (!read.signal.aborted) actionError = `${cause instanceof Error ? cause.message : "The action outcome is unconfirmed."} ${pending ? "The exact submission is retained for retry while this drawer stays open." : ""}`; }
    finally { if (!read.signal.aborted) busy = false; }
  }
</script>

<div class="drawer-backdrop" role="presentation" onclick={onClose} onkeydown={(event) => event.key === "Escape" && onClose()}>
  <dialog bind:this={dialog} oncancel={(event) => { event.preventDefault(); onClose(); }} class="drawer investigation-drawer" aria-label="Record investigation" onclick={(event) => event.stopPropagation()} onkeydown={(event) => event.stopPropagation()}>
    <button class="drawer-close" aria-label="Close investigation" onclick={onClose}>×</button>
    <p class="eyebrow">{kind.toUpperCase()} / INVESTIGATION</p>
    <h2>{label(detail.name || detail.summary || detail.asset_name || detail.id)}</h2>
    <span class={`state ${detail.severity === "critical" || detail.state === "firing" ? "critical" : detail.state === "degraded" ? "warning" : "unknown"}`}>{label(detail.state || detail.severity)}</span>
    {#if loading}<div class="loading-panel drawer-loading" aria-busy="true"><div class="spinner"></div><strong>Reading current evidence…</strong></div>
    {:else if error}<div class="notice error" role="alert"><strong>Investigation unavailable</strong><span>{error}</span><button class="button" onclick={load}>Retry</button></div>
    {:else}<dl class="detail-list"><div><span>Record ID</span><strong>{detail.id}</strong></div><div><span>Version</span><strong>{detail.version}</strong></div><div><span>Operational state</span><strong>{label(detail.state)}</strong></div><div><span>Severity</span><strong>{label(detail.severity || detail.source_severity)}</strong></div><div><span>Asset / site</span><strong>{label(detail.asset_name || detail.site || detail.ip)}</strong></div><div><span>Response owner</span><strong>{label(detail.owner || context?.owner?.name)}</strong></div><div><span>Last observation</span><strong>{formatTime(String(detail.observed_at || detail.updated_at || detail.last_seen || ""))}</strong></div></dl>
      {#if context}<section class="drawer-section response-context"><h3>Response context</h3><div class="context-list"><div><span>Authority</span><strong>{label(context.owner?.status)}</strong></div><div><span>Eligible responders</span><strong>{members.length}{context.eligible_members?.more_available ? "+" : ""}</strong></div><div><span>Related records</span><strong>{Object.values(context.groups || {}).reduce((total, group) => total + Number(group.total || 0), 0)}</strong></div></div><p>{label(context.measurement_note)} · as of {formatTime(context.as_of)}</p></section>{/if}
      {#if (kind === "alerts" || kind === "incidents") && canWrite}<section class="drawer-section action-section"><h3>Version-fenced response action</h3>{#if !current}<p class="notice error" role="status">This record changed while the drawer was open. Refresh before applying an action.</p>{/if}{#if actionMessage}<p class="notice" role="status">{actionMessage}</p><button class="button" onclick={onChanged}>Close and refresh queue</button>{/if}{#if actionError}<p class="notice error" role="alert">{actionError}</p>{/if}<form onsubmit={(event) => { event.preventDefault(); void submitAction(); }}><label>Action<select bind:value={action} disabled={!writeAllowed || busy || !!pending}>{#if kind === "alerts"}<option value="acknowledge">Acknowledge alert</option><option value="assign-owner">Assign response owner</option>{:else}<option value="transition">Transition incident</option><option value="note">Record incident note</option>{/if}</select></label>{#if action === "assign-owner"}<label>Eligible owner<select bind:value={owner} disabled={!writeAllowed || busy || !!pending} required><option value="">Choose a responder</option>{#each members as member}<option value={member.id}>{member.name} · {member.role || "member"}</option>{/each}</select></label>{/if}{#if action === "transition"}<label>Target state<select bind:value={targetState} disabled={!writeAllowed || busy || !!pending}><option value="investigating">Investigating</option><option value="monitoring">Monitoring</option><option value="resolved">Resolved</option><option value="closed">Closed</option></select></label>{/if}{#if action === "note"}<label>Audience<select bind:value={audience} disabled={!writeAllowed || busy || !!pending}><option value="operational">Operational</option><option value="restricted">Restricted</option></select></label>{/if}<label>{action === "note" ? "Note" : "Reason"}<textarea bind:value={reason} rows="3" maxlength="4000" required disabled={!writeAllowed || busy || !!pending} placeholder="Record why this response action is appropriate"></textarea></label><button class="button primary" disabled={!writeAllowed || busy || (!pending && (!reason.trim() || (action === "assign-owner" && !owner)))}>{busy ? "Recording…" : pending ? "Retrieve same action result" : "Record action"}</button></form><p class="muted">The request includes the current record version, CSRF token and a retained idempotency key. A stale version remains an explicit conflict.</p></section>{/if}
      <section class="drawer-section"><h3>Evidence fields</h3><pre>{JSON.stringify(detail.evidence || { origin: detail.origin, condition_key: detail.condition_key, occurrence_id: detail.occurrence_id, source_id: detail.source_id }, null, 2)}</pre></section>
    {/if}
  </dialog>
</div>
