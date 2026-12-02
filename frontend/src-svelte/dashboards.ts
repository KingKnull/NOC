import type { Membership, User } from "./api";
import { commandGroups, parseCommandGroup, type CommandGroup, type CommandGroupKey } from "./command-center";

export const countSources = ["assets", "services", "connectors", "alerts", "incidents", "handovers", "runbooks", "problems"] as const;
export type WidgetKind = "record_count" | "attention_list";
export type DashboardWidget = { id: string; kind: WidgetKind; capability_version: 1; source: string; title: string; width: 1 | 2 };
export type DashboardDefinition = { schema_version: 2; view: "dashboards"; search: ""; filter: "all"; sort: "priority"; panel_width: 420; density: "comfortable"; dashboard: { refresh_seconds: number; widgets: DashboardWidget[] } };
export type DashboardRecord = { id: string; workspace_id: string; version: number; name: string; site: string; state: "active" | "retired"; owner_id: string; owner_name: string; created_at: string; updated_at: string; definition: DashboardDefinition; changed_by: string; changed_by_name: string; change_reason: string; can_edit: boolean; can_apply: boolean; can_transfer_owner: boolean };
export type DashboardCapabilities = { schema_version: 1; definition_version: 2; max_widgets: number; max_items: 8; refresh_seconds: number[]; capabilities: Array<{ kind: WidgetKind; version: 1; label: string; sources: string[]; note: string }> };
export type WidgetData = { id: string; kind: WidgetKind; capability_version: 1; source: string; as_of: string; status: "available"; total: number; note: string; group?: CommandGroup };
export type DashboardData = { id: string; workspace_id: string; version: number; site_scope: string[] | null; as_of: string; widgets: WidgetData[] };
export type DashboardBody = { name: string; site: string; definition_json: string; reason: string };
export type DashboardMode = "create" | "edit" | "duplicate" | "rename" | "retire" | "restore";
type Obj = Record<string, unknown>;
const utf8 = new TextEncoder();
function require(condition: unknown, message: string): asserts condition { if (!condition) throw new Error(message); }
function object(value: unknown): value is Obj { return !!value && typeof value === "object" && !Array.isArray(value); }
function string(value: unknown, max = 4000): value is string { return typeof value === "string" && value.length <= max; }
function integer(value: unknown, min = 0, max = Number.MAX_SAFE_INTEGER): value is number { return typeof value === "number" && Number.isSafeInteger(value) && value >= min && value <= max; }
function clock(value: unknown): value is string { return string(value, 80) && !!value && Number.isFinite(Date.parse(value)); }
function id(value: unknown): value is string { return string(value, 128) && /^[a-zA-Z0-9_-]+$/.test(value); }
function exact(value: Obj, keys: string[]) { return Object.keys(value).length === keys.length && keys.every(key => Object.hasOwn(value, key)); }
function named(value: unknown): value is string { return string(value, 160) && value.trim() === value && !!value && [...value].length <= 80 && !/\p{Cc}/u.test(value); }
function siteValue(value: unknown): value is string { return string(value, 256) && utf8.encode(value).byteLength <= 256 && !/\p{Cc}/u.test(value); }
function visibleSite(site: string, sites: string[] | null) { return !site || !sites?.length || sites.includes(site); }
function knownSource(kind: WidgetKind, source: string) { return kind === "record_count" ? (countSources as readonly string[]).includes(source) : Object.hasOwn(commandGroups, source); }
export function stableJson(value: unknown): string {
  const normalize = (v: unknown): unknown => Array.isArray(v) ? v.map(normalize) : object(v) ? Object.fromEntries(Object.keys(v).sort().map(key => [key, normalize(v[key])])) : v;
  return JSON.stringify(normalize(value));
}
export function parseDashboardDefinition(value: unknown, capabilities?: DashboardCapabilities): DashboardDefinition {
  require(object(value) && exact(value, ["schema_version","view","search","filter","sort","panel_width","density","dashboard"]) && value.schema_version === 2 && value.view === "dashboards" && value.search === "" && value.filter === "all" && value.sort === "priority" && value.panel_width === 420 && value.density === "comfortable", "Dashboard definition is unsupported or incomplete; it cannot be silently rewritten.");
  const layout = value.dashboard;
  require(object(layout) && exact(layout, ["refresh_seconds","widgets"]) && integer(layout.refresh_seconds) && [30,60,120].includes(layout.refresh_seconds) && (!capabilities || capabilities.refresh_seconds.includes(layout.refresh_seconds)) && Array.isArray(layout.widgets) && layout.widgets.length >= 1 && layout.widgets.length <= (capabilities?.max_widgets ?? 12), "Choose one to twelve approved widgets and a supported refresh interval.");
  const seen = new Set<string>();
  const widgets = layout.widgets.map((widget): DashboardWidget => {
    require(object(widget) && exact(widget, ["id","kind","capability_version","source","title","width"]) && string(widget.id,48) && /^[a-z][a-z0-9_-]{0,47}$/.test(widget.id) && !seen.has(widget.id) && (widget.kind === "record_count" || widget.kind === "attention_list") && widget.capability_version === 1 && string(widget.source,80) && knownSource(widget.kind,widget.source) && named(widget.title) && (widget.width === 1 || widget.width === 2), "A widget has an unsupported capability/source, duplicate ID, invalid title or layout.");
    require(!capabilities || capabilities.capabilities.some(cap => cap.kind === widget.kind && cap.sources.includes(String(widget.source))), "This widget is not advertised by the current capability registry.");
    seen.add(widget.id);
    return { id:widget.id,kind:widget.kind,capability_version:1 as const,source:widget.source,title:widget.title,width:widget.width };
  });
  return { schema_version:2,view:"dashboards",search:"",filter:"all",sort:"priority",panel_width:420,density:"comfortable",dashboard:{refresh_seconds:layout.refresh_seconds,widgets} };
}
export function parseDashboardCapabilities(value: unknown): DashboardCapabilities {
  require(object(value) && value.schema_version === 1 && value.definition_version === 2 && integer(value.max_widgets,1,12) && value.max_items === 8 && Array.isArray(value.refresh_seconds) && value.refresh_seconds.length >= 1 && value.refresh_seconds.length <= 3 && value.refresh_seconds.every(seconds => integer(seconds) && [30,60,120].includes(seconds)) && new Set(value.refresh_seconds).size === value.refresh_seconds.length && Array.isArray(value.capabilities) && value.capabilities.length >= 1 && value.capabilities.length <= 2, "Dashboard capabilities are missing or unsupported. Editing remains unavailable.");
  const seen = new Set<string>();
  const capabilities = value.capabilities.map((cap): DashboardCapabilities["capabilities"][number] => {
    require(object(cap) && (cap.kind === "record_count" || cap.kind === "attention_list") && !seen.has(cap.kind) && cap.version === 1 && string(cap.label,160) && !!cap.label && string(cap.note) && Array.isArray(cap.sources) && cap.sources.length >= 1 && cap.sources.length <= 12 && cap.sources.every(source => typeof source === "string" && knownSource(cap.kind as WidgetKind,source)) && new Set(cap.sources).size === cap.sources.length, "The dashboard capability registry contains incompatible or duplicate entries."); seen.add(cap.kind);
    return {kind:cap.kind,version:1 as const,label:cap.label,note:cap.note,sources:[...cap.sources] as string[]};
  });
  return {schema_version:1,definition_version:2,max_widgets:value.max_widgets,max_items:8,refresh_seconds:[...value.refresh_seconds],capabilities};
}
export function parseDashboardRecord(value: unknown, workspace: string, sites: string[] | null, historical = false): DashboardRecord {
  require(object(value) && id(value.id) && value.workspace_id === workspace && integer(value.version,1,200) && named(value.name) && siteValue(value.site) && visibleSite(value.site,sites) && (value.state === "active" || value.state === "retired") && id(value.owner_id) && clock(value.created_at) && clock(value.updated_at), "Dashboard metadata is malformed or belongs to another workspace/site.");
  require(historical || (typeof value.can_edit === "boolean" && typeof value.can_apply === "boolean" && typeof value.can_transfer_owner === "boolean" && (!value.can_transfer_owner || value.can_edit) && (value.state !== "retired" || !value.can_apply)), "Current dashboard permissions are incomplete or inconsistent.");
  for(const key of ["owner_name","changed_by","changed_by_name","change_reason"]) require(value[key] === undefined || string(value[key],key === "change_reason" ? 2000 : 600), "Dashboard authorship metadata is malformed.");
  return {id:value.id,workspace_id:workspace,version:value.version,name:value.name,site:value.site,state:value.state,owner_id:value.owner_id,owner_name:String(value.owner_name ?? ""),created_at:value.created_at,updated_at:value.updated_at,definition:parseDashboardDefinition(value.definition),changed_by:String(value.changed_by ?? ""),changed_by_name:String(value.changed_by_name ?? ""),change_reason:String(value.change_reason ?? ""),can_edit:!historical && value.can_edit === true,can_apply:!historical && value.can_apply === true,can_transfer_owner:!historical && value.can_transfer_owner === true};
}
export function parseDashboardList(value: unknown, workspace: string, sites: string[] | null) {
  require(object(value) && value.limit === 100 && value.complete === true && clock(value.as_of) && Array.isArray(value.items) && value.items.length <= 100, "The dashboard list is incomplete or malformed; no successful empty inventory can be established.");
  const items = value.items.map(row => parseDashboardRecord(row,workspace,sites)); require(new Set(items.map(row => row.id)).size === items.length,"The dashboard list contains duplicate identities.");
  return {items,limit:100,complete:true,as_of:value.as_of};
}
export function parseDashboardHistory(value: unknown, current: DashboardRecord, sites: string[] | null, before = 201) {
  require(object(value) && integer(value.current_version,1,200) && value.current_version === current.version && clock(value.as_of) && integer(value.next_before_version,0,200) && Array.isArray(value.items) && value.items.length <= 20,"Dashboard history changed or is malformed. Reload the current definition before paging.");
  const items = value.items.map(row => parseDashboardRecord(row,current.workspace_id,sites,true)); let prior = before;
  for(const row of items) { require(row.id === current.id && row.version < prior && row.version <= current.version,"Dashboard history has a foreign or out-of-order revision."); prior = row.version; }
  require(value.next_before_version === 0 || (items.length === 20 && value.next_before_version === items.at(-1)?.version),"Dashboard history continuation is invalid.");
  return {items,current_version:value.current_version,next_before_version:value.next_before_version,as_of:value.as_of};
}
function parseScope(value: unknown, row: DashboardRecord, allowedSites: string[] | null): string[] | null {
  require(value === null || (Array.isArray(value) && value.length <= 1000 && value.every(site => siteValue(site) && !!site) && new Set(value).size === value.length),"Dashboard data site scope is malformed.");
  require(!row.site || (Array.isArray(value) && value.length === 1 && value[0] === row.site),"Dashboard data exceeds its saved sharing scope.");
  require(!allowedSites?.length || (Array.isArray(value) && value.length > 0 && value.every(site => allowedSites.includes(site))),"Dashboard data exceeds current session site authority."); return value;
}
export function parseDashboardApply(value: unknown, row: DashboardRecord) {
  require(object(value) && value.id === row.id && value.version === row.version && value.workspace_id === row.workspace_id && clock(value.as_of) && stableJson(parseDashboardDefinition(value.definition)) === stableJson(row.definition),"The server did not confirm opening this exact dashboard revision."); return value.as_of;
}
export function parseDashboardData(value: unknown, row: DashboardRecord, sites: string[] | null): DashboardData {
  require(row.state === "active" && object(value) && value.id === row.id && value.workspace_id === row.workspace_id && value.version === row.version && clock(value.as_of) && Array.isArray(value.widgets) && value.widgets.length === row.definition.dashboard.widgets.length,"Dashboard data does not match the selected revision.");
  const scope = parseScope(value.site_scope,row,sites), seen = new Set<string>();
  const widgets = value.widgets.map(widget => {
    require(object(widget) && id(widget.id) && !seen.has(widget.id),"Dashboard data contains invalid or duplicate widgets."); seen.add(widget.id);
    const def = row.definition.dashboard.widgets.find(def => def.id === widget.id);
    require(def && widget.kind === def.kind && widget.source === def.source && widget.capability_version === 1 && widget.status === "available" && widget.as_of === value.as_of && integer(widget.total) && string(widget.note) && !!widget.note,"A dashboard widget is missing its revision-bound measurement or capability identity.");
    const data: WidgetData = {id:widget.id,kind:def.kind,capability_version:1,source:def.source,as_of:value.as_of as string,status:"available",total:widget.total,note:widget.note};
    if (def.kind === "attention_list") data.group = parseCommandGroup(widget,def.source as CommandGroupKey,scope);
    return data;
  });
  return {id:row.id,workspace_id:row.workspace_id,version:row.version,site_scope:scope,as_of:value.as_of,widgets};
}
export function canCreateDashboard(user: User, membership: Membership, state: string) { return !!user.csrf_token && membership.state === "active" && state === "active" && ["admin","lead","engineer","operator"].includes(membership.role); }
export function canManageDashboard(row: DashboardRecord, user: User, membership: Membership, state: string) { return canCreateDashboard(user,membership,state) && row.can_edit && (!membership.sites?.length || (!!row.site && membership.sites.includes(row.site))) && (row.owner_id === user.id || ["admin","lead"].includes(membership.role)) && row.version < 200; }
export function dashboardBody(name: string, site: string, definition: unknown, reason: string, membership: Membership, capabilities: DashboardCapabilities): DashboardBody {
  const trimmed = name.trim(); require(named(trimmed) && siteValue(site) && visibleSite(site,membership.sites) && (!membership.sites?.length || !!site),"Choose a bounded name and a sharing site you can manage.");
  require(!!reason.trim() && utf8.encode(reason.trim()).byteLength <= 2000,"A reason of at most 2,000 UTF-8 bytes is required.");
  return {name:trimmed,site,definition_json:JSON.stringify(parseDashboardDefinition(definition,capabilities)),reason:reason.trim()};
}
export type DashboardPreferences = { version: 1; favorites: string[]; recent: Array<{key:string;at:string}> };
export const preferenceKey = (key: unknown): key is string => typeof key === "string" && /^(route|dashboard):[a-zA-Z0-9_-]{1,128}$/.test(key);
export function parseDashboardPreferences(raw: string | null): DashboardPreferences {
  if(raw === null) return {version:1,favorites:[],recent:[]}; require(raw.length <= 16384,"Browser dashboard preferences exceed their limit."); const value: unknown = JSON.parse(raw);
  require(object(value) && value.version === 1 && Array.isArray(value.favorites) && value.favorites.length <= 100 && value.favorites.every(preferenceKey) && new Set(value.favorites).size === value.favorites.length && Array.isArray(value.recent) && value.recent.length <= 20 && value.recent.every(item => object(item) && preferenceKey(item.key) && clock(item.at)) && new Set(value.recent.map(item => item.key)).size === value.recent.length,"Browser dashboard preferences are corrupt or unsupported.");
  return {version:1,favorites:[...value.favorites],recent:value.recent.map(item => ({key:item.key,at:item.at}))};
}
export function matchesDashboardIntent(row: DashboardRecord, intent: {mode:DashboardMode;id?:string;version:number;body:Record<string,string>;owner:string;before?:DashboardRecord|null}): boolean {
  if(intent.id && row.id !== intent.id) return false;
  if(row.version <= intent.version) return false;
  if(intent.mode === "retire" || intent.mode === "restore") return row.state === (intent.mode === "retire" ? "retired" : "active") && (!intent.before || row.name === intent.before.name && row.site === intent.before.site && row.owner_id === intent.before.owner_id && stableJson(row.definition) === stableJson(intent.before.definition));
  return row.state === "active" && row.name === intent.body.name && row.site === intent.body.site && stableJson(row.definition) === stableJson(JSON.parse(intent.body.definition_json)) && (!!intent.id || row.owner_id === intent.owner);
}
