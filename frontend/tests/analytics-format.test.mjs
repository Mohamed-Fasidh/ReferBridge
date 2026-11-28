import test from 'node:test';
import assert from 'node:assert/strict';
import {formatRate,initialDateRange} from '../src/analytics-format.js';

test('missing denominators are displayed as unavailable rather than zero',()=>{
 assert.equal(formatRate(null),'Not available');
 assert.equal(formatRate(undefined),'Not available');
 assert.equal(formatRate(NaN),'Not available');
 assert.equal(formatRate(0),'0%');
});
test('rates are rounded for display',()=>{
 assert.equal(formatRate(33.333333),'33.3%');
 assert.equal(formatRate(100),'100%');
});
test('default range contains thirty UTC dates across a year boundary',()=>{
 assert.deepEqual(initialDateRange(new Date('2027-01-05T10:00:00Z')),{from:'2026-12-07',to:'2027-01-05'});
});
