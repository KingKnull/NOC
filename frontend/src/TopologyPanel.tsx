import { useEffect, useRef, useState, type KeyboardEvent, type PointerEvent } from "react";
import { APIError, dateLabel, request, type Entity, type Membership, type User } from "./api";
import { TopologySources } from "./TopologySources";
import {
  identityLabel,
  parseTopologyBatch,
  parseTopologyDetail,
  parseTopologyGraph,
  relationLabel,
  topologyGeometry,
  topologyLabelSize,
  topologyLifetimeNote,
  topologyQuery,
  type TopologyBatch,
  type TopologyDetail,
  type TopologyFilters,
  type TopologyGraph,
  type TopologyLink,
  type TopologyNode,
} from "./topology";

const ZOOM_STEPS = [0.6, 0.8, 1, 1.25, 1.5, 2] as const;

export function TopologyPanel({
  base,
  user,
  member,
  authorityKey,
  sites,
  assets,
  connectors,
  refreshKey,
  revalidateKey,
  onOpenAsset,
}: {
  base: string;
  user: User;
  member: Membership;
  authorityKey: string;
  sites: string[];
  assets: Entity[];
  connectors: Entity[];
  refreshKey: string;
  revalidateKey: string;
  onOpenAsset: (id: string) => void;
}) {
  const [filters, setFilters] = useState<TopologyFilters>({ site: "", relation: "", freshness: "" });
  const [search, setSearch] = useState("");
  const [selectedNodeID, setSelectedNodeID] = useState("");
  const [zoom, setZoom] = useState<number>(1);
  const [cursor, setCursor] = useState("");
  const [cursorTrail, setCursorTrail] = useState<string[]>([]);
  const [page, setPage] = useState(1);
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

  const canvasRef = useRef<HTMLDivElement | null>(null);
  const panState = useRef<{ pointerId: number; x: number; y: number; left: number; top: number } | null>(null);
  const [panning, setPanning] = useState(false);
  const retained = useRef<TopologyGraph | null>(null);
  const graphScope = useRef("");
  const readGeneration = useRef(0);
  const scope = `${base}:${authorityKey}:${refreshKey}:${epoch}:${topologyQuery(filters, cursor)}`;
  const currentScope = useRef(scope);
  currentScope.current = scope;

  function refresh() {
    retained.current = null;
    setCursor("");
    setCursorTrail([]);
    setPage(1);
    setSelectedNodeID("");
    setEpoch((value) => value + 1);
  }
  function retire(cause: Error) {
    retained.current = null;
    setGraph(null);
    setSelected("");
    setSelectedNodeID("");
    setDetail(null);
    setBatchID("");
    setBatch(null);
    setError(`${cause.message} Refresh to read current authorized evidence.`);
  }
  function filter(next: TopologyFilters) {
    retained.current = null;
    setCursor("");
    setCursorTrail([]);
    setPage(1);
    setSelectedNodeID("");
    setFilters(next);
  }

  useEffect(() => {
    retained.current = null;
    setCursor("");
    setCursorTrail([]);
    setPage(1);
    setSelectedNodeID("");
  }, [base, authorityKey, refreshKey]);

  useEffect(() => {
    const controller = new AbortController();
    const generation = ++readGeneration.current;
    const previous = cursor ? retained.current : null;
    setGraph(null);
    setSelected("");
    setSelectedNodeID("");
    setDetail(null);
    setBatchID("");
    setBatch(null);
    setError("");
    setAuthorityError("");
    setAuthorityBusy(false);
    setBusy(true);
    request<unknown>(`${base}/topology/graph?${topologyQuery(filters, cursor)}`, { signal: controller.signal })
      .then((response) => {
        if (controller.signal.aborted || currentScope.current !== scope || readGeneration.current !== generation) return;
        const result = parseTopologyGraph(response, previous || undefined);
        if (Date.parse(result.expires_at) <= Date.now()) {
          throw new Error("This topology generation has expired. Refresh to read current evidence.");
        }
        retained.current = result;
        graphScope.current = scope;
        setGraph(result);
      })
      .catch((cause) => {
        if (controller.signal.aborted || currentScope.current !== scope || readGeneration.current !== generation) return;
        retained.current = null;
        setError(
          `${(cause as Error).message}${
            cause instanceof APIError && [400, 404, 409, 410].includes(cause.status)
              ? " Refresh to read a new authorized generation."
              : ""
          }`,
        );
      })
      .finally(() => {
        if (!controller.signal.aborted && currentScope.current === scope && readGeneration.current === generation) {
          setBusy(false);
        }
      });
    return () => controller.abort();
  }, [base, scope, cursor, filters]);

  useEffect(() => {
    const previous = retained.current;
    if (!previous || graphScope.current !== scope) return;
    const controller = new AbortController();
    setAuthorityBusy(true);
    setAuthorityError("");
    request<unknown>(`${base}/topology/graph?${topologyQuery(filters, cursor || previous.generation_id)}`, {
      signal: controller.signal,
    })
      .then((response) => {
        if (!controller.signal.aborted && currentScope.current === scope) {
          const result = parseTopologyGraph(response, previous.generation_id ? previous : undefined);
          retained.current = result;
          setGraph(result);
        }
      })
      .catch((cause) => {
        if (controller.signal.aborted || currentScope.current !== scope) return;
        if (!(cause instanceof APIError) || [401, 403, 404, 409, 410].includes(cause.status)) {
          retire(cause as Error);
        } else {
          setAuthorityError(
            `Current source authority could not be rechecked: ${(cause as Error).message} This is the retained snapshot; refresh before acting on it.`,
          );
        }
      })
      .finally(() => {
        if (!controller.signal.aborted && currentScope.current === scope) setAuthorityBusy(false);
      });
    return () => controller.abort();
  }, [base, scope, revalidateKey]);

  useEffect(() => {
    if (!graph) return;
    const timer = setTimeout(() => {
      retained.current = null;
      setGraph(null);
      setSelected("");
      setSelectedNodeID("");
      setDetail(null);
      setBatchID("");
      setBatch(null);
      setError("This topology generation has expired. Refresh to read current evidence.");
    }, Math.max(0, Date.parse(graph.expires_at) - Date.now()));
    return () => clearTimeout(timer);
  }, [graph]);

  useEffect(() => {
    setDetail(null);
    setDetailError("");
    setBatchID("");
    setBatchOrdinal(undefined);
    setBatch(null);
    if (!selected || !graph) {
      setDetailBusy(false);
      return;
    }
    const controller = new AbortController();
    setDetailBusy(true);
    request<unknown>(
      `${base}/topology/links/${encodeURIComponent(selected)}?generation_id=${encodeURIComponent(graph.generation_id)}`,
      { signal: controller.signal },
    )
      .then((response) => {
        if (!controller.signal.aborted && currentScope.current === scope) {
          setDetail(parseTopologyDetail(response, graph, selected));
        }
      })
      .catch((cause) => {
        if (!controller.signal.aborted && currentScope.current === scope) {
          if (cause instanceof APIError && [403, 404, 409, 410].includes(cause.status)) retire(cause);
          else setDetailError((cause as Error).message);
        }
      })
      .finally(() => {
        if (!controller.signal.aborted && currentScope.current === scope) setDetailBusy(false);
      });
    return () => controller.abort();
  }, [base, selected, graph, scope]);

  useEffect(() => {
    setBatch(null);
    setBatchError("");
    if (!batchID || !graph) return;
    const controller = new AbortController();
    request<unknown>(`${base}/topology/batches/${encodeURIComponent(batchID)}`, { signal: controller.signal })
      .then((response) => {
        if (!controller.signal.aborted && currentScope.current === scope) setBatch(parseTopologyBatch(response, batchID));
      })
      .catch((cause) => {
        if (!controller.signal.aborted && currentScope.current === scope) {
          if (cause instanceof APIError && [403, 404, 409, 410].includes(cause.status)) retire(cause);
          else setBatchError((cause as Error).message);
        }
      });
    return () => controller.abort();
  }, [base, batchID, graph, scope]);

  const nodes = new Map(graph?.nodes.map((node) => [node.id, node]));
  const geometry = topologyGeometry(graph?.nodes || [], graph?.links || []);
  const { positions, bounds } = geometry;
  const needle = search.trim().toLowerCase();

  const nodeMatches = (node: TopologyNode): boolean =>
    !needle ||
    node.label.toLowerCase().includes(needle) ||
    (node.site || "").toLowerCase().includes(needle) ||
    (node.asset_id || "").toLowerCase().includes(needle);

  const linkMatches = (link: TopologyLink): boolean => {
    if (selectedNodeID && link.local_node_id !== selectedNodeID && link.remote_node_id !== selectedNodeID) {
      return false;
    }
    if (!needle) return true;
    const local = nodes.get(link.local_node_id);
    const remote = nodes.get(link.remote_node_id);
    return Boolean(
      (local && nodeMatches(local)) ||
        (remote && nodeMatches(remote)) ||
        identityLabel(link.local_port).toLowerCase().includes(needle) ||
        identityLabel(link.remote_port).toLowerCase().includes(needle) ||
        link.protocol.toLowerCase().includes(needle),
    );
  };

  const filteredLinks = (graph?.links || []).filter(linkMatches);
  const selectedNode = selectedNodeID ? nodes.get(selectedNodeID) || null : null;

  const choose = (link: TopologyLink) => {
    setSelected(link.id);
  };
  const keyChoose = (event: KeyboardEvent<SVGGElement>, link: TopologyLink) => {
    if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      choose(link);
    }
  };
  const chooseNode = (node: TopologyNode) => {
    const nextNode = selectedNodeID === node.id ? "" : node.id;
    setSelectedNodeID(nextNode);
    if (nextNode && graph) {
      const incidentLink = graph.links.find((l) => l.local_node_id === node.id || l.remote_node_id === node.id);
      if (incidentLink) setSelected(incidentLink.id);
    }
  };
  const keyChooseNode = (event: KeyboardEvent<SVGGElement>, node: TopologyNode) => {
    if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      chooseNode(node);
    }
  };

  function adjustZoom(delta: number) {
    const idx = ZOOM_STEPS.findIndex((z) => z >= zoom);
    const current = idx === -1 ? ZOOM_STEPS.length - 1 : idx;
    const next = ZOOM_STEPS[Math.max(0, Math.min(ZOOM_STEPS.length - 1, current + delta))];
    setZoom(next);
  }

  function fitZoom() {
    const el = canvasRef.current;
    if (!el || !bounds.width) {
      setZoom(1);
      return;
    }
    const ratio = Math.max(0.6, Math.min(1.5, (el.clientWidth - 24) / bounds.width));
    setZoom(Math.round(ratio * 100) / 100);
  }

  function handleCanvasPointerDown(event: PointerEvent<HTMLDivElement>) {
    if (event.button !== 0 || (event.target as Element)?.closest("[role='button']")) return;
    const el = event.currentTarget;
    panState.current = {
      pointerId: event.pointerId,
      x: event.clientX,
      y: event.clientY,
      left: el.scrollLeft,
      top: el.scrollTop,
    };
    setPanning(true);
    try {
      el.setPointerCapture(event.pointerId);
    } catch {
      // Ignore in synthetic test environments.
    }
  }
  function handleCanvasPointerMove(event: PointerEvent<HTMLDivElement>) {
    const state = panState.current;
    if (!state || state.pointerId !== event.pointerId) return;
    event.currentTarget.scrollLeft = state.left - (event.clientX - state.x);
    event.currentTarget.scrollTop = state.top - (event.clientY - state.y);
  }
  function handleCanvasPointerEnd() {
    panState.current = null;
    setPanning(false);
  }

  return (
    <section className="topology-panel" aria-label="Reported neighbor topology">
      <div className="topology-intro">
        <div>
          <h2>Reported neighbor evidence</h2>
          <p>
            Admitted LLDP/CDP observations. Adjacency, freshness and observation completeness are separate facts;
            expired evidence does not prove a device or link failure.
          </p>
        </div>
        <button type="button" className="button" onClick={refresh} disabled={busy}>
          Refresh topology
        </button>
      </div>
      <div className="topology-filters">
        <label>
          Search nodes or ports
          <input
            type="search"
            aria-label="Search nodes or ports"
            maxLength={128}
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Filter hostname, site, interface…"
          />
        </label>
        <label>
          Topology site
          <select
            aria-label="Topology site"
            value={filters.site}
            onChange={(event) => filter({ ...filters, site: event.target.value })}
          >
            <option value="">All authorized sites</option>
            {sites.map((site) => (
              <option key={site}>{site}</option>
            ))}
          </select>
        </label>
        <label>
          Relationship
          <select
            aria-label="Relationship"
            value={filters.relation}
            onChange={(event) => filter({ ...filters, relation: event.target.value as TopologyFilters["relation"] })}
          >
            <option value="">All relationships</option>
            {(["one_sided", "reciprocal", "conflict", "unresolved"] as const).map((state) => (
              <option key={state} value={state}>
                {relationLabel(state)}
              </option>
            ))}
          </select>
        </label>
        <label>
          Evidence freshness
          <select
            aria-label="Evidence freshness"
            value={filters.freshness}
            onChange={(event) => filter({ ...filters, freshness: event.target.value as TopologyFilters["freshness"] })}
          >
            <option value="">All freshness states</option>
            <option value="fresh">Fresh</option>
            <option value="stale">Stale</option>
            <option value="unknown">Unknown</option>
          </select>
        </label>
      </div>
      {busy && <p role="status">Reading authorized topology evidence…</p>}
      {error && (
        <p role="alert" className="form-error">
          {error}
        </p>
      )}
      {authorityBusy && graph && <p role="status">Rechecking retained source authority…</p>}
      {authorityError && (
        <p role="alert" className="form-error">
          {authorityError}
        </p>
      )}
      {graph && (
        <>
          <div className="topology-generation">
            <span>
              As of <time dateTime={graph.as_of}>{dateLabel(graph.as_of)}</time>
            </span>
            <span>Retained snapshot · revision {graph.revision}</span>
            <span>Expires {dateLabel(graph.expires_at)}</span>
            <details className="topology-generation-identity">
              <summary>Snapshot identity</summary>
              <bdi dir="ltr" className="technical-value">
                {graph.generation_id || "No retained source publication yet"}
              </bdi>
            </details>
          </div>
          {!!graph.limitations.length && (
            <ul className="topology-limitations">
              {graph.limitations.map((limitation, index) => (
                <li key={index}>{limitation}</li>
              ))}
            </ul>
          )}
          {!graph.links.length ? (
            <p className="topology-empty">
              No admitted neighbor evidence matches these filters. Check approved source profiles and retained batches
              below.
            </p>
          ) : (
            <div className="topology-investigation">
              <div className="topology-observations">
                <div className="topology-canvas-toolbar" role="toolbar" aria-label="Topology graph controls">
                  <div className="topology-zoom-controls">
                    <button
                      type="button"
                      className="button subtle"
                      aria-label="Zoom out topology"
                      disabled={zoom <= ZOOM_STEPS[0]}
                      onClick={() => adjustZoom(-1)}
                    >
                      −
                    </button>
                    <output aria-label="Topology zoom level">{Math.round(zoom * 100)}%</output>
                    <button
                      type="button"
                      className="button subtle"
                      aria-label="Zoom in topology"
                      disabled={zoom >= ZOOM_STEPS[ZOOM_STEPS.length - 1]}
                      onClick={() => adjustZoom(1)}
                    >
                      +
                    </button>
                    <button type="button" className="button subtle" onClick={fitZoom}>
                      Fit
                    </button>
                    {zoom !== 1 ? (
                      <button type="button" className="button subtle" onClick={() => setZoom(1)}>
                        Reset 100%
                      </button>
                    ) : null}
                  </div>
                  {(selectedNode || needle) && (
                    <div className="topology-zoom-controls">
                      {selectedNode ? <span>Focused node: {selectedNode.label}</span> : null}
                      {selectedNode?.kind === "asset" && selectedNode.asset_id ? (
                        <button
                          type="button"
                          className="button secondary"
                          onClick={() => onOpenAsset(selectedNode.asset_id!)}
                        >
                          Open asset {selectedNode.label}
                        </button>
                      ) : null}
                      <button
                        type="button"
                        className="button subtle"
                        onClick={() => {
                          setSelectedNodeID("");
                          setSearch("");
                        }}
                      >
                        Clear highlight
                      </button>
                    </div>
                  )}
                </div>
                <div
                  ref={canvasRef}
                  className={`topology-canvas${panning ? " is-panning" : ""}`}
                  tabIndex={0}
                  role="region"
                  aria-label="Scrollable reported neighbor graph"
                  onPointerDown={handleCanvasPointerDown}
                  onPointerMove={handleCanvasPointerMove}
                  onPointerUp={handleCanvasPointerEnd}
                  onPointerCancel={handleCanvasPointerEnd}
                >
                  <svg
                    width={Math.round(bounds.width * zoom)}
                    height={Math.round(bounds.height * zoom)}
                    viewBox={`${bounds.x} ${bounds.y} ${bounds.width} ${bounds.height}`}
                    role="group"
                    aria-label={`Reported neighbor graph, page ${page}. Nodes and edges are keyboard selectable; the relationship list provides equivalent selection.`}
                  >
                    {graph.links.map((link) => {
                      const edge = geometry.edges.get(link.id)!;
                      const dimmed = (needle || selectedNodeID) && !linkMatches(link);
                      return (
                        <g
                          key={link.id}
                          className={`topology-edge ${link.relation_state} ${dimmed ? "stale" : link.freshness} ${
                            selected === link.id ? "selected" : ""
                          }`}
                          role="button"
                          tabIndex={0}
                          aria-pressed={selected === link.id}
                          aria-label={`${link.protocol.toUpperCase()} · ${relationLabel(link.relation_state)}. Inspect ${
                            nodes.get(link.local_node_id)?.label
                          } to ${nodes.get(link.remote_node_id)?.label}, ${link.freshness}`}
                          onClick={() => choose(link)}
                          onKeyDown={(event) => keyChoose(event, link)}
                        >
                          <path className="topology-edge-hit" d={edge.path} />
                          <path d={edge.path} />
                          <rect
                            x={edge.label.x - topologyLabelSize.width / 2}
                            y={edge.label.y - topologyLabelSize.height / 2}
                            width={topologyLabelSize.width}
                            height={topologyLabelSize.height}
                            rx={4}
                          />
                          <text x={edge.label.x} y={edge.label.y + 4} textAnchor="middle">
                            {link.protocol.toUpperCase()} · {relationLabel(link.relation_state)}
                          </text>
                        </g>
                      );
                    })}
                    {graph.nodes.map((node) => {
                      const position = positions.get(node.id)!;
                      const isSelected = selectedNodeID === node.id;
                      const isDimmed =
                        (needle && !nodeMatches(node)) ||
                        (selectedNodeID &&
                          selectedNodeID !== node.id &&
                          !filteredLinks.some((l) => l.local_node_id === node.id || l.remote_node_id === node.id));
                      return (
                        <g
                          key={node.id}
                          className={`topology-node ${node.kind}${isSelected ? " is-selected" : ""}${
                            isDimmed ? " is-dimmed" : ""
                          }`}
                          transform={`translate(${position.x},${position.y})`}
                          role="button"
                          tabIndex={0}
                          aria-pressed={isSelected}
                          aria-label={`Focus node ${node.label}${node.site ? `, ${node.site}` : ", unresolved endpoint"}`}
                          onClick={() => chooseNode(node)}
                          onDoubleClick={() => {
                            if (node.kind === "asset" && node.asset_id) onOpenAsset(node.asset_id);
                          }}
                          onKeyDown={(event) => keyChooseNode(event, node)}
                        >
                          <title>
                            {node.label}
                            {node.site ? ` · ${node.site}` : " · unresolved observation endpoint"}
                            {node.kind === "asset" && node.asset_id ? " (double-click to open asset)" : ""}
                          </title>
                          <rect x={-92} y={-24} width={184} height={48} rx={node.kind === "unresolved" ? 20 : 5} />
                          <text textAnchor="middle" y={-2}>
                            {node.label.length > 24 ? `${node.label.slice(0, 23)}…` : node.label}
                          </text>
                          <text textAnchor="middle" y={15} className="topology-node-meta">
                            {node.kind === "asset" ? node.site || "Authorized asset" : "Unresolved endpoint"}
                          </text>
                        </g>
                      );
                    })}
                  </svg>
                </div>
                <div className="topology-legend">
                  <span>Solid: reciprocal</span>
                  <span>Dashed: one-sided</span>
                  <span>Conflict and unresolved are explicitly labelled</span>
                  <span>Faded: stale or outside highlight</span>
                  <span>Click node to isolate · drag canvas to pan</span>
                </div>
                <h3>
                  Relationships on this page
                  {filteredLinks.length !== graph.links.length
                    ? ` (${filteredLinks.length} of ${graph.links.length} matching)`
                    : ""}
                </h3>
                <ul className="topology-link-list" aria-label="Reported relationships">
                  {filteredLinks.map((link) => (
                    <li key={link.id}>
                      <button
                        type="button"
                        className={selected === link.id ? "selected" : ""}
                        aria-pressed={selected === link.id}
                        onClick={() => choose(link)}
                      >
                        <span className="topology-link-endpoints">
                          <strong>{nodes.get(link.local_node_id)?.label}</strong> <span aria-hidden="true">→</span>{" "}
                          <strong>{nodes.get(link.remote_node_id)?.label}</strong>
                        </span>
                        <span>
                          <b className={`topology-state ${link.relation_state}`}>{relationLabel(link.relation_state)}</b>{" "}
                          · {link.freshness} · {link.protocol.toUpperCase()} ·{" "}
                          {link.complete ? "Complete observation" : "Incomplete observation"}
                        </span>
                        <span className="technical-value" dir="ltr">
                          {identityLabel(link.local_port)} → {identityLabel(link.remote_port)}
                        </span>
                      </button>
                    </li>
                  ))}
                </ul>
              </div>
              <aside className="topology-detail" aria-label="Selected relationship evidence">
                <h3>Relationship evidence</h3>
                {!selected && <p>Select a node or relationship in the graph or list to inspect its retained provenance.</p>}
                {detailBusy && <p role="status">Reauthorizing selected evidence…</p>}
                {detailError && (
                  <p role="alert" className="form-error">
                    {detailError}
                  </p>
                )}
                {detail && (
                  <>
                    <dl>
                      <dt>Relationship</dt>
                      <dd>{relationLabel(detail.link.relation_state)}</dd>
                      <dt>Freshness at generation time</dt>
                      <dd>{detail.link.freshness}</dd>
                      <dt>Identity resolution</dt>
                      <dd>{detail.link.resolution}</dd>
                      <dt>Observation completeness</dt>
                      <dd>{detail.link.complete ? "Complete" : "Incomplete"}</dd>
                      <dt>Remote chassis</dt>
                      <dd className="technical-value" dir="ltr">{identityLabel(detail.link.remote_chassis)}</dd>
                      <dt>Local port</dt>
                      <dd className="technical-value" dir="ltr">{identityLabel(detail.link.local_port)}</dd>
                      <dt>Remote port</dt>
                      <dd className="technical-value" dir="ltr">{identityLabel(detail.link.remote_port)}</dd>
                      <dt>Observed</dt>
                      <dd>{dateLabel(detail.link.observed_at)}</dd>
                      <dt>Received</dt>
                      <dd>{dateLabel(detail.link.received_at)}</dd>
                      <dt>Reported TTL / age</dt>
                      <dd>
                        {detail.link.ttl_seconds === undefined ? "Unknown" : `${detail.link.ttl_seconds}s`} /{" "}
                        {detail.link.age_seconds === undefined ? "Unknown" : `${detail.link.age_seconds}s`}
                      </dd>
                    </dl>
                    <p>{topologyLifetimeNote(detail.link.ttl_seconds, detail.link.age_seconds)}</p>
                    {!detail.link.complete && (
                      <p>
                        This observation set is incomplete. An unreported neighbor is not evidence of absence or failure.
                      </p>
                    )}
                    <div className="topology-actions">
                      {detail.nodes
                        .filter((node) => node.kind === "asset" && node.asset_id)
                        .map((node) => (
                          <button
                            type="button"
                            className="button"
                            key={node.id}
                            onClick={() => onOpenAsset(node.asset_id!)}
                          >
                            Open asset {node.label}
                          </button>
                        ))}
                    </div>
                    <h4>Retained provenance</h4>
                    <p>
                      Original row {detail.link.evidence.item_ordinal + 1} (stored ordinal{" "}
                      {detail.link.evidence.item_ordinal})
                    </p>
                    <button
                      type="button"
                      className="button"
                      onClick={() => {
                        setBatchOrdinal(detail.link.evidence.item_ordinal);
                        setBatchID(detail.link.evidence.batch_id);
                      }}
                    >
                      Inspect source batch
                    </button>
                    {detail.link.corroboration && (
                      <>
                        <p>Corroborating row {detail.link.corroboration.item_ordinal + 1}</p>
                        <button
                          type="button"
                          className="button"
                          onClick={() => {
                            setBatchOrdinal(detail.link.corroboration!.item_ordinal);
                            setBatchID(detail.link.corroboration!.batch_id);
                          }}
                        >
                          Inspect corroborating batch
                        </button>
                      </>
                    )}
                    {batchID && !batch && !batchError && <p role="status">Reading retained batch…</p>}
                    {batchError && (
                      <p role="alert" className="form-error">
                        {batchError}
                      </p>
                    )}
                    {batch && batch.id === batchID && <TopologyOriginal batch={batch} selectedOrdinal={batchOrdinal} />}
                  </>
                )}
              </aside>
            </div>
          )}
          <div className="topology-pagination">
            <button
              type="button"
              className="button secondary"
              disabled={!cursorTrail.length || busy}
              onClick={() => {
                const prevCursor = cursorTrail[cursorTrail.length - 1] ?? "";
                setCursorTrail((trail) => trail.slice(0, -1));
                setCursor(prevCursor);
                setPage((value) => Math.max(1, value - 1));
              }}
            >
              Previous evidence page
            </button>
            <span>
              Page {page} · {graph.links.length} of {graph.total} reported relationships
            </span>
            <button
              type="button"
              className="button"
              disabled={!graph.next_cursor || busy}
              onClick={() => {
                setCursorTrail((trail) => [...trail, cursor]);
                setCursor(graph.next_cursor!);
                setPage((value) => value + 1);
              }}
            >
              Next evidence page
            </button>
            <span>Paging retains this generation. Refresh starts a new authorized snapshot.</span>
          </div>
        </>
      )}
      <TopologySources
        key={authorityKey}
        base={base}
        user={user}
        member={member}
        authorityKey={authorityKey}
        assets={assets}
        connectors={connectors}
        revalidateKey={revalidateKey}
        onChanged={refresh}
      />
    </section>
  );
}

