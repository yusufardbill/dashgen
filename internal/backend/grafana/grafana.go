// Package grafana implements the Backend interface for Grafana dashboards.
package grafana

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strings"

	"github.com/ucups/dashgen/internal/backend"
	"github.com/ucups/dashgen/internal/model"
	"github.com/ucups/dashgen/internal/typemap"
)

const (
	backendName    = "grafana"
	bearerPrefix   = "Bearer "
	errDeployWrap  = "grafana: deploy: %w"
)

// panel represents a single Grafana dashboard panel.
type panel struct {
	ID         int        `json:"id"`
	Title      string     `json:"title"`
	Type       string     `json:"type"`
	GridPos    gridPos    `json:"gridPos"`
	Targets    []target   `json:"targets"`
	Datasource datasource `json:"datasource"`
}

// gridPos defines the position and size of a panel in the Grafana grid.
type gridPos struct {
	H int `json:"h"`
	W int `json:"w"`
	X int `json:"x"`
	Y int `json:"y"`
}

// target represents a single query target within a panel.
type target struct {
	Expr  string `json:"expr"`
	RefID string `json:"refId"`
}

// datasource identifies the datasource type and UID for a panel.
type datasource struct {
	Type string `json:"type"`
	UID  string `json:"uid"`
}

// dashboard represents the Grafana dashboard JSON model.
type dashboard struct {
	UID      string   `json:"uid"`
	Title    string   `json:"title"`
	Tags     []string `json:"tags"`
	Panels   []panel  `json:"panels"`
	Editable bool     `json:"editable"`
}

// deployPayload wraps a dashboard for the Grafana HTTP API.
type deployPayload struct {
	Dashboard dashboard `json:"dashboard"`
	FolderUID string    `json:"folderUid,omitempty"`
	Overwrite bool      `json:"overwrite"`
}

// folderPayload is used when creating a new Grafana folder.
type folderPayload struct {
	UID   string `json:"uid"`
	Title string `json:"title"`
}

// Backend implements the backend.Backend interface for Grafana.
type Backend struct {
	client *http.Client
}

// New creates a new Grafana backend with the default HTTP client.
func New() *Backend {
	return &Backend{
		client: http.DefaultClient,
	}
}

// NewWithClient creates a new Grafana backend with a custom HTTP client,
// which is useful for testing.
func NewWithClient(client *http.Client) *Backend {
	return &Backend{
		client: client,
	}
}

// Name returns the backend identifier.
func (b *Backend) Name() string {
	return backendName
}

// Render builds a Grafana-native dashboard JSON from a generic Dashboard.
func (b *Backend) Render(d model.Dashboard) (json.RawMessage, error) {
	dash, err := b.buildDashboard(d)
	if err != nil {
		return nil, fmt.Errorf("grafana: render: %w", err)
	}

	raw, err := json.MarshalIndent(dash, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("grafana: marshal: %w", err)
	}

	return json.RawMessage(raw), nil
}

// Deploy pushes the rendered dashboard to the Grafana HTTP API.
func (b *Backend) Deploy(ctx context.Context, d model.Dashboard) error {
	grafanaURL, apiKey, err := readEnvConfig()
	if err != nil {
		return fmt.Errorf(errDeployWrap, err)
	}

	dash, err := b.buildDashboard(d)
	if err != nil {
		return fmt.Errorf(errDeployWrap, err)
	}

	payload := deployPayload{
		Dashboard: dash,
		Overwrite: true,
	}

	// If a folder is specified, ensure it exists and set the folder UID.
	if d.Folder != "" {
		folderUID, folderErr := b.ensureFolder(ctx, grafanaURL, apiKey, d.Folder)
		if folderErr != nil {
			return fmt.Errorf(errDeployWrap, folderErr)
		}
		payload.FolderUID = folderUID
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("grafana: deploy: marshal payload: %w", err)
	}

	url := strings.TrimRight(grafanaURL, "/") + "/api/dashboards/db"

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("grafana: deploy: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", bearerPrefix+apiKey)
	}

	resp, err := b.client.Do(req)
	if err != nil {
		return fmt.Errorf("grafana: deploy: request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("grafana: deploy: API returned %d: %s", resp.StatusCode, string(respBody))
	}

	return nil
}

// Plan performs a dry-run render and returns a Diff describing what would happen.
func (b *Backend) Plan(ctx context.Context, d model.Dashboard) (*backend.Diff, error) {
	_, err := b.Render(d)
	if err != nil {
		return nil, fmt.Errorf("grafana: plan: %w", err)
	}

	newPanelCount := len(d.WidgetsFor(backendName))
	action := "create"
	var details []string

	// If we have API access, check whether the dashboard already exists.
	grafanaURL, apiKey, envErr := readEnvConfig()
	if envErr == nil {
		existing, existErr := b.fetchDashboard(ctx, grafanaURL, apiKey, slugify(d.Name))
		if existErr == nil && existing != nil {
			action = "update"
			oldCount := len(existing.Panels)
			details = append(details, fmt.Sprintf("panels: %d -> %d", oldCount, newPanelCount))
		}
	}

	summary := fmt.Sprintf("%s dashboard %q with %d panel(s)", action, d.Name, newPanelCount)
	if d.Folder != "" {
		details = append(details, fmt.Sprintf("folder: %q", d.Folder))
	}
	if len(details) > 0 {
		summary += " (" + strings.Join(details, ", ") + ")"
	}

	return &backend.Diff{
		DashboardName: d.Name,
		Backend:       backendName,
		Action:        action,
		Summary:       summary,
	}, nil
}

