export function formatRate(value) {
 if(value===null || value===undefined || !Number.isFinite(value))return 'Not available';
 return `${Math.round(value*10)/10}%`;
}
export function initialDateRange(now=new Date()) {
 const end=now.toISOString().slice(0,10);
 const start=new Date(Date.UTC(now.getUTCFullYear(),now.getUTCMonth(),now.getUTCDate()-29)).toISOString().slice(0,10);
 return {from:start,to:end};
}