export function TopologyOriginal({ batch, selectedOrdinal }: { batch: TopologyBatch; selectedOrdinal?: number }) {
  const observations = batch.original?.observations;
  const selectionMissing =
    selectedOrdinal !== undefined &&
    (!Number.isInteger(selectedOrdinal) || selectedOrdinal < 0 || !observations?.[selectedOrdinal]);
  return (
    <section className="topology-original" aria-label="Retained topology original">
      <h4>Source batch</h4>
      <dl>
        <dt>Batch identity</dt>
        <dd className="technical-value" dir="ltr">{batch.id}</dd>
        <dt>Retained receipt</dt>
        <dd>
          {batch.receipt.accepted_count} observations accepted · {dateLabel(batch.received_at)}
        </dd>
        <dt>Observed</dt>
        <dd>{dateLabel(batch.observed_at)}</dd>
        <dt>Observation coverage</dt>
        <dd>{batch.complete ? "Complete reported set" : "Incomplete reported set"}</dd>
        <dt>Profile digest</dt>
        <dd className="technical-value" dir="ltr">{batch.profile_hash}</dd>
        <dt>Payload digest</dt>
        <dd className="technical-value" dir="ltr">{batch.payload_hash}</dd>
      </dl>
      {!batch.complete && (
        <p>
          This batch is incomplete. Passive capture records only advertisements received during its collection window;
          missing rows do not establish absent neighbors.
        </p>
      )}
      <p>
        Accepted rows are authorized source assertions. Their identifiers and digests do not authenticate a device or
        prove native packet capture. Review native raw frame provenance separately in the collector&apos;s protected
        local spool.
      </p>
      {selectionMissing && (
        <p role="alert" className="form-error">
          The selected stored ordinal is absent from this original. No source row identity can be established for that
          selection.
        </p>
      )}
      {observations && (
        <>
          <h5>Reported rows in original order</h5>
          {!observations.length && <p>No rows were reported. An empty batch does not establish neighbor absence.</p>}
          {observations.map((row, ordinal) => (
            <details key={row.source_row_id} open={selectedOrdinal === ordinal} aria-label={`Original observation row ${ordinal + 1}`}>
              <summary>
                Row {ordinal + 1}
                {selectedOrdinal === ordinal ? " · selected evidence" : ""} · {row.protocol.toUpperCase()} ·{" "}
                <bdi className="technical-value" dir="ltr">{row.source_row_id}</bdi>
              </summary>
              <dl>
                <dt>Exact source row identity</dt>
                <dd>
                  <bdi className="technical-value" dir="ltr">{row.source_row_id}</bdi>
                </dd>
                <dt>Stored ordinal</dt>
                <dd>{ordinal}</dd>
                <dt>Local chassis</dt>
                <dd className="technical-value" dir="ltr">{identityLabel(row.local_chassis)}</dd>
                <dt>Local port</dt>
                <dd className="technical-value" dir="ltr">{identityLabel(row.local_port)}</dd>
                <dt>Remote chassis</dt>
                <dd className="technical-value" dir="ltr">{identityLabel(row.remote_chassis)}</dd>
                <dt>Remote port</dt>
                <dd className="technical-value" dir="ltr">{identityLabel(row.remote_port)}</dd>
                <dt>Reported TTL / age</dt>
                <dd>
                  {row.ttl_seconds === undefined ? "Unknown" : `${row.ttl_seconds}s`} /{" "}
                  {row.age_seconds === undefined ? "Unknown" : `${row.age_seconds}s`}
                </dd>
              </dl>
              <p>{topologyLifetimeNote(row.ttl_seconds, row.age_seconds)}</p>
            </details>
          ))}
        </>
      )}
      <pre tabIndex={0} aria-label="Original admitted neighbor batch">
        {JSON.stringify(batch.original, null, 2)}
      </pre>
    </section>
  );
}
