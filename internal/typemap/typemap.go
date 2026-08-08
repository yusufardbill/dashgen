package typemap

import "fmt"

// widgetTypeMap maps generic widget types to backend-specific widget types.
// key: backend name, value: map of generic type -> native type.
var widgetTypeMap = map[string]map[string]string{
	"datadog": {
		"timeseries":  "timeseries",
		"single_stat": "query_value",
		"heatmap":     "heatmap",
		"table":       "query_table",
	},
	"grafana": {
		"timeseries":  "timeseries",
		"single_stat": "stat",
		"heatmap":     "heatmap",
		"table":       "table",
	},
}

// ValidGenericTypes returns all supported generic widget types.
var ValidGenericTypes = []string{"timeseries", "single_stat", "heatmap", "table"}

// Resolve maps a generic widget type to the backend-specific type.
// Returns an error if the generic type is unknown.
func Resolve(backend, genericType string) (string, error) {
	backendMap, ok := widgetTypeMap[backend]
	if !ok {
		return "", fmt.Errorf("unknown backend: %q", backend)
	}
	nativeType, ok := backendMap[genericType]
	if !ok {
		return "", fmt.Errorf("unknown widget type %q for backend %q", genericType, backend)
	}
	return nativeType, nil
}

// IsValidType checks whether a generic widget type is valid.
func IsValidType(genericType string) bool {
	for _, t := range ValidGenericTypes {
		if t == genericType {
			return true
		}
	}
	return false
}
