import React, {useState} from 'react';
import {scheduleTime} from './interview-time.js';

const stages=['saved','applied','interview','closed'];

export default function ApplicationTracker({items,loading,busy,api,act}) {
 const [query,setQuery]=useState(''),[status,setStatus]=useState('all');
 const visible=items.filter(x=>(status==='all'||x.status===status)&&`${x.title} ${x.company}`.toLowerCase().includes(query.trim().toLowerCase()));
 const canReorder=!query.trim()&&status==='all';
 function move(id,next,before=''){if(busy)return;act(()=>api('applications/'+id+'/move','POST',{status:next,before_id:String(before)}),'Application moved')}
 function drop(e,next,before=''){e.preventDefault();e.stopPropagation();if(!canReorder||busy)return;const id=e.dataTransfer.getData('application/x-referbridge-id');if(/^\d+$/.test(id)&&id!==String(before))move(id,next,before)}
 function submitManual(e){
  e.preventDefault();const form=e.currentTarget;const data=Object.fromEntries(new FormData(form));
  act(async()=>{await api('applications','POST',data);form.reset()},'Application added');
 }
 function download(){
  act(async()=>{const data=await api('applications/export');const blob=new Blob([JSON.stringify(data,null,2)],{type:'application/json'});const url=URL.createObjectURL(blob);const link=document.createElement('a');link.href=url;link.download='referbridge-applications.json';document.body.appendChild(link);link.click();link.remove();setTimeout(()=>URL.revokeObjectURL(url),1000)},'Export prepared',false);
 }
 return <>
  <details className="panel"><summary>Add an application manually</summary><form onSubmit={submitManual}>
   <label>Job title<input name="title" required maxLength={4000}/></label><label>Company<input name="company" required maxLength={4000}/></label><label>Notes<textarea name="notes" maxLength={10000} rows={3}/></label><button className="primary" disabled={busy}>Add application</button>
  </form></details>
  <div className="stats">{stages.map(s=><div key={s}><span>{s}</span><strong>{items.filter(x=>x.status===s).length}</strong></div>)}</div>
  <div className="searchbar"><label>Search applications<input value={query} onChange={e=>setQuery(e.target.value)} placeholder="Job title or company"/></label><label>Status<select value={status} onChange={e=>setStatus(e.target.value)}><option value="all">All</option>{stages.map(s=><option key={s} value={s}>{s}</option>)}</select></label><button className="secondary" disabled={busy} onClick={download}>Export my applications</button></div>
  {!canReorder&&<p className="muted">Clear filters to reorder cards. The status control is always available.</p>}
  {loading?<p role="status">Loading applications…</p>:visible.length===0?<div className="empty"><h2>No applications found</h2><p>Add one manually or save a job.</p></div>:<div className="application-board" aria-label="Application board">{stages.map(stage=>{const column=visible.filter(x=>x.status===stage);return <section key={stage} className="board-column" aria-label={stage+' applications'} onDragOver={e=>{if(canReorder)e.preventDefault()}} onDrop={e=>drop(e,stage)}><h2>{stage} <span>({column.length})</span></h2>{column.length===0?<p className="muted">No applications</p>:column.map((item,index)=><ApplicationCard key={item.id} {...{item,busy,api,act,move,drop,canReorder}} above={index>0?column[index-1].id:null} below={index<column.length-1?(column[index+2]?.id||'end'):null}/>)}</section>})}</div>}
 </>;
}
function ApplicationCard({item,busy,api,act,move,drop,canReorder,above,below}) {
 function save(e){e.preventDefault();const data=Object.fromEntries(new FormData(e.currentTarget));act(()=>api('applications/'+item.id,'PATCH',data),'Application updated')}
 return <article className="record board-card" draggable={canReorder&&!busy} onDragStart={e=>e.dataTransfer.setData('application/x-referbridge-id',String(item.id))} onDragOver={e=>{if(canReorder)e.preventDefault()}} onDrop={e=>drop(e,item.status,item.id)}><div className="record-info"><h3>{item.title}</h3><p>{item.company}</p>{item.created_at_known===false&&<p>Original creation date unavailable</p>}<label>Status for {item.title}<select disabled={busy} value={item.status} onChange={e=>{const next=e.target.value;move(item.id,next)}}>{stages.map(s=><option key={s} value={s}>{s}</option>)}</select></label>
 <div className="board-order"><button type="button" className="secondary" aria-label={'Move '+item.title+' at '+item.company+' up'} disabled={busy||!canReorder||above===null} onClick={()=>move(item.id,item.status,above)}>Move up</button><button type="button" className="secondary" aria-label={'Move '+item.title+' at '+item.company+' down'} disabled={busy||!canReorder||below===null} onClick={()=>move(item.id,item.status,below==='end'?'':below)}>Move down</button></div>
 <details><summary>Edit details</summary><form key={item.updated_at} onSubmit={save}><label>Job title<input name="title" defaultValue={item.title} maxLength={4000} required/></label><label>Company<input name="company" defaultValue={item.company} maxLength={4000} required/></label><label>Notes<textarea name="notes" defaultValue={item.notes} maxLength={10000} rows={4}/></label><button className="secondary" disabled={busy}>Save changes</button></form></details>
 <details><summary>Application reminder</summary><p>{item.reminder_at?'Scheduled: '+new Date(item.reminder_at).toLocaleString():'No reminder scheduled.'}</p><p>Time uses your browser time zone. A reminder appears in notifications when the worker is running.</p><form onSubmit={e=>{e.preventDefault();const value=new FormData(e.currentTarget).get('local_time');act(()=>api('applications/'+item.id+'/reminder','PUT',{reminder_at:scheduleTime(value).starts_at}),'Reminder saved')}}><label>Reminder date and time<input type="datetime-local" name="local_time" required/></label><button className="secondary" disabled={busy}>Set reminder</button></form>{item.reminder_at&&<button className="secondary" disabled={busy} onClick={()=>act(()=>api('applications/'+item.id+'/reminder','PUT',{reminder_at:''}),'Reminder cancelled')}>Cancel reminder</button>}</details>
 <ApplicationHistory id={item.id} updatedAt={item.updated_at} api={api}/>
 <button className="secondary danger" disabled={busy} onClick={()=>{if(window.confirm('Delete this application and its status history?'))act(()=>api('applications/'+item.id,'DELETE'),'Application deleted')}}>Delete application</button></div></article>
}
function ApplicationHistory({id,updatedAt,api}){
 const [open,setOpen]=useState(false),[history,setHistory]=useState([]),[error,setError]=useState(''),[loading,setLoading]=useState(false);
 async function load(){setLoading(true);setError('');try{setHistory(await api('applications/'+id+'/history'))}catch(e){setError(e.message)}finally{setLoading(false)}}
 React.useEffect(()=>{if(open)load()},[open,updatedAt,api]);
 return <div><button type="button" className="text-button" aria-expanded={open} onClick={()=>setOpen(!open)}>{open?'Hide history':'Show history'}</button>{open&&(loading?<p role="status">Loading history…</p>:error?<p role="alert">{error} <button className="secondary" onClick={load}>Retry</button></p>:<ol>{history.map((h,i)=><li key={i}>{h.status} · {new Date(h.recorded_at).toLocaleString()}{h.origin==='migration_snapshot'?' (migration snapshot)':''}</li>)}</ol>)}</div>
}
