export type Membership = {
  id: string;
  name: string;
  role: string;
  sites: string[] | null;
  state: string;
};
export type User = {
  id: string;
  name: string;
  username: string;
  csrf_token: string;
  workspaces: Membership[];
};
export type TimelineEntry = {
  action?: string;
  author?: string;
  body?: string;
  audience?: string;
  at: string;
  evidence?: string;
  actor_id?: string;
  previous_owner_id?: string;
  previous_owner?: string;
  owner_id?: string;
  owner?: string;
  reason?: string;
};
export type PolicyPreview = {
  preview_id: string;
  generated_at: string;
  sampled_alerts: number;
  matching_alerts: number;
  severity_changes: number;
  source_severity_missing: number;
  truncated: boolean;
  limitation: string;
  diff: Record<string, { before: string; after: string }>;
};
export type MajorCommand = {
  membership_status?: string;
  active?: boolean;
  cycle?: number;
  commander_id?: string;
  commander_name?: string;
  communications_lead_id?: string;
  communications_lead_name?: string;
  war_room?: string;
  criteria?: string;
  impact?: string;
  restoration_priorities?: string;
  update_interval_seconds?: number;
  next_update_at?: string;
  last_update_at?: string;
  last_update_late?: boolean;
  update_overdue?: boolean;
  review_state?: string;
  review_owner_id?: string;
  review_task_id?: string;
  review_owner_name?: string;
  review_due_at?: string;
  review_overdue?: boolean;
  cause_confidence?: string;
};
export type CoordinationView = {
  incident_id: string;
  incident_version: number;
  major: MajorCommand;
  workstreams: Entity[];
  items: (TimelineEntry & {
    id: string;
    incident_version: number;
    late?: boolean;
    due_before?: string;
    channel?: string;
    recipient_group?: string;
    reason?: string;
    validation_evidence?: string;
    objective?: string;
    workstream_id?: string;
  })[];
  next_cursor?: string;
  as_of: string;
};
export type CalendarException = {
  date: string;
  action: "skip" | "replace-hours";
  start_time?: string;
  end_time?: string;
  ends_next_day?: boolean;
  reason: string;
};
export type WeeklyDutyRule = {
  schema_version: 1;
  frequency: "weekly";
  timezone: string;
  starts_on: string;
  ends_on: string;
  anchor_date: string;
  interval_weeks: number;
  week_offset: number;
  weekdays: number[];
  start_time: string;
  end_time: string;
  ends_next_day: boolean;
  ambiguous_time: "reject" | "earlier" | "later";
  nonexistent_time: "reject" | "skip";
  exceptions: CalendarException[];
};
export type CompiledDutyCalendar = {
  rule: WeeklyDutyRule;
  occurrences: { local_date: string; starts_at: string; ends_at: string; exception: boolean }[];
  skipped: { local_date: string; reason: string }[];
  sha256: string;
};
export type DutyReplacementReview = {
  schema_version: 1;
  scope: "approved_source_duty_replacement";
  source_id: string;
  source_version: number;
  source_name: string;
  source_primary_id: string;
  source_secondary_id: string;
  source_primary_name: string;
  source_secondary_name: string;
  source_definition_sha256: string;
  replacement_id: string;
  replacement_definition_sha256: string;
  cutover_at: string;
  lost_coverage: { starts_at: string; ends_at: string }[];
  gained_coverage: { starts_at: string; ends_at: string }[];
  lost_seconds: number;
  gained_seconds: number;
  preserves_source_coverage: boolean;
  sha256: string;
};
export type PagingDeliveryBinding = {
  recipient_id: string;
  recipient_name: string;
  route_id: string;
  route_version: number;
  schedule_id: string;
  schedule_version: number;
  schedule_occurrence_start: string;
  schedule_occurrence_end: string;
  fallback_route: string;
  channel: string;
  site: string;
};
export type PagingReconciliationReview = {
  id: string;
  sha256: string;
  notification_id: string;
  source_delivery_id: string;
  source_sha256: string;
  target: PagingDeliveryBinding;
  target_sha256: string;
  requested_by: string;
  requested_by_name: string;
  requested_at: string;
  expires_at: string;
  reason: string;
  gateway_review: string;
  gateway_contract: "delivery-id-v2";
  ack_deadline_at: string;
  fallback_due_at: string;
  approved_by_name?: string;
  approved_at?: string;
  duplicate_risk_acceptance?: string;
};
export type Entity = {
  id: string;
  version: number;
  created_at: string;
  updated_at: string;
  name?: string;
  summary?: string;
  state?: string;
  severity?: string;
  site?: string;
  owner?: string;
  service?: string;
  type?: string;
  ip?: string;
  source_id?: string;
  asset_id?: string;
  asset_name?: string;
  connector_id?: string;
  condition_key?: string;
  occurrence_id?: string;
  observed_at?: string;
  last_seen?: string;
  freshness?: string;
  routing?: string;
  acknowledged?: boolean;
  acknowledged_at?: string;
  resolved_at?: string;
  resolved_by?: string;
  response_episode_id?: string;
  detected_at?: string;
  detection_clock?: "source_event" | "source_sample" | "local_evaluation";
  recorded_acknowledgement_seconds?: string | null;
  priority?: string;
  number?: string;
  alert_id?: string;
  timeline?: TimelineEntry[];
  description?: string;
  content?: string;
  risk?: string;
  review_date?: string;
  starts_at?: string;
  ends_at?: string;
  reason?: string;
  calendar?: CompiledDutyCalendar;
  duty_status?: string;
  active_from?: string;
  active_until?: string;
  replaces_id?: string;
  replaces_version?: number;
  replaced_by_id?: string;
  cutover_at?: string;
  replacement_review?: DutyReplacementReview;
  replacement_gap_acceptance?: string;
  replacement_withdrawal?: { source_restored: boolean; reason?: string; source_version?: number; at: string };
  requester?: string;
  requester_id?: string;
  approver?: string;
  outgoing?: string;
  outgoing_id?: string;
  incoming?: string;
  accepted_at?: string;
  kind?: string;
  ack_state?: string;
  delivery_id?: string;
  delivery_revision?: number;
  reconciliation_candidate?: PagingReconciliationReview;
  last_reconciliation?: PagingReconciliationReview;
  delivery_history?: {
    delivery_id: string;
    snapshot: Entity;
    snapshot_sha256: string;
    retired_at: string;
    delivery_state?: string;
    delivery_callback_version?: number;
  }[];
  route?: string;
  last_error?: string;
  credential_token?: string;
  evidence?: Record<string, unknown>;
  measurement_note?: string;
  preview?: PolicyPreview;
  source_severity?: string;
  classification_status?: string;
  major?: MajorCommand;
  snapshot?: Record<string, Entity[]>;
  [key: string]: unknown;
};
export type Snapshot = {
  workspace_id: string;
  workspace_name: string;
  workspace_state: string;
  workspace_version: number;
  cursor: string;
  training_data: boolean;
  server_time: string;
  counts: Record<string, number>;
} & Record<Collection, Entity[]>;
export type WorkspaceLifecycle = {
  id: string;
  name: string;
  state: string;
  version: number;
  state_reason: string;
  updated_at: string;
  archived_at?: string;
  retention_until?: string;
  archive_readiness?: {
    pending_jobs: number;
    open_incidents: number;
    unacknowledged_faults: number;
    eligible: boolean;
    active_major_incidents: number;
    pending_reviews: number;
    open_workstreams: number;
    open_problems: number;
    open_problem_tasks: number;
  };
};
export type OperationalReport = {
  report_id: string;
  workspace_id: string;
  kind: string;
  as_of: string;
  from?: string;
  to?: string;
  site: string;
  measurement_note: string;
  summary: Record<string, unknown>;
  items: Entity[];
  formula_version?: string;
  truncated?: boolean;
  row_limit_per_collection?: number;
};
export type SharedViewDefinition = {
  schema_version: 1;
  view: string;
  search: string;
  filter: string;
  sort: string;
  panel_width: number;
  density: "comfortable" | "compact";
};
export type SharedView = {
  id: string;
  workspace_id: string;
  version: number;
  schema_version: 1;
  name: string;
  site: string;
  state: "active" | "retired";
  owner_id: string;
  owner_name: string;
  created_at: string;
  updated_at: string;
  changed_by: string;
  changed_by_name: string;
  change_reason: string;
  definition: SharedViewDefinition;
  can_edit: boolean;
  can_transfer_owner: boolean;
  can_apply: boolean;
};
export type Collection =
  | "asset_service_links"
  | "monitoring_templates"
  | "inventory_candidates"
  | "assets"
  | "services"
  | "alerts"
  | "incidents"
  | "problems"
  | "maintenance"
  | "runbooks"
  | "handovers"
  | "connectors"
  | "notifications"
  | "policies"
  | "oncall_schedules"
  | "notification_routes";
