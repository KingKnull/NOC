<script lang="ts">
  import { onMount } from "svelte";
  import { formatTime, label, request, type Entity } from "./api";

  export let entity: Entity;
  export let kind = "alerts";
  export let base = "";
  export let csrf = "";
  export let canWrite = false;
  export let onClose: () => void = () => undefined;
  export let onChanged: () => Promise<void> = async () => undefined;

  type ResponseContext = { workspace_id?: string; workspace_state?: string; record_id?: string; record_version?: number; as_of?: string; owner?: { id?: string; name?: string; status?: string }; can_assign?: boolean; can_claim_self?: boolean; eligible_members?: { items?: Array<{ id: string; name: string; role?: string }>; more_available?: boolean }; groups?: Record<string, { total?: number; items?: Entity[]; more_available?: boolean }>; measurement_note?: string };
  let detail: Entity = entity;
  let context: ResponseContext | null = null;
  let loading = true;
  let error = "";
  let action = kind === "alerts" ? "acknowledge" : "transition";
  let state = "investigating";
  let owner = "";
  let reason = "";
  let audience = "operational";
  let busy = false;
  let actionMessage = "";
  let actionError = "";

  $: current = detail.id === entity.id && detail.version === entity.version;
  $: members = context?.eligible_members?.items || [];
  $: writeAllowed = canWrite && context?.workspace_state === "active" && current;

  onMount(() => { load(); });

  async function load() {
    loading = true; error = ""; actionError = "";
    try {
      detail = await request<Entity>(`${base}/${kind}/${encodeURIComponent(entity.id)}`);
      if (kind === "alerts" || kind === "incidents") {
        context = await request<ResponseContext>(`${base}/${kind}/${encodeURIComponent(entity.id)}/response`);
        if (context.record_id && context.record_id !== detail.id) throw new Error("Response context does not match this record.");
        if (context.record_version && context.record_version !== detail.version) throw new Error("Response context is stale. Refresh the record before acting.");
      }
    } catch (cause) { error = cause instanceof Error ? cause.message : "The investigation read failed."; }
    finally { loading = false; }
  }

  function key() { const bytes = new Uint8Array(16); crypto.getRandomValues(bytes); return [...bytes].map((value) => value.toString(16).padStart(2, "0")).join(""); }

  async function submitAction() {
    if (!writeAllowed || busy || !reason.trim()) return;
    busy = true; actionError = ""; actionMessage = "";
    let body: Record<string, unknown> = { reason: reason.trim() };
    if (action === "assign-owner") body = { owner_id: owner, reason: reason.trim() };
    if (action === "transition") body = { state, evidence: reason.trim() };
    if (action === "note") body = { body: reason.trim(), audience };
    try {
      const result = await request<Entity>(`${base}/${kind}/${encodeURIComponent(detail.id)}/${action}`, { method: "POST", body, csrf, version: detail.version, idempotencyKey: key() });
      if (result && typeof result === "object" && result.id) detail = result;
      actionMessage = `${action.replaceAll("-", " ")} recorded. Refreshing current evidence.`;
      reason = "";
      await onChanged();
      await load();
    } catch (cause) { actionError = cause instanceof Error ? cause.message : "The action was not recorded."; }
    finally { busy = false; }
  }
</script>

