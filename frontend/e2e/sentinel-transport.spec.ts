import { test, expect } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

test("transport drawer reviews fingerprint, switches policy and stays within mobile viewport", async ({page})=>{
  const ws="00000000-0000-0000-0000-000000000001",actor="00000000-0000-0000-0000-000000000010",proposer="00000000-0000-0000-0000-000000000020",id="00000000-0000-0000-0000-000000000030",proposalID="00000000-0000-0000-0000-000000000040";
  const now=new Date().toISOString(),future=new Date(Date.now()+86400000).toISOString(),digest="d".repeat(64);
  let agent={id,workspace_id:ws,site:"Fixture site",asset_id:proposer,source_id:actor,hostname:"transport-fixture-host",state:"active",certificate_sha256:"a".repeat(64),certificate_expires_at:future,desired_config_revision:"1",desired_config_sha256:"b".repeat(64),created_at:now,transport_authentication:"mtls",transport_revision:0,transport_token_fingerprint:"",transport_proposal:{id:proposalID,authentication:"token",token_sha256:digest,expected_revision:0,reason:"Fixture token review",state:"proposed",proposed_by:proposer,created_at:now,expires_at:future,approved_by:undefined as string|undefined,approved_at:undefined as string|undefined}};
  await page.route("**/api/v1/auth/config",r=>r.fulfill({json:{mode:"local",development:true,training_data:false}}));
  await page.route("**/api/v1/me",r=>r.fulfill({json:{id:actor,username:"fixture",name:"Fixture reviewer",csrf_token:"fixture",workspaces:[{id:ws,name:"Fixture workspace",role:"lead",sites:null,state:"active"}]}}));
  await page.route("**/api/v1/workspaces/**",r=>{
    const path=new URL(r.request().url()).pathname;
    if(path.endsWith("/snapshot")){const names=["assets","services","alerts","incidents","problems","maintenance","runbooks","handovers","connectors","notifications","policies","oncall_schedules","notification_routes","asset_service_links","monitoring_templates","inventory_candidates"];return r.fulfill({json:{workspace_id:ws,workspace_name:"Fixture workspace",workspace_state:"active",workspace_version:1,cursor:"1",server_time:now,training_data:false,counts:Object.fromEntries(names.map(n=>[n,0])),...Object.fromEntries(names.map(n=>[n,[]]))}});}
    if(path.endsWith("/stream"))return r.fulfill({contentType:"text/event-stream",body:"event: ready\ndata: {}\n\n"});
    if(path.endsWith(`/transport/${proposalID}/approve`)){
      expect(r.request().method()).toBe("POST");expect(r.request().headers()["x-csrf-token"]).toBe("fixture");expect(r.request().postDataJSON()).toEqual({});
      agent={...agent,transport_authentication:"token",transport_revision:1,transport_token_fingerprint:digest,transport_proposal:{...agent.transport_proposal,state:"approved",approved_by:actor,approved_at:now}};
      return r.fulfill({json:agent});
    }
    if(path.endsWith("/sentinel"))return r.fulfill({json:{enabled:true,agents:[agent],enrollments:[],configurations:[]}});
    if(path.endsWith(`/sentinel/agents/${id}`))return r.fulfill({json:{agent,configurations:[]}});
    return r.fulfill({json:{items:[],next_cursor:""}});
  });
  await page.goto(`/?workspace=${ws}&view=connectors`);
  await page.getByRole("button",{name:"Inspect agent transport-fixture-host"}).click();
  const panel=page.getByRole("region",{name:"Agent transport authentication",exact:true});
  await expect(panel.getByText("HTTPS · mTLS",{exact:true})).toBeVisible();
  await expect(panel.getByText(digest,{exact:true})).toBeVisible();
  await panel.getByRole("button",{name:"Approve transport policy"}).click();
  await expect(panel.getByText("HTTPS · per-agent token",{exact:true})).toBeVisible();
  await expect(panel.getByRole("button",{name:"Approve transport policy"})).toHaveCount(0);
  await panel.getByText("Change transport or rotate token").click();
  await expect(panel.getByRole("combobox",{name:"Authentication",exact:true})).toHaveValue("mtls");
  await page.setViewportSize({width:390,height:844});
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth)).toBe(true);
  const axe=await new AxeBuilder({page}).include(".sentinel-transport").analyze();
  expect(axe.violations.filter(v=>["critical","serious"].includes(v.impact||""))).toEqual([]);
});
