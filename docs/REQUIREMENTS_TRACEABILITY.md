# Requirements traceability (active implementation slice)

This is a partial, chronological matrix. Individual rows include earlier observations and can be superseded by dated updates below and in `FINAL_VERIFICATION.md`; they must not be read as the current status without those updates. The master prompt inventory is in `MASTER_REQUIREMENTS_INVENTORY.md`, but its bullets still require individual evidence-based assessment. Unlisted requirements and production acceptance remain open.

2026-11-29 résumé update: experimental S3 reads propagate cancellation; the synthetic adapter test passes. The S3 backend remains unconfigured and unconnected at runtime, and real scanning, private storage and hosted acceptance remain open. A new live homepage check was blocked by the local network proxy; prior live results are historical.

2026-11-29 verification update: current isolated backend package suite passed in 373.438 seconds and frontend logic suite passed 29 tests. The backend run was non-verbose, so individual skips are not visible; neither result proves all master requirements or hosted workflows.

2026-11-29 résumé update: explicit S3 configuration is now connected to the experimental API and cleanup role. Configuration, local HTTP regression and synthetic S3 integration passed; cloud-configured HTTP, real private bucket, scanner, worker deployment and production acceptance are unverified. Default remains disabled.

2026-11-29 résumé verification: configured S3 upload passed with a synthetic HTTPS endpoint and isolated database. A bounded 55-second résumé HTTP deadline addresses the shorter server write deadline; focused and local HTTP regression tests passed. Slow real requests, proxy timeout, cloud HTTP flow and actual provider/scanner behavior remain unverified.

2026-11-29 résumé verification update: cloud-configured HTTP handlers passed isolated upload, signed download, invalid-session and removal cases with a fake scanner and HTTPS S3 service. Router middleware with cloud configuration, real services, deployed cleanup and production acceptance remain open.

2026-11-29 referral email update: default-off preference schema and an unconnected queue eligibility helper passed isolated tests. Enqueue, worker delivery and preference UI remain unimplemented; do not count referral/message emails as complete.

2026-11-29 referral email update: request, decision and message actions now enqueue opt-in generic mail; worker and preference UI are connected. Isolated action, preference, worker with simulated provider, notification ownership and migration tests passed; frontend build passed. Real provider, browser, hosted flow and the final eligibility-to-send race remain unverified.

2026-11-29 browser update: synthetic Chrome and isolated PostgreSQL verified both referral email settings default off and persist after save and a fresh sign-in. The test exposed an unreachable desktop sidebar item; the scrollable sidebar fix passed this viewport check. Real provider, other viewports, accessibility and hosted flow remain unverified.

2026-11-29 referral email recovery update: isolated injected queue failure rolled back referral creation; simulated provider failure was retained and delivered after worker restart and accelerated retry. Real timing, actual delivery and crash boundaries remain unverified.

2026-11-29 API documentation update: preliminary OpenAPI now includes referral actions, message submission and notification preferences; 14 operations matched router declarations across backend source. Complete coverage, OpenAPI validation, runtime contracts and Swagger UI remain outstanding. Referral email provider-request test confirmed generic content without synthetic private message text.

2026-11-29 deletion update: outgoing referral text is redacted and user activity removed; failed authentication preserves data and another user's activity remains. Synthetic Google-linked account recovery/password sign-in/deletion passed against isolated PostgreSQL; actual Google, email delivery, browser, retained free-text audit and hosted acceptance remain open.

2026-11-29 deletion update: submitted verification evidence is redacted, with review and other accounts' evidence retained; isolated regression passed. Data-handling inventory records retained listings, reports, audit data and external copies without claiming anonymity. Retention policy, external deletion and hosted verification remain open.

2026-11-29 email/deletion update: pending and claimed referral emails are cancelled when either participant deletes their account; delivery eligibility rejects inactive participants. Isolated tests passed. Provider-accepted and concurrently in-flight mail cannot be recalled; hosted behavior remains unverified.

2026-11-29 export update: user-submitted reports, verification evidence/status and outgoing referral history are included. Isolated owner/other-user separation tests passed, excluding reviewer notes. Browser, hosted flow and completeness across all data categories remain unverified.

2026-11-29 export browser update: synthetic Chrome download verified the newly added categories and exclusion of peer data and reviewer notes against an isolated test database. Hosted operation and complete category coverage remain unverified.

2026-11-29 résumé validation update: required DOCX XML parts and document type are checked; malformed and macro-enabled examples are rejected in synthetic tests. Isolated upload regressions passed. Full document validation, real-office compatibility and malware scanning remain open.

2026-11-29 résumé compatibility update: a synthetic python-docx 1.2.0 file passed validation and byte-identical upload/download using an isolated fake scanner and HTTPS storage service. Other generators, real scanner/provider and full structural validation remain unverified.

2026-11-29 résumé storage update: backend locations are now pinned and mismatches fail closed. Local/S3 synthetic and migration tests passed; unbound legacy objects require operator reconciliation, and real provider acceptance remains open.

2026-11-29 hosted check: GitHub Actions CI for commit 3662b51 completed successfully; public Render homepage and health returned HTTP 200 and served the referral-email preference text. Exact hosted backend commit and authenticated/provider workflows remain unverified.

2026-11-29 CI detail: frontend, backend (including race tests), formatting and isolated Compose auth/mail integration jobs each succeeded. The Render-specific Dockerfile and full release requirements are not established by those checks. Eighteen master inventory entries now reflect scoped results; most still need assessment.

2026-11-29 Render image update: an unpushed CI build and loopback smoke check was added; syntax and a simulated HTTP target passed. Actual Docker image execution remains unverified due to this session's Docker access restriction.

2026-11-29 Render image verification: Dockerfile.render built on D: and served the homepage and API against a pre-migrated isolated schema. Existing test database startup rejected mixed migration checksums; a fresh schema startup exceeded the 60-second migration timeout. An unpushed attributes rule pins migration line endings. Existing database reconciliation and slow clean startup remain open; no production migration was attempted.

2026-11-29 clean-start update: after extending the bounded migration timeout to three minutes, the rebuilt image applied all 50 migrations in an isolated schema and passed loopback website/API smoke checks. Existing mixed-checksum databases and production upgrade timing remain unverified; changes are unpushed.

2026-11-29 checksum update: LF/CRLF variant detection adds a diagnostic while still rejecting mismatches; isolated migration regression passed. It does not repair or establish equivalence of historical SQL; existing database review remains open.

2026-11-29 deployment verification update: the unpushed Render image CI check now targets a new test schema; configuration and syntax checks passed. Recovery documentation describes evidence and backup prerequisites without automatically changing migration ledgers. Revised CI and production recovery remain unverified.

2026-11-29 Render smoke update: isolated timeout-adjusted image served its JavaScript asset and privacy route along with health and protected API responses. The tested image predates the migration diagnostic, and updated CI has not run remotely.

2026-11-29 session-race update: connection request/decision, block creation and referral mutations recheck the caller after account locks. Isolated tests rejected revoked connection and referral-message requests waiting on locks; other routes and concurrency schedules remain to be assessed.

2026-11-29 AUTH-06 security update: Google completion rechecks account status and issues a one-use MFA challenge for MFA-enabled accounts. Isolated PostgreSQL and synthetic browser tests passed; provider-level and hosted acceptance remain outstanding. This supersedes the earlier state in which MFA-enabled accounts were rejected.

2026-11-28 MAIL-01 and Render update: isolated PostgreSQL queue checks passed for lease recovery, stale-attempt rejection, retry scheduling and dead-letter handling. A previous Render image started locally with healthy API and frontend; rebuild it to include later source changes. Real SMTP, hosted Render deployment and process-restart delivery still require verification.