<div class="drawer-backdrop" role="presentation" on:click={onClose} on:keydown={(event) => event.key === "Escape" && onClose()}>
  <dialog open class="drawer investigation-drawer" aria-label="Record investigation" on:click|stopPropagation on:keydown|stopPropagation>
    <button class="drawer-close" aria-label="Close investigation" on:click={onClose}>×</button>
    <p class="eyebrow">{kind.toUpperCase()} / INVESTIGATION</p>
    <h2>{label(detail.name || detail.summary || detail.asset_name || detail.id)}</h2>
    <span class={`state ${detail.severity === "critical" || detail.state === "firing" ? "critical" : detail.state === "degraded" ? "warning" : "unknown"}`}>{label(detail.state || detail.severity)}</span>
    {#if loading}<div class="loading-panel drawer-loading" aria-busy="true"><div class="spinner"></div><strong>Reading current evidence…</strong></div>
    {:else if error}<div class="notice error" role="alert"><strong>Investigation unavailable</strong><span>{error}</span><button class="button" on:click={load}>Retry</button></div>
    {:else}<dl class="detail-list"><div><span>Record ID</span><strong>{detail.id}</strong></div><div><span>Version</span><strong>{detail.version}</strong></div><div><span>Operational state</span><strong>{label(detail.state)}</strong></div><div><span>Severity</span><strong>{label(detail.severity || detail.source_severity)}</strong></div><div><span>Asset / site</span><strong>{label(detail.asset_name || detail.site || detail.ip)}</strong></div><div><span>Response owner</span><strong>{label(detail.owner || context?.owner?.name)}</strong></div><div><span>Last observation</span><strong>{formatTime(String(detail.observed_at || detail.updated_at || detail.last_seen || ""))}</strong></div></dl>
      {#if context}<section class="drawer-section response-context"><h3>Response context</h3><div class="context-list"><div><span>Authority</span><strong>{label(context.owner?.status)}</strong></div><div><span>Eligible responders</span><strong>{members.length}{context.eligible_members?.more_available ? "+" : ""}</strong></div><div><span>Related records</span><strong>{Object.values(context.groups || {}).reduce((total, group) => total + Number(group.total || 0), 0)}</strong></div></div><p>{label(context.measurement_note)} · as of {formatTime(context.as_of)}</p></section>{/if}
      {#if (kind === "alerts" || kind === "incidents") && canWrite}<section class="drawer-section action-section"><h3>Version-fenced response action</h3>{#if !current}<p class="notice error" role="status">This record changed while the drawer was open. Refresh before applying an action.</p>{/if}{#if actionMessage}<p class="notice" role="status">{actionMessage}</p>{/if}{#if actionError}<p class="notice error" role="alert">{actionError}</p>{/if}<form on:submit|preventDefault={submitAction}><label>Action<select bind:value={action} disabled={!writeAllowed || busy}>{#if kind === "alerts"}<option value="acknowledge">Acknowledge alert</option><option value="assign-owner">Assign response owner</option>{:else}<option value="transition">Transition incident</option><option value="note">Record incident note</option>{/if}</select></label>{#if action === "assign-owner"}<label>Eligible owner<select bind:value={owner} disabled={!writeAllowed || busy} required><option value="">Choose a responder</option>{#each members as member}<option value={member.id}>{member.name} · {member.role || "member"}</option>{/each}</select></label>{/if}{#if action === "transition"}<label>Target state<select bind:value={state} disabled={!writeAllowed || busy}><option value="investigating">Investigating</option><option value="monitoring">Monitoring</option><option value="resolved">Resolved</option><option value="closed">Closed</option></select></label>{/if}{#if action === "note"}<label>Audience<select bind:value={audience} disabled={!writeAllowed || busy}><option value="operational">Operational</option><option value="restricted">Restricted</option></select></label>{/if}<label>{action === "note" ? "Note" : "Reason"}<textarea bind:value={reason} rows="3" maxlength="4000" required disabled={!writeAllowed || busy} placeholder="Record why this response action is appropriate"></textarea></label><button class="button primary" disabled={!writeAllowed || busy || !reason.trim() || (action === "assign-owner" && !owner)}>{busy ? "Recording…" : "Record action"}</button></form><p class="muted">The request includes the current record version, CSRF token and a fresh idempotency key. A stale version remains an explicit conflict.</p></section>{/if}
      <section class="drawer-section"><h3>Evidence fields</h3><pre>{JSON.stringify(detail.evidence || { origin: detail.origin, condition_key: detail.condition_key, occurrence_id: detail.occurrence_id, source_id: detail.source_id }, null, 2)}</pre></section>
    {/if}
  </dialog>
</div>
