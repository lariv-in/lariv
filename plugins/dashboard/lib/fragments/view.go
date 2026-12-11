package fragments

// PageView is the launchpad document shell.
type PageView struct {
	Title string
	// AppsFrag is the html_frags name rendered inside the page.
	AppsFrag string
}

// AppsView is the grid of launchable tiles.
type AppsView struct {
	Tiles []Tile
}

// Tile is one launchable app on the grid.
type Tile struct {
	Name string
	Href string
	Icon string
}
