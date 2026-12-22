package fragments

import (
	"strconv"

	"github.com/a-h/templ"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func colEnabled(enabled map[string]bool, key string) bool {
	return enabled == nil || enabled[key]
}

// Crumb is one breadcrumb item in the dashboard shell.
type Crumb struct {
	Label string
	Href  string
}

// SidebarItem is one link entry in a sidebar menu.
type SidebarItem struct {
	Title  string
	Href   string
	Active bool
}

// SidebarSection is one titled <lariv-sidebar-menu> group.
type SidebarSection struct {
	Title string
	Items []SidebarItem
}

// SidebarView holds stacked sidebar menu groups (current route menu above Website Admin).
type SidebarView struct {
	Sections []SidebarSection
}

// Page wraps document metadata, sidebar navigation, breadcrumbs, and main fragment content.
type Page struct {
	Title   string
	Modal   bool
	Crumbs  []Crumb
	Sidebar templ.Component
	Main    templ.Component
}

// SortHeader describes a sortable column header link.
type SortHeader struct {
	Label string
	Href  string
	Dir   string
}

// RouteRow is one row in the Routes list table.
type RouteRow struct {
	IDText         string
	Path           string
	DetailHref     string
	RouteTypeLabel string
	PageName       string
	PageHref       string
	ActiveLabel    string
	ThemeLabel     string
	UpdatedAt      string
	EditHref       string
	DeleteHref     string
}

// RouteListView holds state for RoutesListPage.
type RouteListView struct {
	FilterAction string
	CreateHref   string
	Query        string
	Schema       string
	Sort         string
	Error        string
	Columns      []webcomponents.ColumnOption
	Enabled      map[string]bool
	SortPath     SortHeader
	SortType     SortHeader
	SortActive   SortHeader
	SortTheme    SortHeader
	SortUpdated  SortHeader
	Rows         []RouteRow
	Page         int
	Pages        int
	PageSize     int
	PrevHref     string
	NextHref     string
}

// RefNodeItem is one linked reference file shown on RouteDetailPage.
type RefNodeItem struct {
	ID   int64
	Name string
	Path string
	Href string
}

// RouteDetailView holds state for RouteDetailPage.
type RouteDetailView struct {
	IDText          string
	Path            string
	LiveHref        string
	BuilderHref     string
	EditHref        string
	DeleteHref      string
	IsDirectory     bool
	RouteTypeLabel  string
	PageName        string
	PageHref        string
	IndexName       string
	IndexHref       string
	SPAModeLabel    string
	PrettyURLsLabel string
	ActiveLabel     string
	ThemeLabel      string
	UpdatedAt       string
	CreatedAt       string
	References      []RefNodeItem
	RefsTableHref   string
	RefsJSON        string
}

// FKValue represents a foreign-key selector field value and picker URL.
type FKValue struct {
	ID      int64
	Display string
	Href    string
	Choices string
}

// Value returns the string form of ID for form attributes, or empty when unset.
func (f FKValue) Value() string {
	if f.ID <= 0 {
		return ""
	}
	return strconv.FormatInt(f.ID, 10)
}

// ThemeOption is one <option> in the theme selector.
type ThemeOption struct {
	Value    string
	Label    string
	Selected bool
}

// RouteFormView holds state for RouteForm (both create and edit modes).
type RouteFormView struct {
	Title          string
	Action         string
	CancelHref     string
	DeleteHref     string
	Error          string
	Path           string
	RouteType      string
	PageSource     string
	Page           FKValue
	NewPageName    string
	Directory      FKValue
	IndexFile      FKValue
	SPAMode        bool
	PrettyURLs     bool
	RefsHref       string
	RefsCreateHref string
	// RefsTableHref renders the selected reference files as a table.
	RefsTableHref string
	RefsJSON      string
	IsActive      bool
	Theme         string
	ThemeOptions  []ThemeOption
}

// DeleteView holds state for RouteDeleteForm.
type DeleteView struct {
	Title      string
	Action     string
	CancelHref string
	Error      string
	Message    string
}

// PreferencesView holds state for PreferencesPage.
type PreferencesView struct {
	Action    string
	Error     string
	Saved     bool
	Refreshed bool
	CSS       FKValue
	JS        FKValue
}

// BuilderView holds state for BuilderDocument.
type BuilderView struct {
	Title      string
	BackHref   string
	PagePath   string
	Theme      string
	LoadURL    string
	StoreURL   string
	UploadURL  string
	ThemeURL   string
	ConfigJSON string
}

func itoa(n int) string {
	return strconv.Itoa(n)
}
