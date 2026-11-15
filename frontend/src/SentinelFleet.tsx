import { useEffect, useState } from "react";
import { dateLabel } from "./api";
import { type SentinelAgent } from "./sentinelEvidence";

export const fleetStates = [{ id: "current", label: "Recent contact" }, { id: "attention", label: "Attention reported" }, { id: "applying", label: "Configuration pending" }, { id: "offline", label: "No recent contact" }, { id: "unknown", label: "Unknown" }, { id: "revoked", label: "Revoked" }];
function logInputsNeedAttention(agent: SentinelAgent): boolean {
  const logs = agent.reported_logs;
  return logs?.input_status ? Object.values(logs.input_status.inputs).some(input => input.state === "attention") : Object.values(logs?.input_states || {}).some(state => state === "input_unavailable");
}
export function fleetState(agent: SentinelAgent, now: number, windowSeconds = 300): string {
  if (agent.state === "revoked") return "revoked";
  const contact = Date.parse(agent.last_contact_at || "");
  if (!Number.isFinite(contact) || contact > now + 1000) return "unknown";
  if (now - contact > windowSeconds * 1000) return "offline";
  if ([agent.reported_queue, agent.reported_records_queue, agent.reported_logs?.queue].some(q => q && q.state !== "ready") || agent.last_sample_state === "quarantined" || agent.last_sample_state === "retry_pending" || ["failed", "expired", "ca_expiry", "capacity"].includes(agent.reported_renewal?.state || "") || logInputsNeedAttention(agent)) return "attention";
  if (!agent.applied_config_revision || agent.applied_config_revision !== agent.desired_config_revision || agent.applied_config_sha256 !== agent.desired_config_sha256) return "applying";
  return "current";
}
export function fleetRows(agents: SentinelAgent[], search: string, state: string, site: string, configuration: string, now: number, seconds: number) {
  const needle = search.toLowerCase().trim();
  return agents.filter(a => (!needle || [a.hostname, a.id, a.site, a.desired_config_sha256, a.desired_config_revision].some(value => value.toLowerCase().includes(needle))) && (!state || fleetState(a,now,seconds) === state) && (!site || a.site === site) && (!configuration || a.desired_config_sha256 === configuration));
}
export function SentinelFleet({ agents, selected, busy, onSelect }: { agents: SentinelAgent[]; selected: string; busy: boolean; onSelect: (id: string) => void }) {
  const [search, setSearch] = useState(""), [status, setStatus] = useState(""), [site, setSite] = useState(""), [config, setConfig] = useState(""), [seconds, setSeconds] = useState(300), [now, setNow] = useState(Date.now()), [sort, setSort] = useState("hostname"), [reverse, setReverse] = useState(false), [page, setPage] = useState(0);
  useEffect(() => { const timer = setInterval(() => setNow(Date.now()),10000); return () => clearInterval(timer); }, []);
  useEffect(() => setPage(0),[search,status,site,config,seconds,sort,reverse]);
  const rows = fleetRows(agents,search,status,site,config,now,seconds).sort((a,b) => { const cmp = sort === "last_contact_at" ? (Date.parse(a.last_contact_at || "") || 0) - (Date.parse(b.last_contact_at || "") || 0) : a.hostname.localeCompare(b.hostname); return reverse ? -cmp : cmp; });
  const currentPage = Math.min(page,Math.max(0,Math.ceil(rows.length/25)-1));
  const configs = [...new Map(agents.map(a => [a.desired_config_sha256,a])).values()];
  return <section className="sentinel-fleet" aria-label="Sentinel fleet"><div className="fleet-command-bar"><label className="fleet-search">Search agents<input type="search" maxLength={256} value={search} onChange={e => setSearch(e.target.value)} placeholder="Search hosts, sites, agent IDs or configuration hashes…" /></label><label>Status<select value={status} onChange={e => setStatus(e.target.value)}><option value="">All statuses</option>{fleetStates.map(s => <option key={s.id} value={s.id}>{s.label}</option>)}</select></label><label>Site<select value={site} onChange={e => setSite(e.target.value)}><option value="">All permitted sites</option>{[...new Set(agents.map(a => a.site))].sort().map(site => <option key={site}>{site}</option>)}</select></label><label>Configuration<select value={config} onChange={e => setConfig(e.target.value)}><option value="">All configurations</option>{configs.map(a => <option key={a.desired_config_sha256} value={a.desired_config_sha256}>Revision {a.desired_config_revision} · {a.desired_config_sha256.slice(0,8)}</option>)}</select></label></div>
    <div className="fleet-summary"><span>Showing {rows.length} of {agents.length} authorized agents</span><div>{fleetStates.map(s => <button type="button" key={s.id} className={`fleet-count fleet-${s.id}`} aria-pressed={status === s.id} onClick={() => setStatus(status === s.id ? "" : s.id)}><i /><span>{s.label}</span><strong>{agents.filter(a => fleetState(a,now,seconds) === s.id).length}</strong></button>)}</div></div>
    <div className="fleet-status-strip" role="img" aria-label="Agent contact status distribution">{fleetStates.map(s => { const count = agents.filter(a => fleetState(a,now,seconds) === s.id).length; return count ? <span key={s.id} className={`fleet-${s.id}`} style={{ width: `${count/Math.max(1,agents.length)*100}%` }} title={`${s.label}: ${count}`} /> : null; })}</div>
    <div className="fleet-table-scroll"><table className="fleet-table"><thead><tr><th>Status</th><th aria-sort={sort === "hostname" ? reverse ? "descending" : "ascending" : "none"}><button type="button" onClick={() => { setSort("hostname"); setReverse(sort === "hostname" ? !reverse : false); }}>Host ↕</button></th><th>Desired / reported configuration</th><th>Agent CPU</th><th>Agent memory</th><th aria-sort={sort === "last_contact_at" ? reverse ? "descending" : "ascending" : "none"}><button type="button" onClick={() => { setSort("last_contact_at"); setReverse(sort === "last_contact_at" ? !reverse : true); }}>Last contact ↕</button></th><th>Version</th><th>Actions</th></tr></thead><tbody>{rows.slice(currentPage*25,currentPage*25+25).map(a => { const state = fleetState(a,now,seconds); return <tr key={a.id} className={selected === a.id ? "is-selected" : ""}><td><span className={`fleet-badge fleet-${state}`}>{fleetStates.find(s => s.id === state)?.label}</span></td><td><button type="button" className="fleet-host" disabled={busy} onClick={() => onSelect(a.id)}>{a.hostname}</button><small>{a.site}</small></td><td><span>Revision {a.desired_config_revision}</span><small>{a.applied_config_revision ? `Reported ${a.applied_config_revision}` : "Application not reported"}</small><code title={a.desired_config_sha256}>{a.desired_config_sha256.slice(0,12)}</code></td><td><span className="fleet-unavailable">Not reported</span></td><td><span className="fleet-unavailable">Not reported</span></td><td><time title={a.last_contact_at || "No contact"}>{dateLabel(a.last_contact_at,true)}</time></td><td><span className="fleet-unavailable">Not reported</span></td><td><button className="button subtle" disabled={busy} onClick={() => onSelect(a.id)} aria-label={`Inspect agent ${a.hostname}`}>Inspect</button></td></tr>; })}</tbody></table></div>
    {!rows.length && <div className="fleet-empty"><strong>{agents.length ? "No agents match these filters." : "No enrolled endpoints in your permitted sites."}</strong><p>{agents.length ? "Clear a status, site or configuration filter to inspect the rest of the fleet." : "Use Enrollment proposals to register an existing inventory asset and obtain independently approved enrollment."}</p>{agents.length > 0 && <button className="button secondary" onClick={() => { setSearch(""); setStatus(""); setSite(""); setConfig(""); }}>Clear fleet filters</button>}</div>}
    <div className="fleet-footnote"><label>Recent contact window<select value={seconds} onChange={e => setSeconds(Number(e.target.value))}><option value={300}>5 minutes</option><option value={900}>15 minutes</option><option value={3600}>1 hour</option></select></label><p>Contact and endpoint reports do not establish host health or monitoring coverage. CPU, RSS and binary version require dedicated agent self-telemetry. All authorized agents remain visible by default.</p></div>
    {rows.length > 25 && <div className="log-pagination"><button className="button subtle" disabled={!currentPage} onClick={() => setPage(currentPage-1)}>Previous agents</button><span>Page {currentPage+1} / {Math.ceil(rows.length/25)}</span><button className="button subtle" disabled={(currentPage+1)*25 >= rows.length} onClick={() => setPage(currentPage+1)}>Next agents</button></div>}
  </section>;
}

export function SentinelFleetActivity({ agents }: { agents: SentinelAgent[] }) {
  const activity = agents.flatMap(a => [
    { at: a.created_at, text: "Agent enrolled", agent: a },
    { at: a.last_contact_at, text: "Latest received contact", agent: a },
    { at: a.last_sample_at, text: `Latest sample: ${a.last_sample_state || "state unknown"}`, agent: a },
    { at: a.certificate_renewed_at, text: "Latest certificate renewal", agent: a },
  ]).filter(row => row.at).sort((a,b) => Date.parse(b.at!) - Date.parse(a.at!)).slice(0,100);
  return <section className="sentinel-fleet-activity"><h4>Recent recorded agent milestones</h4><p>Current records only; this view is not a complete activity or audit history.</p><ol>{activity.map(row => <li key={`${row.agent.id}:${row.text}`}><time>{dateLabel(row.at,true)}</time><strong>{row.agent.hostname}</strong><span>{row.text}</span></li>)}</ol>{!activity.length && <p>No agent activity has been recorded in this scope.</p>}</section>;
}
