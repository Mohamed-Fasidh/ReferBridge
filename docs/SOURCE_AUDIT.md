# Source audit

The baseline is a compact Go net/http application with a React/Vite UI, PostgreSQL initialization SQL, a development Compose file, a GitHub Actions workflow and a Python smoke test. Authentication uses salted PBKDF2, but registration immediately signs in, session bearer tokens are stored in plaintext, and there is no verification, suspension enforcement, brute-force protection, MFA or session management. The reset email uses a non-durable goroutine. A failed or restarted process can lose email.

Job owners can delete jobs; application and referral mutations include ownership or participant predicates. These controls need live authorization regression tests. Administrative authorization checks a database role, but verification is a bare boolean toggle without an evidence workflow or audit history. The badge must not be represented as independent verification. Messages are participant scoped but lack pagination, real-time transport and abuse controls. Profile visibility and private resume storage do not exist.

The database schema is executed at startup rather than through versioned migrations; it includes trigger replacement and has no tested rollback. Cascading deletion of jobs deletes applications and referrals. There is no backup or restore verification. No Redis, persistent job worker, production deployment, infrastructure as code, monitoring, OpenAPI, dependency lockfiles, browser tests, accessibility tests or performance evidence was found. Frontend rendering alone cannot establish integrated functionality. The existing CI uses a fresh database in its own job, but its checks have not been observed remotely.

Additional baseline risks: duplicate account registration returns a distinct conflict, no registration password confirmation, no application-wide security headers, no request rate limits, no graceful shutdown, no session-token hashing, no production configuration validation, and no full automated security review. Treat this as a prototype, not production ready. This audit is preliminary; complete the file-by-file and requirement-level review as implementation continues.

## Job review workflow

Listing owners can submit a written description of evidence. A different administrator can approve or reject with a written note; an administrator can later revoke an approval. Decisions update the request and append a review-history record and safe administrative audit event in one database transaction. The service does not retrieve links or independently authenticate submitted evidence. Reviewers must follow a documented verification policy before approving; that policy and its operational review are not yet complete.

The public listing query derives its badge from an approved review request. Existing `jobs.verified` values are retained for data preservation but do not produce a badge. Evidence is returned only through the administrator review endpoint; an owner can see their requests and decision notes. This implementation and its migration, authorization, concurrency and audit behavior have not been exercised against a live database. Do not claim independent verification or deploy based on this source change.

## Networking changes under development

Migration 014 introduces private-by-default profiles and a connection workflow with pair locking and notification events. These are source changes, not verified behavior. Subsequent source changes add checks to referral and message endpoints, but these checks have not been exercised against a database; the newer profile-view interface and connections-only access remain unverified. The feature requires integration, abuse, privacy and concurrency testing before use.
