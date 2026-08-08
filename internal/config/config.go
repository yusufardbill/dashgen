package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ucups/dashgen/internal/model"
	"github.com/ucups/dashgen/internal/typemap"
	"gopkg.in/yaml.v3"
)

// FileConfig represents the top-level YAML configuration structure.
type FileConfig struct {
	Version    string            `yaml:"version"`
	Dashboards []DashboardConfig `yaml:"dashboards"`
}

// DashboardConfig represents a single dashboard in the YAML config.
type DashboardConfig struct {
	Name        string         `yaml:"name"`
	Description string         `yaml:"description"`
	Tags        []string       `yaml:"tags"`
	Folder      string         `yaml:"folder"`
	Widgets     []WidgetConfig `yaml:"widgets"`
}

// WidgetConfig represents a single widget in the YAML config.
type WidgetConfig struct {
	Title   string            `yaml:"title"`
	Type    string            `yaml:"type"`
	Queries map[string]string `yaml:"queries"`
}

// Load reads and parses a single YAML config file, returning the validated dashboards.
func Load(path string) ([]model.Dashboard, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config file: %w", err)
	}
	return Parse(data)
}

// LoadPaths loads dashboards from multiple file paths and/or directories.
// Directories are scanned recursively for .yaml and .yml files.
func LoadPaths(paths []string) ([]model.Dashboard, error) {
	files, err := resolveFiles(paths)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no YAML files found in the provided paths")
	}

	var all []model.Dashboard
	for _, f := range files {
		dashboards, err := Load(f)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		all = append(all, dashboards...)
	}
	return all, nil
}

// resolveFiles expands paths into individual YAML files.
// Plain files are kept as-is; directories are walked for .yaml/.yml files.
func resolveFiles(paths []string) ([]string, error) {
	var files []string
	for _, p := range paths {
		resolved, err := resolvePath(p)
		if err != nil {
			return nil, err
		}
		files = append(files, resolved...)
	}
	return files, nil
}

func resolvePath(p string) ([]string, error) {
	info, err := os.Stat(p)
	if err != nil {
		return nil, fmt.Errorf("cannot access %q: %w", p, err)
	}
	if !info.IsDir() {
		return []string{p}, nil
	}

	var files []string
	err = filepath.WalkDir(p, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext == ".yaml" || ext == ".yml" {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walking directory %q: %w", p, err)
	}
	return files, nil
}

// Parse parses raw YAML bytes into validated dashboards.
func Parse(data []byte) ([]model.Dashboard, error) {
	var cfg FileConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing YAML: %w", err)
	}
	return validate(cfg)
}

func validate(cfg FileConfig) ([]model.Dashboard, error) {
	if cfg.Version == "" {
		return nil, fmt.Errorf("missing required field: version")
	}
	if len(cfg.Dashboards) == 0 {
		return nil, fmt.Errorf("no dashboards defined")
	}

	var dashboards []model.Dashboard
	for i, dc := range cfg.Dashboards {
		if dc.Name == "" {
			return nil, fmt.Errorf("dashboard[%d]: missing required field: name", i)
		}
		if len(dc.Widgets) == 0 {
			return nil, fmt.Errorf("dashboard[%d] %q: no widgets defined", i, dc.Name)
		}

		d := model.Dashboard{
			Name:        dc.Name,
			Description: dc.Description,
			Tags:        dc.Tags,
			Folder:      dc.Folder,
		}

		for j, wc := range dc.Widgets {
			if wc.Title == "" {
				return nil, fmt.Errorf("dashboard[%d] %q, widget[%d]: missing required field: title", i, dc.Name, j)
			}
			if wc.Type == "" {
				return nil, fmt.Errorf("dashboard[%d] %q, widget[%d] %q: missing required field: type", i, dc.Name, j, wc.Title)
			}
			if !typemap.IsValidType(wc.Type) {
				return nil, fmt.Errorf("dashboard[%d] %q, widget[%d] %q: unknown widget type %q (valid types: %v)",
					i, dc.Name, j, wc.Title, wc.Type, typemap.ValidGenericTypes)
			}
			if len(wc.Queries) == 0 {
				return nil, fmt.Errorf("dashboard[%d] %q, widget[%d] %q: at least one query must be defined",
					i, dc.Name, j, wc.Title)
			}

			d.Widgets = append(d.Widgets, model.Widget{
				Title:   wc.Title,
				Type:    wc.Type,
				Queries: wc.Queries,
			})
		}

		dashboards = append(dashboards, d)
	}

	return dashboards, nil
}
