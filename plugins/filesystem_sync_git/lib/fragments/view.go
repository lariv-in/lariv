package fragments

import (
	"context"

	"github.com/a-h/templ"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const (
	FragDocument = "lariv.filesystem_sync_git.document"
	FragNav      = "lariv.filesystem_sync_git.nav"
	FragBody     = "lariv.filesystem_sync_git.body"
)

type pageKey struct{}

// Crumb is one breadcrumb item.
type Crumb struct {
	Label string
	Href  string
}

// MenuItem is one sidebar link.
type MenuItem struct {
	Title  string
	Href   string
	Active bool
}

// MenuSection is one stacked <lariv-sidebar-menu> group.
type MenuSection struct {
	Title string
	Items []MenuItem
}

// Page carries document/nav/body rendering state.
type Page struct {
	Title  string
	Modal  bool
	Menus  []MenuSection
	Crumbs []Crumb
	Main   templ.Component
}

func WithPage(ctx context.Context, page Page) context.Context {
	return context.WithValue(ctx, pageKey{}, page)
}

func PageFrom(ctx context.Context) Page {
	p, _ := ctx.Value(pageKey{}).(Page)
	return p
}

type SyncRow struct {
	DirectoryID string
	Directory   string
	GitURL      string
	Identifier  string
	Subpath     string
	LastSynced  string
	UpdatedAt   string
	Href        string
	RunHref     string
	EditHref    string
	DeleteHref  string
}

type ListView struct {
	Action     string
	Query      string
	Sort       string
	Page       int
	Pages      int
	PageSize   int
	Error      string
	Schema     string
	Columns    []webcomponents.ColumnOption
	Enabled    map[string]bool
	Rows       []SyncRow
	CreateHref string
	URLHref    string
	IdentHref  string
	PrevHref   string
	NextHref   string
}

type FormView struct {
	Action           string
	Title            string
	Submit           string
	Error            string
	DirectoryID      string
	DirectoryDisplay string
	DirectoryHref    string
	GitURL           string
	GitIdentifier    string
	Subpath          string
	DeleteHref       string
}

type DetailView struct {
	Directory     string
	DirectoryHref string
	GitURL        string
	Identifier    string
	Subpath       string
	LastSynced    string
	UpdatedAt     string
	RunHref       string
	ForceHref     string
	EditHref      string
	DeleteHref    string
}

type ConfirmView struct {
	Action  string
	Title   string
	Message string
	Error   string
	Submit  string
	Variant string
}

type StatRow struct {
	Label string
	Value string
}

type ResultView struct {
	Title    string
	Skipped  bool
	CommitID string
	Rows     []StatRow
	BackHref string
}

func colEnabled(enabled map[string]bool, key string) bool {
	if len(enabled) == 0 {
		return true
	}
	return enabled[key]
}
