package fragments

import (
	"fmt"
	"strconv"
)

func itoa(n int) string { return strconv.Itoa(n) }

func statusBadgeStyle(hex string) string {
	if hex == "" {
		return "display: inline-flex; align-items: center; gap: 0.375rem; width: fit-content; padding: 0.125rem 0.5rem; border-radius: 9999px; font-size: 0.8125rem; font-weight: 600;"
	}
	return fmt.Sprintf(
		"display: inline-flex; align-items: center; gap: 0.375rem; width: fit-content; padding: 0.125rem 0.5rem; border-radius: 9999px; font-size: 0.8125rem; font-weight: 600; background-color: color-mix(in srgb, %s 18%%, transparent); border: 1px solid color-mix(in srgb, %s 40%%, transparent);",
		hex, hex,
	)
}

func statusTableBadgeStyle(hex string) string {
	if hex == "" {
		return "display: inline-flex; align-items: center; gap: 0.375rem; width: fit-content; padding: 0.125rem 0.5rem; font-size: 0.8125rem; font-weight: 600;"
	}
	return fmt.Sprintf(
		"display: inline-flex; align-items: center; gap: 0.375rem; width: fit-content; padding: 0.125rem 0.5rem; font-size: 0.8125rem; font-weight: 600; background-color: color-mix(in srgb, %s 18%%, transparent);",
		hex,
	)
}

func statusDotStyle(hex string) string {
	if hex == "" {
		return "width: 0.5rem; height: 0.5rem; border-radius: 9999px; flex: none;"
	}
	return fmt.Sprintf("width: 0.5rem; height: 0.5rem; border-radius: 9999px; flex: none; background-color: %s;", hex)
}

func statusButtonStyle(hex string) string {
	if hex == "" {
		return ""
	}
	return fmt.Sprintf("--lariv-primary: %s;", hex)
}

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
