export function validateNewPassword(password, confirmation) {
 const chars=Array.from(password);
 if(chars.length<12 || chars.length>128 || chars.some(c=>{const n=c.codePointAt(0);return n>=0xd800 && n<=0xdfff})) throw new Error('Use a password of 12–128 Unicode characters.');
 if(!/[A-Z]/.test(password)||!/[a-z]/.test(password)||!/[0-9]/.test(password)||!chars.some(c=>{const n=c.codePointAt(0);return (n>=33&&n<=47)||(n>=58&&n<=64)||(n>=91&&n<=96)||(n>=123&&n<=126)})) throw new Error('Include at least one uppercase letter, one lowercase letter, one number, and one special character (such as !, @, #, or $).');
 if(password!==confirmation) throw new Error('Passwords must match.');
}
