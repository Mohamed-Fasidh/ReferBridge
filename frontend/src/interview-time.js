export function localInput(date){const p=n=>String(n).padStart(2,'0');return `${date.getFullYear()}-${p(date.getMonth()+1)}-${p(date.getDate())}T${p(date.getHours())}:${p(date.getMinutes())}`}
export function scheduleTime(value){
 const zone=Intl.DateTimeFormat().resolvedOptions().timeZone;
 const date=new Date(value);
 if(!zone || !value || Number.isNaN(date.getTime()) || localInput(date)!==value)throw Error('That local time does not exist. Choose another time.');
 // Reject repeated local minutes around clock changes instead of guessing an offset.
 for(let minutes=-180;minutes<=180;minutes++){if(minutes!==0 && localInput(new Date(date.getTime()+minutes*60000))===value)throw Error('That local time occurs twice at a clock change. Choose a different time.')}
 return {starts_at:date.toISOString(),time_zone:zone};
}
export function displayTime(instant,zone){try{return new Intl.DateTimeFormat(undefined,{dateStyle:'medium',timeStyle:'short',timeZone:zone}).format(new Date(instant))+' ('+zone+')'}catch{return instant+' ('+zone+')'}}

