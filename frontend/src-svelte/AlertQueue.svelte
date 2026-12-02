<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { parseTriageResult, type TriageAttempt, type TriageResult } from "./triage";
  import { request, label, formatTime, type Entity } from "./api";
  import { alertQueueUrl, defaultAlertFilters, parseAlertQueuePage, validateAlertFilters, type AlertQueueFilters } from "./alertQueue";
  import StatusNotice from "./StatusNotice.svelte";
  import ReadState from "./ReadState.svelte";

  type Props = {
    base: string; csrf: string; actorId: string; canWrite: boolean; sites: string[] | null;
    onOpen: (row: Entity) => void;
  };
  let { base, csrf, actorId, canWrite, sites, onOpen }: Props = $props();

  let rows = $state.raw<Entity[]>([]);
  let loading = $state(true), readError = $state(""), asOf = $state("");
  let draft = $state<AlertQueueFilters>(defaultAlertFilters());
  let applied = $state.raw<AlertQueueFilters>(defaultAlertFilters());
  let currentCursor = "", nextCursor = $state(""), cursorStack = $state.raw<string[]>([]);
  let pageRead: AbortController | undefined;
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
    void loadPage("");
  });
  onDestroy(() => { pageRead?.abort(); rosterRead?.abort(); mutationRead?.abort(); });

  async function loadRoster(items: Entity[]) {
    rosterRead?.abort(); roster = [];
    const first = items[0];
    if (!first || !canWrite) return;
    const read = new AbortController(); rosterRead = read;
    try {
      const context = await request<{ record_id: string; record_version: number; can_assign?: boolean; eligible_members?: { items: Array<{ id: string; name: string }> } }>(
        `${base}/alerts/${encodeURIComponent(first.id)}/response`, { signal: read.signal, cache: "no-store" },
      );
      if (!read.signal.aborted && context.record_id === first.id && context.record_version === first.version && context.can_assign && Array.isArray(context.eligible_members?.items)) roster = context.eligible_members.items;
    } catch { /* assignment stays unavailable without an authorized roster */ }
  }

  async function loadPage(cursor: string, filters: AlertQueueFilters = applied) {
    pageRead?.abort();
    const read = new AbortController(); pageRead = read;
    loading = true; readError = ""; rows = []; nextCursor = ""; asOf = "";
    try {
      const response = await request<unknown>(alertQueueUrl(base, filters, cursor), { signal: read.signal, cache: "no-store" });
      if (read.signal.aborted) return;
      const page = parseAlertQueuePage(response, filters, sites);
      rows = page.items; nextCursor = page.next_cursor; asOf = page.as_of; void loadRoster(page.items);
    } catch (cause) {
      if (!read.signal.aborted) readError = cause instanceof Error ? cause.message : "The bounded alert queue read failed.";
    } finally { if (!read.signal.aborted) loading = false; }
  }

  function applyFilters(event: SubmitEvent | null = null) {
    event?.preventDefault();
    try {
      applied = validateAlertFilters($state.snapshot(draft), sites); cursorStack = []; currentCursor = ""; chosen = new Set(); result = null;
      void loadPage("", applied);
    } catch (cause) { readError = cause instanceof Error ? cause.message : "Choose supported alert filters."; }
  }

  function refreshPage() { cursorStack = []; currentCursor = ""; chosen = new Set(); result = null; void loadPage("", applied); }
  function nextPage() { if (!nextCursor || loading || busy || attempt) return; cursorStack = [...cursorStack, currentCursor]; currentCursor = nextCursor; chosen = new Set(); void loadPage(currentCursor); }
  function previousPage() { if (!cursorStack.length || loading || busy || attempt) return; const stack = [...cursorStack]; currentCursor = stack.pop() || ""; cursorStack = stack; chosen = new Set(); void loadPage(currentCursor); }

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
      cursorStack = []; currentCursor = ""; void loadPage("");
    } catch (cause) {
      if (!read.signal.aborted) error = `${cause instanceof Error ? cause.message : "The batch outcome is unconfirmed."} The exact batch identity and versions are retained for an explicit retry.`;
    } finally { if (!read.signal.aborted) busy = false; }
  }
</script>

