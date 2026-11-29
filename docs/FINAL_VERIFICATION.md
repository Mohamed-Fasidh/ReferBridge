# Verification so far

## 2026-11-28 Render image runtime and email queue verification

- Started the previously built Render image in a separate temporary container bound to 127.0.0.1:15174, connected to the existing isolated test database. The frontend returned HTTP 200 and `/api/health` returned `ok`; the temporary container was stopped afterward. This image predates the latest Google OAuth security change and must be rebuilt before deployment. No hosted Render deployment was tested.
- `go test -count=1 -v -timeout 90s -run '^TestJobSearchFiltersAndPagination$' ./...` passed against isolated PostgreSQL. Among its cases are queue claim filtering, expired-lease recovery, stale-attempt rejection, retry scheduling and dead-letter handling. Actual SMTP failure/restart delivery and production monitoring remain unverified.

## 2026-11-28 Google session security continuation

- Google OAuth completion now locks and rechecks the account before issuing a session. Suspended, deleted or unverified accounts are rejected; MFA-enabled accounts are rejected until an OAuth-specific MFA challenge is implemented. The isolated PostgreSQL regression test passed for suspended, deleted and MFA-enabled accounts, verifying no session is issued. Provider callback, concurrent suspension and full MFA completion still require further verification.

## 2026-11-28 Render preparation

- Added a combined frontend/backend `Dockerfile.render`, safe build-context exclusions, optional static-file serving and validated `PORT` handling. The existing Compose backend remains API-only when `STATIC_DIR` is unset. Render instructions distinguish the web service from the required durable email worker and isolated PostgreSQL database.
- `docker build -f Dockerfile.render -t referbridge-render-local-check .` succeeded with approved Docker access, and the frontend build transformed 50 modules. The static routing/security-header test and `go vet ./...` passed locally. The image has not yet been run as a service or deployed to Render; real SMTP, full browser/OAuth acceptance, and production readiness remain unverified.
- The image build's `npm ci` reported one high-severity advisory, while a subsequent local `npm audit --json` reported zero. This discrepancy has not been resolved; inspect the dependency audit within the build environment before production.

## 2026-11-27 isolated Docker integration continuation

- An isolated Compose project (`referbridge-test-66dffb37952d`) was built and started with synthetic PostgreSQL, Mailpit, backend, email-worker, and frontend services on loopback-only test ports. The first test attempt exposed a startup race: the frontend proxy reached the backend before its migrations completed. The integration script now waits up to 90 seconds for `/api/health` and reports non-JSON proxy errors without hiding their status/body.
- With the same isolated stack, `python tests\\auth_mail_integration.py` completed successfully: `Registration, recovery and session integration checks passed`. This is evidence for the exercised synthetic registration, verification delivery, welcome mail, login alert, recovery/reset, password change, session, and associated API paths. It is not evidence for unexercised features, browser accessibility, production SMTP, or Google OAuth.
- With `TEST_DATABASE_URL` restricted to the same loopback-only `referbridge_test` database, `go test -count=1 -v -run '^TestMigrationsExistingSchema$' ./...` passed in 31.02 seconds. It verified legacy-schema data preservation, clean-schema migration, migration-ledger protections, and concurrent startup serialization. The migration test’s phase deadlines were corrected so its concurrent and final verification phases no longer reuse an expired setup deadline.
- Database-backed backend tests were then run in bounded retained groups against the same isolated database. The confirmed passing groups cover application tracking/reminders, interviews/reminders/email preferences, job discovery/validation/verification, account deletion, legacy credential handling, password-change/session serialization, revocation locking, MFA, notification ownership/preferences, rate-limit concurrency, protected-session failure behavior, shutdown, response headers, and encrypted queue/verification utilities. `go vet ./...` and `go build ./...` also exit 0 with D:-local caches.
- During that run, the networking block operation was corrected: PostgreSQL had inferred `LEAST`/`GREATEST` arguments as text while comparing them with bigint generated columns. The query now casts both parameters to bigint, and the full notification/privacy test passed afterward. A race-enabled rerun of that test was started with the D:-local LLVM compiler; its process completed but this runner truncated its final result, so it is not claimed as additional race evidence.
- `go test -count=1 -v -run '^TestGoogleOAuth' ./...` now passes locally. It verifies that Google OAuth remains disabled without complete configuration, rejects a non-HTTPS callback, accepts only complete HTTPS configuration, returns a safe disabled response without database access, and derives the expected PKCE S256 challenge. It does not replace a Google-provider callback test.

## 2026-11-27 portable compiler and race verification continuation

- Downloaded the official LLVM 23.1.6 Windows archive into the D: workspace tools directory, verified its published SHA-256 (`16AF05919CF36958DFB4DDAA4FC4D9D4FF577F5DAEB76BC112EA49CD8CED82B2`), and unpacked it locally using the current official XZ Windows binary. No system compiler, permissions, Docker setting, or C: installation was changed.
- With the D:-local compiler, `go test -race ./...` exited 0 (`ok referbridge (cached)`). The linker emitted one LNK4217 warning about `_errno`; it did not fail the build or test. This removes the prior race-test compiler blocker.
- Remaining checks requiring Docker remain blocked by the Docker Desktop Linux-engine named-pipe permission denial: migrations, PostgreSQL behavior, Redis, worker/Mailpit delivery, compose/API/browser integration, and OAuth-provider tests.
- `docker compose -f compose.test.yaml config --quiet` passes when supplied a one-process random `EMAIL_QUEUE_KEY`; no key was saved. `docker version --format '{{.Server.Version}}'` still reports the named-pipe permission denial.

## 2026-11-27 portable Go and local verification continuation

- Installed an official portable Go 1.27.4 archive under the D: workspace tools directory. Go module dependencies were resolved into D: after clearing only the current process's broken proxy variables; no C: installation or permanent proxy setting was changed.
- `go test -mod=mod ./...`: exit 0. `go vet ./...`: exit 0. `go build ./...`: exit 0. `gofmt -d` over backend files: no differences. During the first compilation pass, `backend/mfa.go` was corrected to import the `context` package it uses.
- At this point race testing had not yet been possible; the later D:-local LLVM verification entry above records its successful completion.
- `python -m py_compile tests\\auth_mail_integration.py`: exit 0. `npm test`: exit 0, 27 tests passed. `npm run build`: initial invocation exited 1 with transient `spawn EPERM`; immediate retry exited 0 with 50 modules transformed.
- Docker Desktop remains running but `docker version` still returns permission denied on `dockerDesktopLinuxEngine`; no containers, PostgreSQL migrations, Mailpit delivery, API integration, browser or OAuth provider checks have run.

## 2026-11-27 security API reference continuation

- Documented source-level contracts for session rotation, owner-scoped security activity, Google OIDC start/link/callback completion, and administrator suspend/restore actions in `docs/API_REFERENCE.md`. The document explicitly labels these contracts unverified until a running backend is available.

## 2026-11-27 account-suspension continuation

- Added migration 042 and administrator-only suspend/restore source endpoints. They require a short reason, prohibit an administrator from changing their own suspension state, revoke all target sessions upon suspension, add an administrative audit record, and record a target account-security event.
- `npm test`: exit 0, 27 helper tests passed. `npm run build`: first attempt exited 1 with transient `spawn EPERM`; immediate retry exited 0 with 49 modules transformed. Go compilation, migration, administrator/ordinary-user authorization, session-revocation and audit-atomicity tests remain unrun. No administrator suspension UI exists yet.

## 2026-11-27 account-suspension admin UI continuation

- Added the Administration-panel suspension and restore forms. Both collect a numeric account ID and a required 500-character-or-shorter reason; the server remains responsible for all authorization and final validation.
- `npm test`: exit 0, 27 helper tests passed. `npm run build`: first attempt exited 1 with transient `spawn EPERM`; immediate retry exited 0 with 50 modules transformed. Browser behavior and backend authorization remain unverified.

## 2026-11-27 sign-in email flood-control continuation

- Login-alert enqueueing now suppresses a new message when a login alert for the same recipient was created in the preceding 15 minutes, whether the earlier item is queued or sent. This keeps delivery at least once while preventing repeated successful logins from building an unbounded alert stream.
- Extended the isolated notification test with the suppression case and aged its queued alert before the existing transactional enqueue-failure case. Go/PostgreSQL/Mailpit tests remain unrun.

## 2026-11-27 MFA security-event continuation

- MFA confirmation and MFA disable source paths now record transaction-bound `mfa_enabled` and `mfa_disabled` events. The Security activity UI has corresponding fixed display labels; its label helper test includes the enable event.
- `npm test`: exit 0, 27 helper tests passed. `npm run build`: first attempt exited 1 with transient `spawn EPERM`; immediate retry exited 0 with 49 modules transformed. Go compilation, database atomicity, and browser behavior remain unrun.

## 2026-11-27 active-session rotation continuation

- Added an owner-locked `POST /api/sessions/rotate` source path. It verifies the current bearer token under lock, deletes it, issues a replacement retaining the same absolute expiry and remembered flag, and records a transaction-bound event. The frontend requests rotation every 15 minutes while a session is active; failed non-auth refreshes preserve the current token and show an error.
- `npm test`: exit 0, 27 helper tests passed. `npm run build`: first attempt exited 1 with transient `spawn EPERM`; immediate retry exited 0 with 49 modules transformed. Go compilation, old-token invalidation, race, expiry and browser timer tests remain unrun.

## 2026-11-27 registration and recovery network-throttle continuation

- Added keyed per-network source limits of 50 verification requests/hour and 50 password-recovery requests/hour, in addition to the existing per-address limits. Both paths retain their generic responses when throttled to avoid revealing account state.
- Go is unavailable, so boundary, concurrency, proxy-deployment and database checks have not run. Edge/global throttling remains absent.

## 2026-11-27 network-subject test continuation

- Added an unrun Go unit test asserting that network buckets derive only from `RemoteAddr` and ignore a spoofable `X-Forwarded-For` header. The existing isolated rate-limit test remains the planned database/concurrency coverage for the bucket mechanism.

## 2026-11-27 network login-throttle continuation

- Added keyed per-network rate buckets in source: 100 password sign-in attempts per 15 minutes and 50 MFA challenge attempts per 15 minutes, alongside the existing account/challenge buckets. The implementation deliberately derives the network subject from `RemoteAddr`; it does not trust forwarded headers without an explicit trusted-proxy configuration.
- Go is unavailable, so rate-boundary, concurrency, proxy-deployment and migration checks have not run. This does not provide endpoint-wide or Redis-backed limiting.

## 2026-11-27 security activity continuation

- Added an owner-scoped `GET /api/security-events` endpoint and Security-screen activity panel. It returns only the requesting account's most recent 100 fixed event labels and timestamps; the network fingerprint remains internal and is never sent to the browser.
- `npm test`: exit 0, 26 helper tests passed. `npm run build`: first attempt exited 1 with transient `spawn EPERM`; immediate retry exited 0 with 48 modules transformed. Browser rendering and backend authorization/data-isolation checks have not run.

## 2026-11-27 security-activity label test

- Extracted fixed security-event display labels and added a unit test that verifies recognized labels and the generic fallback for an unexpected server value. This helps prevent newly surfaced raw event values from being treated as trusted display content.
- `npm test`: exit 0, 27 frontend helper tests passed. `npm run build`: first attempt exited 1 with transient `spawn EPERM`; immediate retry exited 0 with 49 modules transformed. This does not test the backend event API, data isolation, or browser rendering.

## 2026-11-27 authentication security-event continuation

- Added migration 041 and source for transaction-bound authentication security events. The retained data is a fixed event name, account ID and a keyed network fingerprint; it intentionally excludes passwords, OTPs, reset tokens, bearer tokens, OAuth credentials and raw IP addresses. Source currently records successful password, MFA and OAuth sign-ins, password changes, and individual/all-session revocation. A database write failure rejects the corresponding security-sensitive operation rather than silently losing the audit event.
- Go is unavailable, so this source has not been formatted, compiled, migrated or database-tested. The event-retention policy, failed-login event treatment and administrator event-view interface remain outstanding.

## 2026-11-27 remembered-session continuation

- Added migration 040 and an explicit “keep me signed in” control. Normal password and MFA-completed sessions use a 24-hour expiry unless the user opts in, in which case the source records the remembered choice and uses a bounded 30-day expiry. The remembered choice is stored with the short-lived MFA challenge so it cannot be supplied or changed in the second step.
- `npm test`: exit 0, 26 helper tests passed. `npm run build`: first attempt exited 1 with transient `spawn EPERM`; immediate retry exited 0 with 47 modules transformed. Go compilation, migration, expiry boundary, session-revocation and browser checks were not run.

## 2026-11-27 Google OpenID Connect source continuation

- Added migration 039 and default-off Google OIDC source: encrypted PKCE verifier and nonce state, five-minute single-use state records, authorization-code exchange, Google JWKS RS256 signature validation, issuer/audience/expiry/verified-email/nonce checks, account-link conflict protection, and a one-use session-completion endpoint. The frontend offers Google sign-in and consumes only the one-use completion state after the callback.
- Added `docs/GOOGLE_OAUTH_SETUP.md` and environment placeholders. The implementation rejects activation without a client ID, secret, and HTTPS callback. It has not been compiled or run because Go is unavailable; authorized Google credentials and callback registration are also unavailable.
- `npm test`: exit 0, 26 helper tests passed. `npm run build`: first attempt exited 1 with transient `spawn EPERM`; immediate retry exited 0 with 46 modules transformed. Neither check validates OAuth or browser behavior.

## 2026-11-27 Google account-link UI continuation

- Added the Security-screen link control. It requests a link-specific authorization state using the existing authenticated session; after the Google redirect, the single-use completion response establishes a new regular session for that same account. This source behavior has not been exercised against the API or Google.
- `npm test`: exit 0, 26 helper tests passed. `npm run build`: initial attempt exited 1 with transient `spawn EPERM`; immediate retry exited 0 with 47 modules transformed. No browser, Go, database, migration, provider or account-link test was run.

## 2026-11-27 MFA login UI continuation

- The sign-in dialog now detects a valid MFA challenge response and presents a distinct authenticator or recovery-code step. It submits the opaque challenge only to `POST /api/login/mfa`, validates the resulting normal session response, and clears the challenge after success or explicit cancellation. This is source work; it has not been exercised against a running backend.
- `npm test`: exit 0, 26 frontend helper tests passed. Those tests do not exercise the MFA dialog.
- The first `npm run build` attempt exited 1 with the previously observed `spawn EPERM` process-launch failure. An immediate retry exited 0: Vite transformed 46 modules. This validates frontend compilation only; no browser or MFA API journey was run.

2026-11-27, Windows, isolated extracted working copy:

- `docker compose config --quiet`: exit 0, baseline development configuration parses.
- `docker version --format '{{.Server.Version}}'`: exit 1, Docker API access denied. No container or integration test was run.
- `npm install --ignore-scripts --prefer-offline --no-audit --no-fund`: exit 0, 19 packages installed and npm lockfile created.
- `npm run build`: exit 0, Vite 6.4.1 transformed 22 modules; no test suite was run by this build.
- `npm audit --omit=dev --json`: exit 0, reported zero known vulnerabilities for the resolved production dependency tree at execution time. This is not a complete security assessment.
- Nginx security response headers were added after baseline audit; image build and live response behavior remain unverified because Docker API access is denied.

Go commands, full-stack journeys, database migration compatibility, backup/restore, real email delivery, browser/accessibility checks and performance testing remain unexecuted. No test counts or passing status are asserted for them.

## 2026-11-27 authentication work

- `npm run build` after frontend changes: exit 0, 22 modules transformed. This validates compilation, not browser behavior or API integration. An earlier attempt failed with `spawn EPERM`; the subsequent retry passed.
- `docker compose config --quiet`: exit 0 after adding the email worker. Configuration parsing does not validate startup or delivery.
- `docker version --format '{{.Server.Version}}'`: exit 1, access denied to the Docker engine. No settings or permissions were changed.
- `Get-Command go,gofmt` and checks of standard locations found no Go toolchain. A request to the official Go download endpoint failed because the configured network proxy could not be reached. No Go formatting, compilation, unit tests or race tests were run.
- Two Go unit tests were authored for encryption tampering and email/code MAC separation, but have not run. No PostgreSQL migrations, Mailpit delivery, security regression, session or browser journey tests have run. The existing smoke test targets the old automatic-login registration flow and must be updated before use.
- No production release archive has been created. Existing functionality is being refactored and this working copy must not be deployed.

## 2026-11-27 continued authentication work

- Password reset creation and encrypted queue insertion now occur in a transaction; the worker checks that the reset remains current before attempting delivery. This is source work and remains unverified against PostgreSQL and SMTP. Reset emails may be delivered more than once after a crash between SMTP acceptance and queue acknowledgment.
- Added source for a 15-minute attempt window across OTP resends, session listing and revocation, and an isolated authentication/mail test. These changes have not received Go or database tests.
- `python -m py_compile tests\auth_mail_integration.py`: exit 0. Running that script without explicit target URLs exited 1 at its safety guard; no service interactions occurred. This is not an integration-test pass.
- `npm run build`: first two attempts exited 1 with `spawn EPERM`; subsequent run exited 0, with 22 modules transformed. `docker compose config --quiet`: exit 0. Neither verifies backend behavior.
- Docker engine recheck exited 1 because the Linux engine named pipe was not found. `npm view go-bin` exited 1 with ENOTCACHED; standard locations still contain no Go toolchain. No Docker settings, permissions, containers, or unrelated databases were changed.
- `docker compose -f compose.test.yaml config --quiet` with a temporary test-only key: exit 0. The separate test configuration has not been started. `verify.ps1` now stops rather than running the obsolete baseline test against the default Compose project.
- Both supplied archives were rehashed; `(2)` in the workspace and `D:\Download\ReferBridge_Professional.zip` both remain `BB0C0828D3CC2F72EEFD5EF850F057572C4FEF5A850F04E6497DF18041289706`.

