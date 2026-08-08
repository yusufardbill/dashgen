// Package datadog implements the Backend interface for Datadog dashboards.
package datadog

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"

	"github.com/ucups/dashgen/internal/backend"
	"github.com/ucups/dashgen/internal/model"
	"github.com/ucups/dashgen/internal/typemap"
)

const (
	backendName = "datadog"
	apiBaseURL  = "https://api.datadoghq.com/api/v1/dashboard"
)

// ddDashboard is the top-level Datadog dashboard API payload.
type ddDashboard struct {
	Title       string     `json:"title"`
	Description string     `json:"description"`
	LayoutType  string     `json:"layout_type"`
	Widgets     []ddWidget `json:"widgets"`
}

// ddWidget represents a single widget in the Datadog dashboard payload.
type ddWidget struct {
	Definition ddWidgetDefinition `json:"definition"`
}

// ddWidgetDefinition holds the widget's type, title, and requests.
type ddWidgetDefinition struct {
	Type     string      `json:"type"`
	Title    string      `json:"title"`
	Requests []ddRequest `json:"requests"`
}

// ddRequest represents a single request within a widget definition.
type ddRequest struct {
	ResponseFormat string    `json:"response_format"`
	Queries        []ddQuery `json:"queries"`
}

// ddQuery represents a metrics query inside a request.
type ddQuery struct {
	DataSource string `json:"data_source"`
	Query      string `json:"query"`
	Name       string `json:"name"`
}

// Backend implements the backend.Backend interface for Datadog.
type Backend struct {
	client *http.Client
}

// New creates a new Datadog backend with the given HTTP client.
// If client is nil, http.DefaultClient is used.
func New(client *http.Client) *Backend {
	if client == nil {
		client = http.DefaultClient
	}
	return &Backend{client: client}
}

// Name returns the backend identifier.
func (b *Backend) Name() string {
	return backendName
}

// Render builds a Datadog-native dashboard JSON payload from a generic dashboard model.
// Widgets that have no query defined for the "datadog" backend are skipped with a warning.
func (b *Backend) Render(d model.Dashboard) (json.RawMessage, error) {
	widgets, err := buildWidgets(d)
	if err != nil {
		return nil, fmt.Errorf("datadog: render: %w", err)
	}

	dd := ddDashboard{
		Title:       d.Name,
		Description: d.Description,
		LayoutType:  "ordered",
		Widgets:     widgets,
	}

	raw, err := json.MarshalIndent(dd, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("datadog: marshal dashboard: %w", err)
	}
	return json.RawMessage(raw), nil
}

// Deploy creates the dashboard in Datadog via its REST API.
// It requires DATADOG_API_KEY and DATADOG_APP_KEY environment variables.
func (b *Backend) Deploy(ctx context.Context, d model.Dashboard) error {
	apiKey, appKey, err := readCredentials()
	if err != nil {
		return err
	}

	payload, err := b.Render(d)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiBaseURL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("datadog: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("DD-API-KEY", apiKey)
	req.Header.Set("DD-APPLICATION-KEY", appKey)

	resp, err := b.client.Do(req)
	if err != nil {
		return fmt.Errorf("datadog: deploy request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("datadog: deploy failed (HTTP %d): %s", resp.StatusCode, string(body))
	}

	return nil
}

// Plan performs a dry-run render and returns a Diff describing what would happen.
func (b *Backend) Plan(ctx context.Context, d model.Dashboard) (*backend.Diff, error) {
	payload, err := b.Render(d)
	if err != nil {
		return nil, err
	}

	widgetCount := 0
	var parsed ddDashboard
	if err := json.Unmarshal(payload, &parsed); err == nil {
		widgetCount = len(parsed.Widgets)
	}

	return &backend.Diff{
		DashboardName: d.Name,
		Backend:       backendName,
		Action:        "create",
		Summary:       fmt.Sprintf("Would create dashboard %q with %d widget(s)", d.Name, widgetCount),
	}, nil
}

// buildWidgets converts the generic model widgets into Datadog widget payloads.
func buildWidgets(d model.Dashboard) ([]ddWidget, error) {
	var widgets []ddWidget

	for _, w := range d.Widgets {
		query, ok := w.QueryFor(backendName)
		if !ok {
			slog.Warn("skipping widget with no query for datadog",
				"widget_title", w.Title,
				"widget_type", w.Type,
			)
			continue
		}

		nativeType, err := typemap.Resolve(backendName, w.Type)
		if err != nil {
			return nil, fmt.Errorf("widget %q: %w", w.Title, err)
		}

		respFormat := responseFormat(nativeType)

		widgets = append(widgets, ddWidget{
			Definition: ddWidgetDefinition{
				Type:  nativeType,
				Title: w.Title,
				Requests: []ddRequest{
					{
						ResponseFormat: respFormat,
						Queries: []ddQuery{
							{
								DataSource: "metrics",
								Query:      query,
								Name:       "query1",
							},
						},
					},
				},
			},
		})
	}

	return widgets, nil
}

// responseFormat returns the appropriate response_format for a given native widget type.
func responseFormat(nativeType string) string {
	switch nativeType {
	case "query_value", "query_table":
		return "scalar"
	default:
		// timeseries, heatmap, and any future types default to timeseries
		return "timeseries"
	}
}

// readCredentials reads the Datadog API and application keys from environment variables.
func readCredentials() (apiKey, appKey string, err error) {
	apiKey = os.Getenv("DATADOG_API_KEY")
	if apiKey == "" {
		return "", "", fmt.Errorf("datadog: DATADOG_API_KEY environment variable is not set")
	}
	appKey = os.Getenv("DATADOG_APP_KEY")
	if appKey == "" {
		return "", "", fmt.Errorf("datadog: DATADOG_APP_KEY environment variable is not set")
	}
	return apiKey, appKey, nil
}

// Verify at compile time that Backend implements the interface.
var _ backend.Backend = (*Backend)(nil)
