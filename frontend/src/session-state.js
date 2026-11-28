// An old request must not sign out a newer login.
export function isCurrentSession(requestToken,currentToken) {
 return Boolean(requestToken) && requestToken === currentToken;
}
export function sessionExpiredError() {
 const error = new Error('Your session ended. Please sign in again.');
 error.status = 401;
 return error;
}
