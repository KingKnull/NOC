// NOC-10: bounded evidence-window intent shared by the investigation tools.
//
// Queue and route context already persist (see consoleLocation.ts). Investigation
// clocks did not: flows defaulted to 1h, logs to 24h, and returning to a view
// silently reinstated its default. An operator comparing before/after evidence
// for one outage could therefore describe two different intervals without
// noticing.
//
// This module holds only the *intent* - which interval the operator asked for -
// keyed by authorized workspace and tool. It never persists event bodies,
// queries, or secrets, and it is deliberately not written to the URL: a URL is
// shareable, and a shared link must not restore another person's evidence window
// as though it were their own.
//
// Two intent kinds exist because the tools genuinely differ:
//
//  - relative windows ("15m", "1h", "6h", "24h"), which the flow API accepts and
//    which the log API converts to absolute bounds at request time.
//  - an absolute interval, which only the log tool can evaluate.
//
// A relative window and an absolute interval are *not* interchangeable. Carrying
// one into a tool that cannot express it must report the mismatch so the
// operator chooses, never silently substitute a different range.

export const RELATIVE_WINDOWS = ["15m", "1h", "6h", "24h"] as const;
export type RelativeWindow = (typeof RELATIVE_WINDOWS)[number];

export type WindowIntent =
  | { kind: "relative"; window: RelativeWindow }
  | { kind: "absolute"; from: string; to: string };

export type WindowTool = "flows" | "logs" | "metrics";

// Tool capability. Flows are relative-only today; logs and metrics evaluate
// both a relative window and an explicit historical interval.
const ABSOLUTE_CAPABLE: readonly WindowTool[] = ["logs", "metrics"];

const MS: Record<RelativeWindow, number> = {
  "15m": 15 * 60_000,
  "1h": 60 * 60_000,
  "6h": 6 * 60 * 60_000,
  "24h": 24 * 60 * 60_000,
};

// The longest interval a caller may request, so intent cannot become unbounded.
// The log tool legitimately searches further than the investigation tools, so
// the bound is the widest any tool accepts; each tool's own limit is enforced
// where it is applied (see portableIntent and metricWindowFields).
export const MAX_WINDOW_MS = 24 * 60 * 60_000;
export const LOG_MAX_WINDOW_MS = 31 * 24 * 60 * 60_000;

export function isRelativeWindow(value: unknown): value is RelativeWindow {
  return typeof value === "string" && (RELATIVE_WINDOWS as readonly string[]).includes(value);
}

function parseClock(value: unknown): number | null {
  if (typeof value !== "string" || value === "") return null;
  const ms = Date.parse(value);
  return Number.isFinite(ms) ? ms : null;
}

// Reject anything malformed rather than coercing it into a plausible default,
// so a corrupt or hostile value cannot silently become "the last hour".
export function validIntent(value: unknown, maxSpan: number = MAX_WINDOW_MS): WindowIntent | null {
  if (!value || typeof value !== "object") return null;
  const candidate = value as Record<string, unknown>;
  if (candidate.kind === "relative") {
    return isRelativeWindow(candidate.window) ? { kind: "relative", window: candidate.window } : null;
  }
  if (candidate.kind === "absolute") {
    const from = parseClock(candidate.from), to = parseClock(candidate.to);
    if (from === null || to === null || to <= from || to - from > maxSpan) return null;
    // Keep exact instants, not a re-formatted approximation of them.
    return { kind: "absolute", from: candidate.from as string, to: candidate.to as string };
  }
  return null;
}

export function intentKey(tool: WindowTool, workspace: string): string {
  return `${workspace}:${tool}`;
}

export const toolMaxSpan = (tool: WindowTool): number => tool === "logs" ? LOG_MAX_WINDOW_MS : MAX_WINDOW_MS;

export function rememberIntent(
  store: Map<string, WindowIntent>,
  tool: WindowTool,
  workspace: string,
  candidate: unknown,
): WindowIntent | null {
  const intent = validIntent(candidate, toolMaxSpan(tool));
  // A rejected intent must not overwrite a good one.
  if (!intent) return null;
  store.set(intentKey(tool, workspace), intent);
  return intent;
}

// Restoring is always scoped to the same authorized workspace *and* that tool.
// A different actor or scope therefore never inherits a previous window.
export function recallIntent(store: Map<string, WindowIntent>, tool: WindowTool, workspace: string): WindowIntent | null {
  if (!workspace) return null;
  return validIntent(store.get(intentKey(tool, workspace)), toolMaxSpan(tool));
}