## 2026-11-27 migration and CI work

- Replaced repeated startup schema execution with an embedded transactional migration ledger and checksum validation. The initial migration is based on the prior startup schema. Authored a Go test for a synthetic existing schema, repeat application, tamper detection, and a clean schema; none has been executed.
- Added worker lease fencing by attempt number and dead-letter handling for repeatedly abandoned leases. Source review only; delivery remains at-least-once and live recovery testing remains outstanding.
- Replaced the obsolete CI smoke path with an isolated Compose test configuration and a dedicated PostgreSQL migration-test service. This workflow has not run remotely. The Go files currently require `gofmt`, and the added CI formatting gate is expected to fail until formatting is performed with a Go toolchain.
- `npm run build`: exit 0, 22 modules transformed. `docker compose -f compose.test.yaml config --quiet` with an ephemeral test key: exit 0. Neither establishes backend or integration correctness.
- Docker Linux engine named pipe is missing; Go is absent from PATH. npm is configured offline and the candidate toolchain package is not cached. No local backend, migration, mail, CI or race test was run.
- `python` with PyYAML `BaseLoader` parsed `.github/workflows/ci.yml` and found the backend, frontend and integration jobs (exit 0). This checks YAML structure only; no workflow was executed.
- A search for `gofmt.exe` under the checked local tool and cache paths returned no result. The migration tests and all Go tests remain unexecuted.

## 2026-11-27 job verification work

- Added migrations `002_job_verification.sql` and `003_job_review_history.sql`, owner evidence submissions, admin-only decisions and revocation, audit/history writes, and a badge derived from approved requests. Prior boolean flags are preserved but are no longer sufficient for a public badge.
- Added isolated Go authorization tests for owner-only submission, ordinary-user denial, self-review denial, legacy badge suppression, approval, replay rejection, revocation and audit history. Added additional authorization scenarios to the Python integration script. None has run against PostgreSQL or a running service.
- `npm run build`: initial invocation exited 1 with `spawn EPERM`; retry after the initial UI change and final build after revocation UI each exited 0, transforming 22 modules. This proves frontend compilation only.
- `python -m py_compile tests\auth_mail_integration.py`: exit 0; no live integration test was executed. `docker compose -f compose.test.yaml config --quiet` with a temporary test-only key: exit 0. Docker engine remained unavailable; Go remains absent from PATH. Backend formatting, build, Go tests and migrations remain unverified.

## 2026-11-27 login and concurrency work

- Added a PostgreSQL-backed, keyed per-account login counter and a worker cleanup path; authored a concurrent test for the limit and window reset. Added transactional user-row locking around credential checks and session issuance, with a test for a concurrent password change. These Go and PostgreSQL tests have not run.
- Changed job-review submission and decision code to lock the listing row before review rows, and added duplicate/concurrent submission scenarios to the isolated Go test. These changes are not yet tested against PostgreSQL.
- `python` with PyYAML BaseLoader parsed the updated GitHub Actions YAML (exit 0). The workflow has not been run remotely; Go formatting, build, race and database integration checks remain unexecuted. Docker Linux engine named pipe is absent, and no Go executable is on PATH.

## 2026-11-27 application tracking work

- Added migration 005, manual application creation, editable snapshots and notes, status history, owner-scoped JSON export, search, and React controls. Job deletion is intended to leave applications with a null job reference and retained snapshots. Historical statuses receive a labeled migration-time snapshot rather than invented past timestamps.
- Authored `TestApplicationsExistingDataAndOwnership` and expanded `tests/auth_mail_integration.py` to cover manual records, cross-user access, history, export and preservation after job deletion. These tests have not run against a database or service; no backend behavior is claimed as verified.
- `npm run build` first exited 1 with `spawn EPERM`; a retry exited 0 with 23 modules transformed. `python -m py_compile tests\auth_mail_integration.py`: exit 0. `docker compose -f compose.test.yaml config --quiet` with a temporary test key: exit 0. These checks do not establish migration or functional correctness.
- Docker Linux engine remains unavailable and Go is absent on PATH. Go formatting, vet, unit tests, race tests, build, clean/existing migration, browser and full-stack tests remain unexecuted.

## 2026-11-27 application board work

- Added migration 006, persistent per-status card ordering, serialized board mutations, drag-and-drop controls, and keyboard-accessible status and move buttons. Added owner isolation, invalid insertion point, persisted order and concurrent-move cases to the isolated Go test and the Python service test. Neither backend test suite has run.
- `npm run build` initially exited 1 with `spawn EPERM`; the retry exited 0 with 23 modules transformed. `python -m py_compile tests\auth_mail_integration.py` exited 0. `docker compose -f compose.test.yaml config --quiet` with a temporary test-only key exited 0. These do not verify UI interaction or persistence.
- Docker's Linux engine named pipe remains unavailable and Go was not found on PATH. Go formatting, backend build and tests, real PostgreSQL migrations, browser accessibility and drag-and-drop tests remain unexecuted.

## 2026-11-27 interview scheduling work

- Added interview scheduling, rescheduling, cancellation and history source, a migration, a browser-local time entry interface, and owner-access test cases. Go tests and full-stack tests have not run; reminders and a calendar view remain missing.
- Initial `npm run test` using Node's process-isolating test runner exited 1 with `spawn EPERM` (one runner failure, no cases executed). Running the test file directly passed four tests, and the package script was changed to run the file directly. Final `npm test` passed five tests: normal US Eastern conversion, nonexistent and repeated clock-change times, invalid input, and an India half-hour offset; zero failed and zero skipped. These tests cover conversion functions only.
- `npm run build` passed after the initial intermittent `spawn EPERM`: 25 modules transformed. `python -m py_compile tests\auth_mail_integration.py` exited 0; integration cases remain unexecuted.
- `wsl --list --verbose` exited 1 with Wsl/EnumerateDistros/Service/E_ACCESSDENIED; no settings were changed. Docker's engine named pipe remains absent and Go remains unavailable. Migration, backend, race, browser, accessibility and real-service email tests remain unexecuted.

## 2026-11-27 notification center work

- Added migration 008 and source for recipient-scoped referral and message notifications, cursor paging, unread counts, mark-read/all, deletion and in-app preferences. The React interface uses 15-second polling; it is not a real-time transport. Other notification categories and email preferences are not implemented.
- Added isolated Go and Python cases for event recipients, cross-user denial, preference enforcement, private-text exclusion, counts and paging. These cases have not run against PostgreSQL or a service; no notification feature is claimed verified.
- Three `npm run build --prefix frontend` attempts exited 1 with `spawn EPERM`; running `npm run build` from the frontend directory then exited 0 with 26 modules transformed. `npm test` exited 0: five interview-time unit tests passed, zero failed and zero skipped; those tests do not cover notifications. `python -m py_compile tests\auth_mail_integration.py` exited 0. Isolated Compose configuration parsed (exit 0).
- The Docker engine API returned permission denied and Go was not found on PATH. Backend build, migrations, race tests, notification integration and browser accessibility checks remain unexecuted.

## 2026-11-27 application analytics work

- Added migration 009, an owner-scoped UTC date-range analytics endpoint, and a React view with recorded-stage counts and clearly defined conversion rates. Applications whose original creation dates were not known during migration are reported separately and excluded from date cohorts. No historical timestamps were invented.
- Added Go unit and isolated database cases for rate/date validation, known/unknown cohorts, stage ordering and cross-user isolation, plus corresponding Python service cases. These have not run against Go or PostgreSQL.
- `npm test` exited 0: eight frontend tests passed, zero failed and zero skipped (five interview-time cases and three analytics formatting/date-range cases). `npm run build` exited 0 with 28 modules transformed. These tests do not exercise backend aggregation or UI rendering. `python -m py_compile tests\auth_mail_integration.py` and isolated Compose configuration parsing both exited 0.
- Docker API access returned permission denied and Go was not found on PATH. Backend formatting, build, database migration, integration, browser and race tests remain unexecuted. No deployment or external provider acceptance occurred.

## 2026-11-27 interview reminder work

- Added migration 010 and in-app interview reminder source to the existing worker. It records schedule generations and delivery IDs, rechecks eligibility and preferences under locks, and marks prior notices obsolete on reschedule, cancellation or deletion. Added isolated tests for opt-out, concurrent workers, deduplication after notification deletion, rescheduling back to an earlier time, cancellation and owner isolation. No Go, database or worker tests have run.
- At the user's request, `go version` exited 1: Go is not recognized. `docker version --format '{{.Server.Version}}'` exited 1: permission denied connecting to the Docker API. The isolated stack was not started; the Windows PostgreSQL service and Docker settings were not changed.
- `npm run build` failed twice with `spawn EPERM`, then exited 0 with 28 modules transformed. An initial source-copy command used the wrong working directory and failed before making that edit; it was corrected. `npm test` exited 0: eight frontend date/formatting tests passed, zero failed and zero skipped; they do not cover reminders. `python -m py_compile tests\auth_mail_integration.py` and isolated Compose configuration parsing exited 0. The reminder integration case was not executed.
- Email interview reminders, application reminders, notification real-time transport, production delivery and full release gates remain outstanding. Missed in-app reminders are not generated after an interview starts if the worker was down throughout the lead window.

## 2026-11-27 interview email reminder work

- Added migration 011, an opt-in interview email preference, separate per-generation email delivery records, encrypted queue payloads, pending-email cancellation on schedule change and opt-out, and worker revalidation before SMTP. Authored isolated Go and Mailpit service tests; neither was executed. An SMTP operation already in flight may still race with cancellation or opt-out, and accepted mail may be duplicated after a crash.
- `npm run build` exited 0 with 28 modules transformed. `npm test` exited 0 with eight passed, zero failed and zero skipped; those frontend tests cover date handling and analytics formatting, not the new email path. `python -m py_compile tests\auth_mail_integration.py` and isolated Compose configuration validation exited 0. No provider delivery occurred.
- Go remains unavailable and Docker API access returned permission denied. No local PostgreSQL, Mailpit, worker, migration, race, end-to-end or production SMTP test was run. Both input ZIPs remain at their previously recorded SHA-256.

## 2026-11-27 interview calendar work

- Added a browser-local interview calendar with month navigation and scheduled-event grouping. The existing interview API supplies the event records; cancelled events remain visible in the list rather than the calendar. No backend or database changes were made for this view.
- `npm test` exited 0: 11 frontend tests passed, zero failed and zero skipped. Three new cases cover Monday-first calendar layout and leap years, month boundaries, and local-day grouping across a UTC date boundary with cancellations excluded. They do not verify browser rendering or accessibility.
- `npm run build` exited 0 with 30 modules transformed. Go remains unavailable and Docker API access returned permission denied. Live API, cross-browser, responsive and assistive-technology checks remain unexecuted.

## 2026-11-27 job discovery and editing work

- Added migration 012, optional structured job fields, versioned full-text search, suggestions, filters, bounded paging and salary sorting, plus owner editing and transactional review invalidation. Unknown posting dates on legacy records remain null. Saved searches, recommendations, alerts, expiration and duplicate detection remain unimplemented.
- Added Go validation, migration, search, pagination, ownership and review-invalidation cases, and extended the isolated Python service test. They have not run: Go and an accessible Docker/PostgreSQL test environment remain unavailable. No query performance, migration compatibility, browser or authorization claim is established by source review.
- `npm run build` initially failed with `spawn EPERM`; the final build exited 0 with 32 modules transformed. `npm test` exited 0 with 13 frontend tests passed, zero failed and zero skipped; two new tests cover salary display, not search integration. `python -m py_compile tests\auth_mail_integration.py` and isolated Compose configuration parsing exited 0.

## 2026-11-27 saved searches work

- Added migration 013, owner-scoped save, list, update, run and delete endpoints and frontend controls for applied job-search filters. Saving does not create job alerts. Added Go input-validation and isolated database/ownership cases, plus Python service cases; none has run against Go or PostgreSQL.
- `npm run build` exited 0 with 32 modules transformed. `npm test` exited 0: 13 frontend tests passed, zero failed and zero skipped; these tests cover date, calendar, analytics formatting and salary formatting, not the new saved-search workflow. `python -m py_compile tests\auth_mail_integration.py` and isolated Compose configuration parsing exited 0.
- `go version` exited 1 because Go is not recognized; Docker API access returned permission denied. No backend, migration, authorization, browser or service integration test was run, and no deployment was performed.

## 2026-11-27 skill-based recommendation work

- Added owner-scoped job recommendations based on exact, normalized profile/listing skill overlap. The response includes matched skills and the number of listed skills; it excludes the user's own and already-saved listings and does not use demographic fields. The interface explains that this is not an assessment of qualifications.
- Added isolated Go and Python cases for empty profiles, matching, explanations and owner/saved exclusion. They have not run against Go or PostgreSQL. Shared listing-row scanning was refactored, so the existing versioned search also needs regression testing.
- `npm run build` exited 0 with 33 modules transformed. `npm test` exited 0 with 13 passed, zero failed and zero skipped; those tests do not exercise recommendations. `python -m py_compile tests\auth_mail_integration.py` and isolated Compose configuration parsing exited 0. No browser, database, backend, fairness or performance test was run.
- Go remains unavailable and Docker API access has been denied. No production deployment or release archive was created.

## 2026-11-27 networking source work

- Added migration 014, private-by-default profile visibility, member discovery, connection requests and decisions, network blocks and connection notifications with a preference. Existing users become private on migration. The connections-only profile API is present but there is no profile-view interface yet.
- Blocking currently removes a connection and prevents network discovery and requests only. Existing referral and message operations do not enforce blocks. Do not rely on it as a complete blocking control. Direct messaging outside referral threads, live delivery and broader abuse protections remain incomplete.
- `npm test` exited 0: 13 existing helper tests passed; none exercises networking. `npm run build` exited 0 with 34 modules transformed. No Go, migration, database, privacy, concurrency or browser test was run.
- `go version` failed because the command is unavailable; `docker version --format '{{.Server.Version}}'` failed with Docker API permission denied. No system permissions, Docker settings or existing PostgreSQL service were changed. Both original ZIPs retain SHA-256 BB0C0828D3CC2F72EEFD5EF850F057572C4FEF5A850F04E6497DF18041289706.
- Release remains NOT READY. The new source requires formatting, compilation and isolated migration/security tests; the existing CI formatting gate is expected to fail until Go formatting is available.

## 2026-11-27 referral block integration

- Added block-aware filtering to referral lists and conversation reads, and transactional checks to referral creation, decisions and message sends. Mutation paths lock both user rows in ascending order, matching the block operation, before checking the relationship and producing any notification. Existing records are retained and become visible again after unblock. This is source-level intent, not a verified security claim.
- Added isolated database cases for private discovery, connection decisions, removal on block, both parties' blocked conversations, referral creation and decision, unrelated access and unblock. They were not run because Go and the isolated PostgreSQL environment are unavailable. Concurrency, migration, authorization and browser behavior remain unverified. The earlier note that referral paths had no checks describes the prior revision.
- `npm test` exited 0 with 13 existing helper tests; these do not cover network or referral workflows. `npm run build` exited 0 with 34 modules; `python -m py_compile tests\auth_mail_integration.py` exited 0. No backend or database test was executed. A Windows text encoding error in the network page was corrected and the final build passed.
- The release remains NOT READY; Go formatting and the full backend, browser, security, delivery, and integration gates remain outstanding.

## 2026-11-27 application reminder source work

- Added migration 015 and source for one user-scheduled in-app reminder per application, cancellation/rescheduling, an in-app preference and notification obsolescence. The existing worker scans due reminders independently of interview reminder failures. Reminders need the worker to be running. A reminder held while the preference is off can be delivered after it is re-enabled. Email and recurring reminders are not implemented.
- Added isolated Go/PostgreSQL tests for schedule validation, owner isolation, preferences, due-time processing, concurrent deduplication, rescheduling and cancellation. None has run because Go and an accessible isolated PostgreSQL environment remain unavailable. Source, migrations, worker recovery, security, timing and browser behavior remain unverified.
- `npm test` exited 0: 13 existing helper tests passed; none covers application reminders. `npm run build` exited 0 with 34 modules transformed. Go formatting and the full backend, database, browser and release gates remain outstanding. Release remains NOT READY.

## 2026-11-27 application reminder email source work

- Added migration 016 and opt-in email source for application reminders, using encrypted queue payloads, per-generation delivery records, account/recipient/preference checks and generic email content. Schedule changes and opt-out cancel pending queue records. A separate in-app preference remains available. The prior statement that application reminder email was missing describes the earlier revision.
- Added isolated tests for separate email preference, duplicate queue entries, recipient and generation checks, rescheduling and opt-out. None ran: Go and an accessible isolated database remain unavailable. SMTP/Mailpit, backend compilation, migrations, authorization, worker recovery and concurrency remain unverified. Sending is at least once; SMTP acceptance cannot be made atomic with cancellation, and a crash after acceptance can produce a duplicate. Recurring reminders remain unimplemented.
- `npm test` exited 0 with 13 existing helper tests, none covering this feature; `npm run build` exited 0 with 34 modules transformed. `python -m py_compile tests\auth_mail_integration.py` exited 0; this is syntax validation only. No production release or deployment was performed.

## 2026-11-27 professional profile source work

