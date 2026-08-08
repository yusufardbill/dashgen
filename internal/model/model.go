package model

// Dashboard represents a generic dashboard definition that can be rendered
// to any supported backend.
type Dashboard struct {
	Name        string
	Description string
	Tags        []string
	Folder      string // target folder/directory in the backend (e.g. Grafana folder)
	Widgets     []Widget
}

// Widget represents a single panel/widget within a dashboard.
type Widget struct {
	Title   string
	Type    string            // generic type: timeseries, single_stat, heatmap, table
	Queries map[string]string // key = backend name, value = native query string
}

// QueryFor returns the native query string for the given backend.
// Returns ("", false) if no query is defined for that backend.
func (w Widget) QueryFor(backend string) (string, bool) {
	q, ok := w.Queries[backend]
	if !ok || q == "" {
		return "", false
	}
	return q, true
}

// WidgetsFor returns only the widgets that have a query defined for the given backend.
func (d Dashboard) WidgetsFor(backend string) []Widget {
	var out []Widget
	for _, w := range d.Widgets {
		if _, ok := w.QueryFor(backend); ok {
			out = append(out, w)
		}
	}
	return out
}
