# Implementation plan

1. Establish versioned, backward-compatible migrations and isolated PostgreSQL test infrastructure before changing account state.
2. Replace registration/session flow with verified-email authentication, secure session lifecycle and security tests; integrate transactional email and durable delivery.
3. Implement remaining job, networking, application, notification and administration workflows with ownership and authorization tests.
4. Add production infrastructure, observability, CI, performance and recovery validation. Maintain feature-level traceability with actual evidence throughout.
5. Run all release gates and package only after source, tests and evidence are complete. External acceptance remains distinct from local testing.

The source audit and specification inventory identify the scale of missing work; this plan is not evidence of implementation.
