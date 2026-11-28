import React from 'react';

export default function AccountSuspension({api,act,busy}) {
 function submit(e,action) {
  e.preventDefault();const form=e.currentTarget;const values=Object.fromEntries(new FormData(form));
  act(async()=>{await api('admin/users/'+encodeURIComponent(values.user_id)+'/'+action,'POST',{reason:values.reason});form.reset()},action==='suspend'?'Account suspended':'Account restored');
 }
 return <section className="panel"><h2>Account suspension</h2><p>Suspending an account signs it out everywhere. Record a concise, factual reason.</p><form onSubmit={e=>submit(e,'suspend')}><label>Account ID<input name="user_id" inputMode="numeric" pattern="[1-9][0-9]*" required/></label><label>Reason<textarea name="reason" maxLength={500} required/></label><button className="secondary danger" disabled={busy}>Suspend account</button></form><details><summary>Restore an account</summary><form onSubmit={e=>submit(e,'restore')}><label>Account ID<input name="user_id" inputMode="numeric" pattern="[1-9][0-9]*" required/></label><label>Reason<textarea name="reason" maxLength={500} required/></label><button className="secondary" disabled={busy}>Restore account</button></form></details></section>;
}
