package datadog

import (
	"encoding/json"
	"testing"

	"github.com/ucups/dashgen/internal/model"
)

func TestName(t *testing.T) {
	b := New(nil)
	if got := b.Name(); got != "datadog" {
		t.Errorf("Name() = %q, want %q", got, "datadog")
	}
}

// fullDashboard returns a dashboard with all four widget types, each having a datadog query.
func fullDashboard() model.Dashboard {
	return model.Dashboard{
		Name:        "Test Dashboard",
		Description: "A test dashboard",
		Tags:        []string{"test", "datadog"},
		Widgets: []model.Widget{
			{
				Title:   "Request Rate",
				Type:    "timeseries",
				Queries: map[string]string{"datadog": "avg:http.requests{*}"},
			},
			{
				Title:   "Current Users",
				Type:    "single_stat",
				Queries: map[string]string{"datadog": "sum:active.users{*}"},
			},
			{
				Title:   "Latency Heatmap",
				Type:    "heatmap",
				Queries: map[string]string{"datadog": "avg:http.duration{*}"},
			},
			{
				Title:   "Top Endpoints",
				Type:    "table",
				Queries: map[string]string{"datadog": "avg:http.requests{*} by {endpoint}"},
			},
		},
	}
}

func TestRender_ValidJSON(t *testing.T) {
	b := New(nil)
	raw, err := b.Render(fullDashboard())
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	if !json.Valid(raw) {
		t.Fatal("Render() produced invalid JSON")
	}
}

func TestRender_DashboardFields(t *testing.T) {
	b := New(nil)
	d := fullDashboard()
	raw, err := b.Render(d)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	var result ddDashboard
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("failed to unmarshal rendered JSON: %v", err)
	}

	if result.Title != d.Name {
		t.Errorf("title = %q, want %q", result.Title, d.Name)
	}
	if result.Description != d.Description {
		t.Errorf("description = %q, want %q", result.Description, d.Description)
	}
	if result.LayoutType != "ordered" {
		t.Errorf("layout_type = %q, want %q", result.LayoutType, "ordered")
	}
	if len(result.Widgets) != 4 {
		t.Errorf("widgets count = %d, want 4", len(result.Widgets))
	}
}

func TestRender_SkipsWidgetsWithoutDatadogQuery(t *testing.T) {
	b := New(nil)
	d := model.Dashboard{
		Name: "Partial Dashboard",
		Widgets: []model.Widget{
			{
				Title:   "Has Datadog Query",
				Type:    "timeseries",
				Queries: map[string]string{"datadog": "avg:system.cpu.user{*}"},
			},
			{
				Title:   "Grafana Only",
				Type:    "timeseries",
				Queries: map[string]string{"grafana": "up"},
			},
			{
				Title:   "No Queries At All",
				Type:    "single_stat",
				Queries: map[string]string{},
			},
			{
				Title:   "Also Has Datadog",
				Type:    "heatmap",
				Queries: map[string]string{"datadog": "avg:system.mem.used{*}"},
			},
		},
	}

	raw, err := b.Render(d)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	var result ddDashboard
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if len(result.Widgets) != 2 {
		t.Errorf("widgets count = %d, want 2 (should skip widgets without datadog queries)", len(result.Widgets))
	}
}

func TestRender_WidgetTypeMapping(t *testing.T) {
	tests := []struct {
		genericType string
		wantNative  string
	}{
		{"timeseries", "timeseries"},
		{"single_stat", "query_value"},
		{"heatmap", "heatmap"},
		{"table", "query_table"},
	}

	for _, tt := range tests {
		t.Run(tt.genericType, func(t *testing.T) {
			b := New(nil)
			d := model.Dashboard{
				Name: "Type Test",
				Widgets: []model.Widget{
					{
						Title:   "Widget",
						Type:    tt.genericType,
						Queries: map[string]string{"datadog": "avg:system.cpu.user{*}"},
					},
				},
			}

			raw, err := b.Render(d)
			if err != nil {
				t.Fatalf("Render() error = %v", err)
			}

			var result ddDashboard
			if err := json.Unmarshal(raw, &result); err != nil {
				t.Fatalf("failed to unmarshal: %v", err)
			}

			if len(result.Widgets) != 1 {
				t.Fatalf("expected 1 widget, got %d", len(result.Widgets))
			}
			if result.Widgets[0].Definition.Type != tt.wantNative {
				t.Errorf("widget type = %q, want %q", result.Widgets[0].Definition.Type, tt.wantNative)
			}
		})
	}
}

