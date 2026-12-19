package fragments

import (
	"context"
	"strconv"

	"github.com/a-h/templ"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

type pageContextKey struct{}

// Page holds the chrome and main content passed to inventory HTML fragments.
type Page struct {
	Title   string
	Crumbs  []Crumb
	Sidebar templ.Component
	Main    templ.Component
	// Modal wraps Main in <lariv-modal> when rendered via FragBody.
	Modal bool
}

// WithPage stores page in ctx for retrieval by registered fragment callbacks.
func WithPage(ctx context.Context, page Page) context.Context {
	return context.WithValue(ctx, pageContextKey{}, page)
}

// PageFrom returns the Page previously stored by WithPage, or a zero Page.
func PageFrom(ctx context.Context) Page {
	page, _ := ctx.Value(pageContextKey{}).(Page)
	return page
}

// Crumb represents one breadcrumb entry; an empty Href renders non-link text.
type Crumb struct {
	Label string
	Href  string
}

// SidebarItem represents one sidebar link or collapsible dropdown group.
type SidebarItem struct {
	Title    string
	Href     string
	Active   bool
	Open     bool
	Children []SidebarItem
}

// SidebarSection groups related SidebarItems under a section heading.
type SidebarSection struct {
	Title string
	Items []SidebarItem
}

// SidebarView holds all sections rendered inside the module sidebar.
type SidebarView struct {
	Sections []SidebarSection
}

// StockRow holds one stock record formatted for StockTable.
type StockRow struct {
	IDText     string
	Href       string
	EditHref   string
	DeleteHref string
	Name       string
	QtyType    string
	RawQtyType string
	QtyUnit    string
	OnHand     string
}

// SortHeader describes a sortable movement table column header link.
type SortHeader struct {
	Label string
	Href  string
	Dir   string
}

// MovementRow holds one in, out, or process movement formatted for MovementTable.
type MovementRow struct {
	IDText             string
	Href               string
	EditHref           string
	DeleteHref         string
	Number             string
	Datetime           string
	VehicleOutDatetime string
	TransactingParty   string
	VehicleType        string
	VehicleNumber      string
	References         string
	Driver             string
	DeliveryChallan    string
	CreatedBy          string
}

// LineRow holds one movement line displayed in a stock's detail table.
type LineRow struct {
	Href     string
	Kind     string
	Number   string
	Datetime string
	Qty      string
	Unit     string
	QtyType  string
	Effect   string
}

// TableView carries query state, column configuration, rows, and pagination for
// StockTable, MovementTable, and LineTable.
type TableView struct {
	Title      string
	StorageKey string
	Action     string
	Query       string
	Schema      string
	Sort        string
	SortHeaders map[string]SortHeader
	CreateHref  string
	Error      string
	Columns    []webcomponents.ColumnOption
	Enabled    map[string]bool
	Stocks     []StockRow
	Movements  []MovementRow
	Lines      []LineRow
	Page       int
	PageSize   int
	Pages      int
	PrevHref   string
	NextHref   string
	ForID      string
	Multi      bool
	Picker     bool
}

// Field represents one label/value pair on a detail page, optionally linked.
type Field struct {
	Label string
	Value string
	Href  string
}

// DetailView configures DetailPage for a stock or movement record.
type DetailView struct {
	Title  string
	Edit   string
	Delete string
	PDF    string
	Fields []Field
	Lines  TableView
}

// FormView carries field values, picker URLs, and validation errors for
// StockForm, MovementForm, and PreferencesForm.
type FormView struct {
	Title                   string
	Action                  string
	DeleteHref              string
	Error                   string
	Name                    string
	QtyType                 string
	QtyUnit                 string
	LengthUnits             []string
	WeightUnits             []string
	Number                  string
	Datetime                string
	VehicleOut              string
	TransactingPartyID      string
	TransactingPartyDisplay string
	TransactingPartyHref    string
	VehicleType             string
	VehicleNumber           string
	ReferencesJSON          string
	DriverID                string
	DriverDisplay           string
	DriverHref              string
	ChallanID               string
	ChallanDisplay          string
	ChallanHref             string
	InItems                 string
	InDisplays              string
	InHref                  string
	InCreateHref            string
	InSelectedHref          string
	ProcessItems            string
	ProcessDisplays         string
	ProcessHref             string
	ProcessCreateHref       string
	ProcessSelectedHref     string
	LinesJSON               string
	InputsJSON              string
	OutputsJSON             string
	StockHref               string
	Kind                    string
	NumberFormat            string
	CompanyName             string
	CompanyAddress          string
	CompanyPhone            string
	CompanyEmail            string
	CompanyGSTIN            string
	Terms                   string
	LogoID                  string
	LogoDisplay             string
	LogoHref                string
	SignatureID             string
	SignatureDisplay        string
	SignatureHref           string
	PreviewAction           string
	InTemplate              string
	OutTemplate             string
	DefaultReferencesJSON   string
}

// DeleteView configures the DeleteForm confirmation dialog.
type DeleteView struct {
	Title   string
	Action  string
	Message string
	Error   string
	Cancel  string
}

// PDFView carries compiled Typst markup and collected image assets JSON for
// the lariv-typst viewer component.
type PDFView struct {
	Title    string
	Filename string
	Source   string
	Assets   string
}

func itoa(n int) string { return strconv.Itoa(n) }

func colEnabled(enabled map[string]bool, key string) bool {
	if len(enabled) == 0 {
		return true
	}
	return enabled[key]
}
