package fragments

// Field is one custom-element input.
type Field struct {
	Tag          string // Web component tag name (e.g. "lariv-input-text", "lariv-input-email", "lariv-input-phone").
	Name         string
	Label        string
	Value        string
	Slot         string
	Autocomplete string
	Required     bool
	Readonly     bool
	Hidden       bool
}

// Option is one option inside a select.
type Option struct {
	Value       string
	Label       string
	Description string
	Selected    bool
}

// Crumb is one breadcrumb entry. The last crumb in a trail is the current page and renders without a link.
type Crumb struct {
	Label string
	Href  string
}

// MenuItemData is one sidebar menu entry.
type MenuItemData struct {
	Href   string
	Title  string
	Active bool
}

// Hidden is a hidden text input.
type Hidden struct {
	Name  string
	Value string
	Slot  string
}

// Mini is a one-button form.
type Mini struct {
	Method  string
	Action  string
	Label   string
	Variant string
	Slot    string
}

// Display is a read-only detail field.
type Display struct {
	Tag   string
	Label string
	Value string
}

// Row is one users table row, or the "Myself" picker row.
type Row struct {
	ID            string
	Name          string
	Email         string
	Phone         string
	Href          string
	EditHref      string
	DeleteAction  string
	For           string
	LastLogin     string
	Picker        bool
	Multi         bool
	ShowLastLogin bool
	Myself        bool
	Enabled       map[string]bool // Optional column visibility map; nil shows all columns.
}

// colEnabled reports whether key is visible. A nil map defaults to all columns visible.
func colEnabled(enabled map[string]bool, key string) bool {
	return enabled == nil || enabled[key]
}

// Column is one entry in the enabled-columns picker.
type Column struct {
	Key     string
	Name    string
	Enabled bool
}

// TopbarView is the account menu state.
type TopbarView struct {
	LoggedIn   bool
	Superuser  bool
	Name       string
	LoginPath  string
	LogoutPath string
	SelfPath   string
}

// SidebarView is the users sidebar plus an optional extra fragment name.
type SidebarView struct {
	LoggedIn  bool
	Superuser bool
	UsersPath string
	Extra     string
}

// UserFormView is the input list inside a user form.
type UserFormView struct {
	FormError  string
	NameError  string
	EmailError string
	PhoneError string
	Name       Field
	Email      Field
	Phone      Field
	Self       bool
}

// ListTableView is the users table.
type ListTableView struct {
	Picker        bool
	Multi         bool
	PageSize      int
	Slot          string
	NewPath       string
	ViewName      string
	ShowLastLogin bool
	ShowMyself    bool
	Myself        Row
	Rows          []Row
	SortLabels    []string
}

// FilterView is the inline table filter input.
type FilterView struct {
	// Query is the current Lucene expression.
	Query string
	// Schema is the JSON schema the Lucene editor uses for completion and linting.
	Schema string
	// Sort keeps the active column sort when the filter is submitted.
	Sort string
}

// Detail is the user detail header and fields.
type Detail struct {
	Name          string
	Email         string
	Phone         string
	Role          string
	Timezone      string
	LastLogin     string
	EditHref      string
	PasswordHref  string
	ShowLastLogin bool
}
