> **Work in progress — not ready for production.** Authentication and session behavior have changed; older demo and smoke-test instructions below describe the baseline and are obsolete. See [verification evidence](docs/FINAL_VERIFICATION.md), [traceability](docs/REQUIREMENTS_TRACEABILITY.md), and [test instructions](docs/TESTING.md). Do not run against an existing installation or real user data.

# ReferBridge
Independent portfolio prototype for job discovery and referral tracking. Not affiliated with Auraverse or Presio. Listings are user-submitted, not independently verified. Use fictional accounts and listings only.

## Run locally
Install Docker Desktop with Compose, start it, then run `docker compose up --build -d` from this directory. Open http://localhost:5173. Check `docker compose logs` if startup fails. Stop with `docker compose down` (retains database).

## Demo walkthrough
1. Register a fictional poster account with a unique demo password of at least 12 characters.
2. Post a fictional Go internship with company, location and description.
3. Sign out, register a second fictional account, search for the job, save it and request a referral.
4. Open Applications and change the status to applied. Open Referrals and check pending status.
5. Sign out and sign in as poster. Accept or decline the incoming referral. Sign in as applicant to see the decision.
6. Verify that a third account cannot change the referral or delete the job.

## Architecture
React/Vite → Nginx reverse proxy → Go net/http REST service → PostgreSQL via database/sql. SQL uses bound parameters, foreign keys, uniqueness and status constraints. Session tokens expire after 24 hours; UI stores token in memory. Job owners alone can delete their jobs and decide incoming requests. Application updates are scoped to their owner.

## API
All bodies are JSON. Protected endpoints require Authorization: Bearer TOKEN. IDs in POST bodies are strings.

| Method | Path | Body / query |
|---|---|---|
| GET | /api/health | none |
| POST | /api/register, /api/login | email,password |
| POST | /api/logout | none |
| GET | /api/jobs | q,location query |
| POST | /api/jobs | title,company,location,description |
| DELETE | /api/jobs/{id} | none |
| GET | /api/applications | none |
| POST | /api/applications | job_id |
| PATCH | /api/applications/{id} | status: saved/applied/interview/closed |
| GET | /api/referrals | none |
| POST | /api/referrals | job_id,message |
| PATCH | /api/referrals/{id} | status: accepted/declined |

## Verification
From backend run `go mod tidy`, `go test ./...`, `go vet ./...`. From frontend run `npm install`, `npm run build`. CI runs these checks. Commit generated dependency lockfiles after successful installation. Git initialization: `git init`, `git add .`, `git commit -m "Initial ReferBridge prototype"`.

## Job description alignment
Go: HTTP handlers and business rules. React/JavaScript: state, forms, fetch, filtering. PostgreSQL/SQL: five related tables, joins, constraints and parameterized queries. REST: GET/POST/PATCH/DELETE. HTML/CSS: responsive forms and accessible labels. Git: ignore rules and CI workflow. Testing: Go unit tests and manual multi-account acceptance walkthrough.

## Limitations and verification status
Source authored and Go formatting completed. Go dependency download failed due to unavailable network; tests, frontend build and live Docker integration are not verified. Docker is unavailable in the authoring environment. No lockfiles generated. This is a local prototype, not a production-ready service. Before public deployment review the PBKDF2 password configuration, add rate limiting, TLS, secret management, hashed session tokens, email verification, moderation, integration tests and security review. No external job verification or real referral delivery. Do not claim independent authorship or measured impact without doing the work and verifying it yourself.

## UI/UX edition

The responsive React interface uses a teal/slate design system, desktop sidebar and mobile navigation, searchable job cards, native modal dialogs, application status summaries, referral direction filters, and accessible form labels and focus indicators. Listings are explicitly labeled community listings, not verified jobs. Start with two local test accounts to exercise the referral workflow. No external referral service is connected.

Manual UI acceptance checklist: test desktop and narrow mobile layouts; keyboard navigation and Escape dismissal; registration and login; publish a listing; search by title and location; save a job; change application status; request a referral from a second account; accept or decline as the listing owner; verify error and empty states. Browser and full-stack acceptance remain pending.

## Reliability revision
Run `powershell -ExecutionPolicy Bypass -File .\verify.ps1` with Docker Desktop and Python installed. The integration suite creates two synthetic accounts, checks ownership, duplicate saves, application transitions, referral decisions, deletion and logout. It leaves synthetic accounts in the local database. CI runs the same suite against a fresh stack. Browser checks remain manual. This revision could not execute Go/npm builds because dependency DNS was blocked; Docker is unavailable in the authoring environment. Do not claim production readiness before successful local checks.

## Password recovery
Start Docker Compose, register a test account, click Forgot password, and enter its email. Open http://localhost:8025 to view the captured email in Mailpit. Click the link, enter matching new passwords, then sign in. Mailpit is local testing only; it does not deliver to external inboxes. For real delivery create `.env` with SMTP_HOST, SMTP_PORT (587 for STARTTLS), SMTP_FROM, SMTP_USER, SMTP_PASSWORD, SMTP_ALLOW_LOCAL_PLAINTEXT=false, and PUBLIC_URL (HTTPS public origin). Use credentials for an authorized sender. Never commit `.env`. Restart with `docker compose up -d --build`. SMTP implicit TLS port 465 is not supported. Reset links expire after 30 minutes, are single-use, and invalidate existing sessions. Requests for the same account are throttled for two minutes. Delivery is asynchronous and best effort; production deployments should add a durable mail queue and gateway rate limiting.

## Loading feedback
Authentication and recovery buttons show request-driven spinners. Job and record loading show spinners; other mutations show a shared processing indicator. Duplicate mutation submissions are guarded. Reduced-motion preferences are respected. Verify success and failure paths in a running browser.

## Professional edition
See [PROFESSIONAL_STATUS.md](PROFESSIONAL_STATUS.md) for additions, admin setup, verification limits and outstanding work.
