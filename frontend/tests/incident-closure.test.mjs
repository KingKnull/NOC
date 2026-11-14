import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
const { validClosureReport, ClosureMetrics, createElement, renderToStaticMarkup } = await loadUI("export {validClosureReport, ClosureMetrics} from './src/IncidentClosureSummary';");
const scope = {workspace:"test",site:"Tripoli",from:"2026-11-15T08:00:00.000Z",to:"2026-11-15T09:00:00.000Z"};
function report() { return { report_id:"report",workspace_id:"test",kind:"incidents",site:"Tripoli",from:scope.from.replace('.000Z','Z'),to:scope.to.replace('.000Z','Z'),as_of:"2026-11-15T12:00:00Z",measurement_note:"Recorded coordination time",formula_version:"incident-opening-to-current-closure-v1",truncated:false,row_limit_per_collection:2000,
 summary:{cohort_incidents:2,scanned_records:4,missing_or_invalid_opening:1,outside_interval:1,closure:{samples:1,not_currently_closed:1,missing_closure:0,invalid_closure:0,invalid_reopening:0,total_nanoseconds:"1000000001",mean_recorded_seconds:{numerator:"1000000001",denominator:"1000000000"}}},items:[{id:"a",state:"closed",closure_measurement_status:"sample",recorded_closure_nanoseconds:"1000000001",recorded_closure_seconds:"1.000000001"},{id:"b",state:"investigating",closure_measurement_status:"not_currently_closed",recorded_closure_nanoseconds:null,recorded_closure_seconds:null}]}; }
test("closure evidence binds scope and rejects partial or inconsistent summaries",()=>{
 assert.equal(validClosureReport(report(),scope),true);
 for(const field of ["workspace","site","from","to"]) assert.equal(validClosureReport(report(),{...scope,[field]:"foreign"}),false);
 for(const mutate of [r=>r.truncated=true,r=>r.summary.closure.samples=0,r=>r.summary.closure.invalid_closure=1,r=>r.items.pop(),r=>r.summary.closure.mean_recorded_seconds.denominator="2",r=>r.summary.closure.total_nanoseconds="0",r=>r.items[0].recorded_closure_seconds="0",r=>r.items[1].recorded_closure_nanoseconds="9",r=>r.summary.closure.mean_recorded_seconds.numerator="9".repeat(100000),r=>r.items[0].state="investigating"]){const r=report();mutate(r);assert.equal(validClosureReport(r,scope),false)}
});
test("zero-duration samples remain distinct from no valid closure samples",()=>{
 const r=report();r.summary.closure.total_nanoseconds="0";r.summary.closure.mean_recorded_seconds={numerator:"0",denominator:"1"};r.items[0].recorded_closure_seconds="0";r.items[0].recorded_closure_nanoseconds="0";
 assert.equal(validClosureReport(r,scope),true);assert.match(renderToStaticMarkup(createElement(ClosureMetrics,{report:r})),/>0 s</);
 r.summary.closure.samples=0;r.summary.closure.not_currently_closed=2;r.summary.closure.mean_recorded_seconds=null;r.items[0]={...r.items[1],id:"a"};
 assert.equal(validClosureReport(r,scope),true);const markup=renderToStaticMarkup(createElement(ClosureMetrics,{report:r}));assert.match(markup,/No valid samples/);assert.match(markup,/0 valid samples \/ 2 cohort incidents/);
});
test("empty cohorts keep opening exclusions and exact long fractions visible",()=>{
 const r=report();r.summary.closure.samples=0;r.summary.closure.not_currently_closed=0;r.summary.closure.total_nanoseconds="0";r.summary.closure.mean_recorded_seconds=null;r.summary.cohort_incidents=0;r.summary.scanned_records=2;r.items=[];
 assert.equal(validClosureReport(r,scope),true);const markup=renderToStaticMarkup(createElement(ClosureMetrics,{report:r}));assert.match(markup,/No incidents with valid openings/);assert.match(markup,/1 missing or invalid opening clocks/);
 assert.match(renderToStaticMarkup(createElement(ClosureMetrics,{report:report()})),/1000000001 \/ 1000000000 s/);
});
