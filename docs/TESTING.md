# Testing the current working copy

No full-stack integration run has been completed. Use a dedicated disposable PostgreSQL database, Mailpit instance, separate Compose project name, separate loopback ports, and isolated volumes. Never point tests at an existing installation or user data. The legacy `smoke_test.py` and `verify.ps1` target the original registration flow and are not valid release evidence.

`tests/auth_mail_integration.py` creates synthetic accounts and checks verification, welcome email, replay rejection, two sessions, individual revocation, password reset, reset replay, authenticated password change, password security emails, session invalidation and logout-all. It refuses to run unless both target URLs are explicitly set to loopback HTTP URLs with ports. Example after starting an isolated stack with those ports:

```powershell
$ErrorActionPreference = 'Stop'
$env:REFERBRIDGE_TEST_API = 'http://127.0.0.1:15173'
$env:REFERBRIDGE_TEST_MAILPIT = 'http://127.0.0.1:18025'
python .\tests\auth_mail_integration.py
if ($LASTEXITCODE -ne 0) { throw "Integration test failed: $LASTEXITCODE" }
```

Those URLs are examples, not proof that a stack is running or isolated. Configure a stable secret `EMAIL_QUEUE_KEY` for both API and worker, and configure the worker public URL. The test has not yet been run with services; Mailpit response compatibility remains unverified. `python -m py_compile tests\auth_mail_integration.py` only checks Python syntax.

The unfinished job-alert feature is off by default. The test Compose file passes `ENABLE_JOB_ALERT_SCANNER` to both the API and worker; setting it to `true` is intended only for an isolated alert test after setup is prepared. An isolated Go database test starts the actual worker with the switch enabled and a synthetic due search; it has not run. Email-alert delivery remains unverified.

The full-stack script now exercises the alert settings and email preference according to the API capability, but it does not wait for a scheduled alert or verify delivery. Neither enabled nor disabled path has been run in this environment.

A separate `compose.test.yaml` defines synthetic-only services and loopback-only test ports: frontend `15173`, Mailpit `18025`, and PostgreSQL `15432`. The following creates a unique Compose project and key in the current PowerShell process. Check that the ports are free before starting; if they are occupied, do not stop their owners. These commands do not remove the test volume.

```powershell
$ErrorActionPreference = 'Stop'
if (Get-NetTCPConnection -LocalPort 15173,18025,15432 -State Listen -ErrorAction SilentlyContinue) { throw 'A test port is already in use.' }
$testProject = 'referbridge-test-' + [guid]::NewGuid().ToString('N').Substring(0,12)
$keyBytes = New-Object byte[] 32
$rng = [Security.Cryptography.RandomNumberGenerator]::Create()
try { $rng.GetBytes($keyBytes) } finally { $rng.Dispose() }
$env:EMAIL_QUEUE_KEY = [Convert]::ToBase64String($keyBytes)
docker compose -p $testProject -f compose.test.yaml config --quiet
if ($LASTEXITCODE -ne 0) { throw 'Test Compose configuration failed.' }
docker compose -p $testProject -f compose.test.yaml up --build -d
if ($LASTEXITCODE -ne 0) { throw "Test stack failed; inspect project $testProject." }
$env:REFERBRIDGE_TEST_API = 'http://127.0.0.1:15173'
$env:REFERBRIDGE_TEST_MAILPIT = 'http://127.0.0.1:18025'
python .\tests\auth_mail_integration.py
if ($LASTEXITCODE -ne 0) { throw "Tests failed; inspect project $testProject." }
Write-Host "Test project: $testProject"
```

The integration script waits up to 90 seconds for the backend health endpoint, including migration startup, before it submits synthetic registration requests. `docker compose -p $testProject -f compose.test.yaml down` stops only that named project and retains its volume. Keep the generated key for the life of the test stack; do not reuse it for production. This configuration has not been started or integration-tested in the current environment.

## Migration test prerequisites

With a separately provisioned, disposable local PostgreSQL database named `referbridge_test` and a Go toolchain, run from `backend`:

```powershell
$ErrorActionPreference = 'Stop'
$env:REFERBRIDGE_ALLOW_MIGRATION_TESTS = '1'
$env:TEST_DATABASE_URL = 'postgres://test:test-only@127.0.0.1:15432/referbridge_test?sslmode=disable'
go test -v -run '^TestMigrationsExistingSchema$' ./...
if ($LASTEXITCODE -ne 0) { throw "Migration test failed: $LASTEXITCODE" }
```

The connection string is an example for synthetic credentials and an isolated port; create that test database separately and never substitute a production database. The test creates and retains three unique schemas, including one used for concurrent migration startup. It has not been run here.

The migration-only command above is a diagnostic, not the complete backend gate. After confirming that the database is disposable and exclusively for testing, from `backend` run the full suite and inspect the output for skips as well as failures:

```powershell
$ErrorActionPreference = 'Stop'
$env:REFERBRIDGE_ALLOW_MIGRATION_TESTS = '1'
# Supply TEST_DATABASE_URL for the explicitly isolated local referbridge_test database.
if (-not $env:TEST_DATABASE_URL) { throw 'Set the isolated test database URL first.' }
go version
if ($LASTEXITCODE -ne 0) { throw 'Go is unavailable.' }
go test -count=1 -v ./...
if ($LASTEXITCODE -ne 0) { throw 'Backend tests failed.' }
go test -race -count=1 -v ./...
if ($LASTEXITCODE -ne 0) { throw 'Backend race tests failed or race support is unavailable.' }
go vet ./...
if ($LASTEXITCODE -ne 0) { throw 'Go vet failed.' }
go build ./...
if ($LASTEXITCODE -ne 0) { throw 'Backend build failed.' }
```

These tests create uniquely named schemas and retain them; repeated runs consume space in the disposable database. The URL safety checks in the tests restrict host and database name but cannot establish that a database is safe to modify. The race detector also requires a supported Go platform and C compiler. A successful command that skips database tests is not evidence of migration, authorization, worker or concurrency behavior. Run the full-stack Mailpit test and browser/accessibility checks separately; the Go suite does not substitute for them. None of these commands has passed in the current environment.

2026-11-29 browser acceptance update: opt-in browser_fixture_test.go with browser_oauth_mfa_smoke.cjs and browser_account_export_smoke.cjs passed against synthetic loopback-only fixtures. The MFA test starts after a synthetic OAuth completion and does not contact Google. The export test validates selected categories and isolation; it is not proof of comprehensive export. Earlier notes are historical and may describe prior test status.
