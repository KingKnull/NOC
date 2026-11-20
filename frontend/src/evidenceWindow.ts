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

export type WindowTool = "flows" | "logs";

// Tool capability. Flows are relative-only today; logs evaluate both.
const ABSOLUTE_CAPABLE: readonly WindowTool[] = ["logs"];

const MS: Record<RelativeWindow, number> = {
  "15m": 15 * 60_000,
  "1h": 60 * 60_000,
  "6h": 6 * 60 * 60_000,
  "24h": 24 * 60 * 60_000,
};

// The longest interval a caller may request, so intent cannot become unbounded.
export const MAX_WINDOW_MS = 24 * 60 * 60_000;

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
export function validIntent(value: unknown): WindowIntent | null {
  if (!value || typeof value !== "object") return null;
  const candidate = value as Record<string, unknown>;
  if (candidate.kind === "relative") {
    return isRelativeWindow(candidate.window) ? { kind: "relative", window: candidate.window } : null;
  }
  if (candidate.kind === "absolute") {
    const from = parseClock(candidate.from), to = parseClock(candidate.to);
    if (from === null || to === null || to <= from || to - from > MAX_WINDOW_MS) return null;
    // Keep exact instants, not a re-formatted approximation of them.
    return { kind: "absolute", from: candidate.from as string, to: candidate.to as string };
  }
  return null;
}

export function intentKey(tool: WindowTool, workspace: string): string {
  return `${workspace}:${tool}`;
}

export function rememberIntent(
  store: Map<string, WindowIntent>,
  tool: WindowTool,
  workspace: string,
  candidate: unknown,
): WindowIntent | null {
  const intent = validIntent(candidate);
  // A rejected intent must not overwrite a good one.
  if (!intent) return null;
  store.set(intentKey(tool, workspace), intent);
  return intent;
}

// Restoring is always scoped to the same authorized workspace *and* that tool.
// A different actor or scope therefore never inherits a previous window.
export function recallIntent(store: Map<string, WindowIntent>, tool: WindowTool, workspace: string): WindowIntent | null {
  if (!workspace) return null;
  return validIntent(store.get(intentKey(tool, workspace)));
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
