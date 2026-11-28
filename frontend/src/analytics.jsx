import React,{useEffect,useState} from 'react';
import {formatRate,initialDateRange} from './analytics-format.js';

export default function Analytics({api}) {
 const [range,setRange]=useState(initialDateRange),[form,setForm]=useState(initialDateRange),[data,setData]=useState(null),[error,setError]=useState(''),[formError,setFormError]=useState(''),[loading,setLoading]=useState(true),[revision,setRevision]=useState(0);
 useEffect(()=>{let active=true;setLoading(true);setError('');const query=new URLSearchParams(range);api('analytics/applications?'+query).then(result=>{if(active)setData(result)}).catch(e=>{if(active){setData(null);setError(e.message)}}).finally(()=>{if(active)setLoading(false)});return()=>{active=false}},[api,range,revision]);
 function submit(e){e.preventDefault();if(!form.from||!form.to||form.from>form.to){setFormError('Choose a valid date range.');return}setFormError('');setRange({...form})}
 return <section className="panel"><h2>Application analytics</h2>
 <p>Applications created in the selected UTC date range. Status changes after the end date are included; deleted applications are excluded.</p>
 <form className="form-grid" onSubmit={submit}><label>From (UTC)<input type="date" required value={form.from} onChange={e=>setForm({...form,from:e.target.value})}/></label><label>To (UTC)<input type="date" required value={form.to} onChange={e=>setForm({...form,to:e.target.value})}/></label><button className="primary" disabled={loading}>Apply dates</button></form>
 {formError&&<p role="alert">{formError}</p>}
 {loading?<p role="status">Loading analytics…</p>:error?<p role="alert">{error} <button className="secondary" onClick={()=>setRevision(x=>x+1)}>Retry</button></p>:data&&<>
 <p>Range: {data.from} to {data.to} (inclusive). {data.legacy_excluded} older application(s) are excluded because their original creation dates are unknown.</p>
 {data.applications===0?<p>No applications with known creation dates in this range.</p>:<div className="stats"><div><span>Applications</span><strong>{data.applications}</strong></div><div><span>Reached applied</span><strong>{data.reached_applied}</strong></div><div><span>Reached interview</span><strong>{data.reached_interview}</strong></div><div><span>Currently closed</span><strong>{data.currently_closed}</strong></div></div>}
 <h3>Progress through recorded stages</h3><p>These rates describe recorded application statuses, not offers or completed interviews.</p>
 <div className="analytics-metric"><label htmlFor="applied-progress">Reached applied: {data.reached_applied} of {data.applications} · {formatRate(data.application_rate)}</label><progress id="applied-progress" value={data.reached_applied} max={Math.max(1,data.applications)}/></div>
 <div className="analytics-metric"><label htmlFor="interview-progress">Reached interview after applied: {data.applied_then_interview} of {data.reached_applied} · {formatRate(data.interview_rate)}</label><progress id="interview-progress" value={data.applied_then_interview} max={Math.max(1,data.reached_applied)}/></div>
 </>}
 </section>
}
