# API reference (partial)

The API is under active development. This document covers the current job-discovery additions only; the full OpenAPI specification and complete endpoint reference remain outstanding. Responses and examples have not been verified against a running backend.

`GET /api/v1/jobs` accepts `q`, `location`, `company`, `workplace`, `employment`, `experience`, `skills` (comma-separated), `days` (1–365), `salary_min`, `salary_max`, `currency`, `period`, `sort`, `page` and `size`. Page size is 5–50 and defaults to 10. Salary range or salary sorting requires a three-letter currency code and period (`hour`, `month` or `year`). The JSON response contains `items`, `total`, `page` and `page_size`; nullable fields represent unknown data. Sort values are `newest`, `oldest`, `salary_high` and `salary_low`.

Example: `GET /api/v1/jobs?workplace=remote&skills=go%2Csql&currency=USD&period=year&salary_min=50000&page=1&size=10`.

`GET /api/v1/jobs/suggestions?q=eng` returns up to eight title suggestions. `POST /api/jobs` requires a bearer session and accepts title, company, location, description, and optional structured attributes. `PATCH /api/jobs/{id}` requires the owner and the complete editable listing fields. A content change is intended to revoke prior pending or approved reviews; no-op edits should preserve them. `DELETE /api/jobs/{id}` remains owner-scoped. These contracts need live database and authorization verification.


Saved searches use `GET` and `POST /api/v1/saved-searches`, `PATCH` and `DELETE /api/v1/saved-searches/{id}`, and `GET /api/v1/saved-searches/{id}/run`. These routes require a bearer session. Create and update accept a `name` plus supported search fields as strings; run accepts `page` and `size` overrides. The server limits saved searches to 100 per user. These routes and their ownership controls have not been verified against a live backend.


`GET /api/v1/jobs/recommendations` requires a bearer session. It returns `items` and `needs_skills`; each item includes `matched_skills` and `listed_skill_count` alongside listing data. Ordering and exclusions are described in `DATABASE_SCHEMA.md`. This route and its authorization have not been verified against a running service.

## Account-security additions

All endpoints in this section are source-level contracts and have not been exercised against a running backend.

- `POST /api/sessions/rotate` requires the current bearer session. It atomically replaces the current token without extending its absolute expiry and returns `{token,user_id}`. Clients must immediately discard the prior token.
- `GET /api/security-events` requires a bearer session and returns up to 100 events for that account only. Each item contains `id`, fixed `event`, and `created_at`; keyed network fingerprints and other internal data are not returned.
- `POST /api/oauth/google/start` begins configured Google OpenID Connect sign-in and returns `{url}`. `POST /api/oauth/google/link/start` requires a bearer session and returns a link-specific `{url}`. `GET /api/oauth/google/callback` is the configured provider callback; it redirects to the frontend with a one-use state. `GET /api/oauth/google/complete?state=...` returns a normal `{token,user_id}` session after a valid callback.
- `POST /api/admin/users/{id}/suspend` and `POST /api/admin/users/{id}/restore` require an administrator bearer session and a JSON body containing a non-empty `reason` of at most 500 characters. Suspension rejects self-targeting and revokes all target sessions. Both endpoints return `{ok:true}` on success.
