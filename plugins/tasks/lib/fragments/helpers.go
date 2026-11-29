package fragments

import "strconv"

func itoa(n int) string { return strconv.Itoa(n) }

func colEnabled(enabled map[string]bool, key string) bool {
	if enabled == nil {
		return true
	}
	return enabled[key]
}

func indent(depth int) string {
	if depth <= 0 {
		return ""
	}
	out := ""
	for i := 0; i < depth; i++ {
		out += "· "
	}
	return out
}
