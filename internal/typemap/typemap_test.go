package typemap

import "testing"

func TestResolve(t *testing.T) {
	tests := []struct {
		name        string
		backend     string
		genericType string
		wantNative  string
		wantErr     bool
	}{
		// Datadog mappings
		{"datadog timeseries", "datadog", "timeseries", "timeseries", false},
		{"datadog single_stat", "datadog", "single_stat", "query_value", false},
		{"datadog heatmap", "datadog", "heatmap", "heatmap", false},
		{"datadog table", "datadog", "table", "query_table", false},

		// Grafana mappings
		{"grafana timeseries", "grafana", "timeseries", "timeseries", false},
		{"grafana single_stat", "grafana", "single_stat", "stat", false},
		{"grafana heatmap", "grafana", "heatmap", "heatmap", false},
		{"grafana table", "grafana", "table", "table", false},

		// Error cases
		{"unknown backend", "prometheus", "timeseries", "", true},
		{"unknown type", "datadog", "gauge", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Resolve(tt.backend, tt.genericType)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Resolve(%q, %q) error = %v, wantErr %v", tt.backend, tt.genericType, err, tt.wantErr)
			}
			if got != tt.wantNative {
				t.Errorf("Resolve(%q, %q) = %q, want %q", tt.backend, tt.genericType, got, tt.wantNative)
			}
		})
	}
}

func TestIsValidType(t *testing.T) {
	tests := []struct {
		name        string
		genericType string
		want        bool
	}{
		{"timeseries is valid", "timeseries", true},
		{"single_stat is valid", "single_stat", true},
		{"heatmap is valid", "heatmap", true},
		{"table is valid", "table", true},
		{"unknown type is invalid", "gauge", false},
		{"empty string is invalid", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IsValidType(tt.genericType)
			if got != tt.want {
				t.Errorf("IsValidType(%q) = %v, want %v", tt.genericType, got, tt.want)
			}
		})
	}
}
