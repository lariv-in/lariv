package fragments

import (
	"context"

	"github.com/a-h/templ"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type pageKey struct{}

// Page holds the shared layout data for every CRM response.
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

// SidebarItem is one link or dropdown group inside a SidebarSection.
type SidebarItem struct {
	Title    string
	Href     string
	Active   bool
	Open     bool
	Children []SidebarItem
}

// SidebarSection is one <lariv-sidebar-menu> group.
type SidebarSection struct {
	Title string
	Items []SidebarItem
}

// SidebarView holds all sidebar sections.
type SidebarView struct {
	Sections []SidebarSection
}

// SelectOption is one option in a <lariv-input-select>.
type SelectOption struct {
	Value    string
	Label    string
	Selected bool
}

// LeadRow is one row in the leads listing table.
type LeadRow struct {
	ID      int64
	Name    string
	Company string
	Email   string
	Source     string
	Status     string
	Href       string
	EditHref   string
	DeleteHref string
}

// LeadTableView holds data for the leads table (status lists & tag detail).
type LeadTableView struct {
	Title       string
	Action      string
	Query       string
	Sort        string
	Schema      string
	Error       string
	Columns     []webcomponents.ColumnOption
	Enabled     map[string]bool
	CreateHref  string
	NameHref    string
	CompanyHref string
	EmailHref   string
	SourceHref  string
	Rows        []LeadRow
	Page        int
	Pages       int
	PageSize    int
	PrevHref    string
	NextHref    string
}

// LeadTagChipView is a tag badge on a lead detail page.
type LeadTagChipView struct {
	ID    int64
	Name  string
	Color string
	Href  string
}

// LeadUpdateItemView is one update entry on a lead detail page.
type LeadUpdateItemView struct {
	ID          int64
	Datetime    string
	Author      string
	Description string
	DetailHref  string
	EditHref    string
	DeleteHref  string
}

// LeadTimelineItemView is one lifecycle event on a lead detail page.
type LeadTimelineItemView struct {
	CreatedAt string
	Content   string
}

// LeadDetailView holds data for active, converted, and failed lead detail pages.
type LeadDetailView struct {
	LeadID               int64
	ConvertedID          int64
	FailedID             int64
	Status               string
	DisplayName          string
	TransactingPartyHref string
	Email                string
	Source               string
	Salesperson          string
	OrderExpectedDate    string
	Notes                string
	ConvertedAt          string
	FailedAt             string
	FailedReason         string
	Tags                 []LeadTagChipView
	TagsJSON             string
	TagsSelectedHref     string
	Updates              []LeadUpdateItemView
	Timelines            []LeadTimelineItemView
	QuickUpdateAction    string
	DefaultDatetime      string
	ConvertHref          string
	FailHref             string
	EditHref             string
	DeleteHref           string
	ReactivateAction     string
}

// LeadFormView holds data for creating or editing a lead.
type LeadFormView struct {
	Title                   string
	Action                  string
	Submit                  string
	Cancel                  string
	DeleteHref              string
	Error                   string
	TransactingPartyID      string
	TransactingPartyDisplay string
	TransactingPartyHref    string
	Source                  string
	SourceChoices           []SelectOption
	TagsJSON                string
	TagsHref                string
	TagsCreateHref          string
	TagsSelectedHref        string
	SalespersonID           string
	SalespersonDisplay      string
	SalespersonHref         string
	OrderExpectedDate       string
	Notes                   string
	Reason                  string
	ShowReason              bool
}

// ConvertLeadView holds data for the convert lead confirmation form.
type ConvertLeadView struct {
	Title  string
	Action string
	Cancel string
	Error  string
}

// FailLeadView holds data for the mark lead failed form.
type FailLeadView struct {
	Title  string
	Action string
	Cancel string
	Reason string
	Error  string
}

// DeleteView holds data for delete confirmation forms.
type DeleteView struct {
	Title   string
	Action  string
	Cancel  string
	Message string
	Error   string
}

// LeadTagRow is one row in the lead tags list or picker table.
type LeadTagRow struct {
	ID     int64
	IDText string
	Name       string
	Color      string
	Href       string
	EditHref   string
	DeleteHref string
}

// LeadTagListView holds data for the lead tags list page.
type LeadTagListView struct {
	Title      string
	Action     string
	Query      string
	Sort       string
	Schema     string
	Error      string
	Columns    []webcomponents.ColumnOption
	Enabled    map[string]bool
	CreateHref string
	NameHref   string
	Rows       []LeadTagRow
	Page       int
	Pages      int
	PageSize   int
	PrevHref   string
	NextHref   string
}

// LeadTagPickerView holds data for the lead tags picker table.
type LeadTagPickerView struct {
	Title      string
	Action     string
	ForID      string
	Multi      bool
	Query      string
	Schema     string
	Error      string
	Columns    []webcomponents.ColumnOption
	Enabled    map[string]bool
	CreateHref string
	Rows       []LeadTagRow
	Page       int
	Pages      int
	PageSize   int
	PrevHref   string
	NextHref   string
}

// LeadTagDetailView holds data for a lead tag detail page.
type LeadTagDetailView struct {
	ID         int64
	Name       string
	Color      string
	EditHref   string
	DeleteHref string
	Leads      LeadTableView
}

// LeadTagFormView holds data for creating or editing a lead tag.
type LeadTagFormView struct {
	Title      string
	Action     string
	Submit     string
	Cancel     string
	DeleteHref string
	Name       string
	Color      string
	Error      string
}

// LeadUpdateDetailView holds data for a lead update detail page.
type LeadUpdateDetailView struct {
	ID          int64
	LeadID      int64
	LeadName    string
	LeadHref    string
	CreatedBy   string
	Datetime    string
	Description string
	EditHref    string
	DeleteHref  string
}

// LeadUpdateFormView holds data for editing a lead update.
type LeadUpdateFormView struct {
	Title            string
	Action           string
	Submit           string
	Cancel           string
	DeleteHref       string
	CreatedByID      string
	CreatedByDisplay string
	CreatedByHref    string
	Datetime         string
	Description      string
	Error            string
}
