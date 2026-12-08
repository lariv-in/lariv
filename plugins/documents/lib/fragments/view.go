package fragments

import (
	"context"

	"github.com/a-h/templ"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func colEnabled(enabled map[string]bool, key string) bool {
	return enabled == nil || enabled[key]
}

func savedValueAttrs(hasError bool, saved string) templ.Attributes {
	if !hasError {
		return nil
	}
	return templ.Attributes{"data-saved-value": saved}
}

func autosaveActionAttrs(action string) templ.Attributes {
	if action == "" {
		return nil
	}
	return templ.Attributes{"autosave-action": action}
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

// DocumentRow is one row in the document list.
type DocumentRow struct {
	IDText         string
	DocumentNumber string
	IssuedDate     string
	Created        string
	Updated        string
	Href           string
	DeleteHref     string
}

// ListView drives ListPage.
type ListView struct {
	Action             string
	CreateHref         string
	Query              string
	Schema             string
	Sort               string
	IDHref             string
	DocumentNumberHref string
	IssuedDateHref     string
	CreatedHref        string
	UpdatedHref        string
	Error              string
	Columns            []webcomponents.ColumnOption
	Enabled            map[string]bool
	Rows               []DocumentRow
	Page               int
	Pages              int
	PageSize           int
	PrevHref           string
	NextHref           string
}

// DetailView drives DetailPage.
type DetailView struct {
	Title               string
	Action              string
	AutosaveAction      string
	PreviewAction       string
	ExpectedUpdatedAt   string
	Error               string
	DocumentNumber      string
	IssuedDate          string
	Content             string
	SavedDocumentNumber string
	SavedIssuedDate     string
	SavedContent        string
	DeleteHref          string
	ExportHTMLHref      string
	ExportHTMLFilename  string
	PrintHTMLHref       string
}

// RevisionRow is one row in the document revision history list.
type RevisionRow struct {
	IDText         string
	CreatedAt      string
	Author         string
	Source         string
	DocumentNumber string
	IssuedDate     string
	Href           string
	RestoreHref    string
}

// HistoryView drives HistoryPage.
type HistoryView struct {
	Title       string
	PruneAction string
	Pruned      bool
	Rows        []RevisionRow
	Page        int
	Pages       int
	PageSize    int
	PrevHref    string
	NextHref    string
}

// HistoryDetailView drives HistoryDetailPage.
type HistoryDetailView struct {
	Title          string
	RestoreAction  string
	CreatedAt      string
	Author         string
	Source         string
	DocumentNumber string
	IssuedDate     string
	Content        string
}

// FormView drives DocumentForm.
type FormView struct {
	Title          string
	Action         string
	Cancel         string
	Submit         string
	Error          string
	DocumentNumber string
	IssuedDate     string
	Content        string
	DeleteHref     string
}

// DeleteView drives DeleteConfirm.
type DeleteView struct {
	Title   string
	Action  string
	Cancel  string
	Error   string
	Message string
}

// PreferencesView drives PreferencesForm.
type PreferencesView struct {
	Action               string
	Error                string
	Saved                bool
	DocumentNumberFormat string
	HTMLTemplate         string
}
