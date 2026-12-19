package lib

import "fmt"

const (
	colorMask          = 0x00ffffff
	defaultStatusColor = 0x006366f1

	statusTodo       = "To Do"
	statusInProgress = "In Progress"
	statusDone       = "Done"

	slugTodo       = "todo"
	slugInProgress = "in-progress"
	slugDone       = "done"

	seedTodo       = 0x006366f1
	seedInProgress = 0x00f59e0b
	seedDone       = 0x0022c55e
)

// statusPalette is the reference catalog of 12 status colors; forms and store
// helpers accept any valid 24-bit RGB hex color (0x000000–0xffffff).
var statusPalette = []uint32{
	0x00ef4444,
	0x00f97316,
	0x00f59e0b,
	0x0084cc16,
	0x0022c55e,
	0x0014b8a6,
	0x0006b6d4,
	0x003b82f6,
	0x006366f1,
	0x008b5cf6,
	0x00a855f7,
	0x00ec4899,
}

func u24ToHex(color uint32) string {
	return fmt.Sprintf("#%06x", color&colorMask)
}

func hexToU24(raw string) (uint32, bool) {
	s := trim(raw)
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
	return v & colorMask, true
}

func paletteColor(color uint32) bool {
	color &= colorMask
	for _, c := range statusPalette {
		if c&colorMask == color {
			return true
		}
	}
	return false
}

func statusSlug(name string) (string, bool) {
	switch name {
	case statusTodo:
		return slugTodo, true
	case statusInProgress:
		return slugInProgress, true
	case statusDone:
		return slugDone, true
	default:
		return "", false
	}
}

func statusNameFromSlug(slug string) (string, bool) {
	switch slug {
	case slugTodo:
		return statusTodo, true
	case slugInProgress:
		return statusInProgress, true
	case slugDone:
		return statusDone, true
	default:
		return "", false
	}
}

func builtinStatusNames() []string {
	return []string{statusTodo, statusInProgress, statusDone}
}
