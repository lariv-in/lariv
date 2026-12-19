// Package lib implements the lariv.finance_transacting_parties plugin, providing
// accounting-scoped list, detail, and journal views for transacting parties,
// peer extension slots (journal sections and sidebar links), the party_chrome
// service, protected Excel statement exports, guarded HTTP routes, and HTML fragments.
package lib

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// The finance_transacting_parties plugin reads and publishes these keys on core.App.
//
// Consumed:
//
//	db.pg                                        *pgxpool.Pool (optional; used for XLSX party header lookup).
//	routes                                       map of route name to getter.
//	html_frags                                   fragment registry.
//	users.guards.auth                            RequireAuth middleware.
//	users.current_user                           effective principal lookup.
//	users.allowlists                             allowlist store (seeded empty for AllowAccess).
//	transacting_party.services.list_transacting_parties_query
//	                                             preferred paginated/sorted list service.
//	transacting_party.services.list_transacting_parties
//	                                             fallback paginated list service.
//	transacting_party.services.get_transacting_party
//	                                             single-party lookup.
//	finance_accounts.sidebar_items               shared Accounting sidebar items.
//	finance_accounts.services.default_currency_format
//	                                             optional currency symbol and minor-unit precision.
//	finance_invoices.services.statement_entries  optional StatementEntriesFunc.
//	finance_payments.services.statement_entries  optional StatementEntriesFunc.
//
// Published:
//
//	finance_transacting_parties.journal_sections *map[string]any seeded in Provide (JournalSection values).
//	finance_transacting_parties.sidebar_items    *map[string]any seeded in Provide (TransactingPartySidebarLink values).
//	finance_transacting_parties.services.party_chrome
//	                                             PartyChromeFunc.
//	finance_accounts.sidebar_items["transacting_parties"]
//	                                             Accounting sidebar entry (Order 40).
//	routes                                       finance_transacting_parties routes in routes.go.
//	html_frags                                   "lariv.finance_transacting_parties.document", "lariv.finance_transacting_parties.nav", "lariv.finance_transacting_parties.body".
const busNamespace = "finance_transacting_parties"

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

// JournalSection is registered by peer plugins (finance_invoices, finance_payments)
// under finance_transacting_parties.journal_sections.
type JournalSection struct {
	Key    string
	Title  string
	Order  int
	Render func(ctx context.Context, app *core.App, partyID int64) (string, error)
}

// TransactingPartySidebarLink is registered by peer plugins under finance_transacting_parties.sidebar_items.
type TransactingPartySidebarLink struct {
	Key   string
	Title string
	Order int
	Href  func(app *core.App, partyID int64) string
}

// StatementKind distinguishes the rows of a transacting party statement.
type StatementKind string

const (
	// StatementInvoice marks a posted invoice entry (sorted before payments on the same date).
	StatementInvoice StatementKind = "Invoice"
	// StatementPayment marks a posted payment entry (subtracted from invoices in net balance).
	StatementPayment StatementKind = "Payment"
)

func (k StatementKind) sortKey() int {
	if k == StatementPayment {
		return 1
	}
	return 0
}

// StatementEntry represents one posted invoice or payment row in a transacting party's Excel statement.
type StatementEntry struct {
	Date    time.Time
	Number  string
	Kind    StatementKind
	Remarks string
	Amount  formula.Decimal
}

// StatementEntriesFunc is optionally published by finance_invoices and finance_payments.
type StatementEntriesFunc = func(ctx context.Context, partyID int64) ([]StatementEntry, error)

// SeedExtensions initializes the journal_sections and sidebar_items extension
// maps on app so peer plugins can register entries before Install runs.
func SeedExtensions(app *core.App) {
	if app == nil {
		return
	}
	app.SetItem(&map[string]any{}, busNamespace, "journal_sections")
	app.SetItem(&map[string]any{}, busNamespace, "sidebar_items")
}

func collectJournalSections(app *core.App) []JournalSection {
	m, ok := app.GetItem[*map[string]any](busNamespace, "journal_sections")
	if !ok || m == nil {
		return nil
	}
	out := make([]JournalSection, 0, len(*m))
	for _, v := range *m {
		if s, ok := v.(JournalSection); ok {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b JournalSection) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.Key, b.Key))
	})
	return out
}

func collectTransactingPartySidebarLinks(app *core.App) []TransactingPartySidebarLink {
	m, ok := app.GetItem[*map[string]any](busNamespace, "sidebar_items")
	if !ok || m == nil {
		return nil
	}
	out := make([]TransactingPartySidebarLink, 0, len(*m))
	for _, v := range *m {
		if l, ok := v.(TransactingPartySidebarLink); ok {
			out = append(out, l)
		}
	}
	slices.SortFunc(out, func(a, b TransactingPartySidebarLink) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), cmp.Compare(a.Key, b.Key))
	})
	return out
}

func poolFromBus(app *core.App) (*pgxpool.Pool, error) {
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("database pool not found; is lariv.pgdb installed?")
	}
	return pool, nil
}

// ChromeCrumb is one breadcrumb of the transacting party chrome.
type ChromeCrumb struct {
	Label string
	Href  string
}

// ChromeItem is one sidebar entry of the transacting party chrome.
type ChromeItem struct {
	Title    string
	Href     string
	Active   bool
	Open     bool
	Children []ChromeItem
}

// ChromeSection is one stacked sidebar menu of the transacting party chrome.
type ChromeSection struct {
	Title string
	Items []ChromeItem
}

// PartyChrome is the breadcrumbs and sidebar that wrap every page scoped to one transacting party.
type PartyChrome struct {
	Name     string
	Crumbs   []ChromeCrumb
	Sections []ChromeSection
}

// PartyChromeFunc is published as finance_transacting_parties.services.party_chrome. Peer plugins use
// it to render their party-scoped pages (invoices, payments) inside the party's own navigation.
// activeKey is the sidebar link key to highlight and action is the last breadcrumb.
type PartyChromeFunc = func(ctx context.Context, partyID int64, activeKey, action string) (PartyChrome, error)
