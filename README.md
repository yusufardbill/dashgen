# dashgen

Define a dashboard once in YAML, generate and deploy it to multiple observability backends.

dashgen reads a single YAML file containing dashboard definitions with **per-backend native queries** and produces backend-specific dashboards for **Datadog** and **Grafana (Prometheus datasource)**. No automatic query translation — you write the real query for each backend, and dashgen handles layout, structure, and deployment.

## Why

- One YAML file is the source of truth for all your dashboards across backends.
- Dashboards live in version control, reviewed in PRs, deployed in CI/CD.
- Widgets without a query for a given backend are **skipped with a warning**, not failed.
- Adding a new backend later means adding one Go package — zero changes to config, model, or CLI.

## Install

```bash
go install github.com/ucups/dashgen/cmd/dashgen@latest
```

Or build from source:

```bash
git clone https://github.com/ucups/dashgen.git
cd dashgen
go build -o dashgen ./cmd/dashgen
```

## Quick Start

### 1. Define your dashboards

Create a `dashboards.yaml`:

```yaml
version: "1.0"
dashboards:
  - name: "System Overview"
    description: "System performance metrics"
    tags: ["team:platform", "env:production"]
    widgets:
      - title: "CPU Usage"
        type: "timeseries"
        queries:
          datadog: "avg:system.cpu.user{*}"
          grafana: "avg(rate(node_cpu_seconds_total{mode!=\"idle\"}[5m])) * 100"

      - title: "Memory Usage"
        type: "timeseries"
        queries:
          datadog: "avg:system.mem.used{*}"
          # grafana omitted -> skipped for that backend

      - title: "Error Rate"
        type: "single_stat"
        queries:
          datadog: "sum:http.server.errors{*}.as_rate()"
          grafana: "sum(rate(http_server_errors_total[5m]))"
```

### 2. Validate

```bash
dashgen validate dashboards.yaml
# valid: 1 dashboard(s) with 3 total widget(s)
```

### 3. Render to JSON (no network calls)

```bash
dashgen render dashboards.yaml --target=grafana --out=./out
# rendered: out/system-overview-grafana.json
```

### 4. Deploy

```bash
# Grafana
export GRAFANA_URL=http://localhost:3000
export GRAFANA_API_KEY=your-api-key  # optional with anonymous admin auth

# Datadog
export DATADOG_API_KEY=your-api-key
export DATADOG_APP_KEY=your-app-key

dashgen deploy dashboards.yaml --target=grafana
dashgen deploy dashboards.yaml --target=datadog,grafana
```

### 5. Plan (dry-run)

```bash
dashgen plan dashboards.yaml --target=datadog
# [datadog] create: System Overview — Would create dashboard "System Overview" with 2 widget(s)
```

## CLI Reference

| Command    | Description                                              |
|------------|----------------------------------------------------------|
| `validate` | Parse YAML, check schema and widget types. No network.   |
| `render`   | Write backend-native JSON to disk (`--out=./out`).       |
| `deploy`   | Create/update dashboards via each backend's API.          |
| `plan`     | Dry-run: show what would be created/updated.              |

All commands that target a backend accept `--target=datadog,grafana` (default: both).

## YAML Schema

| Field                  | Type              | Required | Notes                                            |
|------------------------|-------------------|----------|--------------------------------------------------|
| `version`              | string            | yes      | Schema version, currently `"1.0"`                |
| `dashboards[].name`    | string            | yes      | Dashboard title                                  |
| `dashboards[].description` | string        | no       |                                                  |
| `dashboards[].tags`    | []string          | no       | Passed through as native tags                    |
| `widgets[].title`      | string            | yes      | Widget/panel title                               |
| `widgets[].type`       | string            | yes      | Generic widget type (see table below)            |
| `widgets[].queries`    | map[string]string | yes (>=1) | Key = backend name, value = native query string |

## Widget Type Mapping

| Generic Type   | Datadog        | Grafana      |
|----------------|----------------|--------------|
| `timeseries`   | `timeseries`   | `timeseries` |
| `single_stat`  | `query_value`  | `stat`       |
| `heatmap`      | `heatmap`      | `heatmap`    |
| `table`        | `query_table`  | `table`      |

Unknown types cause a **validation error**, not a silent skip.

## Environment Variables

| Variable           | Backend  | Required | Description                  |
|--------------------|----------|----------|------------------------------|
| `GRAFANA_URL`      | Grafana  | yes      | e.g. `http://localhost:3000` |
| `GRAFANA_API_KEY`  | Grafana  | no       | Not needed with anonymous admin auth |
| `DATADOG_API_KEY`  | Datadog  | yes      | Datadog API key              |
| `DATADOG_APP_KEY`  | Datadog  | yes      | Datadog Application key      |

## Local Development with Docker (LGTP Stack)

A full observability stack is included for local testing:

```bash
cd deploy
docker compose up -d
```

This starts:
- **Grafana** on [localhost:3000](http://localhost:3000) (anonymous admin auth, no login needed)
- **Prometheus** on [localhost:9090](http://localhost:9090) (scrapes itself, node-exporter, and other services)
- **Loki** on [localhost:3100](http://localhost:3100)
- **Tempo** on [localhost:3200](http://localhost:3200) (OTLP on :4317/:4318)
- **Node Exporter** on [localhost:9100](http://localhost:9100)

All datasources (Prometheus, Loki, Tempo) are auto-provisioned in Grafana.

### Try it end-to-end

```bash
# Start the stack
cd deploy && docker compose up -d

# Deploy the example dashboards to local Grafana
cd ..
export GRAFANA_URL=http://localhost:3000
go run ./cmd/dashgen deploy examples/dashboards.yaml --target=grafana

# Open http://localhost:3000 -> both dashboards are ready
```

## Skip-Not-Fail Behavior

When a widget has no query for a target backend, it is **skipped** (not failed):

```
WARN no widgets with queries for backend, skipping dashboard  dashboard="System Overview" backend=grafana
```

The command exits 0 unless no widgets at all matched for a backend.

## Project Structure

```
dashgen/
├── cmd/dashgen/          # CLI entrypoint (cobra)
├── internal/
│   ├── config/           # YAML parsing + schema validation
│   ├── model/            # Dashboard/Widget types
│   ├── typemap/          # Generic type -> backend type mapping
│   └── backend/
│       ├── backend.go    # Backend interface
│       ├── datadog/      # Datadog API implementation
│       └── grafana/      # Grafana HTTP API implementation
├── examples/             # Example YAML configs
├── deploy/               # Docker Compose LGTP stack
└── go.mod
```

## Testing

```bash
go test ./...
```

## License

Apache-2.0
