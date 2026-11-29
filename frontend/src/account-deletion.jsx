import React from 'react';

export default function AccountDeletion({api,act,busy}) {
 function submit(e) {
  e.preventDefault();const values=Object.fromEntries(new FormData(e.currentTarget));
  act(async()=>{await api('account','DELETE',values);window.location.assign('/')},'Account deleted');
 }
 return <section className="panel danger-panel"><h2>Delete account</h2><p>This removes your credentials and profile data, signs out every device, removes your sent messages, referral request text and verification evidence, and withdraws your active listings. Listing details, reports and some historical and operational records remain for service integrity.</p><p>If you use Google sign-in and have not set a password, sign out and use “Forgot password?” to set one before deleting your account.</p>
  <form onSubmit={submit}><label>Current password<input type="password" name="password" autoComplete="current-password" maxLength={256} required/></label><label>Authenticator or recovery code, if two-factor authentication is enabled<input name="mfa_code" autoComplete="one-time-code" maxLength={128}/></label><label>Type DELETE to confirm<input name="confirmation" autoComplete="off" required pattern="DELETE"/></label><button className="secondary danger" disabled={busy}>Delete my account</button></form>
 </section>;
}
