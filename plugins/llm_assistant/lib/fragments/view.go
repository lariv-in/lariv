package fragments

import (
	"context"
	"time"

	"github.com/a-h/templ"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func colEnabled(enabled map[string]bool, key string) bool {
	return enabled == nil || enabled[key]
}

type pageKey struct{}

// WithPage stores Page on ctx.
func WithPage(ctx context.Context, p Page) context.Context {
	return context.WithValue(ctx, pageKey{}, p)
}

// PageFrom reads Page from ctx.
func PageFrom(ctx context.Context) Page {
	p, _ := ctx.Value(pageKey{}).(Page)
	return p
}

// Fail returns an error component for fragment rendering failures.
func Fail(err error) templ.Component {
	return errorBox(err.Error())
}

// Breadcrumb is one segment in <lariv-breadcrumbs>.
type Breadcrumb struct {
	Label string
	Href  string
}

// SidebarItem is one link in <lariv-sidebar-menu>.
type SidebarItem struct {
	Label  string
	Href   string
	Icon   string
	Active bool
}

// SidebarMenu is a titled <lariv-sidebar-menu> block.
type SidebarMenu struct {
	Title string
	Items []SidebarItem
}

// Page is the discriminated view payload rendered by Shell/Body.
type Page struct {
	Title        string
	Modal        bool
	Breadcrumbs  []Breadcrumb
	SidebarMenus []SidebarMenu
	Chat         *ChatView
	History      *HistoryView
	HistoryPanel *HistoryPanelView
	ChatImport   *ChatImportView
	Skills       *SkillsListView
	SkillDetail  *SkillDetailView
	SkillForm    *SkillFormView
	SkillDelete  *SkillDeleteView
	SkillImport  *SkillImportView
	Preferences  *PreferencesView
	Usage        *UsageView
}

// ToolItemView is a persisted tool call or response rendered inside a Work group.
type ToolItemView struct {
	Kind        string // "call" or "response"
	Name        string
	CallID      string
	PayloadJSON string
	Body        templ.Component
}

// ChatMessageView is one message rendered in the chat transcript.
type ChatMessageView struct {
	ID      int64
	Role    string
	Thought string
	Text    string
	Tools   []ToolItemView
	Files   []string
}

// ChatView renders the main interactive chat page.
type ChatView struct {
	SessionTitle    string
	WSURL           string
	UploadURL       string
	ExportURL       string
	HistoryPanelURL string
	ContextUsed     string
	ContextMax      string
	ContextPercent  int
	ContextClass    string
	Running         bool
	Messages        []ChatMessageView
	RecentSessions  []SessionRowView
}

// SessionRowView is one row in the history table or side panel.
type SessionRowView struct {
	ID        int64
	Title     string
	UpdatedAt time.Time
	Href      string
	DeleteURL string
}

// HistoryPanelView renders the sidebar assistant drawer panel.
type HistoryPanelView struct {
	PreferencesURL    string
	SidebarChatPrefix string
	DraftURL          string
	RefreshCacheURL   string
	Chat              *ChatView
}

// HistoryView renders the searchable sessions table.
type HistoryView struct {
	ActionURL  string
	NewChatURL string
	ImportURL  string
	Query      string
	SchemaJSON string
	Columns    []webcomponents.ColumnOption
	Enabled    map[string]bool
	Page       int
	PageSize   int
	TotalPages int
	TotalCount int
	// PageHref builds the link of one page, keeping the search and columns.
	PageHref func(page int) string
	Rows     []SessionRowView
	Error    string
}

// ChatImportView renders the chat JSON import modal/form.
type ChatImportView struct {
	ActionURL string
	Error     string
}

// SkillRowView is one row in the skills table.
type SkillRowView struct {
	ID          int64
	Name        string
	Description string
	Href        string
	EditHref    string
	DeleteHref  string
}

// SkillsListView renders the searchable skills table.
type SkillsListView struct {
	ActionURL  string
	CreateURL  string
	ImportURL  string
	CanMutate  bool
	Query      string
	SchemaJSON string
	Columns    []webcomponents.ColumnOption
	Enabled    map[string]bool
	Page       int
	PageSize   int
	TotalPages int
	TotalCount int
	// PageHref builds the link of one page, keeping the search and columns.
	PageHref func(page int) string
	Rows     []SkillRowView
	Error    string
}

// SkillFileView is a linked VNode on a skill detail page.
type SkillFileView struct {
	ID   int64
	Name string
	Path string
}

// SkillDetailView renders a skill detail page.
type SkillDetailView struct {
	ID          int64
	Name        string
	Description string
	Content     string
	Files       []SkillFileView
	CanMutate   bool
	EditURL     string
	DeleteURL   string
	ExportURL   string
}

// SkillFormView renders create/edit skill forms.
type SkillFormView struct {
	Heading     string
	ActionURL   string
	Method      string
	Name        string
	Description string
	Content     string
	ContentHint string
	Error       string
	SubmitLabel string
	DeleteURL   string
}

// SkillDeleteView renders delete confirmation for a skill.
type SkillDeleteView struct {
	ID        int64
	Name      string
	ActionURL string
	Error     string
}

// SkillImportView renders the skill zip import modal/form.
type SkillImportView struct {
	ActionURL string
	Error     string
}

// ModelOptionView is one <option> in the chat/compactor model selector.
type ModelOptionView struct {
	Value       string
	Label       string
	Description string
}

// PreferencesView renders the Assistant Preferences form.
type PreferencesView struct {
	ActionURL                    string
	APIKey                       string
	ChatModel                    string
	CSEAPIKey                    string
	CSECX                        string
	CompactorModel               string
	CompactionThresholdPct       string
	MaxOutputTokens              string
	ChatAttachmentsParentID      string
	ChatAttachmentsParentDisplay string
	ChatAttachmentsParentHref    string
	SMTPHost                     string
	SMTPPort                     string
	SMTPUsername                 string
	SMTPPassword                 string
	SMTPFrom                     string
	ModelOptions                 []ModelOptionView
	Saved                        bool
	Error                        string
}

// UsageWeekRow is one week in the calendar.
type UsageWeekRow struct {
	Days []UsageDayView
}

// UsageDayView is one day cell in the usage calendar.
type UsageDayView struct {
	Day     int
	InMonth bool
	Tokens  int64
	Level   int
}

// UsageView renders the billed token usage calendar.
type UsageView struct {
	Label       string
	TotalTokens int64
	PrevURL     string
	NextURL     string
	Weeks       []UsageWeekRow
}
