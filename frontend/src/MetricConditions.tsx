import { useEffect, useState } from "react";
import { dateLabel, request, type Collection, type Entity } from "./api";
import { NumericPolicyEditor, NumericRuleReview } from "./NumericPolicyEditor";

export type NumericRule = {
  key: string; name: string; measurement: string; field: string; identity_tags: Record<string, string>;
  unit: string; direction: "above" | "below"; fire_threshold: number; clear_threshold: number;
  fire_seconds: number; recovery_seconds: number; max_age_seconds: number; severity: string;
  gap_alarm?: { enabled: false } | { enabled: true; delay_seconds: number; initial_grace_seconds: number; severity: string };
  counter_rate?: { scale_numerator: number; scale_denominator: number };
};
export type CounterRateEvidence = { status: string; counter: string; previous_counter: string; from: string; to: string; interval_nanoseconds: string; delta: string; rate_exact: string };
export type ConditionCandidate = { definition_hash: string; collector_definition_hash: string; requested_by: string; revision: number; rules: NumericRule[]; reason: string; qualification_evidence: string };
export type ConditionContext = {
  connector_id: string; connector_version: number; workspace_id: string; as_of: string; evaluation_status: string;
  policy: { definition_hash: string; revision: number; collector_definition_hash: string; approved_at: string };
  items: { rule: NumericRule; phase: string; trust_state: string; sampled_at: string; value: number | null; breach_since: string; recovery_since: string; alert_id?: string; counter_rate?: CounterRateEvidence | null; coverage?: { enabled: boolean; status: string; phase: string; gap_since: string; eligible_at: string; last_evaluated_at: string; alert_id?: string } }[];
  candidate?: ConditionCandidate; measurement_note: string;
};
export function conditionContextCurrent(context: ConditionContext | null, connector: Entity, base: string) {
  return !!context && context.connector_id === connector.id && context.connector_version === connector.version && `${base}/connectors/${connector.id}` === `/api/v1/workspaces/${context.workspace_id}/connectors/${context.connector_id}`;
}
export function canApproveConditions(context: ConditionContext | null, connector: Entity, base: string, actorId: string, permitted: boolean, busy: boolean) {
  const hash = (connector.collector_config as { definition_hash?: string } | undefined)?.definition_hash;
  return !!(permitted && !busy && conditionContextCurrent(context, connector, base) && context?.candidate && context.candidate.requested_by !== actorId && hash && context.candidate.collector_definition_hash === hash);
}

