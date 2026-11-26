package fragments

import (
	"context"
	"strconv"

	"github.com/a-h/templ"
)

// Crumb is one breadcrumb. The last crumb of a trail is the current page and has no link.
// A crumb with an empty Href in any other position renders as an unlinked placeholder.
type Crumb struct {
	Label string
	Href  string
}

// Page is the state a document fragment renders. It travels on the request context.
type Page struct {
	Title   string
	Crumbs  []Crumb
	Sidebar templ.Component
	Main    templ.Component
	// Modal wraps Main in a lariv-modal when the page is fetched into a dialog. Form pages set it,
	// and the handler clears it for document loads and for non-GET responses.
	Modal bool
}

type pageKey struct{}

// WithPage returns a child context carrying p.
func WithPage(ctx context.Context, p Page) context.Context {
	return context.WithValue(ctx, pageKey{}, &p)
}

// PageFrom returns the page stored by WithPage, or the zero Page.
func PageFrom(ctx context.Context) Page {
	p, _ := ctx.Value(pageKey{}).(*Page)
	if p == nil {
		return Page{}
	}
	return *p
}

// MenuEntry is one link in the sidebar's list for the open item. Modal opens the link in a dialog.
type MenuEntry struct {
	Href   string
	Title  string
	Active bool
	Modal  bool
}

// SidebarSection is one menu of the filesystem sidebar: the open item, one of its ancestors, or the
// root. Title names it, Items are its entries, and Extras are addon entries from the bus.
type SidebarSection struct {
	Title  string
	Items  []MenuEntry
	Extras []templ.Component
}

// SidebarView is the filesystem sidebar. Sections run from the open item at the top, through each
// ancestor with the parent first, to the root at the bottom.
type SidebarView struct {
	Sections []SidebarSection
}

// Row is one line of a folder listing.
type Row struct {
	ID          int64
	IDText      string
	Name        string
	Href        string
	Kind        string
	Size        string
	Owner       string
	Modified    string
	IsDirectory bool
}

// ListView is a folder listing. ParentID is 0 for the root.
type ListView struct {
	Query string
	// Error is why the search query was rejected. It shows in the filter form, and the rows are empty.
	Error string
	// Schema is the JSON schema the Lucene search editor uses for completion and linting.
	Schema           string
	FilterAction     string
	CreateHref       string
	BulkDeleteHref   string
	BulkMoveHref     string
	BulkDownloadHref string
	Rows             []Row
	Page             int
	Pages            int
	PrevHref         string
	NextHref         string
	CanCreate        bool
	CanBulk          bool
}

// ActionLink is a labeled link in a detail header.
type ActionLink struct {
	Label string
	Href  string
}

// DetailView is the page for one node.
type DetailView struct {
	ID               int64
	Name             string
	Kind             string
	Size             string
	Owner            string
	OwnerHref        string
	Role             string
	UserPermissions  string
	RolePermissions  string
	OtherPermissions string
	AllPermissions   string
	Created          string
	Modified         string
	IsDirectory      bool
	DownloadHref     string
	Actions          []ActionLink
	EditHref         string
	MoveHref         string
	DeleteHref       string
	PermissionsHref  string
	PdfHref          string
	EditableText     bool
	Content          string
	ContentHref      string
	// Language names the code editor language for Content. It is empty for plain text.
	Language string
	Extras   []templ.Component
	// Contents is the folder listing under a folder's fields. It is nil for a file.
	Contents templ.Component
}

// FieldValue is the current value of a node picker: the chosen ID, its display text, and the
// picker URL that the foreign-key element opens. Choices is the JSON the searchable dropdown
// reads: an array of [value, label] pairs.
type FieldValue struct {
	ID      int64
	Display string
	Href    string
	Choices string
}

// Value is the form value of the picker. Zero, the root, is the empty string.
func (f FieldValue) Value() string {
	if f.ID == 0 {
		return ""
	}
	return strconv.FormatInt(f.ID, 10)
}

// FormView drives the create, upload, edit, move, and delete pages.
type FormView struct {
	Title  string
	Action string
	Submit string
	Error  string
	Name   string
	Cancel string
	// DeleteHref opens the delete confirmation from inside the edit form. It is empty when the
	// viewer may not delete the node.
	DeleteHref   string
	ShowName     bool
	ShowParent   bool
	Parent       FieldValue
	ShowFile     bool
	FileName     string
	FileLabel    string
	FileRequired bool
	MultiFile    bool
	FileAccept   string
	ShowMove     bool
	Destination  FieldValue
	IDs          []string
	Message      string
	IsDelete     bool
	// ProgressID and ProgressURL wire an archive import to its progress stream. Both are empty for
	// forms that have no progress display.
	ProgressID  string
	ProgressURL string
}

// ResultRow is one line of an import result.
type ResultRow struct {
	Label string
	Value string
}

// ArchiveResultView is the result shown after an archive import.
type ArchiveResultView struct {
	Title  string
	Format string
	Rows   []ResultRow
	Back   string
}

// RoleOption is one choice in the permissions role dropdown.
type RoleOption struct {
	Value       string
	Label       string
	Description string
	Selected    bool
}

// PermissionsView drives the node and root permission forms.
type PermissionsView struct {
	Title        string
	Action       string
	Error        string
	Owner        FieldValue
	Role         string
	RoleOptions  []RoleOption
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
	ShowInside   bool
	ShowAll      bool
	Cancel       string
}

// PickRow is one choice in a picker.
type PickRow struct {
	Row
	Display    string
	Selectable bool
}

// PickerView is the node picker that foreign-key inputs open. Action is the QUERY URL of the
// picker. Schema and Query drive the Lucene search field. Exclude is the id of a node whose
// subtree must stay out of the list, kept across search submits as a hidden field.
type PickerView struct {
	ForID              string
	Title              string
	Action             string
	Schema             string
	Query              string
	Error              string
	Exclude            string
	Multi              bool
	UpHref             string
	Crumbs             []Crumb
	CanSelectCurrent   bool
	CurrentID          string
	CurrentDisplay     string
	SelectCurrentLabel string
	CanCreate          bool
	CreateHref         string
	Rows               []PickRow
	Page               int
	Pages              int
	PrevHref           string
	NextHref           string
	Empty              string
}

// PDFView is the PDF preview of a Typst source file.
type PDFView struct {
	Title  string
	Source string
	Back   string
	Args   string
}
