[![codecov](https://codecov.io/gh/henrique-pettenuci/prober/graph/badge.svg?token=UXUGOUGL8W)](https://codecov.io/gh/henrique-pettenuci/prober) [![PR Tests](https://github.com/henrique-pettenuci/prober/actions/workflows/pr-tests.yml/badge.svg)](https://github.com/henrique-pettenuci/prober/actions/workflows/pr-tests.yml) [![CodeQL](https://github.com/henrique-pettenuci/prober/actions/workflows/github-code-scanning/codeql/badge.svg)](https://github.com/henrique-pettenuci/prober/actions/workflows/github-code-scanning/codeql)

# PROBER

This is a simple application to answer Kubernetes probes that could be used to teach about probes and their behavior

## Configurations

| Environment Variable  | Description                                          | Default Value |
|-----------------------|------------------------------------------------------|---------------|
| STARTUP_PROBE_DELAY   | Delay in seconds to startup probe return an answer   | 0             |
| READINESS_PROBE_DELAY | Delay in seconds to readiness probe return an answer | 0             |
| LIVENESS_PROBE_DELAY  | Delay in seconds to liveness probe return an answer  | 0             |
| OTEL_SERVICE_NAME     | Service name reported on exported OpenTelemetry metrics | `unknown_service:<binary>` |
| OTEL_EXPORTER_OTLP_ENDPOINT | Base URL of the OTLP collector | `https://localhost:4318` |
| OTEL_EXPORTER_OTLP_METRICS_ENDPOINT | Metrics-specific OTLP URL; overrides `OTEL_EXPORTER_OTLP_ENDPOINT` | unset |
| OTEL_RESOURCE_ATTRIBUTES | Extra resource attributes attached to exported metrics | unset |

## API

| Path                 | METHOD | Description                                     |
|----------------------|--------|-------------------------------------------------|
| /startup             | GET    | Return 200 after delay defined on configuration |
| /readiness           | GET    | Return 200 after delay defined on configuration |
| /liveness            | GET    | Return 200 after delay defined on configuration |
| /config              | POST   | Update probes delay                             |
| /delay/:seconds      | GET    | Return 200 after X seconds of delay             |
| /graceDelay/:seconds | GET    | Return 200 after X seconds but handle shutdown  |

### Config endpoint
```bash
curl --request POST \
  --url http://localhost:8080/config \
  --header 'Content-Type: application/json' \
  --data '{ "startup": "1", "readiness": "2", "liveness": "2"}'
```

## Metrics

Prober exports OpenTelemetry metrics over OTLP/HTTP. Standard `OTEL_*` environment variables configure the exporter, including `OTEL_EXPORTER_OTLP_ENDPOINT` and `OTEL_SERVICE_NAME`. If no collector is configured or reachable, the application still starts and serves requests.

| Metric | Instrument | Description |
|--------|------------|-------------|
| `http.server.requests` | Counter | Completed requests for every route, including probes |
| `http.server.active_requests` | UpDownCounter | In-flight requests for every route, including probes |

A Gin middleware records both metrics for all routes: `/startup`, `/readiness`, `/liveness`, `POST /config`, `/delay/:seconds`, and `/graceDelay/:seconds`. Request counts include the attributes `method`, `endpoint`, and `statusCode`.

## Running

Set the expected delay for each probe on file `prober.yaml`.
In a terminal execute `kubectl apply -f ./prober.yaml`
