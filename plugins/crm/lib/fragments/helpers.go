package fragments

import "strconv"

func itoa(n int) string {
	return strconv.Itoa(n)
}

func colEnabled(enabled map[string]bool, key string) bool {
	if enabled == nil {
		return true
	}
	return enabled[key]
}
