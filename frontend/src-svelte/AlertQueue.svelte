<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { parseTriageResult, type TriageAttempt, type TriageResult } from "./triage";
  import { request, label, formatTime, type Entity } from "./api";

  type Props = {
    rows?: Entity[]; base?: string; csrf?: string; actorId: string; canWrite?: boolean;
    onOpen?: (row: Entity) => void; onRefresh?: () => Promise<void>;
  };
  let { rows = [], base = "", csrf = "", actorId, canWrite = false,
    onOpen = () => undefined, onRefresh = async () => undefined }: Props = $props();

  let chosen = $state.raw(new Set<string>());
  let operation = $state<"acknowledge" | "assign-owner">("acknowledge");
  let reason = $state("");
  let owner = $state("");
  let busy = $state(false);
  let error = $state("");
  let result = $state.raw<TriageResult | null>(null);
  let attempt = $state.raw<TriageAttempt | null>(null);
  let roster = $state.raw<Array<{ id: string; name: string }>>([]);
  let rosterRead: AbortController | undefined;
  let mutationRead: AbortController | undefined;
  let storageError = $state("");
  let storageKey = $derived(`aether-atlas:triage:${encodeURIComponent(actorId)}:${encodeURIComponent(base)}`);

  onMount(() => {
    try {
      const stored = sessionStorage.getItem(storageKey);
      if (stored) {
        const saved = JSON.parse(stored);
        if (!saved || typeof saved.key !== "string" || !Array.isArray(saved.body?.items) ||
            !["acknowledge", "assign-owner"].includes(saved.body.operation) || !saved.body.items.length ||
            saved.body.items.length > 50 || !saved.body.items.every((row: Entity) => typeof row.id === "string" && Number.isSafeInteger(row.version) && row.version > 0)) {
          throw new Error("Pending batch storage is invalid. Inspect the records before clearing it.");
        }
        attempt = saved;
      }
    } catch (cause) { storageError = cause instanceof Error ? cause.message : "Pending batch storage is unavailable."; }
    if (rows[0] && canWrite) {
      const first = rows[0], read = new AbortController(); rosterRead = read;
      void request<{ record_id: string; record_version: number; can_assign?: boolean; eligible_members?: { items: Array<{ id: string; name: string }> } }>(
        `${base}/alerts/${encodeURIComponent(first.id)}/response`, { signal: read.signal, cache: "no-store" },
      ).then(context => {
        if (!read.signal.aborted && context.record_id === first.id && context.record_version === first.version &&
            context.can_assign && Array.isArray(context.eligible_members?.items)) roster = context.eligible_members.items;
      }).catch(() => { /* assignment stays unavailable without an authorized roster */ });
    }
  });
  onDestroy(() => { rosterRead?.abort(); mutationRead?.abort(); });

  function clearAttempt() {
    try { sessionStorage.removeItem(storageKey); attempt = null; storageError = ""; }
    catch { storageError = "The retained batch identity could not be cleared."; }
  }
  let selected = $derived(rows.filter((row) => chosen.has(row.id)));
  let allVisible = $derived(rows.length > 0 && selected.length === rows.length);

  function toggle(id: string) { if (busy || attempt) return; const next = new Set(chosen); next.has(id) ? next.delete(id) : next.size < 50 && next.add(id); chosen = next; }
  function toggleAll() { if (!busy && !attempt) chosen = allVisible ? new Set() : new Set(rows.slice(0, 50).map((row) => row.id)); }
  function key() { const bytes = new Uint8Array(16); crypto.getRandomValues(bytes); return [...bytes].map((value) => value.toString(16).padStart(2, "0")).join(""); }

  async function submit() {
    if (!canWrite || busy || storageError || (!attempt && (!selected.length || !reason.trim()))) return;
    if (!attempt) {
      if (selected.length > 50 || new TextEncoder().encode(reason.trim()).length > 4000 ||
          (operation === "assign-owner" && !roster.some(member => member.id === owner))) return;
      attempt = { key: key(), body: { operation, items: selected.map(row => ({ id: row.id, version: row.version })), reason: reason.trim(),
        ...(operation === "assign-owner" ? { owner_id: owner } : {}) } };
    }
    try { sessionStorage.setItem(storageKey, JSON.stringify(attempt)); }
    catch { storageError = "The batch was not sent because its retry identity could not be retained."; return; }
    busy = true; error = ""; result = null;
    const submitted = attempt, read = new AbortController(); mutationRead = read;
    try {
      const response = await request<unknown>(`${base}/alerts/bulk-triage`, {
        method: "POST", body: submitted.body, csrf, idempotencyKey: submitted.key, signal: read.signal,
      });
      if (read.signal.aborted) return;
      result = parseTriageResult(response, submitted);
      clearAttempt(); chosen = new Set(); reason = ""; owner = "";
    } catch (cause) {
      if (!read.signal.aborted) error = `${cause instanceof Error ? cause.message : "The batch outcome is unconfirmed."} The exact batch identity and versions are retained for an explicit retry.`;
    } finally { if (!read.signal.aborted) busy = false; }
  }
