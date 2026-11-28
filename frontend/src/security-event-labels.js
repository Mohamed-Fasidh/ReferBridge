const labels={
 password_login:'Password sign-in',
 mfa_login:'Two-factor sign-in',
 oauth_login:'Google sign-in',
 mfa_enabled:'Two-factor authentication enabled',
 mfa_disabled:'Two-factor authentication disabled',
 account_suspended:'Account suspended',
 account_restored:'Account restored',
 password_changed:'Password changed',
 session_rotated:'Session refreshed',
 session_revoked:'Session signed out',
 sessions_revoked:'All sessions signed out'
};

export function securityEventLabel(event) {
 return labels[event]||'Security activity';
}
