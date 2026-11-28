import test from 'node:test';
import assert from 'node:assert/strict';
import {validateNewPassword} from '../src/password-policy.js';
test('new password policy counts Unicode code points',()=>{
 for(const p of ['é'.repeat(12),'😀'.repeat(128)]) assert.doesNotThrow(()=>validateNewPassword(p,p));
 for(const p of ['é'.repeat(11),'😀'.repeat(129),'a'.repeat(11)+'\ud800']) assert.throws(()=>validateNewPassword(p,p));
 assert.throws(()=>validateNewPassword('a'.repeat(12),'b'.repeat(12)),/match/);
});