| ID | Requirement | Baseline | Current status | Implementation / tests | Verification and limitations |
|---|---|---|---|---|---|
| AUTH-01 | Email normalization and format validation | Partial | PARTIALLY IMPLEMENTED | backend/verification.go, frontend/src/main.jsx; TestVerificationMACAndEmail | Frontend build passed; Go test not run; enumeration and edge cases require testing. |
| AUTH-02 | Verified-email registration and password confirmation | Not implemented | PARTIALLY IMPLEMENTED | backend/verification.go, backend/schema.sql, frontend/src/main.jsx, tests/auth_mail_integration.py | Isolated Compose integration passed for synthetic registration, verification delivery and completion. Code first proves email ownership, then chooses password. Existing accounts require re-verification; production SMTP, browser, load and migration-compatibility tests remain. |

Verification and recovery forms have client request timeouts with uncertain-result guidance. Build and helper tests pass; browser timeout and backend commit-race behavior remain unverified.
| AUTH-03 | OTP expiration, resend cooldown, attempt limit, replay prevention and protected storage | Not implemented | PARTIALLY IMPLEMENTED | backend/verification.go, backend/schema.sql, backend/verification_test.go | Default 600s expiry, 60s cooldown, five attempts per 15-minute window across resends; distributed IP-based rate limiting and end-to-end security tests remain missing. OTP encrypted in queue and MAC stored; key lifecycle needs review. |
| AUTH-04 | Prevent unverified/suspended access | Not implemented | PARTIALLY IMPLEMENTED | backend/main.go, backend/account_suspension.go, backend/migrations/042_account_suspension_audit.sql, backend/schema.sql, frontend/src/account-suspension.jsx | Guards added to login and protected middleware. Administrator-only suspend/restore source requires a reason, forbids self-suspension, revokes sessions on suspension and writes an audit record; an Administration-panel form invokes the guarded endpoints. No integration, migration, role or browser test. |
| AUTH-05 | Secure session lifecycle | Plaintext bearer tokens, fixed expiry | PARTIALLY IMPLEMENTED | backend/main.go, backend/mfa.go, backend/oauth.go, backend/security_events.go, backend/security_event_api.go, backend/session_revocation.go, backend/session_rotation.go, backend/password_change.go, backend/migrations/040_remembered_sessions.sql, backend/migrations/041_auth_security_events.sql, frontend/src/main.jsx, frontend/src/security-events.jsx | New tokens stored as digests; legacy tokens are invalidated by lookup behavior. Session list and revocation endpoints/UI exist; revocations now use the account lock and recheck the caller session in source. Explicit remembered sign-in is capped at 30 days and is carried through the MFA challenge; ordinary sign-in remains 24 hours. Active browser sessions request an atomic replacement token every 15 minutes without extending absolute expiry. Transaction-bound security events record fixed event types and keyed network fingerprints for successful login, MFA enable/disable, rotation, password change and session revocation; users can view only their own latest 100 events. Cookie/CSRF migration and thorough tests remain missing. |

Password policy source now counts Unicode code points for new passwords and permits legacy-length credentials at login and password change. Shared client validation covers new passwords, and a helper test passed. The full-stack script includes non-ASCII inputs. Frontend build passed, but Go policy, legacy compatibility, browser and full account-flow tests remain unrun.
| MAIL-01 | Durable verification email delivery | Not implemented | PARTIALLY IMPLEMENTED | backend/verification.go, backend/reset.go, backend/schema.sql, compose.yaml, tests/auth_mail_integration.py | Persistent queue, encrypted payload, retries, dead status and worker code added. Isolated Compose/Mailpit verification and welcome-email delivery passed; retry, dead-letter, restart, monitoring and full template coverage remain. Delivery is at-least-once, not exactly-once. |

Queue maintenance and claim calls have ten-second database deadlines in source; Go and database cancellation and recovery checks remain unrun.

Email eligibility and completion updates also have database deadlines. Eligibility timeouts consume attempts, and completion failure after SMTP acceptance can result in a duplicate; no recovery tests have run.
| MAIL-02 | Local Mailpit and real production delivery | Basic local configuration | PARTIALLY IMPLEMENTED | compose.yaml, backend/reset.go | Compose parses; no local delivery test. Production credentials and actual delivery remain unverified. |
| MAIL-05 | Welcome email after email verification | Not implemented | PARTIALLY IMPLEMENTED | backend/verification.go, backend/reset.go, backend/notifications_test.go, tests/auth_mail_integration.py | Transactional queue and test cases added; Go, database, delivery and retry checks have not run. |
| MAIL-06 | Sign-in security email | Not implemented | PARTIALLY IMPLEMENTED | backend/security_email.go, backend/verification.go, backend/notifications_test.go, tests/auth_mail_integration.py | Session and queue are written transactionally in source; a successful sign-in suppresses another alert for the same recipient for 15 minutes. Recipient, lease, rollback, suppression and Mailpit cases are authored but have not run. |
| AUTH-06 | MFA, OAuth, account deletion | Not implemented | PARTIALLY IMPLEMENTED | backend/account_deletion.go, backend/mfa.go, backend/oauth.go, backend/oauth_test.go, backend/migrations/037_account_deletion.sql, backend/migrations/038_totp_mfa.sql, backend/migrations/039_google_oidc.sql, frontend/src/account-deletion.jsx, frontend/src/mfa-settings.jsx, frontend/src/google-link.jsx, frontend/src/main.jsx | Security screen provides reauthenticated deletion and default-off TOTP setup/confirm/disable controls with one-time recovery-code display. TOTP source encrypts secrets, stores recovery-code hashes and requires MFA before session creation; the sign-in UI now submits the one-time challenge to complete MFA login. Default-off Google OIDC source uses server-side code exchange, PKCE, nonce and token-signature validation, one-use completion, and conflict-safe linking from the Security screen. Local tests now verify default-off configuration, HTTPS callback requirement and PKCE derivation; API/database, browser and authorized Google-provider tests remain outstanding. |
| AUTH-07 | Login brute-force protection | No login limit | PARTIALLY IMPLEMENTED | backend/rate_limit.go, backend/security_events.go, backend/main.go, backend/mfa.go, backend/migrations/004_auth_rate_limits.sql, backend/rate_limit_test.go | Atomic per-account PostgreSQL limit added, plus keyed per-network buckets of 100 password attempts/15 minutes and 50 MFA attempts/15 minutes. Isolated PostgreSQL bucket-separation, network-subject and concurrency tests passed. The source uses `RemoteAddr` rather than spoofable forwarded headers until a trusted-proxy boundary is configured. Redis-backed and endpoint-wide limiting remain absent; legitimate attempts count toward the limits. |
| AUTH-08 | Password reset and login concurrency | Session issuance raced with reset | PARTIALLY IMPLEMENTED | backend/main.go, backend/login_concurrency_test.go | Login credential check and issuance now lock the user row in a transaction; isolated race test authored but not run. |
| DB-01 | Versioned, backward-compatible migrations | Startup SQL | PARTIALLY IMPLEMENTED | backend/schema.sql, backend/migrations_test.go | Isolated PostgreSQL test passed for legacy-data preservation, clean migration and concurrent startup. Operational rollback, restore rehearsal and production-scale timing remain unverified. |
| MAIL-03 | Durable password reset email | Best-effort goroutine | PARTIALLY IMPLEMENTED | backend/reset.go, backend/verification.go, tests/auth_mail_integration.py | Token and encrypted queued payload are written in one transaction; isolated Compose/Mailpit recovery/reset delivery and replay cases passed. Retry, restart and expiry behavior remain to be tested. |
| DB-02 | Migration history integrity and data preservation | Startup SQL only | PARTIALLY IMPLEMENTED | backend/migrations.go, backend/migrations/001_existing_schema.sql, backend/migrations_test.go | Isolated PostgreSQL migration test passed: unknown ledger entries and checksum changes were rejected, legacy data was preserved, and concurrent startup serialized. Downgrade handling and restore rehearsal remain unverified. |
| APP-01 | Manual and job-linked applications, editing, deletion and notes | Job-linked applications and status only | PARTIALLY IMPLEMENTED | backend/applications.go, backend/migrations/005_application_tracking.sql, frontend/src/applications.jsx, backend/applications_test.go | Frontend build passed; Go, migration and ownership tests unexecuted. No pagination or comprehensive field validation coverage. |
| APP-02 | Application status history and user-owned export | Generic activity messages only; no export | PARTIALLY IMPLEMENTED | backend/applications.go, backend/migrations/005_application_tracking.sql, frontend/src/applications.jsx, tests/auth_mail_integration.py | New status events and JSON export in source; existing statuses receive a labeled migration snapshot, not fabricated history. Live authorization and data-migration tests remain unexecuted. |
| APP-03 | Preserve application records when a linked listing is deleted | Cascading deletion of applications | PARTIALLY IMPLEMENTED | backend/migrations/005_application_tracking.sql, backend/applications_test.go | Migration changes the job reference to SET NULL and retains title and company snapshots; clean/existing migration and deletion behavior require PostgreSQL tests. |
| APP-04 | Kanban board, ordering and non-drag controls | Status dropdown only | PARTIALLY IMPLEMENTED | backend/application_board.go, backend/migrations/006_application_board.sql, frontend/src/applications.jsx, backend/applications_test.go | Frontend build passed; persistence, concurrency, keyboard and browser behavior remain unverified. |

