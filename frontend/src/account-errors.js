// Transport failures may occur after the server has committed the operation.
export function accountNetworkMessage(action) {
 if (action === 'verify') return 'We could not confirm the result. Verification may have succeeded; try signing in before requesting another code.';
 if (action === 'reset') return 'We could not confirm the result. The password may have been changed; try signing in with the new password before requesting another reset link.';
 return 'We could not confirm the result. If a message was requested, check your inbox before trying again.';
}

// A missing or malformed response body is ambiguous, even with a 2xx status.
export async function readAccountResponse(response,action) {
 let body;
 try {body=await response.json()} catch {throw new Error(accountNetworkMessage(action))}
 if (!body || typeof body !== 'object' || Array.isArray(body)) throw new Error(accountNetworkMessage(action));
 if (!response.ok) throw new Error(typeof body.error==='string' && body.error ? body.error : 'Request failed');
 if (action==='verify' && (typeof body.message!=='string' || !body.message)) throw new Error(accountNetworkMessage(action));
 if (action==='reset' && body.ok!==true) throw new Error(accountNetworkMessage(action));
 if ((action==='resend' || action==='forgot') && (typeof body.message!=='string' || !body.message)) throw new Error(accountNetworkMessage(action));
 return body;
}

export function validateAccountResult(action,body) {
 if (action==='login') {
  if (!body || typeof body.token!=='string' || !/^[0-9a-f]{64}$/.test(body.token) || !Number.isSafeInteger(body.user_id) || body.user_id<=0) throw new Error('Sign-in could not be confirmed. Please try again.');
 } else if (action==='register') {
  if (!body || typeof body.message!=='string' || !body.message) throw new Error(accountNetworkMessage('register'));
 } else throw new Error('Unsupported account operation');
 return body;
}
