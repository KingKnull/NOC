export type CollectorLane = "telemetry" | "configuration" | "samples" | "replay_review" | "numeric_validation" | "numeric_backtest" | "admission_capacity";
export type CollectorTicket = { epoch: number; context: string; lane: CollectorLane; sequence: number };

// An epoch also invalidates A→B→A responses; matching a context string alone
// would allow the first A response to overwrite a later A request.
export class CollectorRequestGate {
  private context = "";
  private epoch = 0;
  private sequences = { telemetry: 0, configuration: 0, samples: 0, replay_review: 0, numeric_validation: 0, numeric_backtest: 0, admission_capacity: 0 };
  setContext(context: string) {
    if (context !== this.context) { this.context = context; this.epoch++; }
  }
  begin(lane: CollectorLane): CollectorTicket {
    return { context: this.context, epoch: this.epoch, lane, sequence: ++this.sequences[lane] };
  }
  invalidate(lane: CollectorLane) { this.sequences[lane]++; }
  current(ticket: CollectorTicket) {
    return this.context !== "" && ticket.context === this.context && ticket.epoch === this.epoch && ticket.sequence === this.sequences[ticket.lane];
  }
}

export type SampleFreshness = {
  status: "not_observed" | "current" | "stale" | "before_configuration" | "configuration_unverified" | "clock_unverified";
  age_seconds: number | null;
  freshness_budget_seconds: number;
  ingress_max_sample_age_seconds: number;
  local_backlog_age_status: "unverified";
};

export function collectorResponseCurrent(value: unknown, connector: { id: string }, definition: { asset_id: string; definition_hash: string; revision: number }): boolean {
  if (!value || typeof value !== "object") return false;
  const data = value as Record<string, unknown>;
  const freshness = data.sample_freshness as SampleFreshness | undefined;
  return data.connector_id === connector.id && data.asset_id === definition.asset_id && data.definition_hash === definition.definition_hash && data.revision === definition.revision &&
    typeof data.as_of === "string" && Number.isFinite(Date.parse(data.as_of)) &&
    typeof data.heartbeat_status === "string" && ["current", "silent", "disabled", "never_seen", "repair_fenced"].includes(data.heartbeat_status) &&
    typeof data.last_seen === "string" && typeof data.last_sample_at === "string" && typeof data.last_sample_count === "number" && Number.isInteger(data.last_sample_count) && data.last_sample_count >= 0 &&
    typeof data.max_age_seconds === "number" && Number.isInteger(data.max_age_seconds) && data.max_age_seconds >= 120 && data.max_age_seconds <= 86400 && typeof data.store_configured === "boolean" &&
    !!freshness && ["not_observed", "current", "stale", "before_configuration", "configuration_unverified", "clock_unverified"].includes(freshness.status) &&
    (["not_observed", "clock_unverified"].includes(freshness.status) ? freshness.age_seconds === null : typeof freshness.age_seconds === "number" && Number.isFinite(freshness.age_seconds) && freshness.age_seconds >= 0) &&
    (freshness.status === "not_observed" ? data.last_sample_at === "" : data.last_sample_at !== "") &&
    (freshness.status !== "current" || (freshness.age_seconds !== null && freshness.age_seconds <= data.max_age_seconds)) &&
    (freshness.status !== "stale" || (freshness.age_seconds !== null && freshness.age_seconds > data.max_age_seconds)) &&
    freshness.freshness_budget_seconds === data.max_age_seconds && freshness.ingress_max_sample_age_seconds === 86400 && freshness.local_backlog_age_status === "unverified";
}
