# Database migrations and recovery

The API now loads embedded `backend/migrations/*.sql` in filename order. It acquires a PostgreSQL transaction advisory lock, records each filename and SHA-256 in `schema_migrations`, rejects changed applied files, and commits the batch together. The historical `backend/schema.sql` is a reference snapshot and is not run at startup. Add new migrations under a new filename; never edit an applied migration.

The first migration is based on the previous idempotent startup schema and is intended to upgrade its existing schema without deleting rows. It replaces an application-activity trigger within its transaction. Compatibility with clean and representative existing databases is **not verified**. Existing sessions become unusable and existing users must verify email under the current account migration; recovery and user communication need testing before any upgrade. Run the isolated migration tests and restore a verified backup in staging before considering deployment.

There is no automatic down migration. Do not delete user data or assume SQL reversal is safe. The operational rollback plan must be based on a tested, consistent backup and restoration to an isolated database, followed by application/database compatibility checks. Backup encryption, retention, restore automation and production rollback verification are not yet implemented.

The migration integration test runs only when explicitly enabled with a local database named `referbridge_test`; it creates uniquely named schemas and leaves them in place. Do not enable it against a database containing user data. See `TESTING.md`.

## Application data migration

`005_application_tracking.sql` snapshots each existing linked job's title and company, makes the job reference nullable and changes its foreign key to `ON DELETE SET NULL`. A removed job should no longer delete the user's application. Existing statuses are copied once as `migration_snapshot` events at migration time, with no claim about when a historical change happened. New inserts and actual status changes append separate history events. Notes, editable snapshots and timestamps are added.

This migration assumes the baseline single-column applications-to-jobs reference; it rejects an unexpected composite reference. It has not been tested on a clean database or a representative existing schema. Back up and test restoration before any use with existing data. Application deletion intentionally deletes that application's status history; retention policy and user-facing data export coverage need further review.

## Application board ordering

Migration 006 assigns a starting position within each owner's status column. The move endpoint updates a card's status and position in a transaction; application creation, editing, deletion and board moves acquire the owner's user-row lock to serialize concurrent board mutations. The UI offers drag-and-drop, a status selector and move-up/move-down buttons. Reordering is disabled while filters are active so hidden cards do not cause ambiguous moves.

These behaviors have not been tested against PostgreSQL or in a browser. Reindexing a destination column currently updates each card individually, so performance for large boards has not been measured. A general pagination and scalability strategy remains necessary.

## Interview scheduling

Migration 007 stores an interview's absolute timestamp and an IANA time-zone identifier, with schedule, reschedule and cancellation events. The browser entry form uses its current time zone and converts the selected local minute into an ISO instant. It rejects nonexistent times and checks for repeated local times within a three-hour window; alternate time-zone selection and unusual larger clock transitions have not been handled. The browser and server time-zone databases can differ and must be tested before deployment. User-owned application joins constrain access to interviews and their history in the source.

Interview reminder source is described below; a frontend calendar view exists but is not yet verified with live data. A complete retention policy remains unimplemented. Database migrations, ownership checks, timezone handling in the deployed runtime and browser behavior remain unverified.

## Notification data

Migration 008 adds owner-scoped notification records, in-app referral/message preferences and transactional triggers for new referral requests, referral decisions and participant messages. The notification bodies are generic and do not copy the private message content. A unique recipient/event key deduplicates each generated event while its record exists. A database failure in notification generation also rolls back the originating referral or message operation; this availability tradeoff needs live failure testing.

The API exposes cursor paging, unread counts, mark-read, mark-all-read and deletion with owner predicates. The UI refreshes on a 15-second interval; this is polling, not real-time delivery. Preferences cover in-app referral, message and interview notices and opt-in interview email. Job, connection, application and security notifications and broader email preferences are not implemented. Trigger behavior, privacy, access control, migration compatibility, deduplication and UI behavior remain unverified against a running stack.

## Application analytics semantics

Migration 009 marks applications with only migration-time status snapshots as having unknown original creation dates. The analytics endpoint excludes those records from date-based cohorts and reports their separate total. This avoids assigning fabricated creation dates to legacy records. The selected range is inclusive in UTC and filters application creation time; later recorded status transitions are included. Deleted applications are excluded because their data and history have been deleted.

"Reached applied" and "reached interview" mean the corresponding status was recorded at least once. Application conversion is reached-applied divided by the cohort size. Interview-stage conversion is the count with a recorded interview status after an applied status, divided by the count that reached applied. A zero denominator returns an unavailable rate, not zero. These are workflow-stage metrics, not measures of offers or completed interviews. The current view is not a substitute for a full historical analytics system, and metrics will change when records are deleted or statuses are updated.

The frontend date and rate formatting tests pass. Migration correctness, query calculations, ownership, timezone boundaries and browser rendering remain unverified against the actual service.

## In-app interview reminder processing

Migration 010 adds an interview reminder preference, a schedule-generation counter and durable delivery records. The existing email-worker process also scans for eligible verified, non-suspended users' interviews starting in the next 24 hours. Each candidate is rechecked under user and interview locks, and its delivery record and in-app notification are committed together. The generation counter allows a new reminder after a schedule changes, including when the same time is chosen again. Deleting a notification does not delete its delivery record. A reschedule, cancellation or interview deletion marks earlier notices as no longer current.

