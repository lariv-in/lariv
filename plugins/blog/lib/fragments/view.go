package fragments

import (
	"context"

	"github.com/a-h/templ"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const (
	FragDocument = "lariv.blog.document"
	FragNav      = "lariv.blog.nav"
	FragBody     = "lariv.blog.body"
)

type pageKey struct{}

// Crumb is one breadcrumb item.
type Crumb struct {
	Label string
	Href  string
}

// MenuItem is one sidebar navigation link.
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

// Page carries document/nav/body state for rendering blog pages.
type Page struct {
	Title  string
	Modal  bool
	Menus  []MenuSection
	Crumbs []Crumb
	Main   templ.Component
}

// WithPage stores page on ctx.
func WithPage(ctx context.Context, page Page) context.Context {
	return context.WithValue(ctx, pageKey{}, page)
}

// PageFrom reads Page from ctx.
func PageFrom(ctx context.Context) Page {
	p, _ := ctx.Value(pageKey{}).(Page)
	return p
}

// PostRow is one row in the blog posts table.
type PostRow struct {
	ID          string
	Title       string
	Slug        string
	Author      string
	Tags        string
	Description string
	CreatedAt   string
	UpdatedAt   string
	Href        string
	EditHref    string
	DeleteHref  string
}

// PostListView drives PostListPage.
type PostListView struct {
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
	Rows       []PostRow
	CreateHref string
	TitleHref  string
	SlugHref   string
	DateHref   string
	PrevHref   string
	NextHref   string
}

// TagOption serializes one selected tag for <lariv-input-many-to-many>.
type TagOption struct {
	Value   string `json:"value"`
	Display string `json:"display"`
}

// TagLink links a tag badge on a post detail page.
type TagLink struct {
	Name string
	Href string
}

// PostFormView drives PostForm.
type PostFormView struct {
	Action         string
	Title          string
	Submit         string
	Error          string
	PostTitle      string
	Slug           string
	Description    string
	AuthorID       string
	AuthorDisplay  string
	AuthorHref     string
	TagsJSON       string
	TagsHref       string
	TagsCreateHref string
	Content        string
	DeleteHref     string
}

// PostDetailView drives PostDetailPage.
type PostDetailView struct {
	Title       string
	Slug        string
	Description string
	AuthorName  string
	AuthorHref  string
	Tags        []TagLink
	ContentRaw  string
	ContentHTML string
	CreatedAt   string
	UpdatedAt   string
	EditHref    string
	DeleteHref  string
	PublicHref  string
}

// TagRow is one row in the blog tags table or picker.
type TagRow struct {
	ID         string
	Name       string
	CreatedAt  string
	UpdatedAt  string
	Href       string
	EditHref   string
	DeleteHref string
}

// TagListView drives TagListPage and TagPickerPage.
type TagListView struct {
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
	Rows       []TagRow
	CreateHref string
	NameHref   string
	DateHref   string
	PrevHref   string
	NextHref   string
	ForID      string
	Multi      bool
}

// TagFormView drives TagForm.
type TagFormView struct {
	Action     string
	Title      string
	Name       string
	Submit     string
	Error      string
	DeleteHref string
}

// TagDetailView drives TagDetailPage.
type TagDetailView struct {
	Name       string
	CreatedAt  string
	UpdatedAt  string
	EditHref   string
	DeleteHref string
}

// ConfirmView drives ConfirmDelete.
type ConfirmView struct {
	Action  string
	Title   string
	Message string
	Error   string
	Submit  string
}

func colEnabled(enabled map[string]bool, key string) bool {
	if len(enabled) == 0 {
		return true
	}
	return enabled[key]
}
