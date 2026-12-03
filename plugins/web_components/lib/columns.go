package lib

import "strings"

// ColumnSpec defines a selectable table column with a stable key and display label.
// If at least one spec in a slice has Default set to true, only those specs are enabled
// by default; otherwise all specs are enabled by default.
type ColumnSpec struct {
	Key     string
	Label   string
	Default bool
}

// ColumnOption represents a column in a table's column picker and its enabled state.
type ColumnOption struct {
	Key     string
	Label   string
	Enabled bool
	Default bool
}

func hasExplicitDefaultColumns(specs []ColumnSpec) bool {
	for _, s := range specs {
		if s.Default {
			return true
		}
	}
	return false
}

// DefaultColumns returns the comma-separated default column keys for specs when a subset
// of columns is marked Default, or "" when all columns are enabled by default.
func DefaultColumns(specs []ColumnSpec) string {
	if !hasExplicitDefaultColumns(specs) {
		return ""
	}
	defaults := make([]string, 0, len(specs))
	for _, s := range specs {
		if s.Default {
			defaults = append(defaults, s.Key)
		}
	}
	if len(defaults) == len(specs) {
		return ""
	}
	return strings.Join(defaults, ",")
}

// ParseColumns parses a comma-separated list of column keys against allowed specs.
// If raw is empty or matches no allowed keys, the default specs are enabled (those with
// Default: true, or all specs if none are marked Default) and encoded is "".
// Encoded is also "" whenever the enabled set matches the default set.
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

	explicitDefaults := hasExplicitDefaultColumns(specs)
	useDefaults := matched == 0
	matchesDefault := true

	options = make([]ColumnOption, 0, len(specs))
	enabledKeys := make([]string, 0, len(specs))
	for _, s := range specs {
		def := !explicitDefaults || s.Default
		on := def
		if !useDefaults {
			on = requested[s.Key]
		}
		if on != def {
			matchesDefault = false
		}
		enabled[s.Key] = on
		options = append(options, ColumnOption{
			Key:     s.Key,
			Label:   s.Label,
			Enabled: on,
			Default: def,
		})
		if on {
			enabledKeys = append(enabledKeys, s.Key)
		}
	}

	if !matchesDefault {
		encoded = strings.Join(enabledKeys, ",")
	}
	return options, enabled, encoded
}
