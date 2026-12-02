<script lang="ts">
  import { onMount, onDestroy, untrack } from "svelte";
  import { formatTime, label, request, type Entity } from "./api";
  import { commandGroups, commandTone, collectorKeys, deadlineState, healthKeys, parseCommandProjection, type CommandGroupKey, type CommandProjection } from "./command-center";
  import StatusNotice from "./StatusNotice.svelte";
  import ReadState from "./ReadState.svelte";
  import NativeIcon from "./NativeIcon.svelte";

  type Props = { route: "overview" | "wallboard"; base: string; workspaceId: string; sites: string[] | null;
    onNavigate: (id: string) => void; onOpen: (row: Entity, kind: string) => void };
  let { route, base, workspaceId, sites, onNavigate, onOpen }: Props = $props();
  let projection = $state.raw<CommandProjection | null>(null);
  let loading = $state(true), error = $state("");
  let selectedGroup = $state<CommandGroupKey>("priority_alerts");
  let refreshSeconds = $state(0), large = $state(false);
  let online = $state(true), visible = $state(true), fullscreen = $state(false), fullscreenSupported = $state(false);
  let fullscreenError = $state("");
  let container = $state<HTMLElement | null>(null);
  let lastAttempt = 0;
  let read: AbortController | null = null;
  const healthLabels = { healthy: "Verified healthy", degraded: "Degraded", critical: "Critical", unavailable: "Confirmed unavailable", unknown: "Unknown evidence" };
  const collectorLabels = { connected: "Current connected", disconnected: "Disconnected", stale: "Stale", unseen: "Never observed / awaiting approval", unverified: "Unverified", disabled: "Disabled" };
  let estate = $derived(projection?.estate.status === "available" ? projection.estate : null);
  let group = $derived(projection?.groups[selectedGroup] || null);
  let readMode = $derived(!online ? "Polling paused · browser offline" : !visible ? "Polling paused · page hidden" : error ? "Refresh paused · explicit retry required" : refreshSeconds ? `Polling every ${refreshSeconds}s · no live stream` : "Manual projection refresh · no live stream");
  const attentionMetrics: Array<{ key: CommandGroupKey; label: string; note: string }> = [
    { key: "critical_unacknowledged", label: "Critical attention", note: "Firing, unacknowledged alerts" },
    { key: "priority_alerts", label: "Active alerts", note: "Full permitted firing-alert total" },
    { key: "active_incidents", label: "Active incidents", note: "Excludes closed and resolved" },
    { key: "stale_collectors", label: "Collection gaps", note: "Stale, missing or future-clock records" },
  ];
  const commitments: CommandGroupKey[] = ["overdue_acknowledgements", "failed_pages", "major_incidents", "unowned", "monitoring_failures"];

  async function load() {
    read?.abort(); const controller = new AbortController(); read = controller;
    loading = true; error = ""; projection = null; lastAttempt = Date.now();
    const requestedWorkspace = workspaceId, requestedBase = base, requestedSites = sites ? [...sites] : null;
    try {
      const value = await request<unknown>(`${requestedBase}/command-center`, { signal: controller.signal, cache: "no-store" });
      if (controller.signal.aborted || requestedWorkspace !== workspaceId || requestedBase !== base) return;
      projection = parseCommandProjection(value, requestedWorkspace, requestedSites);
    } catch (cause) { if (!controller.signal.aborted) error = cause instanceof Error ? cause.message : "The command projection read failed."; }
    finally { if (!controller.signal.aborted) loading = false; }
  }
  $effect(() => {
    const scope = JSON.stringify([base, workspaceId, sites, route]);
    if (scope) untrack(() => { selectedGroup = "priority_alerts"; refreshSeconds = 0; void load(); });
    return () => read?.abort();
  });
  onMount(() => {
    const connectivity = () => online = navigator.onLine;
    const visibility = () => visible = !document.hidden;
    const fullscreenChange = () => fullscreen = document.fullscreenElement === container;
    connectivity(); visibility(); fullscreenSupported = !!document.fullscreenEnabled && typeof container?.requestFullscreen === "function";
    window.addEventListener("online", connectivity); window.addEventListener("offline", connectivity);
    document.addEventListener("visibilitychange", visibility); document.addEventListener("fullscreenchange", fullscreenChange);
    const timer = setInterval(() => {
      if (refreshSeconds > 0 && online && visible && !loading && !error && Date.now() - lastAttempt >= refreshSeconds * 1000) void load();
    }, 1000);
    return () => { clearInterval(timer); window.removeEventListener("online", connectivity); window.removeEventListener("offline", connectivity); document.removeEventListener("visibilitychange", visibility); document.removeEventListener("fullscreenchange", fullscreenChange); };
  });
  onDestroy(() => read?.abort());
  async function toggleFullscreen() {
    fullscreenError = "";
    try { if (document.fullscreenElement === container) await document.exitFullscreen(); else await container?.requestFullscreen(); }
    catch { fullscreenError = "The browser did not enter or leave fullscreen. Use its display controls or retry."; }
  }
  function changeRefresh(event: Event) { refreshSeconds = Number((event.currentTarget as HTMLSelectElement).value); lastAttempt = Date.now(); }