Board reorder controls include job and company in accessible names; the build passed, but screen-reader and keyboard behavior remain unverified.
| APP-05 | Time-zone-aware interview scheduling, rescheduling, cancellation and history | Not implemented | PARTIALLY IMPLEMENTED | backend/interviews.go, backend/migrations/007_interviews.sql, frontend/src/interviews.jsx, frontend/tests/interview-time.test.mjs, backend/interviews_test.go | Five frontend conversion tests passed; API, owner checks, migration, browser behavior and alternate time-zone selection remain unverified. |
| APP-06 | Date-filtered application and interview-stage conversion analytics | No analytic view | PARTIALLY IMPLEMENTED | backend/analytics.go, backend/migrations/009_application_analytics.sql, frontend/src/analytics.jsx, backend/analytics_test.go | Eight frontend tests passed (three formatting/date-range, five interview-time). Database aggregation, migration, authorization and browser tests remain unexecuted; records with unknown creation dates are excluded. |
| APP-07 | Interview in-app reminders | Not implemented | PARTIALLY IMPLEMENTED | backend/interview_reminders.go, backend/migrations/010_interview_reminders.sql, frontend/src/notifications.jsx, backend/interview_reminders_test.go | Durable in-app scheduling and preference source added; duplicate, timing, cancellation, access and recovery tests have not run. |
| APP-08 | Opt-in interview email reminders | Not implemented | PARTIALLY IMPLEMENTED | backend/interview_reminders.go, backend/interview_email.go, backend/migrations/011_interview_email_reminders.sql, backend/interview_reminders_test.go | Queueing, preference and schedule rechecks added; Mailpit, SMTP delivery, retries, concurrency and reschedule races remain unverified. |
| APP-09 | Interview calendar | Not implemented | PARTIALLY IMPLEMENTED | frontend/src/interview-calendar.jsx, frontend/src/calendar.js, frontend/tests/calendar.test.mjs | Three calendar utility tests and frontend build passed; live data, keyboard behavior, responsive layout and cross-browser accessibility remain unverified. |

Calendar month changes now update a status region intended for screen readers; the frontend build and existing helper tests pass, but assistive-technology and browser behavior have not been tested.
| APP-10 | Application reminders | Not implemented | PARTIALLY IMPLEMENTED | backend/application_reminders.go, backend/migrations/015_application_reminders.sql, backend/migrations/016_application_reminder_email.sql, frontend/src/applications.jsx, backend/application_reminders_test.go | User-scheduled in-app and opt-in email reminder source added. Frontend builds; migration, ownership, scheduling, deduplication, worker recovery, SMTP and browser tests have not run. Recurring reminders remain unimplemented. |
| NOTIF-01 | Recipient-scoped notification center, unread count, read/delete, pagination and preferences | Not implemented | PARTIALLY IMPLEMENTED | backend/notifications.go, backend/migrations/008_notifications.sql, frontend/src/notifications.jsx, backend/notifications_test.go | Isolated PostgreSQL ownership/preference test passed after a bigint parameter-cast correction in the related block cleanup path. Frontend build passed; pagination and browser tests remain unexecuted. The interface polls every 15 seconds rather than providing real-time events. |
| NOTIF-02 | Referral and message notification generation and deduplication | Not implemented | PARTIALLY IMPLEMENTED | backend/migrations/008_notifications.sql, backend/notifications_test.go, tests/auth_mail_integration.py | Source events create recipient-scoped notifications transactionally with deduplication; preference and ownership tests are authored but unexecuted. |
| NOTIF-03 | In-app interview reminders | Not implemented | PARTIALLY IMPLEMENTED | backend/interview_reminders.go, backend/migrations/010_interview_reminders.sql, backend/interview_reminders_test.go | Database-backed generation and stale reminder labeling added; no live worker, timing, preference, concurrency or recovery verification. |
| NOTIF-04 | Opt-in interview email notification | Not implemented | PARTIALLY IMPLEMENTED | backend/interview_email.go, backend/migrations/011_interview_email_reminders.sql, tests/auth_mail_integration.py | Source and isolated tests added; real local delivery and production provider verification remain outstanding. |
| NOTIF-05 | Job alerts, connection, application, security and other email notifications; real-time delivery | Not implemented | PARTIALLY IMPLEMENTED | backend/job_alert_email.go, backend/application_reminders.go, backend/security_email.go, backend/verification.go | Source includes default-off job-alert email, application reminder and security email paths. Connection and other notification emails and real-time delivery remain incomplete; database, worker and SMTP behavior are unverified. |
| JOB-SEARCH-01 | Full-text discovery, suggestions, filters, sorting and pagination | Title/company and location substring search capped at 100 | PARTIALLY IMPLEMENTED | backend/job_search.go, backend/job_validation.go, backend/migrations/012_job_search.sql, frontend/src/job-discovery.jsx, backend/job_search_test.go | Frontend build and salary-format tests passed. PostgreSQL search, indexing, pagination, authorization and browser tests remain unexecuted. |
| JOB-SEARCH-02 | Structured job posting and owner editing | Basic post and delete | PARTIALLY IMPLEMENTED | backend/job_search.go, backend/job_edit.go, frontend/src/job-discovery.jsx, backend/job_search_test.go | Source supports optional workplace, employment, experience, skills and salary data. Real data persistence and ownership tests have not run. Changes intend to invalidate prior review records transactionally. |
| JOB-SEARCH-03 | Owner-scoped saved searches | Not implemented | PARTIALLY IMPLEMENTED | backend/saved_searches.go, backend/migrations/013_saved_searches.sql, frontend/src/job-discovery.jsx, backend/saved_searches_test.go, backend/job_search_test.go | Save, update, run and delete source added; the frontend build passed, but Go, PostgreSQL ownership and browser integration tests have not run. Saving does not create alerts. |
| JOB-SEARCH-07 | Saved jobs page | Not implemented | PARTIALLY IMPLEMENTED | backend/saved_jobs.go, backend/migrations/028_saved_jobs.sql, frontend/src/saved-jobs.jsx, backend/notifications_test.go | Account-scoped save, list, details, cursor pagination and removal added in source; deleted listings are removed and expired listings are labeled. Frontend build passes; isolated pagination, ownership and deletion cases are authored but unrun, as are migration and browser checks. |
| JOB-ALERT-01 | Configurable saved-search alerts | Not implemented | PARTIALLY IMPLEMENTED | backend/job_alert_settings.go, backend/job_alert_delivery.go, backend/job_alert_email.go, backend/migrations/029_job_alert_settings.sql, frontend/src/job-discovery.jsx | Frequency and opt-in email controls and worker source are behind a default-off switch. Frontend build passes; worker, migration, SMTP, UI, concurrency and recovery checks remain unrun. API and worker must both enable the switch. |

