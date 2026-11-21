<script lang="ts">
  import { request, label, formatTime, type Entity } from "./api";

  export let rows: Entity[] = [];
  export let base = "";
  export let csrf = "";
  export let canWrite = false;
  export let onOpen: (row: Entity) => void = () => undefined;
  export let onRefresh: () => Promise<void> = async () => undefined;

  let chosen = new Set<string>();
  let operation: "acknowledge" | "assign-owner" = "acknowledge";
  let reason = "";
  let owner = "";
  let busy = false;
  let error = "";
  let notice = "";
  $: selected = rows.filter((row) => chosen.has(row.id));
  $: allVisible = rows.length > 0 && selected.length === rows.length;

  function toggle(id: string) { const next = new Set(chosen); next.has(id) ? next.delete(id) : next.add(id); chosen = next; }
  function toggleAll() { chosen = allVisible ? new Set() : new Set(rows.map((row) => row.id)); }
  function key() { const bytes = new Uint8Array(16); crypto.getRandomValues(bytes); return [...bytes].map((value) => value.toString(16).padStart(2, "0")).join(""); }

  async function submit() {
    if (!canWrite || busy || !selected.length || !reason.trim() || selected.length > 50) return;
    busy = true; error = ""; notice = "";
    const body: Record<string, unknown> = { operation, items: selected.map((row) => ({ id: row.id, version: row.version })), reason: reason.trim() };
    if (operation === "assign-owner") body.owner_id = owner;
    try {
      const result = await request<{ outcomes?: unknown[]; complete?: boolean }>(`${base}/alerts/bulk-triage`, { method: "POST", body, csrf, idempotencyKey: key() });
      if (!result || result.complete === false) throw new Error("The API returned incomplete triage evidence.");
      notice = `${operation === "acknowledge" ? "Acknowledgement" : "Ownership assignment"} recorded for ${selected.length} alert${selected.length === 1 ? "" : "s"}.`; chosen = new Set(); reason = ""; owner = "";
      await onRefresh();
    } catch (cause) { error = cause instanceof Error ? cause.message : "Bulk triage was not recorded."; }
    finally { busy = false; }
  }
</script>

<section class="queue-layout alert-queue-workspace">
  <div class="queue-toolbar"><div><p class="eyebrow">ALERT QUEUE</p><h2>{rows.length} scoped alert{rows.length === 1 ? "" : "s"}</h2></div><span class="row-count">{selected.length} selected · bounded to 50 per triage request</span></div>
  {#if canWrite}<section class="panel triage-bar"><label class="check-label"><input type="checkbox" checked={allVisible} on:change={toggleAll} aria-label="Select all visible alerts" /> Select visible</label><label>Operation<select bind:value={operation} disabled={busy}><option value="acknowledge">Acknowledge</option><option value="assign-owner">Assign owner</option></select></label>{#if operation === "assign-owner"}<label>Owner<input bind:value={owner} placeholder="Responder ID" maxlength="128" /></label>{/if}<label class="reason-field">Reason<input bind:value={reason} placeholder="Record the triage decision" maxlength="4000" /></label><button class="button primary" disabled={busy || !selected.length || !reason.trim() || (operation === "assign-owner" && !owner)} on:click={submit}>{busy ? "Recording…" : "Apply to selected"}</button></section>{/if}
  {#if error}<div class="notice error" role="alert"><strong>Bulk triage unavailable</strong><span>{error}</span></div>{/if}
  {#if notice}<div class="notice" role="status">{notice}</div>{/if}
  <section class="panel table-panel"><div class="table-scroll"><table><thead><tr><th>Select</th><th>Severity</th><th>Alert</th><th>Asset / source</th><th>MITRE</th><th>Age</th><th>Owner</th><th>State</th></tr></thead><tbody>{#each rows as row (row.id)}<tr tabindex="0" on:click={() => onOpen(row)} on:keydown={(event) => event.key === "Enter" && onOpen(row)}><td on:click|stopPropagation><input type="checkbox" checked={chosen.has(row.id)} on:change={() => toggle(row.id)} aria-label={`Select ${label(row.name || row.id)}`} /></td><td><span class="state">{label(row.severity)}</span></td><td><strong>{label(row.name || row.summary || row.id)}</strong><small>{label(row.detection_rule || row.source_name)}</small></td><td>{label(row.asset_name || row.hostname || row.ip || row.site)}</td><td>{label(row.mitre_technique || row.attack_technique)}</td><td>{formatTime(String(row.first_seen || row.observed_at || row.created_at || ""))}</td><td>{label(row.owner)}</td><td>{label(row.state || row.status)}</td></tr>{/each}</tbody></table></div>{#if !rows.length}<div class="empty"><strong>No alert records returned</strong><p>A successful empty queue is not evidence that monitoring is healthy. Check collection coverage and freshness.</p></div>{/if}</section>
</section>

<style>
  .alert-queue-workspace { display: grid; gap: 16px; }
  .triage-bar { display: flex; gap: 12px; align-items: end; flex-wrap: wrap; padding: 14px; }
  .triage-bar label { display: grid; gap: 6px; color: var(--muted); font-size: 11px; min-width: 150px; }
  .triage-bar .reason-field { flex: 1; min-width: 220px; }
  .check-label { display: flex !important; align-items: center; gap: 8px !important; min-width: auto !important; }
  .check-label input, td input { accent-color: var(--accent); }
  @media (max-width: 760px) { .triage-bar { align-items: stretch; flex-direction: column; }.triage-bar label, .triage-bar .reason-field { min-width: 100%; } }
</style>
