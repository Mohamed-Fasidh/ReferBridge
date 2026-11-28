export function validateNewPassword(password, confirmation) {
 const chars=Array.from(password);
 if(chars.length<12 || chars.length>128 || chars.some(c=>{const n=c.codePointAt(0);return n>=0xd800 && n<=0xdfff})) throw new Error('Use a password of 12–128 Unicode characters.');
 if(password!==confirmation) throw new Error('Passwords must match.');
}
