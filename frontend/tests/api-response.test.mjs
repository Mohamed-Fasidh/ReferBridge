import assert from 'node:assert/strict';
import {test} from 'node:test';
import {apiNetworkError,readApiResponse} from '../src/api-response.js';

test('valid API objects and lists are returned', async () => {
 for (const value of [{ok:true}, []]) assert.equal(await readApiResponse({ok:true,json:async()=>value}),value);
});
test('unreadable or scalar successful responses do not imply success', async () => {
 for (const json of [async()=>{throw new Error('invalid JSON')},async()=>null,async()=>true]) {
  await assert.rejects(readApiResponse({ok:true,json}),/could not be confirmed/);
 }
});
test('HTTP errors retain their status even when the body is unreadable', async () => {
 await assert.rejects(readApiResponse({ok:false,status:401,json:async()=>{throw new Error('invalid JSON')}}),error=>error.status===401 && error.message==='Request failed');
 await assert.rejects(readApiResponse({ok:false,status:403,json:async()=>({error:'Denied'})}),error=>error.status===403 && error.message==='Denied');
});
test('network failures distinguish reads, mutations and cancellation', () => {
 assert.match(apiNetworkError(new TypeError('network'), 'GET').message, /try again/);
 assert.match(apiNetworkError(new TypeError('network'), 'POST').message, /may have completed/);
 const cancelled = new Error('cancelled'); cancelled.name = 'AbortError';
 assert.equal(apiNetworkError(cancelled, 'GET'), cancelled);
});