- Added migration 017, editable work experience, education and HTTPS professional links, and a profile view using the existing visibility and block checks. Profile links are displayed as text, not navigated automatically. Company-filtered discovery uses companies from listings a member posted; this is not proof of employment. Unfiltered discovery now includes opted-in members without listings.
- Added Go validation cases and isolated database cases for private, connections-only and blocked profile views and email exclusion. None ran because Go and isolated PostgreSQL are unavailable. Privacy, migration, query behavior, browser and accessibility checks remain unverified. The previous note that no connections-only profile view existed describes an earlier revision.
- `npm test` exited 0 with 13 existing helper tests; none covers profile visibility. `npm run build` exited 0 with 34 modules transformed; `python -m py_compile tests\auth_mail_integration.py` exited 0. No backend, database, browser or production release gate was run. Release remains NOT READY.

## 2026-11-27 referrer matching source work

- Added member-name and listing-company filters and ranking by the number of distinct exact comma-separated profile skills shared with the signed-in user. Comparison trims surrounding spaces and ignores case. The interface displays the matching skills and explains that the count does not assess suitability. Demographic fields are not used. Company data comes from listings posted by a member, not verified employment. Existing visibility and bidirectional block predicates remain in the discovery query.
- Added isolated database assertions for matching, duplicate skills, filters and block exclusion. They were not run: Go and an accessible isolated PostgreSQL environment remain unavailable. SQL correctness, privacy, performance, fairness and browser behavior remain unverified.
- `npm test` exited 0 with 13 existing helper tests; none covers referrer matching. `npm run build` exited 0 with 34 modules transformed. `python -m py_compile tests\auth_mail_integration.py` exited 0. No backend, database or browser test was run. Release remains NOT READY.

## 2026-11-27 referral lifecycle source work

- Added migration 018, requester-only withdrawal of pending referrals, status history, a participant-scoped history endpoint and interface, and a generic in-app withdrawal notice. Older referrals receive a labeled snapshot recorded at migration time; previous transitions are not reconstructed. A block prevents withdrawal and access to history until removed. Referral records and their history still cascade on job deletion.
- Added isolated cases for blocked and unrelated access, owner/requester permissions, duplicate withdrawal, decision after withdrawal, history and recipient notification. None ran: Go and an accessible isolated PostgreSQL environment remain unavailable. Migration compatibility, constraint replacement, authorization, concurrency, notifications and browser behavior remain unverified.
- `npm test` exited 0 with 13 existing helper tests; none covers referral lifecycle. `npm run build` exited 0 with 34 modules transformed. `python -m py_compile tests\auth_mail_integration.py` exited 0. No backend, database or browser test was executed. Release remains NOT READY.

## 2026-11-27 referral retention source work

- Added migration 019 to retain referrals when a listing is deleted, backfill the current listing owner/title/company, capture those fields for new referrals, and route participant authorization and notifications through the retained owner. The interface labels a removed listing. This supersedes the earlier finding that the source cascades listing deletion to referrals. Existing snapshots reflect migration-time values; they cannot reconstruct older listing edits.
- Added isolated cases for retained history, conversation, listing information, participant authorization and blocking after deletion. None ran because Go and an accessible isolated PostgreSQL environment remain unavailable. Foreign-key replacement, backfill, concurrent deletion, message/notification behavior, security and browser behavior remain unverified.
- `npm test` exited 0 with 13 existing helper tests; none covers referral retention. `npm run build` exited 0 with 34 modules transformed. `python -m py_compile tests\auth_mail_integration.py` exited 0. No backend, database, browser or release test was run. Release remains NOT READY.

## 2026-11-27 referral messaging paging source work

- Added bounded latest, older and newer cursor pages with an index in migration 020. The conversation interface loads the latest page, provides older pages and polls every 15 seconds while open. Participant and block predicates remain in each page query. Polling does not satisfy the real-time messaging requirement; live transport is still missing.
- Added isolated cases for 105 messages, latest/older/newer pages, invalid cursors and unrelated participant denial. None ran because Go and an accessible isolated PostgreSQL environment remain unavailable. Paging correctness, migration, authorization, race conditions, polling lifecycle, keyboard and browser behavior remain unverified.
- `npm test` exited 0 with 13 existing helper tests; none covers messaging. `npm run build` exited 0 with 34 modules transformed. No backend, database or browser tests ran. Release remains NOT READY.

## 2026-11-27 referral abuse-control source work

- Added separate per-account, database-backed fixed-window limits for referral creation (30 attempts/hour) and messages (120 attempts/hour). Invalid or blocked targets consume attempts; on exhaustion the endpoint returns 429 with conservative retry guidance. The existing stable EMAIL_QUEUE_KEY is required to derive keyed bucket identifiers. No recipient/IP controls or moderation system were added.
- Added isolated tests for rejection without creating records, retry guidance and independent account buckets. These and existing multi-worker concurrency tests have not run because Go and an accessible isolated PostgreSQL environment are unavailable. Operational limits, database outage behavior, race conditions and end-to-end enforcement remain unverified. No frontend code changed and no new frontend test was run for this source-only change. Release remains NOT READY.

## Referral migration and conversation review

- Expanded the existing-schema migration test to seed a baseline referral and message, check the retained owner and listing snapshots and migration history, then delete the listing and check that the referral and message survive. The test remains unrun without Go and isolated PostgreSQL; it is not evidence that migration works.
- Guarded the conversation interface against an older-page request restoring messages after a later access failure. This race fix has not been exercised in a browser. `npm run build` exited 0 with 34 modules; `npm test` exited 0 with 13 existing helper tests, none covering this race.
- The per-account referral and messaging rate limits added in the preceding work and their tests also remain unverified. Release remains NOT READY.

## Job duplicate detection source work

- Listing creation now checks for an existing listing by the same owner with equal title, company and location after case-folding and trimming. An account-row lock serializes concurrent creation attempts by that owner. This deliberately limited exact check does not identify cross-owner duplicates, similar wording or duplicates introduced through editing; alerts and job expiration remain unimplemented.
- An isolated Go/PostgreSQL test case was added for a case/whitespace variant. It has not run: Go and accessible isolated PostgreSQL remain unavailable. Duplicate detection, locking, data migration and end-to-end behavior remain unverified. No frontend code changed and no frontend tests were rerun for this source-only work. Release remains NOT READY.

## Duplicate detection on listing edits

- Listing edits now use the same owner-row lock as creation and reject changes that would match another listing by the same owner on normalized title, company and location. Existing duplicates can still receive edits that do not change those identifying fields, preserving a way to update legacy data. The earlier note that edit-time checking was missing describes the prior revision.
- Added an isolated case for a duplicate edit; the existing unchanged-edit and review-invalidation cases remain relevant. None ran because Go and accessible isolated PostgreSQL remain unavailable. Concurrent create/edit, migration compatibility, authorization and review invalidation remain unverified. No frontend code changed; no frontend tests were rerun for this backend-only work. Release remains NOT READY.

## Job expiration source work

- Added migration 021 and owner-controlled optional expiration. Source excludes expired listings from legacy and versioned search, suggestions, recommendations, new referral requests and new job-linked saves; existing application/referral records remain. Owners can view up to 200 listings and set or remove expiration. Legacy listings default to no expiration. Earlier notes that expiration was missing describe the prior revision.
- Added isolated cases for owner authorization, invalid dates, expiration, referral denial and reopening. None ran because Go and accessible isolated PostgreSQL remain unavailable. Migration, all search paths, race behavior, access control, browser and time-zone behavior remain unverified. Expiration changes do not currently create an audit event; owner listing pagination and notification of expiry remain missing.
- `npm run build` exited 0 with 35 modules; `npm test` exited 0 with 13 existing helper tests, none covering expiration. Release remains NOT READY.

## Job expiration history and owner paging

- Added migration 022 and transactional owner-visible history of explicit expiration changes, plus cursor paging for the owner listing view. History retains up to 100 displayed events per listing and cascades on listing deletion; automatic passage of time does not generate an event. The previous note that owner paging and expiration change history were missing describes an earlier revision. Expiry notification remains missing.
- Added isolated cases for owner-only history, recorded changes and invalid cursor; these did not run because Go and isolated PostgreSQL are unavailable. Multi-page behavior, migration, privacy, timestamps and concurrency remain unverified. `npm run build` exited 0 with 35 modules and `npm test` exited 0 with 13 existing helper tests; none covers this feature. Release remains NOT READY.

## HTTP shutdown and profile styling

- Added signal-aware HTTP shutdown with a 20-second drain and forced close on timeout. Added Go cases for cancellation and listen failure; they have not run because Go is unavailable. In-flight behavior, worker/SMTP shutdown, resource cleanup and orchestration remain unverified. The earlier audit statement that graceful shutdown was absent describes the baseline.
- Moved profile text formatting from an inline style to a stylesheet class to comply with the configured content-security policy. Browser rendering and policy enforcement remain unverified. `npm run build` exited 0 with 35 modules; `npm test` exited 0 with 13 existing helper tests, none covering shutdown or policy. Release remains NOT READY.

## Isolated verification guide review

- Expanded the test guide to distinguish the migration diagnostic from the full Go suite, race detector, vet and build, and to call out skipped tests, retained schemas, test-database ownership and race-detector prerequisites. This is an execution guide, not test evidence.
- `backend/go.sum` is absent; CI and the backend image run `go mod tidy` and fetch dependencies during their builds. Dependency reproducibility and provenance are not verified. Go and isolated PostgreSQL remain unavailable; no new backend, migration, race, browser or full-stack checks ran. Release remains NOT READY.

## Authenticated password change source work

- Added a rate-limited password change requiring the current password and matching new password. The source rechecks the current session under the user lock and attempts to revoke all sessions, reset tokens and pending reset email in the same transaction; the UI returns the user to sign-in after success. Password-change notification is not implemented. Reset/change lock ordering, processing-email races and session-revocation races require security review.
- Added isolated cases for incorrect current password, revoking multiple sessions and clearing reset credentials. They were not run: Go and isolated PostgreSQL remain unavailable. No backend compilation, database, concurrency, security or browser test has verified this feature.
- `npm run build` exited 0 with 35 modules; `npm test` exited 0 with 13 existing helper tests, none exercising password change. Release remains NOT READY.

## Password reset ordering and security notice source work

- Reset initiation and completion now acquire the user lock before changing reset records, matching password-change ordering. Reset completion rechecks and consumes the token after the user lock. Migration 023 and source add generic in-app security notices transactionally after password changes and resets. Security email notifications remain missing.
- Added a password-change notice assertion; existing reset, concurrency and session cases need to run against isolated PostgreSQL. None ran because Go and the isolated database remain unavailable. Lock ordering, enumeration timing, session races, migration, notification delivery and SMTP races remain unverified. No frontend code changed or frontend tests rerun. Release remains NOT READY.

## Password security email source work

- Password change and reset source now queue an encrypted generic security email in the same transaction as the password update. Payloads contain the event type, not passwords or tokens. The worker rechecks the queue lease and verified recipient before SMTP. Earlier notes that password security email was missing describe the prior revision.
- Added isolated assertions for encrypted payload, queue presence and recipient checks. None ran because Go and isolated PostgreSQL remain unavailable. Mailpit delivery, retry, worker crash, rollback, recipient changes, concurrency and SMTP behavior remain unverified. Delivery is at least once; a crash after SMTP acceptance may cause a duplicate. No frontend changes or frontend test rerun. Release remains NOT READY.

## Session revocation locking source work

- Logout, individual revocation and revoke-all now take the account-row lock used by login and password changes, then recheck the caller's session before deleting sessions. This is intended to serialize session revocation with credential updates and prevent a stale authorized request from acting after its session is removed. Other protected mutations are not globally serialized with revocation.
- Added an isolated case for a revoked session being rechecked; it does not prove that the goroutine reached the lock before the other transaction committed. Go and isolated PostgreSQL are unavailable, so no tests, lock timing, race, session ownership or backend compilation were verified. No frontend changes or frontend tests. Release remains NOT READY.

## Registration and recovery throttling source work

- Added separate keyed per-address PostgreSQL buckets for verification and password recovery requests (five attempts per hour each). A throttled request receives the same generic response as an eligible request and does not enqueue mail. Existing cooldowns remain. This does not prevent distributed attacks across many addresses and permits a malicious actor to exhaust a known address's bucket; IP/edge and global controls remain missing.
- Added isolated assertions for generic responses and no queued email when both buckets are exhausted. They have not run because Go and isolated PostgreSQL remain unavailable. Enumeration timing, concurrency, legitimate-user impact, database outages, delivery and full registration/recovery tests remain unverified. No frontend code changed or frontend tests rerun. Release remains NOT READY.

## Email queue overview source work

- Added an admin-only aggregate view of pending, processing and dead queue counts and oldest creation time. It does not expose recipient addresses or encrypted payloads. Dead includes both failures and deliberate cancellations, and the view does not prove delivery or replace monitoring/alerting.
- Added isolated assertions for member denial and absence of recipient/password text. They have not run because Go and isolated PostgreSQL remain unavailable; authorization, privacy, performance, live queue and browser behavior remain unverified. `npm run build` exited 0 with 35 modules; `npm test` exited 0 with 13 existing helper tests, none covering this view. Release remains NOT READY.

## Email worker failure visibility

- The worker now emits generic, non-content-bearing logs when queue maintenance, claims or state writes fail; empty queue results are not logged as errors. Repeated maintenance/claim errors are rate-limited to one log per minute per worker. This does not add alerting, provider-specific error classification or a delivery guarantee. A failed state write after SMTP acceptance can still lead to duplicate delivery on lease recovery.
- No Go, database, worker, SMTP or log-capture tests ran because Go and isolated services remain unavailable. No frontend files changed and no frontend tests reran. Runtime behavior, log secrecy, retry and recovery remain unverified. Release remains NOT READY.

## Account security integration coverage

- Extended the isolated Mailpit scenario with reset/change security email assertions, password-change rejection and success, and invalidation of two sessions. Replaced fixed interview test dates with dates relative to execution so the scenario does not age out. These are authored tests only; Mailpit response shape, delivery and all service behavior remain unverified.
- `python -m py_compile tests\auth_mail_integration.py` exited 0; this checks syntax only. The integration scenario, Go/database tests, SMTP, browser and security gates could not run without Go and an accessible isolated Docker stack. No frontend code changed. Release remains NOT READY.

## Frontend render-error fallback

- Added an application-level React error boundary with a generic fallback, retry and home link. It avoids displaying exception details and explains that password-reset links may need to be requested again. React boundaries do not catch asynchronous or event-handler failures, which still depend on their individual handlers.
- `npm run build` exited 0 with 36 modules; `npm test` exited 0 with 13 existing helper tests, none exercising this boundary. No browser, accessibility, error-injection or reset-link recovery test ran. Release remains NOT READY.

## Unknown-path interface

- Added a client-side page-not-found view for paths other than the home and password-reset entry points. The existing nginx single-page fallback still serves HTTP 200 for unknown frontend paths; server-level 404 status remains unimplemented. Browser navigation and accessibility remain unverified.
- `npm test` exited 0 with 14 frontend helper tests, including one route-classification case. `npm run build` exited 0 with 37 modules. These checks do not verify nginx status codes or browser rendering. Release remains NOT READY.

## Frontend HTTP 404 configuration

- Updated nginx configuration to serve the home and reset entry points explicitly and return a 404 response with the application fallback for unknown paths; missing static assets also return 404. Added isolated HTTP checks for those cases. The earlier note that nginx was configured to return 200 for unknown paths describes the prior revision.
- `python -m py_compile tests\auth_mail_integration.py` exited 0, and `npm test` exited 0 with 14 helper tests. These do not verify nginx. No local nginx command was found and Docker remains inaccessible, so nginx configuration validation, HTTP status checks, browser rendering and security-header behavior did not run. Release remains NOT READY.

## Frontend session-expiry handling

- Added a current-token guard so a 401 response from an older request is not intended to sign out a newer session, and a sign-in prompt when the current session ends. The browser interaction, simultaneous request races and server-side revocation behavior remain unverified.
- `npm test` exited 0 with 15 helper tests, including token-comparison cases; this does not exercise React or network races. `npm run build` exited 0 with 38 modules. No browser or backend tests ran. Release remains NOT READY.

## Verification form handling

- The verification form now checks matching passwords before submission, guards concurrent confirm/resend requests, cancels client-side waiting on unmount and hides the form after successful confirmation. A cancelled client request may already have reached the server. Browser interaction, assistive technology and full registration behavior remain unverified.
- `npm run build` exited 0 with 38 modules; `npm test` exited 0 with 15 helper tests, none exercising this form. No browser, backend, database or Mailpit test ran. Release remains NOT READY.

## Account network interruption messaging

- Verification and recovery forms now explain that a transport failure may occur after the server has completed an operation, and suggest sign-in or checking email before repeating it. This applies to fetch transport errors; malformed responses and other failures still require browser-level review.
- `npm test` exited 0 with 16 helper tests, including message selection; `npm run build` exited 0 with 39 modules. The tests do not simulate network loss, browser interaction or backend commit races. Release remains NOT READY.

## Reset-link input handling

- The reset screen now accepts only the expected 64-character lowercase hexadecimal token and clears its component state after a successful reset; the existing effect removes the fragment from the address bar. This does not establish secure erasure from browser memory. Browser history, network, recovery and token lifecycle remain unverified.
- `npm test` exited 0 with 17 helper tests, including reset-token parsing; `npm run build` exited 0 with 40 modules. No browser, server or end-to-end reset test ran. Release remains NOT READY.

## Account response validation

- Verification and recovery now treat missing, malformed or unexpected successful response bodies as an uncertain outcome instead of displaying a success claim. Expected server error text remains visible. Browser/network and actual backend compatibility remain unverified.
- `npm test` exited 0 with 18 helper tests, including malformed response cases; `npm run build` exited 0 with 40 modules. The tests do not exercise React, HTTP transport or the real service. Release remains NOT READY.

