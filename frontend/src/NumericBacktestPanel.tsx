import { useEffect, useRef, useState } from "react";
import { dateLabel, request, type Entity } from "./api";
import { CollectorRequestGate, type CollectorTicket } from "./collectorEvidence";
import { numericDraftHash } from "./numericPolicyDraft";
import { maxNumericHistoryBytes, numericBacktestCurrent, type NumericBacktest, type NumericBacktestRule } from "./numericBacktest";

type Props = { connector: Entity; base: string; csrf: string; rulesJSON: string; permitted: boolean; busy: boolean };
export function NumericBacktestChart({ result }: { result: NumericBacktestRule }) {
  const rule = result.rule, points = result.points.filter((point): point is typeof point & { value: number } => point.value !== null);
  if (!points.length) return <p>No comparable numeric values were derived. This does not establish a healthy condition.</p>;
  const minimum = Math.min(rule.fire_threshold, rule.clear_threshold, ...points.map((p) => p.value));
  const maximum = Math.max(rule.fire_threshold, rule.clear_threshold, ...points.map((p) => p.value));
  const scale = Math.max(Math.abs(minimum), Math.abs(maximum), 1);
  const span = maximum / scale - minimum / scale || 1;
  const start = Math.min(...points.map((p) => Date.parse(p.sampled_at))), end = Math.max(...points.map((p) => Date.parse(p.sampled_at)));
  const x = (at: string) => 42 + (Date.parse(at) - start) / (end - start || 1) * 570;
  const y = (value: number) => 150 - (value / scale - minimum / scale) / span * 116;
  return <figure className="numeric-backtest-chart"><svg viewBox="0 0 660 184" role="img" aria-label={`Simulated ${rule.name} values and inclusive thresholds; exact timestamps and dispositions follow in the table`}>
    <line x1="42" x2="612" y1={y(rule.fire_threshold)} y2={y(rule.fire_threshold)} className="backtest-fire-line" /><text x="618" y={y(rule.fire_threshold) + 4}>Fire</text>
    <line x1="42" x2="612" y1={y(rule.clear_threshold)} y2={y(rule.clear_threshold)} className="backtest-clear-line" /><text x="618" y={y(rule.clear_threshold) + 4}>Clear</text>
    {points.map((p, index) => <circle key={index} cx={x(p.sampled_at)} cy={y(p.value)} r={p.disposition === "accepted" ? 3.4 : 4.5} className={p.disposition === "accepted" ? "backtest-accepted-point" : "backtest-discarded-point"}><title>{`${p.sampled_at} · ${p.value} ${rule.unit} · ${p.disposition}`}</title></circle>)}
    <text x="42" y="174">{dateLabel(points[0].sampled_at, true)}</text><text x="612" y="174" textAnchor="end">{dateLabel(points.at(-1)!.sampled_at, true)}</text>
  </svg><figcaption>Solid points were accepted by the simulated detector. Outlined points were ignored or rejected. Thresholds are inclusive. Values between samples are unobserved.</figcaption></figure>;
}

