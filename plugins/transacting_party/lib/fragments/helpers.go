package fragments

import "strconv"

func itoa(n int) string {
	return strconv.Itoa(n)
}

// pageSizeText is the page size the table control and the list query share.
// An unset size uses the table control's default.
func pageSizeText(n int) string {
	if n < 1 {
		n = 12
	}
	return strconv.Itoa(n)
}
