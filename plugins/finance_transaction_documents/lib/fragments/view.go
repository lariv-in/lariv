// Package fragments contains templ components and view types for rendering linked
// transaction/document tables and picker inputs embedded in finance_accounts and
// documents pages.
package fragments

// LinkedRow represents one row inside LinkedTable.
type LinkedRow struct {
	Label string
	// Sub is optional secondary column text rendered only when LinkedTableView.SubLabel is non-empty.
	Sub  string
	Href string
}

// LinkedTableView holds the table title, storage key, column headings, and rows for LinkedTable.
type LinkedTableView struct {
	Title      string
	StorageKey string
	ColLabel   string
	// SubLabel enables the optional second column when non-empty.
	SubLabel string
	Rows     []LinkedRow
}
