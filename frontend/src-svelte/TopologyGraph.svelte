<script lang="ts">
  import { onDestroy } from "svelte";
  import { formatTime, label, request } from "./api";

  type TopologyNode = {
    id: string;
    kind: "asset" | "unresolved";
    label: string;
    asset_id?: string;
    site?: string;
  };

  type Identity = { kind?: string; value?: string };
  type Evidence = { batch_id: string; item_ordinal: number };
  type TopologyLink = {
    id: string;
    local_node_id: string;
    remote_node_id: string;
    protocol: "lldp" | "cdp";
    local_port: Identity;
    remote_port: Identity;
    remote_chassis: Identity;
    relation_state: "one_sided" | "reciprocal" | "conflict" | "unresolved";
    freshness: "fresh" | "stale" | "unknown";
    complete: boolean;
    observed_at: string;
    received_at: string;
    ttl_seconds?: number;
    age_seconds?: number;
    evidence: Evidence;
    corroboration?: Evidence;
    resolution: "resolved" | "unresolved" | "ambiguous";
  };

  type GraphPage = {
    generation_id: string;
    revision: number;
    as_of: string;
    expires_at: string;
    nodes: TopologyNode[];
    links: TopologyLink[];
    next_cursor: string | null;
    total: number;
    limitations: string;
  };

  type Props = { base: string };
  let { base }: Props = $props();

  const width = 1000;
  const height = 560;
  let nodes = $state.raw<TopologyNode[]>([]);
  let links = $state.raw<TopologyLink[]>([]);
  let revision = $state<number | null>(null);
  let asOf = $state("");
  let expiresAt = $state("");
  let total = $state(0);
  let limitations = $state("");
  let site = $state("");
  let relationState = $state("");
  let freshness = $state("");
  let search = $state("");
  let loading = $state(false);
  let error = $state("");
  let selectedNode = $state<TopologyNode | null>(null);
  let selectedLink = $state<TopologyLink | null>(null);
  let zoom = $state(1);
  let panX = $state(0);
  let panY = $state(0);
  let dragging = $state(false);
  let dragX = 0;
  let dragY = 0;
  let controller: AbortController | null = null;
  let loadedBase = "";

  const visibleLinks = $derived.by(() => {
    const needle = search.trim().toLowerCase();
    if (!needle) return links;
    const matchingNodes = new Set(nodes.filter((node) => [node.label, node.site, node.kind].some((value) => String(value || "").toLowerCase().includes(needle))).map((node) => node.id));
    return links.filter((link) => matchingNodes.has(link.local_node_id) || matchingNodes.has(link.remote_node_id) || [link.protocol, link.relation_state, link.freshness, link.resolution].some((value) => value.toLowerCase().includes(needle)));
  });

  const visibleNodeIds = $derived.by(() => {
    const ids = new Set<string>();
    for (const link of visibleLinks) {
      ids.add(link.local_node_id);
      ids.add(link.remote_node_id);
    }
    return ids;
  });

  const visibleNodes = $derived(nodes.filter((node) => visibleNodeIds.has(node.id)));

  const positions = $derived.by(() => {
    const result = new Map<string, { x: number; y: number }>();
    const count = visibleNodes.length;
    if (count === 0) return result;
    const radius = Math.min(220, Math.max(110, 70 + count * 20));
    visibleNodes.forEach((node, index) => {
      if (count === 1) {
        result.set(node.id, { x: width / 2, y: height / 2 });
        return;
      }
      const angle = -Math.PI / 2 + (index / count) * Math.PI * 2;
      result.set(node.id, { x: width / 2 + Math.cos(angle) * radius, y: height / 2 + Math.sin(angle) * radius });
    });
    return result;
  });

  $effect(() => {
    if (base && base !== loadedBase) {
      loadedBase = base;
      void load();
    }
  });

  onDestroy(() => controller?.abort());

  function queryString() {
    const params = new URLSearchParams({ limit: "100" });
    if (site) params.set("site", site);
    if (relationState) params.set("relation_state", relationState);
    if (freshness) params.set("freshness", freshness);
    return params;
  }

  async function load() {
    controller?.abort();
    const nextController = new AbortController();
    controller = nextController;
    loading = true;
    error = "";
    selectedNode = null;
    selectedLink = null;
    nodes = [];
    links = [];
    revision = null;
    total = 0;
    try {
      const nodeById = new Map<string, TopologyNode>();
      const linkById = new Map<string, TopologyLink>();
      let page: GraphPage | null = null;
      let cursor = "";
      for (let pageNumber = 0; pageNumber < 10; pageNumber += 1) {
        const params = queryString();
        if (cursor) params.set("cursor", cursor);
        page = await request<GraphPage>(`${base}/topology/graph?${params.toString()}`, { signal: nextController.signal, cache: "no-store" });
        if (!Array.isArray(page.nodes) || !Array.isArray(page.links) || typeof page.total !== "number") throw new Error("The topology response is malformed; no graph state can be established.");
        for (const node of page.nodes) nodeById.set(node.id, node);
        for (const link of page.links) linkById.set(link.id, link);
        cursor = typeof page.next_cursor === "string" ? page.next_cursor : "";
        if (!cursor) break;
      }
      if (!page) throw new Error("The topology response was empty.");
      if (cursor) throw new Error("The topology graph exceeds the bounded console page limit. Narrow the site or relationship filters.");
      nodes = [...nodeById.values()];
      links = [...linkById.values()];
      revision = page.revision;
      asOf = page.as_of;
      expiresAt = page.expires_at;
      total = page.total;
      limitations = page.limitations;
      zoom = 1;
      panX = 0;
      panY = 0;
    } catch (cause) {
      if (nextController.signal.aborted) return;
      error = cause instanceof Error ? cause.message : "The topology graph could not be read.";
      nodes = [];
      links = [];
    } finally {
      if (!nextController.signal.aborted) loading = false;
    }
  }

  function applyFilters() {
    void load();
  }

  function zoomBy(amount: number) {
    zoom = Math.min(2.5, Math.max(0.55, Number((zoom + amount).toFixed(2))));
  }

  function resetView() {
    zoom = 1;
    panX = 0;
    panY = 0;
  }

  function handleWheel(event: WheelEvent) {
    event.preventDefault();
    zoomBy(event.deltaY < 0 ? 0.1 : -0.1);
  }

  function startPan(event: PointerEvent) {
    if (event.button !== 0) return;
    dragging = true;
    dragX = event.clientX;
    dragY = event.clientY;
    (event.currentTarget as SVGElement).setPointerCapture(event.pointerId);
  }

  function movePan(event: PointerEvent) {
    if (!dragging) return;
    panX += (event.clientX - dragX) / zoom;
    panY += (event.clientY - dragY) / zoom;
    dragX = event.clientX;
    dragY = event.clientY;
  }

  function stopPan(event: PointerEvent) {
    dragging = false;
    const target = event.currentTarget as SVGElement;
    if (target.hasPointerCapture(event.pointerId)) target.releasePointerCapture(event.pointerId);
  }

  function nodeFor(id: string) {
    return positions.get(id);
  }

  function identity(value: Identity | undefined) {
    return value?.value ? `${value.kind || "identity"}: ${value.value}` : "Not recorded";
  }

  function stateColor(value: string) {
    if (value === "reciprocal" || value === "fresh") return "var(--color-secondary)";
    if (value === "stale" || value === "one_sided") return "var(--color-severity-medium)";
    if (value === "conflict") return "var(--color-severity-critical)";
    return "var(--color-status-unknown)";
  }
