import test from 'node:test';
import assert from 'node:assert/strict';
process.env.TZ = 'America/New_York';
const {scheduleTime,localInput}=await import('../src/interview-time.js');

test('normal local interview time is converted to an absolute instant',()=>{
 const value=scheduleTime('2026-03-09T09:30');
 assert.equal(value.starts_at,'2026-03-09T13:30:00.000Z');
 assert.equal(value.time_zone,'America/New_York');
 assert.equal(localInput(new Date(value.starts_at)),'2026-03-09T09:30');
});
test('nonexistent spring clock-change time is rejected',()=>{
 assert.throws(()=>scheduleTime('2026-03-08T02:30'),/does not exist/);
});
test('repeated autumn clock-change time is rejected',()=>{
 assert.throws(()=>scheduleTime('2026-11-01T01:30'),/occurs twice/);
});
test('invalid input is rejected',()=>{
 assert.throws(()=>scheduleTime('not-a-date'),/does not exist/);
});

test('a non-hour-offset time zone keeps the correct instant',()=>{
 const previous=process.env.TZ;process.env.TZ='Asia/Kolkata';
 try {const value=scheduleTime('2026-12-15T09:00');assert.ok(['Asia/Calcutta','Asia/Kolkata'].includes(value.time_zone));assert.equal(value.starts_at,'2026-12-15T03:30:00.000Z')}
 finally {process.env.TZ=previous}
});
