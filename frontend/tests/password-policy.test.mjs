import test from 'node:test';
import assert from 'node:assert/strict';
import {validateNewPassword} from '../src/password-policy.js';
test('new password policy counts Unicode code points',()=>{
 for(const p of ['Aa1!'+ 'é'.repeat(8),'Aa1!'+ '😀'.repeat(124)]) assert.doesNotThrow(()=>validateNewPassword(p,p));
 for(const p of ['é'.repeat(11),'😀'.repeat(129),'a'.repeat(11)+'\ud800']) assert.throws(()=>validateNewPassword(p,p));
 for(const p of ['abcdefghij1!','ABCDEFGHIJ1!','Abcdefghijk!','Abcdefghij12']) assert.throws(()=>validateNewPassword(p,p),/uppercase/);
 assert.throws(()=>validateNewPassword('ValidPass123!','Different123!'),/match/);
});
