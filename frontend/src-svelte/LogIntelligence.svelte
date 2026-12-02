<script lang="ts">
  import { onMount } from "svelte";
  import { formatTime, label, request, type Entity } from "./api";
  import { normalizeRankBars, normalizeTimelineBuckets, type TimelineBucket } from "./charts";

  interface Props {
    route?: string;
    base?: string;
    onOpen?: (row: Entity, kind?: string) => void;
  }

  let { route = "log_dashboard", base = "", onOpen = () => undefined }: Props = $props();

  type Page = { items?: Entity[]; events?: Entity[]; total?: number; count?: number; complete?: boolean; [key: string]: unknown };
  let page = $state.raw<Page | null>(null);
  let loading = $state(false);
  let error = $state("");
  let search = $state("");

  let title = $derived(({
    log_dashboard: "Log environment at a glance",
    anomalies: "Explainable deviations requiring review",
    sources: "Source health and schema coverage",
    anomaly_detectors: "Deterministic detector control",
    baselines: "Normal behavior and learning state",
    saved_searches: "Search library",
    collection_dashboard: "Collection pipeline health",
    quarantine: "Quarantined event evidence",
  } as Record<string, string>)[route] || "Log intelligence");
  let items = $derived((page?.items || page?.events || []).filter((row) => {
    const q = search.trim().toLowerCase();
    return !q || [row.name, row.id, row.state, row.source_name, row.hostname, row.detector_type, row.description].some((value) => String(value || "").toLowerCase().includes(q));
  }));

  onMount(load);

  async function load() {
    loading = true; error = ""; page = null;
    try {
      if (route === "log_dashboard") {
        const [overview, volume, health, sources] = await Promise.all([
          request<Page>(`${base}/logs/analytics/overview`),
          request<Page>(`${base}/logs/analytics/volume?window=24h`),
          request<Page>(`${base}/logs/health`),
          request<Page>(`${base}/logs/analytics/sources?window=24h`),
        ]);
        page = { ...overview, volume, health, sources };
      } else if (route === "collection_dashboard") {
        page = await request<Page>(`${base}/logs/health`);
      } else if (route === "anomalies") {
        page = await request<Page>(`${base}/logs/anomalies?limit=100`);
      } else if (route === "sources") {
        page = await request<Page>(`${base}/logs/sources?limit=100`);
      } else if (route === "anomaly_detectors") {
        page = await request<Page>(`${base}/logs/detectors?limit=100`);
      } else if (route === "baselines") {
        page = await request<Page>(`${base}/logs/baselines?limit=100`);
      } else if (route === "saved_searches") {
        page = await request<Page>(`${base}/logs/saved-searches?limit=100`);
      } else {
        page = await request<Page>(`${base}/logs/receipts?limit=100`);
      }
    } catch (cause) { error = cause instanceof Error ? cause.message : "The log intelligence read failed."; }
    finally { loading = false; }
  }

  function value(key: string): unknown { return page?.[key]; }
  function numberValue(...keys: string[]): number | string {
    for (const key of keys) { const candidate = value(key); if (typeof candidate === "number") return candidate.toLocaleString(); }
    return "Unknown";
  }
  function recordState(row: Entity): string { return label(row.state || row.status || row.health || row.freshness); }
  function rowName(row: Entity): string { return label(row.name || row.summary || row.event_type || row.detector_type || row.id); }

  let hoveredBucket = $state<TimelineBucket | null>(null);
  let volumeBuckets = $derived(normalizeTimelineBuckets(value("volume")));
  let maxBucket = $derived(Math.max(1, ...volumeBuckets.map((b) => b.total)));
  let sourceBars = $derived.by(() => {
    const srcObj = value("sources") as Page | undefined;
    return normalizeRankBars(srcObj?.sources || srcObj?.hosts || page?.sources, "count");
  });
  let severityBars = $derived.by(() => {
    const srcObj = value("sources") as Page | undefined;
    const volObj = value("volume") as Page | undefined;
    return normalizeRankBars(srcObj?.severities || volObj?.severities || page?.severities, "count");
  });
</script>

