# Aggregate metrics

`GET /api/metrics` provides a small Prometheus text-format endpoint for operational monitoring. It is disabled unless `METRICS_TOKEN` contains at least 32 bytes. Configure a unique, cryptographically random monitoring token separately from all session, OAuth and email keys, and keep it out of source control, URLs and logs. A scraper must send it in the `Authorization: Bearer …` header. Do not put a real token in this document or share it in chat.

The endpoint reports whether its database queue query succeeded, email queue counts by status, the current API process's open database pool connections, and its goroutine count. It excludes message bodies, addresses, user identifiers and credentials. Queue `dead` records can include cancelled as well as failed work; `sent` means the provider accepted a send attempt, not that a recipient read or received it. A database query failure reports `referbridge_database_up 0` and omits queue counts instead of reporting misleading zeroes.

Local tests cover disabled and incorrect-token requests, database failure, no-store responses and aggregate output against isolated PostgreSQL. They do not establish a running Prometheus scraper, dashboards, alerting, request-latency metrics, production worker liveness or hosted access. Review the deployment and network policy before enabling this optional endpoint publicly.

## Optional local monitoring configuration

`compose.monitoring.yaml` is an opt-in overlay intended for a synthetic local test stack. It adds Prometheus and Grafana on loopback-only ports 19090 and 13000, a provisioned dashboard, and three Prometheus alert rules. It is not part of the single Render web service. Prometheus and Grafana data use temporary in-memory storage, so samples and changes disappear when the containers are removed or restarted. The monitoring UI must not be exposed publicly using this setup.

Before starting it, the operator must arrange a unique, high-entropy `METRICS_TOKEN` for the backend and put the identical value, as UTF-8 without a byte-order mark or newline, in a local file under D:. Set `METRICS_TOKEN_FILE` to that file's path and set a different strong `GRAFANA_ADMIN_PASSWORD`. Never commit these values, put them in screenshots or send them through chat. Prometheus's local UI is not authenticated, so loopback binding is important; access to the computer can expose operational information. The token file and environment should be protected according to the operator's environment without changing system permissions unless authorized.

The overlay can be checked without starting containers using `docker compose -f compose.test.yaml -f compose.monitoring.yaml config --quiet` once the required variables are supplied. The actual images are not included, and downloading images or using Docker storage may consume space outside D: depending on the existing Docker configuration. Verify the storage location before starting; do not change Docker settings without approval.

Prometheus can evaluate the configured alerts, but no Alertmanager or notification destination is configured. A firing rule alone does not send email, SMS or paging alerts. The dead-record rule can fire for cancelled records as well as failures and needs operational tuning. This local overlay does not provide durable metrics retention, a production-ready monitoring deployment, worker liveness, HTTP latency metrics or production incident response.

Validation on 2026-11-29: Compose configuration parsing passed using synthetic placeholders; monitoring YAML and dashboard JSON parsed; Prometheus 3.15.1 `promtool` validated the configuration syntax and all three alert rules, and rule unit tests passed for failure and healthy cases. No monitoring containers were started, so actual scraping, dashboard rendering and alert delivery remain unverified.

The exact HTTP bytes from the token-protected metrics endpoint on a synthetic local server were accepted by Prometheus 3.15.1 promtool check metrics. An initial PowerShell-pipeline attempt was rejected; checking the raw HTTP bytes directly passed. The endpoint has still not been scraped by a running Prometheus service.

A D:-local Prometheus 3.15.1 process successfully scraped the protected synthetic loopback endpoint. An invalid synthetic token caused scrape failure and restoring it recovered the scrape. This does not verify Grafana, external alert delivery or production monitoring.

A local Prometheus process also fired the scrape-failure alert after a synthetic credential failure and recovered when the token was restored. The test shortened thresholds only in a temporary copied rules file. This did not test any external alert destination.
