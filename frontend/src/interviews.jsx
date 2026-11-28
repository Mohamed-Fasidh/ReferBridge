import React,{useEffect,useState} from 'react';

import {localInput,scheduleTime,displayTime} from './interview-time.js';
import InterviewCalendar from './interview-calendar.jsx';

export default function Interviews({api,act,busy}){
 const [applications,setApplications]=useState([]),[interviews,setInterviews]=useState([]),[error,setError]=useState(''),[loading,setLoading]=useState(true),[revision,setRevision]=useState(0),[filter,setFilter]=useState('upcoming');
 const zone=Intl.DateTimeFormat().resolvedOptions().timeZone;
 useEffect(()=>{let active=true;setLoading(true);setError('');Promise.all([api('applications'),api('interviews')]).then(([apps,events])=>{if(active){setApplications(apps);setInterviews(events)}}).catch(e=>{if(active)setError(e.message)}).finally(()=>{if(active)setLoading(false)});return()=>{active=false}},[api,revision]);
 function create(e){e.preventDefault();const form=e.currentTarget;const data=Object.fromEntries(new FormData(form));act(async()=>{const time=scheduleTime(data.local_start);await api('interviews','POST',{application_id:data.application_id,title:data.title,...time});form.reset();setRevision(x=>x+1)},'Interview scheduled')}
 function reschedule(e,item){e.preventDefault();const data=Object.fromEntries(new FormData(e.currentTarget));act(async()=>{const time=scheduleTime(data.local_start);await api('interviews/'+item.id+'/reschedule','POST',time);setRevision(x=>x+1)},'Interview rescheduled')}
 function cancel(item){if(window.confirm('Cancel this interview?'))act(async()=>{await api('interviews/'+item.id+'/cancel','POST');setRevision(x=>x+1)},'Interview cancelled')}
 const visible=interviews.filter(x=>filter==='all'||(x.status==='scheduled'&&new Date(x.starts_at).getTime()>=Date.now()));
 return <section className="panel"><h2>Interviews</h2><p>Times entered here use your browser time zone: <strong>{zone||'unavailable'}</strong>. Repeated or nonexistent local times are rejected; choose another time.</p>
 {loading?<p role="status">Loading interviews…</p>:error?<div role="alert"><p>{error}</p><button className="secondary" onClick={()=>setRevision(x=>x+1)}>Retry</button></div>:<>
 <details><summary>Schedule an interview</summary>{applications.length===0?<p>Add an application before scheduling an interview.</p>:<form onSubmit={create}><label>Application<select name="application_id" required defaultValue=""><option value="" disabled>Choose an application</option>{applications.map(a=><option key={a.id} value={a.id}>{a.title} · {a.company}</option>)}</select></label><label>Interview title<input name="title" maxLength={200} required/></label><label>Local date and time<input name="local_start" type="datetime-local" required/></label><button className="primary" disabled={busy||!zone}>Schedule</button></form>}</details>
 {zone?<InterviewCalendar interviews={interviews} zone={zone}/>:<p>Calendar unavailable because the browser time zone is unknown.</p>}
 <label>Show<select value={filter} onChange={e=>setFilter(e.target.value)}><option value="upcoming">Upcoming</option><option value="all">All interviews</option></select></label>
 {visible.length===0?<p>No interviews in this view.</p>:visible.map(item=><article className="record" key={item.id}><div className="record-info"><h3>{item.title}</h3><p>{item.application_title} · {item.company}</p><p><time dateTime={item.starts_at}>{displayTime(item.starts_at,item.time_zone)}</time> · {item.status}</p>{item.status==='scheduled'&&<><details><summary>Reschedule</summary><form onSubmit={e=>reschedule(e,item)}><label>New local date and time ({zone})<input type="datetime-local" name="local_start" defaultValue={localInput(new Date(item.starts_at))} required/></label><button className="secondary" disabled={busy||!zone}>Save new time</button></form></details><button className="secondary danger" disabled={busy} onClick={()=>cancel(item)}>Cancel interview</button></>}<InterviewHistory id={item.id} updatedAt={item.updated_at} api={api}/></div></article>)}
 </>}
 </section>
}
function InterviewHistory({id,updatedAt,api}){
 const [open,setOpen]=useState(false),[events,setEvents]=useState([]),[error,setError]=useState(''),[loading,setLoading]=useState(false),[revision,setRevision]=useState(0);
 useEffect(()=>{if(!open)return;let active=true;setLoading(true);setError('');api('interviews/'+id+'/history').then(x=>{if(active)setEvents(x)}).catch(e=>{if(active)setError(e.message)}).finally(()=>{if(active)setLoading(false)});return()=>{active=false}},[api,id,open,updatedAt,revision]);
 return <div><button type="button" className="text-button" aria-expanded={open} onClick={()=>setOpen(!open)}>{open?'Hide history':'Show history'}</button>{open&&(loading?<p role="status">Loading history…</p>:error?<p role="alert">{error} <button className="secondary" onClick={()=>setRevision(x=>x+1)}>Retry</button></p>:<ol>{events.map((event,i)=><li key={i}>{event.event}: {displayTime(event.starts_at,event.time_zone)}</li>)}</ol>)}</div>
}
