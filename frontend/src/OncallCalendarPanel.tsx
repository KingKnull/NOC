import { useEffect, useState } from "react";
import { dateLabel, request, type CalendarException, type CompiledDutyCalendar, type WeeklyDutyRule } from "./api";

const weekdays = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"];
function localDate(date: Date): string {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}-${String(date.getDate()).padStart(2, "0")}`;
}
function initialRule(): WeeklyDutyRule {
  const now = new Date();
  const end = new Date(now); end.setDate(end.getDate() + 90);
  const anchor = new Date(now); anchor.setDate(anchor.getDate() - ((anchor.getDay() + 6) % 7));
  return { schema_version: 1, frequency: "weekly", timezone: Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC", starts_on: localDate(now), ends_on: localDate(end), anchor_date: localDate(anchor), interval_weeks: 1, week_offset: 0, weekdays: [1, 2, 3, 4, 5], start_time: "09:00", end_time: "17:00", ends_next_day: false, ambiguous_time: "reject", nonexistent_time: "reject", exceptions: [] };
}

function dutyTime(value: string, timezone: string): string {
  try {
    return new Date(value).toLocaleString(undefined, { timeZone: timezone, month: "short", day: "numeric", hour: "2-digit", minute: "2-digit", timeZoneName: "short" });
  } catch {
    return `${new Date(value).toISOString()} (shown in UTC)`;
  }
}

export function DutyCalendarSummary({ calendar }: { calendar: CompiledDutyCalendar }) {
  const rule = calendar.rule;
  return <div className="duty-calendar-summary">
    <p><strong>Every {rule.interval_weeks === 1 ? "week" : `${rule.interval_weeks} weeks`}</strong> · {rule.weekdays.map((day) => weekdays[day - 1]).join(", ")}</p>
    {rule.interval_weeks > 1 && <p>Week {rule.week_offset + 1} of {rule.interval_weeks} · rotation anchored {rule.anchor_date}</p>}
    <p>{rule.start_time}–{rule.end_time}{rule.ends_next_day ? " next day" : ""} · {rule.timezone}</p>
    <p className="form-note">Repeated clock times: {rule.ambiguous_time === "reject" ? "require corrected hours" : `use the ${rule.ambiguous_time} time`}. Missing clock times: {rule.nonexistent_time === "reject" ? "require corrected hours" : "skip the whole shift"}.</p>
    <details>
      <summary>{calendar.occurrences.length} duty shifts · {calendar.skipped.length} skipped dates</summary>
      <ol className="duty-occurrences">
        {calendar.occurrences.map((shift) => <li key={shift.starts_at}>
          <strong>{shift.local_date}{shift.exception ? " · exception" : ""}</strong>
          <span>{dutyTime(shift.starts_at, rule.timezone)} → {dutyTime(shift.ends_at, rule.timezone)}</span>
        </li>)}
      </ol>
      {calendar.skipped.length > 0 && <div className="duty-skipped" role="note"><strong>Dates without this duty</strong>
        {calendar.skipped.map((date) => <p key={date.local_date}>{date.local_date} · {date.reason === "reviewed_exception" ? "Reviewed exception" : "Clock time does not exist"}</p>)}
      </div>}
      {rule.exceptions.length > 0 && <div className="duty-skipped"><strong>Exception reasons</strong>{rule.exceptions.map((exception) => <p key={exception.date}>{exception.date} · {exception.reason}</p>)}</div>}
    </details>
  </div>;
}

export function WeeklyDutyEditor({ base, csrf, site, onReady, initialRuleJSON }: { base: string; csrf: string; site: string; onReady: (ready: boolean) => void; initialRuleJSON?: string }) {
  const [rule, setRule] = useState<WeeklyDutyRule>(() => {
    if (initialRuleJSON) { try { return JSON.parse(initialRuleJSON) as WeeklyDutyRule; } catch { return initialRule(); } }
    return initialRule();
  });
  const [preview, setPreview] = useState<CompiledDutyCalendar | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const raw = JSON.stringify(rule);
  function change(patch: Partial<WeeklyDutyRule>) {
    onReady(false);
    setPreview(null);
    setRule((current) => ({ ...current, ...patch }));
  }
  useEffect(() => {
    const abort = new AbortController();
    onReady(false); setPreview(null); setError(""); setLoading(true);
    const timer = setTimeout(() => {
      void request<CompiledDutyCalendar>(`${base}/oncall-calendar/preview`, { method: "POST", csrf, signal: abort.signal, body: { site, recurrence_json: raw } })
        .then((result) => { if (!abort.signal.aborted) { setPreview(result); onReady(true); } })
        .catch((failure: Error) => { if (!abort.signal.aborted) setError(failure.message); })
        .finally(() => { if (!abort.signal.aborted) setLoading(false); });
    }, 250);
    return () => { clearTimeout(timer); abort.abort(); };
  }, [raw, base, csrf, site, onReady]);
  function exceptionChange(index: number, patch: Partial<CalendarException>) {
    const exceptions = rule.exceptions.map((exception, i) => i === index ? { ...exception, ...patch } : exception);
    change({ exceptions });
  }
  return <section className="duty-editor" aria-label="Weekly duty rule">
    <input type="hidden" name="recurrence_json" value={raw} />
    <input type="hidden" name="calendar_preview_sha256" value={preview?.sha256 || ""} />
    <fieldset className="duty-weekdays"><legend>Duty starts on</legend>
      {weekdays.map((day, index) => <button key={day} type="button" aria-pressed={rule.weekdays.includes(index + 1)} onClick={() => change({ weekdays: rule.weekdays.includes(index + 1) ? rule.weekdays.filter((item) => item !== index + 1) : [...rule.weekdays, index + 1].sort((a, b) => a - b) })}>{day}</button>)}
    </fieldset>
    <div className="duty-field-grid">
      <label>First start date<input type="date" value={rule.starts_on} required onChange={(event) => change({ starts_on: event.target.value })} /></label>
      <label>Last start date<input type="date" value={rule.ends_on} required onChange={(event) => change({ ends_on: event.target.value })} /></label>
      <label>Timezone<input value={rule.timezone} required maxLength={128} placeholder="Africa/Tripoli" onChange={(event) => change({ timezone: event.target.value })} /></label>
      <label>Repeat every<select value={rule.interval_weeks} onChange={(event) => change({ interval_weeks: Number(event.target.value), week_offset: Math.min(rule.week_offset, Number(event.target.value) - 1) })}>{Array.from({ length: 8 }, (_, index) => <option key={index} value={index + 1}>{index + 1} {index === 0 ? "week" : "weeks"}</option>)}</select></label>
      {rule.interval_weeks > 1 && <label>Duty week in rotation<select value={rule.week_offset} onChange={(event) => change({ week_offset: Number(event.target.value) })}>{Array.from({ length: rule.interval_weeks }, (_, index) => <option key={index} value={index}>Week {index + 1}</option>)}</select></label>}
      <label>Start time<input type="time" value={rule.start_time} required onChange={(event) => change({ start_time: event.target.value })} /></label>
      <label>End time<input type="time" value={rule.end_time} required onChange={(event) => change({ end_time: event.target.value })} /></label>
      <label className="duty-check"><input type="checkbox" checked={rule.ends_next_day} onChange={(event) => change({ ends_next_day: event.target.checked })} />Duty ends the next day</label>
      <label>Rotation anchor (Monday)<input type="date" value={rule.anchor_date} required onChange={(event) => change({ anchor_date: event.target.value })} /></label>
      <label>When a clock time repeats<select value={rule.ambiguous_time} onChange={(event) => change({ ambiguous_time: event.target.value as WeeklyDutyRule["ambiguous_time"] })}><option value="reject">Require corrected hours</option><option value="earlier">Use the earlier time</option><option value="later">Use the later time</option></select></label>
      <label>When a clock time is missing<select value={rule.nonexistent_time} onChange={(event) => change({ nonexistent_time: event.target.value as WeeklyDutyRule["nonexistent_time"] })}><option value="reject">Require corrected hours</option><option value="skip">Skip that entire shift</option></select></label>
    </div>
    <p className="form-note">The selected dates refer to this timezone. Each shift lasts at most one local day. To alternate responder pairs, use separate rules with the same Monday anchor and a different duty week in the rotation.</p>
    <details className="duty-exceptions" open={rule.exceptions.length > 0 || undefined}>
      <summary>Date exceptions ({rule.exceptions.length})</summary>
      <p className="form-note">Skip a holiday or change duty hours. For different responders, skip that date and request a separate shift with its own approval.</p>
      {rule.exceptions.map((exception, index) => <fieldset key={index} className="duty-exception"><legend>Exception {index + 1}</legend>
        <div className="duty-field-grid">
          <label>Scheduled date<input type="date" value={exception.date} required onChange={(event) => exceptionChange(index, { date: event.target.value })} /></label>
          <label>Action<select value={exception.action} onChange={(event) => { const action = event.target.value as CalendarException["action"]; const replacement: CalendarException = action === "skip" ? { date: exception.date, action, reason: exception.reason } : { ...exception, action, start_time: rule.start_time, end_time: rule.end_time, ends_next_day: rule.ends_next_day }; change({ exceptions: rule.exceptions.map((item, i) => i === index ? replacement : item) }); }}><option value="skip">Skip this duty</option><option value="replace-hours">Change the hours</option></select></label>
          {exception.action === "replace-hours" && <><label>Start time<input type="time" value={exception.start_time || ""} required onChange={(event) => exceptionChange(index, { start_time: event.target.value })} /></label><label>End time<input type="time" value={exception.end_time || ""} required onChange={(event) => exceptionChange(index, { end_time: event.target.value })} /></label><label className="duty-check"><input type="checkbox" checked={exception.ends_next_day || false} onChange={(event) => exceptionChange(index, { ends_next_day: event.target.checked })} />Ends the next day</label></>}
          <label>Reason<input value={exception.reason} required maxLength={1000} onChange={(event) => exceptionChange(index, { reason: event.target.value })} /></label>
        </div>
        <button type="button" className="button" onClick={() => change({ exceptions: rule.exceptions.filter((_, i) => i !== index) })}>Remove exception {index + 1}</button>
      </fieldset>)}
      <button type="button" className="button" disabled={rule.exceptions.length >= 64} onClick={() => change({ exceptions: [...rule.exceptions, { date: "", action: "skip", reason: "" }] })}>Add date exception</button>
    </details>
    <div className="duty-preview" aria-live="polite" aria-busy={loading}>
      {loading && <p>Checking duty dates…</p>}
      {error && <p className="form-error" role="alert">{error}</p>}
      {preview && <><strong>Ready for independent review</strong><DutyCalendarSummary calendar={preview} /></>}
    </div>
  </section>;
}

type Segment = { starts_at: string; ends_at: string; status: string; name?: string; primary_name?: string; secondary_name?: string; schedule_id?: string };
type CoverageCalendar = { as_of: string; segments: Segment[] };

export function OncallCalendarPanel({ base, sites, scoped, refreshKey }: { base: string; sites: string[]; scoped: boolean; refreshKey: string }) {
  const [site, setSite] = useState(scoped ? sites[0] || "" : "");
  const [start, setStart] = useState(() => localDate(new Date()));
  const [result, setResult] = useState<CoverageCalendar | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [shown, setShown] = useState(30);
  useEffect(() => {
    const abort = new AbortController();
    setResult(null); setError(""); setLoading(true); setShown(30);
    if (!start || (scoped && !site)) { setLoading(false); return () => abort.abort(); }
    const from = new Date(`${start}T00:00:00`);
    const to = new Date(from); to.setDate(to.getDate() + 7);
    if (!Number.isFinite(from.getTime())) { setLoading(false); setError("Select a valid date."); return () => abort.abort(); }
    const query = new URLSearchParams({ from: from.toISOString(), to: to.toISOString(), site });
    void request<CoverageCalendar>(`${base}/oncall-calendar?${query}`, { signal: abort.signal })
      .then((data) => { if (!abort.signal.aborted) setResult(data); })
      .catch((failure: Error) => { if (!abort.signal.aborted) setError(failure.message); })
      .finally(() => { if (!abort.signal.aborted) setLoading(false); });
    return () => abort.abort();
  }, [base, site, start, refreshKey, scoped]);
  const states: Record<string, string> = { covered: "Covered", coverage_gap: "Coverage gap", ambiguous_coverage: "Overlapping duty", recipient_unavailable: "Responder unavailable" };
  return <details className="duty-coverage-panel">
    <summary>Coverage calendar <span>Seven-day duty and handoff review</span></summary>
    <div className="duty-field-grid">
      <label>Site<select value={site} onChange={(event) => setSite(event.target.value)}>{!scoped && <option value="">Whole-workspace duty</option>}{sites.map((name) => <option key={name}>{name}</option>)}</select></label>
      <label>Seven days starting<input type="date" value={start} onChange={(event) => setStart(event.target.value)} /></label>
    </div>
    <p className="form-note">Times shown in {Intl.DateTimeFormat().resolvedOptions().timeZone}. Site duty takes precedence over whole-workspace duty. Coverage reflects approved shifts and current responder access; paging routes are checked separately.</p>
    <div aria-live="polite" aria-busy={loading}>
      {loading && <p>Loading coverage…</p>}{error && <p role="alert" className="form-error">{error}</p>}
      {result && <><p className="form-note">Checked <bdi className="technical-value" dir="ltr">{dateLabel(result.as_of, true)}</bdi> · {result.segments.filter((segment) => segment.status !== "covered").length} periods need attention</p>
        <ol className="duty-segments">{result.segments.slice(0, shown).map((segment) => <li key={segment.starts_at} data-state={segment.status}><div><strong>{states[segment.status] || "Unknown coverage"}</strong><span><bdi className="technical-value" dir="ltr">{dateLabel(segment.starts_at, true)}</bdi> → <bdi className="technical-value" dir="ltr">{dateLabel(segment.ends_at, true)}</bdi></span></div>{segment.name && <p>{segment.name} · {segment.primary_name || "Primary"} / {segment.secondary_name || "Secondary"}</p>}</li>)}</ol>
        {shown < result.segments.length && <button type="button" className="button" onClick={() => setShown((count) => count + 30)}>Show 30 more periods ({result.segments.length - shown} remaining)</button>}
      </>}
    </div>
  </details>;
}
