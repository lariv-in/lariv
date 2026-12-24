// Package lib implements the lariv.finance_accounts double-entry accounting plugin,
// providing chart-of-accounts management, ISO 4217 currencies, journals, journal
// entries, source documents, manual transactions, formula-based transaction
// templates, PostgreSQL migrations/seeds, guarded HTTP routes, HTML fragments,
// and bus services/extension points consumed by sibling Finance Suite plugins.
package lib

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/finance_accounts/lib/fragments"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// The finance_accounts plugin reads and publishes these keys on core.App.
//
// Consumed:
//
//	db.pg                      *pgxpool.Pool, set by lariv.pgdb.
//	routes                     map of route name to getter, set by lariv.http_server.
//	html_frags                 fragment registry, set by lariv.http_server.
//	migrations                 *migration.Registry, set by lariv.migration.
//	dashboard.apps             the launchpad tile collection.
//	users.guards.auth          RequireAuth middleware.
//	users.current_user         effective user ID, role, and superuser flag.
//
// Published:
//
//	routes                                   all finance_accounts routes in routes.go.
//	html_frags                               "lariv.finance_accounts.document", "lariv.finance_accounts.nav", "lariv.finance_accounts.body".
//	dashboard.apps["lariv.finance_accounts"] Accounting launchpad tile.
//	migrations["finance_accounts"]           schema migration v1 (create_finance_accounts).
//	models.finance_accounts.*                7 *pgdb.Model entries (account, currency, journal, journal_entry, source_doc, custom_source_doc, custom_source_doc_template).
//	finance_accounts.sidebar_items           *map[string]any of SidebarItem.
//	finance_accounts.preferences_addons      *map[string]any of PreferencesAddon.
//	finance_accounts.source_docs             *map[string]any of SourceDocHandler.
//	finance_accounts.custom_doc_detail_addons       *map[string]any of DetailAddon.
//	finance_accounts.template_detail_addons         *map[string]any of DetailAddon.
//	finance_accounts.custom_doc_form_addons         *map[string]any of FormAddon.
//	finance_accounts.template_form_addons           *map[string]any of FormAddon.
//	finance_accounts.custom_doc_from_template_hooks *map[string]any of CustomDocFromTemplateHook.
//	finance_accounts.custom_doc_preview_delete_hooks *map[string]any of PreviewDeleteCustomDocHook.
//	finance_accounts.services.create_source_doc              CreateSourceDocFunc
//	finance_accounts.services.insert_journal_entry           InsertJournalEntryFunc
//	finance_accounts.services.update_source_doc_id           UpdateSourceDocIDFunc
//	finance_accounts.services.create_reversing_journal_entry CreateReversingJournalEntryFunc
//	finance_accounts.services.delete_mutable_journal_entry   DeleteMutableJournalEntryFunc
//	finance_accounts.services.preview_delete_journal_entry   PreviewDeleteJournalEntryFunc
//	finance_accounts.services.default_currency_format        DefaultCurrencyFormatFunc
//	finance_accounts.services.ensure_leaf_accounts           EnsureLeafAccountsFunc
//	finance_accounts.services.account_labels                 AccountLabelsFunc
//	finance_accounts.services.journal_labels                 JournalLabelsFunc
//	finance_accounts.services.default_journal_id             DefaultJournalIDFunc
//	finance_accounts.services.account_balance                AccountBalanceFunc
//	finance_accounts.services.get_account                    GetAccountFunc
//	finance_accounts.services.search_accounts                SearchAccountsFunc
//	finance_accounts.services.create_account                 CreateAccountFunc
//	finance_accounts.services.update_account                 UpdateAccountFunc
//	finance_accounts.services.delete_account                 DeleteAccountFunc
//	finance_accounts.services.get_accounting_preferences     GetAccountingPreferencesFunc
//	finance_accounts.services.update_accounting_preferences  UpdateAccountingPreferencesFunc
const busNamespace = "finance_accounts"

type currentUserFunc = func(context.Context) (int64, string, bool, bool)

