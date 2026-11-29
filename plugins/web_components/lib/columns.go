package lib

import "strings"

// ColumnSpec defines a selectable table column with a stable key and display label.
type ColumnSpec struct {
	Key   string
	Label string
}

// ColumnOption represents a column in a table's column picker and its enabled state.
type ColumnOption struct {
	Key     string
	Label   string
	Enabled bool
}

// ParseColumns parses a comma-separated list of column keys against allowed specs.
// If raw is empty or matches no allowed keys, all specs default to enabled and encoded is "".
func ParseColumns(raw string, specs []ColumnSpec) (options []ColumnOption, enabled map[string]bool, encoded string) {
	enabled = make(map[string]bool, len(specs))
	requested := make(map[string]bool)
	for part := range strings.SplitSeq(raw, ",") {
		k := strings.TrimSpace(part)
		if k != "" {
			requested[k] = true
		}
	}

	matched := 0
	for _, s := range specs {
		if requested[s.Key] {
			matched++
		}
	}

	allEnabled := matched == 0 || matched == len(specs)
	options = make([]ColumnOption, 0, len(specs))
	enabledKeys := make([]string, 0, len(specs))
	for _, s := range specs {
		on := allEnabled || requested[s.Key]
		enabled[s.Key] = on
		options = append(options, ColumnOption{
			Key:     s.Key,
			Label:   s.Label,
			Enabled: on,
		})
		if on {
			enabledKeys = append(enabledKeys, s.Key)
		}
	}

	if !allEnabled {
		encoded = strings.Join(enabledKeys, ",")
	}
	return options, enabled, encoded
}
