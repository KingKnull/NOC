import { useEffect, useState, type FormEvent } from "react";
import { dateLabel, request, value, type Entity } from "./api";

type Action = (
  entity: Entity,
  action: string,
  body?: unknown,
) => Promise<boolean>;
export function InventoryReviewPanel({
  candidate,
  canEngineer,
  busy,
  onAction,
}: {
  candidate: Entity;
  canEngineer: boolean;
  busy: boolean;
  onAction: Action;
}) {
  const [name, setName] = useState(value(candidate, "source_name"));
  const [ip, setIP] = useState(value(candidate, "source_ip"));
  const [type, setType] = useState(value(candidate, "source_type"));
  const [owner, setOwner] = useState("");
  const [service, setService] = useState("");
  const [reason, setReason] = useState("");
  const drift = (candidate.drift_fields as string[] | undefined) || [];
  async function submit(e: FormEvent) {
    e.preventDefault();
    await onAction(candidate, "import-inventory", {
      name,
      ip,
      type,
      owner,
      service,
      reason,
    });
  }
  return (
    <section className="coverage-panel" aria-label="Discovered device review">
      <h3>Source evidence</h3>
      <dl className="detail-facts">
        <div>
          <dt>Source identity</dt>
          <dd>
            <code>{candidate.source_id}</code>
          </dd>
        </div>
        <div>
          <dt>Source lifecycle</dt>
          <dd>{value(candidate, "source_status")}</dd>
        </div>
        <div>
          <dt>Source name / address</dt>
          <dd>
            {value(candidate, "source_name")} ·{" "}
            <bdi className="technical-value" dir="ltr">{value(candidate, "source_ip") || "No IP evidence"}</bdi>
          </dd>
        </div>
        <div>
          <dt>Source type / vendor / model</dt>
          <dd>
            {["source_type", "source_manufacturer", "source_model"]
              .map((key) => value(candidate, key))
              .filter(Boolean)
              .join(" · ") || "Not provided"}
          </dd>
        </div>
        <div>
          <dt>Snapshot observed</dt>
          <dd><bdi className="technical-value" dir="ltr">{dateLabel(candidate.observed_at, true)}</bdi></dd>
        </div>
        <div>
          <dt>Configured asset</dt>
          <dd>{candidate.asset_id ? <code>{candidate.asset_id}</code> : "Awaiting review"}</dd>
        </div>
      </dl>
      <p className="measurement-copy">
        {drift.length
          ? `Configured fields differ from the source: ${drift.join(", ")}. Review ownership before changing configuration.`
          : "Discovery metadata stays separate from configured ownership, profiles, and device health."}{" "}
        Missing or disabled discovery does not remove an asset.
      </p>
      {candidate.asset_id && (
        <p className="measurement-copy">
          Configured: {value(candidate, "configured_name")} ·{" "}
          <bdi className="technical-value" dir="ltr">{value(candidate, "configured_ip")}</bdi> ·{" "}
          {value(candidate, "configured_type")}
        </p>
      )}
      {canEngineer &&
        candidate.state === "awaiting_review" &&
        value(candidate, "source_status") === "present" && (
          <form className="coverage-form" onSubmit={submit}>
            <h3>Review and import</h3>
            <label>
              Configured name
              <input
                required
                maxLength={256}
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            </label>
            <label>
              Management IP
              <input data-technical dir="ltr" value={ip} onChange={(e) => setIP(e.target.value)} />
            </label>
            <label>
              Device type
              <input
                required
                maxLength={128}
                value={type}
                onChange={(e) => setType(e.target.value)}
              />
            </label>
            <label>
              Accountable owner
              <input
                required
                maxLength={256}
                value={owner}
                onChange={(e) => setOwner(e.target.value)}
              />
            </label>
            <label>
              Service context
              <input
                maxLength={256}
                value={service}
                onChange={(e) => setService(e.target.value)}
              />
            </label>
            <label>
              Review reason
              <textarea
                required
                maxLength={4000}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </label>
            <button className="button primary" disabled={busy}>
              Import reviewed asset
            </button>
            <p className="measurement-copy">
              The asset starts with unknown health. Assign expected checks and
              test detection after import.
            </p>
          </form>
        )}
      {canEngineer && (
        <details>
          <summary>Review disposition</summary>
          <div className="coverage-form">
            <label>
              Reason
              <textarea
                maxLength={4000}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </label>
            <button
              className="button"
              disabled={busy || !reason.trim()}
              onClick={() =>
                onAction(
                  candidate,
                  candidate.state === "ignored"
                    ? "reopen-inventory"
                    : "ignore-inventory",
                  { reason },
                )
              }
            >
              {candidate.state === "ignored"
                ? "Reopen review"
                : "Ignore discovery"}
            </button>
          </div>
        </details>
      )}
    </section>
  );
}
type InventoryStatus = {
  scope_hash: string;
  snapshots: {
    id: string;
    state: string;
    observed_at: string;
    expected_count: number;
  }[];
};
export function ConnectorInventoryPanel({
  connector,
  base,
  canConfigure,
  busy,
  onAction,
}: {
  connector: Entity;
  base: string;
  canConfigure: boolean;
  busy: boolean;
  onAction: Action;
}) {
  const [data, setData] = useState<InventoryStatus | null>(null);
  const [error, setError] = useState("");
  const [revision, setRevision] = useState(0);
  const [scope, setScope] = useState(value(connector, "inventory_scope_hash"));
  const [reason, setReason] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    setError("");
    request<InventoryStatus>(`${base}/connectors/${connector.id}/inventory`, {
      signal: controller.signal,
    })
      .then(setData)
      .catch((e: Error) => {
        if (!controller.signal.aborted) setError(e.message);
      });
    return () => controller.abort();
  }, [base, connector.id, connector.version, revision]);
  return (
    <section className="coverage-panel" aria-label="Source inventory snapshots">
      <div className="coverage-heading">
        <h3>Inventory reconciliation</h3>
        <button className="button" onClick={() => setRevision((r) => r + 1)}>
          Refresh
        </button>
      </div>
      {error && <p role="alert">{error}</p>}
      <p className="measurement-copy">
        Last published source inventory:{" "}
        <bdi className="technical-value" dir="ltr">{dateLabel(value(connector, "inventory_observed_at"), true)}</bdi> ·{" "}
        {value(connector, "inventory_records") || "Unknown"} source records.
        Discovery snapshots remain separate from event and check health.
      </p>
      {data?.snapshots.map((snapshot) => (
        <div className="coverage-check" key={snapshot.id}>
          <code>{snapshot.id}</code>
          <strong>{snapshot.state}</strong>
          <span>
            {snapshot.expected_count} records ·{" "}
            <bdi className="technical-value" dir="ltr">{dateLabel(snapshot.observed_at, true)}</bdi>
          </span>
          {canConfigure && snapshot.state === "collecting" && (
            <button
              className="button"
              disabled={busy || !reason.trim()}
              onClick={() =>
                onAction(connector, "abandon-inventory", {
                  snapshot_id: snapshot.id,
                  reason,
                })
              }
            >
              Abandon incomplete snapshot
            </button>
          )}
        </div>
      ))}
      {canConfigure && connector.state !== "disabled" && (
        <details>
          <summary>Commission inventory scope</summary>
          <form
            className="coverage-form"
            onSubmit={async (e) => {
              e.preventDefault();
              await onAction(connector, "inventory-scope", {
                inventory_scope_hash: scope,
                reason,
              });
            }}
          >
            <label>
              Approved source group hash
              <input
                required
                pattern="[a-f0-9]{64}"
                value={scope}
                onChange={(e) => setScope(e.target.value)}
              />
            </label>
            <p className="measurement-copy">
              Generate this SHA256 from the future inventory producer's approved
              group configuration using --inventory-scope-hash. The connector
              must own an explicit site.
            </p>
            <label>
              Commissioning or abandonment reason
              <textarea
                required
                maxLength={4000}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </label>
            <button className="button primary" disabled={busy}>
              Commission group scope
            </button>
          </form>
        </details>
      )}
    </section>
  );
}
