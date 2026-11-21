<script lang="ts">
  import { onMount } from "svelte";
  import { formatTime, label, request, type Entity, type Snapshot } from "./api";

  export let route = "";
  export let base = "";
  export let snapshot: Snapshot | null = null;
  export let onOpen: (row: Entity) => void = () => undefined;

  type Connector = Entity & { collector_config?: Record<string, unknown> };
  type Telemetry = { as_of?: string; last_sample_at?: string; series?: Array<Record<string, unknown>>; values?: Array<Record<string, unknown>>; [key: string]: unknown };
  type Flow = { as_of?: string; from?: string; to?: string; bytes?: string; packets?: string; records?: number; visibility?: string; sampling_status?: string; top_talkers?: Array<{ key: string; bytes: string; records: number }>; items?: Array<Record<string, unknown>>; measurement_note?: string };
  type Sensor = { source_id?: string; name?: string; engine?: string; from?: string; to?: string; total?: number; retained_records?: number; coverage?: { state?: string; loss_state?: string; measurement_note?: string }; findings?: Array<Record<string, unknown>>; items?: Array<Record<string, unknown>>; measurement_note?: string };

  let connectors: Connector[] = [];
  let sourceRows: Entity[] = [];
  let selectedConnector = "";
  let selectedSource = "";
  let connectorError = "";
  let sourceError = "";
  let telemetry: Telemetry | null = null;
  let telemetryError = "";
  let flow: Flow | null = null;
  let flowError = "";
  let sensor: Sensor | null = null;
  let sensorError = "";
  let metric = "telegraf_cpu_usage_idle";
  let flowGroup = "source";
  let query = "";
  let busy = false;

  $: selected = connectors.find((item) => item.id === selectedConnector) || null;
  $: source = sourceRows.find((item) => item.id === selectedSource) || null;
  $: recentAlerts = (Array.isArray(snapshot?.alerts) ? snapshot?.alerts as Entity[] : []).slice(0, 10);
  $: recentIncidents = (Array.isArray(snapshot?.incidents) ? snapshot?.incidents as Entity[] : []).slice(0, 10);

  onMount(() => {
    if (["infrastructure", "metrics", "flows"].includes(route)) loadConnectors();
    if (route === "network") loadSources();
  });

  async function loadConnectors() {
    connectorError = ""; connectors = [];
    try {
      const page = await request<{ items?: Connector[] }>(`${base}/connectors?limit=100&sort=id`);
      connectors = Array.isArray(page.items) ? page.items : [];
      selectedConnector = connectors[0]?.id || "";
    } catch (error) { connectorError = error instanceof Error ? error.message : "Collector lookup failed."; }
  }

  async function loadSources() {
    sourceError = ""; sourceRows = [];
    try {
      const result = await request<{ items?: Entity[] }>(`${base}/logs/sources?limit=100`);
      sourceRows = (result.items || []).filter((item) => ["zeek", "suricata"].includes(String(item.source_type || item.type)) && item.state === "enabled");
      selectedSource = sourceRows[0]?.id || "";
    } catch (error) { sourceError = error instanceof Error ? error.message : "Network sensor lookup failed."; }
  }

  async function readTelemetry() {
    if (!selectedConnector) return;
    busy = true; telemetry = null; telemetryError = "";
    const end = new Date(); const start = new Date(end.getTime() - 900_000);
    try { telemetry = await request<Telemetry>(`${base}/connectors/${encodeURIComponent(selectedConnector)}/telemetry?${new URLSearchParams({ metric, start: start.toISOString(), end: end.toISOString() })}`); }
    catch (error) { telemetryError = error instanceof Error ? error.message : "Metric evidence unavailable."; }
    finally { busy = false; }
  }

  async function readFlow() {
    if (!selectedConnector) return;
    busy = true; flow = null; flowError = "";
    try { flow = await request<Flow>(`${base}/connectors/${encodeURIComponent(selectedConnector)}/flows?${new URLSearchParams({ window: "1h", group: flowGroup, ...(query.trim() ? { q: query.trim() } : {}) })}`); }
    catch (error) { flowError = error instanceof Error ? error.message : "Flow evidence unavailable."; }
    finally { busy = false; }
  }

  async function readSensor() {
    if (!selectedSource) return;
    busy = true; sensor = null; sensorError = "";
    try { sensor = await request<Sensor>(`${base}/network/sources/${encodeURIComponent(selectedSource)}?window=1h`); }
    catch (error) { sensorError = error instanceof Error ? error.message : "Network security evidence unavailable."; }
    finally { busy = false; }
  }

  function bytes(value: unknown): string { if (typeof value !== "string" || !/^\d+$/.test(value)) return "Unknown"; return BigInt(value).toLocaleString(); }
  function rowTitle(row: Entity) { return label(row.name || row.summary || row.asset_name || row.id); }