The full-stack test script includes enabled and disabled job-alert configuration and email-preference assertions. Its Python syntax was checked, but neither path was run; scheduled alerts and delivery are not covered by these assertions.
| JOB-SEARCH-04 | Explainable skill-based job recommendations | Not implemented | PARTIALLY IMPLEMENTED | backend/recommendations.go, backend/job_search.go, frontend/src/recommendations.jsx, backend/job_search_test.go | Exact skill-overlap ranking and explanations added; frontend build passed. SQL ranking, ownership, exclusion, browser and end-to-end tests remain unexecuted. |
| JOB-SEARCH-05 | Job alerts, duplicate detection and expiry | Not implemented | PARTIALLY IMPLEMENTED | backend/job_search.go, backend/job_search_test.go | Same-owner title/company/location duplicate check added on creation; same-owner identity changes are also checked on edit; owner-set expiration, owner listing paging and expiration-change history source added; cross-owner and fuzzy duplicate detection and job alerts remain missing. Go, PostgreSQL and concurrency checks remain unrun. |
| JOB-VERIFY-01 | Owner evidence and admin verification decision | Boolean admin toggle; no evidence | PARTIALLY IMPLEMENTED | backend/job_verification.go, backend/migrations/002_job_verification.sql, frontend/src/main.jsx, frontend/src/pro.jsx | Owner requests, independent admin decisions, evidence and notes added. Backend integration and role tests remain unexecuted; human review policy and live pagination verification remain incomplete. |
| JOB-VERIFY-02 | Review badge, audit and revocation | Legacy boolean without audit | PARTIALLY IMPLEMENTED | backend/main.go, backend/job_verification.go, backend/migrations/003_job_review_history.sql, backend/job_verification_test.go | Badge derives only from approval; history and audit code added. Go, migration, concurrent submission, revocation and real user-journey tests remain unexecuted; job and review rows now use consistent lock ordering. Legacy flags are preserved but no longer create badges. |

The general audit and feature inventory require expansion to every explicit item in the master specification. The original smoke test assumes automatic sign-in on registration and is now obsolete; it has not passed against the new flow.

| NETWORK-01 | Profile visibility and professional connections | Discovery by company only; no requests or privacy controls | PARTIALLY IMPLEMENTED | backend/networking.go, backend/pro.go, backend/migrations/014_networking.sql, backend/migrations/017_professional_profiles.sql, frontend/src/networking.jsx, frontend/src/pro.jsx | Source adds editable profile details, private-by-default profiles, visibility-scoped viewing, discovery, requests, decisions, removal and network blocks. Frontend builds, but migration, authorization, concurrency and browser checks have not run. Referral listing, creation, decisions and messages now include block checks in source; no migration, authorization or concurrency tests have run. Other abuse controls remain incomplete. |
| NETWORK-02 | Connection notifications and preferences | Not implemented | PARTIALLY IMPLEMENTED | backend/migrations/014_networking.sql, backend/notifications.go, frontend/src/notifications.jsx | Transactional in-app notification source and preference added; database trigger, recipient isolation and preference behavior have not been tested. No connection email or real-time transport. |

| NETWORK-03 | Referrer search and explainable skills/company matching | Company search over job owners only | PARTIALLY IMPLEMENTED | backend/networking.go, frontend/src/networking.jsx, backend/notifications_test.go | Name and listing-company filters and distinct exact shared-skills ranking added. The displayed company is listing-derived, not verified employment. Matching uses no demographic fields; SQL, privacy, fairness, performance and browser behavior remain unverified. |

| REFERRAL-01 | Referral withdrawal, status history and participant access | Pending requests and owner decisions only; no withdrawal or historical record | PARTIALLY IMPLEMENTED | backend/referral_security.go, backend/migrations/018_referral_history.sql, backend/migrations/019_referral_retention.sql, frontend/src/pro.jsx, frontend/src/main.jsx, backend/notifications_test.go | Requester-only pending withdrawal, status events and generic recipient notices added in source. Existing records receive labeled migration snapshots. Go, migrations, participant authorization, concurrency, blocks and browser behavior remain unverified. Source now retains referrals when their listing is deleted; migration, ownership, notification and retention behavior require isolated testing. |

| REFERRAL-02 | Referral messaging, bounded history and live updates | Participant-scoped first 200 messages with manual refresh | PARTIALLY IMPLEMENTED | backend/referral_security.go, backend/migrations/020_referral_messages_paging.sql, frontend/src/pro.jsx, backend/notifications_test.go | Source adds cursor paging and 15-second polling while open. Frontend builds; Go, database, block/participant access, paging, race and browser cases remain unrun. Polling is not real-time messaging. |

| REFERRAL-03 | Referral and conversation spam prevention | No referral/message-specific limits | PARTIALLY IMPLEMENTED | backend/referral_security.go, backend/rate_limit.go, backend/notifications_test.go | Source limits each account to 30 referral-create and 120 message attempts per hour using PostgreSQL buckets; attempts against invalid or blocked targets count. No recipient/IP limits, moderation workflow or operational tuning. Go/database/concurrency and end-to-end tests unrun. |

| OPS-01 | Graceful service shutdown | HTTP server terminated without draining requests | PARTIALLY IMPLEMENTED | backend/main.go, backend/shutdown_test.go | Source handles termination signals and allows a bounded HTTP drain; worker already observes cancellation. Go tests, live in-flight requests, SMTP and orchestrator shutdown remain unverified. |

| AUTH-09 | Authenticated password change and session invalidation | Password reset only | PARTIALLY IMPLEMENTED | backend/password_change.go, frontend/src/pro.jsx, backend/notifications_test.go | Current password and confirmation required; source revokes sessions and pending reset credentials. Go/database, reset/change concurrency, UI and security tests unrun. Generic in-app and durable email security notices added for change/reset; delivery and recipient checks remain unverified. |

| AUTH-10 | Registration and recovery request throttling | Per-address cooldowns only | PARTIALLY IMPLEMENTED | backend/verification.go, backend/reset.go, backend/rate_limit.go, backend/security_events.go, backend/notifications_test.go | Separate per-address hourly buckets and generic throttled responses added in source, plus keyed per-network caps of 50 verification and 50 recovery requests/hour. The source does not trust forwarded headers without a configured trusted-proxy boundary. Edge/global limits, enumeration timing and database/concurrency verification remain outstanding. |

| MAIL-04 | Protected queue monitoring | No queue overview | PARTIALLY IMPLEMENTED | backend/email_monitor.go, frontend/src/pro.jsx, backend/notifications_test.go | Admin-only aggregate status counts, oldest creation time and generic worker queue-error logs added; dead items include cancellations and failures. Authorization, privacy, monitoring, alerting and delivery tests unrun. |

| UI-01 | Recoverable frontend render errors | No error boundary | PARTIALLY IMPLEMENTED | frontend/src/error-boundary.jsx, frontend/src/main.jsx | Generic render fallback and retry added; browser, accessibility and recovery behavior unverified. Error boundaries do not catch event-handler or asynchronous errors. |

| UI-05 | Light and dark theme readability | Partial | PARTIALLY IMPLEMENTED | frontend/src/style.css, frontend/src/main.jsx | Shared dark-theme colors and surfaces improved; the control exposes its state and handles unavailable storage. Frontend build passed. Visual, contrast, persistence, storage-failure and browser checks remain unrun. |