</script>

<section class="command-workspace" class:wallboard={route === "wallboard"} class:large class:fullscreen bind:this={container} aria-label={route === "wallboard" ? "Wallboard projection" : "Command projection"}>
  <header class="command-toolbar">
    <div><h2>{route === "wallboard" ? "Operations wallboard display" : "Operational attention"}</h2><p class="projection-provenance">{projection ? `Projection ${formatTime(projection.as_of)} · ${projection.site_scope?.length ? projection.site_scope.join(", ") : "All permitted workspace sites"}` : "Projection not available"}</p><p class="refresh-mode">{readMode}</p></div>
    <div class="command-actions"><label>Projection refresh<select aria-label="Projection refresh interval" value={String(refreshSeconds)} onchange={changeRefresh}><option value="0">Manual</option><option value="30">Every 30 seconds</option><option value="60">Every 60 seconds</option><option value="120">Every 120 seconds</option></select></label><button class="button" onclick={load} disabled={loading}><NativeIcon name="refresh" size={14} />Refresh projection</button>
      {#if route === "wallboard"}<label>Display scale<select aria-label="Wallboard display scale" value={large ? "large" : "standard"} onchange={(event) => large = event.currentTarget.value === "large"}><option value="standard">Standard</option><option value="large">Large</option></select></label><button class="button" onclick={toggleFullscreen} disabled={!fullscreenSupported}>{fullscreen ? "Exit fullscreen" : "Enter fullscreen"}</button>{/if}
    </div>
  </header>
  {#if fullscreenError}<StatusNotice message={fullscreenError} tone="error" />{/if}
  {#if loading}<ReadState state="loading" title="Reading the command projection…" detail="Exact totals and measured estate evidence remain unknown until the read completes." />
  {:else if error}<StatusNotice title="Command projection unavailable" message={error} tone="error" onRetry={load} retryLabel="Retry projection" />
  {:else if projection}
    <div class="attention-metrics">
      {#each attentionMetrics as metric}<button class="attention-metric" class:metric-selected={selectedGroup === metric.key} aria-pressed={selectedGroup === metric.key} onclick={() => selectedGroup = metric.key}><span>{metric.label}</span><strong>{projection.groups[metric.key].total.toLocaleString()}</strong><small>{metric.note}</small></button>{/each}
    </div>
    <div class="attention-layout">
      <section class="panel attention-panel" aria-labelledby="attention-title">
        <div class="panel-head"><div><p class="eyebrow">SERVER-RANKED ATTENTION</p><h3 id="attention-title">What needs action first</h3></div><label>Attention queue<select bind:value={selectedGroup} aria-label="Attention queue">{#each Object.entries(commandGroups) as [key, meta]}<option value={key}>{meta.label} · {projection.groups[key as CommandGroupKey].total}</option>{/each}</select></label></div>
        {#if group}<p class="sample-note">{group.items.length} shown · {group.total.toLocaleString()} total · {group.more_available ? "More records available in the owning queue" : "Complete group at this projection"}. Groups overlap; do not add their totals.</p>
          {#if group.items.length}<div class="attention-list">{#each group.items as row (`${row.kind}:${row.id}`)}<button class="attention-record" onclick={() => onOpen(row, row.kind)}><span class={`record-marker ${commandTone(String(row.severity || row.priority || row.state))}`} aria-hidden="true"></span><span class="record-main"><strong>{label(row.summary || row.name || row.id)}</strong><small>{row.kind} · {row.site || "Shared workspace context"} · {row.owner || "Owner not recorded"}</small><span class="record-provenance">{row.evidence_status === "future_clock" ? "Observation clock is in the future" : row.evidence_status === "not_observed" ? "No observation clock recorded" : `Observation recorded ${formatTime(String(row.observed_at || row.last_seen || ""))}`}</span>{#if row.ack_deadline_at || row.next_update_at}<small class="deadline">{deadlineState(row.ack_deadline_at || row.next_update_at, projection.as_of)} · {formatTime(String(row.ack_deadline_at || row.next_update_at))}</small>{/if}{#if selectedGroup === "recent_changes"}<small>Record updated {formatTime(row.updated_at)}</small>{/if}</span><span class="record-state">{label(row.severity || row.priority)}<small>{label(row.state)}</small></span></button>{/each}</div>
          {:else}<ReadState state="empty" title={selectedGroup === "priority_alerts" ? "No active fault records returned" : `No ${commandGroups[selectedGroup].label.toLowerCase()} returned`} detail="A successful empty attention group does not establish infrastructure, collection or ingestion health." />{/if}
        {/if}
        <footer class="queue-footer"><button class="button" onclick={() => onNavigate(commandGroups[selectedGroup].route)}>Open owning queue</button>{#if selectedGroup === "recent_changes"}<span>Latest alert/incident updates over 15 minutes; not a complete change ledger.</span>{/if}</footer>
      </section>
      <section class="panel commitments" aria-labelledby="commitments-title"><div class="panel-head"><div><p class="eyebrow">RESPONSE COMMITMENTS</p><h3 id="commitments-title">Deadlines and ownership</h3></div></div><div class="commitment-list">{#each commitments as key}<button aria-pressed={selectedGroup === key} onclick={() => selectedGroup = key}><span>{commandGroups[key].label}</span><strong>{projection.groups[key].total.toLocaleString()}</strong></button>{/each}</div><p class="measurement-copy">Acknowledgement deadlines are evaluated at the server projection clock. Failed delivery, ambiguous delivery and responder acknowledgement remain separate evidence.</p></section>
    </div>
    {#if projection.estate.status === "unavailable"}<StatusNotice title="Estate aggregates unavailable" message={`${projection.estate.reason} Attention totals above remain available. Budget: ${projection.estate.limit} scoped records per estate family.`} tone="warning" />
    {:else if estate}
      <div class="estate-layout">
        <section class="panel estate-panel" aria-labelledby="health-title"><div class="panel-head"><div><p class="eyebrow">INFRASTRUCTURE EVIDENCE</p><h3 id="health-title">Asset availability assessment</h3></div><span>{estate.asset_total.toLocaleString()} assets</span></div><dl class="bucket-list">{#each healthKeys as key}<div><dt><i class={`record-marker ${commandTone(key)}`} aria-hidden="true"></i>{healthLabels[key]}</dt><dd>{estate.health[key].toLocaleString()}</dd></div>{/each}</dl><p class="measurement-copy">Current event-fed availability uses a 300s window and a verified collector binding. Healthy also requires approved periodic checks current. Unknown remains unknown; these counts are not historical uptime.</p><button class="button panel-link" onclick={() => onNavigate("assets")}>Review asset inventory</button></section>
        <section class="panel estate-panel" aria-labelledby="collection-title"><div class="panel-head"><div><p class="eyebrow">COLLECTION EVIDENCE</p><h3 id="collection-title">Periodic coverage and collectors</h3></div></div><dl class="bucket-list coverage-counts"><div><dt>Assets with current approved coverage</dt><dd>{estate.coverage.covered_assets} / {estate.asset_total}</dd></div><div><dt>Current / expected periodic checks</dt><dd>{estate.coverage.current_checks} / {estate.coverage.expected_checks}</dd></div><div><dt>Assets without a monitoring profile</dt><dd>{estate.coverage.unprofiled_assets}</dd></div></dl><details class="collector-details"><summary>Collector state · {estate.collectors.total} records · {estate.collectors.connected} current · {estate.collectors.stale} stale</summary><dl class="bucket-list">{#each collectorKeys as key}<div><dt>{collectorLabels[key]}</dt><dd>{estate.collectors[key]}</dd></div>{/each}</dl></details><p class="measurement-copy">Collector heartbeat and periodic coverage do not establish ingestion or storage health. Ingestion and host performance are not measured by this projection.</p><div class="panel-links"><button class="button" onclick={() => onNavigate("collection_dashboard")}>Inspect collection health</button><button class="button" onclick={() => onNavigate("infrastructure")}>Inspect host metrics</button></div></section>
      </div>
      <section class="panel service-context" aria-labelledby="service-context-title"><div class="panel-head"><div><p class="eyebrow">RECORDED SERVICE CONTEXT</p><h3 id="service-context-title">Services and ownership</h3></div><button class="button" onclick={() => onNavigate("services")}>Review services</button></div><p class="sample-note">{estate.services.length} shown · {estate.service_total} permitted services. Recorded state is not measured service availability or proven blast radius.</p>{#if estate.services.length}<div class="service-summary-list">{#each estate.services as service (service.id)}<div><strong>{service.name || service.id}</strong><span>{service.state || "Unknown recorded state"} · {service.owner || "Owner not recorded"}</span><small>{service.site || "Shared workspace context"} · {formatTime(service.last_seen || service.updated_at)}</small></div>{/each}</div>{:else}<ReadState state="empty" title="No service context returned" detail="Service absence does not establish availability or dependency coverage." />{/if}</section>
      {#if route === "overview" && estate.assets.length}<section class="panel table-panel" aria-labelledby="asset-evidence-title"><div class="panel-head"><div><p class="eyebrow">BOUNDED ASSET SAMPLE</p><h3 id="asset-evidence-title">Assets to assess</h3></div><span>{estate.assets.length} shown · {estate.asset_total} total</span></div><!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard users must focus this horizontal scroll region to read every evidence column.) -->
<div class="table-scroll" role="region" aria-label="Asset evidence table" tabindex="0"><table><thead><tr><th>Asset</th><th>Assessment</th><th>Observed state / freshness</th><th>Coverage</th><th>Last observation</th></tr></thead><tbody>{#each estate.assets as asset (asset.id)}<tr><td><strong>{asset.name || asset.id}</strong><small>{asset.type} · {asset.site || "Site not recorded"}</small></td><td>{healthLabels[asset.state as keyof typeof healthLabels]}</td><td>{asset.observed_state || "Unknown"} · {asset.freshness}</td><td>{asset.coverage_state}</td><td>{formatTime(asset.last_seen)}</td></tr>{/each}</tbody></table></div></section>{/if}
      <details class="projection-definition"><summary>Measurement definitions and aggregate limits</summary><p>{estate.definition}</p><p>Per-family estate budget: {estate.limit}. Asset and service lists are limited to six metadata records.</p></details>
    {/if}
    <p class="projection-note">{projection.measurement_note}</p>
  {/if}
</section>

<style>
  .command-workspace { display: grid; gap: var(--space-4); min-width: 0; }
  .command-toolbar { display: flex; align-items: start; justify-content: space-between; gap: var(--space-4); }
  .command-toolbar h2 { font-size: var(--font-size-lg); margin: 0; }
  .projection-provenance, .refresh-mode { color: var(--muted); font-size: var(--font-size-metadata); margin: var(--space-1) 0 0; overflow-wrap: anywhere; }
  .command-actions { display: flex; align-items: end; justify-content: end; gap: var(--space-2); flex-wrap: wrap; }
  label { display: grid; gap: var(--space-1); font-size: var(--font-size-metadata); color: var(--muted); }
  select { max-width: 100%; font-size: var(--font-size-xs); }
  .command-actions .button { display: inline-flex; align-items: center; gap: var(--space-1); }
  .attention-metrics { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: var(--space-3); }
  .attention-metric { min-width: 0; display: grid; gap: var(--space-2); padding: var(--space-4); text-align: left; border: 1px solid var(--border); border-radius: var(--radius-md); background: var(--surface); color: var(--text); }
  .attention-metric > span, .attention-metric small { color: var(--muted); font-size: var(--font-size-metadata); }
  .attention-metric strong { font-size: var(--font-size-kpi); font-variant-numeric: tabular-nums; line-height: 1.2; }
  .attention-metric.metric-selected { border-color: var(--color-brand-primary); box-shadow: inset 0 2px var(--color-brand-primary); }
  .attention-layout { display: grid; grid-template-columns: minmax(0, 1.7fr) minmax(260px, 1fr); gap: var(--space-4); align-items: start; }
  h3 { font-size: var(--font-size-lg); margin: var(--space-1) 0; }
  .panel-head { gap: var(--space-3); flex-wrap: wrap; padding: var(--space-4); }
  .panel-head label { min-width: 0; max-width: 100%; }
  .sample-note { font-size: var(--font-size-metadata); color: var(--muted); margin: 0; padding: var(--space-3) var(--space-4); border-bottom: 1px solid var(--border); }
  .attention-record { display: flex; align-items: start; gap: var(--space-3); width: 100%; background: transparent; color: var(--text); text-align: left; border: 0; border-bottom: 1px solid var(--border); padding: var(--space-3) var(--space-4); }
  .attention-record:hover { background: var(--color-surface-hover); }
  .record-main { display: grid; gap: var(--space-1); min-width: 0; flex: 1; overflow-wrap: anywhere; }
  .record-main strong { font-size: var(--font-size-base); font-weight: var(--font-weight-semibold); }
  .record-main small, .record-state small, .record-provenance { display: block; color: var(--muted); font-size: var(--font-size-metadata); }
  .record-state { text-align: right; font-size: var(--font-size-xs); }
  .record-marker { display: inline-block; width: 6px; height: 6px; flex-shrink: 0; border-radius: 50%; background: var(--color-status-unknown); margin-top: 6px; }
  .record-marker.critical { background: var(--color-severity-critical); }.record-marker.warning { background: var(--color-severity-medium); }.record-marker.healthy { background: var(--color-status-healthy); }
  .queue-footer { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3); padding: var(--space-3) var(--space-4); }
  .queue-footer span { color: var(--muted); font-size: var(--font-size-metadata); max-width: 50ch; }
  .commitment-list { padding-inline: var(--space-4); }
  .commitment-list button { display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); width: 100%; text-align: left; color: var(--text); background: transparent; border: 0; border-bottom: 1px solid var(--border); padding: var(--space-3) 0; font-size: var(--font-size-xs); }
  .commitment-list button[aria-pressed="true"] { color: var(--color-link-fg); }
  .measurement-copy { margin: 0; padding: var(--space-3) var(--space-4); color: var(--muted); font-size: var(--font-size-metadata); }
  .estate-layout { display: grid; grid-template-columns: 1fr 1fr; gap: var(--space-4); align-items: start; }
  .bucket-list { margin: 0; padding: var(--space-2) var(--space-4); }
  .bucket-list > div { display: flex; align-items: start; justify-content: space-between; gap: var(--space-4); padding-block: var(--space-2); border-bottom: 1px solid var(--border); font-size: var(--font-size-xs); }
  .bucket-list dt { display: flex; align-items: start; gap: var(--space-2); color: var(--muted); }.bucket-list dd { margin: 0; white-space: nowrap; font-variant-numeric: tabular-nums; font-weight: var(--font-weight-semibold); }
  .panel-link { margin: 0 var(--space-4) var(--space-4); }.panel-links { display: flex; flex-wrap: wrap; gap: var(--space-2); padding: 0 var(--space-4) var(--space-4); }
  .collector-details { padding: var(--space-2) var(--space-4); color: var(--muted); font-size: var(--font-size-xs); }.collector-details .bucket-list { padding-inline: 0; }
  summary { cursor: pointer; }
  .service-summary-list { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); padding: var(--space-4); gap: var(--space-4); }
  .service-summary-list > div { display: grid; gap: var(--space-1); overflow-wrap: anywhere; }.service-summary-list span, .service-summary-list small { color: var(--muted); font-size: var(--font-size-metadata); }
  .projection-definition, .projection-note { color: var(--muted); font-size: var(--font-size-metadata); overflow-wrap: anywhere; }.projection-note { margin: 0; }
  .fullscreen { height: 100dvh; padding: var(--space-6); overflow: auto; background: var(--bg); color: var(--text); align-content: start; }
  .large { --font-size-metadata: 13px; --font-size-xs: 14px; --font-size-base: 16px; --font-size-lg: 20px; --font-size-kpi: 40px; }
  .wallboard .attention-list { max-height: clamp(180px, 22vh, 260px); overflow-y: auto; scrollbar-gutter: stable; }
  .wallboard .attention-record { padding-block: var(--space-2); }
  .wallboard .service-summary-list { grid-template-columns: repeat(3, minmax(0, 1fr)); }
  @media (max-width: 1100px) { .command-toolbar { flex-direction: column; }.command-actions { justify-content: start; }.attention-layout { grid-template-columns: minmax(0, 1.5fr) minmax(240px, 1fr); } }
  @media (max-width: 760px) { .attention-layout, .estate-layout { grid-template-columns: 1fr; }.attention-metrics { grid-template-columns: repeat(2, minmax(0, 1fr)); }.service-summary-list, .wallboard .service-summary-list { grid-template-columns: 1fr; }.panel-head { align-items: start; }.command-actions { align-items: end; }.attention-record { gap: var(--space-2); }.fullscreen { padding: var(--space-4); } }
</style>
