package config

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name      string
		yaml      string
		wantErr   bool
		errSubstr string
		// number of dashboards expected when wantErr is false
		wantDashboards int
		// number of widgets in the first dashboard (checked only when > 0)
		wantWidgets int
	}{
		{
			name: "valid single dashboard with one widget",
			yaml: `
version: "1"
dashboards:
  - name: my-dash
    description: a dashboard
    tags: [prod]
    widgets:
      - title: CPU
        type: timeseries
        queries:
          datadog: "avg:system.cpu.user{*}"
`,
			wantDashboards: 1,
			wantWidgets:    1,
		},
		{
			name: "valid multiple dashboards",
			yaml: `
version: "1"
dashboards:
  - name: dash-one
    widgets:
      - title: CPU
        type: timeseries
        queries:
          datadog: "avg:system.cpu.user{*}"
  - name: dash-two
    widgets:
      - title: Memory
        type: single_stat
        queries:
          grafana: "mem_used"
`,
			wantDashboards: 2,
			wantWidgets:    1,
		},
		{
			name: "valid dashboard with multiple widgets",
			yaml: `
version: "1"
dashboards:
  - name: multi-widget
    widgets:
      - title: CPU
        type: timeseries
        queries:
          datadog: "avg:system.cpu.user{*}"
      - title: Memory
        type: single_stat
        queries:
          grafana: "mem_used"
      - title: Latency
        type: heatmap
        queries:
          datadog: "avg:trace.duration{*}"
`,
			wantDashboards: 1,
			wantWidgets:    3,
		},
		{
			name: "missing version field",
			yaml: `
dashboards:
  - name: my-dash
    widgets:
      - title: CPU
        type: timeseries
        queries:
          datadog: "avg:system.cpu.user{*}"
`,
			wantErr:   true,
			errSubstr: "missing required field: version",
		},
		{
			name: "no dashboards defined",
			yaml: `
version: "1"
dashboards: []
`,
			wantErr:   true,
			errSubstr: "no dashboards defined",
		},
		{
			name: "dashboard missing name",
			yaml: `
version: "1"
dashboards:
  - description: no name here
    widgets:
      - title: CPU
        type: timeseries
        queries:
          datadog: "avg:system.cpu.user{*}"
`,
			wantErr:   true,
			errSubstr: "missing required field: name",
		},
		{
			name: "widget missing title",
			yaml: `
version: "1"
dashboards:
  - name: my-dash
    widgets:
      - type: timeseries
        queries:
          datadog: "avg:system.cpu.user{*}"
`,
			wantErr:   true,
			errSubstr: "missing required field: title",
		},
		{
			name: "widget missing type",
			yaml: `
version: "1"
dashboards:
  - name: my-dash
    widgets:
      - title: CPU
        queries:
          datadog: "avg:system.cpu.user{*}"
`,
			wantErr:   true,
			errSubstr: "missing required field: type",
		},
		{
			name: "unknown widget type",
			yaml: `
version: "1"
dashboards:
  - name: my-dash
    widgets:
      - title: CPU
        type: sparkline
        queries:
          datadog: "avg:system.cpu.user{*}"
`,
			wantErr:   true,
			errSubstr: "unknown widget type",
		},
		{
			name: "widget with no queries",
			yaml: `
version: "1"
dashboards:
  - name: my-dash
    widgets:
      - title: CPU
        type: timeseries
`,
			wantErr:   true,
			errSubstr: "at least one query must be defined",
		},
		{
			name: "widget with query for only one backend succeeds",
			yaml: `
version: "1"
dashboards:
  - name: my-dash
    widgets:
      - title: CPU
        type: timeseries
        queries:
          grafana: "rate(cpu_usage[5m])"
`,
			wantDashboards: 1,
			wantWidgets:    1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dashboards, err := Parse([]byte(tt.yaml))

			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tt.errSubstr)
				}
				if tt.errSubstr != "" {
					if got := err.Error(); !strings.Contains(got, tt.errSubstr) {
						t.Errorf("error %q does not contain %q", got, tt.errSubstr)
					}
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got := len(dashboards); got != tt.wantDashboards {
				t.Errorf("got %d dashboards, want %d", got, tt.wantDashboards)
			}

			if tt.wantWidgets > 0 && len(dashboards) > 0 {
				if got := len(dashboards[0].Widgets); got != tt.wantWidgets {
					t.Errorf("got %d widgets in first dashboard, want %d", got, tt.wantWidgets)
				}
			}
		})
	}
}

