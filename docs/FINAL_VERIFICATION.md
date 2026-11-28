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