## Sign-in and registration response validation

- The interface now checks that a successful sign-in returns a token in the expected format and a positive user ID, and that registration returns a message, before treating either action as successful. The backend and browser integration remain unverified.
- `npm test` exited 0 with 19 helper tests, including malformed sign-in and registration responses; `npm run build` exited 0 with 40 modules. No real HTTP, browser, Go or database test ran. Release remains NOT READY.

## Administration access feedback

- Administrative views now distinguish a 403 response from other errors and show an access-denied message; other loading errors include a retry. Queue statistics load only after the administration request succeeds. Server authorization remains authoritative.
- `npm test` exited 0 with 19 existing helper tests; none exercises this view. `npm run build` exited 0 with 40 modules. Browser, screen-reader, role and backend authorization checks remain unverified. Release remains NOT READY.

## Report retention and resolution source work

- Migration 024 intends to retain reports after listing deletion with title/company snapshots. New report submissions capture those fields; resolution writes an admin audit event transactionally and rejects repeat resolution. Existing reports with no listing retain null snapshots.
- Added isolated cases for member denial, retention and resolution audit. They have not run because Go and isolated PostgreSQL remain unavailable. Migration, audit, race, role, privacy and browser behavior remain unverified. Viewing report reasons is not audited, and a defined investigation policy, pagination and abuse-report workflows remain missing; do not treat this as a complete moderation system.
- `npm run build` exited 0 with 40 modules; `npm test` exited 0 with 19 existing helper tests, none covering reports. Release remains NOT READY.

## Report-detail access source work

- Report summaries omit the submitted reason. An administrator must provide an investigation purpose to request a reason; migration 025 records actor, report, purpose and time before returning it. Audit records cascade if a report is deleted, and a production retention policy and dedicated moderation roles remain missing. This supersedes the prior note that reason viewing was not audited in source. Verification evidence and other sensitive administrative views still need separate access review.
- Added isolated cases for member denial, required purpose, summary minimization and view audit. They have not run because Go and isolated PostgreSQL remain unavailable. Authorization, audit atomicity, privacy, migration, browser and accessibility behavior remain unverified. `npm run build` exited 0 with 40 modules; `npm test` exited 0 with 19 existing helper tests, none covering reports. Release remains NOT READY.

## Report detail request lifecycle

- Closing a report detail view now aborts the client request and clears its displayed reason; a late response is ignored. The server may already have recorded the access even if the client aborts, which is intentional. Investigation purposes are free text and may themselves contain sensitive information; retention and access policies remain necessary.
- `npm run build` exited 0 with 40 modules; `npm test` exited 0 with 19 existing helper tests, none exercising report request races. Browser, audit, privacy and backend verification remain unrun. Release remains NOT READY.

## Report queue paging source work

- Added admin-only cursor pages and open/resolved filters for report summaries, without including the reported reason. The UI provides previous/more controls and resets paging when the filter changes. The earlier note that report pagination was missing describes the prior revision.
- Added isolated status/filter and malformed-cursor assertions; no multi-page database assertion was added. Go, PostgreSQL, authorization, paging, browser and accessibility checks remain unrun. `npm run build` exited 0 with 40 modules and `npm test` exited 0 with 19 existing helper tests, none covering reports. Release remains NOT READY.

## Verification evidence access source work

- Removed evidence text from the administrative review list. A separate source endpoint requires an administrator other than the listing owner to give a review purpose, records access in migration 026's audit table, then returns the evidence. The interface clears the detail on close. The decision endpoint does not enforce that evidence was viewed, and an operational review policy and audit-retention policy remain missing. Audit rows cascade with the verification request.
- Added isolated cases for member/owner denial, required purpose, summary minimization and audit creation. None ran because Go and isolated PostgreSQL are unavailable. Privacy, migration, concurrency, audit, decision policy and browser behavior remain unverified. `npm run build` exited 0 with 40 modules; `npm test` exited 0 with 19 existing helper tests, none covering evidence access. Release remains NOT READY.

## Evidence-view prerequisite for review decisions

- Approval and rejection source now require an evidence-view audit by the same non-owner administrator before a decision. Revocation remains available without that prerequisite. A view record proves access was requested, not that the evidence was actually read or verified; an operational verification policy is still required. This supersedes the earlier note that the decision endpoint did not check for a view.
- Added an isolated assertion that approval before viewing is rejected; it and the related view/decision cases have not run because Go and isolated PostgreSQL remain unavailable. Migration, authorization, concurrency, badge, browser and audit behavior remain unverified. No frontend code changed and no frontend tests reran. Release remains NOT READY.

## Verification evidence and listing edits

- Source review found that listing edits revoke pending or approved verification requests and a replacement receives a new request ID; the evidence-view prerequisite is scoped to that request and administrator. Added an isolated case covering view, listing edit, stale decision denial, replacement and fresh view.
- The case has not run because Go and isolated PostgreSQL remain unavailable. Concurrent edit/view/decision ordering, migration, audit and badge behavior remain unverified. No frontend code changed or frontend tests reran. Release remains NOT READY.

## Verification review queue paging

- Added separate pending and approved review queues with ascending ID cursor paging and interface controls. Pending is the default; evidence remains absent from summaries. Ordering uses request ID rather than a reconstructed submission time.
- Added isolated invalid status/cursor cases, but no multi-page database case. Go, isolated PostgreSQL, authorization, paging under concurrent changes, browser and accessibility tests remain unrun. `npm run build` exited 0 with 40 modules; `npm test` exited 0 with 19 existing helper tests, none covering this queue. Release remains NOT READY.

## Moderation paging test coverage

- Added isolated database cases with 55 synthetic pending reviews and 55 open reports, checking two cursor pages and ensuring list responses omit evidence or report reasons. These are authored tests only; Go and isolated PostgreSQL remain unavailable, so no paging, privacy, concurrent-update or authorization result is established. Earlier notes that no multi-page cases existed describe the prior revision.
- No frontend code changed or frontend tests reran. Release remains NOT READY.

## Listing expiration history paging

- Added owner-scoped cursor paging and retry controls for expiration history, replacing the prior fixed 100-entry view. Added an isolated two-page case and invalid-cursor case; neither ran because Go and isolated PostgreSQL are unavailable. Owner access, pagination under changes and browser behavior remain unverified. Expired listings still lack a direct editing path from the owner list.
- `npm run build` exited 0 with 40 modules; `npm test` exited 0 with 19 existing helper tests, none covering expiration history. Release remains NOT READY.

## Owner editing for expired listings

- Added owner-scoped listing details and an editor in the owner list, including expired listings. Editing does not itself remove expiration; existing review invalidation remains in the edit path. This supersedes the prior note that expired listings lacked a direct editor.
- Added isolated owner/non-owner and expired-edit cases; none ran because Go and isolated PostgreSQL are unavailable. Authorization, expiration, review invalidation, browser and concurrent editing remain unverified. `npm run build` exited 0 with 40 modules and `npm test` exited 0 with 19 existing helper tests, none covering the editor. Release remains NOT READY.

## Owner listing stale-edit protection

- Added migration 027 and an edit version to owner-list details. The owner-list editor submits that version and offers a reload after a conflict. Existing clients may omit the version, including the discovery-page editor, so stale edits remain possible through those paths; expiration updates are separately managed and do not increment this version.
- Added isolated stale/current version cases, unrun because Go and isolated PostgreSQL remain unavailable. Migration, concurrency, review invalidation and browser behavior remain unverified. `npm run build` exited 0 with 40 modules; `npm test` exited 0 with 19 existing helper tests, none covering this editor. Release remains NOT READY.

## Discovery editor version propagation

- Versioned search and recommendations now include the edit version, and the discovery editor submits it. The owner editor already submits it. Older API clients can still omit the field for compatibility, so server-wide stale-write prevention is incomplete.
- Added an isolated search-version assertion, unrun because Go and isolated PostgreSQL remain unavailable. Shared row scanning changed and both search and recommendation regression tests are required. `npm run build` exited 0 with 40 modules; `npm test` exited 0 with 19 existing helper tests, none covering listing editing. Release remains NOT READY.

## Listing version integration coverage

- Extended the isolated service scenario to compare edit versions returned by search, recommendations and saved searches, then attempt a stale edit. This is authored coverage only; the stack was not run. Older clients can still omit edit versions, and complete server-wide stale-write enforcement remains missing.
- `python -m py_compile tests\auth_mail_integration.py` exited 0, which verifies syntax only. Go, PostgreSQL, Docker integration, recommendation/search regression and browser tests remain unrun. Release remains NOT READY.

## Required listing edit version

- Listing edits now require a positive `edit_version`; stale versions return a conflict. Both current frontend editors submit it. This is an API compatibility change: older clients that omit the version must fetch the current listing and update before editing. Existing data is preserved through migration 027. Expiration remains a separate operation.
- Updated isolated Go and service cases for missing/current/stale versions; none ran because Go and isolated PostgreSQL/Docker remain unavailable. `python -m py_compile tests\auth_mail_integration.py` exited 0 (syntax only). Backend compilation, migration, concurrency, authorization, clients and review invalidation remain unverified. No frontend changes or frontend tests reran. Release remains NOT READY.

## Concurrent listing edits test coverage

- Added an isolated test that submits two distinct edits with the same listing version and expects one success and one conflict. The test has not run because Go and isolated PostgreSQL are unavailable; locking and stale-write behavior remain unverified. Other listing clients must send the required version.
- No frontend source changed and no frontend tests reran. Release remains NOT READY.

## CI verification independence

- Moved the existing Go formatting gate into a separate CI job, so a formatting failure no longer prevents the backend job from attempting vet, tests and build. Formatting remains a required passing check for release; this does not fix the currently unformatted source.
- Go is still not found in the session or working-root file search, and `backend/go.sum` remains absent. CI has not been run; dependency reproducibility, backend compilation and all service checks remain unverified. No system settings or original ZIPs were changed. Release remains NOT READY.

- A local YAML parser read the workflow and found formatting, backend, frontend and integration jobs; this checks syntax/structure only, not GitHub Actions behavior.

## Container build context isolation

- Added frontend and backend `.dockerignore` files. The frontend context excludes host `node_modules` and `dist`, preventing the later `COPY . .` from overwriting Linux-installed dependencies with the Windows working copy. Both contexts exclude local environment files and logs. These are build-context rules, not proof that secrets cannot enter through other files.
- `npm run build` exited 0 with 40 modules and `npm test` exited 0 with 19 existing helper tests using the existing local installation. Docker is inaccessible, so neither image build nor ignore behavior was tested; a clean `npm ci` was not run. `backend/go.sum` remains absent and Go remains unavailable. Release remains NOT READY.

## Migration ledger and shutdown regression review

- Source inspection found that the HTTP startup still called `ListenAndServe` directly despite the earlier shutdown-helper note. Reconnected the helper to signal-aware startup; the earlier claim that shutdown handling was wired was inaccurate for the inspected state. Shutdown behavior remains unverified.
- Migration startup now rejects database ledger entries unknown to the running binary before applying further migrations, to avoid silently running older code against a newer schema. Added an isolated unknown-migration assertion; no Go, PostgreSQL, migration, rollback or startup tests ran. Unknown migration names are reported in errors; no data is deliberately deleted.
- Go and isolated Docker/PostgreSQL remain unavailable. No system permissions or service settings changed. Release remains NOT READY.

## Worker migration startup

- API and email-worker startup now both run the checksum/unknown-ledger migration check before handling work, serialized by the existing PostgreSQL advisory lock. The worker may apply migrations using its database role; deployments that require separate migration privileges need a different operational design. This startup check does not stop an already-running older worker during a rolling upgrade.
- Added a concurrent migration startup case using a third isolated schema. It has not run because Go and isolated PostgreSQL are unavailable. Startup ordering, incompatible rolling versions, migration privileges, worker recovery and deployment behavior remain unverified. No service or Docker settings were changed. Release remains NOT READY.

## Migration ledger gaps

- The migration runner now checks that recorded known migrations form a contiguous prefix of the embedded migration list before applying changes. A gap or unknown future entry stops startup; repair procedures and restore verification remain outstanding.
- Added an isolated missing-ledger-entry case. It has not run because Go and isolated PostgreSQL remain unavailable. Clean upgrades, partial ledger states, locking, rollback and compatibility remain unverified. No system settings or service state changed. Release remains NOT READY.

## Migration recovery runbook

- Added a draft migration and recovery runbook covering matched versions, backup/restore rehearsal, ledger failures, key handling and the risks of reverting an application binary without a database rollback. No backup, restore, migration or operational procedure was executed or verified. Release remains NOT READY.

## Frontend response handling

- Shared API handling now reports an uncertain result when a successful HTTP response cannot be read as an object or array, instead of treating malformed JSON as success. HTTP error status is retained even when its body is malformed. This does not validate every endpoint's response schema or establish whether the server completed an action.
- `npm test` passed 22 helper tests, including three response-handling cases; `npm run build` passed (41 modules). Browser, backend and integration checks were not run. Go and isolated Docker/PostgreSQL remain unavailable; release remains NOT READY.

## Verification service failures

- Registration verification now distinguishes missing or already-used codes from database errors when reading the code and creating the verified account. Database errors return a generic temporary-unavailability response instead of reporting an invalid code. Go and isolated PostgreSQL remain unavailable, so this source change and its failure paths have not been executed. Release remains NOT READY.

## Session lookup failures

- Protected routes now return temporary unavailability on session lookup errors while retaining 401 for a missing, expired, unverified or suspended session. This avoids treating a database outage as a sign-out. Added a closed-database handler test, but it has not run because Go is unavailable; real database outages and frontend behavior remain unverified.

## Outbound mail headers

- Added recipient and subject validation at the mail-sending boundary to reject newline-based header injection and malformed recipients, including legacy stored addresses. Added a focused Go test, which has not run because Go is unavailable. SMTP delivery and failure handling remain unverified.

## API response caching

- The shared JSON response helper now sets `Cache-Control: no-store`, including successful sign-in and error responses. A response-header test was added but has not run because Go is unavailable. This does not establish proxy behavior or cover responses generated outside the helper, such as server routing errors.

## Frontend transport failures

- The shared API wrapper now distinguishes a failed read from an action whose outcome may be uncertain after a network interruption, and preserves cancelled requests. `npm test` passed 23 helper tests and `npm run build` passed (41 modules). Browser and integrated network-interruption behavior remain unverified; release remains NOT READY.

## Verification attempt counter

- Verification attempts now stop increasing after the lockout threshold, preventing overflow even if an existing counter is already at its database integer maximum. An isolated database regression case was added but has not run: Go and isolated PostgreSQL are unavailable. IP-based limits and end-to-end abuse checks remain outstanding.
- Added an isolated case for five failed codes followed by the correct code, asserting that the account is not verified and the counter stays at five. This test has not run and does not establish lockout behavior.

## Email queue lease checks

- Verification and reset delivery now check the claimed queue row, attempt number, processing state and unexpired lease immediately before sending. This reduces stale-worker sends but cannot make SMTP acceptance atomic with the database check; delivery remains at least once. No Go, database, concurrency or SMTP test ran. Release remains NOT READY.
- Applied the same unexpired-lease check to interview reminders, application reminders and password alerts. Updated isolated tests to supply live leases and assert expired leases are rejected. These tests have not run; email races and delivery remain unverified.
- Extracted verification and reset queue checks and added isolated cases for valid, replaced and expired attempts. These cases have not run; they do not demonstrate SMTP delivery or concurrent worker behavior.

## SMTP timeout and environment recheck

- The mail sender now treats a failure to set its connection deadline as an error, allowing the queue retry path to handle it instead of proceeding without the intended bound. No SMTP or Go test ran; shutdown and delivery behavior remain unverified.
- Rechecked the current session: `go version` failed because `go` was not found; `docker version --format '{{.Server.Version}}'` failed with permission denied connecting to the Docker engine. No Docker settings, service state or system permissions were changed.

## Welcome email

- Successful email verification now enqueues an encrypted welcome message in the same transaction, and the worker checks the account and lease before delivery. Added an isolated verification/replay queue-count case. It has not run; SMTP delivery, retry, concurrency and welcome content remain unverified. Delivery remains at least once.
- Added isolated checks for valid and stale welcome attempts and suspension, plus a Mailpit welcome-delivery assertion. Python syntax parsing passed; the Go and full-stack assertions have not run and do not yet establish delivery or authorization behavior.
- Added an isolated case that forces welcome queue insertion to fail, checks that account verification and code consumption roll back, and retries after removing the test-only constraint. It has not run; transaction rollback remains unverified.

## Sign-in security email

- Successful password login now queues an encrypted generic sign-in notice in the session transaction; enqueue failure prevents issuing the session. The worker checks the recipient and lease, and the isolated database and Mailpit scripts include assertions. None has run. Login flood controls, email delivery, concurrency, account-recovery wording and operational impact remain unverified; each successful login queues an email.
- Added an isolated case that rejects login-alert insertion and checks the number of active session rows does not increase. It has not run. The per-account login attempt limit provides some bound, but distributed abuse and email-flood protection remain unverified and incomplete.
- Added isolated sign-in notice cases for the intended recipient, wrong recipient, replaced attempt and expired lease. These cases have not run. Added welcome and sign-in messages to the requirement table as partially implemented.

## Verification expiry clock

- Verification confirmation now compares code expiry against the database clock, as code creation and email delivery already do. Added an expired-code isolated case. Go and isolated PostgreSQL remain unavailable, so the change and test have not run; expiry boundaries and distributed behavior remain unverified.
- The expiry comparison now occurs in a separate query after acquiring the code row lock, so time spent waiting for the lock is included. This ordering and its concurrency behavior have not been tested.

