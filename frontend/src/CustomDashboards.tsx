import { useEffect, useRef, useState, type FormEvent } from 'react';
import { APIError, dateLabel, request, type Collection, type Membership, generateId } from './api';
import { AttentionPanel } from './DashboardWorkspace';
import { dashboardDefinition, validDashboard, validDashboardData, validLayout, type Capabilities, type CustomDashboard, type DashboardData, type DashboardDefinition, type Layout, type Widget } from './dashboardDefinitions';
import type { View } from './navigation';

type Props = {base:string;member:Membership;csrf:string;authorityKey:string;refreshKey:string;dashboardId:string;sites:string[];onSelect:(id:string)=>void;onNavigate:(view:View)=>void;onOpen:(kind:Collection,id:string)=>void};
const queueFor = (source:string):Collection => ({overdue_acknowledgements:'notifications',failed_pages:'notifications',stale_collectors:'connectors',major_incidents:'incidents',service_health:'services'}[source] || 'alerts') as Collection;
const label = (value:string) => value.replaceAll('_',' ');
const initialLayout = ():Layout => ({refresh_seconds:30,widgets:[{id:`w-${generateId()}`,kind:'attention_list',capability_version:1,source:'priority_alerts',title:'Active faults',width:2}]});

export function CustomDashboards({base,member,csrf,authorityKey,refreshKey,dashboardId,sites,onSelect,onNavigate,onOpen}:Props){
 const [views,setViews]=useState<CustomDashboard[]|null>(null),[selected,setSelected]=useState<CustomDashboard|null>(null);
 const [capabilities,setCapabilities]=useState<Capabilities|null>(null),[editor,setEditor]=useState(false);
 const [name,setName]=useState(''),[site,setSite]=useState(member.sites?.[0] || ''),[layout,setLayout]=useState<Layout>(initialLayout);
 const [reason,setReason]=useState(''),[error,setError]=useState(''),[pending,setPending]=useState(false),[cycle,setCycle]=useState(0);
 const [loaded,setLoaded]=useState<{key:string;data:DashboardData}|null>(null),[dataError,setDataError]=useState(''),[now,setNow]=useState(Date.now());
 const [history,setHistory]=useState<{items:CustomDashboard[];next_before_version:number}|null>(null),[before,setBefore]=useState(0),[historyOpen,setHistoryOpen]=useState(false);
 const [owners,setOwners]=useState<{id:string;name:string}[]>([]),[owner,setOwner]=useState('');
 const [online,setOnline]=useState(()=>navigator.onLine && document.visibilityState!=='hidden');
 const sending=useRef(false),mounted=useRef(true),operation=useRef<AbortController|null>(null);
 const creating=useRef(false);
 const key=JSON.stringify([authorityKey,dashboardId,selected?.version,selected?.site]);
 const data=loaded?.key===key?loaded.data:null;
 const latest=views?.find(v=>v.id===selected?.id);
 const stale=!!selected && !!views && (!latest || latest.version!==selected.version);
 const writable=member.state==='active' && ['admin','lead','engineer','operator'].includes(member.role);
 useEffect(()=>{mounted.current=true;return()=>{mounted.current=false;operation.current?.abort();};},[]);
 useEffect(()=>{
  const update=()=>setOnline(navigator.onLine && document.visibilityState!=='hidden');
  window.addEventListener('online',update);window.addEventListener('offline',update);document.addEventListener('visibilitychange',update);
  return()=>{window.removeEventListener('online',update);window.removeEventListener('offline',update);document.removeEventListener('visibilitychange',update);};
 },[]);
 useEffect(()=>{
  if(!online)return;const timer=setInterval(()=>setCycle(v=>v+1),(selected?.definition.dashboard.refresh_seconds || 30)*1000);
  const clock=setInterval(()=>setNow(Date.now()),15_000);setNow(Date.now());return()=>{clearInterval(timer);clearInterval(clock);};
 },[online,selected?.definition.dashboard.refresh_seconds]);
 useEffect(()=>{
  if(!online)return;
  const abort=new AbortController();
  request<Capabilities>(`${base}/dashboard-widgets`,{signal:abort.signal}).then(value=>{
   if(value.schema_version!==1 || value.definition_version!==2 || value.max_widgets!==12 || value.max_items!==8 || !Array.isArray(value.capabilities) || value.capabilities.length!==2 || value.capabilities.some(c=>!['record_count','attention_list'].includes(c.kind) || c.version!==1 || !Array.isArray(c.sources) || c.sources.some(s=>typeof s!=='string') || typeof c.label!=='string'))throw Error('The widget registry is unsupported.');
   if(!abort.signal.aborted)setCapabilities(value);
  }).catch((cause:Error)=>{if(!abort.signal.aborted){setCapabilities(null);setError(cause.message);}});
  request<{items:CustomDashboard[]}>(`${base}/dashboards?state=all`,{signal:abort.signal}).then(value=>{
   if(!Array.isArray(value.items) || value.items.length>100 || value.items.some(v=>!validDashboard(v,member.id)))throw Error('The dashboard inventory does not match this workspace.');
   if(!abort.signal.aborted)setViews(value.items);
  }).catch((cause:Error)=>{if(!abort.signal.aborted){setViews(null);setError(cause.message);}});
  return()=>abort.abort();
 },[base,member.id,refreshKey,cycle,online]);
 function edit(row:CustomDashboard|null){setSelected(row);setName(row?.name || '');setSite(row?.site || member.sites?.[0] || '');setLayout(row?structuredClone(row.definition.dashboard):initialLayout());setReason('');setOwner(row?.owner_id || '');setError('');}
 useEffect(()=>{
  setSelected(null);setLoaded(null);setDataError('');setBefore(0);setHistory(null);setEditor(!dashboardId && creating.current);creating.current=false;
  if(!dashboardId)return;
  const abort=new AbortController();
  request<CustomDashboard>(`${base}/dashboards/${dashboardId}`,{signal:abort.signal}).then(row=>{
   if(row.id!==dashboardId || !validDashboard(row,member.id))throw Error('The dashboard does not match this workspace and selection.');
   if(!abort.signal.aborted)edit(row);
  }).catch((cause:Error)=>{if(!abort.signal.aborted)setError(cause.message);});
  return()=>abort.abort();
 },[base,dashboardId,authorityKey]);
 useEffect(()=>{
  setLoaded(null);setDataError('');
  if(!online || !selected || !selected.can_apply || selected.id!==dashboardId)return;
  const abort=new AbortController();
  request<DashboardData>(`${base}/dashboards/${selected.id}/data`,{version:selected.version,signal:abort.signal}).then(value=>{
   if(!validDashboardData(value,selected,member.sites || []))throw Error('The widget response does not match this dashboard revision and site scope.');
   if(!abort.signal.aborted)setLoaded({key,data:value});
  }).catch((cause:Error)=>{if(!abort.signal.aborted){setLoaded(null);setDataError(cause.message);}});
  return()=>abort.abort();
 },[base,key,selected,cycle,refreshKey,online]);
 useEffect(()=>{
  setHistory(null);if(!selected || !historyOpen)return;
  const abort=new AbortController();
  request<{items:CustomDashboard[];next_before_version:number}>(`${base}/dashboards/${selected.id}/history${before?`?before_version=${before}`:''}`,{signal:abort.signal}).then(value=>{
   if(!Array.isArray(value.items) || value.items.length>20 || value.items.some(row=>row.id!==selected.id || !validDashboard(row,member.id)))throw Error('Dashboard history is unsupported.');
   if(!abort.signal.aborted)setHistory(value);
  }).catch((cause:Error)=>{if(!abort.signal.aborted)setError(cause.message);});return()=>abort.abort();
 },[base,selected?.id,selected?.version,historyOpen,before,cycle]);
 useEffect(()=>{
  setOwners([]);if(!selected?.can_transfer_owner || !editor)return;
  const abort=new AbortController();
  request<{items:{id:string;name:string}[]}>(`${base}/oncall-members?site=${encodeURIComponent(selected.site)}`,{signal:abort.signal}).then(value=>{if(!abort.signal.aborted)setOwners(value.items);}).catch((cause:Error)=>{if(!abort.signal.aborted)setError(cause.message);});return()=>abort.abort();
 },[base,selected?.id,selected?.site,editor]);
 async function apply(row:CustomDashboard){
  if(!row.can_apply){edit(row);setEditor(false);onSelect(row.id);return;}
  if(sending.current)return;sending.current=true;setPending(true);const abort=new AbortController();operation.current=abort;setError('');
  try{
   const reply=await request<{id:string;version:number;workspace_id:string;definition:DashboardDefinition}>(`${base}/dashboards/${row.id}/apply`,{method:'POST',body:{},version:row.version,csrf,signal:abort.signal});
   if(reply.id!==row.id || reply.version!==row.version || reply.workspace_id!==member.id || !validLayout(reply.definition?.dashboard))throw Error('The opened dashboard does not match its revision.');
   if(!abort.signal.aborted && mounted.current){edit(row);setEditor(false);onSelect(row.id);}
  }catch(cause){if(!abort.signal.aborted && mounted.current){setError((cause as Error).message);setCycle(v=>v+1);}}
  finally{sending.current=false;if(mounted.current)setPending(false);}
 }
 async function mutate(event:FormEvent,action:'save'|'retire'|'restore'|'transfer-owner'){
  event.preventDefault();if(sending.current || stale || !reason.trim())return;
  let definition:DashboardDefinition;try{definition=dashboardDefinition(layout);}catch(cause){setError((cause as Error).message);return;}
  const abort=new AbortController();operation.current=abort;sending.current=true;setPending(true);setError('');
  const target=selected?`${base}/dashboards/${selected.id}`:`${base}/dashboards`;
  const body=action==='save'?{name:name.trim(),site,definition_json:JSON.stringify(definition),reason:reason.trim()}:action==='transfer-owner'?{owner_id:owner,reason:reason.trim()}:{reason:reason.trim()};
  try{
   const saved=await request<CustomDashboard>(action==='save'?target:`${target}/${action}`,{method:action==='save'&&selected?'PATCH':'POST',body,version:selected?.version,csrf,signal:abort.signal});
   if(!validDashboard(saved,member.id) || (selected && saved.id!==selected.id) || saved.version!==(selected?.version || 0)+1)throw Error('The save response could not be confirmed. Reload the inventory before retrying; the operation may have committed.');
   if(!abort.signal.aborted && mounted.current){edit(saved);setEditor(false);onSelect(saved.id);setCycle(v=>v+1);}
  }catch(cause){if(!abort.signal.aborted && mounted.current){setError(cause instanceof APIError && cause.status===412?'This dashboard changed. Your draft is preserved; load the current revision before saving.':(cause as Error).message);setCycle(v=>v+1);}}
  finally{sending.current=false;if(mounted.current)setPending(false);}
 }
 function changeWidget(index:number,changes:Partial<Widget>){setLayout(v=>({...v,widgets:v.widgets.map((w,i)=>i===index?{...w,...changes}:w)}));}
 function move(index:number,delta:number){setLayout(v=>{const widgets=[...v.widgets];[widgets[index],widgets[index+delta]]=[widgets[index+delta],widgets[index]];return {...v,widgets};});}
 const stamp=data?Date.parse(data.as_of):NaN;
 const freshness=stamp>now+60_000?'Snapshot clock needs validation':now-stamp>Math.max(90_000,(selected?.definition.dashboard.refresh_seconds || 30)*2000)?'Snapshot aging; refresh required':'Snapshot recently refreshed';
 return <section className="custom-dashboards" aria-label="Saved dashboards">
  <header className="custom-dashboard-toolbar"><label>Open saved dashboard<select value={selected?.id || ''} disabled={!views || pending} onChange={e=>{const row=views?.find(v=>v.id===e.target.value);if(row)void apply(row);}}><option value="">Choose a dashboard</option>{views?.map(row=><option key={row.id} value={row.id}>{row.name} · v{row.version} · {row.state}</option>)}</select></label>
   {writable && <button type="button" className="button" disabled={!capabilities || pending} onClick={()=>{creating.current=true;onSelect('');edit(null);setEditor(true);}}>Create dashboard</button>}
   {selected?.can_edit && <button type="button" className="button subtle" disabled={pending} onClick={()=>setEditor(v=>!v)}>Edit dashboard</button>}
   <button type="button" className="button subtle" onClick={()=>{setError('');setCycle(v=>v+1);}}>Refresh dashboards</button>
  </header>
  {error && <p role="alert" className="error-banner">{error}</p>}
  {!online && <p role="status" className="warning-banner">Dashboard reads paused while offline or in the background. Current evidence is unavailable.</p>}
  {views?.length===0 && !editor && <div className="empty-state"><h2>No saved dashboards</h2><p>Create a focused workspace from supported count and attention widgets. An empty dashboard inventory says nothing about infrastructure health.</p></div>}
  {selected && <div className="custom-dashboard-heading"><h2>{selected.name}</h2><p>{selected.site || 'Your permitted workspace sites'} · owner {selected.owner_name} · revision {selected.version} · {selected.state}</p></div>}
  {stale && <p role="status" className="warning-banner">A newer revision is available. Your draft still uses revision {selected?.version}. <button type="button" className="button subtle" disabled={!latest || pending} onClick={()=>{if(latest){edit(latest);setCycle(v=>v+1);}}}>Load current revision and discard draft</button></p>}
  {selected && !selected.can_apply && <p role="status">This dashboard is retired or unavailable for operational reads under current access.</p>}
  {dataError && <p role="alert" className="error-banner">Dashboard evidence unavailable: {dataError}</p>}
  {selected?.can_apply && !data && !dataError && online && <p role="status">Reading current dashboard widgets…</p>}
  {data && <><div className="dashboard-freshness"><strong>{freshness}</strong><span>Snapshot <bdi className="technical-value" dir="ltr">{dateLabel(data.as_of,true)}</bdi></span><span>Permitted sites: {(data.site_scope || []).join(', ') || 'All workspace sites'}</span></div><div className="custom-widget-grid">{selected!.definition.dashboard.widgets.map((widget,index)=>{
   const result=data.widgets[index];return <div className={`custom-widget width-${widget.width}`} key={widget.id}>{widget.kind==='record_count'?<section className="dashboard-panel" aria-label={widget.title}><h2>{widget.title}</h2><button type="button" className="dashboard-metric" onClick={()=>onNavigate(widget.source as View)}><strong>{result.total.toLocaleString()}</strong><span>All permitted {label(widget.source)}</span></button><p className="measurement-copy">{result.note}</p></section>:<AttentionPanel title={widget.title} note={result.note} group={{total:result.total,items:result.items!,limit:8,more_available:result.more_available!}} queue={queueFor(widget.source)} onNavigate={onNavigate} onOpen={onOpen}/>}<p className="measurement-copy">Source: {label(widget.source)} · observed <bdi className="technical-value" dir="ltr">{dateLabel(result.as_of,true)}</bdi></p></div>;
  })}</div></>}
  {editor && (selected?.can_edit || !selected && writable) && <form className="custom-dashboard-editor" aria-label="Dashboard editor" onSubmit={e=>void mutate(e,'save')}><fieldset disabled={pending || stale}><legend>{selected?'Revise dashboard':'New dashboard'}</legend><div className="custom-editor-fields"><label>Dashboard name<input required maxLength={80} value={name} onChange={e=>setName(e.target.value)}/></label><label>Share with<select value={site} onChange={e=>setSite(e.target.value)}><option value="" disabled={!!member.sites?.length}>Entire workspace</option>{[...new Set([...sites,...(member.sites || []),...(selected?.site?[selected.site]:[])])].map(s=><option key={s} value={s}>{s}</option>)}</select></label><label>Refresh interval<select value={layout.refresh_seconds} onChange={e=>setLayout(v=>({...v,refresh_seconds:Number(e.target.value) as Layout['refresh_seconds']}))}>{[30,60,120].map(n=><option key={n} value={n}>{n} seconds</option>)}</select></label></div>
   <ol className="widget-editor-list">{layout.widgets.map((widget,index)=><li key={widget.id}><div className="custom-editor-fields"><label>Widget {index+1} title<input maxLength={80} required value={widget.title} onChange={e=>changeWidget(index,{title:e.target.value})}/></label><label>Widget {index+1} type<select value={widget.kind} onChange={e=>{const kind=e.target.value as Widget['kind'];changeWidget(index,{kind,source:capabilities?.capabilities.find(c=>c.kind===kind)?.sources[0] || ''});}}>{capabilities?.capabilities.map(c=><option key={c.kind} value={c.kind}>{c.label}</option>)}</select></label><label>Widget {index+1} source<select value={widget.source} onChange={e=>changeWidget(index,{source:e.target.value})}>{capabilities?.capabilities.find(c=>c.kind===widget.kind)?.sources.map(s=><option key={s} value={s}>{label(s)}</option>)}</select></label><label>Widget {index+1} width<select value={widget.width} onChange={e=>changeWidget(index,{width:Number(e.target.value) as 1|2})}><option value={1}>One column</option><option value={2}>Full width</option></select></label></div><div className="report-actions"><button type="button" className="button subtle" disabled={index===0} onClick={()=>move(index,-1)}>Move widget {index+1} up</button><button type="button" className="button subtle" disabled={index===layout.widgets.length-1} onClick={()=>move(index,1)}>Move widget {index+1} down</button><button type="button" className="button subtle" disabled={layout.widgets.length===1} onClick={()=>setLayout(v=>({...v,widgets:v.widgets.filter((_,i)=>i!==index)}))}>Remove widget {index+1}</button></div></li>)}</ol>
   <button type="button" className="button subtle" disabled={layout.widgets.length>=12} onClick={()=>setLayout(v=>({...v,widgets:[...v.widgets,{id:`w-${generateId()}`,kind:'record_count',capability_version:1,source:'assets',title:'Registered assets',width:1}]}))}>Add widget</button>
   <label>Dashboard change reason<textarea required rows={2} maxLength={2000} value={reason} onChange={e=>setReason(e.target.value)}/></label><div className="report-actions">{(!selected || selected.state==='active') && <button className="button" disabled={!name.trim() || !reason.trim() || !validLayout(layout)}>{selected?'Save dashboard revision':'Save dashboard'}</button>}{selected && <button type="button" className="button subtle" disabled={!reason.trim()} onClick={e=>void mutate(e,selected.state==='active'?'retire':'restore')}>{selected.state==='active'?'Retire dashboard':'Restore dashboard'}</button>}<button type="button" className="button subtle" onClick={()=>setEditor(false)}>Close editor</button></div>
   {selected?.can_transfer_owner && <div className="custom-editor-fields"><label>Dashboard owner<select value={owner} onChange={e=>setOwner(e.target.value)}><option value={selected.owner_id}>{selected.owner_name} · current owner</option>{owners.filter(o=>o.id!==selected.owner_id).map(o=><option key={o.id} value={o.id}>{o.name}</option>)}</select></label><button type="button" className="button subtle" disabled={!reason.trim() || owner===selected.owner_id || !owners.some(o=>o.id===owner)} onClick={e=>void mutate(e,'transfer-owner')}>Transfer dashboard ownership</button></div>}
  </fieldset></form>}
  {selected && <details className="custom-dashboard-history" open={historyOpen} onToggle={e=>setHistoryOpen(e.currentTarget.open)}><summary>Dashboard revision history</summary>{history?<><ol>{history.items.map(row=><li key={row.version}>Revision {row.version} · {row.changed_by_name} · <bdi className="technical-value" dir="ltr">{dateLabel(row.updated_at,true)}</bdi> · {row.change_reason}</li>)}</ol><div className="report-actions"><button type="button" className="button subtle" disabled={!before} onClick={()=>setBefore(0)}>Newest revisions</button><button type="button" className="button subtle" disabled={!history.next_before_version} onClick={()=>setBefore(history.next_before_version)}>Older dashboard revisions</button></div></>:<p role="status">Reading authorized revision history…</p>}</details>}
 </section>;
}