func actorFromBus(app *core.App, ctx context.Context) (usersLib.Actor, bool) {
	fn, ok := app.GetItem[currentUserFunc]("users", "current_user")
	if !ok || fn == nil {
		return usersLib.Actor{}, false
	}
	id, role, superuser, ok := fn(ctx)
	if !ok {
		return usersLib.Actor{}, false
	}
	return usersLib.Actor{UserID: id, Role: role, Superuser: superuser}, true
}

// SidebarVisible reports whether the signed-in user may see it. An empty Allow is visible to everyone.
func SidebarVisible(app *core.App, ctx context.Context, it SidebarItem) bool {
	if it.Allow == "" {
		return true
	}
	actor, ok := actorFromBus(app, ctx)
	if !ok {
		return false
	}
	if actor.Superuser {
		return true
	}
	return usersLib.Allowed(app, it.Allow, actor.Role)
}

// SidebarItem registers a link or dropdown group in the shared Accounting sidebar.
type SidebarItem struct {
	Key         string
	Label       string
	Order       int
	Icon        string
	RouteKey    string
	MatchPrefix []string
	External    bool
	// Allow is an allowlist name. Empty means the link is not role-gated.
	// A superuser always sees a gated link.
	Allow    string
	Children []SidebarItem
}

// PreferencesAddon registers a section on /dashboard/finance/preferences.
type PreferencesAddon struct {
	ID    string
	Title string
	Order int
	// Render returns HTML inputs to embed in the preferences form.
	Render func(ctx context.Context, app *core.App) (string, error)
	// Save persists this addon's fields inside the shared preferences transaction.
	Save func(ctx context.Context, tx pgx.Tx, r *http.Request) error
	// Read returns this addon's current structured preference values (optional).
	Read func(ctx context.Context, app *core.App) (map[string]any, error)
	// Apply merges and persists structured preference values inside the shared
	// preferences transaction (optional). Omitted keys preserve existing values.
	Apply func(ctx context.Context, tx pgx.Tx, values map[string]any) error
}

// DetailAddonResult holds extra fields, actions, and components returned by a DetailAddon.
type DetailAddonResult struct {
	Fields  []fragments.DetailField
	Actions []fragments.DetailAction
	Extra   templ.Component
}

// DetailAddon registers extra content on transaction or template detail pages.
type DetailAddon struct {
	ID     string
	Order  int
	Render func(ctx context.Context, app *core.App, id int64) (DetailAddonResult, error)
}

// FormAddon registers extra inputs and save logic on transaction or template forms.
type FormAddon struct {
	ID     string
	Order  int
	Render func(ctx context.Context, app *core.App, id int64, r *http.Request) (string, error)
	Save   func(ctx context.Context, tx pgx.Tx, id int64, r *http.Request) error
}

// CustomDocFromTemplateEvent describes a newly created transaction from a transaction template.
// VariableValues are evaluated and converted to each variable's accepted_unit in VariableSchema,
// matching financecommon.EvaluateTemplateLines.
type CustomDocFromTemplateEvent struct {
	TemplateID        int64
	CustomSourceDocID int64
	Title             string
	Content           string
	Datetime          time.Time
	JournalID         int64
	VariableSchema    formula.VariableSchema
	VariableValues    formula.VariableValues
}

// CustomDocFromTemplateHook runs after a transaction is created from a transaction template.
type CustomDocFromTemplateHook struct {
	ID          string
	Order       int
	AfterCommit func(ctx context.Context, app *core.App, ev CustomDocFromTemplateEvent) error
}

// PreviewDeleteCustomDocHook returns extra documents or links that will be deleted
// or removed when a custom_source_doc is deleted, for confirmation display.
type PreviewDeleteCustomDocHook = func(ctx context.Context, customSourceDocID int64) ([]DependentDoc, error)

// DependentDoc describes an extra record that will be deleted or unlinked
// when a source document is deleted.
type DependentDoc struct {
	Label string
	Value string
	Href  string
}

