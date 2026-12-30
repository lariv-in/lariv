package fragments

import (
	"context"
	"strconv"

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
	// Modal requests modal rendering; renderPage only enables it for GET partial requests.
	Modal bool
}

// WithPage stores page in ctx for fragment rendering.
func WithPage(ctx context.Context, page Page) context.Context {
	return context.WithValue(ctx, pageKey{}, page)
}

// PageFrom retrieves the Page stored in ctx, or the zero value if absent.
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

// SidebarSection is a titled group of links in the sidebar.
type SidebarSection struct {
	Title string
	Items []SidebarItem
}

// SidebarItem is one navigation link in a SidebarSection.
type SidebarItem struct {
	Title  string
	Href   string
	Active bool
}

// TagBadge is one document tag pill rendered in tables and detail views.
type TagBadge struct {
	Name  string
	Color string
}

// DocumentRow is one row in the document list.
type DocumentRow struct {
	IDText         string
	DocumentNumber string
	Name           string
	RevisionNumber string
	IssuedDate     string
	Tags           []TagBadge
	Owner          string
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
	NameHref           string
	RevisionNumberHref string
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
	TemplateID          string
	TemplateDisplay     string
	TemplateHref        string
	TemplateCreateHref  string
	DocumentNumber      string
	Name                string
	RevisionNumber      string
	IssuedDate          string
	Content             string
	LuaScript           string
	LuaTooltip          string
	TagsJSON            string
	TagsHref            string
	TagsCreateHref      string
	SavedTemplateID     string
	SavedDocumentNumber string
	SavedName           string
	SavedRevisionNumber string
	SavedIssuedDate     string
	SavedContent        string
	SavedLuaScript      string
	SavedTags           string
	DeleteHref          string
	DuplicateAction     string
	ExportHTMLHref           string
	ExportStandaloneHTMLHref string
	ExportHTMLFilename       string
	PrintHTMLHref            string
	// ReadOnly hides mutation actions and disables autosave when the actor lacks write access.
	ReadOnly      bool
	OwnerName     string
	RoleName      string
	AccessSummary string
	// Extra renders additional components registered via RegisterDetailAddon.
	Extra templ.Component
}

// RevisionRow is one row in the document revision history list.
type RevisionRow struct {
	IDText         string
	CreatedAt      string
	Author         string
	Source         string
	DocumentNumber string
	Name           string
	RevisionNumber string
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
	Name           string
	RevisionNumber string
	IssuedDate     string
	Content        string
	LuaScript      string
	LuaTooltip     string
}

// FormView drives DocumentForm.
type FormView struct {
	Title                string
	Action               string
	Cancel               string
	Submit               string
	Error                string
	TemplateID           string
	TemplateDisplay      string
	TemplateHref         string
	TemplateCreateHref   string
	TemplateDefaultsHref string
	DocumentNumber       string
	Name                 string
	RevisionNumber       string
	IssuedDate           string
	Content              string
	LuaScript            string
	LuaTooltip           string
	TagsJSON             string
	TagsHref             string
	TagsCreateHref       string
	DeleteHref           string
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
	Action                    string
	Error                     string
	Saved                     bool
	DefaultTemplateID         string
	DefaultTemplateDisplay    string
	DefaultTemplateHref       string
	DefaultTemplateCreateHref string
	DocumentAccessHref        string
	TemplateAccessHref        string
}

// TagRow is one document tag row in the tag catalog or picker table.
type TagRow struct {
	IDText     string
	Name       string
	Color      string
	Href       string
	EditHref   string
	DeleteHref string
}

// TagTableView drives TagTable.
type TagTableView struct {
	Action         string
	CreateHref     string
	Query          string
	Schema         string
	Sort           string
	ColumnsEncoded string
	Columns        []webcomponents.ColumnOption
	Enabled        map[string]bool
	Rows           []TagRow
	NameHref       string
	ColorHref      string
	Error          string
	Page           int
	Pages          int
	PageSize       int
	PrevHref       string
	NextHref       string
}

// TagFormView drives TagForm.
type TagFormView struct {
	Title      string
	Action     string
	Cancel     string
	Submit     string
	Error      string
	Name       string
	Color      string
	DeleteHref string
}

