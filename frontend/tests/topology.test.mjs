import assert from "node:assert/strict";
import test from "node:test";
import { loadUI } from "./support/load-ui.mjs";
const { parseTopologyGraph, parseTopologyDetail, parseTopologyProfile, parseTopologyProfilePage, parseTopologyBatch, layoutTopology, topologyGeometry, topologyLabelSize, topologyQuery, nextTopologyPosition, previousTopologyPosition, boundTopologyZoom, fitTopologyZoom, readConsoleLocation, recordCollection } = await loadUI("export * from './src/topology'; export { readConsoleLocation, recordCollection } from './src/consoleLocation';");
const id = n => `81000000-0000-4000-8000-${String(n).padStart(12,"0")}`;
const clock = "2026-11-17T12:00:00Z", digest = "a".repeat(64);
const nodes = [{ id: id(1), kind:"asset", asset_id:id(1), site:"Core", label:"Fixture observer" }, { id:"opaque:observation", kind:"unresolved", label:"Fixture reported chassis" }];
const link = { id:id(3), local_node_id:id(1), remote_node_id:"opaque:observation", protocol:"lldp", local_port:{kind:"interface_name",value:"eth0"}, remote_port:{kind:"local",value:"1"}, remote_chassis:{kind:"local",value:"reported"}, relation_state:"unresolved", freshness:"unknown", complete:false, observed_at:clock, received_at:clock, evidence:{batch_id:id(4),item_ordinal:0}, resolution:"unresolved" };
const graph = () => ({ generation_id:"tg1.fixture+opaque/value",revision:4,as_of:clock,expires_at:"2026-11-17T12:10:00Z",nodes:structuredClone(nodes),links:[structuredClone(link)],next_cursor:"tg1.fixture.next",total:1,limitations:["Explicit unit fixture; no installed device qualification."] });
const profile = () => ({ id:id(5),connector_id:id(6),observer_asset_id:id(1),site:"Core",name:"Fixture observer profile",reason:"Fixture review",local_chassis:[{kind:"local",value:"reported"}],protocols:["lldp"],freshness_seconds:300,max_observation_age_seconds:3600,profile_hash:digest,state:"proposed",version:1,requested_by:id(7),created_at:clock });