export type MonitoringTemplate = Entity & {
  requested_by: string;
  template_family_id: string;
  template_revision: number;
  definition_hash: string;
  usable: boolean;
  review_overdue: boolean;
  definition: {
    name: string;
    owner: string;
    site: string;
    connector_kind: string;
    device_type: string;
    slots: { key: string; max_age_seconds: number }[];
    gap_alarm: { enabled: boolean; delay_seconds: number; initial_grace_seconds: number; severity: string };
    review_due_at: string;
    qualification_evidence: string;
  };
};
export type AuthConfig = {
  mode: string;
  development: boolean;
  training_data: boolean;
  version: string;
  login_url: string;
};
export class APIError extends Error {
  constructor(
    message: string,
    public status: number,
  ) {
    super(message);
  }
}

export async function request<T>(
  path: string,
  options: {
    method?: string;
    body?: unknown;
    csrf?: string;
    version?: number;
    idempotencyKey?: string;
    signal?: AbortSignal;
  } = {},
): Promise<T> {
  const response = await fetch(path, {
    signal: options.signal,
    method: options.method || "GET",
    credentials: "same-origin",
    headers: {
      ...(options.body !== undefined
        ? { "Content-Type": "application/json" }
        : {}),
      ...(options.csrf ? { "X-CSRF-Token": options.csrf } : {}),
      ...(options.method === "POST"
        ? { "Idempotency-Key": options.idempotencyKey || crypto.randomUUID() }
        : {}),
      ...(options.version ? { "If-Match": String(options.version) } : {}),
    },
    body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
  });
  const result = await response.json();
  if (!response.ok)
    throw new APIError(
      result.message || "The request could not be completed.",
      response.status,
    );
  return result as T;
}
export const value = (entity: Entity, key: string): string =>
  String(entity[key] ?? "");
export function dateLabel(input?: string, full = false): string {
  if (!input) return "Not observed";
  const date = new Date(input);
  return Number.isNaN(date.getTime())
    ? "Unknown"
    : date.toLocaleString(
        undefined,
        full
          ? { dateStyle: "medium", timeStyle: "short" }
          : { hour: "2-digit", minute: "2-digit", hour12: false },
      );
}
export function age(input?: string, now = Date.now()): string {
  if (!input) return "—";
  const observed = new Date(input).getTime();
  if (!Number.isFinite(observed)) return "Invalid clock";
  if (observed > now) return "Future clock";
  const minutes = Math.floor((now - observed) / 60000);
  return minutes < 1
    ? "Just now"
    : minutes < 60
      ? `${minutes}m`
      : minutes < 1440
        ? `${Math.floor(minutes / 60)}h ${minutes % 60}m`
        : `${Math.floor(minutes / 1440)}d`;
}
