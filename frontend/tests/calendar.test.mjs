import test from 'node:test';
import assert from 'node:assert/strict';
import {calendarCells,shiftMonth,localDayKey,eventsByLocalDay} from '../src/calendar.js';

test('calendar uses Monday-first rows and correct leap-year lengths',()=>{
 const leap=calendarCells('2024-02');assert.equal(leap.indexOf('2024-02-01'),3);assert.ok(leap.includes('2024-02-29'));assert.equal(leap.length,35);
 assert.ok(!calendarCells('1900-02').includes('1900-02-29'));assert.ok(calendarCells('2000-02').includes('2000-02-29'));
 assert.equal(calendarCells('2026-06')[0],'2026-06-01');assert.equal(calendarCells('2026-02').indexOf('2026-02-01'),6);
});
test('month navigation crosses years and respects supported boundaries',()=>{
 assert.equal(shiftMonth('2026-12',1),'2027-01');assert.equal(shiftMonth('2026-01',-1),'2025-12');
 assert.equal(shiftMonth('0001-01',-1),null);assert.equal(shiftMonth('9999-12',1),null);
 assert.throws(()=>calendarCells('2026-13'),/Invalid month/);
});
test('events group by viewer local day and exclude cancellations',()=>{
 const previous=process.env.TZ;process.env.TZ='America/New_York';
 try {
  assert.equal(localDayKey('2026-01-01T01:00:00Z'),'2025-12-31');
  const grouped=eventsByLocalDay([
   {id:2,status:'scheduled',starts_at:'2026-01-01T03:00:00Z'},
   {id:1,status:'scheduled',starts_at:'2026-01-01T01:00:00Z'},
   {id:3,status:'cancelled',starts_at:'2026-01-01T02:00:00Z'},
   {id:4,status:'scheduled',starts_at:'invalid'}]);
  assert.deepEqual(grouped['2025-12-31'].map(x=>x.id),[1,2]);assert.equal(Object.keys(grouped).length,1);
 } finally {process.env.TZ=previous}
});
