package fragments

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func logKindColor(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "create":
		return "#16a34a"
	case "update":
		return "#2563eb"
	case "delete":
		return "#dc2626"
	default:
		return ""
	}
}

func logKindBadgeStyle(kind string) string {
	hex := logKindColor(kind)
	if hex == "" {
		return "display: inline-flex; align-items: center; gap: 0.375rem; width: fit-content; padding: 0.125rem 0.5rem; font-size: 0.8125rem; font-weight: 600;"
	}
	return fmt.Sprintf(
		"display: inline-flex; align-items: center; gap: 0.375rem; width: fit-content; padding: 0.125rem 0.5rem; font-size: 0.8125rem; font-weight: 600; background-color: color-mix(in srgb, %s 18%%, transparent);",
		hex,
	)
}

func logKindDotStyle(kind string) string {
	hex := logKindColor(kind)
	if hex == "" {
		return ""
	}
	return fmt.Sprintf("width: 0.5rem; height: 0.5rem; border-radius: 9999px; flex: none; background-color: %s;", hex)
}

func colEnabled(enabled map[string]bool, key string) bool {
	return enabled == nil || enabled[key]
}

// Crumb is one breadcrumb item.
type Crumb struct {
	Label string
	Href  string
}

// Page carries document/fragment rendering state across request context.
type Page struct {
	Title   string
	Crumbs  []Crumb
	Sidebar templ.Component
	Main    templ.Component
}

type pageKey struct{}

// WithPage attaches p to ctx.
func WithPage(ctx context.Context, p Page) context.Context {
	return context.WithValue(ctx, pageKey{}, &p)
}

// PageFrom returns the Page stored by WithPage, or a zero Page.
func PageFrom(ctx context.Context) Page {
	p, _ := ctx.Value(pageKey{}).(*Page)
	if p == nil {
		return Page{}
	}
	return *p
}

// MenuEntry is one link in the sidebar menu.
type MenuEntry struct {
	Href   string
	Title  string
	Active bool
}

// SidebarSection is one menu block in the sidebar.
type SidebarSection struct {
	Title string
	Items []MenuEntry
}

// SidebarView drives the Logs sidebar, stacking the current item's menu above parent menus.
type SidebarView struct {
	Sections []SidebarSection
}

// SortHeader holds the label, current direction ("asc", "desc", or ""), and toggle URL
// for one sortable column header.
type SortHeader struct {
	Label string
	Dir   string
	Href  string
}

// LogRow is one rendered audit log entry.
type LogRow struct {
	Href       string
	CreatedAt  string
	SchemaName string
	TableName  string
	RowID      string
	LogKind    string
	User       string
}

// DetailView holds all metadata, diff sides, and raw JSON payload for one audit log entry.
type DetailView struct {
	ID           string
	Title        string
	CreatedAt    string
	CreatedAtUTC string
	SchemaName   string
	TableName    string
	RowID        string
	LogKind      string
	User         string
	UserHref     string
	CompanyID    string
	LeftJSON     string
	RightJSON    string
	RawJSON      string
}

// ListView drives the audit log listing table.
type ListView struct {
	Query        string
	Error        string
	Schema       string
	FilterAction string
	Sort         string
	Columns      []webcomponents.ColumnOption
	Enabled      map[string]bool
	Rows         []LogRow
	Page         int
	Pages        int
	PageSize     int
	PrevHref     string
	NextHref     string
	SortWhen     SortHeader
	SortSchema   SortHeader
	SortTable    SortHeader
	SortKind     SortHeader
}

func itoa(n int) string {
	return strconv.Itoa(n)
}