export function MetricConditionView({ context, current, onOpen }: { context: ConditionContext; current: boolean; onOpen: (kind: Collection, id: string) => void }) {
  return <div className="condition-evidence">
    <p className="coverage-total"><strong>{context.evaluation_status.replaceAll("_", " ")}</strong> · {context.items.length} approved numeric conditions</p>
    {!current && <p role="status">Collector or authority changed. Refresh condition evidence before acting.</p>}
    {!context.items.length && <p>No numeric rules approved. Heartbeat and sample-stream coverage remain separate.</p>}
    {context.items.map(({ rule, phase, trust_state, sampled_at, value, breach_since, recovery_since, alert_id, coverage, counter_rate }) => <article className="coverage-check condition-check" key={rule.key}>
      <header><strong>{rule.name}</strong><span className="status-badge">{phase.replaceAll("_", " ")}</span></header>
      <p><code>{rule.measurement}.{rule.field}</code> · <bdi className="technical-value" dir="ltr">{Object.entries(rule.identity_tags).map(([key, tag]) => `${key}=${tag}`).join(" · ") || "No resource identity tags"}</bdi></p>
      <dl><div><dt>Latest accepted value</dt><dd>{value === null ? "Not observed" : <bdi className="technical-value" dir="ltr">{`${value} ${rule.unit}`}</bdi>}</dd></div><div><dt>Evidence confidence</dt><dd>{(current ? trust_state : "context_changed").replaceAll("_", " ")}</dd></div><div><dt>Source sample</dt><dd>{sampled_at ? <time dateTime={sampled_at}>{dateLabel(sampled_at, true)}</time> : "Not observed"}</dd></div></dl>
      <p>Fire at {rule.direction === "above" ? "≥" : "≤"} {rule.fire_threshold} {rule.unit} for {rule.fire_seconds}s of sampled evidence. Clear at {rule.direction === "above" ? "≤" : "≥"} {rule.clear_threshold} {rule.unit} for {rule.recovery_seconds}s. Freshness budget: {rule.max_age_seconds}s.</p>
      {rule.counter_rate && <p>Monotonic counter rate · scale {rule.counter_rate.scale_numerator}/{rule.counter_rate.scale_denominator} per second. {counter_rate?.status === "derived" ? <>Exact rate: <code>{counter_rate.rate_exact}</code> · delta <code>{counter_rate.delta}</code> over <code>{counter_rate.interval_nanoseconds}</code> nanoseconds.</> : "Awaiting a fresh trusted counter interval. Baselines, resets and gaps cannot fire or clear the threshold."}</p>}
      {breach_since && <small>Breach evidence started <bdi className="technical-value" dir="ltr">{dateLabel(breach_since, true)}</bdi>.</small>}
      {recovery_since && <small>Clear evidence started <bdi className="technical-value" dir="ltr">{dateLabel(recovery_since, true)}</bdi>.</small>}
      {trust_state === "retired" && <p>Detector retired. The last fault remains unconfirmed until separately reconciled.</p>}
      {coverage && <section className="condition-gap" aria-label={`Selected-value coverage for ${rule.name}`}><header><strong>Selected-value coverage</strong><span>{coverage.phase.replaceAll("_", " ")}</span></header><p>Evidence: {(current ? coverage.status : "context_changed").replaceAll("_", " ")}.</p>{rule.gap_alarm?.enabled ? <p>Missing or untrusted values raise a separate {rule.gap_alarm.severity} after {rule.gap_alarm.delay_seconds}s, with {rule.gap_alarm.initial_grace_seconds}s commissioning grace. New fresh evidence can clear this alarm while the threshold fault stays active.</p> : <p>Missing-value alarms are disabled for this rule.</p>}{coverage.eligible_at && <small>Gap eligibility: <bdi className="technical-value" dir="ltr">{dateLabel(coverage.eligible_at, true)}</bdi>.</small>}{coverage.last_evaluated_at && <small>Last coverage evaluation: <bdi className="technical-value" dir="ltr">{dateLabel(coverage.last_evaluated_at, true)}</bdi>.</small>}{coverage.alert_id && <button type="button" className="button" disabled={!current} onClick={() => onOpen("alerts", coverage.alert_id!)}>Investigate missing numeric evidence</button>}</section>}
      {alert_id && <button type="button" className="button" disabled={!current} onClick={() => onOpen("alerts", alert_id)}>Investigate condition alert</button>}
    </article>)}
    <p className="measurement-copy">{context.measurement_note}</p><small>Condition evidence loaded <bdi className="technical-value" dir="ltr">{dateLabel(context.as_of, true)}</bdi></small>
  </div>;
}

