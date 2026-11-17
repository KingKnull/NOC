import { useEffect, useRef, useState, type FormEvent } from "react";
import { dateLabel, request, type Entity } from "./api";
import { CollectorRequestGate, type CollectorTicket } from "./collectorEvidence";
import { compileNumericDrafts, emptyNumericDraft, identityTagNames, measurementHints, numericDraftHash, numericRuleDraft, numericValidationCurrent, parseNumericRuleJSON, type NumericDraft, type NumericValidation } from "./numericPolicyDraft";
import type { NumericRule } from "./MetricConditions";
import { NumericBacktestPanel } from "./NumericBacktestPanel";
import { serviceDiagnosticRules } from "./ServiceDiagnostics";

export function NumericRuleReview({ rules }: { rules: NumericRule[] }) {
  return <div className="numeric-policy-review">{rules.map((rule) => <article key={rule.key}>
    <strong>{rule.name}</strong><code>{rule.measurement}.{rule.field}</code>
    <p><bdi className="technical-value" dir="ltr">{Object.entries(rule.identity_tags).map(([key, value]) => `${key}=${value}`).join(" · ") || "No identity tags selected — confirm this series has no retained resource tags."}</bdi></p>
    {rule.counter_rate && <p>Monotonic counter rate: counter increase × {rule.counter_rate.scale_numerator}/{rule.counter_rate.scale_denominator} ÷ source interval in seconds. Two fresh ordered unsigned integer samples are required. Reset, wrap and stale intervals establish a new baseline; they cannot fire or clear a threshold.</p>}
    <p>Fire {rule.direction === "above" ? "at or above" : "at or below"} {rule.fire_threshold} {rule.unit} after {rule.fire_seconds}s of sampled evidence. Clear {rule.direction === "above" ? "at or below" : "at or above"} {rule.clear_threshold} {rule.unit} after {rule.recovery_seconds}s. Freshness: {rule.max_age_seconds}s.</p>
    {(rule.fire_seconds === 0 || rule.recovery_seconds === 0) && <p className="context-note">Zero delay explicitly allows a single fresh qualifying sample to transition the condition.</p>}
    <p>{rule.gap_alarm?.enabled ? `A separate ${rule.gap_alarm.severity} missing/untrusted-value alarm uses ${rule.gap_alarm.delay_seconds}s delay and ${rule.gap_alarm.initial_grace_seconds}s commissioning grace.` : "Missing-value alarms are disabled. Threshold faults do not detect every missing value."}</p>
  </article>)}</div>;
}