</script>

{#if route === "investigation"}
  <section class="p0-workspace investigation-workspace"><div class="p0-intro"><p class="eyebrow">INVESTIGATION WORKSPACE</p><h2>Follow the evidence across entities and time</h2><p>Choose a permitted alert or incident to open its source-backed context. Empty lists mean no records were returned by the current snapshot, not that the estate is healthy.</p></div><div class="investigation-columns"><section class="panel"><div class="panel-head"><div><p class="eyebrow">ACTIVE ALERTS</p><h3>Signals requiring review</h3></div></div>{#if recentAlerts.length}{#each recentAlerts as row}<button class="p0-record" on:click={() => onOpen(row)}><span class="severity"></span><span><strong>{rowTitle(row)}</strong><small>{label(row.asset_name || row.site)} · {formatTime(String(row.observed_at || row.updated_at || ""))}</small></span><span class="state">{label(row.severity)}</span></button>{/each}{:else}<div class="empty"><strong>No alert records in this snapshot</strong><p>Load the alert queue after confirming collection coverage.</p></div>{/if}</section><section class="panel"><div class="panel-head"><div><p class="eyebrow">INCIDENT COMMAND</p><h3>Coordinated response</h3></div></div>{#if recentIncidents.length}{#each recentIncidents as row}<button class="p0-record" on:click={() => onOpen(row)}><span class="severity warning"></span><span><strong>{rowTitle(row)}</strong><small>{label(row.owner)} · {formatTime(String(row.updated_at || ""))}</small></span><span class="state">{label(row.state)}</span></button>{/each}{:else}<div class="empty"><strong>No incidents in this snapshot</strong><p>Incident context becomes available when an authorized record is selected.</p></div>{/if}</section></div></section>
{:else if route === "infrastructure" || route === "metrics"}
  <section class="p0-workspace"><div class="p0-intro"><p class="eyebrow">{route === "metrics" ? "METRIC EXPLORER" : "INFRASTRUCTURE TELEMETRY"}</p><h2>{route === "metrics" ? "Explore a measured series" : "Host health from approved collectors"}</h2><p>Values below come from the authorized collector and telemetry endpoint. Missing or stale readings remain explicitly unknown.</p></div>{#if connectorError}<div class="notice error" role="alert"><strong>Collector inventory unavailable</strong><span>{connectorError}</span><button class="button" on:click={loadConnectors}>Retry</button></div>{:else if !connectors.length}<div class="loading-panel" aria-busy="true"><strong>Reading permitted collectors…</strong><span>No metric value is shown until the collector page completes.</span></div>{:else}<div class="p0-controls"><label>Collector<select bind:value={selectedConnector}><option value="">Select a collector</option>{#each connectors as connector}<option value={connector.id}>{rowTitle(connector)} · {label(connector.site)}</option>{/each}</select></label><label>Metric name<input bind:value={metric} placeholder="telegraf_cpu_usage_idle" /></label><button class="button primary" on:click={readTelemetry} disabled={busy || !selectedConnector}>{busy ? "Reading…" : "Read telemetry"}</button></div>{#if telemetryError}<div class="notice error" role="alert"><strong>Telemetry unavailable</strong><span>{telemetryError}</span></div>{:else if telemetry}<div class="p0-evidence"><div class="evidence-kpis"><div><span>Series returned</span><strong>{Array.isArray(telemetry.series) ? telemetry.series.length : Array.isArray(telemetry.values) ? telemetry.values.length : "Unknown"}</strong></div><div><span>Evaluation clock</span><strong>{formatTime(String(telemetry.as_of || ""))}</strong></div><div><span>Last sample</span><strong>{formatTime(String(telemetry.last_sample_at || ""))}</strong></div></div><details open><summary>Raw authorized metric response</summary><pre>{JSON.stringify(telemetry, null, 2)}</pre></details></div>{:else}<div class="empty"><strong>Choose a collector and metric</strong><p>The explorer will show the returned series, dimensions, evaluation clock and missing-data state.</p></div>{/if}{/if}</section>
{:else if route === "flows"}
  <section class="p0-workspace"><div class="p0-intro"><p class="eyebrow">FLOW ANALYTICS</p><h2>Traffic evidence, ranked by conversation</h2><p>Totals and talkers are reported by the flow exporter. Absence of records does not establish zero traffic.</p></div>{#if connectorError}<div class="notice error" role="alert"><strong>Exporter inventory unavailable</strong><span>{connectorError}</span></div>{:else if !connectors.length}<div class="loading-panel" aria-busy="true"><strong>Reading permitted exporters…</strong><span>Exporter absence is unknown until the lookup completes.</span></div>{:else}<div class="p0-controls"><label>Exporter<select bind:value={selectedConnector}>{#each connectors as connector}<option value={connector.id}>{rowTitle(connector)} · {label(connector.site)}</option>{/each}</select></label><label>Group by<select bind:value={flowGroup}><option value="source">Source address</option><option value="destination">Destination address</option><option value="destination_port">Destination port</option><option value="conversation">Conversation</option></select></label><label>Filter<input bind:value={query} placeholder="protocol, IP or port" /></label><button class="button primary" on:click={readFlow} disabled={busy}>{busy ? "Reading…" : "Read flows"}</button></div>{#if flowError}<div class="notice error" role="alert"><strong>Flow evidence unavailable</strong><span>{flowError}</span></div>{:else if flow}<div class="p0-evidence"><div class="evidence-kpis"><div><span>Reported bytes</span><strong>{bytes(flow.bytes)}</strong></div><div><span>Reported packets</span><strong>{bytes(flow.packets)}</strong></div><div><span>Flow records</span><strong>{flow.records ?? "Unknown"}</strong></div><div><span>Visibility</span><strong>{label(flow.visibility)}</strong></div></div>{#if flow.top_talkers?.length}<h3>Top talkers</h3><ol class="ranked-list">{#each flow.top_talkers as talker}<li><span><strong>{talker.key}</strong><small>{talker.records} records</small></span><b>{bytes(talker.bytes)} bytes</b></li>{/each}</ol>{:else}<div class="empty"><strong>No records matched this interval</strong><p>This is a completed flow read; it does not establish zero traffic.</p></div>{/if}<p class="measurement-note">{label(flow.measurement_note)} · {formatTime(String(flow.from || ""))} → {formatTime(String(flow.to || ""))}</p></div>{:else}<div class="empty"><strong>Choose an exporter and interval</strong><p>Flow totals, top talkers and retained records appear only after a successful read.</p></div>{/if}{/if}</section>
{:else if route === "network"}
  <section class="p0-workspace"><div class="p0-intro"><p class="eyebrow">NETWORK SECURITY</p><h2>Network metadata and detections</h2><p>Zeek and Suricata are treated as telemetry sources. Sensor absence, capture loss and findings remain separate states.</p></div>{#if sourceError}<div class="notice error" role="alert"><strong>Network sensor lookup unavailable</strong><span>{sourceError}</span><button class="button" on:click={loadSources}>Retry</button></div>{:else if !sourceRows.length}<div class="empty panel"><strong>No enabled Zeek or Suricata sensors</strong><p>Register and enable a permitted network metadata source before expecting detections or coverage.</p></div>{:else}<div class="p0-controls"><label>Sensor<select bind:value={selectedSource}><option value="">Select a sensor</option>{#each sourceRows as item}<option value={item.id}>{rowTitle(item)} · {label(item.source_type || item.type)}</option>{/each}</select></label><button class="button primary" on:click={readSensor} disabled={busy || !selectedSource}>{busy ? "Reading…" : "Read sensor evidence"}</button></div>{#if sensorError}<div class="notice error" role="alert"><strong>Sensor evidence unavailable</strong><span>{sensorError}</span></div>{:else if sensor}<div class="p0-evidence"><div class="evidence-kpis"><div><span>Engine</span><strong>{label(sensor.engine)}</strong></div><div><span>Records</span><strong>{sensor.total ?? "Unknown"}</strong></div><div><span>Coverage</span><strong>{label(sensor.coverage?.state)}</strong></div><div><span>Findings</span><strong>{sensor.findings?.length ?? "Unknown"}</strong></div></div>{#if sensor.findings?.length}<h3>Point findings</h3>{#each sensor.findings as finding}<button class="p0-record" on:click={() => onOpen(finding as Entity)}><span class="severity critical"></span><span><strong>{label(finding.name || finding.id)}</strong><small>{label(finding.state)} · {label(finding.owner_id)}</small></span><span class="state">{label(finding.disposition)}</span></button>{/each}{:else}<div class="empty"><strong>No findings in this sensor snapshot</strong><p>Absence of findings is not a coverage claim.</p></div>{/if}<p class="measurement-note">{label(sensor.coverage?.measurement_note || sensor.measurement_note)} · {formatTime(String(sensor.from || ""))} → {formatTime(String(sensor.to || ""))}</p></div>{:else}<div class="empty"><strong>Choose a sensor and interval</strong><p>The evidence view will show capture coverage, loss state, retained metadata and findings.</p></div>{/if}{/if}</section>
{:else}
  <section class="p0-workspace"><div class="panel hero-panel"><p class="eyebrow">P0 INVESTIGATION CONTEXT</p><h2>Select a source record to inspect its evidence</h2><p>This route is available from the alert and incident queues. The drawer keeps record identity, source clocks and ownership visible while deeper route parity is ported.</p></div></section>
{/if}
