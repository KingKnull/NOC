import { expect, type Page } from "@playwright/test";
import { dashboardCapabilitiesFixture, dashboardDataFixture, dashboardDefinitionFixture, dashboardHistoryFixture, dashboardListFixture, dashboardRecordFixture, dashboardTime } from "../../tests/fixtures/dashboards";

export async function setupDashboards(page:Page, options:{role?:string;sites?:string[]|null;records?:any[]}={}) {
  const role=options.role||"admin",sites=options.sites||null;
  const state={records:new Map<string,any[]>([["core",structuredClone(options.records||[dashboardRecordFixture()])],["peer",[dashboardRecordFixture("peer",{id:"peer-dashboard",name:"Fixture peer dashboard"})]]]),writes:[] as Array<{method:string;path:string;body:any;version:string|undefined}>,applies:[] as any[],dataReads:0,historyReads:[] as number[],mode:"normal",failDetail:false,historyPages:false,changedHistory:false,dataOverride:null as any,capabilities:dashboardCapabilitiesFixture(),counter:0};
  const adjust=(row:any)=>({...row,can_edit:!["viewer","auditor"].includes(role),can_apply:row.state==="active",can_transfer_owner:["admin","lead"].includes(role)});
  await page.route("**/api/v1/**",route=>route.fulfill({status:404,json:{message:"Unconfigured fixture path"}}));
  await page.route("**/auth/**",route=>route.abort());
  await page.route("**/api/v1/auth/config",route=>route.fulfill({json:{mode:"local",development:true,training_data:true,version:"fixture",login_url:""}}));
  await page.route("**/api/v1/me",route=>route.fulfill({json:{id:"operator",name:"Fixture operator",username:"fixture-operator",csrf_token:"fixture-csrf",workspaces:["core","peer"].map(id=>({id,name:`Fixture ${id}`,role,sites,state:"active"}))}}));
  await page.route("**/api/v1/workspaces/*/snapshot",route=>route.fulfill({json:{workspace_id:new URL(route.request().url()).pathname.split("/")[4],workspace_state:"active",workspace_version:1,server_time:dashboardTime,counts:{}}}));
  await page.route("**/api/v1/workspaces/*/dashboard-widgets",route=>route.fulfill({json:state.capabilities}));
  await page.route(/\/api\/v1\/workspaces\/[^/]+\/dashboards(?:\/[^/?]+)?(?:\/[^/?]+)?(?:\?.*)?$/,async route=>{
    const request=route.request(),url=new URL(request.url()),segments=url.pathname.split("/"),workspace=segments[4],id=segments[6],action=segments[7],method=request.method(),version=request.headers()["if-match"];
    const records=state.records.get(workspace)||[],row=records.find(row=>row.id===id);
    const fail=(status:number,message:string)=>route.fulfill({status,json:{message}});
    if(method==="GET"&&!id){expect([...url.searchParams.keys()]).toEqual(["state"]);expect(url.searchParams.get("state")).toBe("all");return route.fulfill({json:dashboardListFixture(records.map(adjust))});}
    if(method==="GET"&&id&&!action){if(state.failDetail)return fail(503,"Fixture current read unavailable");return row?route.fulfill({json:adjust(row)}):fail(404,"Fixture definition unavailable");}
    if(!row&&id)return fail(404,"Fixture definition unavailable");
    if(action==="data"&&method==="GET"){state.dataReads++;expect(version).toBe(String(row.version));return route.fulfill({json:state.dataOverride||dashboardDataFixture(adjust(row),17,sites)});}
    if(action==="history"&&method==="GET"){const before=Number(url.searchParams.get("before_version")||201);state.historyReads.push(before);const history=state.historyPages?dashboardHistoryFixture(adjust(row),before):{items:[row],current_version:row.version,next_before_version:0,as_of:dashboardTime};if(state.changedHistory)history.current_version=row.version+1;return route.fulfill({json:history});}
    if(action==="apply"&&method==="POST"){expect(request.headers()["x-csrf-token"]).toBe("fixture-csrf");expect(version).toBe(String(row.version));expect(request.postDataJSON()).toEqual({});state.applies.push({id,version});return route.fulfill({json:{id,workspace_id:workspace,version:row.version,definition:row.definition,as_of:dashboardTime}});}
    if(method==="POST"||method==="PATCH"){
      const body=request.postDataJSON();state.writes.push({method,path:url.pathname,body:structuredClone(body),version});expect(request.headers()["x-csrf-token"]).toBe("fixture-csrf");
      if(state.mode==="conflict")return fail(412,"Fixture revision changed");if(state.mode==="denied")return fail(403,"Fixture write authority revoked");
      if(id)expect(version).toBe(String(row.version));else expect(version).toBeUndefined();
      const lifecycle=action==="retire"||action==="restore";
      expect(Object.keys(body).sort()).toEqual(lifecycle?["reason"]:["definition_json","name","reason","site"]);
      const next=lifecycle?{...row,state:action==="retire"?"retired":"active",version:row.version+1,change_reason:body.reason}:dashboardRecordFixture(workspace,{...(row||{}),id:id||`created-${++state.counter}`,version:row?row.version+1:1,name:body.name,site:body.site,state:"active",owner_id:row?.owner_id||"operator",definition:JSON.parse(body.definition_json),change_reason:body.reason});
      state.records.set(workspace,row?records.map(item=>item.id===id?next:item):[...records,next]);
      if(state.mode==="lost")return route.abort();if(state.mode==="readback")state.failDetail=true;
      return route.fulfill({json:state.mode==="malformed"?{...adjust(next),version:999}:adjust(next)});
    }
    return fail(400,"Unsupported fixture action");
  });
  return state;
}
export {dashboardCapabilitiesFixture,dashboardDataFixture,dashboardDefinitionFixture,dashboardHistoryFixture,dashboardListFixture,dashboardRecordFixture,dashboardTime};
