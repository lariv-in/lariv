package fragments

import (
	"context"

	"github.com/a-h/templ"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type pageKey struct{}

// Page holds the shared layout data for every tasks response.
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

// SidebarItem is one link inside a sidebar section.
type SidebarItem struct {
	Title  string
	Href   string
	Active bool
}

// SidebarSection is one sidebar menu.
type SidebarSection struct {
	Title string
	Items []SidebarItem
}

// SidebarView holds sidebar sections, current record first.
type SidebarView struct {
	Sections []SidebarSection
}

// SelectOption is one option in a select input.
type SelectOption struct {
	Value    string
	Label    string
	Selected bool
}

// PostAction is a small POST button.
type PostAction struct {
	Label   string
	Action  string
	Variant string
	Color   string
}

// TaskTableRow is one task in a listing, picker, or child table.
type TaskTableRow struct {
	IDText      string
	Title       string
	Status      string
	StatusColor string
	Assignee    string
	Priority    string
	Due         string
	Href        string
	Depth       int
	EditHref    string
	DeleteHref  string
}

// TaskTableView is a searchable task table.
type TaskTableView struct {
	Title              string
	Action             string
	Query              string
	Schema             string
	Error              string
	StorageKey         string
	ColumnsEncoded     string
	Columns            []webcomponents.ColumnOption
	Enabled            map[string]bool
	Rows               []TaskTableRow
	Page               int
	Pages              int
	PageSize           int
	PrevHref           string
	NextHref           string
	TitleHref          string
	StatusHref         string
	AssigneeHref       string
	PriorityHref       string
	DueHref            string
	CreateHref         string
	ShowCreate         bool
	ShowAssigneeFilter bool
	// Picker turns each row into a selectable value for the foreign-key widget ForID.
	Picker             bool
	Multi              bool
	ForID              string
	ExcludeID          string
	AssigneeID         string
	AssigneeDisplay    string
	AssigneePickerHref string
	Empty              string
}

// TaskDetailView is one task.
type TaskDetailView struct {
	Title             string
	Status            string
	StatusColor       string
	Description       string
	Assignee          string
	AssigneeHref      string
	Parent            string
	ParentHref        string
	Priority              string
	Due                   string
	HasAttachments        bool
	AttachmentsTableHref  string
	AttachmentsJSON       string
	CanEdit               bool
	EditHref          string
	DeleteHref        string
	CreateChildHref   string
	StatusActions     []PostAction
	Children          TaskTableView
	CanAddUpdate      bool
	QuickUpdateAction string
	DefaultDatetime   string
	Updates           []TaskUpdateItemView
}

// TaskUpdateItemView is one update entry in the task updates timeline.
type TaskUpdateItemView struct {
	ID          int64
	Datetime    string
	Author      string
	Description string
	DetailHref  string
	EditHref    string
}

// TaskUpdateDetailView holds data for a task update detail page.
type TaskUpdateDetailView struct {
	ID          int64
	TaskID      int64
	TaskTitle   string
	TaskHref    string
	CreatedBy   string
	Datetime    string
	Description string
	CanEdit     bool
	EditHref    string
}

// TaskUpdateFormView holds data for editing a task update.
type TaskUpdateFormView struct {
	Title            string
	Action           string
	Submit           string
	DeleteHref       string
	CanPickAuthor    bool
	CreatedByID      string
	CreatedByDisplay string
	CreatedByHref    string
	Datetime         string
	Description      string
	Error            string
}

// TaskFormView creates or edits a task.
type TaskFormView struct {
	Title           string
	Action          string
	Submit          string
	Cancel          string
	Error           string
	TitleValue      string
	Description     string
	AssigneeID      string
	AssigneeDisplay string
	AssigneeHref    string
	ParentID        string
	ParentDisplay   string
	ParentHref      string
	StatusID        string
	Statuses        []SelectOption
	Priority              string
	Due                   string
	AttachmentsHref       string
	AttachmentsCreateHref string
	AttachmentsTableHref  string
	AttachmentsJSON       string
	DeleteHref            string
}

// StatusRow is one status in the catalog table.
type StatusRow struct {
	Name       string
	Color      string
	Href       string
	EditHref   string
	DeleteHref string
}

// StatusTableView lists statuses.
type StatusTableView struct {
	Action         string
	Query          string
	Schema         string
	Error          string
	ColumnsEncoded string
	Columns        []webcomponents.ColumnOption
	Enabled        map[string]bool
	Rows           []StatusRow
	CreateHref     string
	ShowCreate     bool
	NameHref       string
	ColorHref      string
	Page           int
	Pages          int
	PageSize       int
	PrevHref       string
	NextHref       string
}

// StatusFormView creates or edits a status.
type StatusFormView struct {
	Title      string
	Action     string
	Submit     string
	Cancel     string
	Error      string
	Name       string
	Color      string
	DeleteHref string
}

// StatusDetailView is one status and the tasks that use it.
type StatusDetailView struct {
	Name       string
	Color      string
	CanEdit    bool
	EditHref   string
	DeleteHref string
	Tasks      TaskTableView
}

// PeriodicRow is one periodic template.
type PeriodicRow struct {
	Title      string
	Assignee   string
	Frequency  string
	Due        string
	Href       string
	EditHref   string
	DeleteHref string
}

// PeriodicTableView lists periodic templates.
type PeriodicTableView struct {
	Action         string
	Query          string
	Schema         string
	Error          string
	ColumnsEncoded string
	Columns        []webcomponents.ColumnOption
	Enabled        map[string]bool
	Rows           []PeriodicRow
	CreateHref     string
	ShowCreate     bool
	TitleHref      string
	AssigneeHref   string
	FrequencyHref  string
	DueHref        string
	Page           int
	Pages          int
	PageSize       int
	PrevHref       string
	NextHref       string
}

// PeriodicFormView creates or edits a periodic template.
type PeriodicFormView struct {
	Title           string
	Action          string
	Submit          string
	Cancel          string
	Error           string
	TitleValue      string
	Description     string
	AssigneeID      string
	AssigneeDisplay string
	AssigneeHref    string
	ParentID        string
	ParentDisplay   string
	ParentHref      string
	StatusID        string
	Statuses        []SelectOption
	Priority        string
	Due             string
	Frequency       string
	DeleteHref      string
}

// PeriodicDetailView is one periodic template.
type PeriodicDetailView struct {
	Title        string
	Description  string
	Assignee     string
	AssigneeHref string
	Parent       string
	ParentHref   string
	Status       string
	StatusColor  string
	Priority     string
	Due          string
	Frequency    string
	LastAdded    string
	CanEdit      bool
	EditHref     string
	DeleteHref   string
	Instances    TaskTableView
}

// PeriodicInstanceDetailView is one materialized periodic task instance.
type PeriodicInstanceDetailView struct {
	Title         string
	PeriodicTitle string
	PeriodicHref  string
	Status        string
	StatusColor   string
	Description   string
	Assignee      string
	AssigneeHref  string
	Parent        string
	ParentHref    string
	Priority      string
	Due           string
	CanEdit       bool
	EditHref      string
	StatusActions []PostAction
}

// LogRow is one activity entry.
type LogRow struct {
	When        string
	Description string
	Href        string
	EditHref    string
	DeleteHref  string
}

// LogTableView lists logs for a task.
type LogTableView struct {
	Action          string
	Query           string
	Schema          string
	Error           string
	ColumnsEncoded  string
	Columns         []webcomponents.ColumnOption
	Enabled         map[string]bool
	Rows            []LogRow
	WhenHref        string
	DescriptionHref string
	Add             LogFormView
	ShowAdd         bool
	Page            int
	Pages           int
	PageSize        int
	PrevHref        string
	NextHref        string
}

// LogFormView adds or edits a log.
type LogFormView struct {
	Title       string
	Action      string
	Submit      string
	Cancel      string
	Error       string
	Description string
	When        string
	DeleteHref  string
}

// LogDetailView is one log entry.
type LogDetailView struct {
	When        string
	Description string
	Task        string
	TaskHref    string
	CanEdit     bool
	EditHref    string
	DeleteHref  string
}

// ConfirmView is a delete confirmation.
type ConfirmView struct {
	Title   string
	Action  string
	Message string
	Cancel  string
	Error   string
}