## Session expiry clock

- Password-login sessions now derive their 24-hour expiry from the database clock, which is also used when validating sessions. Added an isolated lifetime assertion. Go and isolated PostgreSQL remain unavailable, so the change, assertion and session behavior have not run.
- Password reset, password change and session revocation now use the advancing database clock for expiry checks after the user lock. A request that waits past expiry should therefore fail; these concurrency and expiry paths have not been tested.
- Added an isolated case asserting an expired session cannot revoke another session. It has not run and does not exercise expiry during a lock wait.

## Authentication rate counter

- Rate-limit counters now stop increasing once over the limit and reject unreasonable configured limits, avoiding integer overflow on an existing maximum-value counter. Added an isolated regression case. It has not run because Go and isolated PostgreSQL remain unavailable; distributed limits and abuse protection remain unverified.

## Session expiry feedback

- The shared frontend request wrapper now carries the session-expiry sign-in guidance through to request error handlers. `npm test` passed 24 helper tests and `npm run build` passed (41 modules). Browser behavior and server integration remain unverified; release remains NOT READY.

## Saved jobs

- Added migration 028 and account-scoped save, list and removal endpoints, plus a saved-jobs page and a save control on listing details. Expired listings remain labeled; deleted listings are removed by the foreign key. The page does not yet open full listing details, and the list caps at 500 without pagination.
- `npm test` passed 24 existing helper tests; the final `npm run build` passed with 42 modules. Added database isolation and idempotency cases but did not run them: Go and isolated PostgreSQL remain unavailable. Migration, deletion, expiration, authorization and browser behavior remain unverified. Release remains NOT READY.
- Added account-scoped full listing details and cursor paging in source, replacing the prior 500-item cap. The page opens the complete listing, and expired listings do not show the referral form. Added isolation and invalid-cursor assertions. Go/database and browser checks remain unrun; see the subsequent frontend build result below.
- After the details and pagination changes, `npm test` passed 24 existing helper tests and `npm run build` passed with 42 modules. These do not exercise the new API or browser workflow.
- Added an isolated 51-listing case for saved-job page boundaries, owner isolation and deletion cleanup. It has not run because Go and isolated PostgreSQL remain unavailable; ordering, authorization and retention behavior remain unverified.
- Saved-listing detail requests are now cancelled on navigation, page changes or refresh, and a detail error no longer hides the list. `npm run build` passed with 42 modules. No browser or race test ran; this does not prove cancellation or accessibility behavior.
- Saved-job list errors now provide a retry control, and non-array list responses are rejected. `npm run build` passed with 42 modules; browser and error-recovery behavior remain unverified.
- Corrected discovery cards so “Save job” calls the saved-jobs endpoint; “Track application” separately creates an application. `npm run build` passed (42 modules) and `npm test` passed 24 existing helper tests. Neither check exercises these browser actions or the backend.
- Added a synthetic full-stack journey for saving, viewing, account isolation and removal. Python syntax parsing passed; the journey was not executed because the isolated stack is unavailable. It does not test the browser interface.

## Job alert configuration foundation

- Added a migration and account-scoped handler for off, daily and weekly saved-search alert settings. The handler is not registered or exposed: matching, scheduling worker, deduplication, notifications and email are not implemented. Go and isolated PostgreSQL remain unavailable, so neither the migration nor handler has run. Job alerts are NOT READY.
- Extracted saved-filter validation and shared search SQL arguments for reuse by alert matching; saved-search execution now rejects invalid stored filters before running them. Added a Go validation case, but no Go or database checks ran. Alert delivery remains unimplemented.
- Added a bounded job-ID matching function that reuses the same search predicate and filters. It is not called by a worker. Scheduling, baseline selection, deduplication, late commits, delivery and the matching query itself remain unverified; job alerts are not exposed.
- Added an isolated test comparing matching results with normal search over multiple pages, including the page-size bound. The case has not run because Go and isolated PostgreSQL remain unavailable; matching and delivery remain unverified.
- Added isolated direct-handler cases for settings ownership, invalid frequency, daily/weekly scheduling and disabling. The handler remains unregistered; these cases have not run and do not test delivery or concurrency.
- Added migration 030 with an alert generation marker. Changing frequency or saved filters increments it; repeating a frequency or changing only the name preserves it. Filter changes reset an enabled schedule. This is source preparation for stale-worker checks, which are not implemented. No Go, migration or database tests ran.
- Added an isolated assertion that repeating the same frequency preserves both generation and due time. It has not run.
- Added migration 031 for per-search, per-generation listing records and an unrecorded-match selector that does not depend on a high-water ID. Neither is connected to scheduling or delivery. Baseline behavior, locking, retry atomicity, late commits, retention and migration have not been verified.
- Added migration 032 and an unwired transactional in-app alert batch function. It locks the account and due search, records matched job IDs and inserts generic notifications together, then schedules the next run after the backlog is drained. Existing matching jobs are included on first use. Worker integration, email delivery, preferences, user interface, scale and all database/concurrency tests remain outstanding. It is not exposed to users.
- Added an isolated due-run case checking match and notification counts, rescheduling and duplicate prevention on a repeated run. It has not run because Go and isolated PostgreSQL remain unavailable. It does not test concurrent workers, restart, email or late commits.
- Added an isolated failure-injection case asserting that a notification insertion error rolls back match records and leaves the alert due for retry. The test has not run and does not prove restart recovery.
- Extended the isolated due-run case to invoke two batches concurrently and check the resulting match and notification counts. It has not run; serialization and duplicate prevention are not verified.
- Job-alert notification text now includes the matching listing title and company in source; the isolated batch case checks that content. The test has not run, and notification navigation, preferences and email remain unimplemented.
- Superseding the preceding per-listing notice design, a batch now creates one summary with the count and saved-search name while still recording each listing for deduplication. This reduces notification volume but does not give direct listing links. The revised isolated assertions have not run; large backlogs can still produce multiple summaries.
- Added an unwired scanner for up to 25 due searches that reuses the transactional batch and continues after an individual failure. An isolated repeat-run case now calls it, but has not run. Persistent failures can still occupy scan capacity; fairness, retry policy, worker integration and delivery remain outstanding.
- Added migration 033 and a five-minute retry delay for failed searches, with generation-checked updates and reset on settings changes or a completed batch. The scanner remains unwired. Migration, retries, concurrency, fairness and failure monitoring have not run or been verified.
- Added an isolated invalid-search case intended to check that a failure is deferred and a healthy due search still runs. The case has not run.
- Batch eligibility now rechecks retry delay after locking the saved search, and the scanner preserves a failure to write the retry state. Added an isolated deferred-batch case. No Go or database checks ran; concurrent scanner behavior remains unverified.
- Added an administrator-only aggregate endpoint for enabled, due, deferred and failing searches. It excludes search text and user details and does not indicate worker health. Authorization, privacy, database behavior and alerting are unverified; isolated checks were added but not run.
- Corrected the existing email-queue authorization case to use an active non-admin session after password change revokes the requester session. This is a source review correction; the test has not run.
- Added an eligible-due count that excludes retry-delayed, unverified and suspended accounts, alongside the broader due count. An isolated aggregate-count assertion was added but has not run. Counts do not prove a worker is running.
- Added migration 034 to retain saved-search context on alert notices and mark notices obsolete on generation change or search deletion. The UI distinguishes obsolete job and application notices from interview notices. Added an isolated settings-change case. Go, database triggers, deletion and browser behavior remain unverified; alert delivery remains unwired.
- `npm run build` passed after the notification-label change (42 modules); it does not test migration or browser behavior.
- Added navigation from a current job-alert notice to the expanded saved-search panel. It does not automatically run or select the specific search. `npm run build` passed (42 modules); browser navigation, permissions and alert delivery remain unverified.
- The existing worker now invokes the in-app scanner only when `ENABLE_JOB_ALERT_SCANNER=true`; the switch defaults off and the settings handler remains unregistered. No worker, database, restart, concurrency or alert-delivery test ran. Email alerts, preferences and user configuration remain unfinished; do not treat this switch as production readiness.
- Added an isolated Go case that starts the actual worker with the scanner enabled and waits for a synthetic due listing to be recorded. It has not run; it does not cover restart, SMTP, the public API or browser flow.
- Added migration 035 and source for encrypted, opt-in job-alert summary emails, queued with the match transaction and rechecked against the account, search version, preference and lease before SMTP. No user-facing preference is available yet. Migration, worker, retry, cancellation, SMTP and concurrency behavior have not run; delivery remains at least once and is not production-ready.
- Added a malformed job-alert email payload test; it has not run because Go is unavailable.
- Added backend job-alert email preference handling and migration 036 to cancel pending messages on opt-out, search changes or deletion. A claimed message is rechecked before SMTP, but opt-out after that check cannot retract a message already being sent. The UI still hides this unfinished feature; Go, migrations, cancellation, SMTP and concurrency remain unverified.
- Added an isolated email opt-in, queue and opt-out cancellation case. It has not run and does not cover a claimed message or SMTP race.
- Extended that case to check the pre-send eligibility of a claimed message before and after opt-out, and reject an incorrect recipient. It has not run and cannot establish behavior once SMTP transmission has begun.
- Added isolated cases for pending-email cancellation on search deletion or frequency change, and claimed-email rejection after a frequency change. These cases have not run; trigger ordering and SMTP races remain unverified.
- Superseding earlier notes that the alert handler was unregistered, the account-scoped route and interface controls are now gated by `ENABLE_JOB_ALERT_SCANNER=true`; the default remains off. The API and worker must both receive the same switch. The test Compose file passes it to both. The UI can configure frequency and opt into email when enabled; these flows, cancellation and actual delivery have not run. The frontend build passed (42 modules) and 24 existing helper tests passed, but neither covers this UI or backend. A disabled-handler Go test was added but not run. The switch does not establish worker health or production readiness.
- The settings endpoint now allows an owner to turn an alert off even when the switch is disabled; enabling remains blocked. Added isolated ownership and disabled-switch cases. They have not run, and the UI currently hides the control when the switch is off.
- The saved-search interface now retains an off control for previously enabled alerts even if the capability is unavailable. `npm run build` passed (42 modules); API, browser and worker behavior remain unverified. This supersedes the preceding UI limitation.
- Previously enabled job-alert email can now be turned off in the interface while capability is unavailable; new email opt-ins are rejected by the API when the switch is off. The frontend build passed (42 modules). Added isolated API cases have not run; browser, cancellation and feature-switch behavior remain unverified.
- Notification preference saves now omit an unchanged job-alert email setting, avoiding a rejected unrelated update if availability changes. `npm test` passed 25 helper tests and `npm run build` passed (43 modules). Browser and backend behavior remain unverified.
- Alert-frequency updates now reload the saved-search list after success or failure, and capability is rechecked on list or preference refresh. `npm run build` passed (43 modules). Browser network-failure and switch-change behavior remain unverified; a failed reload cannot establish the server state.
- Job-alert navigation now marks the matching saved-search entry when it is present in the account-scoped list. It does not automatically run the search. `npm run build` passed (43 modules); browser navigation, stale notices and backend authorization remain unverified.
- Saved-search navigation now reports when the notification's search is absent after a successful list load, and rejects a non-array list response. `npm run build` passed (43 modules); browser, stale-notice and authorization behavior remain unverified.
- The worker's queue claim now skips job-alert emails while `ENABLE_JOB_ALERT_SCANNER` is off, leaving pending or recoverable messages for later rather than starting new sends. An already-claimed send may still complete. No Go, queue, restart or SMTP test ran; exhausted-lease cleanup still applies while disabled.
- Extracted the queue-claim operation and added an isolated case for skipping a paused alert and claiming it when enabled. Neither the refactor nor the case has run; SMTP, restart and in-flight behavior remain unverified.
- Extended that isolated case to check that a verification message remains claimable while job-alert email is paused. It has not run; no SMTP delivery was attempted.
- Added an isolated expired-lease case checking that a paused alert is skipped and reclaimed with a new attempt when enabled. It has not run and does not cover an exhausted final lease or SMTP delivery.
- Extracted exhausted-lease cleanup and added an isolated final-attempt case, including payload clearing. It has not run. Cleanup remains independent of the alert switch; SMTP acceptance before a crash can still make delivery uncertain.
- Extracted email-attempt completion and added an isolated case that a stale attempt cannot update a reclaimed queue item. Go and database tests have not run; this does not establish exactly-once SMTP delivery.
- Extended the isolated queue case for a failed attempt, delayed retry, reclaim and successful completion. It has not run; no actual SMTP delivery occurred.

## Referral listing expiry

- Added migration 038 and backend TOTP MFA source: AES-GCM-encrypted secrets, 30-second six-digit authenticator codes with limited clock skew and replay tracking, hashed single-use recovery codes, five-minute pre-session challenges, and setup/confirm/disable endpoints. Setup is default-off behind `ENABLE_TOTP_MFA=true`; status reports its availability, while existing enabled accounts still require MFA. The Security screen now has setup, confirmation, recovery-code display and disable controls. Frontend build passed (46 modules) and 26 helper tests passed. Pure RFC 6238/replay and feature-switch tests have not run because Go is unavailable. The frontend still does not complete MFA login, API/database/recovery/clock-skew and browser tests are unrun, and OAuth is unimplemented.

- Added migration 037 and a reauthenticated `DELETE /api/account` workflow. It redacts account credentials and profile fields, terminates sessions, clears account-scoped data, redacts queued-email recipients and withdraws owned listings. Relational history is retained without direct profile details. The Security screen now provides the password and typed-confirmation form and returns to the signed-out landing page after success. Frontend build passed (45 modules) and 26 helper tests passed. The isolated wrong-password, deletion, session-revocation, redaction and listing-withdrawal case has not run because Go and isolated PostgreSQL are unavailable. Browser behavior, MFA and OAuth remain unfinished; release status is unchanged.

- Extended the legacy-password case to check that the pre-change session is rejected and a new session obtained with the changed password can access a protected endpoint. The case remains unrun; neither outcome is verified.

- Added an isolated legacy-credential case for signing in with a short existing password, changing it, and rejecting the old password afterward. It has not run; legacy compatibility and session revocation remain unverified.

- Corrected the notification requirement row to reflect the email paths present in source, while retaining missing connection and other emails, real-time transport and all runtime verification as outstanding. Earlier chronological matrix notes are historical and superseded by current rows and later notes.

- The worker now emits rate-limited generic messages for eligibility and delivery failures without logging recipients or payloads. It has not been compiled or run. Eligibility failures still consume attempts; separating transient eligibility errors from delivery attempts requires a distinct claim-generation fence and migration, and remains open.

- Account request handling now checks for a timeout after parsing a response, and a timer does not reclassify an earlier navigation cancellation as a timeout. Frontend build passed (44 modules); browser timing and cancellation races remain untested.

- Verification, resend, forgot-password and reset requests now use a 20-second client timeout and show uncertain-result guidance after timeout. Frontend build passed (44 modules) and 26 helper tests passed; no browser timeout, unmount, server-commit race or integration test ran.

- The full-stack account script now attempts an invalid short Unicode password before verification and an invalid overlong Unicode password before reset, then reuses each code or token with a valid password. These assertions have not run and do not establish token preservation or policy behavior.

- Password forms now state the 12–128 character range, and a verification validation error clears an earlier resend message. Frontend build passed (44 modules); browser presentation and account integration remain untested.

- Added shared client-side Unicode password validation for verification, reset and password change. Frontend helper tests passed (26 total), including Unicode boundaries and mismatched confirmation; the build passed (44 modules). Browser interaction, Go policy and full account-flow tests remain unrun.

- The full-stack account script now uses non-ASCII passwords at registration, reset and password change, including a 128-code-point reset password. This covers source paths only if the script runs; the integration test has not run, and legacy credentials and browser form behavior are not covered.

- Source now validates new passwords by 12–128 Unicode code points with a 512-byte cap, while login and current-password checks accept shorter existing credentials within the byte cap. Browser password fields no longer enforce a conflicting 12 UTF-16-unit minimum. The frontend build passed (43 modules); Go policy tests were added but not run. Browser validation, legacy credentials, registration, login, reset and password-change integration remain unverified. Server errors still provide the final policy validation.

- Rechecked the current session: `go version` is unavailable and the Docker engine connection is denied; no system permissions or Docker settings were changed. Backend, migration and isolated stack checks remain blocked.
- Open defect: password validation in registration, sign-in, reset and password change counts UTF-8 bytes in Go, while the interface describes characters and HTML length limits use UTF-16 code units. Non-ASCII passwords can be accepted by the interface and rejected by the server. Align policy and validation across the complete lifecycle, including existing credentials, before release; no change or compatibility test has been made.

- Added an isolated test case checking that an already-cancelled email claim leaves a pending item unchanged. It has not run because Go and isolated PostgreSQL are unavailable. It does not test cancellation during an executing query or email recovery.

- Added ten-second database deadlines to email eligibility checks and queue completion/cancellation updates. No Go or database tests ran. Eligibility errors, including timeouts, currently count as attempts and can exhaust the retry limit; a failed completion after SMTP acceptance may cause a duplicate on lease recovery. Cancellation and recovery need isolated testing.

- The email worker now bounds queue maintenance, claim and authentication-rate cleanup database calls to ten seconds each. Go, database interruption, cancellation and worker recovery tests have not run; other worker database operations remain to be reviewed for deadlines.

- The verification-code input now limits typed or pasted input to six characters. Frontend build passed (43 modules); browser autofill, server validation and end-to-end verification remain untested.

- Main navigation now moves focus to the new page heading, and the skip-link target can receive focus. The frontend build passed (43 modules). Keyboard, screen-reader and focus behavior have not been checked in a browser.

