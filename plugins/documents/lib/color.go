package lib

import (
	"fmt"
	"strings"
)

const (
	tagColorMask    = 0x00ffffff
	defaultTagColor = 0x006366f1 // indigo (#6366f1), matching migration default 6514417
)

// FormatTagColor formats a 24-bit RGB tag color as a #rrggbb hex string.
func FormatTagColor(color int32) string {
	return u24ToHex(uint32(color))
}

func u24ToHex(color uint32) string {
	return fmt.Sprintf("#%06x", color&tagColorMask)
}

// hexToU24 parses a 6-digit hex color string (with or without leading '#') into a 24-bit RGB value.
func hexToU24(raw string) (uint32, bool) {
	s := strings.TrimSpace(raw)
	if len(s) > 0 && s[0] == '#' {
		s = s[1:]
	}
	if len(s) != 6 {
		return 0, false
	}
	var v uint32
	for _, c := range s {
		var d uint32
		switch {
		case c >= '0' && c <= '9':
			d = uint32(c - '0')
		case c >= 'a' && c <= 'f':
			d = uint32(c-'a') + 10
		case c >= 'A' && c <= 'F':
			d = uint32(c-'A') + 10
		default:
			return 0, false
		}
		v = v<<4 | d
	}
	return v & tagColorMask, true
}
