import { useEffect, useRef, useState, type FormEvent } from "react";
import { copyText, request, type Collection, type Entity, type Snapshot } from "./api";
import { Modal } from "./ConsoleDialogs";
import { Icon } from "./icons";
import { IncidentTemplatePicker } from "./IncidentTemplates";
import { MaintenanceAssetPicker } from "./MaintenanceAssetPicker";
import { WeeklyDutyEditor } from "./OncallCalendarPanel";

export type CreateDialogState = { kind: Collection; values?: Record<string, string> };

const createLabels: Partial<Record<Collection, string>> = {
  assets: "Add asset",
  services: "Add service",
  incidents: "Create incident",
  problems: "Open problem investigation",
  maintenance: "Plan maintenance",
  handovers: "Prepare handover",
  runbooks: "Add runbook",
  connectors: "Add integration",
  oncall_schedules: "Plan on-call shift",
  notification_routes: "Request paging route",
  policies: "Draft classification policy",
};

export function CreateDialog({
  dialog,
  data,
  allowedSites,
  csrf,
  busy,
  onClose,
  onSubmit,
}: {
  dialog: CreateDialogState;
  data: Snapshot;
  allowedSites: string[];
  csrf: string;
  busy: boolean;
  onClose: () => void;
  onSubmit: (body: Record<string, string>) => Promise<Entity>;
}) {
  const [maintenanceAsset, setMaintenanceAsset] = useState("");
  const [error, setError] = useState("");
  const [template,setTemplate] = useState<Entity | null>(null);
  const formRef = useRef<HTMLFormElement>(null);
  const [credential, setCredential] = useState("");
  const [copiedCredential, setCopiedCredential] = useState(false);
  const [weeklyDuty, setWeeklyDuty] = useState(Boolean(dialog.values?.recurrence_json));
  const [calendarReady, setCalendarReady] = useState(false);
  const coordination = [
    "oncall_schedules",
    "notification_routes",
    "policies",
    "problems",
  ].includes(dialog.kind);
  const [dutySite, setDutySite] = useState(
    dialog.values?.site || allowedSites[0] || "",
  );
  const [members, setMembers] = useState<{ id: string; name: string; role?: string }[]>([]);
  const [memberLoading, setMemberLoading] = useState(false);
  const [primaryMember, setPrimaryMember] = useState("");
  const [secondaryMember, setSecondaryMember] = useState("");
  useEffect(() => {
    if (dialog.kind !== "oncall_schedules" && dialog.kind !== "problems") return;
    const abort = new AbortController();
    let closed = false;
    setMemberLoading(true);
    setMembers([]);
    setPrimaryMember("");
    setSecondaryMember("");
    const timer = setTimeout(() => {
      void request<{ items: { id: string; name: string; role?: string }[] }>(
        `/api/v1/workspaces/${data.workspace_id}/${dialog.kind === "problems" ? "catalog-members" : "oncall-members"}?site=${encodeURIComponent(dutySite)}`,
        { signal: abort.signal },
      )
        .then((result) => {
          if (!closed) {
            setMembers(result.items);
            const primary = dialog.values?.primary_id || "";
            const secondary = dialog.values?.secondary_id || "";
            setPrimaryMember(result.items.some((member) => member.id === primary) ? primary : "");
            setSecondaryMember(primary !== secondary && result.items.some((member) => member.id === secondary) ? secondary : "");
          }
        })
        .catch((error) => {
          if (!closed && error.name !== "AbortError") setError(error.message);
        })
        .finally(() => {
          if (!closed) setMemberLoading(false);
        });
    }, 180);
    return () => {
      closed = true;
      clearTimeout(timer);
      abort.abort();
    };
  }, [data.workspace_id, dialog.kind, dutySite, dialog.values?.primary_id, dialog.values?.secondary_id]);
  const recipes: Record<string, string[]> = {
    assets: [
      "name",
      "source_id",
      "connector_id",
      "ip",
      "type",
      "site",
      "owner",
      "service",
    ],
    services: ["name", "owner", "criticality", "description", "site"],
    incidents: ["summary", "priority", "description", "site"],
    problems: ["summary", "site", "owner_id", "impact", "risk", "action_plan", "due_at"],
    maintenance: ["name", "asset_id", "starts_at", "ends_at", "reason"],
    handovers: ["name", "summary", "incoming", "site"],
    runbooks: ["name", "summary", "content", "risk", "site"],
    connectors: ["name", "kind", "site"],
    oncall_schedules: [
      "name",
      "site",
      "primary_id",
      "secondary_id",
      "starts_at",
      "ends_at",
      "reason",
    ],
    notification_routes: [
      "name",
      "site",
      "primary_route",
      "fallback_route",
      "ack_timeout_seconds",
      "starts_at",
      "ends_at",
      "reason",
    ],
    policies: [
      "name",
      "connector_id",
      "site",
      "condition_key",
      "severity",
      "starts_at",
      "ends_at",
      "reason",
    ],
  };
  const labels: Record<string, string> = {
    owner_id: "Accountable investigation engineer",
    impact: "Observed service impact",
    action_plan: "Investigation and corrective plan",
    due_at: "Target due (local time)",
    condition_key: "Exact monitoring condition identity",
    severity: "Classified severity",
    primary_id: "Primary responder",
    secondary_id: "Secondary responder",
    primary_route: "Primary gateway route reference",
    fallback_route: "Fallback gateway route reference",
    ack_timeout_seconds: "Acknowledgement deadline (seconds)",
    source_id: "Upstream asset identity",
    connector_id: "Monitoring source",
    ip: "Management IP address",
    asset_id: "Asset in scope",
    starts_at: "Starts at (local time)",
    ends_at: "Ends at (local time)",
    name: "Name",
    summary: "Summary",
    content: "Runbook content",
    type: "Device type",
    owner: "Accountable owner",
    service: "Service context",
    criticality: "Criticality",
    priority: "Incident priority",
    reason: "Change reason / validation plan",
    incoming: "Incoming operator",
    risk: "Action risk",
    kind: "Integration type",
    site: "Site",
    description: "Description",
  };
  const optional = new Set([
    "ip",
    "service",
    "description",
    "summary",
    "incoming",
  ]);
  if (coordination && allowedSites.length === 0) optional.add("site");
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    if (dialog.kind === "oncall_schedules" && weeklyDuty && !calendarReady) {
      setError("Review a valid calendar preview before saving.");
      return;
    }
    const body = Object.fromEntries(
      new FormData(event.currentTarget).entries(),
    ) as Record<string, string>;
    if (dialog.kind === "maintenance" && (!maintenanceAsset || body.asset_id !== maintenanceAsset)) {
      setError("Select a permitted maintenance target before saving.");
      return;
    }
    if (dialog.values?.alert_id) body.alert_id = dialog.values.alert_id;
    if (dialog.values?.base_policy_id)
      body.base_policy_id = dialog.values.base_policy_id;
    if (dialog.kind === "oncall_schedules" && dialog.values?.replaces_id) {
      body.replaces_id = dialog.values.replaces_id;
      body.replaces_version = dialog.values.replaces_version;
    }
    for (const key of ["starts_at", "ends_at", "due_at", "cutover_at"])
      if (body[key]) body[key] = new Date(body[key]).toISOString();
    try {
      const result = await onSubmit(body);
      if (result.credential_token) setCredential(result.credential_token);
    } catch (error) {
      setError((error as Error).message);
    }
  }
  const sites = [...new Set(data.assets.map((row) => row.site || ""))].filter(
    Boolean,
  );
  return (
    <Modal
      title={
        credential
          ? "Integration credential"
          : dialog.values?.replaces_id ? "Plan on-call replacement" : createLabels[dialog.kind] || "Create record"
      }
      onClose={onClose}
    >
      {credential ? (
        <>
          <p className="form-note">
            This credential is shown once. Store it in your approved local
            secrets system.
          </p>
          <pre className="credential-block">{credential}</pre>
          {error && (
            <div className="form-error" role="alert">
              {error}
            </div>
          )}
          <div className="dialog-actions">
            <button
              type="button"
              className="button primary"
              onClick={() => {
                void copyText(credential).then((ok) => {
                  setCopiedCredential(ok);
                  if (!ok) setError("Clipboard access failed. Select and copy the credential above.");
                });
              }}
            >
              <Icon name={copiedCredential ? "check" : "copy"} />
              {copiedCredential ? "Copied credential" : "Copy credential"}
            </button>
            <button type="button" className="button" onClick={onClose}>
              Done
            </button>
          </div>
        </>
      ) : (
        <form ref={formRef} onSubmit={submit} className="resource-form">
 {dialog.kind === "incidents" && <IncidentTemplatePicker base={`/api/v1/workspaces/${data.workspace_id}`} onPick={(preset)=>{ setTemplate(preset); if (preset && formRef.current) for (const [key,value] of Object.entries({summary:preset.summary,priority:preset.priority,description:preset.content,site:preset.site})) { const input=formRef.current.elements.namedItem(key) as HTMLInputElement | HTMLSelectElement | null;if(input) input.value=String(value || ""); } }} />}
 {template && <><input type="hidden" name="template_id" value={template.id} /><input type="hidden" name="template_version" value={template.version} /><p className="form-note">Using reviewed template v{template.version}. Confirm the summary and priority against this incident; the template site stays fixed.</p></>}
          {dialog.kind === "oncall_schedules" && dialog.values?.replaces_id && <><p className="form-note">The existing duty stays active while this replacement is reviewed. A different approver commits the handoff and explicitly reviews any lost duty periods.</p><label>Scheduled handoff<input type="datetime-local" name="cutover_at" required defaultValue={dialog.values.cutover_at} /></label></>}
          {dialog.kind === "oncall_schedules" && <label>Coverage pattern<select value={weeklyDuty ? "weekly" : "absolute"} onChange={(event) => { setWeeklyDuty(event.target.value === "weekly"); setCalendarReady(false); }}><option value="absolute">One shift</option><option value="weekly">Recurring weekly duty</option></select></label>}
          {dialog.values?.base_policy_id && (
            <p className="form-note">
              This creates a new immutable revision. Keep its source, site, and
              condition unchanged.
            </p>
          )}
          {(recipes[dialog.kind] || []).map((key) => {
            if (dialog.kind === "oncall_schedules" && weeklyDuty && (key === "starts_at" || key === "ends_at")) return null;
            if (dialog.kind === "maintenance" && key === "asset_id") return <MaintenanceAssetPicker key={key}
              base={`/api/v1/workspaces/${data.workspace_id}`} allowedSites={allowedSites} busy={busy}
              selectedId={maintenanceAsset} onSelect={setMaintenanceAsset} />;
            let options: string[] | undefined;
            if (key === "site" && sites.length) options = sites;
            if (key === "priority") options = ["P1", "P2", "P3", "P4"];
            if (key === "severity")
              options = ["critical", "major", "warning", "info"];
            if (key === "type")
              options = [
                "Router",
                "Switch",
                "Firewall",
                "Server",
                "Storage",
                "Wireless",
                "Other",
              ];
            if (key === "risk" && dialog.kind !== "problems")
              options = [
                "Read-only guidance",
                "Reversible action",
                "Service-impacting action",
              ];
            if (key === "kind")
              options = data.training_data ? ["telegraf", "lab"] : ["telegraf"];
            if (key === "criticality")
              options = ["critical", "high", "medium", "low"];
            return (
              <label key={key}>
                {labels[key] || key}
                {key === "site" && coordination ? (
                  <>
                    <input
                      name="site"
                      list="coordination-sites"
                      value={dutySite}
                      readOnly={Boolean(dialog.values?.replaces_id)}
                      onChange={(event) => setDutySite(event.target.value)}
                      required={allowedSites.length > 0}
                      placeholder={
                        allowedSites.length
                          ? "Choose an assigned site"
                          : "Blank covers the entire workspace"
                      }
                      maxLength={256}
                    />
                    <datalist id="coordination-sites">
                      {(allowedSites.length ? allowedSites : sites).map(
                        (site) => (
                          <option key={site} value={site} />
                        ),
                      )}
                    </datalist>
                  </>
                ) : key === "owner_id" ? (<select name={key} required disabled={memberLoading}><option value="">{memberLoading ? "Reading eligible engineers…" : "Select accountable engineer"}</option>{members.filter((member) => ["engineer","lead","admin"].includes(member.role || "")).map((member) => <option key={member.id} value={member.id}>{member.name} · {member.role}</option>)}</select>) : key === "primary_id" || key === "secondary_id" ? (
                  <select
                    name={key}
                    required
                    value={
                      key === "primary_id" ? primaryMember : secondaryMember
                    }
                    onChange={(event) => {
                      if (key === "primary_id")
                        setPrimaryMember(event.target.value);
                      else setSecondaryMember(event.target.value);
                    }}
                    disabled={memberLoading}
                  >
                    <option value="" disabled>
                      {memberLoading
                        ? "Reading eligible responders…"
                        : "Select an enrolled responder"}
                    </option>
                    {members.map((member) => (
                      <option
                        key={member.id}
                        value={member.id}
                        disabled={
                          member.id ===
                          (key === "primary_id"
                            ? secondaryMember
                            : primaryMember)
                        }
                      >
                        {member.name}
                      </option>
                    ))}
                  </select>
                ) : key === "ack_timeout_seconds" ? (
                  <input
                    name={key}
                    type="number"
                    min={30}
                    max={3600}
                    defaultValue={300}
                    required
                  />
                ) : key === "connector_id" ? (
                  <select
                    name={key}
                    required
                    defaultValue={dialog.values?.[key] || ""}
                  >
                    <option value="" disabled>
                      Select source
                    </option>
                    {data.connectors.map(
                      (row) => (
                        <option key={row.id} value={row.id}>
                          {row.name}
                        </option>
                      ),
                    )}
                  </select>
                ) : options ? (
                  <select
                    name={key}
                    defaultValue={dialog.values?.[key] || options[0]}
                    required={!optional.has(key)}
                  >
                    {options.map((option) => (
                      <option key={option}>{option}</option>
                    ))}
                  </select>
                ) : ["description", "reason", "content", "summary", "impact", "action_plan", "risk"].includes(
                    key,
                  ) ? (
                  <textarea
                    name={key}
                    rows={key === "content" ? 7 : 3}
                    defaultValue={dialog.values?.[key]}
                    required={
                      !optional.has(key) ||
                      dialog.kind === "incidents" ||
                      dialog.kind === "handovers" || dialog.kind === "problems"
                    }
                    maxLength={16000}
                  />
                ) : (
                  <input
                    name={key}
                    data-technical={["ip", "source_id", "condition_key", "endpoint", "url"].includes(key) || undefined}
                    type={key.endsWith("_at") ? "datetime-local" : "text"}
                    defaultValue={dialog.values?.[key]}
                    required={!optional.has(key)}
                    maxLength={1024}
                  />
                )}
              </label>
            );
          })}
          {dialog.kind === "oncall_schedules" && weeklyDuty && <WeeklyDutyEditor base={`/api/v1/workspaces/${data.workspace_id}`} csrf={csrf} site={dutySite} onReady={setCalendarReady} initialRuleJSON={dialog.values?.recurrence_json} />}
          {dialog.kind === "oncall_schedules" &&
            !memberLoading &&
            members.length < 2 && (
              <p className="form-note">
                Enroll two eligible responders for this workspace/site before
                creating coverage.
              </p>
            )}
          {error && (
            <div className="form-error" role="alert">
              {error}
            </div>
          )}
          <div className="form-note">
            <Icon name="shield" />
            The record is saved to this workspace and audited.
          </div>
          <footer>
            <button type="button" className="button" onClick={onClose}>
              Cancel
            </button>
            <button
              className="button primary"
              disabled={
                busy ||
                (dialog.kind === "maintenance" && !maintenanceAsset) ||
                (dialog.kind === "problems" && (memberLoading || !members.some((member) => ["engineer", "lead", "admin"].includes(member.role || "")))) ||
                (dialog.kind === "oncall_schedules" &&
                  (memberLoading || members.length < 2 || (weeklyDuty && !calendarReady)))
              }
            >
              {busy ? "Saving…" : "Create record"}
              <Icon name="arrow" />
            </button>
          </footer>
        </form>
      )}
    </Modal>
  );
}