export type CarriedWindow =
  | { state: "applied"; intent: WindowIntent }
  | { state: "unsupported"; intent: WindowIntent; detail: string }
  | { state: "none" };

// Carrying intent into another tool. This is the part that must not lie: when
// the target cannot express the interval, the caller is told so and given the
// exact supported alternative instead of an unannounced substitute.
export function carryIntent(intent: WindowIntent | null, tool: WindowTool, now: number): CarriedWindow {
  if (!intent) return { state: "none" };
  if (intent.kind === "relative") return { state: "applied", intent };
  if (ABSOLUTE_CAPABLE.includes(tool)) return { state: "applied", intent };
  const span = parseClock(intent.to)! - parseClock(intent.from)!;
  const nearest = RELATIVE_WINDOWS.reduce((best, window) =>
    Math.abs(MS[window] - span) < Math.abs(MS[best] - span) ? window : best, RELATIVE_WINDOWS[0]);
  return {
    state: "unsupported",
    intent,
    // Naming the alternative is guidance, not an applied change: the caller must
    // still ask for it.
    detail: `${tool} accepts relative windows only; the requested interval spans ${describeSpan(span)}, nearest supported range ${nearest}.`,
  };
}

export function describeSpan(ms: number): string {
  const minutes = Math.round(ms / 60_000);
  if (minutes < 60) return `${minutes}m`;
  const hours = Math.floor(minutes / 60), rest = minutes % 60;
  return rest ? `${hours}h ${rest}m` : `${hours}h`;
}

// Relative intent becomes concrete bounds at request time. `now` is explicit so
// callers and tests evaluate the same instant.
export function intentBounds(intent: WindowIntent, now: number): { from: string; to: string } {
  if (intent.kind === "absolute") return { from: intent.from, to: intent.to };
  const to = new Date(now);
  return { from: new Date(now - MS[intent.window]).toISOString(), to: to.toISOString() };
}

// What is actually shown beside the evidence. Always the evaluated UTC bounds,
// never the label alone, so a relative window cannot be mistaken for an exact one.
export function boundsLabel(intent: WindowIntent | null, now: number): string {
  if (!intent) return "Window not yet evaluated";
  const { from, to } = intentBounds(intent, now);
  return `Applied UTC ${from} to ${to}`;
}

// The metric tool expresses a relative window as a named range (15m/1h/6h/24h)
// and an absolute interval as a start/end pair. Neither is approximated: an
// interval the metric control cannot hold stays unsupported.
export type MetricWindowFields = { window: string; start: string; end: string };

// Reading a tool's own form fields back into intent. Anything unrecognized
// yields null so a malformed form value cannot become remembered evidence.
export function intentFromFields(window: string, start: string, end: string): WindowIntent | null {
  if (window === "custom") return validIntent({ kind: "absolute", from: start, to: end });
  return isRelativeWindow(window) ? { kind: "relative", window } : null;
}

export function metricWindowFields(intent: WindowIntent | null, now: number): MetricWindowFields | null {
  if (!intent) return null;
  if (intent.kind === "relative") return { window: intent.window, start: "", end: "" };
  const carried = carryIntent(intent, "metrics", now);
  if (carried.state !== "applied") return null;
  return { window: "custom", start: intent.from, end: intent.to };
}

// The log tool searches up to 31 days, but the investigation window contract is
// bounded at 24 hours. A longer log interval is legitimately evaluated for logs
// and must not be carried into flows or metrics as though it were comparable, so
// it is remembered for the log tool only and reported as not portable.
export const LOG_MAX_HOURS = 744;

export function portableIntent(intent: WindowIntent | null): WindowIntent | null {
  if (!intent) return null;
  if (intent.kind === "relative") return intent;
  const from = parseClock(intent.from), to = parseClock(intent.to);
  if (from === null || to === null || to <= from) return null;
  return to - from > MAX_WINDOW_MS ? null : intent;
}

// What a carrier should tell the operator when the remembered interval is real
// for its own tool but out of range for the tool they are moving to.
export function carryNotice(intent: WindowIntent | null, tool: WindowTool): string | null {
  if (!intent || intent.kind !== "absolute" || portableIntent(intent)) return null;
  const from = parseClock(intent.from), to = parseClock(intent.to);
  const span = from !== null && to !== null && to > from ? describeSpan(to - from) : "an unsupported interval";
  return `The remembered interval (${span}) is longer than ${tool} accepts; this tool keeps its own default until you choose a range.`;
}
