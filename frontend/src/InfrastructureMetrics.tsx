import { metricNumber } from "./operationalFormatting";
import { useEffect, useRef, useState } from "react";
import { dateLabel, request, type Entity } from "./api";
import { verifyReading, type Definition, type Reading } from "./MetricExplorer";

type Tile = {
  connector: Entity;
  state: string;
  value?: number;
  at?: string;
  sampleAt?: string;
  asOf?: string;
  detail?: string;
};

type CachedReading = {
  expiresAt: number;
  patch: Partial<Tile>;
};

const METRIC_FIELDS: Record<string, string> = {
  cpu: "telegraf_cpu_usage_idle",
  memory: "telegraf_mem_used_percent",
  disk: "telegraf_disk_used_percent",
};

export function infrastructureValue(reading: Reading, metric: string) {
  const series = reading.series.data.result.filter((item) =>
    metric === "cpu" ? item.metric.cpu === "cpu-total" : metric === "disk" ? !item.metric.path || item.metric.path === "/" : true,
  );
  if (!series.length) {
    return {
      state: reading.series.data.result.length
        ? metric === "cpu"
          ? "Unsupported total CPU identity"
          : "Select root path in Metrics explorer"
        : "Missing readings",
    };
  }
  if (series.length !== 1) {
    return { state: "Ambiguous series", detail: "Select an exact resource in Metrics explorer." };
  }
  const point = series[0].values.at(-1);
  if (!point) return { state: "Missing readings" };
  const raw = Number(point[1]);
  if (
    !Number.isFinite(raw) ||
    raw < 0 ||
    raw > 100 ||
    reading.unit !== "percent" ||
    reading.unit_status !== "template_field_contract"
  ) {
    return { state: "Unverified percentage" };
  }
  return {
    state: reading.sample_freshness.status === "current" ? "Measured" : "Stale / unverified source",
    value: metric === "cpu" ? 100 - raw : raw,
    at: new Date(point[0] * 1000).toISOString(),
  };
}

function utilizationClass(value?: number, state?: string): string {
  if (value === undefined || state !== "Measured") return "metric-tile";
  if (value >= 90) return "metric-tile measured is-critical";
  if (value >= 75) return "metric-tile measured is-warning";
  return "metric-tile measured is-healthy";
}

