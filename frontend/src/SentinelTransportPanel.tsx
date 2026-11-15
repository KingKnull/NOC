import { useEffect, useRef, useState } from "react";
import { dateLabel, request } from "./api";
import { sentinelAgentCurrent, type SentinelAgent } from "./sentinelEvidence";

// Extend the fleet drawer's factual layout: current policy first, then review.
// Retain existing text/surface/accent hierarchy; no decorative motion or assets.
type Props = { base: string; agent: SentinelAgent; actorId: string; csrf: string; canEngineer: boolean; canApprove: boolean; disabled: boolean; onRefresh: () => void };
export function SentinelTransportPanel(props: Props) {
  return <TransportContent key={`${props.base}:${props.agent.id}:${props.actorId}:${props.canEngineer}:${props.canApprove}:${props.agent.transport_revision}:${props.agent.transport_proposal?.id}:${props.agent.transport_proposal?.state}`} {...props} />;
}
function TransportContent({ base, agent, actorId, csrf, canEngineer, canApprove, disabled, onRefresh }: Props) {
  const [mode, setMode] = useState<"mtls" | "token">(agent.transport_authentication === "token" ? "mtls" : "token");
  const [fingerprint, setFingerprint] = useState("");
  const [reason, setReason] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [uncertain, setUncertain] = useState(false);
  const lock = useRef(false), mounted = useRef(true);
  useEffect(() => { mounted.current = true; return () => { mounted.current = false; }; }, []);
  const proposal = agent.transport_proposal;
  const stopped = disabled || busy || uncertain || agent.state !== "active";
  const canReview = canApprove && proposal?.state === "proposed" && proposal.proposed_by !== actorId && Date.parse(proposal.expires_at) > Date.now();
  async function submit(approve: boolean) {
    if (lock.current || stopped || (approve ? !canReview : !canEngineer)) return;
    lock.current = true; setBusy(true); setError(""); setNotice("");
    try {
      const path = `${base}/sentinel/agents/${agent.id}/transport${approve ? `/${proposal!.id}/approve` : ""}`;
      const body = approve ? {} : { authentication: mode, token_sha256: mode === "token" ? fingerprint.trim() : "", expected_revision: agent.transport_revision || 0, reason: reason.trim() };
      const value = await request<unknown>(path, { method: "POST", csrf, body });
      if (!mounted.current) return;
      if (!sentinelAgentCurrent(value, agent.workspace_id) || value.id !== agent.id || !value.transport_proposal ||
        (approve ? value.transport_proposal.id !== proposal!.id || value.transport_proposal.approved_by !== actorId || value.transport_proposal.state !== "approved" : value.transport_proposal.state !== "proposed" || value.transport_proposal.proposed_by !== actorId || value.transport_proposal.authentication !== mode || value.transport_proposal.token_sha256 !== (mode === "token" ? fingerprint.trim() : ""))) throw new Error("Transport response could not be verified.");
      setNotice(approve ? "Transport policy approved. Reconfigure the endpoint to match; queued records remain retained." : "Transport proposed for independent review.");
      setFingerprint(""); setReason(""); onRefresh();
    } catch (cause) {
      if (mounted.current) { setUncertain(true); setError(`${(cause as Error).message} Refresh agents to reconcile retained state before retrying.`); }
    } finally { lock.current = false; if (mounted.current) setBusy(false); }
  }
  return <section className="sentinel-transport" aria-label="Agent transport authentication">
    <div className="sentinel-heading"><h4>Transport authentication</h4><strong>{agent.transport_authentication === "token" ? "HTTPS · per-agent token" : "HTTPS · mTLS"}</strong></div>
    <p>Policy revision {agent.transport_revision || 0}. This is the accepted server policy; endpoint connectivity is reported separately.</p>
    {agent.transport_token_fingerprint && <p>Current token fingerprint <code>{agent.transport_token_fingerprint}</code></p>}
    {proposal && <article className="sentinel-config"><strong>{proposal.authentication === "token" ? "HTTPS token" : "mTLS"} · {proposal.state}</strong>
      {proposal.token_sha256 && <code>{proposal.token_sha256}</code>}<p>{proposal.reason}</p>
      <p>{proposal.state === "approved" ? `Approved ${dateLabel(proposal.approved_at, true)}` : `Review expires ${dateLabel(proposal.expires_at, true)}`}</p>
      {canReview && <button className="button primary" disabled={stopped} onClick={() => void submit(true)}>Approve transport policy</button>}
    </article>}
    {canEngineer && <details><summary>Change transport or rotate token</summary><form className="sentinel-form" onSubmit={e => { e.preventDefault(); void submit(false); }}>
      <label>Authentication<select value={mode} disabled={stopped} onChange={e => setMode(e.target.value as "mtls" | "token")}><option value="token">HTTPS with per-agent token</option><option value="mtls">HTTPS with mTLS</option></select></label>
      {mode === "token" && <><p>Generate a private token on the endpoint using <code>aether-sentinel generate-transport-token --transport-token-file /private/path/token</code>. Enter only its SHA-256 fingerprint here.</p>
        <label>Token SHA-256 fingerprint<input autoComplete="off" spellCheck={false} required pattern="[a-f0-9]{64}" minLength={64} maxLength={64} value={fingerprint} disabled={stopped} onChange={e => setFingerprint(e.target.value)} /></label></>}
      <label>Change reason<input required maxLength={4000} value={reason} disabled={stopped} onChange={e => setReason(e.target.value)} /></label>
      <p>A different reviewer must approve. Configure the endpoint with the approved mode; rotation requires a new token file. The enrolled identity and protected queues stay in place.</p>
      <button className="button secondary" disabled={stopped || !reason.trim() || mode === "mtls" && (agent.transport_authentication || "mtls") === "mtls" || mode === "token" && !/^[a-f0-9]{64}$/.test(fingerprint.trim())}>Propose transport policy</button>
    </form></details>}
    {error && <p className="inline-error" role="alert">{error}</p>}{notice && <p role="status">{notice}</p>}
  </section>;
}
