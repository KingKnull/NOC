<script lang="ts">
  import { onMount, onDestroy, untrack } from "svelte";
  import { APIError, formatTime, label, request, type Entity } from "./api";
  import { parseDashboardData, type DashboardData, type DashboardRecord } from "./dashboards";
  import StatusNotice from "./StatusNotice.svelte";
  import ReadState from "./ReadState.svelte";
  type Props = { row: DashboardRecord; base: string; sites: string[] | null; onClose: () => void; onReopen: () => void; onAccessLost: () => void; onOpen: (row: Entity,kind: string) => void };
  let { row,base,sites,onClose,onReopen,onAccessLost,onOpen }: Props = $props();
  let data = $state.raw<DashboardData | null>(null), loading = $state(true), error = $state("");
  let automatic = $state(false), online = $state(true), visible = $state(true);
  let lastAttempt = 0, read: AbortController | null = null;
  let mode = $derived(error ? "Refresh stopped · reopen the current definition" : !online ? "Refresh paused · browser offline" : !visible ? "Refresh paused · page hidden" : automatic ? `Polling every ${row.definition.dashboard.refresh_seconds}s · revision ${row.version}` : `Manual widget read · revision ${row.version}`);
  async function load() {
    read?.abort(); const controller = new AbortController(); read = controller; loading = true; data = null; error = ""; lastAttempt = Date.now();
    try { const response = await request<unknown>(`${base}/dashboards/${encodeURIComponent(row.id)}/data`, {version:row.version,signal:controller.signal,cache:"no-store"}); if(!controller.signal.aborted) data = parseDashboardData(response,row,sites); }
    catch(cause) { if(!controller.signal.aborted) { automatic = false; error = cause instanceof Error ? cause.message : "Dashboard widget data is unavailable."; if(cause instanceof APIError && [403,404].includes(cause.status)) onAccessLost(); } }
    finally { if(!controller.signal.aborted) loading = false; }
  }
  $effect(() => { const scope = JSON.stringify([base,row.id,row.version,sites]); if(scope) untrack(() => { automatic = false; void load(); }); return () => read?.abort(); });
  onMount(() => {
    const connection = () => online = navigator.onLine, visibility = () => visible = !document.hidden; connection();visibility();
    window.addEventListener("online",connection);window.addEventListener("offline",connection);document.addEventListener("visibilitychange",visibility);
    const timer = setInterval(() => { if(automatic && online && visible && !loading && !error && Date.now()-lastAttempt >= row.definition.dashboard.refresh_seconds*1000) void load(); },1000);
    return () => {clearInterval(timer);window.removeEventListener("online",connection);window.removeEventListener("offline",connection);document.removeEventListener("visibilitychange",visibility);};
  });
  onDestroy(() => read?.abort());
</script>

<section class="dashboard-preview panel" aria-labelledby="dashboard-preview-title">
  <header><div><p class="eyebrow">AUTHORIZED DASHBOARD DATA</p><h3 id="dashboard-preview-title">{row.name}</h3><p>{mode}{data ? ` · as of ${formatTime(data.as_of)} · ${data.site_scope?.length ? data.site_scope.join(", ") : "All permitted sites"}` : ""}</p></div><div class="preview-actions"><label><input type="checkbox" bind:checked={automatic} disabled={!!error} />Use saved refresh interval</label><button class="button" onclick={load} disabled={loading || !!error}>Refresh widgets</button><button class="button" onclick={onClose}>Close dashboard</button></div></header>
  {#if loading}<ReadState state="loading" title="Reading revision-bound widget data…" detail="Unavailable measurements remain unknown until the server confirms this revision." />
  {:else if error}<StatusNotice title="Dashboard data unavailable" message={error} tone="error" onRetry={onReopen} retryLabel="Reopen current definition" />
  {:else if data}<div class="dashboard-widget-grid">{#each row.definition.dashboard.widgets as definition (definition.id)}{@const widget = data.widgets.find(widget => widget.id === definition.id)!}<section class="dashboard-widget" class:wide={definition.width === 2} aria-label={definition.title}><div class="widget-title"><h4>{definition.title}</h4><span>{definition.kind === "record_count" ? "Record count" : "Attention list"} · {definition.source.replaceAll("_"," ")}</span></div>{#if definition.kind === "record_count"}<strong class="widget-total">{widget.total.toLocaleString()}</strong>{:else if widget.group}<p class="widget-sample">{widget.group.items.length} shown · {widget.total.toLocaleString()} total{widget.group.more_available ? " · more records in the owning queue" : ""}</p>{#if widget.group.items.length}<div class="widget-records">{#each widget.group.items as item (`${item.kind}:${item.id}`)}<button onclick={() => onOpen(item,item.kind)}><strong>{label(item.summary || item.name || item.id)}</strong><span>{item.kind} · {item.site || "Shared context"} · {item.owner || "Owner not recorded"}</span><small>{item.evidence_status === "future_clock" ? "Observation clock is in the future" : item.evidence_status === "not_observed" ? "No observation clock recorded" : `Observation ${formatTime(String(item.observed_at || item.last_seen || ""))}`}</small></button>{/each}</div>{:else}<ReadState state="empty" title="No current attention records returned" detail="An empty group does not establish infrastructure or collection health." />{/if}{/if}<p class="widget-note">{widget.note}</p></section>{/each}</div>{/if}
</section>

<style>
  .dashboard-preview { min-width:0; }.dashboard-preview > header { display:flex; align-items:start; justify-content:space-between; flex-wrap:wrap; gap:var(--space-4); padding:var(--space-4); border-bottom:1px solid var(--border); }h3 { margin:var(--space-1) 0; font-size:var(--font-size-lg); }header p:last-child { margin:0; color:var(--muted); font-size:var(--font-size-metadata); overflow-wrap:anywhere; }
  .preview-actions { display:flex; align-items:center; flex-wrap:wrap; gap:var(--space-2); }.preview-actions label { display:flex; align-items:center; gap:var(--space-2); font-size:var(--font-size-xs); color:var(--muted); }.preview-actions input { width:16px; min-height:0; height:16px; }
  .dashboard-widget-grid { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:var(--space-4); padding:var(--space-4); }.dashboard-widget { min-width:0; padding:var(--space-4); background:var(--bg); border:1px solid var(--border); border-radius:var(--radius-md); }.dashboard-widget.wide { grid-column:1/-1; }
  .widget-title h4 { margin:0 0 var(--space-1); font-size:var(--font-size-base); }.widget-title > span,.widget-sample,.widget-note { color:var(--muted); font-size:var(--font-size-metadata); }.widget-note { margin:var(--space-3) 0 0; }.widget-total { display:block; margin-block:var(--space-5); font-size:var(--font-size-kpi); font-variant-numeric:tabular-nums; }
  .widget-records { display:grid; }.widget-records button { display:grid; gap:var(--space-1); text-align:left; background:transparent; color:var(--text); border:0; border-top:1px solid var(--border); padding:var(--space-3) 0; }.widget-records button:hover { background:var(--color-surface-hover); }.widget-records span,.widget-records small { color:var(--muted); font-size:var(--font-size-metadata); }.widget-records strong { font-size:var(--font-size-xs); overflow-wrap:anywhere; }
  @media(max-width:760px) { .dashboard-widget-grid { grid-template-columns:1fr; }.preview-actions { align-items:start; }.preview-actions label { width:100%; } }
</style>
