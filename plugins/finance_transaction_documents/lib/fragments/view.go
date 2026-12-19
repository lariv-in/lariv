package fragments

type LinkedRow struct {
	Label string
	Sub   string
	Href  string
}

type LinkedTableView struct {
	Title      string
	StorageKey string
	ColLabel   string
	SubLabel   string
	Rows       []LinkedRow
}