// buildDashboard constructs the internal Grafana dashboard struct from a generic model.
func (b *Backend) buildDashboard(d model.Dashboard) (dashboard, error) {
	dash := dashboard{
		UID:      slugify(d.Name),
		Title:    d.Name,
		Tags:     d.Tags,
		Panels:   []panel{},
		Editable: true,
	}

	if dash.Tags == nil {
		dash.Tags = []string{}
	}

	panelID := 1
	for _, w := range d.Widgets {
		query, ok := w.QueryFor(backendName)
		if !ok {
			slog.Warn("skipping widget with no query for backend",
				"widget", w.Title,
				"backend", backendName,
			)
			continue
		}

		nativeType, err := typemap.Resolve(backendName, w.Type)
		if err != nil {
			return dashboard{}, fmt.Errorf("widget %q: %w", w.Title, err)
		}

		// Auto-layout: 12-wide panels, 2 per row (24-column grid).
		idx := panelID - 1
		col := idx % 2
		row := idx / 2

		p := panel{
			ID:    panelID,
			Title: w.Title,
			Type:  nativeType,
			GridPos: gridPos{
				H: 8,
				W: 12,
				X: col * 12,
				Y: row * 8,
			},
			Targets: []target{
				{
					Expr:  query,
					RefID: "A",
				},
			},
			Datasource: datasource{
				Type: "prometheus",
				UID:  "prometheus",
			},
		}

		dash.Panels = append(dash.Panels, p)
		panelID++
	}

	return dash, nil
}

// ensureFolder creates a Grafana folder if it doesn't already exist.
// Returns the folder UID.
func (b *Backend) ensureFolder(ctx context.Context, grafanaURL, apiKey, folderTitle string) (string, error) {
	folderUID := slugify(folderTitle)

	// Check if folder exists
	exists, err := b.folderExists(ctx, grafanaURL, apiKey, folderUID)
	if err != nil {
		return "", fmt.Errorf("checking folder: %w", err)
	}
	if exists {
		return folderUID, nil
	}

	// Create the folder
	payload, err := json.Marshal(folderPayload{UID: folderUID, Title: folderTitle})
	if err != nil {
		return "", fmt.Errorf("marshalling folder payload: %w", err)
	}

	url := strings.TrimRight(grafanaURL, "/") + "/api/folders"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", bearerPrefix+apiKey)
	}

	resp, err := b.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("creating folder: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("creating folder %q: API returned %d: %s", folderTitle, resp.StatusCode, string(body))
	}

	slog.Info("created Grafana folder", "folder", folderTitle, "uid", folderUID)
	return folderUID, nil
}

// folderExists checks whether a folder with the given UID exists.
func (b *Backend) folderExists(ctx context.Context, grafanaURL, apiKey, uid string) (bool, error) {
	url := strings.TrimRight(grafanaURL, "/") + "/api/folders/" + uid
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, err
	}
	if apiKey != "" {
		req.Header.Set("Authorization", bearerPrefix+apiKey)
	}

	resp, err := b.client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	return resp.StatusCode == http.StatusOK, nil
}

// fetchDashboard retrieves an existing dashboard by UID, returning its panel list.
// Returns (nil, nil) if the dashboard does not exist.
func (b *Backend) fetchDashboard(ctx context.Context, grafanaURL, apiKey, uid string) (*dashboard, error) {
	url := strings.TrimRight(grafanaURL, "/") + "/api/dashboards/uid/" + uid

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if apiKey != "" {
		req.Header.Set("Authorization", bearerPrefix+apiKey)
	}

	resp, err := b.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, nil
	}

	var wrapper struct {
		Dashboard dashboard `json:"dashboard"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&wrapper); err != nil {
		return nil, err
	}
	return &wrapper.Dashboard, nil
}

// readEnvConfig reads the Grafana connection settings from environment variables.
// GRAFANA_URL is required. GRAFANA_API_KEY is optional (not needed when anonymous
// auth with Admin role is enabled, e.g. in the local docker-compose setup).
func readEnvConfig() (grafanaURL, apiKey string, err error) {
	grafanaURL = os.Getenv("GRAFANA_URL")
	if grafanaURL == "" {
		return "", "", fmt.Errorf("GRAFANA_URL environment variable is not set")
	}

	apiKey = os.Getenv("GRAFANA_API_KEY")
	return grafanaURL, apiKey, nil
}

// slugify converts a string into a URL-safe identifier.
func slugify(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	re := regexp.MustCompile(`[^a-z0-9]+`)
	s = re.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	return s
}