// SourceDocHandler integrates an external document type with source_docs and journal entries.
type SourceDocHandler struct {
	Type        string
	DisplayName string
	DetailHref  func(app *core.App, id int64) string
	LoadLabel   func(ctx context.Context, id int64) (string, error)
	// GenerateJournalEntryItems recomputes the journal entry items of the backing
	// document id from its stored data. It is called when a journal is regenerated.
	// Leave nil for documents whose items are not derived from other data (manual
	// transactions); regenerating a journal keeps those entries untouched.
	GenerateJournalEntryItems GenerateJournalEntryItemsFunc
	// DeleteSourceDoc deletes the backing document id inside the journal entry
	// deletion transaction, before journal_entry_items, journal_entries, and
	// source_docs are deleted. Leave nil if the type has no backing row.
	DeleteSourceDoc func(ctx context.Context, tx pgx.Tx, docID int64) error
	// DependentDocs returns additional documents or links that will be deleted
	// or removed when this source document is deleted, for confirmation display.
	DependentDocs func(ctx context.Context, docID int64) ([]DependentDoc, error)
}

// GeneratedJournalEntry is the freshly computed posting of one source document.
type GeneratedJournalEntry struct {
	Datetime time.Time
	Lines    []JournalLineSpec
}

// GenerateJournalEntryItemsFunc computes the journal entry a source document should have.
// It runs inside the regeneration transaction, so it sees entries already regenerated
// earlier in the same pass (documents are visited oldest first).
type GenerateJournalEntryItemsFunc = func(ctx context.Context, tx pgx.Tx, docID int64) (GeneratedJournalEntry, error)

// JournalLineSpec is one posting line (AccountID + signed Decimal amount; debit > 0, credit < 0).
type JournalLineSpec struct {
	AccountID int64           `json:"account_id"`
	Amount    formula.Decimal `json:"amount"`
}

// CurrencyFormat describes display formatting for a currency.
type CurrencyFormat struct {
	CurrencyID int64
	Symbol     string
	MinorUnit  int
}

// CreateSourceDocFunc inserts a row in finance_accounts.source_docs and returns its ID.
type CreateSourceDocFunc = func(ctx context.Context, tx pgx.Tx, docType string, docID int64) (int64, error)

// InsertJournalEntryFunc validates lines (non-empty, balanced to zero, leaf accounts only)
// and inserts a journal_entries header plus batched journal_entry_items rows. dt must be time.Time.
type InsertJournalEntryFunc = func(ctx context.Context, tx pgx.Tx, dt any, sourceDocID, journalID int64, lines []JournalLineSpec) (int64, []int64, error)

// UpdateSourceDocIDFunc updates source_docs.source_doc_id for an existing source document row.
type UpdateSourceDocIDFunc = func(ctx context.Context, tx pgx.Tx, sourceDocID, docID int64) error

// CreateReversingJournalEntryFunc posts a reversing entry in the original entry's journal,
// negating originalEntryID's items when overrideLines is empty. dt must be time.Time.
type CreateReversingJournalEntryFunc = func(ctx context.Context, tx pgx.Tx, dt any, sourceDocID, originalEntryID int64, overrideLines []JournalLineSpec) (int64, error)

// JournalEntryLineInfo describes one posting line of a journal entry.
type JournalEntryLineInfo struct {
	ID          int64
	AccountID   int64
	AccountCode int32
	AccountName string
	Amount      formula.Decimal
}

// JournalEntryDeletePreview describes a journal entry and all related records
// that delete_mutable_journal_entry will remove.
type JournalEntryDeletePreview struct {
	ID                int64
	Datetime          time.Time
	JournalID         int64
	JournalName       string
	JournalIsMutable  bool
	SourceDocRecordID int64
	SourceDocType     string
	SourceDocID       int64
	SourceDisplayName string
	SourceLabel       string
	SourceHref        string
	HasDeleteHandler  bool
	Lines             []JournalEntryLineInfo
	DependentDocs     []DependentDoc
}

// PreviewDeleteJournalEntryFunc loads a journal entry, its lines, its source document,
// and any dependent documents that delete_mutable_journal_entry would remove.
type PreviewDeleteJournalEntryFunc = func(ctx context.Context, entryID int64) (JournalEntryDeletePreview, error)

// DeleteMutableJournalEntryFunc deletes a journal entry, its items, its source_doc, and
// (when registered) its backing document if the owning journal has is_mutable = true.
// To delete a source document, delete its relevant journal entry.
type DeleteMutableJournalEntryFunc = func(ctx context.Context, entryID int64) error