| UI-06 | Keyboard and screen-reader navigation | Partial | PARTIALLY IMPLEMENTED | frontend/src/main.jsx | Navigation focus and skip-link target updated; frontend build passed. Keyboard, screen-reader and browser checks remain unrun. |

| UI-02 | Custom page not found | Unknown paths showed the app | PARTIALLY IMPLEMENTED | frontend/src/routes.js, frontend/src/main.jsx, frontend/tests/routes.test.mjs | Route-classification test and build passed; browser and accessibility checks unrun. Nginx configuration now intends to return HTTP 404 for unknown paths; configuration and live status checks remain unrun. |

| UI-03 | Session-expiration handling | 401 cleared session without distinguishing stale requests | PARTIALLY IMPLEMENTED | frontend/src/session-state.js, frontend/src/main.jsx, frontend/tests/session-state.test.mjs | Token-comparison test and build passed; browser/network race, accessibility and backend behavior unverified. |

| UI-04 | Unauthorized-access feedback | Generic request error | PARTIALLY IMPLEMENTED | frontend/src/pro.jsx, frontend/src/main.jsx | Administration views distinguish 403; browser, accessibility and server-role tests unrun. Other unauthorized flows need review. |

| MOD-01 | Job report retention and resolution audit | Reports deleted with listings; resolution unaudited | PARTIALLY IMPLEMENTED | backend/migrations/024_report_retention.sql, backend/reports.go, backend/pro.go, backend/notifications_test.go | Listing snapshots, retained reports and transactional resolution audit added. Report summaries omit reasons; explicit purpose and audit are required for detail access in source. Report cursor paging and status filtering added in source. Moderation policy, audit retention and database/authorization tests remain missing. |

| JOB-VERIFY-03 | Restricted, audited evidence viewing | Evidence included in admin list without access audit | PARTIALLY IMPLEMENTED | backend/job_verification.go, backend/migrations/026_evidence_access_audit.sql, frontend/src/pro.jsx, backend/job_verification_test.go | Purpose-gated administrator access and audit, and a same-reviewer view prerequisite for approval/rejection, added in source; moderation policy, durable audit retention and all backend/browser checks remain outstanding. |

| JOB-SEARCH-06 | Prevent stale listing edits | No version check | PARTIALLY IMPLEMENTED | backend/job_edit.go, backend/migrations/027_job_edit_version.sql, frontend/src/my-jobs.jsx, frontend/src/main.jsx, backend/job_search_test.go | Version is now required on edits, an API compatibility change for older clients. Go, migration, concurrency and browser tests remain unrun. |
# Verification update: shared frontend API responses

Malformed or scalar successful responses no longer imply a successful action in the shared API wrapper. Three helper tests pass; endpoint-specific response validation and browser/integration behavior remain unverified. See `FINAL_VERIFICATION.md`.

AUTH-02 update: database errors during code lookup or account creation now return temporary unavailability rather than an invalid-code response in source. The database failure and rollback paths remain untested.

AUTH-05 update: session lookup errors now return 503 in source instead of being treated as invalid sessions. A closed-database test was added but not run; real outage and client behavior remain unverified.

The dated-order notes below describe development as it occurred; later notes and the current status rows supersede earlier statements about what is wired or exposed.

MAIL-01 update: outbound recipient and subject headers receive additional validation in source. The added Go test and actual SMTP delivery have not run.

AUTH-05 update: shared JSON responses now specify `Cache-Control: no-store` in source, including login responses. The added Go test and proxy/browser behavior remain unverified.

UI-01 update: shared API transport failures distinguish reads from actions with uncertain outcomes; a helper test and frontend build pass. Browser and end-to-end behavior remain unverified.

AUTH-03 update: verification counters stop increasing once locked in source; the added maximum-counter database case has not run.
An additional isolated test covers the five-attempt boundary and a correct code after lockout; it has not run.

MAIL-01 and MAIL-03 update: verification and reset sending now recheck queue lease ownership in source. At-least-once delivery, stale-worker races and database/SMTP behavior remain unverified.
APP-08, APP-10 and AUTH-09 update: reminder and password-alert sending also check unexpired queue leases in source. The corresponding isolated cases remain unrun.
MAIL-01 and MAIL-03: isolated cases for valid, replaced and expired authentication-email queue attempts were added; they have not run.
MAIL-01 update: SMTP connection deadline setup errors now enter the retry path in source. Timeout, shutdown and delivery behavior remain unverified.
MAIL-05 — Welcome email: source queues a welcome message transactionally after verification. Isolated replay, insertion-failure rollback, lease and suspension cases and a Mailpit delivery assertion are authored but unrun. Delivery, retries and content remain unverified.
AUTH-05 / MAIL-06 — Successful password login queues a generic sign-in security notice transactionally in source. Added isolated and Mailpit assertions remain unrun; flood controls and delivery are unverified.
An isolated login-alert failure case checks session rollback; it has not run.
AUTH-03 update: verification expiry now uses the database clock in source; an expired-code case is authored but unrun.
AUTH-05 update: new password-login sessions now use the database clock for their 24-hour expiry in source; an isolated lifetime assertion remains unrun.
AUTH-05 / AUTH-08 update: post-lock reset-token and session expiry checks use the advancing database clock in source. Lock-wait and expiry behavior remains unverified.
AUTH-07 update: rate counters saturate safely in source; the maximum-value isolated case has not run.
UI-03 update: session-expiry guidance now propagates to request handlers. The helper test and frontend build pass; browser and backend integration remain unverified.
An isolated expired-session revocation case was added but has not run; it does not exercise the lock-wait boundary.
REFERRAL-01 update: final listing expiry validation uses the advancing database clock in source. An expired-listing case has not run and does not cover expiry while waiting for locks.
JOB-SEARCH-07 update: an isolated case covers viewing and removing an expired saved listing and rejecting a new save; it has not run.
JOB-SEARCH-07 update: the list has a retry control and checks response shape in source. Frontend build passed; browser error recovery remains unverified.
JOB-SEARCH-07 / APP-01 update: discovery now separates saving a job from tracking an application. Frontend build and existing helper tests pass; browser and backend behavior remain unverified.
JOB-SEARCH-07 update: a full-stack API journey was added and passes Python syntax parsing, but has not been executed.
JOB-ALERT-01 update: saved-search filter validation and search arguments are available for shared matching in source. The new Go validation case has not run; delivery remains unimplemented.
JOB-ALERT-01 update: a bounded matching helper now reuses search filters in source; it is not connected to delivery and has not run.
An isolated search-parity and paging test was added for the matching helper; it has not run.
JOB-ALERT-01 update: direct-handler settings ownership and scheduling cases were added; they have not run and the handler remains unregistered.
JOB-ALERT-01 update: migration 030 adds a generation marker and source updates it when frequency or filters change. Scheduling, concurrency and migration behavior remain unverified.
JOB-ALERT-01 update: migration 031 and an unrecorded-match selector prepare per-listing deduplication; neither is connected to delivery or verified.
JOB-ALERT-01 update: migration 032 and an unwired in-app alert batch function were added. Existing matches are included on first use; worker integration, email, preferences, UI and all database/concurrency checks remain outstanding.
JOB-ALERT-01 update: an isolated due-run and duplicate-prevention case was authored; it has not run.
An isolated notification-insertion failure and retry case was added; it has not run.
An isolated two-worker batch case was added; it has not run and does not prove concurrent delivery behavior.
JOB-ALERT-01 update: in-app notices summarize each batch with a count and saved-search name. Revised content assertions have not run; direct listing navigation remains missing.
JOB-ALERT-01 update: an unwired bounded due-search scanner was added; its isolated repeat-run case has not run. Retry fairness and worker integration remain outstanding.
JOB-ALERT-01 update: migration 033 adds a five-minute per-search retry delay in source. It and the generation checks remain untested; monitoring and worker integration are missing.
JOB-ALERT-01 update: the batch rechecks retry delay under lock and preserves retry-write errors in source. An isolated case is authored but unrun.
JOB-ALERT-01 update: an administrator-only aggregate monitoring endpoint was added in source. Authorization, privacy, operational alerts and worker health remain unverified.
The aggregate endpoint now distinguishes scanner-eligible due searches; its count assertion has not run.
JOB-ALERT-01 update: notification search context and obsolete labeling are added in source; migration, triggers and browser behavior remain unverified.
JOB-ALERT-01 update: current alerts can navigate to the expanded saved-search panel in source; specific-search selection and browser verification remain outstanding.
The corresponding saved-search entry is now marked when present; browser navigation and stale-notice behavior remain unverified.
The page reports when that search is absent after a successful list load; the frontend build passed, but browser and authorization behavior remain unverified.
JOB-ALERT-01 update: in-app scanning is connected behind a default-off worker environment switch. Worker, delivery, settings, email and restart behavior remain unverified or incomplete.
An isolated actual-worker scanner case was authored but has not run.
JOB-ALERT-01 update: encrypted opt-in email queueing and pre-send checks are added in source. User preferences, cancellation, SMTP, retry and all database verification remain outstanding.
JOB-ALERT-01 update: backend preference and pending-message cancellation are added in source; user-facing controls and all database, SMTP and concurrency checks remain outstanding.
An isolated claimed-message opt-out and recipient case was added but has not run.
JOB-ALERT-01 update: the API and UI allow disabling a previously enabled alert while the feature switch is off. The frontend build passed; isolated ownership, switch and browser cases remain unrun.
Previously enabled alert emails can also be turned off in source when capability is unavailable; backend and browser behavior remain unverified.
JOB-ALERT-01 update: queue claims skip job-alert mail while the worker switch is off; in-flight sends and exhausted-lease cleanup can still complete. This behavior has not been tested.
An isolated paused-versus-enabled queue-claim case was added but has not run.
The isolated case also checks that paused job alerts do not block claiming another email kind; it has not run.
An isolated expired-lease pause and recovery assertion was added; it has not run.
An isolated exhausted-lease cleanup assertion was added; it has not run.
An isolated stale-attempt completion assertion was added; it has not run.
An isolated failed-attempt, delayed retry and successful-completion sequence was added; it has not run.
Unchanged alert-email preferences are omitted from saves; a helper test and frontend build pass, while browser and backend behavior remain unverified.
Alert-frequency changes refresh the list after either outcome in source; frontend build passed but network-failure and browser behavior remain unverified.
Isolated queued-email cases for search changes and deletion were added but have not run.
The expiry check runs after acquiring the code row lock; expiry while waiting for that lock remains unverified.


