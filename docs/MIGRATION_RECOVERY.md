# Migration and recovery runbook (unverified)

This is a draft for a database operator. No backup, restore, rollback or production migration has been demonstrated in this environment. Do not deploy on the strength of this document.

## Before an upgrade

1. Identify the exact application and worker image versions, target database and environment. Confirm that the destination is correct independently; do not infer safety from a database name or a connection URL alone.
2. Arrange a maintenance window and stop incompatible API and worker versions before a schema change. Startup checks do not stop already-running older processes. The API and worker currently both attempt migrations and need the required database privileges.
3. Create an encrypted, access-controlled, point-in-time-consistent backup using the deployment's approved PostgreSQL tooling. Retain the stable email queue encryption key separately through the approved secret-management process. Losing that key makes queued encrypted payloads unreadable; do not put it in the backup manifest, logs or command history.
4. Restore a copy into a separate disposable environment and verify data, migration ledger, permissions and representative user workflows. Record the backup identifier, restore destination, application version, operator and outcome without recording credentials or personal data. A backup is not proven usable until a restore is tested.
5. Run the release's clean-schema, existing-schema, full integration and rollback rehearsals in isolation. Investigate every failure and skipped test before proceeding.

## Startup failures

The current migration runner stops if it sees an unknown migration, a ledger gap, a checksum mismatch or an SQL error. The migration chain and ledger changes are executed in a single transaction under an advisory lock. This is source-level behavior, not a verified recovery guarantee.

- Stop repeated restarts and keep the database and logs intact. Record the application version and generic error; logs may contain sensitive operational information and must be protected.
- Confirm whether another version is still running, compare the deployed artifact with the expected migration files, and inspect a read-only copy of the ledger. Never edit or delete ledger rows merely to make startup pass.
- Investigate on a restored disposable copy first. If the deployed artifact is wrong, use the correctly matched artifact only after verifying compatibility. If the database or history is damaged, follow an approved recovery procedure with a database operator; no automatic repair is implemented here.
- A database carrying newer migrations is not automatically compatible with an older binary. The application has no verified down migrations. Returning to an older binary alone is not a database rollback.

## Recovery decisions

A restore can discard changes made after the backup. Determine the recovery point and impact with the responsible operator before any restore. Restore only to an explicitly selected target, verify it in isolation, and follow the organization's approved cutover process. Preserve the original backup and document what was restored, when, by whom, and which checks passed or failed. Reconcile queued and already-delivered email carefully: delivery is at least once, and a recovered queue may produce duplicates. There is no demonstrated automated reconciliation.

## Evidence still required

- Successful clean and legacy-schema migration, concurrent startup and ledger-failure tests.
- An actual isolated backup and restore, including application records, session behavior, audit records and queue-key handling.
- Tested upgrade and recovery procedures for the intended deployment platform, plus a documented recovery point and recovery time objective.
- A plan for incompatible rolling versions, least-privilege database roles, audit retention, and post-restore email handling.
