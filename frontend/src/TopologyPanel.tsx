import { lazy, Suspense, useEffect, useId, useLayoutEffect, useRef, useState, type KeyboardEvent } from "react";
import { APIError, dateLabel, request, type Entity, type Membership, type User } from "./api";
import { TopologySources } from "./TopologySources";

const TopologyHistory = lazy(() => import("./TopologyHistory").then(module => ({ default: module.TopologyHistory })));
import { boundTopologyZoom, fitTopologyZoom, identityLabel, nextTopologyPosition, previousTopologyPosition, topologyGeometry, topologyLabelSize, topologyZoomBounds, parseTopologyBatch, parseTopologyDetail, parseTopologyGraph, relationLabel, topologyLifetimeNote, topologyQuery, type TopologyBatch, type TopologyDetail, type TopologyFilters, type TopologyGraph, type TopologyLink, type TopologyPosition } from "./topology";

export function TopologyPanel({ base, user, member, authorityKey, sites, assets, connectors, refreshKey, revalidateKey, onOpenAsset }: {
  base: string; user: User; member: Membership; authorityKey: string; sites: string[];
  assets: Entity[]; connectors: Entity[]; refreshKey: string; revalidateKey: string; onOpenAsset: (id: string) => void;
}) {
  const [filters, setFilters] = useState<TopologyFilters>({ site: "", relation: "", freshness: "" });
  const [position, setPosition] = useState<TopologyPosition>({ cursor: "", previous: [] });
  const { cursor } = position, page = position.previous.length + 1;
  const [epoch, setEpoch] = useState(0);
  const [graph, setGraph] = useState<TopologyGraph | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [authorityError, setAuthorityError] = useState("");
  const [authorityBusy, setAuthorityBusy] = useState(false);
  const [selected, setSelected] = useState("");
  const [detail, setDetail] = useState<TopologyDetail | null>(null);
  const [detailError, setDetailError] = useState("");
  const [detailBusy, setDetailBusy] = useState(false);
  const [batchID, setBatchID] = useState("");
  const [batchOrdinal, setBatchOrdinal] = useState<number | undefined>();
  const [batch, setBatch] = useState<TopologyBatch | null>(null);
  const [batchError, setBatchError] = useState("");
  const [zoom, setZoom] = useState(1);
  const [expired, setExpired] = useState(false);
  const [nodeSearch, setNodeSearch] = useState("");
  const [historyOpen, setHistoryOpen] = useState(false);
  const pan = useRef<{ pointer: number; x: number; y: number; left: number; top: number } | null>(null);
  const [focusedEdge, setFocusedEdge] = useState("");
  const canvas = useRef<HTMLDivElement>(null);
  const edges = useRef(new Map<string, SVGGElement>());
  const relationships = useRef(new Map<string, HTMLButtonElement>());
  const scrollAfterZoom = useRef<{ scope: string; left: number; top: number } | null>(null);
  const navigationPending = useRef(false);
  const graphHelpID = useId();
  const retained = useRef<TopologyGraph | null>(null);
  const graphScope = useRef("");
  const readGeneration = useRef(0);
  const scope = `${base}:${authorityKey}:${refreshKey}:${epoch}:${topologyQuery(filters, cursor)}`;
  const currentScope = useRef(scope); currentScope.current = scope;
  function refresh() { navigationPending.current = true; retained.current = null; setPosition({ cursor: "", previous: [] }); setEpoch(value => value + 1); }
  function retire(cause: Error) { retained.current = null; graphScope.current = ""; setPosition(value => ({ cursor: value.cursor, previous: [] })); setGraph(null); setSelected(""); setDetail(null); setBatchID(""); setBatch(null); setError(`${cause.message} Refresh to read current authorized evidence.`); }
  function filter(next: TopologyFilters) { navigationPending.current = true; retained.current = null; setPosition({ cursor: "", previous: [] }); setFilters(next); }
  useEffect(() => { retained.current = null; setPosition({ cursor: "", previous: [] }); }, [base, authorityKey, refreshKey]);
  useLayoutEffect(() => { scrollAfterZoom.current = null; setZoom(1); setFocusedEdge(""); if (canvas.current) canvas.current.scrollTo(0, 0); }, [scope]);
  useLayoutEffect(() => {
    const pending = scrollAfterZoom.current; scrollAfterZoom.current = null;
    if (pending?.scope === scope) canvas.current?.scrollTo(pending.left, pending.top);
  }, [zoom, scope]);
  useEffect(() => {
    const controller = new AbortController(), generation = ++readGeneration.current;
    const previous = cursor ? retained.current : null;
    setGraph(null); setExpired(false); setNodeSearch(""); setSelected(""); setDetail(null); setBatchID(""); setBatch(null); setError(""); setAuthorityError(""); setAuthorityBusy(false); setBusy(true);
    request<unknown>(`${base}/topology/graph?${topologyQuery(filters, cursor)}`, { signal: controller.signal })
      .then(response => {
        if (controller.signal.aborted || currentScope.current !== scope || readGeneration.current !== generation) return;
        const result = parseTopologyGraph(response, previous || undefined);
        if (Date.parse(result.expires_at) <= Date.now()) throw new Error("This topology generation has expired. Refresh to read current evidence.");
        retained.current = result; graphScope.current = scope; setGraph(result);
      }).catch(cause => {
        if (controller.signal.aborted || currentScope.current !== scope || readGeneration.current !== generation) return;
        retained.current = null; graphScope.current = ""; setPosition(value => ({ cursor: value.cursor, previous: [] }));
        setError(`${(cause as Error).message}${cause instanceof APIError && [400, 404, 409, 410].includes(cause.status) ? " Refresh to read a new authorized generation." : ""}`);
      }).finally(() => { if (!controller.signal.aborted && currentScope.current === scope && readGeneration.current === generation) { navigationPending.current = false; setBusy(false); } });
    return () => controller.abort();
  }, [base, scope, cursor, filters]);
  useEffect(() => {
    // Generic snapshots intentionally omit governed observer identities. Read
    // the existing retained page under current server authority instead of
    // trying to reconstruct source authorization from generic inventory data.
    const previous = retained.current;
    if (!previous || graphScope.current !== scope) return;
    const controller = new AbortController(); setAuthorityBusy(true); setAuthorityError("");
    request<unknown>(`${base}/topology/graph?${topologyQuery(filters, cursor || previous.generation_id)}`, { signal: controller.signal })
      .then(response => {
        if (controller.signal.aborted || currentScope.current !== scope || graphScope.current !== scope || !retained.current) return;
        const result = parseTopologyGraph(response, previous.generation_id ? previous : undefined);
        if (Date.parse(result.expires_at) <= Date.now()) { setExpired(true); return; }
        retained.current = result; setGraph(result);
      })
      .catch(cause => {
        if (controller.signal.aborted || currentScope.current !== scope) return;
        if (!(cause instanceof APIError) || [401, 403, 404, 409, 410].includes(cause.status)) retire(cause as Error);
        else setAuthorityError(`Current source authority could not be rechecked: ${(cause as Error).message} This is the retained snapshot; refresh before acting on it.`);
      }).finally(() => { if (!controller.signal.aborted && currentScope.current === scope) setAuthorityBusy(false); });
    return () => controller.abort();
  }, [base, scope, revalidateKey]);
  useEffect(() => {
    if (!graph) return;
    const timer = setTimeout(() => { setExpired(true); setSelected(""); setDetail(null); setBatchID(""); setBatch(null); }, Math.max(0, Date.parse(graph.expires_at) - Date.now()));
    return () => clearTimeout(timer);
  }, [graph]);
  useEffect(() => {
    setDetail(null); setDetailError(""); setBatchID(""); setBatchOrdinal(undefined); setBatch(null);
    if (!selected || !graph || expired) { setDetailBusy(false); return; }
    const controller = new AbortController(); setDetailBusy(true);
    request<unknown>(`${base}/topology/links/${encodeURIComponent(selected)}?generation_id=${encodeURIComponent(graph.generation_id)}`, { signal: controller.signal })
      .then(response => { if (!controller.signal.aborted && currentScope.current === scope) setDetail(parseTopologyDetail(response, graph, selected)); })
      .catch(cause => { if (!controller.signal.aborted && currentScope.current === scope) { if (cause instanceof APIError && [403, 404, 409, 410].includes(cause.status)) retire(cause); else setDetailError((cause as Error).message); } })
      .finally(() => { if (!controller.signal.aborted && currentScope.current === scope) setDetailBusy(false); });
    return () => controller.abort();
  }, [base, selected, graph, scope, expired]);
  useEffect(() => {
    setBatch(null); setBatchError("");
    if (!batchID || !graph || expired) return;
    const controller = new AbortController();
    request<unknown>(`${base}/topology/batches/${encodeURIComponent(batchID)}`, { signal: controller.signal })
      .then(response => { if (!controller.signal.aborted && currentScope.current === scope) setBatch(parseTopologyBatch(response, batchID)); })
      .catch(cause => { if (!controller.signal.aborted && currentScope.current === scope) { if (cause instanceof APIError && [403, 404, 409, 410].includes(cause.status)) retire(cause); else setBatchError((cause as Error).message); } });
    return () => controller.abort();
  }, [base, batchID, graph, scope, expired]);
  const nodes = new Map(graph?.nodes.map(node => [node.id, node]));
  const geometry = topologyGeometry(graph?.nodes || [], graph?.links || []);
  const { positions, bounds } = geometry;
  const choose = (link: TopologyLink) => { if (expired || Date.parse(graph?.expires_at || "") <= Date.now()) return; setSelected(link.id); setFocusedEdge(link.id); };
  function navigate(direction: "next" | "previous") {
    if (!graph || expired || busy || authorityBusy || authorityError || navigationPending.current) return;
    try { const next = direction === "next" ? nextTopologyPosition(position, graph) : previousTopologyPosition(position); navigationPending.current = true; setPosition(next); }
    catch (cause) { retire(cause as Error); }
  }
  function changeZoom(value: number, origin = false) {
    const viewport = canvas.current; if (!viewport) return;
    const next = boundTopologyZoom(value), ratio = next / zoom;
    const left = origin ? 0 : (viewport.scrollLeft + viewport.clientWidth / 2) * ratio - viewport.clientWidth / 2;
    const top = origin ? 0 : (viewport.scrollTop + viewport.clientHeight / 2) * ratio - viewport.clientHeight / 2;
    if (next === zoom) viewport.scrollTo(left, top);
    else { scrollAfterZoom.current = { scope, left, top }; setZoom(next); }
  }
  function fitGraph() { if (canvas.current) changeZoom(fitTopologyZoom(bounds, { width: canvas.current.clientWidth, height: canvas.current.clientHeight }), true); }
  function focusEdge(id: string) {
    setFocusedEdge(id); edges.current.get(id)?.focus({ preventScroll: true });
    const label = geometry.edges.get(id)?.label, viewport = canvas.current;
    if (label && viewport) viewport.scrollTo((label.x - bounds.x) * zoom - viewport.clientWidth / 2, (label.y - bounds.y) * zoom - viewport.clientHeight / 2);
  }
  function keyChoose(event: KeyboardEvent<SVGGElement>, link: TopologyLink) {
    if (event.altKey || event.ctrlKey || event.metaKey) return;
    if (event.key === "Enter" || event.key === " ") { event.preventDefault(); choose(link); return; }
    const links = graph?.links || [], index = links.findIndex(row => row.id === link.id);
    const next = event.key === "Home" ? 0 : event.key === "End" ? links.length - 1 : ["ArrowRight", "ArrowDown"].includes(event.key) ? (index + 1) % links.length : ["ArrowLeft", "ArrowUp"].includes(event.key) ? (index + links.length - 1) % links.length : -1;
    if (next >= 0) { event.preventDefault(); event.stopPropagation(); focusEdge(links[next].id); }
  }
  function canvasKey(event: KeyboardEvent<HTMLDivElement>) {
    if (event.target !== event.currentTarget || event.altKey || event.ctrlKey || event.metaKey) return;
    const key = event.key.toLowerCase();
    if (["+", "=", "-", "f", "0"].includes(key)) { event.preventDefault(); if (key === "f") fitGraph(); else changeZoom(key === "0" ? 1 : zoom * (key === "-" ? .8 : 1.25), key === "0"); }
    else if (key.startsWith("arrow")) { event.preventDefault(); canvas.current?.scrollBy(key === "arrowleft" ? -100 : key === "arrowright" ? 100 : 0, key === "arrowup" ? -100 : key === "arrowdown" ? 100 : 0); }
  }
  return <section className="topology-panel" aria-label="Reported neighbor topology">
    <div className="topology-intro"><div><h2>Reported neighbor evidence</h2><p>Admitted LLDP/CDP observations in your permitted scope.</p></div><button className="button" onClick={refresh} disabled={busy}>Refresh topology</button></div>
    <div className="topology-filters">
      <label>Topology site<select aria-label="Topology site" value={filters.site} onChange={event => filter({ ...filters, site: event.target.value })}><option value="">All authorized sites</option>{sites.map(site => <option key={site}>{site}</option>)}</select></label>
      <label>Relationship<select aria-label="Relationship" value={filters.relation} onChange={event => filter({ ...filters, relation: event.target.value as TopologyFilters["relation"] })}><option value="">All relationships</option>{(["one_sided", "reciprocal", "conflict", "unresolved"] as const).map(state => <option key={state} value={state}>{relationLabel(state)}</option>)}</select></label>
      <label>Evidence freshness<select aria-label="Evidence freshness" value={filters.freshness} onChange={event => filter({ ...filters, freshness: event.target.value as TopologyFilters["freshness"] })}><option value="">All freshness states</option><option value="fresh">Fresh</option><option value="stale">Stale</option><option value="unknown">Unknown</option></select></label>
    </div>
    {busy && <p role="status">Reading authorized topology evidence…</p>}
    {error && <p role="alert" className="form-error">{error}</p>}
    {authorityBusy && graph && <p role="status">Rechecking retained source authority…</p>}
    {authorityError && <p role="alert" className="form-error">{authorityError}</p>}
    {graph && <>
      {expired && <p className="warning-banner" role="alert">This topology generation has expired. The stale snapshot remains visible; refresh to inspect evidence or change pages. <button type="button" className="button" onClick={refresh}>Refresh stale graph</button></p>}
      <div className="topology-generation"><span>As of <time dateTime={graph.as_of}>{dateLabel(graph.as_of)}</time></span><span>Retained snapshot · revision {graph.revision}</span><span>Expires {dateLabel(graph.expires_at)}</span><details className="topology-generation-identity"><summary>Snapshot identity</summary><bdi dir="ltr" className="technical-value">{graph.generation_id || "No retained source publication yet"}</bdi></details></div>
      <details><summary>Evidence limits</summary><p>Adjacency, freshness and completeness are separate facts. Expired evidence does not prove a device or link failure.</p><ul className="topology-limitations">{graph.limitations.map((limitation, index) => <li key={index}>{limitation}</li>)}</ul></details>
      {!graph.links.length ? <p className="topology-empty">No admitted neighbor evidence matches these filters. Check approved source profiles and retained batches below.</p> : <div className="topology-investigation">
        <div className="topology-observations">
          <label>Find node<input type="search" maxLength={128} value={nodeSearch} onChange={event => setNodeSearch(event.target.value)} /></label>
          {nodeSearch && <ul className="topology-node-results">{graph.nodes.filter(node => `${node.label} ${node.id}`.toLowerCase().includes(nodeSearch.toLowerCase())).map(node => <li key={node.id}><button type="button" className="button" onClick={() => { const position = positions.get(node.id)!; canvas.current?.scrollTo((position.x - bounds.x) * zoom - canvas.current.clientWidth / 2, (position.y - bounds.y) * zoom - canvas.current.clientHeight / 2); document.getElementById(`${graphHelpID}-${node.id}`)?.focus({ preventScroll: true }); }}>{node.label}</button></li>)}</ul>}
          <div className="topology-graph-controls" role="group" aria-label="Graph viewport controls">
            <button className="button" onClick={() => changeZoom(zoom * .8)} disabled={zoom <= topologyZoomBounds.min} aria-label="Zoom graph out">−</button>
            <output aria-label="Graph zoom" aria-live="polite">{Math.round(zoom * 100)}%</output>
            <button className="button" onClick={() => changeZoom(zoom * 1.25)} disabled={zoom >= topologyZoomBounds.max} aria-label="Zoom graph in">+</button>
            <button className="button" onClick={fitGraph}>Fit graph</button>
            <button className="button" onClick={() => changeZoom(1, true)}>Reset graph</button>
            <button className="button" onClick={() => relationships.current.get(selected || graph.links[0].id)?.focus()}>Focus relationships</button>
          </div>
          <p className="topology-graph-help" id={graphHelpID}>Graph: arrow keys scroll; + / − zoom; F fits; 0 resets. Tab to a relationship; arrows, Home and End move between reports; Enter or Space selects. The list below stays readable at every zoom.</p>
          <div ref={canvas} className="topology-canvas" tabIndex={0} role="region" aria-label="Scrollable reported neighbor graph" aria-describedby={graphHelpID} onKeyDown={canvasKey}
            onPointerDown={event => { if (event.button !== 0 || (event.target as Element).closest("[role=button]")) return; event.currentTarget.setPointerCapture(event.pointerId); pan.current = { pointer: event.pointerId, x: event.clientX, y: event.clientY, left: event.currentTarget.scrollLeft, top: event.currentTarget.scrollTop }; }}
            onPointerMove={event => { const start = pan.current; if (start?.pointer === event.pointerId) event.currentTarget.scrollTo(start.left - event.clientX + start.x, start.top - event.clientY + start.y); }}
            onPointerUp={event => { if (pan.current?.pointer === event.pointerId) { pan.current = null; event.currentTarget.releasePointerCapture(event.pointerId); } }} onLostPointerCapture={() => { pan.current = null; }}>
            <svg width={bounds.width * zoom} height={bounds.height * zoom} viewBox={`${bounds.x} ${bounds.y} ${bounds.width} ${bounds.height}`} role="group" aria-label={`Reported neighbor graph, page ${page}. The relationship list provides equivalent selection.`}>
              {graph.links.map(link => {
                const edge = geometry.edges.get(link.id)!;
                return <g key={link.id} ref={element => { if (element) edges.current.set(link.id, element); else edges.current.delete(link.id); }} className={`topology-edge ${link.relation_state} ${link.freshness} ${selected === link.id ? "selected" : ""}`} role="button" tabIndex={link.id === (focusedEdge || graph.links[0].id) ? 0 : -1} aria-pressed={selected === link.id} aria-disabled={expired} aria-label={`${link.protocol.toUpperCase()} · ${relationLabel(link.relation_state)}. Inspect ${nodes.get(link.local_node_id)?.label} to ${nodes.get(link.remote_node_id)?.label}, ${link.freshness}`} onFocus={() => setFocusedEdge(link.id)} onClick={() => choose(link)} onKeyDown={event => keyChoose(event, link)}>
                  <path className="topology-edge-hit" d={edge.path} />
                  <path d={edge.path} />
                  <rect x={edge.label.x - topologyLabelSize.width / 2} y={edge.label.y - topologyLabelSize.height / 2} width={topologyLabelSize.width} height={topologyLabelSize.height} rx={4} /><text x={edge.label.x} y={edge.label.y + 4} textAnchor="middle">{link.protocol.toUpperCase()} · {relationLabel(link.relation_state)}</text>
                </g>;
              })}
              {graph.nodes.map(node => { const position = positions.get(node.id)!; return <g key={node.id} className={`topology-node ${node.kind}`} transform={`translate(${position.x},${position.y})`} onClick={() => { if (node.asset_id) onOpenAsset(node.asset_id); }}><title>{node.label}{node.site ? ` · ${node.site}` : node.kind === "asset" ? " · Authorized asset" : " · unresolved observation endpoint"}</title><rect x={-92} y={-24} width={184} height={48} rx={node.kind === "unresolved" ? 20 : 5} /><foreignObject x={-88} y={-20} width={176} height={23}>{node.kind === "asset" ? <button type="button" className="topology-node-label">{node.label}</button> : <span className="topology-node-label">{node.label}</span>}</foreignObject><text textAnchor="middle" y={15} className="topology-node-meta">{node.kind === "asset" ? node.site || "Authorized asset" : "Unresolved endpoint"}</text></g>; })}
            </svg>
          </div>
          <div className="topology-legend"><span>Solid: reciprocal</span><span>Dashed: one-sided</span><span>Conflict and unresolved are explicitly labelled</span><span>Faded: stale</span></div>
          <h3>Relationships on this page</h3>
          <ul className="topology-link-list" aria-label="Reported relationships">{graph.links.map(link => <li key={link.id}><button ref={element => { if (element) relationships.current.set(link.id, element); else relationships.current.delete(link.id); }} className={selected === link.id ? "selected" : ""} disabled={expired} aria-pressed={selected === link.id} onClick={() => choose(link)}><span className="topology-link-endpoints"><strong>{nodes.get(link.local_node_id)?.label}</strong> <span aria-hidden="true">→</span> <strong>{nodes.get(link.remote_node_id)?.label}</strong></span><span><b className={`topology-state ${link.relation_state}`}>{relationLabel(link.relation_state)}</b> · {link.freshness} · {link.protocol.toUpperCase()} · {link.complete ? "Complete observation" : "Incomplete observation"}</span><span className="technical-value" dir="ltr">{identityLabel(link.local_port)} → {identityLabel(link.remote_port)}</span></button></li>)}</ul>
        </div>
        <aside className="topology-detail" aria-label="Selected relationship evidence">
          <h3>Relationship evidence</h3>
          {!selected && <p>Select a relationship in the graph or list to inspect its retained provenance.</p>}
          {detailBusy && <p role="status">Reauthorizing selected evidence…</p>}
          {detailError && <p role="alert" className="form-error">{detailError}</p>}
          {detail && <><dl><dt>Relationship</dt><dd>{relationLabel(detail.link.relation_state)}</dd><dt>Freshness at generation time</dt><dd>{detail.link.freshness}</dd><dt>Identity resolution</dt><dd>{detail.link.resolution}</dd><dt>Observation completeness</dt><dd>{detail.link.complete ? "Complete" : "Incomplete"}</dd><dt>Remote chassis</dt><dd className="technical-value" dir="ltr">{identityLabel(detail.link.remote_chassis)}</dd><dt>Local port</dt><dd className="technical-value" dir="ltr">{identityLabel(detail.link.local_port)}</dd><dt>Remote port</dt><dd className="technical-value" dir="ltr">{identityLabel(detail.link.remote_port)}</dd><dt>Observed</dt><dd>{dateLabel(detail.link.observed_at)}</dd><dt>Received</dt><dd>{dateLabel(detail.link.received_at)}</dd><dt>Reported TTL / age</dt><dd>{detail.link.ttl_seconds === undefined ? "Unknown" : `${detail.link.ttl_seconds}s`} / {detail.link.age_seconds === undefined ? "Unknown" : `${detail.link.age_seconds}s`}</dd></dl>
            <p>{topologyLifetimeNote(detail.link.ttl_seconds, detail.link.age_seconds)}</p>
            {!detail.link.complete && <p>This observation set is incomplete. An unreported neighbor is not evidence of absence or failure.</p>}
            <div className="topology-actions">{detail.nodes.filter(node => node.kind === "asset" && node.asset_id).map(node => <button className="button" key={node.id} onClick={() => onOpenAsset(node.asset_id!)}>Open asset {node.label}</button>)}</div>
            <h4>Retained provenance</h4><p>Original row {detail.link.evidence.item_ordinal + 1} (stored ordinal {detail.link.evidence.item_ordinal})</p><button className="button" onClick={() => { setBatchOrdinal(detail.link.evidence.item_ordinal); setBatchID(detail.link.evidence.batch_id); }}>Inspect source batch</button>
            {detail.link.corroboration && <><p>Corroborating row {detail.link.corroboration.item_ordinal + 1}</p><button className="button" onClick={() => { setBatchOrdinal(detail.link.corroboration!.item_ordinal); setBatchID(detail.link.corroboration!.batch_id); }}>Inspect corroborating batch</button></>}
            {batchID && !batch && !batchError && <p role="status">Reading retained batch…</p>}
            {batchError && <p role="alert" className="form-error">{batchError}</p>}
            {batch && batch.id === batchID && <TopologyOriginal batch={batch} selectedOrdinal={batchOrdinal} />}
          </>}
        </aside>
      </div>}
      <div className="topology-pagination"><span>Page {page} · {graph.links.length} of {graph.total} reported relationships</span><button className="button" disabled={expired || !position.previous.length || busy || authorityBusy || !!authorityError} onClick={() => navigate("previous")}>Previous evidence page</button><button className="button" disabled={expired || !graph.next_cursor || busy || authorityBusy || !!authorityError} onClick={() => navigate("next")}>Next evidence page</button><span>Paging rereads authorized evidence in this generation. Refresh starts a new snapshot.</span></div>
    </>}
    <details className="topology-history-disclosure" onToggle={event => setHistoryOpen((event.target as HTMLDetailsElement).open)}>
      <summary>Retained source-observation history</summary>
      {historyOpen && <Suspense fallback={<p role="status">Loading retained history…</p>}>
        <TopologyHistory base={base} authorityKey={authorityKey} refreshKey={refreshKey} sites={sites} connectors={connectors} />
      </Suspense>}
    </details>
    <TopologySources key={authorityKey} base={base} user={user} member={member} authorityKey={authorityKey} assets={assets} connectors={connectors} revalidateKey={revalidateKey} onChanged={refresh} />
  </section>;
}