export function MetricConditions({ connector, base, actorId, canEngineer, canApprove, busy, authorityKey, csrf, onAction, onOpen }: {
  connector: Entity; base: string; actorId: string; canEngineer: boolean; canApprove: boolean; busy: boolean; authorityKey: string; csrf: string;
  onAction: (entity: Entity, action: string, body?: unknown) => Promise<boolean>; onOpen: (kind: Collection, id: string) => void;
}) {
  const hash = (connector.collector_config as { definition_hash?: string } | undefined)?.definition_hash || "";
  const [context, setContext] = useState<ConditionContext | null>(null);
  const [error, setError] = useState(""); const [refresh, setRefresh] = useState(0);
  const [retireReason, setRetireReason] = useState(""); const [retireHash, setRetireHash] = useState("");
  useEffect(() => {
    const abort = new AbortController(); setContext(null); setError("");
    request<ConditionContext>(`${base}/connectors/${connector.id}/conditions`, { signal: abort.signal }).then((result) => { if (!abort.signal.aborted) setContext(result); }).catch((cause: Error) => { if (!abort.signal.aborted) setError(cause.message); });
    return () => abort.abort();
  }, [base, connector.id, connector.version, hash, refresh, authorityKey]);
  const current = conditionContextCurrent(context, connector, base);
  return <section className="coverage-panel" aria-label="Approved numeric conditions">
    <div className="coverage-heading"><h3>Numeric conditions</h3><button type="button" className="button" onClick={() => setRefresh((n) => n + 1)}>Refresh conditions</button></div>
    {error && <p role="alert">{error}</p>}
    {context && <MetricConditionView context={context} current={current} onOpen={onOpen} />}
    {context?.candidate && canEngineer && <details><summary>Review proposed numeric policy · revision {context.candidate.revision}</summary><p>{context.candidate.reason}</p><NumericRuleReview rules={context.candidate.rules} /><details><summary>Exact proposed rule definitions</summary><pre>{JSON.stringify(context.candidate.rules, null, 2)}</pre></details><p>Qualification evidence: {context.candidate.qualification_evidence}</p><p>A different lead or administrator must approve these exact rules against the current collector configuration. Replacement retires the prior detector and preserves firing faults.</p><button type="button" className="button primary" disabled={!canApproveConditions(context, connector, base, actorId, canApprove, busy)} onClick={() => onAction(connector, "condition-approve", { definition_hash: context.candidate!.definition_hash })}>Approve reviewed numeric policy</button></details>}
    {canEngineer && hash && connector.state !== "disabled" && <NumericPolicyEditor connector={connector} base={base} actorId={actorId} authorityKey={authorityKey} csrf={csrf} busy={busy} current={current} approvedRules={context?.items.map((item) => item.rule) || []} onAction={onAction} />}
    {canApprove && context?.evaluation_status === "active" && <details><summary>Retire numeric detector</summary><form className="coverage-form" onSubmit={async (event) => { event.preventDefault(); if (!current || retireHash !== context.policy.definition_hash || busy) return; if (await onAction(connector, "condition-retire", { definition_hash: retireHash, reason: retireReason })) { setRetireReason(""); setRetireHash(""); } }}><p>Retirement stops numeric evaluation and new paging claims. Requests already in flight retain their delivery history. It preserves firing faults and records no source recovery.</p><label>Retirement reason<textarea required value={retireReason} maxLength={4000} onChange={(event) => setRetireReason(event.target.value)} /></label><label className="inline-check"><input type="checkbox" checked={retireHash === context.policy.definition_hash} onChange={(event) => setRetireHash(event.target.checked ? context.policy.definition_hash : "")} />I reviewed this exact policy and its remaining faults.</label><button className="button" disabled={busy || !current || retireHash !== context.policy.definition_hash}>Retire reviewed detector</button></form></details>}
  </section>;
}

export function RetiredConditionValidation({ alert, permitted, busy, onAction }: { alert: Entity; permitted: boolean; busy: boolean; onAction: (entity: Entity, action: string, body?: unknown) => Promise<boolean> }) {
  const [evidence, setEvidence] = useState(""); const [version, setVersion] = useState(alert.version);
  if (!["metric_condition", "metric_coverage"].includes(alert.origin as string) || alert.condition_evaluation_state !== "retired" || alert.state !== "firing") return null;
  return <section className="coverage-panel" aria-label="Retired condition validation"><h3>Retired detector · recovery unconfirmed</h3><p>This detector has stopped evaluating numeric samples. Record a separately verified operator assessment; this creates no new source observation.</p>{permitted && <form className="coverage-form" onSubmit={async (event) => { event.preventDefault(); if (busy || version !== alert.version) return; if (await onAction(alert, "condition-reconcile", { evidence })) setEvidence(""); }}><label>Operator validation and supporting checks<textarea required rows={3} maxLength={4000} value={evidence} onChange={(event) => setEvidence(event.target.value)} /></label>{version !== alert.version && <div><p role="status">Alert changed. Review the current record before applying your retained validation.</p><button type="button" className="button" disabled={busy} onClick={() => setVersion(alert.version)}>Use reviewed current alert</button></div>}<button className="button" disabled={busy || version !== alert.version}>Reconcile with operator validation</button></form>}</section>;
}
