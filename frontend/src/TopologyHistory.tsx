// Lazy retained source-observation history. Retained publications only: rows
// are currently authorized observations compared by stable source key. A
// missing row, TTL zero, age or incomplete batch never proves physical link
// removal, device failure or neighbor absence.
import { useEffect, useRef, useState } from "react";
import { APIError, dateLabel, request } from "./api";
import {
  parseTopologyHistoryComparePage, parseTopologyHistorySnapshotPage,
  topologyHistoryCompareQuery, topologyHistoryPageQuery,
  type TopologyHistoryChange, type TopologyHistoryComparePage,
  type TopologyHistorySnapshot, type TopologyHistorySnapshotPage,
} from "./topologyHistoryContracts";

const changeKindLabel: Record<TopologyHistoryChange["kind"], string> = {
  added: "Added",
  no_longer_selected: "No longer selected",
  observation_changed: "Observation changed",
  evidence_refreshed: "Evidence refreshed",
  unchanged: "Unchanged",
};

export function TopologyHistory({ base, authorityKey, refreshKey, sites, connectors }: {
  base: string; authorityKey: string; refreshKey: string; sites: string[]; connectors: { id: string; name?: string }[];
}) {
  const [site, setSite] = useState("");
  const [connectorID, setConnectorID] = useState("");
  const [snapshots, setSnapshots] = useState<TopologyHistorySnapshot[]>([]);
  const [listCursor, setListCursor] = useState<string | null>(null);
  const [listBusy, setListBusy] = useState(false);
  const [listError, setListError] = useState("");
  const [earlier, setEarlier] = useState("");
  const [later, setLater] = useState("");
  const [compare, setCompare] = useState<TopologyHistoryComparePage | null>(null);
  const [compareBusy, setCompareBusy] = useState(false);
  const [compareError, setCompareError] = useState("");
  const listRequestGeneration = useRef(0);
  const compareRequestGeneration = useRef(0);
  const currentScope = useRef("");
  const scope = `${base}:${authorityKey}:${refreshKey}`;
  currentScope.current = scope;
  const expired = compare !== null && Date.parse(compare.expires_at) <= Date.now();

  function loadList(cursor: string | null) {
    const controller = new AbortController(), generation = ++listRequestGeneration.current;
    setListBusy(true); setListError("");
    request<unknown>(`${base}/topology/history/snapshots?${topologyHistoryPageQuery(site, connectorID, cursor)}`, { signal: controller.signal })
      .then(raw => {
        if (controller.signal.aborted || currentScope.current !== scope || listRequestGeneration.current !== generation) return;
        const page: TopologyHistorySnapshotPage = parseTopologyHistorySnapshotPage(raw);
        if (Date.parse(page.expires_at) <= Date.now()) throw new Error("This history page expired. Open the history again to read current retained snapshots.");
        setSnapshots(previous => {
          const seen = new Set(previous.map(snapshot => snapshot.snapshot_id));
          return cursor ? [...previous, ...page.items.filter(snapshot => !seen.has(snapshot.snapshot_id))] : page.items;
        });
        setListCursor(page.next_cursor);
      })
      .catch(cause => {
        if (controller.signal.aborted || currentScope.current !== scope || listRequestGeneration.current !== generation) return;
        setListError(`${(cause as Error).message}${cause instanceof APIError && [400, 404, 409, 410].includes(cause.status) ? " Open the history again to read current retained snapshots." : ""}`);
      })
      .finally(() => { if (!controller.signal.aborted && currentScope.current === scope && listRequestGeneration.current === generation) setListBusy(false); });
    return () => controller.abort();
  }

  useEffect(() => {
    const fence = ++listRequestGeneration.current; void fence;
    setSnapshots([]); setListCursor(null); setEarlier(""); setLater(""); setCompare(null); setCompareError("");
    return loadList(null);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [base, authorityKey, refreshKey, site, connectorID]);

  function runCompare() {
    if (!earlier || !later || earlier === later || compareBusy) return;
    const controller = new AbortController(), generation = ++compareRequestGeneration.current;
    setCompareBusy(true); setCompareError(""); setCompare(null);
    request<unknown>(`${base}/topology/history/compare?${topologyHistoryCompareQuery(earlier, later, site, connectorID)}`, { signal: controller.signal })
      .then(raw => {
        if (controller.signal.aborted || currentScope.current !== scope || compareRequestGeneration.current !== generation) return;
        setCompare(parseTopologyHistoryComparePage(raw));
      })
      .catch(cause => {
        if (controller.signal.aborted || currentScope.current !== scope || compareRequestGeneration.current !== generation) return;
        setCompareError(`${(cause as Error).message}${cause instanceof APIError && [400, 404, 409, 410].includes(cause.status) ? " Select retained snapshots again." : ""}`);
      })
      .finally(() => { if (!controller.signal.aborted && currentScope.current === scope && compareRequestGeneration.current === generation) setCompareBusy(false); });
  }

  return <div className="topology-history">
    <h3>Retained source-observation history</h3>
    <p>Publication revisions order retained snapshots. Comparisons classify stable-key rows: changed observations, refreshed evidence and rows no longer selected. They never prove physical link removal, device failure or neighbor absence.</p>
    <div className="topology-history-filters">
      <label>Publication site
        <select value={site} onChange={event => setSite(event.target.value)}>
          <option value="">All authorized sites</option>
          {sites.map(value => <option key={value} value={value}>{value}</option>)}
        </select>
      </label>
      <label>Publication connector
        <select value={connectorID} onChange={event => setConnectorID(event.target.value)}>
          <option value="">All authorized connectors</option>
          {connectors.map(connector => <option key={connector.id} value={connector.id}>{connector.name || connector.id}</option>)}
        </select>
      </label>
    </div>
    {listBusy && !snapshots.length && <p role="status">Reading retained authorized snapshots…</p>}
    {listError && <p role="alert" className="form-error">{listError}</p>}
    <ol className="topology-history-list" aria-label="Authorized retained topology snapshots">
      {snapshots.map(snapshot => <li key={snapshot.snapshot_id}>
        <div className="topology-history-snapshot">
          <span><bdi className="technical-value" dir="ltr">{snapshot.snapshot_id}</bdi> · revision {snapshot.revision} · {dateLabel(snapshot.recorded_at)}</span>
          <span className="topology-history-actions">
            <button type="button" className="button" aria-pressed={earlier === snapshot.snapshot_id} onClick={() => setEarlier(snapshot.snapshot_id)}>Use as earlier snapshot</button>
            <button type="button" className="button" aria-pressed={later === snapshot.snapshot_id} onClick={() => setLater(snapshot.snapshot_id)}>Use as later snapshot</button>
          </span>
        </div>
        <details className="topology-history-provenance">
          <summary>Publication provenance</summary>
          <dl>
            <dt>Publication origin</dt><dd>{snapshot.origin.kind === "batch" ? "Retained source batch" : "Retained source profile"} · <bdi className="technical-value" dir="ltr">{snapshot.origin.resource_id}</bdi></dd>
            <dt>Publication site</dt><dd>{snapshot.origin.site}</dd>
            <dt>Publication revision</dt><dd>{snapshot.revision}</dd>
            <dt>Recorded</dt><dd>{dateLabel(snapshot.recorded_at)}</dd>
          </dl>
          <p>Recorded timestamps may tie or regress; publication revision is authoritative for ordering.</p>
        </details>
      </li>)}
    </ol>
    {listBusy && snapshots.length > 0 && <p role="status">Reading retained authorized snapshots…</p>}
    {listCursor && <button type="button" className="button" disabled={listBusy} onClick={() => loadList(listCursor)}>More snapshots</button>}
    <div className="topology-history-compare">
      <h4>Compare retained observations</h4>
      <p>Select two authorized snapshots. Rows are matched by stable profile and source-row keys; raw originals are preserved and referenced, never rewritten.</p>
      <button type="button" className="button" disabled={!earlier || !later || earlier === later || compareBusy || expired} onClick={runCompare}>Compare selected snapshots</button>
      {compareBusy && <p role="status">Comparing retained authorized observations…</p>}
      {compareError && <p role="alert" className="form-error">{compareError}</p>}
      {compare && <TopologyHistoryComparison compare={compare} />}
    </div>
  </div>;
}

function TopologyHistoryComparison({ compare }: { compare: TopologyHistoryComparePage }) {
  return <section className="topology-history-result" aria-label="Retained observation comparison">
    <p>Comparing revision {compare.from_snapshot.revision} to revision {compare.to_snapshot.revision} · {compare.items.length} changed rows on this page · {compare.counts.added} added · {compare.counts.no_longer_selected} no longer selected · {compare.counts.observation_changed} observation changed · {compare.counts.evidence_refreshed} evidence refreshed · {compare.counts.unchanged} unchanged</p>
    {Date.parse(compare.expires_at) <= Date.now() && <p role="alert" className="form-error">This history page expired. Run the comparison again to read current retained snapshots.</p>}
    {compare.limitations && <p className="topology-history-limitations">{compare.limitations}</p>}
    <ol className="topology-history-changes" aria-label="Compared retained rows">
      {compare.items.map(change => <li key={`${change.profile_id}/${change.source_row_id}`}>
        <details className="topology-history-change">
          <summary><bdi className="technical-value" dir="ltr">{change.source_row_id}</bdi> · {changeKindLabel[change.kind]}{change.changed_fields.length ? ` · ${change.changed_fields.join(", ")}` : ""}</summary>
          {change.kind === "observation_changed" && <p>Material observation fields differ. This is a change in reported facts, not proof of physical change.</p>}
          {change.kind === "evidence_refreshed" && <p>Reported facts are identical; only retained evidence identity or receipt metadata refreshed.</p>}
          {change.kind === "added" && <p>This stable-key row is selected in the later snapshot only. Addition is a publication selection, not proof of new physical wiring.</p>}
          {change.kind === "no_longer_selected" && <p>This stable-key row is absent from the later selection. Absence does not prove physical link removal or failure.</p>}
          <TopologyHistoryRowView title="Earlier retained row" row={change.before} />
          <TopologyHistoryRowView title="Later retained row" row={change.after} />
        </details>
      </li>)}
    </ol>
  </section>;
}

function TopologyHistoryRowView({ title, row }: { title: string; row: TopologyHistoryChange["before"] }) {
  if (!row) return <p>{title}: not selected in this snapshot.</p>;
  return <dl className="topology-history-row">
    <dt>{title}</dt>
    <dd>
      <bdi className="technical-value" dir="ltr">{row.link_id}</bdi> · batch <bdi className="technical-value" dir="ltr">{row.batch_id}</bdi> · ordinal {row.item_ordinal} · {row.complete ? "complete" : "incomplete"} observation
      · row <bdi className="technical-value" dir="ltr">{row.observation.source_row_id}</bdi> · {row.observation.protocol.toUpperCase()}
      · observed {dateLabel(row.observed_at)} · received {dateLabel(row.received_at)}
      · payload <bdi className="technical-value" dir="ltr">{row.payload_hash}</bdi>
    </dd>
  </dl>;
}