<section class="log-intelligence-workspace" aria-busy={loading}>
  <div class="p0-intro"><p class="eyebrow">LOG INTELLIGENCE</p><h2>{title}</h2><p>Every value is read from the selected workspace. Unknown, stale and empty states remain visible instead of being inferred.</p></div>
  <div class="workspace-toolbar"><div class="filter-search"><span>⌕</span><input bind:value={search} placeholder="Filter returned records" aria-label="Filter returned records" /></div><button class="button" onclick={load} disabled={loading}>{loading ? "Reading…" : "Refresh"}</button></div>
  {#if error}<div class="notice error" role="alert"><strong>Log intelligence unavailable</strong><span>{error}</span><button class="button" onclick={load}>Retry</button></div>
  {:else if loading}<div class="loading-panel" aria-busy="true"><div class="spinner"></div><strong>Reading authorized log evidence…</strong><span>No metric or detector status is shown until the read completes.</span></div>
  {:else if route === "log_dashboard"}<div class="intelligence-grid"><article class="kpi"><span>Events ingested</span><strong>{numberValue("total_events", "events", "count")}</strong><small>Returned by analytics overview</small></article><article class="kpi"><span>Events per second</span><strong>{numberValue("events_per_second", "eps")}</strong><small>Source-backed measurement</small></article><article class="kpi warning"><span>Critical / Warning</span><strong>{numberValue("critical_events", "failed")} / {numberValue("warning_events")}</strong><small>Current analytics window</small></article><article class="kpi"><span>Data freshness</span><strong>{formatTime(String(value("as_of") || value("server_time") || ""))}</strong><small>Evaluation clock</small></article>
  <section class="panel intelligence-panel">
    <div class="panel-head">
      <div><p class="eyebrow">VOLUME</p><h3>Event volume over time</h3></div>
      {#if hoveredBucket}<output class="bucket-readout">{hoveredBucket.timestamp.slice(11, 19)}Z · <strong>{hoveredBucket.total.toLocaleString()}</strong> events</output>{/if}
    </div>
    {#if volumeBuckets.length}
      <svg class="volume-svg" viewBox="0 0 640 160" role="img" aria-label="24h log event volume histogram">
        <title>Log volume histogram</title>
        {#each volumeBuckets as bucket, idx (bucket.timestamp)}
          {@const barW = Math.max(4, (600 / volumeBuckets.length) - 2)}
          {@const x = 20 + idx * (600 / volumeBuckets.length)}
          {@const barH = Math.max(2, (bucket.total / maxBucket) * 120)}
          {@const critH = bucket.severities.critical ? (bucket.severities.critical / Math.max(1, bucket.total)) * barH : 0}
          {@const warnH = bucket.severities.warning ? (bucket.severities.warning / Math.max(1, bucket.total)) * barH : 0}
          <rect {x} y={136 - barH} width={barW} height={barH} rx="2" fill="var(--color-analytics, #8250df)" opacity="0.85" tabindex="0" role="graphics-symbol" aria-label={`${bucket.timestamp}: ${bucket.total} events`} onpointerenter={() => hoveredBucket = bucket} onfocus={() => hoveredBucket = bucket} onpointerleave={() => hoveredBucket = null} onblur={() => hoveredBucket = null} />
          {#if warnH > 0}<rect {x} y={136 - warnH - critH} width={barW} height={warnH} fill="#bf8700" pointer-events="none" />{/if}
          {#if critH > 0}<rect {x} y={136 - critH} width={barW} height={critH} fill="#cf222e" pointer-events="none" />{/if}
        {/each}
        <line x1="20" y1="136" x2="620" y2="136" stroke="var(--border)" stroke-width="1" />
        <text x="20" y="152" class="axis-label">{volumeBuckets[0].timestamp.slice(11, 16)}Z</text>
        <text x="620" y="152" text-anchor="end" class="axis-label">{volumeBuckets[volumeBuckets.length - 1].timestamp.slice(11, 16)}Z</text>
      </svg>
    {:else}
      <p class="muted">No time-bucketed log volume series returned in this window.</p>
    {/if}
    <details><summary>Raw volume analytics JSON</summary><pre>{JSON.stringify(value("volume") || { state: "No volume series returned" }, null, 2)}</pre></details>
  </section>
  <section class="panel intelligence-panel">
    <div class="panel-head"><div><p class="eyebrow">SOURCE &amp; SEVERITY DISTRIBUTION</p><h3>Top log emitters</h3></div></div>
    {#if sourceBars.length}
      <div class="bar-list">
        {#each sourceBars as bar (bar.key)}
          <div class="bar-row">
            <div class="bar-label"><strong>{bar.key}</strong><span>{bar.displayValue}</span></div>
            <div class="bar-track"><div class="bar-fill" style:width={`${bar.sharePct}%`}></div></div>
          </div>
        {/each}
      </div>
    {:else}
      <p class="muted">No active log sources matched in this window.</p>
    {/if}
    {#if severityBars.length}
      <div class="severity-chips">
        {#each severityBars as sev (sev.key)}<span class="state">{sev.key}: {sev.displayValue}</span>{/each}
      </div>
    {/if}
    <details><summary>Raw source health JSON</summary><pre>{JSON.stringify(value("sources") || value("health") || { state: "No source health returned" }, null, 2)}</pre></details>
  </section></div>
  {:else if route === "collection_dashboard"}<div class="intelligence-grid"><article class="kpi"><span>Pipeline state</span><strong>{label(value("state") || value("health"))}</strong><small>Searchability remains separate from agent status</small></article><article class="kpi"><span>Last successful ingestion</span><strong>{formatTime(String(value("last_successful_ingestion") || value("last_event_at") || ""))}</strong><small>Source clock</small></article><article class="kpi"><span>Parsing errors</span><strong>{numberValue("parsing_errors", "parse_errors")}</strong><small>Returned diagnostic total</small></article><article class="kpi warning"><span>Data freshness</span><strong>{formatTime(String(value("as_of") || ""))}</strong><small>Evaluation clock</small></article><section class="panel intelligence-panel full"><h3>Six-state ingestion diagnostic</h3><div class="state-grid">{#each ["Agent online", "Telemetry sending", "Telemetry received", "Telemetry parsed", "Events indexed", "Data searchable"] as stage}<div><span>{stage}</span><strong>Unknown until source evidence</strong></div>{/each}</div></section></div>
  {:else}<section class="panel table-panel"><div class="panel-head"><div><p class="eyebrow">{route.replaceAll("_", " ").toUpperCase()}</p><h3>{items.length} returned record{items.length === 1 ? "" : "s"}</h3></div><span class="muted">{page?.complete === false ? "Bounded page; more records exist" : "Current scoped read"}</span></div><div class="table-scroll"><table><thead><tr><th>Record</th><th>State</th><th>Entity / source</th><th>Observed</th><th>Evidence</th></tr></thead><tbody>{#each items as row}<tr tabindex="0" onclick={() => onOpen(row, route === "anomalies" ? "logs/anomalies" : route === "sources" ? "logs/sources" : "logs")} onkeydown={(event) => event.key === "Enter" && onOpen(row, route === "anomalies" ? "logs/anomalies" : "logs")}><td><strong>{rowName(row)}</strong><small>{label(row.id)}</small></td><td><span class="state">{recordState(row)}</span></td><td>{label(row.source_name || row.hostname || row.host || row.owner)}</td><td>{formatTime(String(row.observed_at || row.updated_at || row.last_seen || row.created_at || ""))}</td><td>{label(row.explanation || row.measurement_note || row.description || row.detector_type)}</td></tr>{/each}</tbody></table></div>{#if !items.length}<div class="empty"><strong>No records returned by this scoped read</strong><p>An empty result is distinct from unavailable telemetry. Confirm source configuration and time bounds.</p></div>{/if}</section>{/if}
</section>

<style>
  .log-intelligence-workspace { display: grid; gap: 16px; }
  .workspace-toolbar { display: flex; gap: 12px; align-items: center; }
  .workspace-toolbar .filter-search { flex: 1; }
  .intelligence-grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 14px; }
  .intelligence-panel { grid-column: span 2; min-height: 210px; }
  .intelligence-panel.full { grid-column: 1 / -1; }
  .intelligence-panel pre { max-height: 220px; overflow: auto; color: var(--muted); white-space: pre-wrap; font-size: 12px; }
  .volume-svg { width: 100%; height: auto; display: block; margin-bottom: 8px; }
  .volume-svg rect:focus-visible { outline: 2px solid var(--color-border-focus); }
  .axis-label { fill: var(--muted); font-size: 11px; font-family: var(--font-mono); }
  .bucket-readout { font-family: var(--font-mono); font-size: 12px; color: var(--text); }
  .bar-list { display: grid; gap: 10px; margin-bottom: 12px; }
  .bar-row { display: grid; gap: 4px; }
  .bar-label { display: flex; justify-content: space-between; font-size: 12px; }
  .bar-track { height: 7px; background: var(--elevated); border-radius: 4px; overflow: hidden; border: 1px solid var(--border); }
  .bar-fill { height: 100%; background: var(--color-analytics, #8250df); border-radius: 4px; }
  .severity-chips { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 10px; }
  .state-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; }
  .state-grid div { border: 1px solid var(--border); padding: 12px; display: grid; gap: 8px; }
  .state-grid span { color: var(--muted); font-size: 12px; }
  .state-grid strong { font-size: 13px; }
  @media (max-width: 900px) { .intelligence-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } .intelligence-panel { grid-column: 1 / -1; } .state-grid { grid-template-columns: 1fr; } }
  @media (max-width: 600px) { .intelligence-grid { grid-template-columns: 1fr; } .workspace-toolbar { align-items: stretch; flex-direction: column; } }
</style>
