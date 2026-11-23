# Operations Artifacts

## Prometheus

`ops/prometheus/prometheus.yml` scrapes the API at
`host.docker.internal:8080/metrics` and loads `alerts.yml`.

Run from the repository root:

```powershell
docker run --rm -p 9090:9090 `
  -v "${PWD}\ops\prometheus:/etc/prometheus" `
  prom/prometheus:latest `
  --config.file=/etc/prometheus/prometheus.yml
```

Validate rules when `promtool` is available:

```powershell
promtool check rules ops/prometheus/alerts.yml
```

## Grafana

Import `ops/grafana/sela-observability.json` and select the Prometheus data
source. The dashboard includes:

- request rate,
- API p95,
- HTTP 5xx rate,
- retrieval p95,
- empty retrieval,
- generation p95,
- provider error rate,
- estimated AI cost per hour.

The API metrics endpoint can be protected with `METRICS_TOKEN`:

```env
METRICS_TOKEN=replace-with-a-long-random-token
```

Prometheus must then send `Authorization: Bearer <token>` via its scrape
configuration, or the endpoint should be restricted by network policy instead.
