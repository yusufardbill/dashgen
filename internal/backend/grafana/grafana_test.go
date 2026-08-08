package grafana

import (
	"encoding/json"
	"testing"

	"github.com/ucups/dashgen/internal/model"
)

func TestName(t *testing.T) {
	b := New()
	if got := b.Name(); got != "grafana" {
		t.Errorf("Name() = %q, want %q", got, "grafana")
	}
}

// fullDashboard returns a dashboard with all four widget types, each having a grafana query.
func fullDashboard() model.Dashboard {
	return model.Dashboard{
		Name:        "Test Dashboard",
		Description: "A test dashboard",
		Tags:        []string{"test", "grafana"},
		Widgets: []model.Widget{
			{
				Title:   "Request Rate",
				Type:    "timeseries",
				Queries: map[string]string{"grafana": "rate(http_requests_total[5m])"},
			},
			{
				Title:   "Current Users",
				Type:    "single_stat",
				Queries: map[string]string{"grafana": "sum(active_users)"},
			},
			{
				Title:   "Latency Heatmap",
				Type:    "heatmap",
				Queries: map[string]string{"grafana": "histogram_quantile(0.99, rate(http_duration_bucket[5m]))"},
			},
			{
				Title:   "Top Endpoints",
				Type:    "table",
				Queries: map[string]string{"grafana": "topk(10, rate(http_requests_total[5m]))"},
			},
		},
	}
}

func TestRender_ValidJSON(t *testing.T) {
	b := New()
	raw, err := b.Render(fullDashboard())
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	if !json.Valid(raw) {
		t.Fatal("Render() produced invalid JSON")
	}
}

func TestRender_DashboardFields(t *testing.T) {
	b := New()
	d := fullDashboard()
	raw, err := b.Render(d)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	var result dashboard
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("failed to unmarshal rendered JSON: %v", err)
	}

	if result.UID != "test-dashboard" {
		t.Errorf("uid = %q, want %q", result.UID, "test-dashboard")
	}
	if result.Title != d.Name {
		t.Errorf("title = %q, want %q", result.Title, d.Name)
	}
	if len(result.Tags) != 2 || result.Tags[0] != "test" || result.Tags[1] != "grafana" {
		t.Errorf("tags = %v, want %v", result.Tags, d.Tags)
	}
	if len(result.Panels) != 4 {
		t.Errorf("panels count = %d, want 4", len(result.Panels))
	}
}

func TestRender_SkipsWidgetsWithoutGrafanaQuery(t *testing.T) {
	b := New()
	d := model.Dashboard{
		Name: "Partial Dashboard",
		Widgets: []model.Widget{
			{
				Title:   "Has Grafana Query",
				Type:    "timeseries",
				Queries: map[string]string{"grafana": "up"},
			},
			{
				Title:   "Datadog Only",
				Type:    "timeseries",
				Queries: map[string]string{"datadog": "avg:system.cpu.user{*}"},
			},
			{
				Title:   "No Queries At All",
				Type:    "single_stat",
				Queries: map[string]string{},
			},
			{
				Title:   "Also Has Grafana",
				Type:    "heatmap",
				Queries: map[string]string{"grafana": "histogram_quantile(0.5, rate(http_duration_bucket[5m]))"},
			},
		},
	}

	raw, err := b.Render(d)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	var result dashboard
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if len(result.Panels) != 2 {
		t.Errorf("panels count = %d, want 2 (should skip widgets without grafana queries)", len(result.Panels))
	}
}

