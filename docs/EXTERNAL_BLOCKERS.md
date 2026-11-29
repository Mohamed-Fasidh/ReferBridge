# External and environment blockers

**Current note (2026-11-29):** The sections below contain historical observations and are superseded where later evidence exists. The isolated PostgreSQL, Mailpit and backend tests have run; the user has shown successful live Google sign-in and selected Brevo email delivery. Those observations do not verify every hosted workflow, all recipients, production backups, or complete provider acceptance. See FINAL_VERIFICATION.md for dated details. Do not infer current Docker accessibility from the historical note below.

- The Codex command runner remains denied direct access to the Docker Desktop Linux-engine named pipe, but the user's ordinary PowerShell session can access Docker and has successfully run the named isolated Compose project `referbridge-test-66dffb37952d`. Docker/PostgreSQL/Mailpit integration evidence may therefore be obtained through that session without changing Docker storage, settings, permissions, or unrelated containers. Browser accessibility, Redis-specific behavior, production SMTP and deployment checks remain unexecuted.
- Portable Go 1.27.4 and LLVM 23.1.6 toolchains are available under `D:\Download\ReferBridge_Upgrade_20261127_083839\tools`; neither is installed system-wide. Backend unit tests, vet, build, formatting, and `go test -race ./...` now run from those D:-local tools. The LLVM archive SHA-256 was verified against its official release value before use.
- Production SMTP, OAuth, object storage, domain, TLS, monitoring and deployment credentials or approvals have not been supplied. No real delivery or deployment has been claimed. Google OAuth source cannot be verified until authorized non-production credentials and a registered HTTPS callback are supplied.

These blockers do not excuse unimplemented local product work. Record new verification as it occurs.

## Registration and local queue work in progress

Existing accounts are intentionally not automatically trusted: an email verification code is required and the mailbox owner chooses a new password. All prior sessions stop authenticating because new lookups use a token digest and require verified accounts. Verify migration and recovery against representative backup data before use. This is not a completed migration procedure.

For isolated development, create a random 32-byte base64 `EMAIL_QUEUE_KEY` using the command in `.env.example`, place it in an untracked `.env`, and share the same stable key with backend and email-worker. Losing or rotating the key invalidates pending codes and encrypted queue payloads; no rotation procedure exists yet. Never commit the key. Compose forwards optional OTP expiry/cooldown to the API. Worker delivery is at least once; SMTP acceptance immediately before a crash can cause a duplicate. The queue now handles verification and password-reset messages, but has not been tested with a real database or SMTP server. No email delivery has been verified.

## Login throttling and credential concurrency

The source enforces a fixed-window limit of 20 sign-in attempts per normalized email per 15 minutes using an atomic PostgreSQL counter shared by API instances. The bucket identifier is an HMAC and does not contain the email. This includes successful attempts and can temporarily deny service to a legitimate user if an attacker exhausts the account's bucket. Limits for IP addresses, registration and other endpoints, distributed Redis rate limiting, alerting and abuse monitoring are not implemented. The queue key is also used with domain separation to derive rate buckets; changing that key resets effective buckets and invalidates outstanding email payloads. The email worker periodically removes old buckets, but cleanup and failure behavior have not been tested.

Login now locks the user row while verifying the password and issuing a session. This is intended to serialize session issuance with password changes and suspension updates. The added isolated tests for concurrent counters and a password-change/login race have not run; no security claim can be made until PostgreSQL and Go checks pass. Per-account limits do not replace the missing IP and endpoint-specific protections.
