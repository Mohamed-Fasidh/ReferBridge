import test from 'node:test';
import assert from 'node:assert/strict';
import {startLiveUpdates} from '../src/live-updates.js';

test('live updates authenticate, parse fragmented events, and stop on cleanup', async()=>{
 const original=globalThis.fetch;const requests=[];let updates=0;
 globalThis.fetch=async(url,options)=>{
  requests.push({url,authorization:options.headers.Authorization});
  if(url.endsWith('/capability'))return {ok:true,status:200,json:async()=>({enabled:true})};
  const chunks=['event: up','date\ndata: {}\n\n'];
  return {ok:true,status:200,body:{getReader:()=>({read:async()=>{
   if(chunks.length)return {done:false,value:new TextEncoder().encode(chunks.shift())};
   return new Promise(resolve=>options.signal.addEventListener('abort',()=>resolve({done:true}),{once:true}));
  }})}};
 };
 let stop;
 try{
  stop=startLiveUpdates('synthetic-session',()=>updates++);
  await new Promise(resolve=>setTimeout(resolve,350));
  assert.equal(updates,1);
  assert.deepEqual(requests.map(r=>r.url),['/api/live-updates/capability','/api/live-updates']);
  assert.ok(requests.every(r=>r.authorization==='Bearer synthetic-session'));
 }finally{stop?.();globalThis.fetch=original}
});

test('disabled live updates do not open a stream',async()=>{
 const original=globalThis.fetch;const requests=[];
 globalThis.fetch=async(url)=>{requests.push(url);return {ok:true,status:200,json:async()=>({enabled:false})}};
 let stop;
 try{stop=startLiveUpdates('synthetic-session',()=>assert.fail('unexpected update'));await new Promise(resolve=>setTimeout(resolve,20));assert.deepEqual(requests,['/api/live-updates/capability'])}
 finally{stop?.();globalThis.fetch=original}
});
