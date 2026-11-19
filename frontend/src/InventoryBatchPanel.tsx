import { useEffect, useRef, useState, type FormEvent } from "react";
import { request, value, type Entity, generateId } from "./api";
import { createInventoryImportAttempt, parseInventoryImportResult, type InventoryImportAttempt, type InventoryReview } from "./inventoryImportResult";

export function InventoryBatchPanel({
  rows,
  base,
  csrf,
  authorityKey,
  onChanged,
}: {
  rows: Entity[];
  base: string;
  csrf: string;
  authorityKey: string;
  onChanged: () => Promise<unknown>;
}) {
  const [devices, setDevices] = useState<InventoryReview[]>([]);
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [attempt, setAttempt] = useState<InventoryImportAttempt | null>(null);
  const [error, setError] = useState("");
  const [status, setStatus] = useState("");
  const submitting = useRef(false);
  const mounted = useRef(true);
  const currentScope = useRef({ authorityKey, base, csrf });
  currentScope.current = { authorityKey, base, csrf };
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
  const authorityCurrent = () => mounted.current && currentScope.current.authorityKey === authorityKey && currentScope.current.base === base;
  const responseCurrent = () => authorityCurrent() && currentScope.current.csrf === csrf;
  const eligible = rows.filter(
    (row) => row.state === "awaiting_review" &&
      value(row, "source_status") === "present" && !row.asset_id,
  );
  const frozen = busy || attempt !== null;
  function toggle(row: Entity) {
    setDevices((current) => {
      if (current.some((item) => item.candidate_id === row.id))
        return current.filter((item) => item.candidate_id !== row.id);
      if (current.length >= 50) return current;
      return [...current, {
        candidate_id: row.id,
        version: row.version,
        name: value(row, "source_name"),
        ip: value(row, "source_ip"),
        type: value(row, "source_type"),
        owner: "",
        service: "",
        site: value(row, "site"),
      }];
    });
    setStatus("");
  }
  function edit(
    id: string,
    field: "name" | "ip" | "type" | "owner" | "service",
    text: string,
  ) {
    setDevices((current) => current.map((item) =>
      item.candidate_id === id ? { ...item, [field]: text } : item,
    ));
  }
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (submitting.current || !devices.length) return;
    let next = attempt;
    try { next ||= createInventoryImportAttempt(devices, reason, generateId()); }
    catch (cause) { setError((cause as Error).message); return; }
    // React's pending render is not a synchronous duplicate-submission fence.
    submitting.current = true;
    setAttempt(next);
    setBusy(true);
    setError("");
    setStatus("");
    let confirmed = false;
    try {
      const response = await request<unknown>(
        `${base}/inventory_candidates/bulk-import`,
        { method: "POST", body: next.body, csrf, idempotencyKey: next.key },
      );
      if (!responseCurrent()) return;
      const result = parseInventoryImportResult(response, next);
      confirmed = true;
      setStatus(`${result.imported} reviewed devices imported. Assign approved expected checks before commissioning monitoring.`);
      setDevices([]);
      setReason("");
      setAttempt(null);
      // An unsuccessful refresh must not make a committed import look failed.
      try {
        if (!await onChanged() && responseCurrent()) setError("Import succeeded. Refresh the discovery queue to read the current records.");
      } catch {
        if (responseCurrent()) setError("Import succeeded. Refresh the discovery queue to read the current records.");
      }
    } catch (cause) {
      if (responseCurrent()) setError(`${(cause as Error).message} The submitted review is retained; retry uses the same device versions and batch identity.`);
    } finally {
      submitting.current = false;
      if (authorityCurrent()) {
        setBusy(false);
        if (!confirmed && !responseCurrent()) setError("The session context changed while the import was pending. The submitted review is retained; retry uses the same device versions and batch identity.");
      }
    }
  }
  return (
    <details className="inventory-batch" aria-busy={busy}>
      <summary>
        Review a device batch <span>{devices.length} / 50 selected</span>
      </summary>
      <p className="measurement-copy">
        Select devices from this page, review each configured field and owner,
        then import them together. Any changed record prevents the whole batch
        from committing.
      </p>
      {status && <p role="status" className="context-note">{status}</p>}
      {error && <p role="alert" className="form-error">{error}</p>}
      <fieldset disabled={frozen} className="inventory-batch-picker">
        <legend>Present devices awaiting review on this page</legend>
        {!eligible.length && <p>No eligible devices on this page.</p>}
        {eligible.map((row) => {
          const checked = devices.some((item) => item.candidate_id === row.id);
          return (
            <label key={row.id}>
              <input
                type="checkbox" checked={checked}
                disabled={!checked && devices.length >= 50}
                onChange={() => toggle(row)}
              />
              <span>
                <strong>{value(row, "source_name")}</strong>
                <small><bdi className="technical-value" dir="ltr">{row.source_id}</bdi> · {row.site}</small>
              </span>
            </label>
          );
        })}
      </fieldset>
      {devices.length > 0 && (
        <form onSubmit={submit} className="coverage-form">
          <fieldset disabled={frozen} className="inventory-batch-fields">
            <legend>Configured device fields</legend>
            {devices.map((item) => (
              <fieldset key={item.candidate_id} className="inventory-batch-device">
                <legend>{item.name || "Selected device"} · reviewed version {item.version}</legend>
                {([
                  ["name", "Name", 256],
                  ["ip", "Management IP", 45],
                  ["type", "Device type", 128],
                  ["owner", "Accountable owner", 256],
                  ["service", "Service context", 256],
                ] as const).map(([field, label, maxLength]) => (
                  <label key={field}>
                    {label}
                    <input
                      required={field === "name" || field === "type" || field === "owner"}
                      maxLength={maxLength} value={item[field]}
                      onChange={(event) => edit(item.candidate_id, field, event.target.value)}
                    />
                  </label>
                ))}
              </fieldset>
            ))}
            <label>
              Batch review reason
              <textarea
                required maxLength={4000} rows={3} value={reason}
                onChange={(event) => setReason(event.target.value)}
              />
            </label>
          </fieldset>
          <div className="inventory-batch-actions">
            <button className="button primary" disabled={busy}>
              {busy ? "Recording reviewed import…" : attempt
                ? "Retry same batch" : `Import ${devices.length} reviewed devices`}
            </button>
            <button
              type="button" className="button" disabled={busy}
              onClick={() => {
                setDevices([]); setReason(""); setAttempt(null); setStatus("");
                setError(attempt ? "Local review released. A previous import may already have committed; refresh and inspect the discovery records before submitting a new batch." : "");
              }}
            >
              {attempt ? "Release review and inspect records" : "Reset review"}
            </button>
          </div>
        </form>
      )}
    </details>
  );
}