2026-11-29 account deletion: the local working copy removes linked OAuth identifiers and authorization state, MFA secrets, recovery codes and pending challenges transactionally on successful password-reauthenticated deletion. Isolated PostgreSQL TestAccountDeletionReauthAndSessionRevocation passed including incorrect-password preservation. OAuth-only deletion, provider-side revocation, backup retention and live browser tests remain outstanding. MASTER_REQUIREMENTS_INVENTORY.md lists prompt bullets as unassessed and is not a completed requirements assessment.

2026-11-29 backup update: synthetic single-table backup/restore rehearsal passed in isolated PostgreSQL; see BACKUP_RESTORE_VERIFICATION.md. Full application-schema restore and production backup/retention/encryption remain unverified.

2026-11-29: isolated backup/restore passed on a freshly migrated application schema with a synthetic probe; representative application-data restore and production backup policy remain unverified.

2026-11-29: isolated restored synthetic user, job and linked application data validated after fixture correction. Production backup scheduling and restoration remain unverified.

2026-11-29: isolated tests passed for application ownership, job-verification authorization, notification ownership/preferences, and rejecting Google OAuth completion for suspended, deleted or MFA-enabled accounts. Notification test needed a longer bounded test context after an initial timeout. These results update older unrun notes but do not verify all requirements or live behavior.

2026-11-29: isolated PostgreSQL reminder scheduling, interview email queue/opt-out, and authentication rate-limit concurrency tests passed; production delivery and UI acceptance remain unverified.

2026-11-29: isolated job search/filtering and login/password-change/session-revocation concurrency tests passed; browser, load and hosted acceptance remain unverified.

2026-11-29: full backend Go package suite passed with isolated local PostgreSQL (260.518 seconds; separately opt-in backup fixture skipped in this run and separately exercised). This updates older notes saying tests were unrun; it does not establish full feature, browser, live provider or production verification.

2026-11-29: updated Vite 6.4.1 to 6.4.6 after npm audit reported a high-severity development dependency advisory. npm ci now reports zero known vulnerabilities; frontend build and 27 tests passed. A rebuilt production image and deployed validation remain outstanding.

2026-11-29: referral read receipts added locally; isolated authorization and migration tests passed. Browser and production verification, large-history receipt behavior, and real-time messaging remain outstanding.

2026-11-29: read-receipt batch now marks only listed received messages; isolated checks passed for authorization, blocking, mixed-batch rejection and preserving unlisted messages. It still uses polling and awaits browser verification and deployment.

2026-11-29: unread referral-message indicators added locally, with isolated access/block/count tests and clean/existing schema tests passing. Browser acceptance and real-time updates remain outstanding.

2026-11-29: selected account-data export implemented locally with isolated ownership, message-scope and secret-exclusion tests. The UI discloses included categories and the 1,000-record limit. Full data-category coverage, large exports and browser/live acceptance remain incomplete.

2026-11-29: selected account export additionally includes saved jobs, outgoing referrals and owned notifications; isolated test and frontend checks passed. Not all data categories are included and the 1,000-record-per-section limit remains.

2026-11-29 AUTH-06: local Google completion now transitions MFA-enabled users to a one-use MFA challenge; isolated account-state, invalid/valid code and replay checks passed. Real Google-provider, browser and deployment acceptance remain outstanding.

2026-11-29: optional PostgreSQL-backed SSE invalidation and polling fallback added for referral messages and notifications; isolated database/stream, hub concurrency and frontend parser tests passed. Browser, multi-instance, load and hosted acceptance remain unverified. This is not Redis integration or a durable event log; see LIVE_UPDATES.md.

2026-11-29: live listener reconnect after a single deliberately terminated isolated test connection passed; Nginx privacy and stream configuration changes await actual Nginx validation. Real browser, production outage and load acceptance remain pending.

2026-11-29: proposed Nginx privacy and live-update configuration passed syntax validation; actual runtime behavior and rebuilt-image acceptance remain pending.

2026-11-29: proposed Nginx static privacy routes passed a temporary loopback check; the streaming proxy test failed and remains unverified. That test affected the local frontend container's /dev/null; the container was restarted and its device and local HTTP response restored.

2026-11-29: corrected temporary Nginx proxy test passed for forwarding a synthetic live event before upstream close. Rebuilt-image, browser and hosted proxy verification remain outstanding.

2026-11-29: an isolated two-browser synthetic referral-message and read-receipt smoke test passed, with message delivery measured at 901 ms. This supersedes earlier notes saying no browser interaction had run, but does not verify all browsers, hosted Render, Nginx integration, failure modes or production capacity.

2026-11-29: two independent PostgreSQL listener hubs in one process received a synthetic event. Two-browser unread indicator, message and read-receipt smoke tests passed with live updates enabled and with polling fallback. Separate deployed processes, hosted proxy, load and production acceptance remain unverified.

2026-11-29: the isolated browser live-update smoke test passed across two separate local Go server processes using a shared synthetic PostgreSQL schema; it checked unread indicator, message and read receipt. Hosted Render, load balancers, load and production acceptance remain unverified.