export function NumericBacktestReview({ result }: { result: NumericBacktest }) {
  const rejected = result.frames.filter((frame) => frame.status === "rejected_ingress");
  return <section className="numeric-backtest-review" aria-label="Historical numeric policy simulation">
    <strong>Historical simulation · operator-supplied evidence</strong><p>{result.measurement_note}</p>
    <p><bdi className="technical-value" dir="ltr">{dateLabel(result.starts_at, true)}</bdi> → <bdi className="technical-value" dir="ltr">{dateLabel(result.ends_at, true)}</bdi> · {result.frame_count} supplied frames · {result.supplied_numeric_fields} numeric fields · {rejected.length} rejected ingress frames.</p>
    {rejected.length > 0 && <p role="status">Some frames failed the current ingress contract. Their values did not advance threshold state; quiet-time missing-value evaluation still applies.</p>}
    {result.rules.map((row) => <article key={row.rule.key}>
      <h4>{row.rule.name}</h4><p><code>{row.rule.measurement}.{row.rule.field}</code> · {row.matching_points} matching values · {row.threshold_fires} simulated threshold firings / {row.threshold_clears} clears · {row.gap_fires} separate gap firings / {row.gap_clears} clears.</p>
      <p>Fire at or {row.rule.direction === "above" ? "above" : "below"} {row.rule.fire_threshold} {row.rule.unit} after {row.rule.fire_seconds}s of sampled evidence. Clear at or {row.rule.direction === "above" ? "below" : "above"} {row.rule.clear_threshold} {row.rule.unit} after {row.rule.recovery_seconds}s.</p>
      <p>Final simulated threshold: {row.final_state.phase || "unobserved"}. Evidence: {row.final_state.evidence_status}. Separate gap: {row.final_state.gap_phase || "disabled"}.</p>
      {row.rule.counter_rate && <p>Counter rate × {row.rule.counter_rate.scale_numerator}/{row.rule.counter_rate.scale_denominator} per source second. Baselines, resets and stale intervals have no comparable rate. Exact deltas and intervals appear with each sample.</p>}
      {row.matching_points === 0 && <p role="status">No rule-matching evidence was evaluated. Check the complete resource tags, measurement and field.</p>}
      {(row.events_truncated || row.points_truncated) && <p role="status">Display is truncated: first {row.events.length} of {row.events_total} events and {row.points.length} of {row.matching_points} values. Totals and final state cover the entire supplied history.</p>}
      <NumericBacktestChart result={row} />
      <details><summary>Exact sample clocks and dispositions</summary><div className="table-scroll"><table><thead><tr><th>Frame</th><th>Sampled at · UTC</th><th>Received at · UTC</th><th>Value · {row.rule.unit}</th><th>Disposition</th>{row.rule.counter_rate && <th>Exact counter evidence</th>}</tr></thead><tbody>{row.points.map((point, index) => <tr key={index}><td>{point.frame}</td><td><code>{point.sampled_at}</code></td><td><code>{point.evaluated_at}</code></td><td>{point.value === null ? "No comparable rate" : point.value}</td><td>{point.disposition}</td>{row.rule.counter_rate && <td><code>{point.counter_rate?.counter}</code>{point.counter_rate?.status === "derived" && <> · delta <code>{point.counter_rate.delta}</code> / <code>{point.counter_rate.interval_nanoseconds}</code> ns · rate <code>{point.counter_rate.rate_exact}</code></>}</td>}</tr>)}</tbody></table></div></details>
      <details><summary>Simulated transitions and retained sample events</summary><ol>{row.events.map((event, index) => <li key={index}><code>{event.evaluated_at}</code> · {event.kind} · {event.reason}{event.frame ? ` · frame ${event.frame}` : " · quiet-time scheduler"}</li>)}</ol></details>
    </article>)}
    <details><summary>Every frame’s ingress outcome</summary><ol>{result.frames.map((frame) => <li key={frame.frame}>Frame {frame.frame} · <code>{frame.evaluated_at}</code> · {frame.status} · {frame.validation_code}</li>)}</ol></details>
    <details><summary>Exact input identities and simulation report</summary><p>Rules SHA256: <code>{result.rules_json_sha256}</code></p><p>History SHA256: <code>{result.history_json_sha256}</code></p><pre>{JSON.stringify(result, null, 2)}</pre></details>
  </section>;
}

