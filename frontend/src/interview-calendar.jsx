import React,{useMemo,useState} from 'react';
import {calendarCells,currentLocalMonth,eventsByLocalDay,monthLabel,shiftMonth} from './calendar.js';
import {displayTime} from './interview-time.js';

const weekdays=['Monday','Tuesday','Wednesday','Thursday','Friday','Saturday','Sunday'];
export default function InterviewCalendar({interviews,zone}){
 const [month,setMonth]=useState(currentLocalMonth);
 const cells=useMemo(()=>calendarCells(month),[month]);
 const events=useMemo(()=>eventsByLocalDay(interviews),[interviews]);
 const previous=shiftMonth(month,-1),next=shiftMonth(month,1);
 return <section className="calendar"><h3>Interview calendar</h3><p>Scheduled interviews are grouped by your browser's local date ({zone||'time zone unavailable'}). Cancelled interviews remain in the list below.</p>
 <div className="calendar-controls"><button type="button" className="secondary" disabled={!previous} onClick={()=>setMonth(previous)}>Previous month</button><label>Month<input type="month" min="0001-01" max="9999-12" value={month} onChange={e=>{if(/^\d{4}-(0[1-9]|1[0-2])$/.test(e.target.value)&&!e.target.value.startsWith('0000'))setMonth(e.target.value)}}/></label><button type="button" className="secondary" disabled={!next} onClick={()=>setMonth(next)}>Next month</button></div>
 <p role="status" aria-atomic="true">Showing {monthLabel(month)}</p>
 <div className="calendar-wrap"><table className="calendar-table"><caption>{monthLabel(month)} — scheduled interviews</caption><thead><tr>{weekdays.map(day=><th scope="col" key={day}>{day}</th>)}</tr></thead><tbody>{Array.from({length:cells.length/7},(_,week)=><tr key={week}>{cells.slice(week*7,week*7+7).map((key,index)=><td key={key||'empty-'+index}>{key&&<><time dateTime={key}>{Number(key.slice(-2))}</time>{events[key]&&<ul>{events[key].map(item=><li key={item.id}><strong>{item.title}</strong><br/>{item.company}<br/><time dateTime={item.starts_at}>{displayTime(item.starts_at,zone)}</time></li>)}</ul>}</>}</td>)}</tr>)}</tbody></table></div>
 </section>
}