</script>

<section class="topology-workspace" aria-labelledby="topology-title">
  <div class="topology-intro">
    <div>
      <p class="eyebrow">OBSERVED NETWORK GRAPH</p>
      <h2 id="topology-title">Reported neighbor relationships</h2>
      <p>LLDP/CDP observations are rendered with their relationship, freshness and provenance state. The graph does not infer cables or device health.</p>
    </div>
    <div class="topology-meta" aria-live="polite">
      <span>{total.toLocaleString()} reported links</span>
      <span>{revision === null ? "Revision unknown" : `Revision ${revision}`}</span>
      <span>{asOf ? `As of ${formatTime(asOf)}` : "As of unknown"}</span>
    </div>
  </div>

  <div class="topology-toolbar" aria-label="Topology filters">
    <label>Site<select bind:value={site} onchange={applyFilters}><option value="">All permitted sites</option></select></label>
    <label>Relationship<select bind:value={relationState} onchange={applyFilters}><option value="">All states</option><option value="reciprocal">Reciprocal</option><option value="one_sided">One sided</option><option value="conflict">Conflict</option><option value="unresolved">Unresolved</option></select></label>
    <label>Freshness<select bind:value={freshness} onchange={applyFilters}><option value="">All freshness</option><option value="fresh">Fresh</option><option value="stale">Stale</option><option value="unknown">Unknown</option></select></label>
    <label class="search-field">Search<input bind:value={search} maxlength="128" placeholder="Node, site or state" /></label>
    <div class="topology-actions"><button class="button" onclick={() => zoomBy(0.15)} aria-label="Zoom in">+</button><button class="button" onclick={() => zoomBy(-0.15)} aria-label="Zoom out">−</button><button class="button" onclick={resetView}>Reset view</button><button class="button" onclick={load} disabled={loading}>{loading ? "Reading…" : "Refresh"}</button></div>
  </div>

  {#if error}<div class="notice error" role="alert"><strong>Topology unavailable</strong><span>{error}</span><button class="button" onclick={load}>Retry</button></div>{/if}
  {#if loading}<div class="loading-panel" aria-busy="true"><div class="spinner"></div><strong>Reading authorized topology evidence…</strong><span>Nodes and links remain unknown until the bounded graph read completes.</span></div>{:else if !error && !visibleLinks.length}<div class="empty topology-empty"><strong>No reported relationships returned</strong><p>This completed read does not establish that the network has no links. Check source coverage and filters.</p></div>{:else if !error}
    <div class="topology-layout">
      <div class="graph-panel panel">
        <div class="graph-head"><span>{visibleNodes.length} nodes · {visibleLinks.length} visible links</span><span class="graph-hint">Drag to pan · wheel to zoom · select a node or link</span></div>
        <svg class="topology-graph" viewBox={`0 0 ${width} ${height}`} role="img" aria-label="Interactive topology graph" onwheel={handleWheel} onpointerdown={startPan} onpointermove={movePan} onpointerup={stopPan} onpointercancel={stopPan}>
          <defs><marker id="topology-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="5" markerHeight="5" orient="auto-start-reverse"><path d="M 0 0 L 10 5 L 0 10 z" fill="context-stroke"></path></marker></defs>
          <g transform={`translate(${panX} ${panY}) scale(${zoom})`}>
            {#each visibleLinks as link (link.id)}
              {@const from = nodeFor(link.local_node_id)}
              {@const to = nodeFor(link.remote_node_id)}
              {#if from && to}
                <g class:selected={selectedLink?.id === link.id} class="graph-link" role="button" tabindex="0" aria-label={`${link.protocol} ${link.relation_state} relationship`} onclick={(event) => { event.stopPropagation(); selectedLink = link; selectedNode = null; }} onkeydown={(event) => { if (event.key === "Enter" || event.key === " ") { event.preventDefault(); selectedLink = link; selectedNode = null; } }}>
                  <line x1={from.x} y1={from.y} x2={to.x} y2={to.y} stroke={stateColor(link.relation_state)} marker-end="url(#topology-arrow)"></line>
                  <title>{`${link.protocol.toUpperCase()} · ${link.relation_state} · ${link.freshness}`}</title>
                </g>
              {/if}
            {/each}
            {#each visibleNodes as node (node.id)}
              {@const point = nodeFor(node.id)}
              {#if point}
                <g class:unresolved={node.kind === "unresolved"} class:selected={selectedNode?.id === node.id} class="graph-node" transform={`translate(${point.x} ${point.y})`} role="button" tabindex="0" aria-label={`${node.kind} ${node.label}`} onclick={(event) => { event.stopPropagation(); selectedNode = node; selectedLink = null; }} onkeydown={(event) => { if (event.key === "Enter" || event.key === " ") { event.preventDefault(); selectedNode = node; selectedLink = null; } }}>
                  <circle r="24"></circle><text y="42" text-anchor="middle">{node.label.length > 22 ? `${node.label.slice(0, 21)}…` : node.label}</text><title>{node.label}</title>
                </g>
              {/if}
            {/each}
          </g>
        </svg>
        <div class="graph-legend"><span><i class="legend-dot observed"></i>Reciprocal / fresh</span><span><i class="legend-dot warning"></i>One sided / stale</span><span><i class="legend-dot critical"></i>Conflict</span><span><i class="legend-dot unknown"></i>Unresolved / unknown</span></div>
      </div>

      <aside class="panel topology-detail" aria-live="polite">
        {#if selectedLink}
          <div class="panel-head"><div><p class="eyebrow">LINK DETAIL</p><h3>{selectedLink.protocol.toUpperCase()} relationship</h3></div><button class="button" onclick={() => selectedLink = null}>Close</button></div>
          <dl class="detail-list"><div><span>State</span><strong>{label(selectedLink.relation_state)}</strong></div><div><span>Freshness</span><strong>{label(selectedLink.freshness)}</strong></div><div><span>Resolution</span><strong>{label(selectedLink.resolution)}</strong></div><div><span>Local port</span><strong class="mono">{identity(selectedLink.local_port)}</strong></div><div><span>Remote port</span><strong class="mono">{identity(selectedLink.remote_port)}</strong></div><div><span>Observed</span><strong>{formatTime(selectedLink.observed_at)}</strong></div><div><span>Received</span><strong>{formatTime(selectedLink.received_at)}</strong></div><div><span>Complete observation</span><strong>{selectedLink.complete ? "Yes" : "No"}</strong></div><div><span>Evidence</span><strong class="mono">{selectedLink.evidence.batch_id} · item {selectedLink.evidence.item_ordinal}</strong></div></dl>
        {:else if selectedNode}
          <div class="panel-head"><div><p class="eyebrow">NODE DETAIL</p><h3>{selectedNode.label}</h3></div><button class="button" onclick={() => selectedNode = null}>Close</button></div>
          <dl class="detail-list"><div><span>Kind</span><strong>{label(selectedNode.kind)}</strong></div><div><span>Site</span><strong>{label(selectedNode.site)}</strong></div>{#if selectedNode.asset_id}<div><span>Asset ID</span><strong class="mono">{selectedNode.asset_id}</strong></div>{/if}</dl>
          {#if selectedNode.kind === "unresolved"}<div class="notice">This observation-derived node is unresolved. The authorized response does not include an asset identity or open action.</div>{/if}
        {:else}
          <div class="empty"><strong>Select a node or relationship</strong><p>Details include the exact reported relationship and retained evidence reference.</p></div>
        {/if}
      </aside>
    </div>
  {/if}

  {#if limitations}<p class="measurement-note"><strong>Graph limitations:</strong> {limitations} · Descriptor expires {formatTime(expiresAt)}</p>{/if}
</section>

<style>
  .topology-workspace { display: grid; gap: 16px; }
  .topology-intro { display: flex; justify-content: space-between; gap: 20px; align-items: start; }
  .topology-intro h2 { margin: 4px 0 6px; }.topology-intro p:not(.eyebrow) { color: var(--muted); max-width: 760px; margin: 0; }
  .topology-meta { display: flex; gap: 8px; flex-wrap: wrap; justify-content: end; color: var(--muted); font-size: 11px; }.topology-meta span { border: 1px solid var(--border); padding: 6px 8px; white-space: nowrap; }
  .topology-toolbar { display: flex; gap: 10px; flex-wrap: wrap; align-items: end; }.topology-toolbar label { min-width: 150px; }.topology-toolbar .search-field { flex: 1; min-width: 200px; }.topology-toolbar select, .topology-toolbar input { width: 100%; }.topology-actions { display: flex; gap: 6px; }
  .topology-layout { display: grid; grid-template-columns: minmax(0, 1fr) minmax(280px, 330px); gap: 16px; align-items: start; }.graph-panel { overflow: hidden; }.graph-head { display: flex; justify-content: space-between; gap: 12px; padding: 12px 16px; border-bottom: 1px solid var(--border); color: var(--secondary); font-size: 11px; }.graph-hint { color: var(--muted); }.topology-graph { display: block; width: 100%; min-height: 460px; background: radial-gradient(circle at center, color-mix(in srgb, var(--color-brand-primary) 8%, transparent), transparent 62%); cursor: grab; touch-action: none; }.topology-graph:active { cursor: grabbing; }
  .graph-link { cursor: pointer; opacity: .8; }.graph-link line { stroke-width: 2; vector-effect: non-scaling-stroke; }.graph-link.selected line { stroke-width: 4; opacity: 1; }.graph-node { cursor: pointer; outline: none; }.graph-node circle { fill: var(--surface); stroke: var(--accent); stroke-width: 2; vector-effect: non-scaling-stroke; }.graph-node text { fill: var(--text); font: 11px var(--font-sans); pointer-events: none; }.graph-node.unresolved circle { stroke: var(--muted); stroke-dasharray: 4 3; }.graph-node.selected circle { stroke: var(--accent-strong); stroke-width: 4; }.graph-node:focus circle, .graph-link:focus line { stroke: var(--focus); stroke-width: 4; }
  .graph-legend { display: flex; gap: 12px; flex-wrap: wrap; padding: 10px 16px 14px; color: var(--muted); font-size: 11px; }.graph-legend span { display: inline-flex; gap: 6px; align-items: center; }.legend-dot { width: 8px; height: 8px; border-radius: 50%; display: inline-block; }.legend-dot.observed { background: var(--color-secondary); }.legend-dot.warning { background: var(--color-severity-medium); }.legend-dot.critical { background: var(--color-severity-critical); }.legend-dot.unknown { background: var(--color-status-unknown); }
  .topology-detail { min-height: 420px; padding: 16px; }.topology-detail .detail-list { display: grid; gap: 10px; }.topology-detail .detail-list div { display: grid; gap: 3px; border-bottom: 1px solid var(--border); padding-bottom: 8px; }.topology-detail .detail-list span { color: var(--muted); font-size: 11px; }.topology-detail .detail-list strong { overflow-wrap: anywhere; }.mono { font-family: var(--font-mono); font-size: 11px; }.topology-empty { padding: 34px; }
  @media (max-width: 1000px) { .topology-intro { flex-direction: column; }.topology-meta { justify-content: start; }.topology-layout { grid-template-columns: 1fr; } }
  @media (max-width: 620px) { .topology-toolbar { align-items: stretch; flex-direction: column; }.topology-toolbar label, .topology-toolbar .search-field { width: 100%; }.topology-actions { flex-wrap: wrap; }.topology-graph { min-height: 380px; }.graph-head { flex-direction: column; } }
</style>
