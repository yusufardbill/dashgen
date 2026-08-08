# dashgen

Define dashboards once in YAML, generate and deploy them to multiple observability backends.

dashgen reads YAML files containing dashboard definitions with **per-backend native queries** and produces backend-specific dashboards for **Datadog** and **Grafana (Prometheus datasource)**. No automatic query translation — you write the real query for each backend, and dashgen handles layout, structure, and deployment.

## Why

- YAML files are the single source of truth for all your dashboards across backends.
- Dashboards live in version control, reviewed in PRs, deployed in CI/CD.
- Widgets without a query for a given backend are **skipped with a warning**, not failed.
- Grafana **folder support** keeps dashboards organized by team/service.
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
    folder: "Platform Team"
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
# valid: 1 dashboard(s) with 3 total widget(s) from 1 path(s)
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
dashgen plan dashboards.yaml --target=grafana
# [grafana] create: create dashboard "System Overview" with 3 panel(s) (folder: "Platform Team")
```

## Multi-File and Directory Support

All commands accept multiple files and/or directories. Directories are scanned recursively for `.yaml` and `.yml` files.

```bash
# Single file
dashgen deploy dashboards.yaml

# Multiple files
dashgen deploy team-platform.yaml team-api.yaml

# Entire directory
dashgen deploy dashboards/

# Mix of files and directories
dashgen validate dashboards/ overrides/extra.yaml
```

This enables a **dedicated dashboard repository** structure:

```
my-dashboards/
├── team-platform/
│   ├── system-overview.yaml
│   └── infra-metrics.yaml
├── team-api/
│   └── gateway.yaml
└── team-data/
    └── pipeline.yaml
```

```bash
# CI/CD: validate on PR, deploy on merge
dashgen validate my-dashboards/
dashgen deploy my-dashboards/ --target=grafana
```

## Grafana Folder Support

Use the `folder` field to organize dashboards into Grafana folders. Folders are auto-created if they don't exist.

```yaml
dashboards:
  - name: "System Overview"
    folder: "Platform Team"    # <- deployed into this Grafana folder
    widgets: [...]
```

Dashboards without a `folder` field go into Grafana's default "General" folder.

## CLI Reference

| Command    | Description                                              |
|------------|----------------------------------------------------------|
| `validate` | Parse YAML, check schema and widget types. No network.   |
| `render`   | Write backend-native JSON to disk (`--out=./out`).       |
| `deploy`   | Create/update dashboards via each backend's API.          |
| `plan`     | Dry-run: show what would be created/updated.              |

All commands that target a backend accept `--target=datadog,grafana` (default: both).

## YAML Schema

| Field                      | Type              | Required  | Notes                                            |
|----------------------------|-------------------|-----------|--------------------------------------------------|
| `version`                  | string            | yes       | Schema version, currently `"1.0"`                |
| `dashboards[].name`        | string            | yes       | Dashboard title                                  |
| `dashboards[].description` | string            | no        |                                                  |
| `dashboards[].tags`        | []string          | no        | Passed through as native tags                    |
| `dashboards[].folder`      | string            | no        | Target folder in Grafana (auto-created)          |
| `widgets[].title`          | string            | yes       | Widget/panel title                               |
| `widgets[].type`           | string            | yes       | Generic widget type (see table below)            |
| `widgets[].queries`        | map[string]string | yes (>=1) | Key = backend name, value = native query string  |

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
go run ./cmd/dashgen deploy examples/ --target=grafana

# Open http://localhost:3000 -> dashboards organized in folders
```

## Deploy Behavior

- **Overwrite by UID**: Dashboard names are slugified into stable UIDs (e.g. `"System Overview"` -> `system-overview`). Re-deploying the same YAML **replaces** the entire dashboard.
- **Full replace, not merge**: If you remove a widget from YAML and re-deploy, it disappears from the backend. YAML is the source of truth.
- **Folder auto-creation**: Grafana folders are created on first deploy if they don't exist.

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