export function NumericBacktestPanel({ connector, base, csrf, rulesJSON, permitted, busy }: Props) {
  const definition = connector.collector_config as { definition_hash: string; asset_id: string; source_asset_id: string; template: string };
  const [history, setHistory] = useState(""), [error, setError] = useState("");
  const [gate] = useState(() => new CollectorRequestGate());
  const context = JSON.stringify([base, connector.id, connector.version, connector.site, definition, rulesJSON, permitted, busy, history]); gate.setContext(context);
  const [report, setReport] = useState<{ ticket: CollectorTicket; value: NumericBacktest } | null>(null), [flight, setFlight] = useState<CollectorTicket | null>(null);
  const pending = useRef<CollectorTicket | null>(null), reading = useRef<CollectorTicket | null>(null), mounted = useRef(true);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; gate.setContext(""); }; }, [gate]);
  const result = report && gate.current(report.ticket) ? report.value : null;
  const loading = !!flight && gate.current(flight);
  const bytes = new TextEncoder().encode(history).length;
  function change(raw: string) { gate.invalidate("numeric_backtest"); setHistory(raw); setReport(null); setFlight(null); setError(""); }
  async function upload(file: File | undefined) {
    if (!file || busy) return;
    const ticket = gate.begin("numeric_backtest"); reading.current = ticket; setReport(null); setFlight(ticket); setError("");
    try {
      if (file.size > maxNumericHistoryBytes) throw new Error("History is limited to 256 KiB.");
      const raw = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(await file.arrayBuffer());
      if (mounted.current && gate.current(ticket)) change(raw);
    } catch (cause) { if (gate.current(ticket)) setError((cause as Error).message); }
    finally { if (reading.current === ticket) reading.current = null; if (gate.current(ticket)) setFlight(null); }
  }
  async function run() {
    if (busy || !permitted || !rulesJSON || !history || bytes > maxNumericHistoryBytes || pending.current && gate.current(pending.current) || reading.current && gate.current(reading.current)) return;
    const ticket = gate.begin("numeric_backtest"); pending.current = ticket; setFlight(ticket); setReport(null); setError("");
    try {
      const digest = await numericDraftHash(rulesJSON), historyDigest = await numericDraftHash(history);
      if (!gate.current(ticket)) return;
      const value = await request<unknown>(`${base}/connectors/${connector.id}/condition-backtest`, { method: "POST", csrf, version: connector.version, body: { rules_json: rulesJSON, collector_definition_hash: definition.definition_hash, history_json: history } });
      if (!gate.current(ticket)) return;
      const binding = { workspace: base.split("/").at(-1) || "", connector: connector.id, version: connector.version, asset: definition.asset_id, source: definition.source_asset_id, site: String(connector.site), hash: definition.definition_hash, template: definition.template, json: rulesJSON, digest, history, historyDigest };
      if (!numericBacktestCurrent(value, binding) || await numericDraftHash(value.canonical_rules_json) !== value.canonical_rules_sha256) throw new Error("The simulation report could not be verified against this exact draft, history and collector. Refresh and retry.");
      if (gate.current(ticket)) setReport({ ticket, value });
    } catch (cause) { if (gate.current(ticket)) setError((cause as Error).message); }
    finally { if (pending.current === ticket) pending.current = null; if (gate.current(ticket)) setFlight(null); }
  }
  return <details className="numeric-backtest-panel"><summary>Preview rules against historical samples</summary>
    <p>Supply an exact history with sample timestamps and receipt clocks. This optional simulation starts unobserved and preserves nanosecond timestamp tokens. It does not approve the policy or establish source truth.</p>
    <label>Upload history JSON<input type="file" accept="application/json,.json" disabled={busy} onChange={(event) => { const file = event.target.files?.[0]; event.target.value = ""; void upload(file); }} /></label>
    <label>Exact historical input<textarea rows={7} value={history} disabled={busy} data-technical dir="ltr" onChange={(event) => change(event.target.value)} /></label>
    <small>{bytes.toLocaleString()} / {maxNumericHistoryBytes.toLocaleString()} UTF-8 bytes · 1–200 frames · at most 2,000 numeric fields · maximum 31-day window.</small>
    <p>Use <code>numeric-policy-history-v1</code> with <code>initial_state: unobserved</code>, canonical UTC <code>starts_at</code>/<code>ends_at</code>, and ordered <code>frames</code> containing <code>evaluated_at</code> and an exact Telegraf <code>batch</code>. Each metric retains its current <code>noc_config_revision</code> tag. Export history through trusted local procedures; input authenticity remains unverified.</p>
    {error && <p role="alert">{error}</p>}
    <button type="button" className="button" disabled={busy || loading || !permitted || !rulesJSON || !history || bytes > maxNumericHistoryBytes} onClick={() => void run()}>{loading ? reading.current && gate.current(reading.current) ? "Reading history…" : "Simulating history…" : "Run historical simulation"}</button>
    {result && <NumericBacktestReview result={result} />}
  </details>;
}
