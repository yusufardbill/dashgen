package model

import "testing"

func TestWidget_QueryFor(t *testing.T) {
	tests := []struct {
		name      string
		widget    Widget
		backend   string
		wantQuery string
		wantOK    bool
	}{
		{
			name: "returns query when key exists",
			widget: Widget{
				Queries: map[string]string{
					"datadog": "avg:system.cpu{*}",
				},
			},
			backend:   "datadog",
			wantQuery: "avg:system.cpu{*}",
			wantOK:    true,
		},
		{
			name: "returns false when key is missing",
			widget: Widget{
				Queries: map[string]string{
					"datadog": "avg:system.cpu{*}",
				},
			},
			backend:   "grafana",
			wantQuery: "",
			wantOK:    false,
		},
		{
			name: "returns false when value is empty string",
			widget: Widget{
				Queries: map[string]string{
					"datadog": "",
				},
			},
			backend:   "datadog",
			wantQuery: "",
			wantOK:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotQuery, gotOK := tt.widget.QueryFor(tt.backend)
			if gotQuery != tt.wantQuery {
				t.Errorf("QueryFor(%q) query = %q, want %q", tt.backend, gotQuery, tt.wantQuery)
			}
			if gotOK != tt.wantOK {
				t.Errorf("QueryFor(%q) ok = %v, want %v", tt.backend, gotOK, tt.wantOK)
			}
		})
	}
}

func TestDashboard_WidgetsFor(t *testing.T) {
	widgetDatadog := Widget{
		Title:   "CPU",
		Type:    "timeseries",
		Queries: map[string]string{"datadog": "avg:system.cpu{*}"},
	}
	widgetGrafana := Widget{
		Title:   "Memory",
		Type:    "single_stat",
		Queries: map[string]string{"grafana": "node_memory_Active_bytes"},
	}
	widgetBoth := Widget{
		Title:   "Disk",
		Type:    "timeseries",
		Queries: map[string]string{"datadog": "avg:system.disk{*}", "grafana": "node_disk_io_time_seconds_total"},
	}

	dash := Dashboard{
		Name:    "Test Dashboard",
		Widgets: []Widget{widgetDatadog, widgetGrafana, widgetBoth},
	}

	tests := []struct {
		name      string
		backend   string
		wantCount int
		wantTitles []string
	}{
		{
			name:       "returns only widgets with queries for datadog",
			backend:    "datadog",
			wantCount:  2,
			wantTitles: []string{"CPU", "Disk"},
		},
		{
			name:       "returns only widgets with queries for grafana",
			backend:    "grafana",
			wantCount:  2,
			wantTitles: []string{"Memory", "Disk"},
		},
		{
			name:       "returns empty when none match",
			backend:    "prometheus",
			wantCount:  0,
			wantTitles: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := dash.WidgetsFor(tt.backend)
			if len(got) != tt.wantCount {
				t.Fatalf("WidgetsFor(%q) returned %d widgets, want %d", tt.backend, len(got), tt.wantCount)
			}
			for i, title := range tt.wantTitles {
				if got[i].Title != title {
					t.Errorf("WidgetsFor(%q)[%d].Title = %q, want %q", tt.backend, i, got[i].Title, title)
				}
			}
		})
	}
}
