package fragments

import (
	"context"
	"strconv"

	"github.com/a-h/templ"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type pageContextKey struct{}

type Page struct {
	Title   string
	Crumbs  []Crumb
	Sidebar templ.Component
	Main    templ.Component
	Modal   bool
}

func WithPage(ctx context.Context, page Page) context.Context {
	return context.WithValue(ctx, pageContextKey{}, page)
}

func PageFrom(ctx context.Context) Page {
	page, _ := ctx.Value(pageContextKey{}).(Page)
	return page
}

type Crumb struct {
	Label string
	Href  string
}

type SidebarItem struct {
	Title    string
	Href     string
	Active   bool
	Open     bool
	Children []SidebarItem
}

type SidebarSection struct {
	Title string
	Items []SidebarItem
}

type SidebarView struct {
	Sections []SidebarSection
}

type Column struct {
	Key   string
	Label string
}

type TableRow struct {
	IDText     string
	Href       string
	DrillHref  string
	EditHref   string
	DeleteHref string
	Cells      []string
	Title      string
}

type ListView struct {
	Title       string
	StorageKey  string
	Action      string
	Query       string
	Schema      string
	Sort        string
	CreateHref           string
	CreateLabel          string
	SecondaryCreateHref  string
	SecondaryCreateLabel string
	Error                string
	Columns     []webcomponents.ColumnOption
	Enabled     map[string]bool
	ColHeaders  []Column
	Rows        []TableRow
	Page        int
	PageSize    int
	Pages       int
	PrevHref    string
	NextHref    string
	EmptyText   string
}

type PickerView struct {
	Title      string
	StorageKey string
	Action     string
	ForID      string
	ExcludeID  string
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

type DetailField struct {
	Label string
	Value string
	Href  string
}

type DetailAction struct {
	Label   string
	Href    string
	Modal   bool
	Variant string
}

type DetailView struct {
	Title   string
	Fields  []DetailField
	Actions []DetailAction
	Extra   templ.Component
}

type VariableRow struct {
	Name string
	Type string
	Unit string
}

type TemplateLineRow struct {
	Account string
	Href    string
	Formula string
}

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

type JournalEntryEditFormView struct {
	Title      string
	Subtitle   string
	Action     string
	Cancel     string
	DeleteHref string
	Error      string
	LinesJSON  string
}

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
	AddonsHTML     string
}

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
	AddonsHTML    string
}

type TemplatePickView struct {
	Title          string
	Action         string
	TemplatePicker string
	Cancel         string
}

type TemplateVarInput struct {
	Name         string
	Type         string
	AcceptedUnit string
	Value        string
	Unit         string
	UnitOptions  []string
}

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

type PreferencesAddonSection struct {
	ID    string
	Title string
	HTML  string
}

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
