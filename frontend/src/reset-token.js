// Reset tokens are 32 random bytes encoded as 64 lowercase hexadecimal digits.
export function resetTokenFromHash(hash) {
 const value = new URLSearchParams(hash.startsWith('#') ? hash.slice(1) : hash).get('token') || '';
 return /^[0-9a-f]{64}$/.test(value) ? value : '';
}
