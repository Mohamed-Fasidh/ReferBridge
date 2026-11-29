import React from 'react';

export default function AccountExport({api,act,busy}) {
 function download() {
  act(async()=>{
   const data=await api('account/export');
   const url=URL.createObjectURL(new Blob([JSON.stringify(data,null,2)],{type:'application/json'}));
   const link=document.createElement('a');link.href=url;link.download='referbridge-account-data.json';document.body.appendChild(link);link.click();link.remove();setTimeout(()=>URL.revokeObjectURL(url),1000);
  },'Your account export is ready.',false);
 }
 return <section className="panel"><h2>Export account data</h2><p>Download your profile, applications and status history, interviews, job postings, saved jobs and searches, outgoing referrals and their history, reports and verification requests you submitted, connections, accounts you blocked, notifications and preferences, and accessible messages you sent. Credentials and other people’s private data are excluded.</p><button className="secondary" disabled={busy} onClick={download}>Download account data</button></section>;
}
