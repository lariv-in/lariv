package fragments

import (
	"context"

	"github.com/a-h/templ"
)

type pageKey struct{}

// Page holds the shared layout data for every job tracker response.
type Page struct {
	Title   string
	Crumbs  []Crumb
	Sidebar templ.Component
	Main    templ.Component
	Modal   bool
}

// WithPage stores page in ctx.
func WithPage(ctx context.Context, page Page) context.Context {
	return context.WithValue(ctx, pageKey{}, page)
}

// PageFrom reads Page from ctx.
func PageFrom(ctx context.Context) Page {
	page, _ := ctx.Value(pageKey{}).(Page)
	return page
}

// Crumb is one breadcrumb item.
type Crumb struct {
	Label string
	Href  string
}

// SidebarItem is one link inside a SidebarSection.
type SidebarItem struct {
	Title  string
	Href   string
	Active bool
}

// SidebarSection is one sidebar menu group.
type SidebarSection struct {
	Title string
	Items []SidebarItem
}

// SidebarView holds all sidebar sections.
type SidebarView struct {
	Sections []SidebarSection
}

// SelectOption is one option in a select input.
type SelectOption struct {
	Value    string
	Label    string
	Selected bool
}

// JobRow is one row in the jobs list.
type JobRow struct {
	Name      string
	Customer  string
	CreatedAt string
	Href      string
}

// JobTableView holds the jobs list.
type JobTableView struct {
	Action     string
	Query      string
	CreateHref string
	Rows       []JobRow
}

// JobFormView holds the create and edit form.
type JobFormView struct {
	Title                   string
	Action                  string
	Submit                  string
	Cancel                  string
	DeleteHref              string
	Error                   string
	Name                    string
	TransactingPartyID      string
	TransactingPartyDisplay string
	TransactingPartyHref    string
	Remarks                 string
}

// DocRow is one linked finance document.
type DocRow struct {
	Number       string
	When         string
	Href         string
	UnlinkAction string
	Kind         string
	DocumentID   string
}

// DocSection is one document kind on the job page.
type DocSection struct {
	Title string
	Rows  []DocRow
}

// JobDetailView holds the job overview.
type JobDetailView struct {
	Name                 string
	Customer             string
	TransactingPartyHref string
	CreatedBy            string
	CreatedAt            string
	Remarks              string
	EditHref             string
	DeleteHref           string
	LogsHref             string
	LinkAction           string
	LinkError            string
	LinkKind             string
	LinkDocumentID       string
	KindOptions          []SelectOption
	Sections             []DocSection
}

// NoteRow is one user-written job log.
type NoteRow struct {
	When        string
	Author      string
	Description string
	EditHref    string
	DeleteHref  string
}

// AuditRow is one logging.logs entry.
type AuditRow struct {
	Time    string
	Table   string
	Kind    string
	Summary string
	Href    string
}

// LogFormView holds the add and edit log form.
type LogFormView struct {
	Title       string
	Action      string
	Submit      string
	Cancel      string
	DeleteHref  string
	Error       string
	Description string
	When        string
	Author      string
}

// LogsView holds notes, the add form, and the audit list.
type LogsView struct {
	Add    LogFormView
	Notes  []NoteRow
	Audits []AuditRow
}

// DeleteView holds a delete confirmation.
type DeleteView struct {
	Title   string
	Action  string
	Cancel  string
	Message string
	Error   string
}
