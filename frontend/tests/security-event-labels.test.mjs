import test from 'node:test';
import assert from 'node:assert/strict';
import {securityEventLabel} from '../src/security-event-labels.js';

test('security activity shows only fixed safe labels',()=>{
 assert.equal(securityEventLabel('password_login'),'Password sign-in');
 assert.equal(securityEventLabel('mfa_login'),'Two-factor sign-in');
 assert.equal(securityEventLabel('mfa_enabled'),'Two-factor authentication enabled');
 assert.equal(securityEventLabel('account_suspended'),'Account suspended');
 assert.equal(securityEventLabel('oauth_login'),'Google sign-in');
 assert.equal(securityEventLabel('untrusted value'),'Security activity');
});