The worker checks in batches of 25, approximately every 30 seconds while it is running; no delivery-time guarantee has been established. If the worker is unavailable for the whole lead window, no catch-up reminder is generated after the interview starts. Opt-in interview email reminder source is described below; configurable lead time, queue monitoring and real-time delivery are not implemented. Scheduler, opt-out, concurrency, failure recovery and notification lifecycle tests are authored but have not run against PostgreSQL. The frontend displays stale notices and links to the interview list; browser behavior is unverified.


## Interview email reminders

Migration 011 adds an email preference (off by default), per-generation email delivery records and links to queued messages. The scheduler can queue email independently of in-app reminders. It stores an encrypted identifier payload and the recipient in the existing email queue, then the worker rechecks the current interview generation, account status and email preference before sending. Pending emails are cancelled on reschedule or cancellation; disabling email cancels pending queue entries and permits a later opt-in to queue them again.

Delivery remains at least once: SMTP may accept a message just before a worker crash. An interview change or opt-out can also race with an SMTP transaction after the final database check; an email already being sent cannot be recalled. In-flight entries are conservatively retained in the delivery ledger, so re-enabling email may not recreate an already claimed but unsent message. No local Mailpit, retry, cancellation-race or production SMTP test has run. Email addresses are stored in the queue as delivery metadata; payloads and credentials must not be logged. Review retention and encryption-key management before deployment.


## Interview calendar

The calendar groups scheduled interviews by the viewer browser's local date and labels the browser time zone. It excludes cancelled events from the calendar while retaining them in the interview list. Month navigation and grouping utilities have frontend unit tests, including leap years and a UTC-to-local date boundary. Browser interaction, responsive layout, screen-reader behavior, time-zone database differences and live API integration remain unverified.

## Job search attributes

Migration 012 adds optional workplace, employment, experience, salary and skill attributes, along with full-text, skill and filter indexes. Existing listings retain a null posting date because their original posting dates are unknown; date filters exclude those records. New postings receive a database timestamp. Salary comparisons require a currency code and period, and listings missing the requested bound are excluded. Currency codes are syntax-checked, not validated against a complete ISO currency registry.

The versioned search endpoint uses parameterized filters, bounded pagination and a fixed sort whitelist. Search totals and pages are read within one repeatable-read transaction. Owner edits lock the listing and intend to revoke pending or approved review requests when content changes. This behavior, migration compatibility, full-text query performance, concurrent editing, index use and access control have not been tested on PostgreSQL. Saved-search and skill-matching source are described below; alerts, job expiry and duplicate detection remain unimplemented.


## Saved job searches

Migration 013 stores a name and validated search filters for each owner. The source normalizes skills and currency, limits each user to 100 searches, and scopes list, update, delete and run operations to the authenticated user. Running a saved search uses the same versioned search implementation, with optional page and page-size overrides. Saved searches do not automatically send alerts. Validation, database migration, the cap under concurrency, cross-user access and browser integration remain unverified against a running backend.


## Job recommendation logic

Recommendations compare normalized, comma-separated profile skills with the skills stored on each listing. Results are limited to 30, exclude the current user's own and already-saved jobs, and are sorted by the fraction of distinct listed skills matched, then the number matched, posting date and ID. The response exposes the actual matched skills and the number of distinct listed skills so the ordering can be explained. It does not use demographic attributes or claim to assess qualifications. Exact text matching can miss synonyms and incomplete listings; profiles with invalid skill lists must be corrected.

The ranking query, ownership, exclusion, scalability and its interaction with saved applications have not been tested against PostgreSQL. The system currently has no relevance feedback, job expiration filtering or fairness evaluation.

## Application reminders (migration 015; unverified)

Applications carry an optional reminder timestamp and generation counters. Notification preferences include an application in-app switch; notifications can reference an application. Changes to the scheduled time mark prior application reminders obsolete, and deletion retains obsolete notifications with their application reference cleared. The worker uses an account lock and a generation check to avoid repeat creation. Migration, concurrency and recovery behavior require isolated PostgreSQL tests.

## Application reminder email (migration 016; unverified)

A default-off email preference, delivery-generation records and queue references support opt-in application reminders. Pending queued messages are cancelled when the reminder changes or the application is deleted; opt-out cancels pending messages. A worker checks current generation, account and preference before SMTP. SMTP cannot atomically coordinate with cancellation, and a crash after SMTP acceptance can lead to a duplicate. Migration, race handling and live delivery require isolated tests.

## Professional profiles (migration 017; unverified)

Users gain text fields for work experience, education and professional links. Profile access uses the visibility and blocking rules introduced in migration 014; links are stored as text with HTTPS input validation. Migration, visibility and authorization require isolated verification.

## Referral history (migration 018; unverified)

Referral status includes withdrawn, and status history records subsequent transitions. Existing rows receive a migration-time snapshot rather than invented historical timestamps. A withdrawal creates a generic in-app notification for the listing owner subject to the existing preference. History still cascades with the referral when a listing is deleted; retention and migration behavior need verification.

## Referral retention (migration 019; unverified)

Referrals retain the listing owner and title/company snapshots, and the listing reference becomes nullable with ON DELETE SET NULL. Existing records are backfilled from their current listings. Participant access, blocks and notification routing use the retained owner. Messages and status history remain attached to the referral. Migration and concurrency behavior require isolated PostgreSQL testing; this supersedes the earlier note that listing deletion cascades to referrals.
