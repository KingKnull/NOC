<script lang="ts">
  import { onMount, onDestroy } from "svelte";
  import { formatTime, label, request, type Entity, type Snapshot } from "./api";
  import TimeSeriesChart from "./TimeSeriesChart.svelte";
  import { extractTelemetrySeries, normalizeRankBars } from "./charts";
  import { parseCollectorTelemetry, type CollectorTelemetry } from "./collectorTelemetry";
  import { parseEntityPage } from "./entityPages";
  import PageNavigation from "./PageNavigation.svelte";

  interface Props {
    route?: string;
    base?: string;
    workspaceId?: string;
    snapshot?: Snapshot | null;
    onOpen?: (row: Entity) => void;
  }

  let {
    route = "",
    base = "",
    workspaceId = "",
    snapshot = null,
    onOpen = () => undefined
  }: Props = $props();

  type Connector = Entity & { collector_config?: Record<string, unknown> };
  let telemetryWindow = $state<"15m" | "1h" | "6h" | "24h">("15m");
  type Flow = { as_of?: string; from?: string; to?: string; bytes?: string; packets?: string; records?: number; visibility?: string; sampling_status?: string; top_talkers?: Array<{ key: string; bytes: string; records: number }>; items?: Array<Record<string, unknown>>; measurement_note?: string };
  type Sensor = { source_id?: string; name?: string; engine?: string; from?: string; to?: string; total?: number; retained_records?: number; coverage?: { state?: string; loss_state?: string; measurement_note?: string }; findings?: Array<Record<string, unknown>>; items?: Array<Record<string, unknown>>; measurement_note?: string };

  let connectors = $state.raw<Connector[]>([]);
  let sourceRows = $state.raw<Entity[]>([]);
  let selectedConnector = $state("");
  let selectedSource = $state("");
  let connectorError = $state("");
  let sourceError = $state("");
  let telemetry = $state.raw<CollectorTelemetry | null>(null);
  let telemetryError = $state("");
  let flow = $state.raw<Flow | null>(null);
  let flowError = $state("");
  let sensor = $state.raw<Sensor | null>(null);
  let sensorError = $state("");
  let telemetrySeries = $derived(extractTelemetrySeries(telemetry));
  let talkerBars = $derived(normalizeRankBars(flow?.top_talkers, "bytes"));
  let metric = $state("telegraf_cpu_usage_idle");
  let flowGroup = $state("source");
  let sourceAddress = $state(""), destinationAddress = $state(""), destinationPort = $state(""), protocol = $state("");
  let connectorLoading = $state(true);
  let sourceLoading = $state(true);
  let connectorCursor = $state(""), connectorNext = $state(""), sourceCursor = $state(""), sourceNext = $state("");
  let connectorHistory = $state.raw<string[]>([]), sourceHistory = $state.raw<string[]>([]);
  let inventoryGeneration = 0;
  const read = new AbortController();
  let queryRead: AbortController | undefined;
  onDestroy(() => { read.abort(); queryRead?.abort(); });
  let busy = $state(false);
  const queryIdentity = $derived(JSON.stringify([route, base, workspaceId, selectedConnector, metric, telemetryWindow,
    flowGroup, sourceAddress, destinationAddress, destinationPort, protocol, selectedSource]));
  let observedIdentity = "";
  $effect(() => {
    const identity = queryIdentity;
    if (identity === observedIdentity) return;
    observedIdentity = identity;
    queryRead?.abort();
    telemetry = null; flow = null; sensor = null;
    telemetryError = ""; flowError = ""; sensorError = ""; busy = false;
  });

  function beginQuery() {
    queryRead?.abort();
    const controller = new AbortController(), identity = queryIdentity;
    queryRead = controller; busy = true;
    return { signal: controller.signal, current: () => !controller.signal.aborted && queryRead === controller && queryIdentity === identity };
  }

  let selected = $derived(connectors.find((item) => item.id === selectedConnector) || null);
  let source = $derived(sourceRows.find((item) => item.id === selectedSource) || null);
  let recentAlerts = $derived((Array.isArray(snapshot?.alerts) ? snapshot?.alerts as Entity[] : []).slice(0, 10));
  let recentIncidents = $derived((Array.isArray(snapshot?.incidents) ? snapshot?.incidents as Entity[] : []).slice(0, 10));

  onMount(() => {
    if (["infrastructure", "metrics", "flows"].includes(route)) loadConnectors();
    if (route === "network") loadSources();
  });

  async function loadConnectors(cursor = "", history: string[] = []) {
    const generation = ++inventoryGeneration;
    connectorLoading = true; connectorError = ""; connectors = []; selectedConnector = "";
    try {
      const params = new URLSearchParams({ limit: "100", sort: "id", ...(cursor ? { cursor } : {}) });
      const page = parseEntityPage<Connector>(await request<unknown>(`${base}/connectors?${params}`, { signal: read.signal }), 100, cursor);
      if (read.signal.aborted || generation !== inventoryGeneration) return;
      connectors = page.items.filter(item => item.kind === "telegraf" && (route !== "flows" || item.collector_config?.template === "flow_ipfix"));
      connectorCursor = cursor; connectorNext = page.next_cursor; connectorHistory = history;
      selectedConnector = connectors[0]?.id || "";
    } catch (error) { if (!read.signal.aborted && generation === inventoryGeneration) connectorError = error instanceof Error ? error.message : "Collector lookup failed."; }
    finally { if (!read.signal.aborted && generation === inventoryGeneration) connectorLoading = false; }
  }

  async function loadSources(cursor = "", history: string[] = []) {
    const generation = ++inventoryGeneration;
    sourceLoading = true; sourceError = ""; sourceRows = []; selectedSource = "";
    try {
      const params = new URLSearchParams({ limit: "100", ...(cursor ? { cursor } : {}) });
      const result = parseEntityPage(await request<unknown>(`${base}/logs/sources?${params}`, { signal: read.signal }), 100, cursor);
      if (read.signal.aborted || generation !== inventoryGeneration) return;
      sourceRows = result.items.filter((item) => ["zeek", "suricata"].includes(String(item.source_type || item.type)) && item.state === "enabled");
      sourceCursor = cursor; sourceNext = result.next_cursor; sourceHistory = history;
      selectedSource = sourceRows[0]?.id || "";
    } catch (error) { if (!read.signal.aborted && generation === inventoryGeneration) sourceError = error instanceof Error ? error.message : "Network sensor lookup failed."; }
    finally { if (!read.signal.aborted && generation === inventoryGeneration) sourceLoading = false; }
  }

  async function readTelemetry() {
    if (!selectedConnector) return;
    const query = beginQuery(); telemetry = null; telemetryError = "";
    const lookbackMs = ({ "15m": 900_000, "1h": 3_600_000, "6h": 21_600_000, "24h": 86_400_000 })[telemetryWindow] || 900_000;
    const end = new Date(); const start = new Date(end.getTime() - lookbackMs);
    const expected = { workspaceId, connectorId: selectedConnector, metric, assetId: typeof selected?.collector_config?.asset_id === "string" ? selected.collector_config.asset_id : undefined, site: selected?.site };
    try {
      const value = await request<unknown>(`${base}/connectors/${encodeURIComponent(selectedConnector)}/telemetry?${new URLSearchParams({ metric, start: start.toISOString(), end: end.toISOString() })}`, { signal: query.signal });
      if (query.current()) telemetry = parseCollectorTelemetry(value, expected);
    }
    catch (error) { if (query.current()) telemetryError = error instanceof Error ? error.message : "Metric evidence unavailable."; }
    finally { if (query.current()) busy = false; }
  }

  async function readFlow() {
    if (!selectedConnector) return;
    const query = beginQuery(), connectorId = selectedConnector; flow = null; flowError = "";
    try {
      const value = await request<Flow & { workspace_id?: string; connector_id?: string }>(`${base}/connectors/${encodeURIComponent(connectorId)}/flows?${new URLSearchParams({ window: "1h", group: flowGroup, ...(sourceAddress ? { src: sourceAddress } : {}), ...(destinationAddress ? { dst: destinationAddress } : {}), ...(destinationPort ? { dst_port: destinationPort } : {}), ...(protocol ? { protocol } : {}) })}`, { signal: query.signal });
      if (query.current()) {
        if (!value || value.workspace_id !== workspaceId || value.connector_id !== connectorId) throw new Error("The flow response does not match the requested workspace and exporter.");
        flow = value;
      }
    }
    catch (error) { if (query.current()) flowError = error instanceof Error ? error.message : "Flow evidence unavailable."; }
    finally { if (query.current()) busy = false; }
  }

  async function readSensor() {
    if (!selectedSource) return;
    const query = beginQuery(), sourceId = selectedSource; sensor = null; sensorError = "";
    try {
      const value = await request<Sensor>(`${base}/network/sources/${encodeURIComponent(sourceId)}?window=1h`, { signal: query.signal });
      if (query.current()) {
        if (!value || value.source_id !== sourceId) throw new Error("The sensor response does not match the requested source.");
        sensor = value;
      }
    }
    catch (error) { if (query.current()) sensorError = error instanceof Error ? error.message : "Network security evidence unavailable."; }
    finally { if (query.current()) busy = false; }
  }

  function bytes(value: unknown): string { if (typeof value !== "string" || !/^\d+$/.test(value)) return "Unknown"; return BigInt(value).toLocaleString(); }
  function rowTitle(row: Entity) { return label(row.name || row.summary || row.asset_name || row.id); }
