package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/ucups/dashgen/internal/backend"
	"github.com/ucups/dashgen/internal/backend/datadog"
	"github.com/ucups/dashgen/internal/backend/grafana"
	"github.com/ucups/dashgen/internal/config"
	"github.com/ucups/dashgen/internal/model"
)

const (
	defaultTargets   = "datadog,grafana"
	targetFlagUsage  = "comma-separated list of backends"
	msgSkipDashboard = "no widgets with queries for backend, skipping dashboard"
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "dashgen",
		Short: "Multi-backend metric dashboard generator",
		Long:  "Generate and deploy dashboards to multiple observability backends (Datadog, Grafana) from a single YAML definition.",
	}

	rootCmd.AddCommand(
		newValidateCmd(),
		newRenderCmd(),
		newDeployCmd(),
		newPlanCmd(),
	)

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

// addTargetFlag adds the --target flag to a command with shared defaults.
func addTargetFlag(cmd *cobra.Command, targets *string) {
	cmd.Flags().StringVar(targets, "target", defaultTargets, targetFlagUsage)
}

// loadAllAndResolve loads dashboards from multiple paths and resolves backends.
func loadAllAndResolve(paths []string, targets string) ([]model.Dashboard, []backend.Backend, error) {
	dashboards, err := config.LoadPaths(paths)
	if err != nil {
		return nil, nil, err
	}
	backends, err := resolveBackends(targets)
	if err != nil {
		return nil, nil, err
	}
	return dashboards, backends, nil
}

// forEachDashboard iterates over every (backend, dashboard) pair, skipping
// dashboards that have no widgets for that backend. The callback receives only
// pairs that are actionable.
func forEachDashboard(
	backends []backend.Backend,
	dashboards []model.Dashboard,
	fn func(b backend.Backend, d model.Dashboard) error,
) error {
	for _, b := range backends {
		for _, d := range dashboards {
			if len(d.WidgetsFor(b.Name())) == 0 {
				slog.Warn(msgSkipDashboard, "dashboard", d.Name, "backend", b.Name())
				continue
			}
			if err := fn(b, d); err != nil {
				return err
			}
		}
	}
	return nil
}

func newValidateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "validate <config.yaml> [config2.yaml] [dir/]",
		Short: "Validate dashboard YAML config(s)",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dashboards, err := config.LoadPaths(args)
			if err != nil {
				return fmt.Errorf("validation failed: %w", err)
			}
			fmt.Printf("valid: %d dashboard(s) with %d total widget(s) from %d path(s)\n",
				len(dashboards), countWidgets(dashboards), len(args))
			return nil
		},
	}
}

func newRenderCmd() *cobra.Command {
	var targets, outDir string

	cmd := &cobra.Command{
		Use:   "render <config.yaml> [config2.yaml] [dir/]",
		Short: "Render backend-native dashboard JSON to disk",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dashboards, backends, err := loadAllAndResolve(args, targets)
			if err != nil {
				return err
			}

			if outDir == "" {
				outDir = "."
			}
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return fmt.Errorf("creating output directory: %w", err)
			}

			return forEachDashboard(backends, dashboards, func(b backend.Backend, d model.Dashboard) error {
				return renderOne(b, d, outDir)
			})
		},
	}

	addTargetFlag(cmd, &targets)
	cmd.Flags().StringVar(&outDir, "out", "./out", "output directory for rendered JSON")
	return cmd
}

func renderOne(b backend.Backend, d model.Dashboard, outDir string) error {
	payload, err := b.Render(d)
	if err != nil {
		return fmt.Errorf("rendering %q for %s: %w", d.Name, b.Name(), err)
	}

	payload = prettyJSON(payload)

	filename := fmt.Sprintf("%s-%s.json", slugify(d.Name), b.Name())
	path := filepath.Join(outDir, filename)
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	fmt.Printf("rendered: %s\n", path)
	return nil
}

func newDeployCmd() *cobra.Command {
	var targets string

	cmd := &cobra.Command{
		Use:   "deploy <config.yaml> [config2.yaml] [dir/]",
		Short: "Deploy dashboards to backends via their APIs",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dashboards, backends, err := loadAllAndResolve(args, targets)
			if err != nil {
				return err
			}
			return deployAll(backends, dashboards)
		},
	}

	addTargetFlag(cmd, &targets)
	return cmd
}

func deployAll(backends []backend.Backend, dashboards []model.Dashboard) error {
	ctx := context.Background()
	var failures []string

	_ = forEachDashboard(backends, dashboards, func(b backend.Backend, d model.Dashboard) error {
		if err := deployOne(ctx, b, d); err != nil {
			failures = append(failures, fmt.Sprintf("%s/%s: %v", b.Name(), d.Name, err))
		}
		return nil // continue deploying remaining dashboards
	})

	if len(failures) > 0 {
		return fmt.Errorf("deploy completed with %d failure(s):\n  %s",
			len(failures), strings.Join(failures, "\n  "))
	}
	return nil
}

func deployOne(ctx context.Context, b backend.Backend, d model.Dashboard) error {
	fmt.Printf("deploying %q to %s...\n", d.Name, b.Name())
	if err := b.Deploy(ctx, d); err != nil {
		slog.Error("deploy failed", "dashboard", d.Name, "backend", b.Name(), "error", err)
		return err
	}
	fmt.Printf("deployed %q to %s\n", d.Name, b.Name())
	return nil
}

func newPlanCmd() *cobra.Command {
	var targets string

	cmd := &cobra.Command{
		Use:   "plan <config.yaml> [config2.yaml] [dir/]",
		Short: "Dry-run: show what would be created/updated",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dashboards, backends, err := loadAllAndResolve(args, targets)
			if err != nil {
				return err
			}

			ctx := context.Background()
			return forEachDashboard(backends, dashboards, func(b backend.Backend, d model.Dashboard) error {
				diff, err := b.Plan(ctx, d)
				if err != nil {
					return fmt.Errorf("planning %q for %s: %w", d.Name, b.Name(), err)
				}
				fmt.Printf("[%s] %s: %s\n", diff.Backend, diff.Action, diff.Summary)
				return nil
			})
		},
	}

	addTargetFlag(cmd, &targets)
	return cmd
}

func resolveBackends(targets string) ([]backend.Backend, error) {
	var backends []backend.Backend
	for name := range strings.SplitSeq(targets, ",") {
		name = strings.TrimSpace(name)
		switch name {
		case "grafana":
			backends = append(backends, grafana.New())
		case "datadog":
			backends = append(backends, datadog.New(nil))
		default:
			return nil, fmt.Errorf("unknown backend: %q", name)
		}
	}
	if len(backends) == 0 {
		return nil, fmt.Errorf("no backends specified")
	}
	return backends, nil
}

func countWidgets(dashboards []model.Dashboard) int {
	n := 0
	for _, d := range dashboards {
		n += len(d.Widgets)
	}
	return n
}

func prettyJSON(data json.RawMessage) json.RawMessage {
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return data
	}
	formatted, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return data
	}
	return formatted
}

func slugify(s string) string {
	s = strings.ToLower(s)
	s = strings.ReplaceAll(s, " ", "-")
	var result strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			result.WriteRune(r)
		}
	}
	return result.String()
}