- The dark-theme control now exposes its selected state and tolerates unavailable browser storage without preventing the app from starting. The frontend build passed (43 modules). Storage failure, persistence, initial rendering and assistive-technology behavior have not been tested in a browser.

- Dark-theme shared text colors, search and empty surfaces, navigation, hover and skip-link styles were adjusted for readability. The frontend build passed (43 modules). No visual, contrast, responsive or browser accessibility audit was run; dark-mode completeness and WCAG conformance remain unverified.

- Application-board reorder buttons now include the job and company in their accessible names. The frontend build passed (43 modules). Screen-reader, keyboard, duplicate-title and browser behavior have not been tested.

- The interview calendar now exposes the selected month in a polite status region for month navigation. Frontend build passed (43 modules) and 25 existing helper tests passed. No screen-reader, keyboard, responsive or browser test was run; this does not establish accessibility conformance.

- The full-stack test script now includes feature-enabled and feature-disabled job-alert settings and email-preference assertions. Python syntax parsing passed; neither path has been executed. The script does not verify scheduled alerts or email delivery. Go, Docker access and isolated PostgreSQL remain blockers for backend and full-stack verification.

- The final referral insertion check now uses the advancing database clock after acquiring user locks, rather than the transaction start time. Added a basic expired-listing rejection case. It has not run, and it does not test a listing expiring during a lock wait; Go and isolated PostgreSQL remain unavailable.
- Extended the isolated expiry case to check that an already-saved expired listing remains labeled and removable, while another account cannot newly save it. This case has not run.

- Password policy update: new passwords require 12–128 Unicode characters, including an ASCII uppercase letter, lowercase letter, digit and ASCII special character. Existing-password sign-in remains compatible. Frontend tests (27), production frontend build, Go policy test and isolated notification/account test passed. Live deployment, browser interaction and full account-flow integration remain unverified for this update.

- Apple sign-in work is incomplete: local configuration validation only. No Apple routes, token validation, identity linking, provider button, deployment, or provider end-to-end tests have been implemented. An eligible Apple Developer Program account and its web configuration are needed for live verification.

2026-11-29: go test -count=1 -v -timeout 90s -run '^TestAccountDeletionReauthAndSessionRevocation$' ./... passed against isolated PostgreSQL. The test verifies deletion of linked OAuth and MFA records, wrong-password preservation, redaction and session revocation. This change is local, not deployed; provider records, backups and OAuth-only account deletion remain outstanding.

2026-11-29: tests/isolated_backup_restore.py passed a synthetic single-table pg_dump/pg_restore rehearsal in two newly created databases in the isolated Compose test container; backup and databases are retained. This is not a full ReferBridge-schema restore or evidence of production backups, encryption, retention, or recovery.

2026-11-29: tests/isolated_backup_restore.py passed after applying the full migration chain in a new synthetic database, dumping and restoring to a separate new database, and checking three application tables and a synthetic probe row. This does not verify representative application records or production backup operations.

2026-11-29: backup/restore with migrated schema plus synthetic linked user, job and application passed after fixing missing required snapshot fields in the test fixture. Production backup, encryption, retention and restore remain unverified.

2026-11-29: isolated PostgreSQL group passed TestApplicationsExistingDataAndOwnership, TestJobVerificationAuthorization and TestGoogleOAuthCompletionRejectsInactiveAndMFA. TestNotificationOwnershipAndPreferences initially failed after its shared 30-second test context expired; the test deadline was raised to 90 seconds and a standalone rerun passed in 26.23 seconds. This does not prove browser behavior or full production acceptance.

2026-11-29: isolated PostgreSQL go test -count=1 group passed TestApplicationReminders, TestInterviewReminderDeduplicationAndChanges, TestInterviewEmailReminderQueueAndOptOut and TestAuthRateLimitConcurrency (51.650 seconds). These do not verify live email delivery, worker uptime or browser behavior.

2026-11-29: isolated PostgreSQL go test -count=1 group passed TestJobSearchFiltersAndPagination, TestLegacyShortPasswordLoginAndChange, TestLoginWaitsForPasswordChange and TestRevocationRechecksSessionAfterUserLock (68.338 seconds).

2026-11-29: backend go vet ./... exited 0 and frontend npm test exited 0 (27 passed, 0 failed). These are not a full end-to-end or production release gate.

2026-11-29: complete backend package run go test -count=1 -v -timeout 900s ./... with explicitly enabled isolated local PostgreSQL finished PASS (exit 0, 260.518 seconds). TestBackupRestoreFixture intentionally skipped because its separate synthetic-database opt-in was not set; it was exercised separately by the backup rehearsal. The suite includes mocked provider tests, not live provider acceptance, and does not cover every master-prompt requirement.

2026-11-29: npm audit reported one high-severity Vite advisory in 6.4.1. Updated exact Vite dependency to 6.4.6 and refreshed the lockfile; npm ci reported zero known vulnerabilities, npm run build passed with Vite 6.4.6, and npm test passed 27/27. Development-server advisories are distinct from the static production runtime; the updated image has not been built or deployed.

2026-11-29: referral read receipts added locally with migration 043. TestNotificationOwnershipAndPreferences passed (69.66 seconds), including participant, blocked-user and sender-visible status checks; TestMigrationsExistingSchema passed (55.79 seconds), and frontend build and 27 helper tests passed. UI behavior in a browser and live deployment remain unverified; the UI polls and is not real-time.

2026-11-29 follow-up: read receipts now accept only explicit message IDs rather than a through-cursor, preventing unloaded older messages from being marked read. The isolated notification/ownership test passed in 38.36 seconds including invalid mixed-batch atomicity and an unlisted older message remaining unread; frontend build and 27 helper tests passed. Privacy copy now discloses read status. Browser/end-to-end, real-time, and live deployment remain unverified.

2026-11-29: added participant-scoped unread referral-message counts and interface indicators. Isolated TestNotificationOwnershipAndPreferences passed (24.62 seconds), checking sender/outsider isolation, decreasing counts and blocked-conversation exclusion. TestMigrationsExistingSchema passed (35.24 seconds), and frontend build and 27 tests passed. Browser and live deployment are unverified; the UI polls and is not real-time.

2026-11-29: added selected account-data export for profile, applications, interviews, own posted jobs, saved searches and accessible messages authored by the user. Credentials and other users' private messages are excluded; sections exceeding 1,000 records return an error rather than truncating. Isolated notification/ownership test passed in 28.48 seconds including unauthenticated rejection, user isolation, sent-message scope and no-store response. Frontend build and 27 tests passed. The download has not been tested in a browser and the export is not a complete export of every data category.

2026-11-29: expanded selected account export to include saved jobs, outgoing referrals and owned notifications. Isolated ownership/notification test passed (25.06 seconds); frontend build and 27 tests passed. Browser download and complete data-category coverage remain unverified.

2026-11-29: Google OAuth completion for MFA-enabled accounts now consumes the OAuth completion and issues a short-lived one-use MFA challenge without issuing a session. Isolated PostgreSQL TestGoogleOAuthCompletionAccountStateAndMFA passed (11.69 seconds): suspended/deleted accounts rejected; invalid code and post-challenge suspension denied; valid code creates a session; OAuth state and MFA challenge replays rejected. Frontend build and 27 helper tests passed. Google-provider callback, browser MFA interaction, concurrency and hosted acceptance remain unverified. Earlier notes saying Google MFA is always rejected describe the previous version.

2026-11-29: added optional PostgreSQL-backed live invalidation signals for notifications and referral messages, with authenticated bounded SSE streams and polling fallback. Isolated TestLiveUpdatesDatabaseIntegration passed (10.84 seconds), covering notification and message triggers, message-notification opt-out, empty event payload and revoked session. Hub isolation/limits and concurrent race tests passed (LNK4217 warning); migration existing/clean tests passed (34.76 seconds); frontend build and 29 tests passed. Default is off; browser, load, proxy, multi-instance, hosted and outage recovery remain unverified.

2026-11-29: isolated live-update integration passed (11.46 seconds) including one explicitly identified synthetic listener connection termination, listener reconnection and refresh signal, followed by revoked-session rejection. Nginx privacy routing and explicit stream buffer bypass were added but the updated Nginx image has not been run. Browser-to-browser, full database outage, hosted proxy and production load remain unverified.

2026-11-29: Nginx syntax check of updated configuration passed in the existing local frontend container using a temporary in-memory /dev/shm file; the running service was not reloaded. An initial /dev/stdin check failed because Nginx reread a non-seekable input; the in-memory file resolved this test-method issue. Runtime routing, proxy buffering and rebuilt image remain unverified.

2026-11-29: a temporary Nginx route test confirmed / and /privacy return 200 and an unknown path returns 404, but an unsafe test PID setting changed /dev/null inside the existing local frontend container. The later synthetic proxy-stream test failed with 502. The local frontend container was restarted to restore its original character device; /dev/null was confirmed as character device and http://127.0.0.1:5173/ returned HTTP 200. No Docker settings or databases were changed. Nginx live-stream buffering remains unverified; do not repeat the PID=/dev/null test.

2026-11-29: a subsequent temporary loopback-only Nginx proxy test, using unique /dev/shm configuration and PID files and a synthetic upstream, confirmed an SSE event was forwarded before the upstream closed. The existing service was not reloaded; its /dev/null remained a character device and local frontend returned HTTP 200 afterward. This supersedes the earlier failed synthetic proxy check, but does not verify the rebuilt image, real browser clients or hosted Render.

2026-11-29: TestBrowserLiveFixture and tests/browser_live_smoke.cjs passed using built frontend, headless Chrome, two synthetic users and an isolated PostgreSQL schema. A message arrived in the second browser in 901 ms and the sender subsequently displayed a read receipt. The test did not use Nginx, Render, Google or production data; multi-instance, load, hosted proxy and production acceptance remain unverified.

2026-11-29: expanded live-update isolation test passed with two independent PostgreSQL listeners/hubs in one process. Two synthetic Chrome contexts passed unread-indicator, message and read-receipt flows in live mode (indicator 1,564 ms) and with live updates disabled (polling indicator 14,756 ms). These use loopback and isolated PostgreSQL, not two deployed server processes, production Nginx/Render or load. Feature remains off by default.

2026-11-29: two separate loopback Go test-server processes shared one synthetic PostgreSQL schema, each with its own live-update listener. Two separate synthetic Chrome contexts signed in through different servers; the unread indicator appeared in 1,398 ms, then the message and read receipt were observed. Both fixtures exited successfully. This verifies the exercised local two-process path, not a hosted load balancer, production Render, outage behavior, or load capacity.

2026-11-29: headless Chrome test browser_oauth_mfa_smoke.cjs passed against a loopback synthetic OAuth-completion fixture: wrong MFA code rejected, valid TOTP accepted, no session before valid MFA, and OAuth state replay rejected. This did not contact Google or validate an actual provider callback. A separate Chrome test downloaded the selected account export for a synthetic account and verified owner profile and posted-job data while excluding the password and another account email. Complete export coverage, other browsers and hosted acceptance remain unverified.

2026-11-29: added opt-in token-protected aggregate Prometheus text-format metrics for database query availability, email-queue status, pool connections and goroutines. Disabled/weak configuration and incorrect authentication tests passed; database-failure response and isolated PostgreSQL aggregate/no-secret checks passed (notification test 23.06 seconds). Isolated Compose configuration validation passed. No scraper, dashboard, alerting, worker-liveness, hosted or load test was run; the endpoint is off by default.

2026-11-29: prepared an optional loopback-only Prometheus/Grafana overlay with no committed credentials, an ephemeral local dashboard and three alert rules. Compose parsing, YAML/JSON parsing, Prometheus 3.15.1 config syntax and alert-rule validation, and alert-rule unit tests passed. An initial PowerShell-piped metrics check failed parsing; the exact synthetic HTTP response bytes passed promtool check metrics. The D:-local official Prometheus tool archive checksum matched the release digest. No monitoring containers, scraper, dashboard rendering or alert delivery were run.

2026-11-29: D:-local Prometheus 3.15.1 successfully scraped the protected synthetic loopback metrics endpoint and queried database and queue metrics. Changing the synthetic token caused scrape failure, and restoring it recovered the scrape. This did not start the Compose overlay or verify Grafana, external alert delivery, Render or production monitoring.

2026-11-29: actual D:-local Prometheus scrape, synthetic bad-token failure, recovery and scrape-failure alert firing passed against isolated loopback fixture. The alert duration was shortened only in a test-only copy; production thresholds were unchanged. No alert notification delivery, Grafana rendering, Compose deployment or hosted monitoring was tested.

2026-11-29: current local backend go test -count=1 -v -timeout 900s ./... passed against isolated PostgreSQL (267.074 seconds); opt-in backup and browser fixtures were skipped in this suite and exercised separately in prior checks. Current frontend production build passed and all 29 frontend tests passed. Live read-only checks returned HTTP 200 for homepage, health, privacy and jobs; jobs returned a JSON list; unauthenticated applications, referrals and sessions returned 401. The Google verification tag was present. These checks do not verify every authenticated hosted workflow or establish that unpushed local changes are deployed. GitHub main was 65d2dd9.

2026-11-29: account deletion now requires a valid authenticator or recovery code in addition to the password when MFA is enabled. The isolated PostgreSQL account deletion test passed (16.62 seconds), covering missing and invalid second factor, recovery-code success, account preservation after failures and deletion without MFA. Frontend build and 29 frontend tests passed. Browser interaction, concurrent MFA setup/deletion and hosted deployment remain unverified. Google-only users still require a supported password setup or other deletion mechanism.

2026-11-29: fixed MFA lifecycle so disabling MFA transactionally removes recovery codes and pending challenges, and confirming a fresh setup removes stale recovery codes/challenges left by older versions before issuing new codes. Isolated PostgreSQL TestMFADisableAndSetupRemoveOldRecoveryData passed (14.28 seconds), including failed-disable preservation, successful cleanup and fresh-setup cleanup. go vet ./... passed. Concurrent MFA/session-revocation races and browser/live behavior remain unverified; local changes not deployed.

2026-11-29: MFA setup, confirmation and disabling now use per-account 10-attempt/15-minute limits and recheck the bearer session and account status after locking the account. Isolated PostgreSQL TestMFADisableAndSetupRemoveOldRecoveryData passed (15.64 seconds), including revoked-while-waiting checks for all three handlers, an endpoint confirmation rate-limit check and prior recovery-code lifecycle checks; go vet passed. Broader concurrent login/MFA disable lock-order stress, browser and hosted acceptance remain unverified; limits count legitimate attempts and are local source changes only.

2026-11-29: after changing MFA login to lock the user before rechecking the pending challenge, isolated PostgreSQL TestMFADisableAndSetupRemoveOldRecoveryData and TestGoogleOAuthCompletionAccountStateAndMFA passed (27.982 seconds total). The lifecycle test covers a challenge revoked while login waits for the user lock. This does not prove all concurrency schedules or live-provider behavior. An initial run skipped both tests because the isolation opt-in was missing; it is not counted as a pass. Go reported a denied telemetry-token write under C:; tests completed, and no system permissions were changed. Local changes remain undeployed.

2026-11-29: Google OAuth completion now locks the account before rechecking and locking the pending authorization, matching account-management lock order. Isolated PostgreSQL TestGoogleOAuthCompletionAccountStateAndMFA passed (17.939 seconds), including a test that observed completion waiting on the account lock, revoked the pending authorization, and verified no session was issued. This does not verify all concurrency schedules or a live Google callback; the change remains local and undeployed.

2026-11-29: strengthened the isolated MFA cancellation test to observe the actual database lock wait and submit a valid synthetic authenticator code before revoking the challenge. TestMFADisableAndSetupRemoveOldRecoveryData passed (15.592 seconds); no new session was issued. Broader concurrent schedules and hosted behavior remain unverified.

2026-11-29: Google OAuth callback and completion now distinguish a missing or expired authorization from database errors, returning a temporary-unavailable response for database errors instead of reporting an expired sign-in. Isolated TestGoogleOAuthCompletionAccountStateAndMFA passed (10.761 seconds); injected database-failure behavior and real provider acceptance have not been tested. Updated traceability introduction to identify historical observations superseded by later evidence.

2026-11-29: isolated OAuth regression passed (11.399 seconds), including missing authorization returning 400 and synthetic missing-table database errors returning 503 for both callback and completion. No Google provider or hosted system was contacted; this does not test a network outage or production database failure.

2026-11-29: selected account export now includes owner-scoped application status history and stored notification preferences. Isolated PostgreSQL TestNotificationOwnershipAndPreferences passed (24.032 seconds), including owner history/preferences and exclusion of another user's history; frontend helper tests passed 29/29. Other categories, the 1,000-record limit, browser download of new fields and hosted acceptance remain outstanding.

2026-11-29: rebuilt frontend and passed isolated headless Chrome download test using synthetic accounts. The downloaded JSON contained the owner's application history and notification preference and excluded another account email and test password. The initial browser launch failed with spawn EPERM; a subsequent authorized run with temporary files on D: passed. This does not prove full data-category coverage, exports above the limit or hosted behavior.

2026-11-29: account export expanded to include interview event history and application reminder time and board position. Isolated PostgreSQL ownership and preferences test passed (26.136 seconds), checking owner fields and excluding another user's interview history. Browser and hosted tests for these new fields and full export coverage remain outstanding.

2026-11-29: owner account export now includes structured posted-job workplace, employment, experience, salary, skills, and posting date. Skills are exported as a JSON array. Isolated PostgreSQL ownership/preferences regression passed (25.831 seconds), checking selected fields and skills typing. Browser and hosted validation of the new fields, full data coverage and large export handling remain outstanding.

