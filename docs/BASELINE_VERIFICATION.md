# Baseline verification

Archive: `ReferBridge_Professional(2).zip`; SHA-256 `BB0C0828D3CC2F72EEFD5EF850F057572C4FEF5A850F04E6497DF18041289706`. Opened using .NET ZipFile and extracted 32 entries into a separate D: working copy. The other supplied ZIP has the same SHA-256. Both remain untouched.

On 2026-11-27, `docker compose config --quiet` exited 0. `docker version --format '{{.Server.Version}}'` exited 1: permission denied connecting to the Docker Desktop Linux engine. Host `go` was not found by Get-Command. Node, npm, Docker CLI and Git are present. No live service tests were run. Do not infer a test pass from configuration parsing.

The supplied project has no Go checksum file or npm lockfile and provides only three backend unit tests. Initial dependency installation status is recorded separately when the process finishes. Original source was read before the first change; this file describes that baseline, not subsequent verification.
