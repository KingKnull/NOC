import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";

const {observedLogFields,pageFieldStats,logHistogramBins,explorerAnalyticsMatches,validOperatorFilter,operatorFilterParameters,infrastructureValue}=await loadUI("export { observedLogFields,pageFieldStats,logHistogramBins,explorerAnalyticsMatches } from './src/LogExplorerTools'; export {validOperatorFilter,operatorFilterParameters} from './src/OperatorQueueTools';export {infrastructureValue} from './src/InfrastructureMetrics';");
test("field browser preserves dotted structured keys and counts only the returned page",()=>{
 const rows=[{message:"one",structured_fields:{"host.id":"a",count:0}},{message:"two",structured_fields:{"host.id":"a"}},{message:"three",structured_fields:{"host.id":"b"}}];
 assert.ok(observedLogFields(rows).includes("structured.host.id"));assert.deepEqual(pageFieldStats(rows,"structured.host.id"),{present:3,values:[["a",2],["b",1]]});assert.equal(pageFieldStats(rows,"structured.count").present,1);
 const prefix="x".repeat(600);assert.equal(pageFieldStats([{structured_fields:{v:prefix+"a"}},{structured_fields:{v:prefix+"b"}}],"structured.v").values.length,2);
});
test("histogram fills zero intervals and clips partial boundary buckets",()=>{
 const bins=logHistogramBins([{timestamp:"2026-11-14T10:01:00Z",count:7}],"2026-11-14T10:00:30Z","2026-11-14T10:03:15Z",60);
 assert.deepEqual(bins.map((b)=>b.count),[0,7,0,0]);assert.equal(new Date(bins[0].start).toISOString(),"2026-11-14T10:00:30.000Z");assert.equal(new Date(bins.at(-1).end).toISOString(),"2026-11-14T10:03:15.000Z");
});
test("query histogram cannot accept another query, interval, snapshot or incomplete count",()=>{
 const q={q:"severity:error",from:"2026-11-14T10:00:00Z",to:"2026-11-14T10:15:00Z",as_of:"2026-11-14T10:15:01Z",case_sensitive:false,bucket_seconds:60};
 const params=new URLSearchParams({...q,case_sensitive:"false"});assert.equal(explorerAnalyticsMatches({query:q,complete:true,as_of:q.as_of,total_events:0,timeline:[]},params),true);
 for(const field of ["q","from","to","as_of","case_sensitive"]){const changed=new URLSearchParams(params);changed.set(field,field==="case_sensitive"?"true":"foreign");assert.equal(explorerAnalyticsMatches({query:q,complete:true,as_of:q.as_of,total_events:0,timeline:[]},changed),false)}
 assert.equal(explorerAnalyticsMatches({query:q,complete:false,as_of:q.as_of,total_events:0,timeline:[]},params),false);
});
test("compound queue filters preserve URL/saved choices and reject malformed identities",()=>{
 assert.equal(validOperatorFilter("incidents","incident|monitoring|P2|me"),true);assert.deepEqual(operatorFilterParameters("incident|monitoring|P2|me"),{status:"monitoring",priority:"P2",owner_id:"me"});
 assert.equal(validOperatorFilter("alerts","alert||logs"),true);assert.deepEqual(operatorFilterParameters("alert||logs"),{group:"logs"});
 for(const filter of ["incident|firing|P2|me","incident|open|P0|me","incident|open|P2|foreign","alert|DROP|logs"]){assert.equal(validOperatorFilter("incidents",filter)||validOperatorFilter("alerts",filter),false)}
});
test("metric tiles select explicit total CPU, preserve zero, and reject ambiguity or invalid units",()=>{
 const row=(cpu,value)=>({metric:{cpu},values:[[1763200800,String(value)]]});const reading={series:{data:{result:[row("cpu0",10),row("cpu-total",100)]}},unit:"percent",unit_status:"template_field_contract",as_of:new Date(1763200800000).toISOString(),sample_freshness:{status:"current",freshness_budget_seconds:120}};
 assert.equal(infrastructureValue(reading,"cpu").value,0);assert.equal(infrastructureValue({...reading,series:{data:{result:[row("cpu0",10)]}}},"cpu").value,undefined);
 assert.equal(infrastructureValue({...reading,series:{data:{result:[row("cpu-total",10),row("cpu-total",20)]}}},"cpu").state,"Ambiguous series");
 assert.equal(infrastructureValue({...reading,unit:"bytes"},"cpu").value,undefined);assert.equal(infrastructureValue({...reading,sample_freshness:{...reading.sample_freshness,status:"stale"}},"cpu").state,"Stale / unverified source");
});

test("root disk tile requires one explicit root mount and never infers it from device or utilization", () => {
  const disk = (labels, percent) => ({ metric: labels, values: [[1763200800, String(percent)]] });
  const read = (...rows) => infrastructureValue({ series: { data: { result: rows } }, unit: "percent", unit_status: "template_field_contract", as_of: new Date(1763200800000).toISOString(), sample_freshness: { status: "current", freshness_budget_seconds: 120 } }, "disk");
  const unknown = disk({ device: "/dev/root" }, 0);
  for (const row of [unknown, disk({ path: "" }, 42), disk({ path: "/var" }, 99)]) {
    assert.equal(read(row).value, undefined);
    assert.equal(read(row).state, "Root mount not reported");
  }
  const root = disk({ path: "/", device: "vda1" }, 0);
  assert.equal(read(unknown, root, disk({ path: "/var" }, 99)).value, 0);
  assert.equal(read(root, disk({ path: "/", device: "vdb1" }, 1)).state, "Ambiguous series");
  assert.equal(read().state, "Missing readings");
});

test("a current collector does not make an old root evaluation current", () => {
  const asOf = "2026-11-20T12:00:00.000Z", end = Date.parse(asOf) / 1000;
  const row = (path, clock) => ({ metric: { path }, values: [[clock, "0"]] });
  const read = clock => infrastructureValue({ as_of: asOf,
    sample_freshness: { status: "current", freshness_budget_seconds: 120 },
    series: { data: { result: [row("/var", end), row("/", clock)] } },
    unit: "percent", unit_status: "template_field_contract" }, "disk");
  const old = read(end - 121);
  assert.equal(old.state, "Stale metric evaluation");
  assert.equal(old.value, undefined);
  assert.equal(old.at, new Date((end - 121) * 1000).toISOString());
  assert.equal(read(end - 120).state, "Measured");
  assert.equal(read(end - 120).value, 0);
  assert.equal(read(end + 1).value, undefined);
});