</script>

<section class="queue-layout alert-queue-workspace">
  <div class="queue-toolbar"><div><p class="eyebrow">ALERT QUEUE</p><h2>{rows.length} scoped alert{rows.length === 1 ? "" : "s"}</h2></div><span class="row-count">{selected.length} selected · bounded to 50 per triage request</span></div>
  {#if canWrite}<section class="panel triage-bar"><label class="check-label"><input type="checkbox" checked={allVisible} onchange={toggleAll} aria-label="Select all visible alerts" /> Select visible</label><label>Operation<select bind:value={operation} disabled={busy || !!attempt}><option value="acknowledge">Acknowledge</option><option value="assign-owner">Assign owner</option></select></label>{#if operation === "assign-owner"}<label>Owner<select bind:value={owner} disabled={busy || !!attempt}><option value="">Choose an eligible responder</option>{#each roster as member}<option value={member.id}>{member.name}</option>{/each}</select></label>{/if}<label class="reason-field">Reason<input disabled={busy || !!attempt} bind:value={reason} placeholder="Record the triage decision" maxlength="4000" /></label><button class="button primary" disabled={busy || !!attempt || !!storageError || !selected.length || !reason.trim() || (operation === "assign-owner" && !owner)} onclick={submit}>{busy ? "Recording…" : "Apply to selected"}</button></section>{/if}
  {#if error}<div class="notice error" role="alert"><strong>Bulk triage unavailable</strong><span>{error}</span></div>{/if}
  {#if storageError}<p role="alert" class="notice error">{storageError}</p><button class="button" onclick={clearAttempt} disabled={busy}>Clear local recovery record after inspecting stored alerts</button>{/if}
  {#if attempt}<section class="notice"><p>A batch outcome is unconfirmed. Starting another batch is blocked.</p><button class="button" onclick={submit} disabled={busy || !!storageError || !canWrite}>Retrieve same batch result</button></section>{/if}
  {#if result}<section class="panel triage-bar" aria-label="Bulk triage results"><p role="status">{result.applied} recorded · {result.conflicts} conflicts · {result.unavailable} unavailable</p><ul>{#each result.items as item}<li>{item.id} · {item.status} · {item.code}</li>{/each}</ul><button class="button" onclick={onRefresh}>Refresh queue</button></section>{/if}
  <section class="panel table-panel"><div class="table-scroll"><table><thead><tr><th>Select</th><th>Severity</th><th>Alert</th><th>Asset / source</th><th>MITRE</th><th>Age</th><th>Owner</th><th>State</th></tr></thead><tbody>{#each rows as row (row.id)}<tr tabindex="0" onclick={() => onOpen(row)} onkeydown={(event) => event.key === "Enter" && onOpen(row)}><td onclick={(event) => event.stopPropagation()}><input type="checkbox" disabled={busy || !!attempt} checked={chosen.has(row.id)} onchange={() => toggle(row.id)} aria-label={`Select ${label(row.name || row.id)}`} /></td><td><span class="state">{label(row.severity)}</span></td><td><strong>{label(row.name || row.summary || row.id)}</strong><small>{label(row.detection_rule || row.source_name)}</small></td><td>{label(row.asset_name || row.hostname || row.ip || row.site)}</td><td>{label(row.mitre_technique || row.attack_technique)}</td><td>{formatTime(String(row.first_seen || row.observed_at || row.created_at || ""))}</td><td>{label(row.owner)}</td><td>{label(row.state || row.status)}</td></tr>{/each}</tbody></table></div>{#if !rows.length}<div class="empty"><strong>No alert records returned</strong><p>A successful empty queue is not evidence that monitoring is healthy. Check collection coverage and freshness.</p></div>{/if}</section>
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