export function TopologyOriginal({ batch, selectedOrdinal }: { batch: TopologyBatch; selectedOrdinal?: number }) {
  const observations = batch.original?.observations;
  const selectionMissing = selectedOrdinal !== undefined && (!Number.isInteger(selectedOrdinal) || selectedOrdinal < 0 || !observations?.[selectedOrdinal]);
  return <section className="topology-original" aria-label="Retained topology original"><h4>Source batch</h4><dl><dt>Batch identity</dt><dd className="technical-value" dir="ltr">{batch.id}</dd><dt>Retained receipt</dt><dd>{batch.receipt.accepted_count} observations accepted · {dateLabel(batch.received_at)}</dd><dt>Observed</dt><dd>{dateLabel(batch.observed_at)}</dd><dt>Observation coverage</dt><dd>{batch.complete ? "Complete reported set" : "Incomplete reported set"}</dd><dt>Profile digest</dt><dd className="technical-value" dir="ltr">{batch.profile_hash}</dd><dt>Payload digest</dt><dd className="technical-value" dir="ltr">{batch.payload_hash}</dd></dl>
    {!batch.complete && <p>This batch is incomplete. Passive capture records only advertisements received during its collection window; missing rows do not establish absent neighbors.</p>}
    <p>Accepted rows are authorized source assertions. Their identifiers and digests do not authenticate a device or prove native packet capture. Review native raw frame provenance separately in the collector's protected local spool.</p>
    {selectionMissing && <p role="alert" className="form-error">The selected stored ordinal is absent from this original. No source row identity can be established for that selection.</p>}
    {observations && <><h5>Reported rows in original order</h5>{!observations.length && <p>No rows were reported. An empty batch does not establish neighbor absence.</p>}{observations.map((row, ordinal) => <details key={row.source_row_id} open={selectedOrdinal === ordinal} aria-label={`Original observation row ${ordinal + 1}`}>
      <summary>Row {ordinal + 1}{selectedOrdinal === ordinal ? " · selected evidence" : ""} · {row.protocol.toUpperCase()} · <bdi className="technical-value" dir="ltr">{row.source_row_id}</bdi></summary><dl><dt>Exact source row identity</dt><dd><bdi className="technical-value" dir="ltr">{row.source_row_id}</bdi></dd><dt>Stored ordinal</dt><dd>{ordinal}</dd><dt>Local chassis</dt><dd className="technical-value" dir="ltr">{identityLabel(row.local_chassis)}</dd><dt>Local port</dt><dd className="technical-value" dir="ltr">{identityLabel(row.local_port)}</dd><dt>Remote chassis</dt><dd className="technical-value" dir="ltr">{identityLabel(row.remote_chassis)}</dd><dt>Remote port</dt><dd className="technical-value" dir="ltr">{identityLabel(row.remote_port)}</dd><dt>Reported TTL / age</dt><dd>{row.ttl_seconds === undefined ? "Unknown" : `${row.ttl_seconds}s`} / {row.age_seconds === undefined ? "Unknown" : `${row.age_seconds}s`}</dd></dl><p>{topologyLifetimeNote(row.ttl_seconds, row.age_seconds)}</p>
    </details>)}</>}
    <pre tabIndex={0} aria-label="Original admitted neighbor batch">{JSON.stringify(batch.original, null, 2)}</pre></section>;
}