export function InfrastructureMetrics({
  base,
  refreshKey,
  onOpen,
}: {
  base: string;
  refreshKey: string;
  onOpen: (id: string) => void;
}) {
  const [metric, setMetric] = useState("cpu");
  const [mode, setMode] = useState("grid");
  const [search, setSearch] = useState("");
  const [sort, setSort] = useState("name");
  const [cursor, setCursor] = useState("");
  const [trail, setTrail] = useState<string[]>([]);
  const [retry, setRetry] = useState(0);
  // Bounded 30-second client cache keyed by workspace + authority + collector revision + metric
  // prevents N+1 bursts when filtering or revisiting pages; cleared on manual Refresh or scope change.
  const tileCache = useRef<Map<string, CachedReading>>(new Map());
  useEffect(() => {
    tileCache.current.clear();
  }, [base, refreshKey]);

  const key = JSON.stringify([base, refreshKey, metric, search, cursor, retry]);
  const [snapshot, setSnapshot] = useState<{ key: string; tiles?: Tile[]; next?: string; error?: string }>({ key: "" });

  useEffect(() => {
    if (typeof document !== "undefined" && document.visibilityState === "hidden") return;
    const abort = new AbortController();
    setSnapshot({ key });
    const timer = setTimeout(() => {
      void (async () => {
        try {
          const page = await request<{ items: Entity[]; next_cursor?: string }>(
            `${base}/connectors?${new URLSearchParams({ limit: "24", sort: "id", q: search, cursor })}`,
            { signal: abort.signal },
          );
          if (!Array.isArray(page.items) || page.items.length > 24) throw new Error("Malformed collector page.");
          const tiles: Tile[] = page.items.map((connector) => ({ connector, state: "Reading…" }));
          const end = new Date();
          const start = new Date(end.getTime() - 900_000);
          let index = 0;
          const query = {
            metric: METRIC_FIELDS[metric] || METRIC_FIELDS.cpu,
            window: "custom",
            start: start.toISOString(),
            end: end.toISOString(),
          };
          const nowMs = Date.now();
          async function worker() {
            while (index < tiles.length && !abort.signal.aborted) {
              const tile = tiles[index++];
              const definition = tile.connector.collector_config as Definition | undefined;
              if (tile.connector.kind !== "telegraf" || definition?.template !== "host_linux") {
                tile.state = "Unsupported collector";
                tile.detail = "This grid supports approved Linux Telegraf host metrics.";
                continue;
              }
              if (tile.connector.state === "disabled") {
                tile.state = "Disabled collector";
                continue;
              }
              const cacheKey = `${base}:${refreshKey}:${tile.connector.id}:${definition.definition_hash}:${metric}`;
              const cached = tileCache.current.get(cacheKey);
              if (cached && cached.expiresAt > nowMs) {
                Object.assign(tile, cached.patch);
                continue;
              }
              try {
                const reading = await request<Reading & { last_sample_at: string }>(
                  `${base}/connectors/${tile.connector.id}/telemetry?${new URLSearchParams({
                    metric: query.metric,
                    start: query.start,
                    end: query.end,
                  })}`,
                  { signal: abort.signal },
                );
                if (!verifyReading(reading, tile.connector, definition, query, base.split("/").at(-1) || "")) {
                  throw new Error("Query scope or current collector evidence mismatch.");
                }
                const patch: Partial<Tile> = {
                  ...infrastructureValue(reading, metric),
                  sampleAt: reading.last_sample_at,
                  asOf: reading.as_of,
                };
                if (tileCache.current.size > 128) tileCache.current.clear();
                tileCache.current.set(cacheKey, { expiresAt: Date.now() + 30_000, patch });
                Object.assign(tile, patch);
              } catch (e) {
                if (!abort.signal.aborted) {
                  tile.state = "Unavailable";
                  tile.detail = (e as Error).message;
                }
              }
            }
          }
          await Promise.all([worker(), worker(), worker(), worker()]);
          if (!abort.signal.aborted) setSnapshot({ key, tiles, next: page.next_cursor });
        } catch (e) {
          if (!abort.signal.aborted) setSnapshot({ key, error: (e as Error).message });
        }
      })();
    }, 200);
    return () => {
      clearTimeout(timer);
      abort.abort();
    };
  }, [key]);

  const current = snapshot.key === key ? snapshot : undefined;
  const tiles = current?.tiles
    ?.slice()
    .sort((a, b) =>
      sort === "value"
        ? (b.value ?? -1) - (a.value ?? -1)
        : String(a.connector.name).localeCompare(String(b.connector.name)),
    );

  return (
    <section className="infrastructure-metrics" aria-label="Infrastructure metric inventory">
      <header>
        <div>
          <h2>Infrastructure metric inventory</h2>
          <p className="measurement-copy">
            Collector page · latest returned evaluation in a 15-minute window. Meter bands indicate magnitude (75% /
            90% visual guides); configured alert policies govern fault classification.
          </p>
        </div>
        <button
          type="button"
          className="button subtle"
          onClick={() => {
            tileCache.current.clear();
            setRetry((n) => n + 1);
          }}
        >
          Refresh metrics
        </button>
      </header>
      <div className="operator-filter-row">
        <label>
          Find infrastructure collector
          <input
            type="search"
            maxLength={256}
            value={search}
            onChange={(e) => {
              setSearch(e.target.value);
              setCursor("");
              setTrail([]);
            }}
          />
        </label>
        <label>
          Inventory metric
          <select aria-label="Inventory metric" value={metric} onChange={(e) => setMetric(e.target.value)}>
            <option value="cpu">Total CPU busy · percent</option>
            <option value="memory">Memory used · percent</option>
            <option value="disk">Root disk used · percent</option>
          </select>
        </label>
        <label>
          Inventory view
          <select aria-label="Inventory view" value={mode} onChange={(e) => setMode(e.target.value)}>
            <option value="grid">Grid</option>
            <option value="table">Table</option>
          </select>
        </label>
        <label>
          Sort this metric page
          <select aria-label="Sort this metric page" value={sort} onChange={(e) => setSort(e.target.value)}>
            <option value="name">Collector name</option>
            <option value="value">Measured value descending</option>
          </select>
        </label>
      </div>
      {!tiles && (
        <p role={current?.error ? "alert" : "status"} className={current?.error ? "error-banner" : "measurement-copy"}>
          {current?.error || "Reading scoped collectors and metric evidence…"}
        </p>
      )}
      {tiles?.length === 0 && <p role="status">No collectors match this page. Missing collection is not a zero metric.</p>}
      {tiles && mode === "grid" && (
        <div className="infrastructure-metric-grid">
          {tiles.map((tile) => (
            <article key={tile.connector.id} className={utilizationClass(tile.value, tile.state)}>
              <header>
                <button
                  type="button"
                  className="button subtle"
                  disabled={!(tile.connector.collector_config as Definition)?.asset_id}
                  onClick={() => onOpen((tile.connector.collector_config as Definition).asset_id)}
                >
                  {String(tile.connector.name)}
                </button>
                <span>{String(tile.connector.site || "Workspace")}</span>
              </header>
              <strong>{tile.value === undefined ? "—" : `${metricNumber(tile.value, "percent")}%`}</strong>
              {tile.value !== undefined && (
                <meter
                  min={0}
                  max={100}
                  low={75}
                  high={90}
                  optimum={25}
                  value={tile.value}
                  aria-label={`${String(tile.connector.name)} ${metric} percent`}
                />
              )}
              <p>{tile.state}</p>
              {tile.detail ? <small title={tile.detail}>{tile.detail}</small> : null}
              <small>
                Evaluation: <bdi className="technical-value" dir="ltr">{dateLabel(tile.at || "", true)}</bdi>
              </small>
              <small>
                Source sample: <bdi className="technical-value" dir="ltr">{dateLabel(tile.sampleAt || "", true)}</bdi>
              </small>
              <small>
                Query: <bdi className="technical-value" dir="ltr">{dateLabel(tile.asOf || "", true)}</bdi>
              </small>
            </article>
          ))}
        </div>
      )}
      {tiles && mode === "table" && (
        <div
          className="table-scroll metric-table-scroll"
          tabIndex={0}
          role="region"
          aria-label="Infrastructure metric readings · scroll to view all columns"
        >
          <table aria-label="Infrastructure metric readings">
            <thead>
              <tr>
                <th scope="col">Collector</th>
                <th scope="col">Site</th>
                <th scope="col" className="numeric-value">Percent</th>
                <th scope="col">Evidence</th>
                <th scope="col">Evaluation clock</th>
                <th scope="col">Source sample</th>
              </tr>
            </thead>
            <tbody>
              {tiles.map((tile) => (
                <tr key={tile.connector.id}>
                  <td>{String(tile.connector.name)}</td>
                  <td>{String(tile.connector.site || "")}</td>
                  <td className="numeric-value">
                    {tile.value === undefined ? "—" : metricNumber(tile.value, "percent")}
                  </td>
                  <td>
                    {tile.state}
                    {tile.detail && ` · ${tile.detail}`}
                  </td>
                  <td>
                    <bdi className="technical-value" dir="ltr">{dateLabel(tile.at || "", true)}</bdi>
                  </td>
                  <td>
                    <bdi className="technical-value" dir="ltr">{dateLabel(tile.sampleAt || "", true)}</bdi>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <div className="log-pagination">
        <button
          type="button"
          className="button secondary"
          disabled={!trail.length || !tiles}
          onClick={() => {
            const next = [...trail];
            setCursor(next.pop() || "");
            setTrail(next);
          }}
        >
          Previous metric page
        </button>
        <span>Up to 24 collectors / page · 4 concurrent queries · 30s local cache</span>
        <button
          type="button"
          className="button secondary"
          disabled={!current?.next || !tiles}
          onClick={() => {
            setTrail([...trail, cursor]);
            setCursor(current!.next!);
          }}
        >
          Next metric page
        </button>
      </div>
    </section>
  );
}
