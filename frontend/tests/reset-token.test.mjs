import test from 'node:test';
import assert from 'node:assert/strict';
import {resetTokenFromHash} from '../src/reset-token.js';

test('reset links accept only a correctly encoded token',()=>{
 const token='ab'.repeat(32);
 assert.equal(resetTokenFromHash('#token='+token),token);
 assert.equal(resetTokenFromHash('#token=bad'),'');
 assert.equal(resetTokenFromHash('#token='+token.toUpperCase()),'');
 assert.equal(resetTokenFromHash(''),'');
});