// TagDetailView drives TagDetail.
type TagDetailView struct {
	Name      string
	Color     string
	EditHref  string
	Documents ListView
}

// TagSelectView drives TagSelect.
type TagSelectView struct {
	Action     string
	CreateHref string
	For        string
	Query    string
	Schema   string
	Sort     string
	Error    string
	Rows     []TagRow
	Page     int
	Pages    int
	PageSize int
	PrevHref string
	NextHref string
}

// TemplateRow is one document template row in the template catalog or picker table.
type TemplateRow struct {
	IDText               string
	Name                 string
	DocumentNumberFormat string
	Tags                 []TagBadge
	Owner                string
	Href                 string
	EditHref             string
	DuplicateAction      string
	DeleteHref           string
}

// TemplateTableView drives TemplateTable.
type TemplateTableView struct {
	Action                   string
	CreateHref               string
	Query                    string
	Schema                   string
	Sort                     string
	ColumnsEncoded           string
	Columns                  []webcomponents.ColumnOption
	Enabled                  map[string]bool
	Rows                     []TemplateRow
	NameHref                 string
	DocumentNumberFormatHref string
	Error                    string
	Page                     int
	Pages                    int
	PageSize                 int
	PrevHref                 string
	NextHref                 string
}

// TemplateFormView drives TemplateForm.
type TemplateFormView struct {
	Title                string
	Action               string
	Cancel               string
	Submit               string
	Error                string
	Name                 string
	DocumentNumberFormat string
	HTMLTemplate         string
	DefaultContent       string
	DefaultLuaScript     string
	LuaTooltip           string
	TagsJSON             string
	TagsHref             string
	TagsCreateHref       string
	DeleteHref           string
}

// TemplateDetailView drives TemplateDetail.
type TemplateDetailView struct {
	IDText               string
	Name                 string
	DocumentNumberFormat string
	HTMLTemplate         string
	DefaultContent       string
	DefaultLuaScript     string
	Tags                 []TagBadge
	EditHref             string
	DuplicateAction      string
	DeleteHref           string
	PermissionsHref      string
	OwnerName            string
	RoleName             string
	AccessSummary string
	// Extra renders additional components registered via RegisterTemplateDetailAddon.
	Extra templ.Component
}

// DocumentSelectView drives DocumentSelect.
type DocumentSelectView struct {
	Action     string
	CreateHref string
	For        string
	Multi      bool
	Query      string
	Schema     string
	Sort       string
	Error      string
	Rows       []DocumentRow
	Page       int
	Pages      int
	PageSize   int
	PrevHref   string
	NextHref   string
}

// TemplateSelectView drives TemplateSelect.
type TemplateSelectView struct {
	Action     string
	CreateHref string
	For        string
	Query      string
	Schema     string
	Sort       string
	Error      string
	Rows       []TemplateRow
	Page       int
	Pages      int
	PageSize   int
	PrevHref   string
	NextHref   string
}

// FieldValue is a picker value: the chosen ID, its display text, and the picker URL.
type FieldValue struct {
	ID      int64
	Display string
	Href    string
}

// Value is the form value of the picker. Zero is the empty string.
func (f FieldValue) Value() string {
	if f.ID == 0 {
		return ""
	}
	return strconv.FormatInt(f.ID, 10)
}

// RoleOption is one choice in the permissions role dropdown.
type RoleOption struct {
	Value       string
	Label       string
	Description string
	Selected    bool
}

// PermissionsView drives the document, template, and default permission forms.
type PermissionsView struct {
	Title        string
	Action       string
	Error        string
	Owner        FieldValue
	Role         string
	RoleOptions  []RoleOption
	// ShowOwner displays the owner and role controls (per-item permissions forms).
	ShowOwner bool
	// ShowAll displays the apply-to-all checkbox (default access forms).
	ShowAll bool
	OwnerView    bool
	OwnerChange  bool
	OwnerOpen    bool
	RoleView     bool
	RoleChange   bool
	RoleOpen     bool
	OtherView    bool
	OtherChange  bool
	OtherOpen    bool
	AnyoneView   bool
	AnyoneChange bool
	AnyoneOpen   bool
	Cancel       string
}