2026-11-29: current isolated PostgreSQL TestApplicationReminders, TestInterviewReminderDeduplicationAndChanges and TestInterviewEmailReminderQueueAndOptOut passed (40.642 seconds). These exercise synthetic scheduling, deduplication, changes and email-queue/opt-out paths, not hosted delivery or worker uptime. Application reminder scheduling is one-shot; recurring scheduling is not implemented. The master prompt requests application reminders but does not explicitly state a recurrence requirement.

2026-11-29: current local backend go test -count=1 -v -timeout 900s ./... passed against isolated PostgreSQL (266.181 seconds), including the latest OAuth, MFA and expanded export ownership cases. Opt-in browser and backup fixtures were skipped in this run; they have separate narrower prior evidence. Hosted end-to-end behavior, actual provider acceptance, complete export and other production gates remain unverified.

2026-11-29: saved-search export now returns filters as a JSON object and includes alert frequency. The first isolated test failed because its synthetic daily alert lacked a required next-run timestamp; the fixture was corrected and TestNotificationOwnershipAndPreferences passed (26.603 seconds), including filter type/value and frequency checks. Browser, hosted and complete-export acceptance remain unverified.

2026-11-29: TestEmailWorkerRetryAfterRestart passed (27.621 seconds) against isolated PostgreSQL with a simulated HTTP email provider: a welcome-email attempt failed, remained encrypted and pending, the worker loop was stopped, the retry was made immediately due in the test database, and a new worker loop sent successfully and cleared its encrypted payload. No real email/provider, OS process crash, actual delay duration or hosted worker was tested.

2026-11-29: expanded isolated TestEmailWorkerRetryAfterRestart passed (13.404 seconds), verifying encrypted content and delayed retry are retained after simulated delivery failure, and that a new worker loop recovers a synthetically expired processing lease and clears the payload after successful simulated delivery. This is not an OS process crash or real-provider test; at-least-once delivery can duplicate mail.

2026-11-29: added preliminary OpenAPI 3.0.3 YAML for health, registration, resend, verification confirmation and selected-account export. PyYAML parsing and basic path/security-scheme checks passed. Full OpenAPI validation, runtime contract checks, remaining endpoints and Swagger UI remain outstanding.

2026-11-29: expanded preliminary OpenAPI to nine routes, including password login, MFA completion, password recovery and reset. YAML parsed and the string-valued remember field was checked against source. Full OpenAPI schema validation, response contracts, remaining endpoints and Swagger UI are still outstanding.

2026-11-29: added tests/check_openapi.py; it passed and confirmed that all nine currently documented operations match router declarations and have a 200 response entry. Added the reset handler's 500 response to the document. This partial source-level check requires PyYAML and does not validate OpenAPI schema, response content or coverage of undocumented routes.

2026-11-29: isolated account export regression passed (26.989 seconds) with 1,001 synthetic notifications, confirming a 413 error and no partial exported records. The current per-section limit still prevents a full export for larger accounts; no scalable export has been implemented or verified.

2026-11-29: removed the fixed 1,000-row limit from selected account export and stream rows from one read-only repeatable-read snapshot. The final JSON brace is written only after all queries and transaction commit succeed; the frontend rejects malformed JSON. Isolated TestNotificationOwnershipAndPreferences passed (28.789 seconds), verifying all 1,001 synthetic notification records are returned, other-user isolation, and an injected mid-export query failure yields incomplete JSON. Frontend build passed. This supersedes the earlier 413 limit behavior; other categories, browser download after this change, larger-scale load, 15-second server write timeout, proxy behavior and hosted acceptance remain unverified.

2026-11-29: rebuilt frontend and actual isolated headless Chrome download test passed with 1,001 synthetic owner notifications, plus application history and notification preferences; download excluded the other test email and test password. The browser used loopback Go/isolated PostgreSQL, not Render or Nginx. Much larger exports, server/proxy timeouts and complete category coverage remain unverified.

2026-11-29: selected account export now includes connection records where the user is a participant and blocks created by the user, identified by account IDs without peer profile details. Isolated PostgreSQL ownership test passed (30.838 seconds), including unrelated account isolation, exclusion of peer email and exclusion of another user's block. Browser and hosted verification, large-scale performance and remaining data categories remain outstanding.

2026-11-29: account export now requests a two-minute response write deadline and bounds its read-only database transaction with the same deadline, allowing more time than the server's normal 15-second write timeout. Isolated ownership/export regression passed (25.910 seconds), including an instrumented response writer confirming the deadline was set. This does not establish actual slow-client, reverse-proxy, Render timeout or large-scale behavior.

2026-11-29: isolated export regression passed (27.475 seconds), including a real loopback HTTP server configured with a one-second normal write timeout and a synthetic 1.2-second delay before writing; the export-specific extended deadline allowed complete valid JSON. This tests a delayed response, not a slow-reading client, two-minute deadline expiry, proxy or hosted Render behavior.

2026-11-29: account export now limits each server process to two simultaneous snapshot exports; additional requests receive 429 with Retry-After. Capacity test and isolated ownership/export regression passed (25.136 seconds). This is a per-process limit, not a cluster-wide limit; load, fairness, browser and hosted behavior remain unverified. Added a current-evidence notice to historical external blocker notes.

2026-11-29: isolated PostgreSQL export concurrency test passed as part of TestNotificationOwnershipAndPreferences (25.855 seconds): two real export handlers held open, a third received 429, both completed valid JSON after release, and a subsequent export succeeded. This is an in-process synthetic blocked-writer test, not distributed fairness, real slow clients, load or hosted acceptance.

2026-11-29: began résumé feature with an unconnected validation helper accepting basic PDF signatures/end markers or DOCX ZIP structures, limiting compressed and declared expanded size, checking entry integrity, rejecting traversal, duplicates and VBA project files. TestResumeValidation passed 11 synthetic cases. These checks do not establish file safety, full PDF/DOCX validity or malware scanning. No upload/download endpoints, private local/object storage, authorization, scanner, UI or provider acceptance have been implemented; the feature remains unavailable.

2026-11-29: added an unconnected local résumé storage adapter using opaque random object keys, exclusive creation and a configured existing directory. Synthetic D:-temporary tests passed for create/read/delete, unique keys, size and traversal rejection, plus existing validation tests. The directory must be operator-controlled and private; Windows ACLs, symlink races and crash/orphan recovery were not verified. Upload endpoints, authorization, scanning, production object storage and UI remain unimplemented; this is not production-ready.

2026-11-29: added an unconnected fail-closed ClamAV INSTREAM client for résumé scanning; simulated loopback protocol tests passed for clean, detected and scanner-error responses, content chunking, unavailable scanner and empty input. A real ClamAV service, signatures, network isolation, scan latency and malware detection were not tested. The client is not connected to any upload endpoint, and its TCP connection requires a private trusted network. Résumé management remains incomplete and unavailable.

2026-11-29: added an unexposed résumé save pipeline that validates then requires a successful scanner result before storage, and checks cancellation before storing. Synthetic tests passed for invalid, unavailable scanner, rejected, cancelled, missing dependencies and clean paths; the scanner and store were mocked in that pipeline test. No HTTP configuration or upload route is enabled. Real scanner, private production object storage, atomic metadata association, cleanup, owner authorization and UI remain outstanding.

2026-11-29: migration 045 adds owner-scoped résumé metadata and durable object-cleanup records; replacement queues the old object, and account deletion queues and removes the current association transactionally. Isolated account-deletion and clean/legacy/concurrent migration tests passed (54.308 seconds), including failed-reauth preservation. No upload route, cleanup worker, real object storage or actual file deletion was tested; résumé feature remains unavailable.

2026-11-29: unconnected résumé cleanup helper now processes queued objects transactionally and treats already-missing local files as successful retries. Isolated account deletion test passed (19.010 seconds), including repeated cleanup of synthetic missing objects. No worker invokes the helper; actual deletion, storage errors, concurrency races, cloud provider semantics, orphan cleanup and production behavior remain unverified. Résumé uploads remain unavailable.

2026-11-29: isolated account deletion/cleanup test passed (15.972 seconds), including a real synthetic D:-local object: injected storage deletion failure retained its cleanup row; retry deleted the file and completed the queue entry. This helper remains unconnected; concurrent metadata/cleanup races, worker startup, cloud storage and end-to-end upload remain unverified.

2026-11-29: migration 046 retains completed résumé cleanup identifiers as tombstones, preventing the metadata helper from reattaching a previously deleted key; cleanup skips completed entries. Isolated deletion/cleanup and existing/clean/concurrent migration tests passed (52.302 seconds), including rejected reuse after cleanup. This does not prove safety under concurrent insertion/cleanup races; no worker or upload endpoint is enabled, and tombstone retention needs an operational policy.

2026-11-29: résumé metadata association and queued cleanup now acquire the same transaction-scoped object advisory lock. Isolated account deletion test passed (16.566 seconds), observing an association wait while cleanup deleted a synthetic local file and verifying the completed tombstone prevented reuse. This covers one concurrency ordering only; other races, cleanup worker, provider storage and end-to-end upload remain unverified and disabled.

2026-11-29: added unexposed transactional owner-scoped résumé removal helper, which queues object cleanup and removes the association. Isolated account-deletion regression passed (17.262 seconds), including another owner's record remaining intact and repeated removal. No résumé HTTP route, worker integration, cloud storage or hosted acceptance exists; atomic upload/orphan recovery remains unresolved.

2026-11-29: added an unexposed owner-scoped résumé read helper that checks account state, selected storage backend, bounded size and SHA-256 integrity. Isolated PostgreSQL/local-file regression passed (17.888 seconds), including valid owner read, deleted account and wrong backend rejection, and altered-file rejection. The initial test failed because the fixture reattached a file before asserting removal; assertion ordering was corrected. Authenticated HTTP authorization, concurrent deletion/revocation races, real storage and download UI remain unverified; no route is enabled.

2026-11-29: added an unstarted résumé cleanup loop with bounded retry delay and cancellation. Isolated account-deletion regression passed (17.964 seconds): synthetic local file deletion failed once, loop reported the error, retried, deleted the file, recorded completion and stopped. Worker deployment, logging integration, cloud retries, process crash and end-to-end upload remain unverified; no production loop is enabled.

2026-11-29: local résumé store now checks that the opened regular file is the same file observed during path inspection. Focused storage, scanner, validation and save-pipeline tests passed, including directory rejection. This narrows a replacement race but does not establish protection against hostile modifications to a storage directory, ACL guarantees or all symlink races; the adapter still assumes a trusted private directory and remains unconnected.

2026-11-29: isolated résumé metadata regression passed (16.990 seconds), verifying a rolled-back replacement leaves the prior association intact without queuing its file and a suspended account cannot replace metadata. This does not solve orphaned newly uploaded objects or an uncertain commit result; no user-facing résumé workflow is enabled.

2026-11-29: added an unexposed five-minute HMAC résumé download-token helper bound to owner and object key. Focused tests passed for expiry, wrong owner/object/key, malformed token and short secret. No link or route uses the helper; authentication, session revocation, current metadata recheck, key management, provider storage and hosted acceptance are unimplemented or unverified.

2026-11-29: migration 047 and an unexposed helper reserve an opaque résumé object key before a future upload; account deletion moves reservations to the durable cleanup queue. Isolated account deletion and existing/clean/concurrent migration tests passed (54.551 seconds), including preservation of cleanup work for a reservation. Storage does not yet write reserved keys, reservations have no expiry recovery or finalization worker, and concurrency, crash and full upload paths remain unimplemented; résumé upload is still disabled.

2026-11-29: unstarted résumé reservation recovery transfers up to 25 expired reservations to cleanup atomically, leaving active reservations untouched. Isolated PostgreSQL regression passed (17.570 seconds), including an expired and an active reservation. The recovery helper is not connected to a worker; upload finalization, concurrent recovery/finalization, object writes, crash recovery and production acceptance remain unverified.

2026-11-29: unexposed transactional résumé upload finalization locks and rechecks the owner and reservation, associates metadata and removes the reservation atomically. Isolated regression passed (16.859 seconds), including rollback preserving the reservation, successful finalization and expired reservation rejection. No reserved-key object write or runtime upload route exists; concurrent expiry/finalization and uncertain commit outcomes remain unverified.

2026-11-29: added unexposed local résumé upload orchestration: validate and scan, commit reservation, lock owner/reservation during exclusive local write, then finalize metadata. Isolated PostgreSQL and D:-local test passed (17.461 seconds), including synthetic clean upload/read and rejected-scan behavior. Scanner was simulated; upload HTTP/session authorization, actual scanner, replacement recovery, crash/commit ambiguity, cleanup worker, production object storage and concurrent stress remain unverified. Feature stays disabled.

2026-11-29: unexposed local résumé upload rechecks the bearer session under the account lock before reservation commit and before object writing. Isolated PostgreSQL/local test passed (17.921 seconds): valid session upload worked; revoked session was rejected and prior résumé remained readable. Concurrent revocation during a blocked request, HTTP authorization, real scanner, crash recovery and production storage remain unverified; feature remains disabled.

2026-11-29: isolated résumé upload regression passed (17.562 seconds), observing the upload waiting on the account lock, revoking its session in the lock-holding transaction, and checking that upload failed and the prior résumé remained unchanged. This covers one concurrency ordering before reservation; later-stage races, HTTP endpoints, real scanner and production storage remain unverified.

2026-11-29: added default-disabled, authenticated PUT /api/account/resume for experimental local development. It requires an explicitly enabled local private directory and loopback scanner, rejects static-directory storage, caps input at 5 MiB and uses per-account throttling. Focused checks passed for disabled behavior, non-loopback scanner rejection, unauthenticated access and synthetic validation/scanner protocol. The HTTP success path, real ClamAV, reverse-proxy upload limit, cleanup worker, download/delete routes, production storage, security review and end-to-end user workflow remain unverified or missing; do not enable in production.

2026-11-29: experimental local résumé PUT passed an isolated authenticated HTTP-handler test (17.973 seconds) using a synthetic loopback scanner, PostgreSQL schema and D:-local file store. The resulting object was read and an invalid upload was rejected. Real ClamAV, scanner failure over HTTP, proxy limits, cleanup worker, download/delete routes, user interface and production storage remain unverified or incomplete; feature stays default-off.

2026-11-29: experimental default-off local résumé GET and DELETE routes added with owner/session recheck under lock, integrity verification, safe attachment headers and durable cleanup queueing. Isolated HTTP-handler regression passed (18.432 seconds): synthetic upload/download, another-account denial, deletion and 404 after deletion. No real scanner, actual cleanup worker, timed link, UI, proxy, production object storage or hosted acceptance has been verified; keep feature disabled in production.

2026-11-29: added a résumé panel that is hidden unless the authenticated local capability reports configured, with upload/download/delete controls for default-off experimental local routes. Frontend build and backend default-disabled capability checks passed. Capability confirms configuration only, not scanner health. Browser interaction, session-expiry handling, scanner, proxy, cleanup deployment, timed links, production storage and accessibility remain unverified; do not enable in production.

2026-11-29: experimental local résumé panel passed synthetic headless Chrome upload, byte-identical download and deletion using a loopback fake scanner, isolated PostgreSQL and D:-temporary storage. This does not verify real malware detection, multi-user browser isolation, accessibility, proxy sizing, cleanup deployment, expiring links, cloud object storage or hosted behavior. The feature remains default-off and not production-ready.

2026-11-29: added explicitly selected ROLE=resume-cleanup for configured experimental local storage; the loop transfers expired reservations and processes queued local objects. Isolated regression passed (19.405 seconds), including a synthetic transient delete failure and recovery of an expired reservation with actual D:-local file deletion. No production role was started. Process lifecycle/deployment, cloud storage, real scanner, load and hosted acceptance remain unverified; local résumé feature stays default-off.

2026-11-29: experimental local résumé download now obtains a five-minute owner/object-bound signed relative URL and still requires a valid bearer session; current metadata is rechecked before download. Isolated HTTP regression and token tests passed (21.134 seconds), including missing token, cross-account denial and deletion; frontend build passed. Browser after this change, stale-link replacement, reverse-proxy query logging, real scanner/storage and hosted acceptance remain unverified. Tokens in URLs may appear in proxy logs; production must address redaction. Feature remains default-off.

2026-11-29: experimental résumé download token moved from URL query to fragment and request header, reducing exposure in ordinary URL logs; bearer session is still required. Isolated HTTP regression passed (17.799 seconds), frontend build passed, and synthetic Chrome upload/download/delete smoke passed. Headers and response bodies must also be excluded from sensitive logs; deployed proxies/logging, real scanner, cleanup, production storage and hosted behavior remain unverified.

2026-11-29: Nginx configuration now permits up to 5 MiB specifically for /api/account/resume, matching the backend limit, and retains API security headers. Nginx syntax validation passed in an existing local frontend container using a uniquely named temporary /dev/shm file; the service was not reloaded. Actual proxied boundary behavior, rebuilt image, real scanner and hosted deployment remain unverified. Added disabled local configuration names to .env.example.

2026-11-29: no clamd/clamscan executable or ClamAV image was found in the current local inventories. Isolated résumé HTTP regression passed (19.240 seconds), including rejection of a body over 5 MiB and a 503 response when a loopback scanner was unavailable while preserving the existing résumé. Actual ClamAV detection, exact boundary through Nginx, production object storage and hosted acceptance remain unverified.

2026-11-29: isolated résumé HTTP regression passed (18.494 seconds), including rejection of a previously valid signed download token after the account's résumé object was replaced. This does not verify concurrent replacement/download, real scanner, cloud storage or hosted behavior; the feature remains default-off.

2026-11-29: isolated résumé recovery regression passed (18.204 seconds), confirming expiry recovery skips a locked reservation and transfers it only after the lock is released. This exercises one database locking case; full concurrent upload/finalization, process crash, real scanner and hosted storage remain unverified.