// DefaultCurrencyFormatFunc returns the configured default currency, falling back to
// ISO 4217 code 356 (INR) and then an empty symbol with minor unit 2.
type DefaultCurrencyFormatFunc = func(ctx context.Context) (CurrencyFormat, error)

// EnsureLeafAccountsFunc verifies every account ID exists and is not a group account.
type EnsureLeafAccountsFunc = func(ctx context.Context, accountIDs []int64) error

// AccountLabelsFunc returns "<code> — <name>" display labels keyed by account ID.
type AccountLabelsFunc = func(ctx context.Context, accountIDs []int64) (map[int64]string, error)

// JournalLabelsFunc returns journal names keyed by journal ID.
type JournalLabelsFunc = func(ctx context.Context, journalIDs []int64) (map[int64]string, error)

// DefaultJournalIDFunc returns the lowest ID among active journals.
type DefaultJournalIDFunc = func(ctx context.Context) (int64, error)

// AccountBalanceFunc computes the net signed sum of journal_entry_items across accountID
// and all of its descendant accounts.
type AccountBalanceFunc = func(ctx context.Context, accountID int64) (formula.Decimal, error)

// AccountWrite holds the editable fields for creating or updating an account.
type AccountWrite struct {
	Name        string
	Code        int32
	IsGroup     bool
	BalanceType BalanceType
	ParentID    *int64
}

// AccountSearch filters accounts returned by SearchAccountsFunc.
type AccountSearch struct {
	Query    string
	ParentID *int64
	IsGroup  *bool
	Limit    int // Non-positive defaults to 20; capped at 50.
}

// AccountingPreferencesInfo describes the singleton accounting_preferences row
// along with the resolved default currency name and structured addon preferences.
type AccountingPreferencesInfo struct {
	DefaultCurrencyID   *int64
	DefaultCurrencyName string
	Addons              map[string]map[string]any
}

// AccountingPreferencesUpdate describes a partial update to accounting preferences.
// SetDefaultCurrencyID controls whether DefaultCurrencyID overwrites (including
// clearing when nil) or preserves the existing value. Addons maps preferences addon
// IDs to partial field maps.
type AccountingPreferencesUpdate struct {
	SetDefaultCurrencyID bool
	DefaultCurrencyID    *int64
	Addons               map[string]map[string]any
}

// GetAccountFunc loads an account by ID.
type GetAccountFunc = func(ctx context.Context, id int64) (Account, error)

// SearchAccountsFunc searches accounts by substring match on name or code, with optional
// parent_id and is_group filters, ordered by code ASC, id ASC.
type SearchAccountsFunc = func(ctx context.Context, filter AccountSearch) ([]Account, error)

// CreateAccountFunc validates and inserts a new account.
type CreateAccountFunc = func(ctx context.Context, input AccountWrite) (Account, error)

// UpdateAccountFunc validates and updates an existing account by ID.
type UpdateAccountFunc = func(ctx context.Context, id int64, input AccountWrite) (Account, error)

// DeleteAccountFunc deletes an unreferenced account without child accounts.
type DeleteAccountFunc = func(ctx context.Context, id int64) error

// GetAccountingPreferencesFunc loads the singleton accounting preferences row.
type GetAccountingPreferencesFunc = func(ctx context.Context) (AccountingPreferencesInfo, error)

// UpdateAccountingPreferencesFunc applies a partial update to accounting preferences
// and any specified preferences addons inside one transaction, returning the updated state.
type UpdateAccountingPreferencesFunc = func(ctx context.Context, update AccountingPreferencesUpdate) (AccountingPreferencesInfo, error)

// SeedExtensions initializes the bus extension maps in Provide.
func SeedExtensions(app *core.App) {
	if app == nil {
		return
	}
	app.SetItem(&map[string]any{}, busNamespace, "sidebar_items")
	app.SetItem(&map[string]any{}, busNamespace, "preferences_addons")
	app.SetItem(&map[string]any{}, busNamespace, "source_docs")
	app.SetItem(&map[string]any{}, busNamespace, "custom_doc_detail_addons")
	app.SetItem(&map[string]any{}, busNamespace, "template_detail_addons")
	app.SetItem(&map[string]any{}, busNamespace, "custom_doc_form_addons")
	app.SetItem(&map[string]any{}, busNamespace, "template_form_addons")
	app.SetItem(&map[string]any{}, busNamespace, "custom_doc_from_template_hooks")
	app.SetItem(&map[string]any{}, busNamespace, "custom_doc_preview_delete_hooks")
}

