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

type SortHeader struct {
	Label string
	Href  string
	Dir   string
}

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

type Field struct {
	Label string
	Value string
	Href  string
}

type DetailView struct {
	Title  string
	Edit   string
	Delete string
	PDF    string
	Fields []Field
	Lines  TableView
}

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

type DeleteView struct {
	Title   string
	Action  string
	Message string
	Error   string
	Cancel  string
}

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
