# Professional edition — implementation and verification status

This is an incremental prototype, not a certified production release. Existing functionality is retained from Loading UI edition. Added profile editing, company connection search, admin-only review and report resolution, job reporting, referral participant messaging, application activity history and persistent theme selection. Review badges mean administrator review, not independently verified employment opportunities.

## Administrator provisioning (local development only)
Register an account you control, then use the database operator's authorized console to set that account's role to admin. Example in PowerShell: `docker compose exec db psql -U referbridge -d referbridge` then `UPDATE users SET role='admin' WHERE email='your-account@example.com';` Do not expose database access publicly. Member and admin roles are enforced by the backend; referrers are job owners. Admin navigation is visible to members but endpoints reject access.

## Not implemented / incomplete
Email verification, OAuth, MFA, remember-me, session management UI, account deletion, secure cookie migration, durable email queue, Redis, résumé upload, job alerts, notification center, full application kanban, advanced pagination/sorting, full modular refactor, OpenAPI, comprehensive audit logs, production monitoring/deployment, backups, comprehensive automated browser/accessibility/performance/security tests. Existing password recovery requires runtime verification. Activity history currently tracks application changes only. Theme coverage needs visual QA.

## Verification
Go source formatted; Go test blocked by missing module dependencies/go.sum. React build blocked by missing Vite. Docker unavailable. No live SMTP or PostgreSQL test performed. Run existing verify.ps1 and smoke_test.py locally; manually verify new endpoints and UI before claiming functionality. Existing CI does not cover all new features.
