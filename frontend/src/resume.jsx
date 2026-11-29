import React,{useEffect,useState} from 'react';

export default function Resume({api,act,busy,session}) {
 const [enabled,setEnabled]=useState(false),[file,setFile]=useState(null);
 useEffect(()=>{let active=true;api('account/resume/capability').then(data=>{if(active)setEnabled(data.enabled===true)}).catch(()=>{if(active)setEnabled(false)});return()=>{active=false}},[api]);
 if(!enabled)return null;
 async function request(method,body,path='/api/account/resume',downloadToken=''){
  const response=await fetch(path,{method,headers:{Authorization:'Bearer '+session.token,...(downloadToken?{'X-Resume-Download-Token':downloadToken}:{})},...(body?{body}:{})});
  if(!response.ok){let data;try{data=await response.json()}catch{}throw new Error(data?.error||'Résumé request failed. Please try again.')}
  return response;
 }
 return <section className="panel"><h2>Résumé</h2><p>Upload a PDF or DOCX up to 5 MiB. Your résumé is private to your account.</p>
  <label>Choose résumé<input type="file" accept=".pdf,.docx,application/pdf,application/vnd.openxmlformats-officedocument.wordprocessingml.document" onChange={e=>setFile(e.target.files?.[0]||null)}/></label>
  <button className="primary" disabled={busy||!file} onClick={()=>act(async()=>{await request('PUT',file);setFile(null)},'Résumé uploaded.',false)}>Upload résumé</button>{' '}
  <button className="secondary" disabled={busy} onClick={()=>act(async()=>{const linkInfo=await api('account/resume/link','POST');const match=/^\/api\/account\/resume#download_token=([A-Za-z0-9_-]+)$/.exec(linkInfo.url||'');if(!match)throw new Error('Could not create a download link.');const response=await request('GET',null,'/api/account/resume',match[1]);const blob=await response.blob();const url=URL.createObjectURL(blob);const link=document.createElement('a');link.href=url;link.download=response.headers.get('Content-Type')?.includes('pdf')?'resume.pdf':'resume.docx';document.body.appendChild(link);link.click();link.remove();setTimeout(()=>URL.revokeObjectURL(url),1000)},'Résumé download started.',false)}>Download résumé</button>{' '}
  <button className="secondary" disabled={busy} onClick={()=>{if(window.confirm('Delete your résumé?'))act(async()=>{await request('DELETE')},'Résumé deleted.',false)}}>Delete résumé</button>
 </section>;
}
