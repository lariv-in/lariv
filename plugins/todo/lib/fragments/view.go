package fragments

import (
	"context"

	"github.com/a-h/templ"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func colEnabled(enabled map[string]bool, key string) bool {
	return enabled == nil || enabled[key]
}

type pageKey struct{}

// Page holds the shell and body content for one response.
type Page struct {
	Title   string
	Crumbs  []Crumb
	Sidebar templ.Component
	Main    templ.Component
	Modal   bool
}

func WithPage(ctx context.Context, page Page) context.Context {
	return context.WithValue(ctx, pageKey{}, page)
}

func PageFrom(ctx context.Context) Page {
	page, _ := ctx.Value(pageKey{}).(Page)
	return page
}

// Crumb is one breadcrumb item.
type Crumb struct {
	Label string
	Href  string
}

// SidebarView holds stacked sidebar menus.
type SidebarView struct {
	Sections []SidebarSection
}

type SidebarSection struct {
	Title string
	Items []SidebarItem
}

type SidebarItem struct {
	Title  string
	Href   string
	Active bool
}

// PageRow is one row in the page list.
type PageRow struct {
	IDText  string
	Title   string
	Created    string
	Updated    string
	Href       string
	EditHref   string
	DeleteHref string
}

// ListView drives ListPage.
type ListView struct {
	Action      string
	CreateHref  string
	Query       string
	Schema      string
	Sort        string
	IDHref      string
	TitleHref   string
	CreatedHref string
	UpdatedHref string
	Error       string
	Columns     []webcomponents.ColumnOption
	Enabled     map[string]bool
	Rows        []PageRow
	Page        int
	Pages       int
	PageSize    int
	PrevHref    string
	NextHref    string
}

// DetailView drives DetailPage.
type DetailView struct {
	Title    string
	EditHref string
	UserID   string
	PageID   string
	WSURL    string
}

// FormView drives PageForm.
type FormView struct {
	Title      string
	Action     string
	Cancel     string
	Submit     string
	Error      string
	TitleValue string
	DeleteHref string
}

// DeleteView drives DeleteConfirm.
type DeleteView struct {
	Title   string
	Action  string
	Cancel  string
	Message string
	Error   string
}
