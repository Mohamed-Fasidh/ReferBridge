import test from 'node:test';
import assert from 'node:assert/strict';
import {accountNetworkMessage,readAccountResponse,validateAccountResult} from '../src/account-errors.js';

test('account network messages explain uncertain completion',()=>{
 assert.match(accountNetworkMessage('verify'),/may have succeeded/);
 assert.match(accountNetworkMessage('reset'),/may have been changed/);
 assert.match(accountNetworkMessage('forgot'),/check your inbox/);
});

test('malformed success never claims an account operation succeeded',async()=>{
 await assert.rejects(readAccountResponse({ok:true,json:async()=>{throw new SyntaxError()}},'reset'),/may have been changed/);
 await assert.rejects(readAccountResponse({ok:true,json:async()=>({})},'verify'),/may have succeeded/);
 assert.deepEqual(await readAccountResponse({ok:true,json:async()=>({ok:true})},'reset'),{ok:true});
 await assert.rejects(readAccountResponse({ok:false,json:async()=>({error:'Invalid code'})},'verify'),/Invalid code/);
});

test('sign-in and registration reject malformed successful responses',()=>{
 const token='ab'.repeat(32);
 assert.deepEqual(validateAccountResult('login',{token,user_id:7}),{token,user_id:7});
 assert.throws(()=>validateAccountResult('login',{token:'missing',user_id:7}),/could not be confirmed/);
 assert.throws(()=>validateAccountResult('login',{token,user_id:0}),/could not be confirmed/);
 assert.throws(()=>validateAccountResult('register',{}),/could not confirm/);
 assert.equal(validateAccountResult('register',{message:'Check your inbox'}).message,'Check your inbox');
});
