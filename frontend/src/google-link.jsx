import React from 'react';

export default function GoogleLink({api,act,busy}) {
 function begin() {
  act(async()=>{
   const result=await api('oauth/google/link/start','POST',{});
   if(typeof result?.url!=='string'||!result.url.startsWith('https://accounts.google.com/')) throw new Error('Google account linking could not be started.');
   window.location.assign(result.url);
  },'Opening Google account linking…',false);
 }
 return <section className="panel"><h2>Google account</h2><p>Link Google only if you control the Google account. Linking never relies on a matching email address alone.</p><button type="button" className="secondary" disabled={busy} onClick={begin}>Link Google account</button></section>;
}
