package fragments

import (
	"context"
	"strconv"

	"github.com/a-h/templ"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type pageContextKey struct{}

// Page holds the layout data passed to Shell, Nav, and Body fragments.
type Page struct {
	Title   string
	Crumbs  []Crumb
	Sidebar templ.Component
	Main    templ.Component
	Modal   bool // When true on GET partial renders, Body wraps Main in <lariv-modal>.
}

// WithPage stores page on ctx for fragment rendering.
func WithPage(ctx context.Context, page Page) context.Context {
	return context.WithValue(ctx, pageContextKey{}, page)
}

// PageFrom retrieves the Page stored on ctx, or returns a zero Page if absent.
func PageFrom(ctx context.Context) Page {
	page, _ := ctx.Value(pageContextKey{}).(Page)
	return page
}

// Crumb represents a single breadcrumb segment.
type Crumb struct {
	Label string
	Href  string
}

// SidebarItem represents a link or collapsible dropdown group inside a sidebar menu.
type SidebarItem struct {
	Title    string
	Href     string
	Active   bool
	Open     bool
	Children []SidebarItem
}

// SidebarSection represents a titled group of SidebarItem entries.
type SidebarSection struct {
	Title string
	Items []SidebarItem
}

// SidebarView configures the Sidebar component.
type SidebarView struct {
	Sections []SidebarSection
}

// Column identifies a display column header in ListView and PickerView tables.
type Column struct {
	Key   string
	Label string
}

// TableRow represents one row in a list or picker table.
type TableRow struct {
	IDText       string
	Href         string
	DrillHref    string // Optional link to drill into group accounts inside a picker.
	EditHref     string
	DeleteHref   string
	Cells        []string
	CellDecimals map[int]DecimalField
	Title        string
}

// ListView configures the ListPage table component with Lucene search, column
// visibility controls, optional secondary create button, and pagination.
type ListView struct {
	Title                string
	StorageKey           string
	Action               string
	Query                string
	Schema               string
	Sort                 string
	CreateHref           string
	CreateLabel          string
	SecondaryCreateHref    string
	SecondaryCreateLabel   string
	SecondaryCreateVariant string
	Error                string
	Columns              []webcomponents.ColumnOption
	Enabled              map[string]bool
	ColHeaders           []Column
	Rows                 []TableRow
	Page                 int
	PageSize             int
	Pages                int
	PrevHref             string
	NextHref             string
	EmptyText            string
}

// PickerView configures the PickerPage modal table component used by foreign-key pickers.
type PickerView struct {
	Title      string
	StorageKey string
	Action     string
	ForID      string // Target input identifier passed back when a row is chosen.
	ExcludeID  string // Account subtree root ID excluded to prevent cycles.
	OnlyGroup  bool
	OnlyLeaf   bool
	Multi      bool
	Query      string
	Schema     string
	Sort       string
	CreateHref string
	Error      string
	Columns    []webcomponents.ColumnOption
	Enabled    map[string]bool
	ColHeaders []Column
	Rows       []TableRow
	Page       int
	PageSize   int
	Pages      int
	PrevHref   string
	NextHref   string
	EmptyText  string
}

// DecimalField configures a <lariv-field-decimal> value rendered via Intl.NumberFormat.
type DecimalField struct {
	Value     string
	Currency  string
	MinorUnit int
}

// DetailField represents a single label/value (or link or decimal) field on DetailPage and DeleteConfirmForm.
type DetailField struct {
	Label   string
	Value   string
	Href    string
	Decimal *DecimalField
}

// DetailAction represents an action button in the DetailPage header.
type DetailAction struct {
	Label   string
	Href    string
	Modal   bool
	Variant string
}

// DetailView configures the DetailPage component.
type DetailView struct {
	Title   string
	Fields  []DetailField
	Actions []DetailAction
	Extra   templ.Component
}

// VariableRow describes one variable entry displayed in TemplateDetailExtras.
type VariableRow struct {
	Name string
	Type string
	Unit string
}

// TemplateLineRow describes one account formula line displayed in TemplateDetailExtras.
type TemplateLineRow struct {
	Account string
	Href    string
	Formula string
}

// AccountFormView configures the AccountForm create/edit component.
type AccountFormView struct {
	Title         string
	Action        string
	Submit        string
	Cancel        string
	DeleteHref    string
	Error         string
	Name          string
	Code          string
	IsGroup       bool
	BalanceType   string
	ParentID      string
	ParentDisplay string
	ParentPicker  string
}

// CurrencyFormView configures the CurrencyForm create/edit component.
type CurrencyFormView struct {
	Title      string
	Action     string
	Submit     string
	Cancel     string
	DeleteHref string
	Error      string
	Code       string
	Name       string
	Symbol     string
	MinorUnit  string
}

// JournalFormView configures the JournalForm create/edit component.
type JournalFormView struct {
	Title           string
	Action          string
	Submit          string
	Cancel          string
	DeleteHref      string
	Error           string
	Name            string
	IsActive        bool
	IsMutable       bool
	CurrencyID      string
	CurrencyDisplay string
	CurrencyPicker  string
}

// JournalEntryFormView configures the JournalEntryForm component for creating manual entries.
type JournalEntryFormView struct {
	Title         string
	Action        string
	Submit        string
	Cancel        string
	DeleteHref    string
	Error         string
	Datetime      string
	LinesJSON     string
	AccountPicker string
	AddonsHTML    string
}

// JournalEntryEditFormView configures the JournalEntryEditForm component for editing entry lines.
type JournalEntryEditFormView struct {
	Title      string
	Subtitle   string
	Action     string
	Cancel     string
	DeleteHref string
	Error      string
	LinesJSON  string
}

// CustomDocFormView configures the CustomDocForm create/edit component for manual transactions.
type CustomDocFormView struct {
	Title          string
	Action         string
	Submit         string
	Cancel         string
	DeleteHref     string
	Error          string
	DocTitle       string
	Content        string
	Datetime       string
	JournalID      string
	JournalDisplay string
	JournalPicker  string
	VNodeID        string
	VNodeDisplay   string
	VNodePicker    string
	LinesJSON      string
	AccountPicker  string
	AddonsHTML     string // Pre-rendered raw HTML contributed by custom_doc_form_addons.
}

// TemplateFormView configures the TemplateForm create/edit component.
type TemplateFormView struct {
	Title         string
	Action        string
	Submit        string
	Cancel        string
	DeleteHref    string
	Error         string
	Name          string
	Remarks       string
	VariablesJSON string
	VNodeID       string
	VNodeDisplay  string
	VNodePicker   string
	LinesJSON     string
	AccountPicker string
	AddonsHTML    string // Pre-rendered raw HTML contributed by template_form_addons.
}

// TemplatePickView configures the TemplatePickForm component for selecting a template.
type TemplatePickView struct {
	Title          string
	Action         string
	TemplatePicker string
	Cancel         string
}

// TemplateVarInput describes one template variable input field on CustomDocFromTemplateForm.
type TemplateVarInput struct {
	Name         string
	Type         string
	AcceptedUnit string
	Value        string
	Unit         string
	UnitOptions  []string
}

// CustomDocFromTemplateFormView configures the form that instantiates a transaction from a template.
type CustomDocFromTemplateFormView struct {
	Title          string
	Action         string
	Submit         string
	Cancel         string
	Error          string
	TemplateName   string
	DocTitle       string
	Content        string
	Datetime       string
	JournalID      string
	JournalDisplay string
	JournalPicker  string
	VNodeID        string
	VNodeDisplay   string
	VNodePicker    string
	Vars           []TemplateVarInput
	AddonsHTML     string
}

// DeleteConfirmView renders a confirmation form. Submit and Variant default to
// the destructive "Delete"/"error" button; set them for other confirmations.
type DeleteConfirmView struct {
	Title   string
	Message string
	Action  string
	Cancel  string
	Error   string
	Submit  string
	Variant string
	Fields  []DetailField
}

func confirmLabel(v DeleteConfirmView) string {
	if v.Submit != "" {
		return v.Submit
	}
	return "Delete"
}

func confirmVariant(v DeleteConfirmView) string {
	if v.Variant != "" {
		return v.Variant
	}
	return "error"
}

// PreferencesAddonSection holds raw HTML for one extension section on PreferencesForm.
type PreferencesAddonSection struct {
	ID    string
	Title string
	HTML  string
}

// PreferencesView configures the Accounting Preferences form component.
type PreferencesView struct {
	Title           string
	Action          string
	Error           string
	Saved           bool
	CurrencyID      string
	CurrencyDisplay string
	CurrencyPicker  string
	Addons          []PreferencesAddonSection
}

func itoa(v int) string {
	return strconv.Itoa(v)
}

func colEnabled(enabled map[string]bool, key string) bool {
	if len(enabled) == 0 {
		return true
	}
	return enabled[key]
}

func secondaryCreateVariant(v ListView) string {
	if v.SecondaryCreateVariant != "" {
		return v.SecondaryCreateVariant
	}
	return "neutral"
}