func TestRender_WidgetTypeMapping(t *testing.T) {
	tests := []struct {
		genericType string
		wantNative  string
	}{
		{"timeseries", "timeseries"},
		{"single_stat", "stat"},
		{"heatmap", "heatmap"},
		{"table", "table"},
	}

	for _, tt := range tests {
		t.Run(tt.genericType, func(t *testing.T) {
			b := New()
			d := model.Dashboard{
				Name: "Type Test",
				Widgets: []model.Widget{
					{
						Title:   "Widget",
						Type:    tt.genericType,
						Queries: map[string]string{"grafana": "up"},
					},
				},
			}

			raw, err := b.Render(d)
			if err != nil {
				t.Fatalf("Render() error = %v", err)
			}

			var result dashboard
			if err := json.Unmarshal(raw, &result); err != nil {
				t.Fatalf("failed to unmarshal: %v", err)
			}

			if len(result.Panels) != 1 {
				t.Fatalf("expected 1 panel, got %d", len(result.Panels))
			}
			if result.Panels[0].Type != tt.wantNative {
				t.Errorf("panel type = %q, want %q", result.Panels[0].Type, tt.wantNative)
			}
		})
	}
}

func TestRender_GridPositions(t *testing.T) {
	b := New()
	d := fullDashboard()

	raw, err := b.Render(d)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	var result dashboard
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	// 4 panels: 2 per row, each 12 wide, 8 tall
	wantPositions := []gridPos{
		{H: 8, W: 12, X: 0, Y: 0},   // panel 1: row 0, col 0
		{H: 8, W: 12, X: 12, Y: 0},   // panel 2: row 0, col 1
		{H: 8, W: 12, X: 0, Y: 8},    // panel 3: row 1, col 0
		{H: 8, W: 12, X: 12, Y: 8},   // panel 4: row 1, col 1
	}

	if len(result.Panels) != len(wantPositions) {
		t.Fatalf("panels count = %d, want %d", len(result.Panels), len(wantPositions))
	}

	for i, p := range result.Panels {
		if p.GridPos != wantPositions[i] {
			t.Errorf("panel %d gridPos = %+v, want %+v", i, p.GridPos, wantPositions[i])
		}
		if p.GridPos.W != 12 {
			t.Errorf("panel %d width = %d, want 12", i, p.GridPos.W)
		}
	}
}

func TestRender_PanelTargets(t *testing.T) {
	b := New()
	d := model.Dashboard{
		Name: "Targets Test",
		Widgets: []model.Widget{
			{
				Title:   "CPU Usage",
				Type:    "timeseries",
				Queries: map[string]string{"grafana": "rate(cpu_usage[5m])"},
			},
		},
	}

	raw, err := b.Render(d)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	var result dashboard
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if len(result.Panels) != 1 {
		t.Fatalf("expected 1 panel, got %d", len(result.Panels))
	}

	p := result.Panels[0]
	if len(p.Targets) != 1 {
		t.Fatalf("expected 1 target, got %d", len(p.Targets))
	}
	if p.Targets[0].Expr != "rate(cpu_usage[5m])" {
		t.Errorf("target expr = %q, want %q", p.Targets[0].Expr, "rate(cpu_usage[5m])")
	}
	if p.Targets[0].RefID != "A" {
		t.Errorf("target refId = %q, want %q", p.Targets[0].RefID, "A")
	}
	if p.Datasource.Type != "prometheus" {
		t.Errorf("datasource type = %q, want %q", p.Datasource.Type, "prometheus")
	}
}

func TestRender_NilTags(t *testing.T) {
	b := New()
	d := model.Dashboard{
		Name: "No Tags",
		Widgets: []model.Widget{
			{
				Title:   "W",
				Type:    "timeseries",
				Queries: map[string]string{"grafana": "up"},
			},
		},
	}

	raw, err := b.Render(d)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	var result dashboard
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	// Tags should be an empty slice, not nil, so it marshals as [] not null.
	if result.Tags == nil {
		t.Error("tags should be empty slice, not nil")
	}
}

func TestRender_EmptyWidgets(t *testing.T) {
	b := New()
	d := model.Dashboard{
		Name:    "Empty",
		Widgets: []model.Widget{},
	}

	raw, err := b.Render(d)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	var result dashboard
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("failed to unmarshal: %v", err)
	}

	if len(result.Panels) != 0 {
		t.Errorf("expected 0 panels, got %d", len(result.Panels))
	}
}