2026-11-29: local Chrome smoke tests passed for a synthetic OAuth-to-MFA completion flow and selected-account-data download. This verifies neither real Google callback nor all data categories or hosted behavior.

2026-11-29: optional protected aggregate metrics endpoint added and local authorization/database-failure/isolated-PostgreSQL checks passed. Prometheus deployment, dashboard, alerting, latency metrics and production monitoring remain incomplete; see OBSERVABILITY.md.

2026-11-29: local-only Prometheus/Grafana configuration, dashboard and alert rules added. Compose/YAML/JSON validation, promtool rule tests and raw endpoint exposition parsing passed. Actual running monitoring, alert routing, persistent retention and hosted production acceptance remain incomplete.

2026-11-29: local Prometheus scrape and synthetic credential-failure/recovery test passed. Grafana rendering, alert delivery and hosted monitoring remain unverified.

2026-11-29: local Prometheus detected a synthetic scrape failure, fired a test-threshold alert and recovered after token restoration. External alert notification delivery and hosted operations remain unverified.

2026-11-29 core check: current local backend suite passed against isolated PostgreSQL (267.074 seconds; opt-in browser and backup fixtures skipped in that run), frontend build and 29 tests passed. Hosted homepage/health/privacy/jobs returned 200 and protected applications/referrals/sessions returned 401 without authentication. Hosted end-to-end workflows and undeployed local changes remain unverified.

2026-11-29: account deletion now checks MFA when enabled; isolated PostgreSQL regression passed for failed and successful reauthentication and non-MFA compatibility. Concurrency, browser, Google-only deletion and production acceptance remain open.

2026-11-29 AUTH-06: old MFA recovery codes and pending challenges are removed on disable and upon confirming a new setup; isolated lifecycle regression passed. Concurrency/session-revocation and hosted acceptance remain open.

2026-11-29 AUTH-06/AUTH-07: MFA settings now rate limit and recheck session after account locking. Isolated tests passed for session revocation while waiting and confirmation throttling. Full concurrency stress, browser and hosted verification remain outstanding.

2026-11-29 AUTH-06/AUTH-07: isolated database tests observed pending MFA and Google OAuth completions waiting on an account lock, then revoked the respective challenge or authorization and verified no new session was issued. Full concurrency stress and hosted provider acceptance remain outstanding; these changes are local.

2026-11-29 AUTH-06: isolated callback and completion tests distinguish expired authorization (400) from a synthetic database query failure (503). Real Google provider, network outage and hosted acceptance remain unverified.

2026-11-29: selected account export includes application status history and stored notification preferences. Isolated owner/isolation regression passed; other data categories and large exports remain incomplete, and the new fields have not been verified in a browser or on Render.

2026-11-29: synthetic Chrome download verified newly added application status history and notification preferences in the exported JSON, with selected isolation/secret exclusions. Full export coverage, large datasets and hosted acceptance remain outstanding.

2026-11-29: selected account export now includes interview history, application reminder time and board position; isolated owner/isolation regression passed. Complete export coverage, large datasets, browser verification of these fields and hosted acceptance remain outstanding.

2026-11-29: account export includes structured posted-job details, with skills as a JSON array; isolated ownership regression passed. Remaining categories, large exports, browser and hosted verification remain open.

2026-11-29 APP-07/APP-08/APP-10: isolated application and interview reminder tests passed, including email queue and opt-out checks (40.642 seconds total). Real delivery, worker reliability and hosted acceptance remain open. Application reminders are one-shot; recurrence is absent, although the master prompt's reminder bullets do not explicitly specify it.

2026-11-29: current local backend suite passed against isolated PostgreSQL (266.181 seconds), including new OAuth, MFA and export regressions. Browser and backup fixtures were skipped in that suite and have separate limited evidence; this does not establish hosted acceptance or completion of all requirements.

2026-11-29: saved-search export preserves filters as structured JSON and includes alert frequency; isolated ownership regression passed after correcting its synthetic alert fixture. Browser, hosted and complete-export acceptance remain open.

2026-11-29 MAIL-01: isolated worker-loop retry after a simulated provider failure and loop restart passed using a synthetic welcome email and manually accelerated retry. Real delivery, OS process crash, timing and hosted worker recovery remain unverified.

2026-11-29 MAIL-01: actual worker loop recovered a synthetically expired processing lease and delivered to a simulated provider in isolated PostgreSQL; encrypted failed-mail retention and retry scheduling were also checked. Real provider, crash and hosted recovery remain unverified.

2026-11-29 OpenAPI: partial machine-readable contract covers five routes and passed YAML parsing; comprehensive schemas, all routes, contract tests and Swagger UI remain incomplete.

2026-11-29 OpenAPI: preliminary document expanded to nine routes including sign-in and recovery; YAML parsing passed. Complete contracts and Swagger UI remain outstanding.

2026-11-29 OpenAPI: partial documented-route drift check passed for nine operations; complete endpoint coverage, OpenAPI validation, runtime contract tests and Swagger UI remain outstanding.

2026-11-29 export limit: isolated test confirmed explicit 413 and no partial records for a section exceeding 1,000. This validates failure behavior only; scalable export remains incomplete.

2026-11-29: selected account export now streams without the previous 1,000-row section limit, with a single repeatable-read snapshot and incomplete JSON on a mid-stream error. Isolated 1,001-record and failure-injection checks passed; browser, write-timeout/proxy, large-scale load and complete data-category coverage remain open.

2026-11-29: synthetic Chrome downloaded and parsed the streamed account export containing 1,001 notifications, with selected ownership/secret checks. Hosted proxy, much larger data volumes and complete data-category coverage remain open.

2026-11-29: account export includes participant connection records and user-created blocks. Isolated ownership/privacy checks passed; browser, hosted and full-category coverage remain incomplete.

2026-11-29: account export uses a bounded two-minute transaction and requests a matching write deadline. Isolated deadline instrumentation and export checks passed; real slow-client, proxy, hosting and load tests remain open.

2026-11-29: local HTTP export completed across a synthetic response delay longer than the test server's ordinary timeout, verifying the per-export deadline on a real connection. Slow-reading clients, expiry, proxies and hosted operation remain unverified.

2026-11-29: per-process account export concurrency is limited to two; capacity and isolated export tests passed. Distributed coordination and load/fairness/hosted checks remain open.

2026-11-29: isolated two-concurrent-export saturation and capacity recovery test passed; distributed, real-client load and hosted checks remain open.

2026-11-29 résumé management: unconnected preliminary PDF/DOCX validation helper and synthetic tests added. Upload, replacement/deletion, private storage, authorization, expiring downloads, malware scanning and production object-storage integration are not implemented; signature/ZIP checks alone are not a safety guarantee.

2026-11-29 résumé: preliminary unconnected local storage adapter and isolated tests added; it assumes a trusted private existing directory. No endpoint, ownership, scan, cloud object storage, expiring access or UI yet. Windows ACL and race guarantees are unverified.

2026-11-29 résumé: unconnected ClamAV INSTREAM client and simulated protocol tests added; real scanner, endpoint enforcement, private transport, object storage, authorization and UI remain unimplemented or unverified.

2026-11-29 résumé: unexposed fail-closed validation/scan/store pipeline added and tested with synthetic dependencies. No runtime configuration or user workflow exists; real scanner, object storage, ownership, transactional association, orphan cleanup and browser acceptance remain incomplete.

2026-11-29 résumé: owner metadata and durable cleanup queue groundwork added, with replacement/deletion and migration tests passed in isolated PostgreSQL. Cleanup processing, upload/download authorization, production storage, scanner and UI remain incomplete.

2026-11-29 résumé: a preliminary unconnected cleanup helper and isolated missing-file retry test were added. No worker or upload route is enabled; real object deletion, races, cloud semantics and full workflow remain incomplete.