<section class="queue-layout alert-queue-workspace">
  <div class="queue-toolbar"><div><p class="eyebrow">ALERT QUEUE</p><h2>{rows.length} alert record{rows.length === 1 ? "" : "s"} on this server page</h2></div><div class="queue-meta"><span>Page {cursorStack.length + 1} · {rows.length} shown{asOf ? ` · as of ${formatTime(asOf)}` : ""}</span><button class="button" onclick={refreshPage} disabled={loading || busy}>Refresh page</button></div></div>
  <form class="panel alert-filters" onsubmit={(event) => applyFilters(event)} aria-label="Alert queue filters">
    <label>Search metadata<input bind:value={draft.q} maxlength="256" placeholder="Name, host, site or owner" /></label>
    <label>State<select bind:value={draft.status}><option value="">All states</option><option value="firing">Firing</option><option value="recovered">Recovered</option></select></label>
    <label>Severity<select bind:value={draft.severity}><option value="">All severities</option><option value="critical">Critical</option><option value="major">Major</option><option value="warning">Warning</option><option value="info">Info</option></select></label>
    <label>Site{#if sites?.length}<select bind:value={draft.site}><option value="">All permitted sites</option>{#each sites as site}<option value={site}>{site}</option>{/each}</select>{:else}<input bind:value={draft.site} maxlength="256" placeholder="All permitted sites" />{/if}</label>
    <label>Acknowledged<select bind:value={draft.acknowledged}><option value="">Any acknowledgement state</option><option value="false">Unacknowledged</option><option value="true">Acknowledged</option></select></label>
    <label>Source group<select bind:value={draft.group}><option value="">All sources</option><option value="logs">Log rules</option><option value="metric_condition">Metric conditions</option><option value="metric_coverage">Metric coverage</option></select></label>
    <label>Queue order<select bind:value={draft.sort}><option value="priority">Operational priority</option><option value="age">Oldest first</option><option value="owner">Owner</option><option value="updated">Recently updated</option><option value="deadline">Acknowledgement deadline</option></select></label>
    <div class="filter-actions"><button class="button primary" type="submit" disabled={loading || busy}>Apply filters</button><button class="button" type="button" onclick={() => { draft = defaultAlertFilters(); applyFilters(); }} disabled={loading || busy}>Reset filters</button></div>
  </form>
  <p class="queue-provenance">Server-side keyset pages contain at most50 records. Search and filters are bound to the continuation; the live queue is not an immutable snapshot. Select records on the current page only. Empty results do not establish monitoring health.</p>
  {#if readError}<StatusNotice title="Alert queue unavailable" message={readError} tone="error" onRetry={refreshPage} retryLabel="Retry first page" />
  {:else if loading}<ReadState state="loading" title="Reading the current authorized alert page…" detail="Queue order, deadline evidence and site scope come from the server response." />{/if}
  {#if canWrite}<section class="panel triage-bar"><label class="check-label"><input type="checkbox" checked={allVisible} disabled={loading || !!readError || busy || !!attempt} onchange={toggleAll} aria-label="Select all alerts on this page" /> Select this page</label><label>Operation<select bind:value={operation} disabled={busy || !!attempt}><option value="acknowledge">Acknowledge</option><option value="assign-owner">Assign owner</option></select></label>{#if operation === "assign-owner"}<label>Owner<select bind:value={owner} disabled={busy || !!attempt || !roster.length}><option value="">Choose an eligible responder</option>{#each roster as member}<option value={member.id}>{member.name}</option>{/each}</select></label>{/if}<label class="reason-field">Reason<input disabled={busy || !!attempt} bind:value={reason} placeholder="Record the triage decision" maxlength="4000" /></label><button class="button primary" disabled={busy || !!attempt || !!storageError || loading || !!readError || !selected.length || !reason.trim() || (operation === "assign-owner" && !owner)} onclick={submit}>{busy ? "Recording…" : "Apply to selected"}</button><span class="row-count">{selected.length} selected · maximum50 per triage request</span></section>{/if}
  {#if error}<div class="notice error" role="alert"><strong>Bulk triage unavailable</strong><span>{error}</span></div>{/if}
  {#if storageError}<p role="alert" class="notice error">{storageError}</p><button class="button" onclick={clearAttempt} disabled={busy}>Clear local recovery record after inspecting stored alerts</button>{/if}
  {#if attempt}<section class="notice"><p>A batch outcome is unconfirmed. Starting another batch is blocked.</p><button class="button" onclick={submit} disabled={busy || !!storageError || !canWrite}>Retrieve same batch result</button></section>{/if}
  {#if result}<section class="panel triage-bar" aria-label="Bulk triage results"><p role="status">{result.applied} recorded · {result.conflicts} conflicts · {result.unavailable} unavailable</p><ul>{#each result.items as item}<li>{item.id} · {item.status} · {item.code}</li>{/each}</ul><button class="button" onclick={refreshPage}>Refresh queue</button></section>{/if}
  {#if !loading && !readError && !rows.length}<ReadState state="empty" title="No alert records returned for these filters" detail="A successful empty queue is not evidence that monitoring is healthy. Check collection coverage and freshness." />{/if}
  {#if !loading && !readError && rows.length}<section class="panel table-panel"><!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard users need focus to read all bounded alert evidence columns.) -->
  <div class="table-scroll" role="region" tabindex="0" aria-label="Scrollable alert queue table"><table><thead><tr>{#if canWrite}<th>Select</th>{/if}<th>Severity</th><th>Alert / rule</th><th>Host / source</th><th>First seen</th><th>Last seen</th><th>Owner / site</th><th>Queue deadline</th><th>State</th></tr></thead><tbody>{#each rows as row (row.id)}<tr tabindex="0" onclick={() => onOpen(row)} onkeydown={(event) => { if (event.target === event.currentTarget && (event.key === "Enter" || event.key === " ")) { event.preventDefault(); onOpen(row); } }}>{#if canWrite}<td onclick={(event) => event.stopPropagation()} onkeydown={(event) => event.stopPropagation()}><input type="checkbox" disabled={busy || !!attempt} checked={chosen.has(row.id)} onchange={() => toggle(row.id)} aria-label={`Select ${label(row.name || row.summary || row.id)}`} /></td>{/if}<td><span class="severity" data-severity={String(row.severity || "unknown")}>{label(row.severity)}</span></td><td><strong>{label(row.name || row.summary || row.id)}</strong><small>{label(row.detection_rule || row.source_name)}</small></td><td>{label(row.asset_name || row.hostname || row.host || row.ip || row.source_name || row.site)}</td><td>{formatTime(String(row.first_seen || row.created_at || ""))}</td><td>{formatTime(String(row.last_seen || row.updated_at || row.observed_at || ""))}</td><td>{label(row.owner)}<small>{label(row.site)}</small></td><td>{label((row.queue_order as Record<string, unknown>)?.deadline_status)}<small>{formatTime(String((row.queue_order as Record<string, unknown>)?.ack_deadline_at || ""))}</small></td><td>{label(row.state || row.status)}</td></tr>{/each}</tbody></table></div><div class="page-controls"><button class="button" onclick={previousPage} disabled={!cursorStack.length || loading || busy || !!attempt}>Previous page</button><span>Page {cursorStack.length + 1} · {rows.length} records · {formatTime(asOf)}</span><button class="button" onclick={nextPage} disabled={!nextCursor || loading || busy || !!attempt}>Next page</button></div></section>{/if}
</section>

<style>
  .alert-queue-workspace { display: grid; gap: var(--space-4); min-width: 0; }
  .queue-toolbar,.queue-meta,.filter-actions,.page-controls { display:flex; align-items:center; justify-content:space-between; flex-wrap:wrap; gap:var(--space-2); }.queue-toolbar h2 { margin:0; font-size:var(--font-size-lg); }.queue-toolbar .eyebrow { margin-bottom:var(--space-1); }.queue-meta,.queue-provenance,.row-count { color:var(--muted); font-size:var(--font-size-metadata); }.queue-provenance { margin:0; }
  .alert-filters { display:grid; grid-template-columns:repeat(4,minmax(150px,1fr)); gap:var(--space-3); padding:var(--space-4); }.alert-filters label,.triage-bar label { display:grid; gap:var(--space-2); min-width:0; color:var(--muted); font-size:var(--font-size-metadata); }.alert-filters input,.alert-filters select,.triage-bar input,.triage-bar select { width:100%; }.filter-actions { align-self:end; justify-content:start; }
  .triage-bar { display:flex; gap:var(--space-3); align-items:end; flex-wrap:wrap; padding:var(--space-4); }.triage-bar .reason-field { flex:1; min-width:220px; }.check-label { display:flex !important; align-items:center; gap:var(--space-2) !important; min-width:auto !important; }.check-label input,td input { accent-color:var(--color-brand-primary); }.table-panel { min-width:0; }.table-scroll { max-width:100%; overflow:auto; }.table-scroll:focus-visible { outline:2px solid var(--color-brand-primary); outline-offset:2px; }.table-scroll table { min-width:1120px; }.table-panel td small { display:block; margin-top:var(--space-1); color:var(--muted); font-size:var(--font-size-metadata); }.table-panel tbody tr { cursor:pointer; }.table-panel tbody tr:focus-visible { outline:2px solid var(--color-brand-primary); outline-offset:-2px; }.severity { display:inline-flex; border-radius:var(--radius-sm); padding:2px var(--space-2); background:var(--surface-secondary); color:var(--text-secondary); }.severity[data-severity="critical"] { color:var(--color-critical-fg); }.severity[data-severity="major"] { color:var(--color-high-fg); }.severity[data-severity="warning"] { color:var(--color-medium-fg); }.severity[data-severity="info"] { color:var(--color-low-fg); }.page-controls { padding:var(--space-3) var(--space-4); }
  @media(max-width:1100px) { .alert-filters { grid-template-columns:repeat(2,minmax(0,1fr)); } }
  @media(max-width:760px) { .alert-filters { grid-template-columns:1fr; }.triage-bar { align-items:stretch; flex-direction:column; }.triage-bar label,.triage-bar .reason-field { min-width:100%; }.queue-toolbar { align-items:start; flex-direction:column; }.queue-meta { width:100%; } }
</style>
