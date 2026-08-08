package backend

import (
	"context"
	"encoding/json"

	"github.com/ucups/dashgen/internal/model"
)

// Diff represents the changes that would be made by a deploy operation.
type Diff struct {
	DashboardName string
	Backend       string
	Action        string // "create" or "update"
	Summary       string // human-readable summary
}

// Backend defines the interface that each observability backend must implement.
type Backend interface {
	// Name returns the backend identifier (e.g. "datadog", "grafana").
	Name() string

	// Render builds the backend-native dashboard JSON payload from a generic dashboard.
	Render(d model.Dashboard) (json.RawMessage, error)

	// Deploy applies the dashboard to the backend via its API.
	Deploy(ctx context.Context, d model.Dashboard) error

	// Plan performs a dry-run, returning what would change without applying.
	Plan(ctx context.Context, d model.Dashboard) (*Diff, error)
}
