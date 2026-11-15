import type { AttentionGroup } from './CommandCenter';
import { commandSummaryValid } from './commandSummary';
import type { SharedView } from './api';

export type Widget = { id: string; kind: 'record_count' | 'attention_list'; capability_version: 1; source: string; title: string; width: 1 | 2 };
export type Layout = { refresh_seconds: 30 | 60 | 120; widgets: Widget[] };
export type DashboardDefinition = { schema_version: 2; view: 'dashboards'; search: ''; filter: 'all'; sort: 'priority'; panel_width: 420; density: 'comfortable'; dashboard: Layout };
export type CustomDashboard = Omit<SharedView,'definition'> & { definition: DashboardDefinition };
export type Capabilities = { schema_version: 1; definition_version: 2; max_widgets: 12; max_items: 8; refresh_seconds: number[]; capabilities: {kind: Widget['kind']; version: 1; label: string; sources: string[]; note: string}[] };
export type WidgetData = { id: string; kind: Widget['kind']; capability_version: 1; source: string; status: 'available'; as_of: string; total: number; note: string; items?: AttentionGroup['items']; limit?: number; more_available?: boolean };
export type DashboardData = { id: string; version: number; workspace_id: string; site_scope: string[] | null; as_of: string; widgets: WidgetData[] };
export const countSources = ['assets','services','connectors','alerts','incidents','handovers','runbooks','problems'];
export const attentionSources = ['priority_alerts','unacknowledged','unowned','overdue_acknowledgements','failed_pages','stale_collectors','major_incidents','service_health','recent_changes'];
export function validLayout(value: Layout): boolean {
 if(!value || ![30,60,120].includes(value.refresh_seconds) || !Array.isArray(value.widgets) || value.widgets.length<1 || value.widgets.length>12 || Object.keys(value).length!==2)return false;
 const ids=new Set<string>();
 return value.widgets.every(w=>{
  if(!w || Object.keys(w).length!==6 || !/^[a-z][a-z0-9_-]{0,47}$/.test(w.id) || ids.has(w.id) || w.capability_version!==1 || ![1,2].includes(w.width) || typeof w.title!=='string' || w.title.trim()!==w.title || !w.title || [...w.title].length>80 || /[\x00-\x1f\x7f]/.test(w.title) || !(w.kind==='record_count'?countSources:w.kind==='attention_list'?attentionSources:[]).includes(w.source))return false;
  ids.add(w.id);return true;
 });
}
export function dashboardDefinition(layout: Layout): DashboardDefinition {
 if(!validLayout(layout))throw Error('Choose one to twelve supported widgets with unique identifiers and valid titles.');
 return {schema_version:2,view:'dashboards',search:'',filter:'all',sort:'priority',panel_width:420,density:'comfortable',dashboard:layout};
}
export function validDashboard(row: CustomDashboard, workspace: string): boolean {
 const d=row?.definition;
 return !!row && row.workspace_id===workspace && typeof row.id==='string' && /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(row.id) && Number.isSafeInteger(row.version) && row.version>0 && row.version<=200 && typeof row.site==='string' && typeof row.name==='string' && ['active','retired'].includes(row.state) && typeof row.can_edit==='boolean' && typeof row.can_apply==='boolean' && typeof row.can_transfer_owner==='boolean' && !!d && Object.keys(d).length===8 && d.schema_version===2 && d.view==='dashboards' && d.search==='' && d.filter==='all' && d.sort==='priority' && d.panel_width===420 && d.density==='comfortable' && validLayout(d.dashboard);
}
export function validDashboardData(data: DashboardData,row: CustomDashboard,sites:string[]): boolean {
 if(!data || data.id!==row.id || data.version!==row.version || data.workspace_id!==row.workspace_id || !Number.isFinite(Date.parse(data.as_of)) || !Array.isArray(data.widgets) || data.widgets.length!==row.definition.dashboard.widgets.length || (data.site_scope!==null && !Array.isArray(data.site_scope)))return false;
 const expected=row.site?[row.site]:sites;
 if(JSON.stringify([...(data.site_scope || [])].sort())!==JSON.stringify([...expected].sort()))return false;
 return row.definition.dashboard.widgets.every((widget,i)=>{
  const result=data.widgets[i];
  if(!result || result.id!==widget.id || result.kind!==widget.kind || result.source!==widget.source || result.capability_version!==1 || result.status!=='available' || !Number.isFinite(Date.parse(result.as_of)) || !Number.isSafeInteger(result.total) || result.total<0 || typeof result.note!=='string')return false;
  if(widget.kind==='record_count')return result.items===undefined;
  if(result.limit!==8 || typeof result.more_available!=='boolean')return false;
  const group={total:result.total,items:result.items!,limit:8,more_available:result.more_available};
  return commandSummaryValid({workspace_id:row.workspace_id,workspace_state:'active',as_of:data.as_of,site_scope:data.site_scope,groups:{[widget.source]:group}} as Parameters<typeof commandSummaryValid>[0],row.workspace_id,expected);
 });
}
