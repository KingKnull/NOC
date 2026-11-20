import { useEffect, useState } from "react";
import { dateLabel, request } from "./api";

const incidentStates = ["open", "investigating", "monitoring", "resolved", "closed"];
const groups = ["logs", "metric_condition", "metric_coverage"];
const rulePattern = /^(?:[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})(?::noc:metric(?:-gap)?:[A-Za-z_][A-Za-z0-9_]{0,63})?$/i;
export function validOperatorFilter(view: string, filter: string): boolean {
  const parts = filter.split("|");
  if (view === "incidents" && parts.length === 4 && parts[0] === "incident") return (!parts[1] || incidentStates.includes(parts[1])) && (!parts[2] || ["P1","P2","P3","P4"].includes(parts[2])) && ["","me","unassigned"].includes(parts[3]);
  return view === "alerts" && parts.length === 3 && parts[0] === "alert" && (!parts[1] || rulePattern.test(parts[1])) && (!parts[2] || groups.includes(parts[2]));
}
export function operatorFilterParameters(filter: string): Record<string,string> {
  const parts = filter.split("|");
  if (validOperatorFilter("incidents",filter)) return Object.fromEntries([["status",parts[1]],["priority",parts[2]],["owner_id",parts[3]]].filter(([,value]) => value));
  if (validOperatorFilter("alerts",filter)) return Object.fromEntries([["rule_id",parts[1]],["group",parts[2]]].filter(([,value]) => value));
  return {};
}
type Rule = {id:string;name:string;group:string;site:string;configuration:string;evaluation:string;evaluated_at:string;coverage?:string};
type RuleHealth = {items:Rule[];counts:{total:number;enabled:number;disabled:number;errors:number;unknown_or_stale:number};complete:boolean;as_of:string;measurement_note:string};
export function OperatorQueueTools({view,base,filter,onFilter,refreshKey}:{view:string;base:string;filter:string;onFilter:(filter:string)=>void;refreshKey:string}) {
  const [state,setState] = useState<{key:string;data?:RuleHealth;error?:string}>({key:""});
  const key=`${base}:${refreshKey}`;
  useEffect(() => {
    if (view !== "alerts") return;
    const abort=new AbortController();setState({key});
    request<RuleHealth>(`${base}/alerts/rule-health`,{signal:abort.signal}).then((data) => {
      if (abort.signal.aborted) return;
      if (!Array.isArray(data.items) || !data.counts || Object.values(data.counts).some((n) => !Number.isInteger(n) || n < 0) || typeof data.complete !== "boolean" || !Number.isFinite(Date.parse(data.as_of)) || data.items.some((rule) => !rulePattern.test(rule.id) || !groups.includes(rule.group))) throw new Error("Malformed rule-health evidence.");
      setState({key,data});
    }).catch((e:Error) => {if (!abort.signal.aborted) setState({key,error:e.message});});
    return () => abort.abort();
  },[view,base,key]);
  const health=state.key===key?state.data:undefined, error=state.key===key?state.error:undefined;
  if (view !== "incidents" && view !== "alerts") return null;
  const parts=validOperatorFilter(view,filter)?filter.split("|"):view === "incidents"?["incident","","",""]:["alert","",""];
  function update(index:number,value:string) {const next=[...parts];next[index]=value;onFilter(next.slice(1).some(Boolean)?next.join("|"):"all");}
  return <section id="queue-refinements" tabIndex={-1} className="operator-queue-tools" aria-label={view === "alerts" ? "Alert rule health and filters" : "Incident filters"}>
    {view === "alerts" && <><header><h2>Rule health</h2>{health && <span>{health.complete?"Scoped configuration snapshot":"Lower bounds · scan truncated"} · <bdi className="technical-value" dir="ltr">{dateLabel(health.as_of,true)}</bdi></span>}</header>{health?<><dl className="operator-rule-counts">{[["Visible rules",health.counts.total],["Enabled",health.counts.enabled],["Inactive configuration",health.counts.disabled],["Evaluation errors",health.counts.errors],["Unknown / stale evaluation",health.counts.unknown_or_stale]].map(([label,count]) => <div key={label}><dt>{label}</dt><dd>{count}</dd></div>)}</dl><p className="measurement-copy">{health.measurement_note}</p></>:<p role={error?"alert":"status"} className={error?"error-banner":"measurement-copy"}>{error || "Reading scoped rule health…"}</p>}</>}
    <div className="operator-filter-row">{view === "incidents" ? <><label>Incident status<select aria-label="Incident status" value={parts[1]} onChange={(e)=>update(1,e.target.value)}><option value="">All statuses</option>{incidentStates.map((value)=><option key={value}>{value}</option>)}</select></label><label>Incident priority<select aria-label="Incident priority" value={parts[2]} onChange={(e)=>update(2,e.target.value)}><option value="">All priorities</option>{["P1","P2","P3","P4"].map((value)=><option key={value}>{value}</option>)}</select></label><label>Incident ownership<select aria-label="Incident ownership" value={parts[3]} onChange={(e)=>update(3,e.target.value)}><option value="">All owners</option><option value="me">Assigned to me</option><option value="unassigned">Unassigned</option></select></label></>:<><label>Alert rule<select aria-label="Alert rule" value={parts[1]} onChange={(e)=>update(1,e.target.value)}><option value="">All rules</option>{parts[1] && !health?.items.some((rule)=>rule.id===parts[1]) && <option value={parts[1]}>Selected rule · current health unavailable</option>}{health?.items.map((rule)=><option key={rule.id} value={rule.id}>{rule.name} · {rule.site} · {rule.evaluation}</option>)}</select></label><label>Alert group<select aria-label="Alert group" value={parts[2]} onChange={(e)=>update(2,e.target.value)}><option value="">All groups</option>{groups.map((value)=><option key={value} value={value}>{value.replaceAll("_"," ")}</option>)}</select></label></>}<button type="button" className="button subtle" onClick={()=>onFilter("all")}>Clear filters</button></div>
    {view==="alerts" && health && <details><summary>Evaluation evidence by rule</summary><div className="metric-table-scroll"><table><thead><tr><th>Rule</th><th>Site</th><th>Configuration</th><th>Evaluation</th><th>Clock</th></tr></thead><tbody>{health.items.map((rule)=><tr key={rule.id}><td><button type="button" className="button subtle" onClick={()=>onFilter(`alert|${rule.id}|${rule.group}`)}>{rule.name}</button></td><td>{rule.site}</td><td>{rule.configuration}</td><td>{rule.evaluation}{rule.coverage && ` · coverage ${rule.coverage}`}</td><td><bdi className="technical-value" dir="ltr">{dateLabel(rule.evaluated_at,true)}</bdi></td></tr>)}</tbody></table></div></details>}
  </section>;
}
