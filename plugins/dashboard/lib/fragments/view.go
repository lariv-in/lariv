package fragments

// PageView is the launchpad document shell.
type PageView struct {
	Title         string
	LaunchpadHref string
	// TopbarFrag and AppsFrag are html_frags names rendered inside the page.
	TopbarFrag string
	AppsFrag   string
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
