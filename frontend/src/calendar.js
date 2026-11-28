function parseMonth(month) {
 const match=/^(\d{4})-(0[1-9]|1[0-2])$/.exec(month);
 if(!match || Number(match[1])<1)throw Error('Invalid month');
 return {year:Number(match[1]),month:Number(match[2])};
}
function utcDate(year,monthIndex,day){const date=new Date(0);date.setUTCFullYear(year,monthIndex,day);date.setUTCHours(0,0,0,0);return date}
const pad=n=>String(n).padStart(2,'0');
export function localDayKey(instant){
 const date=new Date(instant);if(Number.isNaN(date.getTime()))return null;
 return `${String(date.getFullYear()).padStart(4,'0')}-${pad(date.getMonth()+1)}-${pad(date.getDate())}`;
}
export function currentLocalMonth(now=new Date()){return localDayKey(now).slice(0,7)}
export function shiftMonth(month,delta){
 const p=parseMonth(month);if(!Number.isInteger(delta))throw Error('Invalid month shift');
 const index=(p.year-1)*12+p.month-1+delta;if(index<0 || index>=9999*12)return null;
 return `${String(Math.floor(index/12)+1).padStart(4,'0')}-${pad(index%12+1)}`;
}
export function calendarCells(month){
 const p=parseMonth(month),first=utcDate(p.year,p.month-1,1),days=utcDate(p.year,p.month,0).getUTCDate();
 const offset=(first.getUTCDay()+6)%7,total=Math.ceil((offset+days)/7)*7;
 return Array.from({length:total},(_,index)=>{const day=index-offset+1;return day<1||day>days?null:`${month}-${pad(day)}`});
}
export function monthLabel(month){const p=parseMonth(month);return new Intl.DateTimeFormat(undefined,{year:'numeric',month:'long',timeZone:'UTC'}).format(utcDate(p.year,p.month-1,1))}
export function eventsByLocalDay(events){
 const result={};for(const event of events){if(event.status!=='scheduled')continue;const key=localDayKey(event.starts_at);if(key)(result[key]??=[]).push(event)}
 for(const values of Object.values(result))values.sort((a,b)=>new Date(a.starts_at)-new Date(b.starts_at));return result;
}
