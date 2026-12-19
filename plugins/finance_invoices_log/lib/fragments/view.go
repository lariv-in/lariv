package fragments

import (
	"context"
	"fmt"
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

type pageContextKey struct{}

// Page holds the top-level shell data rendered by Shell, Nav, and Body.
type Page struct {
	Title   string
	Crumbs  []Crumb
	Sidebar templ.Component
	Main    templ.Component
}

// WithPage returns a derived context carrying page for fragment rendering.
func WithPage(ctx context.Context, page Page) context.Context {
	return context.WithValue(ctx, pageContextKey{}, page)
}

// PageFrom returns the Page attached to ctx via WithPage, or a zero Page.
func PageFrom(ctx context.Context) Page {
	page, _ := ctx.Value(pageContextKey{}).(Page)
	return page
}

// Crumb represents one entry in the page breadcrumb trail.
type Crumb struct {
	Label string
	Href  string
}

// SortHeader describes a sortable column header link in the audit-log table.
type SortHeader struct {
	Label string
	Dir   string
	Href  string
}

// LogRow holds the formatted display values for a single audit-log table row.
type LogRow struct {
	ID    string
	Href  string
	Time  string
	Table string
	Kind  string
	User  string
}

// LogListView holds the state and data rendered by LogListPage.
type LogListView struct {
	Title        string
	StorageKey   string
	FilterAction string
	Query        string
	Schema       string
	Sort         string
	Error        string
	Columns      []webcomponents.ColumnOption
	Enabled      map[string]bool
	Rows         []LogRow
	Page         int
	PageSize     int
	Pages        int
	PrevHref     string
	NextHref     string
	SortWhen     SortHeader
	SortTable    SortHeader
	SortKind     SortHeader
}
