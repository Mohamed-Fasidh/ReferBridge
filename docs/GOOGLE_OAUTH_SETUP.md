# Google OpenID Connect setup

Google sign-in is disabled unless all three settings below are present in the untracked runtime environment:

- `GOOGLE_OAUTH_CLIENT_ID`
- `GOOGLE_OAUTH_CLIENT_SECRET`
- `GOOGLE_OAUTH_REDIRECT_URL`

Create a Google OAuth web-client credential and register the exact callback URL as `GOOGLE_OAUTH_REDIRECT_URL`. It must use HTTPS in this implementation. Do not put the client secret in the frontend, source tree, image, logs, or this document.

The callback exchanges an authorization code server-side using PKCE and validates the Google OpenID Connect ID token signature, issuer, audience, expiry, verified email, and nonce before it creates or links an identity. A new Google identity creates a verified ReferBridge account only when the email is not already used. An existing password-based account must be linked from an authenticated Security session; matching an email alone never links it.

Google sign-in completion rechecks that the account is active under a database lock. Accounts with MFA enabled must currently sign in using password and MFA; Google sign-in fails closed until an OAuth-specific MFA challenge is implemented.

Before production enablement, verify the registered redirect URL, authorized JavaScript origins, consent-screen configuration, credential rotation, failed/cancelled login behavior, account-link conflict handling, and token-signature validation using authorized non-production credentials. These checks are currently outstanding.