2026-11-29 résumé cleanup: isolated retry test verified storage-error queue retention and actual deletion of a synthetic D:-local object. Cleanup remains unconnected, and concurrency, cloud storage and full workflow remain outstanding.

2026-11-29 résumé cleanup: completed object keys remain as tombstones and helper rejects their reuse; isolated deletion and migration tests passed. Concurrent insertion/cleanup, retention, worker, cloud storage and full workflow remain open.

2026-11-29 résumé: one object-association versus cleanup concurrency ordering was tested using a shared PostgreSQL advisory lock and tombstone. Full concurrency, worker, production storage and user workflow remain incomplete.

2026-11-29 résumé: unexposed owner-scoped removal helper passed isolated ownership and idempotency checks; upload, deletion UI/API, cleanup worker, cloud storage and transactional orphan recovery remain incomplete.

2026-11-29 résumé: unexposed owner-scoped read and integrity checks added and tested with isolated local files. HTTP authentication, concurrent revocation, production storage and complete download workflow remain outstanding.

2026-11-29 résumé: unstarted cleanup loop passed an isolated transient failure/retry/cancellation test. Runtime configuration, worker deployment, cloud storage and full upload/download workflows remain incomplete.

2026-11-29 résumé: local storage now compares the opened file with the inspected file; focused tests passed. Hostile filesystem races, ACLs, production object storage and complete user workflow remain unverified.

2026-11-29 résumé: replacement metadata rollback and suspended-account rejection passed isolated database tests. Upload orphan handling, commit ambiguity, real scanner/storage and user-facing workflow remain outstanding.

2026-11-29 résumé: unexposed short-lived owner/object-bound download-token helper passed focused unit tests. No authenticated link, endpoint, revocation integration, secret configuration, object storage or complete user workflow exists yet.

2026-11-29 résumé: unexposed upload-reservation schema/helper and account-deletion transfer to cleanup passed isolated migration and deletion tests. Reservation finalization, expiry recovery, reserved-key writes, crash/concurrency tests and the user workflow remain incomplete.

2026-11-29 résumé: preliminary expired-reservation recovery passed an isolated active/expired transfer test. No worker invokes it; upload finalization, concurrency and full workflow remain incomplete.

2026-11-29 résumé: unexposed reservation finalization passed isolated success, rollback and expired-reservation tests. Object writes, concurrency, worker deployment, real storage and user workflow remain incomplete.

2026-11-29 résumé: unexposed local reserved-write/finalization orchestration passed synthetic scan and local database/file tests. Real scanning, HTTP/session security, recovery/concurrency, cloud storage and user workflow remain incomplete.

2026-11-29 résumé: internal upload checks session under account lock before reservation and file write; isolated revoked-session regression passed. Concurrent race and complete HTTP/production workflow remain open.

2026-11-29 résumé: a blocked internal upload rejected a session revoked while waiting for the account lock in an isolated database test. Other concurrency orderings and the complete user-facing workflow remain open.

2026-11-29 résumé: default-disabled experimental authenticated local PUT route added. Disabled/unsafe scanner/unauthenticated cases passed; HTTP success, real scanning, proxy sizing, cleanup deployment, read/delete API, cloud storage and UI remain incomplete.

2026-11-29 résumé: default-off local PUT handler passed authenticated success and invalid-file checks against a synthetic scanner and isolated storage. Real scanner, failure paths, proxy, cleanup deployment, read/delete API, UI and cloud storage remain outstanding.

2026-11-29 résumé: experimental default-off owner GET/DELETE handlers passed isolated synthetic upload/download, cross-account denial and deletion tests. Cleanup worker deployment, expiring link integration, real scanner, UI, proxy and production storage remain incomplete.

2026-11-29 résumé: capability-gated experimental local upload/download/delete UI added; build and disabled-capability check passed. Real scanner, browser, accessibility, session error handling, worker, signed links and production object storage remain incomplete.

2026-11-29 résumé: isolated Chrome smoke passed upload, download and delete with a synthetic scanner and local storage. Real scanner, browser privacy/accessibility, cleanup deployment, signed links, proxy and production object storage remain outstanding.

2026-11-29 résumé: opt-in local cleanup worker role added; isolated loop test passed for retry and expired reservation recovery. Process deployment, cloud object storage, real scanner, signed links and hosted acceptance remain incomplete.

2026-11-29 résumé: default-off local signed download URL requires both session and current object-bound token; isolated handler and token checks passed. Browser, log redaction, production storage/scanner and hosted acceptance remain outstanding.

2026-11-29 résumé: signed link uses a fragment and separate request header, and synthetic browser upload/download/delete passed. Header/response logging, real scanner, cloud storage, worker and hosted acceptance remain outstanding.

2026-11-29 résumé: Nginx upload path has a 5 MiB limit and passed syntax validation; actual proxied boundary and deployment tests remain outstanding. Local settings remain default-off.

2026-11-29 résumé: HTTP test passed for oversized upload and unavailable scanner preserving the existing file. No local ClamAV executable or image was found; real scanning and production workflow remain unverified.

2026-11-29 résumé: isolated HTTP test confirmed a prior object-bound download token is rejected after replacement. Concurrent replacement, real providers and hosted acceptance remain open.

2026-11-29 résumé: expiry recovery skipped a locked reservation in an isolated PostgreSQL test; broader upload/recovery races, real scanner and production storage remain open.

2026-11-29 résumé: cleanup failures now receive retry backoff so other due objects can progress; isolated failure, next-object and migration checks passed. Sustained production load and real storage remain unverified.

2026-11-29 résumé: synthetic scanner detection caused HTTP upload rejection and preserved the prior file in isolated testing. Real malware detection and production workflow remain unverified.

2026-11-29 résumé storage: unconnected AWS SDK S3 adapter passed a synthetic loopback test for signed conditional upload/read/delete. Real provider, bucket policy, credentials, SDK dependency audit, worker/HTTP integration and hosted acceptance remain outstanding.

2026-11-29 dependency audit: fixed the SDK version flagged by GO-2026-5764; govulncheck reports zero reachable vulnerabilities and 20 module-level findings not apparently called. Project minimum Go raised to 1.24; actual Go 1.24 Docker/CI build and full dependency remediation remain unverified.

2026-11-29 résumé storage: simulated S3 oversized-object and cancelled-upload checks passed. Go 1.24 image build and real provider remain unverified; no new Docker image was pulled.

2026-11-29 résumé: S3 adapter implements shared store interface and passed synthetic CRUD tests; request cancellation, runtime wiring, reservation workflow and actual provider remain incomplete.

2026-11-29 résumé: cleanup supports context-aware S3 deletion; synthetic cancelled-delete and storage tests passed. S3 worker wiring and integration remain incomplete.

2026-11-29 résumé: S3 cleanup integration passed against isolated PostgreSQL and a synthetic loopback S3 service with an accelerated retry. Real provider, runtime worker configuration and production acceptance remain open.

2026-11-29 résumé: simulated S3 cleanup refuses an object still referenced by an account; isolated database integration passed. Real provider and concurrent production behavior remain unverified.

2026-11-29 résumé: shared reserved-upload orchestration supports an S3 write callback; isolated injected failure preserves the prior record and reservation. Real S3 upload, runtime integration and hosted verification remain incomplete.

2026-11-29 résumé: reserved S3 upload and metadata replacement passed an isolated database/synthetic storage test. Real scanner, provider, runtime integration and production acceptance remain incomplete.

2026-11-29 résumé: local workflow and simulated S3 integration passed together after shared upload refactor (57.995 seconds); real provider and production acceptance remain unverified.

2026-11-29 résumé: S3 read, owner separation and content integrity passed against isolated PostgreSQL and simulated storage; production runtime and real provider remain outstanding.