test("topology preserves unknown age, incomplete observation and opaque generation independently", () => {
  const parsed = parseTopologyGraph(graph());
  assert.equal(parsed.generation_id, "tg1.fixture+opaque/value");
  assert.equal(parsed.links[0].freshness,"unknown"); assert.equal(parsed.links[0].complete,false);
  assert.equal(Object.hasOwn(parsed.links[0],"ttl_seconds"),false); assert.equal(Object.hasOwn(parsed.nodes[1],"asset_id"),false);
  const empty = graph(); Object.assign(empty,{generation_id:"",nodes:[],links:[],total:0,next_cursor:null});
  assert.equal(parseTopologyGraph(empty).total,0);
});
test("a hidden or unresolved endpoint cannot acquire an asset-open identity", () => {
  for (const field of ["asset_id","site"]) { const row=graph();row.nodes[1][field]=field==="site"?"Hidden":id(8);assert.throws(()=>parseTopologyGraph(row),/asset metadata/); }
});
test("graph responses reject dangling endpoints, duplicate entities and missing observation facts", () => {
  const dangling=graph();dangling.links[0].remote_node_id="absent";assert.throws(()=>parseTopologyGraph(dangling),/bindings/);
  const duplicate=graph();duplicate.nodes.push(duplicate.nodes[0]);assert.throws(()=>parseTopologyGraph(duplicate),/bindings/);
  const incomplete=graph();delete incomplete.links[0].complete;assert.throws(()=>parseTopologyGraph(incomplete),/completeness/);
  const oversized=graph();oversized.total=1001;assert.throws(()=>parseTopologyGraph(oversized),/bound/);
});
test("next pages must preserve generation, source revision, clocks and full scoped total", () => {
  const first=parseTopologyGraph(graph());
  for (const [field,value] of [["generation_id","other"],["revision",5],["as_of","2026-11-17T12:00:01Z"],["expires_at","2026-11-17T12:11:00Z"],["total",2]]) {const next=graph();next[field]=value;assert.throws(()=>parseTopologyGraph(next,first),/generation changed/);}
  assert.equal(parseTopologyGraph(graph(),first).revision,4);
});
test("detail responses are bound to the selected link and retained generation", () => {
  const first=parseTopologyGraph(graph()), detail={generation_id:first.generation_id,as_of:first.as_of,link,nodes};
  assert.equal(parseTopologyDetail(detail,first,id(3)).link.id,id(3));
  assert.throws(()=>parseTopologyDetail({...detail,generation_id:"different"},first,id(3)),/selected generation/);
  assert.throws(()=>parseTopologyDetail(detail,first,id(9)),/selected generation/);
});
test("typed identifiers preserve values and the admitted protocol lifetime bounds", () => {
  const row=graph();row.links[0].local_port.value="ifIndex:001";row.links[0].ttl_seconds=604800;row.links[0].age_seconds=0;
  assert.equal(parseTopologyGraph(row).links[0].local_port.value,"ifIndex:001");
  row.links[0].age_seconds=604801;assert.throws(()=>parseTopologyGraph(row),/bound/);
});
test("layout is stable across response ordering and never invents graph identities", () => {
  assert.deepEqual(layoutTopology(nodes),layoutTopology([...nodes].reverse()));
  assert.deepEqual([...layoutTopology(nodes).keys()].sort(),nodes.map(n=>n.id).sort());
  assert.equal(layoutTopology([]).size,0);
});
test("parallel directed reports have distinct nonoverlapping labels in horizontal, vertical and diagonal layouts", () => {
  const estate=[1,2,3].map(n=>({id:id(n),kind:"asset",asset_id:id(n),site:"Core",label:`Fixture${n}`}));
  for (const [local,remote] of [[id(1),id(2)],[id(1),id(3)],[id(2),id(3)]]) {
    const reports=Array.from({length:50},(_,n)=>({...link,id:id(100+n),local_node_id:n%2?remote:local,remote_node_id:n%2?local:remote}));
    const geometry=topologyGeometry(estate,reports), reordered=topologyGeometry([...estate].reverse(),[...reports].reverse());
    assert.deepEqual(geometry,reordered);
    const labels=[...geometry.edges.values()].map(edge=>edge.label);
    for(let i=0;i<labels.length;i++)for(let j=i+1;j<labels.length;j++)assert.ok(Math.abs(labels[i].x-labels[j].x)+1e-8>=topologyLabelSize.width || Math.abs(labels[i].y-labels[j].y)+1e-8>=topologyLabelSize.height,`overlapping ${i}/${j}`);
    for(const label of labels){assert.ok(label.x-topologyLabelSize.width/2>=geometry.bounds.x);assert.ok(label.x+topologyLabelSize.width/2<=geometry.bounds.x+geometry.bounds.width);assert.ok(label.y-topologyLabelSize.height/2>=geometry.bounds.y);assert.ok(label.y+topologyLabelSize.height/2<=geometry.bounds.y+geometry.bounds.height);}
  }
});
test("self reports retain distinct bounded loops and visible spaced labels without changing their endpoint IDs",()=>{
  const reports=Array.from({length:50},(_,n)=>({...link,id:id(100+n),local_node_id:id(1),remote_node_id:id(1)}));
  const geometry=topologyGeometry([nodes[0]],reports);
  assert.equal(geometry.positions.size,1);assert.equal(geometry.edges.size,50);assert.equal(new Set([...geometry.edges.values()].map(edge=>edge.path)).size,50);
  const labels=[...geometry.edges.values()].map(edge=>edge.label).sort((a,b)=>a.y-b.y);
  for(let n=1;n<labels.length;n++)assert.ok(labels[n].y-labels[n-1].y>=topologyLabelSize.height);
  assert.ok(labels[0].y-topologyLabelSize.height/2>=geometry.bounds.y);
});
test("site, relation, freshness and opaque page cursors become real query parameters", () => {
  const params=new URLSearchParams(topologyQuery({site:"Core & transit",relation:"one_sided",freshness:"unknown"},"token+slash/value"));
  assert.equal(params.get("site"),"Core & transit");assert.equal(params.get("relation_state"),"one_sided");assert.equal(params.get("freshness"),"unknown");assert.equal(params.get("cursor"),"token+slash/value");assert.equal(params.get("limit"),"50");
});
test("back paging uses the signed first-page cursor and rejects cursor cycles or unbounded history", () => {
  const first = parseTopologyGraph(graph()), initial = { cursor: "", previous: [] };
  const second = nextTopologyPosition(initial, first);
  assert.deepEqual(second, { cursor: first.next_cursor, previous: [first.generation_id] });
  const back = previousTopologyPosition(second);
  assert.deepEqual(back, { cursor: first.generation_id, previous: [] });
  assert.deepEqual(nextTopologyPosition(back, first), second);
  assert.throws(() => previousTopologyPosition(initial), /no previous/);
  assert.throws(() => nextTopologyPosition(second, first), /does not advance/);
  assert.throws(() => nextTopologyPosition(second, { ...first, next_cursor: first.generation_id }), /does not advance/);
  assert.throws(() => nextTopologyPosition({ cursor: "last", previous: Array(999).fill("older") }, first), /does not advance/);
  assert.throws(() => nextTopologyPosition(initial, { ...first, links: [] }), /does not advance/);
  assert.deepEqual(initial, { cursor: "", previous: [] });
});
test("fit uses both unchanged geometry bounds and viewport dimensions with finite zoom limits", () => {
  assert.equal(fitTopologyZoom({ width: 2000, height: 1000 }, { width: 800, height: 300 }), .3);
  assert.equal(fitTopologyZoom({ width: 200, height: 100 }, { width: 800, height: 300 }), 1);
  assert.equal(boundTopologyZoom(.0001), .02); assert.equal(boundTopologyZoom(100), 4);
  assert.throws(() => boundTopologyZoom(Infinity), /finite/);
  assert.throws(() => fitTopologyZoom({ width: 0, height: 100 }, { width: 800, height: 300 }), /positive finite/);
});
test("profile response validation preserves reviewed authority without treating a proposal as approval",()=>{
  assert.equal(parseTopologyProfile(profile()).state,"proposed");
  const row=profile();row.profile_hash="invalid";assert.throws(()=>parseTopologyProfile(row),/digest/);
});
test("profile pages retain real totals and bound next cursors to their final returned record",()=>{
  const first={items:[profile()],total:2,next_cursor:id(5)};
  assert.equal(parseTopologyProfilePage(first).next_cursor,id(5));
  assert.throws(()=>parseTopologyProfilePage({...first,next_cursor:id(9)}),/bindings/);
  assert.throws(()=>parseTopologyProfilePage({...first,total:0}),/bindings/);
  assert.throws(()=>parseTopologyProfilePage({...first,items:[]}),/bindings/);
});
test("batch originals and receipts must bind the same identity, profile and accepted item count", () => {
  const row={id:id(4),connector_id:id(6),observer_asset_id:id(1),site:"Core",observed_at:clock,received_at:clock,complete:false,item_count:1,profile_hash:digest,payload_hash:digest,receipt:{batch_id:id(4),received_at:clock,accepted_count:1,profile_hash:digest,payload_hash:digest},original:{schema_version:1,batch_id:id(4),profile_hash:digest,observed_at:clock,complete:false,observations:[{source_row_id:"fixture",protocol:"lldp",local_chassis:{kind:"local",value:"observer"},local_port:{kind:"interface_name",value:"eth0"},remote_chassis:{kind:"local",value:"reported"},remote_port:{kind:"local",value:"1"}}]}};
  assert.equal(parseTopologyBatch(row,id(4)).receipt.accepted_count,1);
  assert.throws(()=>parseTopologyBatch({...row,receipt:{...row.receipt,accepted_count:2}},id(4)),/receipt/);
  assert.throws(()=>parseTopologyBatch({...row,original:{...row.original,observations:[]}},id(4)),/original/);
  assert.throws(()=>parseTopologyBatch(row,id(8)),/receipt/);
});
test("topology route restores no entity record, collection page or sort state", () => {
  const member={id:id(10),role:"viewer",name:"Fixture",sites:null,state:"active"};
  const location=readConsoleLocation(`?workspace=${member.id}&view=topology&record=${id(3)}&cursor=${id(8)}&sort=age`,[member]);
  assert.equal(location.view,"topology");assert.equal(location.record,"");assert.equal(location.cursor,"");assert.equal(recordCollection(location.view),null);
});
