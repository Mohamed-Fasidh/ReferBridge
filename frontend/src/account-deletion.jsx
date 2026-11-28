import React from 'react';

export default function AccountDeletion({api,act,busy}) {
 function submit(e) {
  e.preventDefault();const values=Object.fromEntries(new FormData(e.currentTarget));
  act(async()=>{await api('account','DELETE',values);window.location.assign('/')},'Account deleted');
 }
 return <section className="panel danger-panel"><h2>Delete account</h2><p>This removes your credentials and personal profile data, signs out every device, and withdraws your active listings. Some non-identifying history is retained for record integrity.</p>
  <form onSubmit={submit}><label>Current password<input type="password" name="password" autoComplete="current-password" maxLength={256} required/></label><label>Type DELETE to confirm<input name="confirmation" autoComplete="off" required pattern="DELETE"/></label><button className="secondary danger" disabled={busy}>Delete my account</button></form>
 </section>;
}
