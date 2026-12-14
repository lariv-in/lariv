package fragments

import (
	"fmt"
	"strings"
)

const defaultLuaTooltipFallback = "Runs in a sandboxed Lua environment and must return a table.\nThe returned table is passed as the root data (.) to the Markdown Go template.\nGlobals: string, table, math, ipairs, pairs, next, pcall, xpcall, select, tonumber, tostring, type, unpack, assert, error."

func luaTooltipText(tooltip string) string {
	if strings.TrimSpace(tooltip) != "" {
		return tooltip
	}
	return defaultLuaTooltipFallback
}

func tagBadgeStyle(hex string) string {
	if hex == "" {
		return "display: inline-flex; align-items: center; gap: 0.375rem; width: fit-content; padding: 0.125rem 0.5rem; border-radius: 9999px; font-size: 0.8125rem; font-weight: 600;"
	}
	return fmt.Sprintf(
		"display: inline-flex; align-items: center; gap: 0.375rem; width: fit-content; padding: 0.125rem 0.5rem; border-radius: 9999px; font-size: 0.8125rem; font-weight: 600; background-color: color-mix(in srgb, %s 18%%, transparent); border: 1px solid color-mix(in srgb, %s 40%%, transparent);",
		hex, hex,
	)
}

func tagTableBadgeStyle(hex string) string {
	if hex == "" {
		return "display: inline-flex; align-items: center; gap: 0.375rem; width: fit-content; padding: 0.125rem 0.5rem; border-radius: 9999px; font-size: 0.8125rem; font-weight: 600;"
	}
	return fmt.Sprintf(
		"display: inline-flex; align-items: center; gap: 0.375rem; width: fit-content; padding: 0.125rem 0.5rem; border-radius: 9999px; font-size: 0.8125rem; font-weight: 600; background-color: color-mix(in srgb, %s 18%%, transparent);",
		hex,
	)
}

func tagDotStyle(hex string) string {
	if hex == "" {
		return "width: 0.5rem; height: 0.5rem; border-radius: 9999px; flex: none;"
	}
	return fmt.Sprintf("width: 0.5rem; height: 0.5rem; border-radius: 9999px; flex: none; background-color: %s;", hex)
}