func collectSidebarItems(app *core.App) []SidebarItem {
	m, ok := app.GetItem[*map[string]any](busNamespace, "sidebar_items")
	if !ok || m == nil {
		return nil
	}
	items := make([]SidebarItem, 0, len(*m))
	for _, v := range *m {
		if item, ok := v.(SidebarItem); ok {
			items = append(items, item)
		}
	}
	slices.SortFunc(items, func(a, b SidebarItem) int {
		if a.External != b.External {
			if !a.External {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.Label, b.Label), cmp.Compare(a.Key, b.Key))
	})
	return items
}

func collectPreferencesAddons(app *core.App) []PreferencesAddon {
	m, ok := app.GetItem[*map[string]any](busNamespace, "preferences_addons")
	if !ok || m == nil {
		return nil
	}
	items := make([]PreferencesAddon, 0, len(*m))
	for _, v := range *m {
		if item, ok := v.(PreferencesAddon); ok {
			items = append(items, item)
		}
	}
	slices.SortFunc(items, func(a, b PreferencesAddon) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.ID, b.ID))
	})
	return items
}

func collectDetailAddons(app *core.App, key string) []DetailAddon {
	m, ok := app.GetItem[*map[string]any](busNamespace, key)
	if !ok || m == nil {
		return nil
	}
	items := make([]DetailAddon, 0, len(*m))
	for _, v := range *m {
		if item, ok := v.(DetailAddon); ok {
			items = append(items, item)
		}
	}
	slices.SortFunc(items, func(a, b DetailAddon) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.ID, b.ID))
	})
	return items
}

func collectFormAddons(app *core.App, key string) []FormAddon {
	m, ok := app.GetItem[*map[string]any](busNamespace, key)
	if !ok || m == nil {
		return nil
	}
	items := make([]FormAddon, 0, len(*m))
	for _, v := range *m {
		if item, ok := v.(FormAddon); ok {
			items = append(items, item)
		}
	}
	slices.SortFunc(items, func(a, b FormAddon) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.ID, b.ID))
	})
	return items
}

func collectCustomDocFromTemplateHooks(app *core.App) []CustomDocFromTemplateHook {
	m, ok := app.GetItem[*map[string]any](busNamespace, "custom_doc_from_template_hooks")
	if !ok || m == nil {
		return nil
	}
	items := make([]CustomDocFromTemplateHook, 0, len(*m))
	for _, v := range *m {
		if item, ok := v.(CustomDocFromTemplateHook); ok {
			items = append(items, item)
		}
	}
	slices.SortFunc(items, func(a, b CustomDocFromTemplateHook) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.ID, b.ID))
	})
	return items
}

func collectPreviewDeleteCustomDocHooks(app *core.App) []PreviewDeleteCustomDocHook {
	m, ok := app.GetItem[*map[string]any](busNamespace, "custom_doc_preview_delete_hooks")
	if !ok || m == nil {
		return nil
	}
	keys := make([]string, 0, len(*m))
	for k := range *m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	hooks := make([]PreviewDeleteCustomDocHook, 0, len(keys))
	for _, k := range keys {
		if fn, ok := (*m)[k].(PreviewDeleteCustomDocHook); ok && fn != nil {
			hooks = append(hooks, fn)
		}
	}
	return hooks
}

func sourceDocHandlers(app *core.App) map[string]SourceDocHandler {
	out := map[string]SourceDocHandler{}
	m, ok := app.GetItem[*map[string]any](busNamespace, "source_docs")
	if !ok || m == nil {
		return out
	}
	for _, v := range *m {
		if h, ok := v.(SourceDocHandler); ok && h.Type != "" {
			out[h.Type] = h
		}
	}
	return out
}
