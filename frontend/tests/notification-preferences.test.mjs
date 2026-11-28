import test from 'node:test';
import assert from 'node:assert/strict';
import {alertEmailUpdate} from '../src/notification-preferences.js';

test('only changed job-alert email preferences are submitted',()=>{
 assert.deepEqual(alertEmailUpdate(false,false),{});
 assert.deepEqual(alertEmailUpdate(true,true),{});
 assert.deepEqual(alertEmailUpdate(false,true),{job_alert_email:'true'});
 assert.deepEqual(alertEmailUpdate(true,false),{job_alert_email:'false'});
});
