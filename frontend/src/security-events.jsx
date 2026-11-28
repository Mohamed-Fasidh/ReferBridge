import React,{useEffect,useState} from 'react';
import {securityEventLabel} from './security-event-labels.js';

export default function SecurityEvents({api}) {
 const [events,setEvents]=useState(null),[error,setError]=useState(''),[revision,setRevision]=useState(0);
 useEffect(()=>{let active=true;setEvents(null);setError('');api('security-events').then(value=>{if(active)setEvents(Array.isArray(value)?value:[])}).catch(e=>{if(active)setError(e.message)});return()=>{active=false}},[api,revision]);
 return <section className="panel"><h2>Security activity</h2><p>Recent account-security actions are shown without passwords, codes, tokens, or network addresses.</p>{error?<p role="alert">{error} <button type="button" onClick={()=>setRevision(value=>value+1)}>Retry</button></p>:!events?<p role="status">Loading security activity…</p>:events.length===0?<p>No recorded security activity yet.</p>:<ol>{events.map(event=><li key={event.id}>{securityEventLabel(event.event)} — {new Date(event.created_at).toLocaleString()}</li>)}</ol>}</section>;
}
