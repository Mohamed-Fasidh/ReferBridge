// An unreadable response does not establish whether a mutation completed.
export function apiNetworkError(error, method) {
 if (error?.name === 'AbortError') return error;
 return new Error(method === 'GET'
  ? 'The service could not be reached. Please try again.'
  : 'The result could not be confirmed. The action may have completed; refresh before trying again.');
}

export async function readApiResponse(response) {
 let body;
 try { body = await response.json(); } catch { body = null; }
 if (!response.ok) {
  const error = new Error(typeof body?.error === 'string' && body.error ? body.error : 'Request failed');
  error.status = response.status;
  throw error;
 }
 if (!body || typeof body !== 'object') {
  throw new Error('The result could not be confirmed. The action may have completed; refresh before trying again.');
 }
 return body;
}