type Definition = { definition_hash: string; asset_id: string; source_asset_id: string; template: string; settings?: Record<string, string>; max_age_seconds?: number };
type Props = { connector: Entity; base: string; actorId: string; authorityKey: string; csrf: string; busy: boolean; current: boolean; approvedRules: NumericRule[]; onAction: (entity: Entity, action: string, body?: unknown) => Promise<boolean> };
export function NumericPolicyEditor(props: Props) {
  return <NumericPolicyEditorContent key={JSON.stringify([props.base, props.connector.id, props.actorId, props.authorityKey])} {...props} />;
}
function NumericPolicyEditorContent({ connector, base, csrf, busy, current, approvedRules, onAction }: Props) {
  const definition = connector.collector_config as Definition;
  const ids = useRef(1), submission = useRef(false);
  const [drafts, setDrafts] = useState<NumericDraft[]>([emptyNumericDraft("rule-1")]);
  const [importText, setImportText] = useState(""), [reason, setReason] = useState(""), [evidence, setEvidence] = useState(""), [checked, setChecked] = useState(false), [error, setError] = useState(""), [notice, setNotice] = useState("");
  const [draftBinding, setDraftBinding] = useState({ hash: definition.definition_hash, version: connector.version });
  const [gate] = useState(() => new CollectorRequestGate());
  const compiled = compileNumericDrafts(drafts, definition.template);
  const contextKey = JSON.stringify([base, connector.id, connector.version, connector.site, definition, current, compiled?.json || drafts]);
  gate.setContext(contextKey);
  const [validation, setValidation] = useState<{ ticket: CollectorTicket; value: NumericValidation } | null>(null);
  const [flight, setFlight] = useState<CollectorTicket | null>(null), [submitting, setSubmitting] = useState(false);
  const validating = useRef<CollectorTicket | null>(null), mounted = useRef(true);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; gate.setContext(""); }; }, [gate]);
  useEffect(() => { setChecked(false); setNotice(""); }, [contextKey]);
  const pending = !!flight && gate.current(flight);
  const validated = validation && gate.current(validation.ticket) ? validation.value : null;
  const bound = draftBinding.hash === definition.definition_hash && draftBinding.version === connector.version;
  const held = busy || submitting;
  function change(id: string, patch: Partial<NumericDraft>) { setDrafts((items) => items.map((item) => item.id === id ? { ...item, ...patch } : item)); setError(""); }
  function importRules(raw: string) {
    const rules = parseNumericRuleJSON(raw, definition.template);
    if (!rules) { setError("Import 1–30 complete rules for this collection template, at most 16,000 UTF-8 bytes. Duplicate keys, unsupported tags and invalid hysteresis/delays are rejected."); return; }
    setDrafts(rules.map((rule) => numericRuleDraft(rule, `rule-${++ids.current}`))); setError(""); setImportText("");
  }
  async function validate() {
    if (!compiled || held || !current || !bound || validating.current && gate.current(validating.current)) return;
    const ticket = gate.begin("numeric_validation"); validating.current = ticket; setFlight(ticket); setValidation(null); setChecked(false); setError("");
    try {
      const digest = await numericDraftHash(compiled.json);
      if (!gate.current(ticket)) return;
      const result = await request<unknown>(`${base}/connectors/${connector.id}/condition-validate`, { method: "POST", csrf, version: connector.version, body: { rules_json: compiled.json, collector_definition_hash: definition.definition_hash } });
      if (!gate.current(ticket)) return;
      const binding = { workspace: base.split("/").at(-1) || "", connector: connector.id, version: connector.version, asset: definition.asset_id, source: definition.source_asset_id, site: String(connector.site), hash: definition.definition_hash, template: definition.template, json: compiled.json, digest };
      if (!numericValidationCurrent(result, binding) || await numericDraftHash(result.canonical_rules_json) !== result.canonical_rules_sha256) throw new Error("The draft validation could not be verified. Refresh the collector and validate the current rules again.");
      if (gate.current(ticket)) setValidation({ ticket, value: result });
    } catch (cause) { if (gate.current(ticket)) setError((cause as Error).message); }
    finally { if (validating.current === ticket) validating.current = null; if (gate.current(ticket)) setFlight(null); }
  }
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (submission.current || held || !current || !bound || !compiled || !validated || !checked || !reason.trim() || !evidence.trim()) return;
    submission.current = true; setSubmitting(true); setError(""); setNotice("");
    try {
      const saved = await onAction(connector, "condition-propose", { rules_json: compiled.json, collector_definition_hash: definition.definition_hash, reason, qualification_evidence: evidence });
      if (mounted.current) {
        setChecked(false); gate.invalidate("numeric_validation"); setValidation(null);
        if (saved) { setReason(""); setEvidence(""); setNotice("Numeric policy proposal recorded. A different lead or administrator must approve it before evaluation."); }
        else setError("Proposal outcome is unverified. Keep your draft, refresh the collector and validate again before retrying.");
      }
    } catch { if (mounted.current) { gate.invalidate("numeric_validation"); setValidation(null); setChecked(false); setError("Proposal outcome is unverified. Refresh and validate before retrying."); } }
    finally { submission.current = false; if (mounted.current) setSubmitting(false); }
  }
  const tagList = `numeric-tags-${connector.id}`, measurementList = `numeric-measurements-${connector.id}`;
  const numberField = (draft: NumericDraft, key: "fire_threshold" | "clear_threshold" | "fire_seconds" | "recovery_seconds" | "max_age_seconds" | "gap_delay" | "gap_grace" | "scale_numerator" | "scale_denominator", label: string, min?: number, max?: number) => <label>{label}<input type="number" step={key.endsWith("threshold") ? "any" : 1} min={min} max={max} value={draft[key]} disabled={held} onChange={(event) => change(draft.id, { [key]: event.target.value })} /></label>;
  return <details className="numeric-policy-editor"><summary>Propose numeric condition policy</summary>
    <p>Choose exact measurement, field and complete resource tags from real collector samples. Units and failure meanings need commissioning evidence. Compare a supplied value or derive a monotonic counter rate.</p>
    {error && <p role="alert">{error}</p>}{notice && <p role="status">{notice}</p>}
    <datalist id={tagList}>{identityTagNames.map((tag) => <option key={tag} value={tag} />)}</datalist>
    <datalist id={measurementList}>{(measurementHints[definition.template] || []).map((value) => <option key={value} value={value} />)}</datalist>
    <form onSubmit={(event) => void submit(event)}>
      {drafts.map((draft, index) => <fieldset className="numeric-rule-editor" key={draft.id}><legend>Rule {index + 1}{draft.name ? ` · ${draft.name}` : ""}</legend>
        <label>Evidence mode<select value={draft.mode} disabled={held} onChange={(event) => change(draft.id, { mode: event.target.value as NumericDraft["mode"] })}><option value="value">Supplied numeric or boolean value</option><option value="counter_rate">Monotonic unsigned counter rate</option></select></label>
        {draft.mode === "counter_rate" && <><p>Rate = counter increase × scale numerator / denominator / elapsed source seconds. Use 8/1 for bytes to bits per second. First samples, resets, wraps and stale intervals have no rate and cannot clear an existing fault.</p><div className="numeric-fields">{numberField(draft, "scale_numerator", "Rate scale numerator", 1, 1000000000)}{numberField(draft, "scale_denominator", "Rate scale denominator", 1, 1000000000)}</div></>}
        <div className="numeric-fields">{([ ["key", "Stable rule key"], ["name", "Condition name"], ["measurement", "Measurement"], ["field", "Numeric or boolean field"], ["unit", "Reviewed unit"] ] as const).map(([key, label]) => <label key={key}>{label}<input value={draft[key]} list={key === "measurement" ? measurementList : undefined} maxLength={key === "name" ? 128 : key === "unit" ? 32 : 64} disabled={held} data-technical={key !== "name" || undefined} dir={key !== "name" ? "ltr" : undefined} onChange={(event) => change(draft.id, { [key]: event.target.value })} /></label>)}</div>
        <div className="numeric-identity"><strong>Complete retained resource identity</strong><p>Exclude volatile result/status_code tags. Extra identity tags in incoming samples make evidence uncertain.</p>
          {draft.tags.map((tag, tagIndex) => <div className="numeric-tag-row" key={tagIndex}><label>Tag {tagIndex + 1} name<input list={tagList} value={tag.key} disabled={held} data-technical dir="ltr" onChange={(event) => change(draft.id, { tags: draft.tags.map((item, i) => i === tagIndex ? { ...item, key: event.target.value } : item) })} /></label><label>Tag {tagIndex + 1} exact value<input value={tag.value} disabled={held} data-technical dir="ltr" onChange={(event) => change(draft.id, { tags: draft.tags.map((item, i) => i === tagIndex ? { ...item, value: event.target.value } : item) })} /></label><button type="button" className="button" disabled={held} onClick={() => change(draft.id, { tags: draft.tags.filter((_, i) => i !== tagIndex) })}>Remove tag {tagIndex + 1}</button></div>)}
          <button type="button" className="button" disabled={held || draft.tags.length >= 32} onClick={() => change(draft.id, { tags: [...draft.tags, { key: "", value: "" }] })}>Add identity tag</button>
        </div>
        <div className="numeric-fields"><label>Inclusive breach direction<select value={draft.direction} disabled={held} onChange={(event) => change(draft.id, { direction: event.target.value as "above" | "below" })}><option value="above">At or above</option><option value="below">At or below</option></select></label>
          {numberField(draft, "fire_threshold", "Fire threshold")}{numberField(draft, "clear_threshold", "Clear threshold")}{numberField(draft, "fire_seconds", "Sampled firing delay · seconds", 0, 86400)}{numberField(draft, "recovery_seconds", "Sampled clear delay · seconds", 0, 86400)}{numberField(draft, "max_age_seconds", "Freshness budget · seconds", 60, 86400)}
          <label>Fault severity<select value={draft.severity} disabled={held} onChange={(event) => change(draft.id, { severity: event.target.value })}>{["warning", "major", "critical"].map((value) => <option key={value} value={value}>{value}</option>)}</select></label>
        </div>
        <p>The clear threshold must be strictly {draft.direction === "above" ? "lower" : "higher"} than the fire threshold. Sampled delays require repeated fresh evidence; elapsed time alone cannot fire or clear.</p>
        <label>Separate missing/untrusted-value alarm<select value={draft.gap} disabled={held} onChange={(event) => change(draft.id, { gap: event.target.value as NumericDraft["gap"] })}><option value="omitted">Disabled · preserve legacy definition</option><option value="disabled">Explicitly disabled</option><option value="enabled">Enable separate evidence-gap alarm</option></select></label>
        {draft.gap === "enabled" && <div className="numeric-fields">{numberField(draft, "gap_delay", "Missing-value delay · seconds", 60, 86400)}{numberField(draft, "gap_grace", "Commissioning grace · seconds", 0, 86400)}<label>Evidence-gap severity<select value={draft.gap_severity} disabled={held} onChange={(event) => change(draft.id, { gap_severity: event.target.value })}>{["warning", "major", "critical"].map((value) => <option key={value} value={value}>{value}</option>)}</select></label></div>}
        <button type="button" className="button" disabled={held || drafts.length <= 1} onClick={() => setDrafts((items) => items.filter((item) => item.id !== draft.id))}>Remove rule {index + 1}</button>
      </fieldset>)}
      <div className="numeric-editor-actions"><button type="button" className="button" disabled={held || drafts.length >= 30} onClick={() => setDrafts((items) => [...items, emptyNumericDraft(`rule-${++ids.current}`)])}>Add rule</button>{approvedRules.length > 0 && <button type="button" className="button" disabled={held} onClick={() => importRules(JSON.stringify(approvedRules))}>Replace draft with approved rules</button>}{definition.template === "probe_service" && <button type="button" className="button" disabled={held || !current || !bound} onClick={() => importRules(JSON.stringify(serviceDiagnosticRules(definition)))}>Replace draft with service diagnostic rules</button>}</div>
      {definition.template === "probe_service" && <p className="measurement-copy">Service diagnostic starting rules use exact approved targets, 60-second sampled firing/clear delays and separate missing-value alarms. Review thresholds, actual series and failure/recovery evidence before validation and independent approval.</p>}
      <details className="numeric-json-import"><summary>Import existing rule definitions</summary><label>Complete rules JSON<textarea data-technical dir="ltr" rows={6} value={importText} maxLength={16000} disabled={held} onChange={(event) => setImportText(event.target.value)} /></label><button type="button" className="button" disabled={held || !importText} onClick={() => importRules(importText)}>Replace draft from JSON</button></details>
      {!bound && <div className="context-note"><p role="status">Collector configuration or version changed. Review the current definition before rebinding this retained draft.</p><button type="button" className="button" disabled={held || !current} onClick={() => { gate.invalidate("numeric_validation"); setChecked(false); setDraftBinding({ hash: definition.definition_hash, version: connector.version }); }}>Bind draft to reviewed current collector</button></div>}
      {!compiled && <p role="status">Complete every rule with exact tags, finite thresholds, strict hysteresis and explicit whole-second delays before validation.</p>}
      <button type="button" className="button" disabled={held || pending || !current || !bound || !compiled} onClick={() => void validate()}>{pending ? "Validating draft…" : "Validate draft against current collector"}</button>
      {validated && <section className="numeric-validation" aria-label="Validated numeric policy draft"><strong>Draft structure and collector binding validated</strong><NumericRuleReview rules={parseNumericRuleJSON(validated.canonical_rules_json, definition.template)!} /><p>{validated.measurement_note}</p><small>Validated <bdi className="technical-value" dir="ltr">{dateLabel(validated.as_of, true)}</bdi> · current version {validated.connector_version}.</small><details><summary>Exact canonical rules</summary><pre>{validated.canonical_rules_json}</pre><code>{validated.canonical_rules_sha256}</code></details></section>}
      <NumericBacktestPanel connector={connector} base={base} csrf={csrf} rulesJSON={compiled?.json || ""} permitted={current && bound} busy={held} />
      <label>Policy reason<textarea required maxLength={4000} value={reason} disabled={held} onChange={(event) => { setReason(event.target.value); setChecked(false); }} /></label>
      <label>Series identity, units and failure/recovery qualification evidence<textarea required maxLength={4000} value={evidence} disabled={held} onChange={(event) => { setEvidence(event.target.value); setChecked(false); }} /></label>
      <label className="inline-check"><input type="checkbox" checked={checked} disabled={held || !validated} onChange={(event) => setChecked(event.target.checked)} />I reviewed these exact identities, inclusive thresholds, sampled delays, any zero delays and separate missing-value alarms. Validation does not establish source truth or service availability.</label>
      <button type="submit" className="button primary" disabled={held || !current || !bound || !validated || !checked || !reason.trim() || !evidence.trim()}>Submit validated policy for independent approval</button>
    </form>
  </details>;
}
