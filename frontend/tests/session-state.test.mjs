import test from 'node:test';
import assert from 'node:assert/strict';
import {isCurrentSession,sessionExpiredError} from '../src/session-state.js';

test('only a response for the active session can expire it',()=>{
 assert.equal(isCurrentSession('old','new'),false);
 assert.equal(isCurrentSession('current','current'),true);
 assert.equal(isCurrentSession(undefined,undefined),false);
 assert.equal(isCurrentSession('old',undefined),false);
});
test('expired session error retains sign-in guidance and status',()=>{
 const error=sessionExpiredError();
 assert.equal(error.status,401);
 assert.match(error.message,/sign in again/i);
});