</script>

{#if route === "investigation"}
  <section class="p0-workspace investigation-workspace"><div class="p0-intro"><p class="eyebrow">INVESTIGATION WORKSPACE</p><h2>Follow the evidence across entities and time</h2><p>Choose a permitted alert or incident to open its source-backed context. Empty lists mean no records were returned by the current snapshot, not that the estate is healthy.</p></div><div class="investigation-columns"><section class="panel"><div class="panel-head"><div><p class="eyebrow">ACTIVE ALERTS</p><h3>Signals requiring review</h3></div></div>{#if recentAlerts.length}{#each recentAlerts as row}<button class="p0-record" onclick={() => onOpen({ ...row, __drawer_kind: "alerts" })}><span class="severity"></span><span><strong>{rowTitle(row)}</strong><small>{label(row.asset_name || row.site)} · {formatTime(String(row.observed_at || row.updated_at || ""))}</small></span><span class="state">{label(row.severity)}</span></button>{/each}{:else}<div class="empty"><strong>No alert records in this snapshot</strong><p>Load the alert queue after confirming collection coverage.</p></div>{/if}</section><section class="panel"><div class="panel-head"><div><p class="eyebrow">INCIDENT COMMAND</p><h3>Coordinated response</h3></div></div>{#if recentIncidents.length}{#each recentIncidents as row}<button class="p0-record" onclick={() => onOpen({ ...row, __drawer_kind: "incidents" })}><span class="severity warning"></span><span><strong>{rowTitle(row)}</strong><small>{label(row.owner)} · {formatTime(String(row.updated_at || ""))}</small></span><span class="state">{label(row.state)}</span></button>{/each}{:else}<div class="empty"><strong>No incidents in this snapshot</strong><p>Incident context becomes available when an authorized record is selected.</p></div>{/if}</section></div></section>
{:else if route === "infrastructure" || route === "metrics"}
  <section class="p0-workspace"><div class="p0-intro"><p class="eyebrow">{route === "metrics" ? "METRIC EXPLORER" : "INFRASTRUCTURE TELEMETRY"}</p><h2>{route === "metrics" ? "Explore a measured series" : "Host health from approved collectors"}</h2><p>Values below come from the authorized collector and telemetry endpoint. Missing or stale readings remain explicitly unknown.</p></div><PageNavigation label="Collector inventory" page={connectorHistory.length + 1} previous={!!connectorHistory.length} next={!!connectorNext} disabled={connectorLoading} onPrevious={() => loadConnectors(connectorHistory[connectorHistory.length - 1], connectorHistory.slice(0, -1))} onNext={() => loadConnectors(connectorNext, [...connectorHistory, connectorCursor])} />{#if connectorError}<div class="notice error" role="alert"><strong>Collector inventory unavailable</strong><span>{connectorError}</span><button class="button" onclick={() => loadConnectors()}>Retry</button></div>{:else if connectorLoading}<div class="loading-panel" aria-busy="true"><strong>Reading permitted collectors…</strong><span>No metric value is shown until the collector page completes.</span></div>{:else if !connectors.length}<div class="empty"><strong>No permitted Telegraf collectors on this server page</strong></div>{:else}<div class="p0-controls"><label>Collector<select aria-label="Collector" bind:value={selectedConnector}><option value="">Select a collector</option>{#each connectors as connector}<option value={connector.id}>{rowTitle(connector)} · {label(connector.site)}</option>{/each}</select></label><label>Metric name<input bind:value={metric} placeholder="telegraf_cpu_usage_idle" /></label><label>Window<select aria-label="Window" bind:value={telemetryWindow}><option value="15m">15 minutes</option><option value="1h">1 hour</option><option value="6h">6 hours</option><option value="24h">24 hours</option></select></label><button class="button primary" onclick={readTelemetry} disabled={busy || !selectedConnector}>{busy ? "Reading…" : "Read telemetry"}</button></div>{#if telemetryError}<div class="notice error" role="alert"><strong>Telemetry unavailable</strong><span>{telemetryError}</span></div>{:else if telemetry}<div class="p0-evidence"><div class="evidence-kpis"><div><span>Series returned</span><strong>{telemetry.series.data.result.length}</strong></div><div><span>Evaluation clock</span><strong>{formatTime(String(telemetry.as_of || ""))}</strong></div><div><span>Last sample</span><strong>{formatTime(String(telemetry.last_sample_at || ""))}</strong></div><div><span>Sample freshness</span><strong>{label(telemetry.sample_freshness.status)}</strong></div></div><TimeSeriesChart series={telemetrySeries} title={`Measured telemetry: ${metric}`} /><details><summary>Raw authorized metric JSON</summary><pre>{JSON.stringify(telemetry, null, 2)}</pre></details></div>{:else}<div class="empty"><strong>Choose a collector and metric</strong><p>The explorer will show the returned series, dimensions, evaluation clock and missing-data state.</p></div>{/if}{/if}</section>
{:else if route === "flows"}
  <section class="p0-workspace"><div class="p0-intro"><p class="eyebrow">FLOW ANALYTICS</p><h2>Traffic evidence, ranked by conversation</h2><p>Totals and talkers are reported by the flow exporter. Absence of records does not establish zero traffic.</p></div><PageNavigation label="Collector inventory" page={connectorHistory.length + 1} previous={!!connectorHistory.length} next={!!connectorNext} disabled={connectorLoading} onPrevious={() => loadConnectors(connectorHistory[connectorHistory.length - 1], connectorHistory.slice(0, -1))} onNext={() => loadConnectors(connectorNext, [...connectorHistory, connectorCursor])} />{#if connectorError}<div class="notice error" role="alert"><strong>Exporter inventory unavailable</strong><span>{connectorError}</span></div>{:else if connectorLoading}<div class="loading-panel" aria-busy="true"><strong>Reading permitted exporters…</strong><span>Exporter absence is unknown until the lookup completes.</span></div>{:else if !connectors.length}<div class="empty"><strong>No permitted flow exporters on this server page</strong></div>{:else}<div class="p0-controls"><label>Exporter<select aria-label="Exporter" bind:value={selectedConnector}>{#each connectors as connector}<option value={connector.id}>{rowTitle(connector)} · {label(connector.site)}</option>{/each}</select></label><label>Group by<select aria-label="Group by" bind:value={flowGroup}><option value="source">Source address</option><option value="destination">Destination address</option><option value="destination_port">Destination port</option><option value="conversation">Conversation</option></select></label><label>Source IP<input bind:value={sourceAddress} maxlength="45" /></label><label>Destination IP<input bind:value={destinationAddress} maxlength="45" /></label><label>Destination port<input inputmode="numeric" maxlength="5" bind:value={destinationPort} /></label><label>Protocol<select aria-label="Protocol" bind:value={protocol}><option value="">All protocols</option><option value="tcp">TCP</option><option value="udp">UDP</option><option value="icmp">ICMP</option><option value="ipv6-icmp">IPv6 ICMP</option></select></label><button class="button primary" onclick={readFlow} disabled={busy}>{busy ? "Reading…" : "Read flows"}</button></div>{#if flowError}<div class="notice error" role="alert"><strong>Flow evidence unavailable</strong><span>{flowError}</span></div>{:else if flow}<div class="p0-evidence"><div class="evidence-kpis"><div><span>Reported bytes</span><strong>{bytes(flow.bytes)}</strong></div><div><span>Reported packets</span><strong>{bytes(flow.packets)}</strong></div><div><span>Flow records</span><strong>{flow.records ?? "Unknown"}</strong></div><div><span>Visibility</span><strong>{label(flow.visibility)}</strong></div></div>{#if flow.top_talkers?.length}<h3>Top talkers</h3><ol class="ranked-list">{#each flow.top_talkers as talker, idx}<li><span><strong>{talker.key}</strong><small>{talker.records} records</small><span class="bar-inline" style="display:block;height:5px;margin-top:4px;border-radius:3px;background:var(--border);overflow:hidden"><span style:width={`${talkerBars[idx]?.sharePct ?? 0}%`} style="display:block;height:100%;background:var(--color-telemetry,#1f6feb)"></span></span></span><b>{bytes(talker.bytes)} bytes</b></li>{/each}</ol>{:else}<div class="empty"><strong>No records matched this interval</strong><p>This is a completed flow read; it does not establish zero traffic.</p></div>{/if}<p class="measurement-note">{label(flow.measurement_note)} · {formatTime(String(flow.from || ""))} → {formatTime(String(flow.to || ""))}</p></div>{:else}<div class="empty"><strong>Choose an exporter and interval</strong><p>Flow totals, top talkers and retained records appear only after a successful read.</p></div>{/if}{/if}</section>
{:else if route === "network"}
  <section class="p0-workspace"><div class="p0-intro"><p class="eyebrow">NETWORK SECURITY</p><h2>Network metadata and detections</h2><p>Zeek and Suricata are treated as telemetry sources. Sensor absence, capture loss and findings remain separate states.</p></div><PageNavigation label="Sensor inventory" page={sourceHistory.length + 1} previous={!!sourceHistory.length} next={!!sourceNext} disabled={sourceLoading} onPrevious={() => loadSources(sourceHistory[sourceHistory.length - 1], sourceHistory.slice(0, -1))} onNext={() => loadSources(sourceNext, [...sourceHistory, sourceCursor])} />{#if sourceError}<div class="notice error" role="alert"><strong>Network sensor lookup unavailable</strong><span>{sourceError}</span><button class="button" onclick={() => loadSources()}>Retry</button></div>{:else if sourceLoading}<div class="loading-panel" aria-busy="true"><strong>Reading permitted sensors…</strong></div>{:else if !sourceRows.length}<div class="empty panel"><strong>No enabled Zeek or Suricata sensors on this server page</strong><p>Register and enable a permitted network metadata source before expecting detections or coverage.</p></div>{:else}<div class="p0-controls"><label>Sensor<select aria-label="Sensor" bind:value={selectedSource}><option value="">Select a sensor</option>{#each sourceRows as item}<option value={item.id}>{rowTitle(item)} · {label(item.source_type || item.type)}</option>{/each}</select></label><button class="button primary" onclick={readSensor} disabled={busy || !selectedSource}>{busy ? "Reading…" : "Read sensor evidence"}</button></div>{#if sensorError}<div class="notice error" role="alert"><strong>Sensor evidence unavailable</strong><span>{sensorError}</span></div>{:else if sensor}<div class="p0-evidence"><div class="evidence-kpis"><div><span>Engine</span><strong>{label(sensor.engine)}</strong></div><div><span>Records</span><strong>{sensor.total ?? "Unknown"}</strong></div><div><span>Coverage</span><strong>{label(sensor.coverage?.state)}</strong></div><div><span>Findings</span><strong>{sensor.findings?.length ?? "Unknown"}</strong></div></div>{#if sensor.findings?.length}<h3>Point findings</h3>{#each sensor.findings as finding}<button class="p0-record" onclick={() => onOpen(finding as Entity)}><span class="severity critical"></span><span><strong>{label(finding.name || finding.id)}</strong><small>{label(finding.state)} · {label(finding.owner_id)}</small></span><span class="state">{label(finding.disposition)}</span></button>{/each}{:else}<div class="empty"><strong>No findings in this sensor snapshot</strong><p>Absence of findings is not a coverage claim.</p></div>{/if}<p class="measurement-note">{label(sensor.coverage?.measurement_note || sensor.measurement_note)} · {formatTime(String(sensor.from || ""))} → {formatTime(String(sensor.to || ""))}</p></div>{:else}<div class="empty"><strong>Choose a sensor and interval</strong><p>The evidence view will show capture coverage, loss state, retained metadata and findings.</p></div>{/if}{/if}</section>
{:else}
  <section class="p0-workspace"><div class="panel hero-panel"><p class="eyebrow">P0 INVESTIGATION CONTEXT</p><h2>Select a source record to inspect its evidence</h2><p>This route is available from the alert and incident queues. The drawer keeps record identity, source clocks and ownership visible while deeper route parity is ported.</p></div></section>
{/if}
