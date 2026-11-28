import test from 'node:test';
import assert from 'node:assert/strict';
import {entryPage} from '../src/routes.js';

test('entry routes distinguish home, reset and unknown paths',()=>{
 assert.equal(entryPage('/'),'home');
 assert.equal(entryPage('/reset-password'),'reset');
 assert.equal(entryPage('/reset-password/'),'reset');
 assert.equal(entryPage('/privacy'),'privacy');
 assert.equal(entryPage('/privacy/'),'privacy');
 assert.equal(entryPage('/missing'),'not-found');
 assert.equal(entryPage('/reset-password/extra'),'not-found');
});