func TestRender_WidgetStructure(t *testing.T) {
	b := New(nil)
	d := model.Dashboard{
		Name: "Structure Test",
		Widgets: []model.Widget{
			{
				Title:   "CPU Usage",
				Type:    "timeseries",
				Queries: map[string]string{"datadog": "avg:system.cpu.user{*}"},
			},
		},
	}

	raw, err := b.Render(d)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	var result ddDashboard
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if len(result.Widgets) != 1 {
		t.Fatalf("expected 1 widget, got %d", len(result.Widgets))
	}

	w := result.Widgets[0]

	// Verify definition fields.
	if w.Definition.Title != "CPU Usage" {
		t.Errorf("definition.title = %q, want %q", w.Definition.Title, "CPU Usage")
	}
	if w.Definition.Type != "timeseries" {
		t.Errorf("definition.type = %q, want %q", w.Definition.Type, "timeseries")
	}

	// Verify requests.
	if len(w.Definition.Requests) != 1 {
		t.Fatalf("expected 1 request, got %d", len(w.Definition.Requests))
	}
	req := w.Definition.Requests[0]
	if req.ResponseFormat != "timeseries" {
		t.Errorf("response_format = %q, want %q", req.ResponseFormat, "timeseries")
	}

	// Verify queries.
	if len(req.Queries) != 1 {
		t.Fatalf("expected 1 query, got %d", len(req.Queries))
	}
	q := req.Queries[0]
	if q.DataSource != "metrics" {
		t.Errorf("data_source = %q, want %q", q.DataSource, "metrics")
	}
	if q.Query != "avg:system.cpu.user{*}" {
		t.Errorf("query = %q, want %q", q.Query, "avg:system.cpu.user{*}")
	}
	if q.Name != "query1" {
		t.Errorf("name = %q, want %q", q.Name, "query1")
	}
}

func TestRender_ResponseFormat(t *testing.T) {
	tests := []struct {
		name       string
		widgetType string
		wantFormat string
	}{
		{"timeseries uses timeseries format", "timeseries", "timeseries"},
		{"single_stat (query_value) uses scalar format", "single_stat", "scalar"},
		{"heatmap uses timeseries format", "heatmap", "timeseries"},
		{"table (query_table) uses scalar format", "table", "scalar"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := New(nil)
			d := model.Dashboard{
				Name: "Format Test",
				Widgets: []model.Widget{
					{
						Title:   "Widget",
						Type:    tt.widgetType,
						Queries: map[string]string{"datadog": "avg:system.cpu.user{*}"},
					},
				},
			}

			raw, err := b.Render(d)
			if err != nil {
				t.Fatalf("Render() error = %v", err)
			}

			var result ddDashboard
			if err := json.Unmarshal(raw, &result); err != nil {
				t.Fatalf("failed to unmarshal: %v", err)
			}

			if len(result.Widgets) != 1 {
				t.Fatalf("expected 1 widget, got %d", len(result.Widgets))
			}

			gotFormat := result.Widgets[0].Definition.Requests[0].ResponseFormat
			if gotFormat != tt.wantFormat {
				t.Errorf("response_format = %q, want %q", gotFormat, tt.wantFormat)
			}
		})
	}
}

func TestRender_EmptyWidgets(t *testing.T) {
	b := New(nil)
	d := model.Dashboard{
		Name:    "Empty",
		Widgets: []model.Widget{},
	}

	raw, err := b.Render(d)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	var result ddDashboard
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if result.Widgets != nil && len(result.Widgets) != 0 {
		t.Errorf("expected 0 widgets, got %d", len(result.Widgets))
	}
}

func TestRender_AllWidgetTypesProduceCorrectDefinitions(t *testing.T) {
	b := New(nil)
	d := fullDashboard()

	raw, err := b.Render(d)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	var result ddDashboard
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	wantTypes := []string{"timeseries", "query_value", "heatmap", "query_table"}
	wantTitles := []string{"Request Rate", "Current Users", "Latency Heatmap", "Top Endpoints"}

	for i, w := range result.Widgets {
		if w.Definition.Type != wantTypes[i] {
			t.Errorf("widget %d type = %q, want %q", i, w.Definition.Type, wantTypes[i])
		}
		if w.Definition.Title != wantTitles[i] {
			t.Errorf("widget %d title = %q, want %q", i, w.Definition.Title, wantTitles[i])
		}
		if len(w.Definition.Requests) != 1 {
			t.Errorf("widget %d requests count = %d, want 1", i, len(w.Definition.Requests))
		}
		if len(w.Definition.Requests[0].Queries) != 1 {
			t.Errorf("widget %d queries count = %d, want 1", i, len(w.Definition.Requests[0].Queries))
		}
	}
}