2026-11-29: migration 048 adds bounded exponential retry scheduling for résumé object cleanup failures without storing error text. Isolated deletion/cleanup and migration tests passed (59.993 seconds), including a failed object delayed while a second object was deleted and a later accelerated retry. Actual timing, sustained failure/load, real storage and deployed worker behavior remain unverified; résumé feature remains default-off.

2026-11-29: isolated résumé HTTP test passed (19.093 seconds), including a synthetic scanner FOUND response causing upload rejection while the existing résumé remained intact. This validates fail-closed response handling with a fake scanner, not real malware detection; production storage, scanner and hosted acceptance remain unverified.

2026-11-29: added an unconnected private S3-compatible résumé adapter using AWS Go SDK S3 v1.75.0 (module metadata declares Go 1.21 compatibility). A synthetic loopback S3 protocol test passed for signed PUT, conditional no-overwrite, GET, DELETE and invalid-key/prefix rejection. SDK dependencies were downloaded to the D:-local module cache. No real provider, bucket privacy/encryption policy, credentials, scanner integration, retries, cleanup-worker integration or vulnerability audit was verified; adapter is not production-enabled.

2026-11-29: govulncheck initially flagged GO-2026-5764 in S3 v1.75.0/eventstream v1.6.8. Updated S3 to v1.97.3 and eventstream to v1.7.8, raised module and Docker/CI Go minimum to 1.24, and the synthetic S3 adapter test passed using the D:-local Go 1.27 toolchain. A subsequent govulncheck reported zero reachable vulnerabilities, while listing 20 vulnerabilities in required modules not apparently called. Go 1.24 Docker builds and CI were not run, and the S3 adapter remains unconnected and not production-verified.

2026-11-29: synthetic S3 adapter regression passed after adding checks for rejection of an oversized stored object and a cancelled upload. The Go 1.24 Docker image was not present locally; no image was pulled because the user's Docker storage location was not established as D:. The actual Go 1.24 container build, provider integration and production storage remain unverified.

2026-11-29: S3 résumé adapter now implements the shared storage interface; simulated signed PUT, Open and Delete through that interface passed alongside existing conditional-write and size tests. Adapter is not wired into runtime configuration, reservation-based upload or cleanup worker; its shared interface currently uses bounded background contexts rather than request cancellation. Real private bucket, credentials and provider integration remain unverified.

2026-11-29: résumé cleanup can now pass its cancellation context to stores supporting context-aware deletion; the S3 adapter implements that method. Synthetic S3 and local storage tests passed, including a cancelled S3 deletion. The cleanup worker has not been wired to an S3 client or tested against PostgreSQL and simulated S3 together; real provider and production acceptance remain open.

2026-11-29: isolated PostgreSQL and synthetic signed S3 cleanup integration passed (29.976 seconds), including a simulated service failure, retained retry schedule, manually accelerated retry and completed cleanup record. No real object provider or deployed S3 worker was involved; real service behavior, credentials, bucket policy and production acceptance remain unverified.

2026-11-29: isolated S3 cleanup integration passed (27.645 seconds), including a conflicting queued cleanup for an actively referenced object. The helper did not send a deletion request and deferred the task. This does not verify all races, actual provider policies or deployed worker behavior.

2026-11-29: refactored reserved résumé upload orchestration to support local or S3 write callbacks. Isolated PostgreSQL integration passed (18.871 seconds), including a synthetic S3 write failure retaining the previous résumé association and upload reservation. This test did not call the S3 adapter for upload; actual S3 success, runtime configuration, recovery, scanner and production acceptance remain unverified.

2026-11-29: reserved résumé upload through the S3 adapter passed against isolated PostgreSQL and a synthetic loopback S3 service (18.876 seconds), including signed conditional PUT, account metadata replacement and prior-object cleanup task. The scanner was simulated; real provider, runtime wiring, bucket security, failure recovery and hosted acceptance remain unverified.

2026-11-29: after shared reserved-upload refactor, the local résumé/account deletion regression and synthetic S3 upload/cleanup/storage tests passed together against isolated PostgreSQL (57.995 seconds). This verifies selected local and simulated-provider behavior only; real ClamAV, cloud provider, production configuration, hosted acceptance and all release gates remain open.

2026-11-29: isolated S3 résumé integration passed (17.854 seconds), including owner-scoped read from simulated storage, rejection of an unrelated account and rejection of altered object content. HTTP download and S3 runtime remain unconnected; real provider, session race, scanner and hosted acceptance remain unverified.

2026-11-29: S3 résumé reads now propagate request cancellation through the owner read helper. Synthetic S3 adapter test passed, including a cancelled read. Runtime wiring, real provider and hosted acceptance remain unverified. A fresh public homepage check could not connect from this session (local network proxy refused the connection); the earlier HTTP 200 evidence is historical, not proof of current availability.

2026-11-29: current frontend npm test passed (29 tests). These are selected logic checks and do not establish complete browser or hosted feature coverage.

2026-11-29: current backend go test -count=1 -timeout 900s ./... passed against the isolated test PostgreSQL database (373.438 seconds). This non-verbose run does not show individual skipped tests; separate opt-in fixtures and live providers are not established by this result. The production release remains unverified.

2026-11-29: connected an explicitly enabled S3-compatible résumé store to upload, read, capability and cleanup selection. Configuration rejects simultaneous local/cloud selection and non-HTTPS custom endpoints; a loopback scanner is still mandatory for uploads. Synthetic configuration and S3 adapter tests passed. Isolated account deletion/local HTTP regression and simulated S3 cleanup/upload integration passed (55.040 seconds). No real S3 provider, cloud-configured HTTP end-to-end flow, credentials permissions, private bucket policy, real scanner, or deployed cleanup worker was tested. The default remains disabled; do not treat this as production-ready. Run a cleanup worker for each backend that has outstanding objects if switching storage.

2026-11-29: S3 configuration now feeds a synthetic TLS S3 endpoint in the isolated PostgreSQL upload integration; configuration and integration tests passed (13.540 seconds). The TLS test explicitly trusts its own test certificate and does not verify a real provider. Résumé HTTP handlers now set a 55-second bounded response/request deadline so the normal 15-second server write deadline does not prematurely cut off scanner and storage operations. Deadline and disabled-configuration tests and the isolated local HTTP/account deletion regression passed (23.633 seconds). A slow end-to-end network test, production proxy timeout, real scanner and cloud-configured HTTP flow remain unverified.

2026-11-29: cloud-configured résumé HTTP handler integration passed against isolated PostgreSQL, a synthetic HTTPS S3 endpoint and a fake loopback scanner (16.573 seconds). The test covers upload, signed owner download, invalid-session rejection, removal and 404 after removal. It directly invokes the authenticated handlers with a test-supplied trusted HTTP client; it does not cover router middleware, production TLS trust, real scanning, real storage, worker deployment or hosted proxy behavior.

2026-11-29: migration 049 adds default-off referral/message email preferences and queue references. An unconnected eligibility helper checks event ownership, opt-in, block status, unread message, account status and lease. Isolated PostgreSQL tests passed (16.389 seconds), covering request, accepted decision, unread/read message, opt-out, blocking and stale attempt. No enqueue path, mail worker dispatch or preference UI is connected yet; referral and message email delivery remains unimplemented. Concurrent preference or block changes immediately after eligibility can still race a send.

2026-11-29: referral requests, accept/decline decisions and referral messages now transactionally queue generic encrypted opt-in emails. Notification preferences expose separate default-off controls, cancel pending messages on opt-out, and the worker rechecks eligibility before sending. Isolated PostgreSQL tests passed for event creation, decision, message, opt-out, eligibility and a worker delivery using a synthetic HTTP provider; notification ownership and clean/legacy/concurrent migration tests also passed (94.588 seconds total). Frontend production build passed. Real provider delivery, browser preference interaction, high-volume behavior and hosted acceptance are unverified. A preference or block change after the final eligibility check may race an in-flight send; delivery is at least once.

2026-11-29: synthetic Chrome test passed for default-off referral and message email preferences, enabling and saving them, then signing in again after reload and observing both persisted. It uses loopback and isolated PostgreSQL, not Render or a real email provider. The initial browser launch was denied; an authorized retry exposed that long desktop sidebar navigation was unreachable at the test viewport. The sidebar now scrolls, and the frontend build and subsequent browser check passed. A further test retry was corrected to sign in again after reload. Other screen sizes, keyboard/screen-reader navigation and hosted acceptance remain unverified.

2026-11-29: isolated referral email regression passed (16.226 seconds), including an injected queue insert failure that rolled back referral creation, and a simulated provider failure followed by worker restart, accelerated retry, successful send and payload clearing. The logged delivery failure was deliberately injected. This does not prove real provider delivery, real-time retry timing, every crash boundary or production acceptance.

2026-11-29: expanded the preliminary OpenAPI file with referral creation/decision, message submission and notification preference operations; the drift check now scans non-test backend files rather than only main.go. The YAML parsed and 14 documented operations matched router declarations. This is not full OpenAPI validation, runtime contract validation, complete endpoint coverage or Swagger UI. Frontend tests passed 29/29. Referral email isolated regression passed again (18.225 seconds), including a synthetic provider request check that message text is absent from the generic email; the logged failed attempt was intentionally injected.

2026-11-29: account deletion now redacts the user's outgoing referral request text and removes their activity records, while retaining referral history and another user's activity. The isolated account-deletion regression passed (26.757 seconds), including failed-reauth preservation and a synthetic Google-linked account setting a password through the reset queue, signing in and deleting its account. The reset token was read from the isolated encrypted queue, not delivered through a real provider; Google and browser/hosted deletion were not exercised. The UI and privacy text describe the password-recovery option and retained records; frontend build passed. Other retained free-text records and backup/provider retention still require a data-handling audit.

2026-11-29: account deletion also redacts verification evidence submitted by the account while retaining review records. Isolated deletion test passed (27.737 seconds), including preservation of another account's evidence; frontend build passed. Added ACCOUNT_DELETION_DATA_HANDLING.md to distinguish deleted, redacted, queued and retained categories. Listing details, reports and audit data may contain identifying text; backup/provider retention, the appropriate retention policy and real storage cleanup remain unverified.

2026-11-29: account deletion cancels pending and claimed referral emails involving either participant and clears their encrypted payloads. Referral email eligibility also checks that both participants are active and verified. Isolated account-deletion and referral email tests passed (47.077 seconds), including wrong-password preservation, pending/claimed cancellation and a suspended sender rejection; the logged delivery failure was deliberately injected. An email already accepted by a provider, or one that races after its eligibility check, cannot be recalled. Real delivery and hosted concurrency remain unverified.

2026-11-29: selected account export now includes the user's outgoing referral status history, submitted reports and submitted verification evidence/status. Isolated PostgreSQL ownership regression passed (32.713 seconds), including exclusion of another user's report/evidence and internal reviewer notes. Browser download for these new categories and complete export coverage remain unverified.

2026-11-29: synthetic headless Chrome downloaded the expanded account export against the isolated loopback fixture. It verified the new report, verification evidence and referral-history categories, excluded another account's report and evidence and an internal review note, and retained the previous 1,001-notification check. The fixture and browser test passed. This does not establish complete export coverage, production data behavior, other browsers or hosted acceptance.

2026-11-29: DOCX résumé validation now requires well-formed XML in both required parts, recognized document namespaces and the non-macro main-document content type; XML directives, malformed XML and macro content types are rejected. Focused ZIP/XML tests and isolated local and simulated-S3 upload/account regressions passed (46.654 seconds). These checks do not constitute full DOCX or PDF structural validation or malware detection; interoperability with files generated by multiple office suites and real scanner/provider behavior remain unverified. UTF-16 XML parts may be rejected because no XML charset converter is configured.

2026-11-29: generated a synthetic résumé DOCX using the bundled python-docx 1.2.0 and stored the test fixture on D:. Validation accepted it; the isolated cloud-configured HTTP handler test uploaded and downloaded byte-identical content through a synthetic HTTPS S3 service and fake scanner (14.671 seconds). This checks one generator, not Microsoft Word or LibreOffice compatibility, full document structure, real malware scanning or actual cloud storage.

2026-11-29: migration 050 pins each résumé backend to a hash of its configured storage location. API capability/upload/access and the cleanup role reject mismatched or unbound legacy storage rather than guess. Isolated local and simulated-S3 integration, configuration and clean/legacy/concurrent migration tests passed (82.371 seconds), including competing initialization and changed-location rejection. Existing unbound objects require operator reconciliation; no production storage or migration procedure was exercised. The feature remains default-off.

2026-11-29: pre-push combined checkout based on GitHub main 8923f21 passed backend go test -count=1 -v -timeout 900s ./... with isolated PostgreSQL (384.288 seconds; opt-in backup and browser fixtures skipped in this run), go vet, CGO-disabled local build, frontend tests (29/29), frontend production build and partial OpenAPI route check (14 operations). The first frontend build attempt failed with spawn EPERM; an authorized retry passed. Docker engine access from this session was denied, so the changed Go 1.24 Render Docker image was not rebuilt or verified. Actual hosted deployment, external providers, real scanning/storage, and complete master requirements remain unverified.

2026-11-29: GitHub Actions CI for pushed commit 3662b518d3cb5dbd7034e66d76d023a3a7bb1537 reported completed/success at https://github.com/Mohamed-Fasidh/ReferBridge/actions/runs/46242652453. The public Render health endpoint and homepage returned HTTP 200, and the served frontend asset contains the new referral-email preference text. This indicates deployment of at least the updated frontend and a currently responsive health endpoint; it does not identify the exact deployed backend commit or verify authenticated workflows, real email delivery, résumé storage or production readiness.

2026-11-29: inspected individual CI jobs and steps for 3662b51: frontend npm ci/test/build, backend go test, go test -race and build, formatting, and isolated Docker Compose build/start plus auth_mail_integration.py all reported success. These CI containers used the test Compose configuration, not the Render Dockerfile. Updated 18 master inventory entries with scoped statuses; the rest still require evidence-based review. Release decision remains NOT READY FOR PRODUCTION.

2026-11-29: added an unpushed CI step that builds Dockerfile.render, starts it on a loopback-only port connected to the isolated test database, and checks website, health and protected API behavior. Workflow YAML and Python syntax parsed; the smoke script passed against a synthetic local HTTP server. The Render image step itself has not run because this session cannot access Docker, so no Docker build or actual image acceptance is claimed.

2026-11-29: subsequently accessed Docker with elevated execution and verified its data VHDs were on D:. Built Dockerfile.render using Go 1.24. First startup against the existing isolated test database failed on mixed migration checksums; inspection found Windows CRLF conversion in the checkout. Added an unpushed .gitattributes rule to keep migration files LF, normalized only the isolated checkout and rebuilt; the existing mixed-checksum database still rejected startup. A fresh synthetic schema then exceeded the 60-second startup migration timeout and rolled back. Finally the image started against a separately pre-migrated synthetic schema, and loopback checks passed for homepage, health and unauthorized sessions route. The temporary containers were removed; existing test schemas and images were preserved. Migration checksum reconciliation for already-created databases and slow fresh-start behavior remain unresolved. This does not prove production compatibility or a live Render deployment.

2026-11-29: increased the bounded startup migration timeout from 60 seconds to three minutes and rebuilt Dockerfile.render on D:. The image started using the previously empty synthetic test schema; the schema contained all 50 migrations, and homepage, health and unauthorized sessions smoke checks passed on loopback. The temporary test container was removed. These changes are not pushed. Existing databases with mixed checksums still require careful reconciliation; this does not prove production migration timing or hosted acceptance.

2026-11-29: migration startup now diagnoses when a rejected checksum matches an LF/CRLF variant, without accepting or modifying it. SQL literals may contain line endings, so the diagnostic is not proof that the prior migration was equivalent. Isolated tests passed (66.899 seconds) for line-ending diagnosis, continued rejection, altered checksum rejection, legacy preservation, clean schema and concurrent migration. No existing database ledger was repaired; verified backups and a case-specific review are required before any reconciliation. Changes remain unpushed.

2026-11-29: revised the unpushed Render image CI check to create a separate empty test schema before startup; YAML, smoke-script syntax, clean-schema configuration and LF attributes checks passed. Added MIGRATION_CHECKSUM_RECOVERY.md with a conservative review and backup procedure; no ledger repair was performed. The revised CI workflow has not run on GitHub and production recovery is unverified.

2026-11-29: expanded the local Render image smoke check to verify the homepage's JavaScript asset and privacy route in addition to health and protected API routing. It passed using the previously built timeout-adjusted image and isolated migrated schema; the temporary container was removed. The image predates the subsequent migration diagnostic change, and the revised CI workflow remains unpushed. The test does not exercise JavaScript in a browser or production deployment. Password storage inspection found salted PBKDF2-SHA256 with 600,000 iterations; that observation is not an independent security audit.

2026-11-29: connection request/decision, block creation and referral mutations now recheck the caller's active session after acquiring account locks. Isolated PostgreSQL tests passed, including two observed lock races where session revocation occurred while a connection request or referral message waited; both returned 401 without creating data (34.998 seconds). Referral email regression also passed separately (61.619 seconds combined with the earlier connection race). This covers selected ordering only, not all routes or concurrency schedules; changes remain unpushed.

2026-11-29: focused pre-push tests passed for migration line-ending diagnosis and clean, legacy and concurrent migrations; connection and referral authorization and suspended-peer checks; and referral email eligibility (139.261 seconds combined). The logged email delivery failure was intentionally injected by a test. These tests use isolated PostgreSQL and do not verify hosted workflows, real email delivery, or all concurrency schedules. The revised GitHub workflow has not yet run remotely.
