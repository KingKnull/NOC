<script lang="ts">
  import { onMount } from "svelte";
  import { formatTime, label, request, type Entity } from "./api";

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
</script>

<section class="log-intelligence-workspace" aria-busy={loading}>
  <div class="p0-intro"><p class="eyebrow">LOG INTELLIGENCE</p><h2>{title}</h2><p>Every value is read from the selected workspace. Unknown, stale and empty states remain visible instead of being inferred.</p></div>
  <div class="workspace-toolbar"><div class="filter-search"><span>⌕</span><input bind:value={search} placeholder="Filter returned records" aria-label="Filter returned records" /></div><button class="button" onclick={load} disabled={loading}>{loading ? "Reading…" : "Refresh"}</button></div>
  {#if error}<div class="notice error" role="alert"><strong>Log intelligence unavailable</strong><span>{error}</span><button class="button" onclick={load}>Retry</button></div>
  {:else if loading}<div class="loading-panel" aria-busy="true"><div class="spinner"></div><strong>Reading authorized log evidence…</strong><span>No metric or detector status is shown until the read completes.</span></div>
  {:else if route === "log_dashboard"}<div class="intelligence-grid"><article class="kpi"><span>Events ingested</span><strong>{numberValue("total_events", "events", "count")}</strong><small>Returned by analytics overview</small></article><article class="kpi"><span>Events per second</span><strong>{numberValue("eps", "events_per_second")}</strong><small>Source-backed measurement</small></article><article class="kpi warning"><span>Ingestion failures</span><strong>{numberValue("ingestion_failures", "failed")}</strong><small>Current analytics window</small></article><article class="kpi"><span>Data freshness</span><strong>{formatTime(String(value("as_of") || value("server_time") || ""))}</strong><small>Evaluation clock</small></article><section class="panel intelligence-panel"><div class="panel-head"><div><p class="eyebrow">VOLUME</p><h3>Event volume over time</h3></div></div><pre>{JSON.stringify(value("volume") || { state: "No volume series returned" }, null, 2)}</pre></section><section class="panel intelligence-panel"><div class="panel-head"><div><p class="eyebrow">SOURCE HEALTH</p><h3>Top sources and current health</h3></div></div><pre>{JSON.stringify(value("sources") || value("health") || { state: "No source health returned" }, null, 2)}</pre></section></div>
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
  .intelligence-panel pre { max-height: 300px; overflow: auto; color: var(--muted); white-space: pre-wrap; }
  .state-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 10px; }
  .state-grid div { border: 1px solid var(--border); padding: 12px; display: grid; gap: 8px; }
  .state-grid span { color: var(--muted); font-size: 12px; }
  .state-grid strong { font-size: 13px; }
  @media (max-width: 900px) { .intelligence-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } .intelligence-panel { grid-column: 1 / -1; } .state-grid { grid-template-columns: 1fr; } }
  @media (max-width: 600px) { .intelligence-grid { grid-template-columns: 1fr; } .workspace-toolbar { align-items: stretch; flex-direction: column; } }
</style>
