package lib

import (
	"fmt"
	"net/http"

	"github.com/lariv-in/lariv/core"
	financecommon "github.com/lariv-in/lariv/plugins/finance_common/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const routeOwner = "finance_accounts"

const (
	// AllowAccess is the accounting allowlist. Empty until a deployment grants a role.
	AllowAccess = "finance_accounts.access"
	// AllowPreferences is the accounting preferences allowlist. It stays superuser only.
	AllowPreferences = "finance_accounts.preferences"
)

const (
	nameAccountsList             = "accounts_list"
	nameAccountsListQuery        = "accounts_list_query"
	nameAccountCreate            = "account_create"
	nameAccountCreateSubmit      = "account_create_submit"
	nameAccountSelect            = "account_select"
	nameAccountSelectQuery       = "account_select_query"
	nameAccountDetail            = "account_detail"
	nameAccountChildren          = "account_children"
	nameAccountJournalEntries    = "account_journal_entries"
	nameAccountJournalEntriesQ   = "account_journal_entries_query"
	nameAccountJournalItems      = "account_journal_items"
	nameAccountJournalItemsQ     = "account_journal_items_query"
	nameAccountEdit              = "account_edit"
	nameAccountEditSubmit        = "account_edit_submit"
	nameAccountDelete            = "account_delete"
	nameAccountDeleteSubmit      = "account_delete_submit"
	nameAccountsPrune            = "accounts_prune"
	nameAccountsPruneSubmit      = "accounts_prune_submit"
	nameCurrenciesList           = "currencies_list"
	nameCurrenciesListQuery      = "currencies_list_query"
	nameCurrencyCreate           = "currency_create"
	nameCurrencyCreateSubmit     = "currency_create_submit"
	nameCurrencySelect           = "currency_select"
	nameCurrencySelectQuery      = "currency_select_query"
	nameCurrencyDetail           = "currency_detail"
	nameCurrencyEdit             = "currency_edit"
	nameCurrencyEditSubmit       = "currency_edit_submit"
	nameCurrencyDelete           = "currency_delete"
	nameCurrencyDeleteSubmit     = "currency_delete_submit"
	nameJournalsList             = "journals_list"
	nameJournalsListQuery        = "journals_list_query"
	nameJournalCreate            = "journal_create"
	nameJournalCreateSubmit      = "journal_create_submit"
	nameJournalSelect            = "journal_select"
	nameJournalSelectQuery       = "journal_select_query"
	nameJournalDetail            = "journal_detail"
	nameJournalEdit              = "journal_edit"
	nameJournalEditSubmit        = "journal_edit_submit"
	nameJournalDelete            = "journal_delete"
	nameJournalDeleteSubmit      = "journal_delete_submit"
	nameJournalRegenerate        = "journal_regenerate"
	nameJournalRegenerateSubmit  = "journal_regenerate_submit"
	nameJournalCopy              = "journal_copy"
	nameJournalCopySubmit        = "journal_copy_submit"
	nameJournalEntryCreate       = "journal_entry_create"
	nameJournalEntryCreateSubmit = "journal_entry_create_submit"
	nameJournalEntryDetail       = "journal_entry_detail"
	nameJournalEntryEdit         = "journal_entry_edit"
	nameJournalEntryEditSubmit   = "journal_entry_edit_submit"
	nameJournalEntryDelete       = "journal_entry_delete"
	nameJournalEntryDeleteSubmit = "journal_entry_delete_submit"
	nameJournalEntrySelect       = "journal_entry_select"
	nameJournalEntrySelectQuery  = "journal_entry_select_query"
	nameCustomDocsList           = "custom_docs_list"
	nameCustomDocsListQuery      = "custom_docs_list_query"
	nameCustomDocSelect          = "custom_doc_select"
	nameCustomDocSelectQuery     = "custom_doc_select_query"
	nameCustomDocCreate                   = "custom_doc_create"
	nameCustomDocCreateSubmit             = "custom_doc_create_submit"
	nameCustomDocFromTemplateSelect       = "custom_doc_from_template_select"
	nameCustomDocCreateFromTemplate       = "custom_doc_create_from_template"
	nameCustomDocCreateFromTemplateSubmit = "custom_doc_create_from_template_submit"
	nameCustomDocDetail          = "custom_doc_detail"
	nameCustomDocEdit            = "custom_doc_edit"
	nameCustomDocEditSubmit      = "custom_doc_edit_submit"
	nameCustomDocDelete          = "custom_doc_delete"
	nameCustomDocDeleteSubmit    = "custom_doc_delete_submit"
	nameTemplatesList            = "templates_list"
	nameTemplatesListQuery       = "templates_list_query"
	nameTemplateCreate           = "template_create"
	nameTemplateCreateSubmit     = "template_create_submit"
	nameTemplateSelect           = "template_select"
	nameTemplateSelectQuery      = "template_select_query"
	nameTemplateDetail           = "template_detail"
	nameTemplateEdit             = "template_edit"
	nameTemplateEditSubmit       = "template_edit_submit"
	nameTemplateDelete           = "template_delete"
	nameTemplateDeleteSubmit     = "template_delete_submit"
	nameSourceDocSelect          = "source_doc_select"
	nameSourceDocSelectQuery     = "source_doc_select_query"
	namePreferences              = "preferences"
	namePreferencesSubmit        = "preferences_submit"
)

type handlerFunc func(app *core.App, w http.ResponseWriter, r *http.Request)

type routeSpec struct {
	name   string
	method string
	path   string
	handle handlerFunc
}

var routeTable = []routeSpec{
	{nameAccountsList, http.MethodGet, "/dashboard/finance", accountsListPage},
	{nameAccountsListQuery, httplib.MethodQuery, "/dashboard/finance", accountsListPage},
	{nameAccountCreate, http.MethodGet, "/dashboard/finance/accounts/create", accountCreateForm},
	{nameAccountCreateSubmit, http.MethodPost, "/dashboard/finance/accounts/create", accountCreateSubmit},
	{nameAccountSelect, http.MethodGet, "/dashboard/finance/accounts/select", accountSelectPage},
	{nameAccountSelectQuery, httplib.MethodQuery, "/dashboard/finance/accounts/select", accountSelectPage},
	{nameAccountDetail, http.MethodGet, "/dashboard/finance/accounts/{id}", accountDetailPage},
	{nameAccountChildren, "QUERY", "/dashboard/finance/accounts/{id}/children", accountChildrenList},
	{nameAccountChildren + "_get", http.MethodGet, "/dashboard/finance/accounts/{id}/children", accountChildrenList},
	{nameAccountJournalEntries, http.MethodGet, "/dashboard/finance/accounts/{id}/journal-entries", accountJournalEntriesPage},
	{nameAccountJournalEntriesQ, httplib.MethodQuery, "/dashboard/finance/accounts/{id}/journal-entries", accountJournalEntriesPage},
	{nameAccountJournalItems, http.MethodGet, "/dashboard/finance/accounts/{id}/journal-entry-items", accountJournalItemsPage},
	{nameAccountJournalItemsQ, httplib.MethodQuery, "/dashboard/finance/accounts/{id}/journal-entry-items", accountJournalItemsPage},
	{nameAccountEdit, http.MethodGet, "/dashboard/finance/accounts/{id}/edit", accountEditForm},
	{nameAccountEditSubmit, http.MethodPost, "/dashboard/finance/accounts/{id}/edit", accountEditSubmit},
	{nameAccountDelete, http.MethodGet, "/dashboard/finance/accounts/{id}/delete", accountDeleteForm},
	{nameAccountDeleteSubmit, http.MethodPost, "/dashboard/finance/accounts/{id}/delete", accountDeleteSubmit},
	{nameAccountsPrune, http.MethodGet, "/dashboard/finance/accounts/prune", accountsPruneForm},
	{nameAccountsPruneSubmit, http.MethodPost, "/dashboard/finance/accounts/prune", accountsPruneSubmit},

	{nameCurrenciesList, http.MethodGet, "/dashboard/finance/currencies", currenciesListPage},
	{nameCurrenciesListQuery, httplib.MethodQuery, "/dashboard/finance/currencies", currenciesListPage},
	{nameCurrencyCreate, http.MethodGet, "/dashboard/finance/currencies/create", currencyCreateForm},
	{nameCurrencyCreateSubmit, http.MethodPost, "/dashboard/finance/currencies/create", currencyCreateSubmit},
	{nameCurrencySelect, http.MethodGet, "/dashboard/finance/currencies/select", currencySelectPage},
	{nameCurrencySelectQuery, httplib.MethodQuery, "/dashboard/finance/currencies/select", currencySelectPage},
	{nameCurrencyDetail, http.MethodGet, "/dashboard/finance/currencies/{id}", currencyDetailPage},
	{nameCurrencyEdit, http.MethodGet, "/dashboard/finance/currencies/{id}/edit", currencyEditForm},
	{nameCurrencyEditSubmit, http.MethodPost, "/dashboard/finance/currencies/{id}/edit", currencyEditSubmit},
	{nameCurrencyDelete, http.MethodGet, "/dashboard/finance/currencies/{id}/delete", currencyDeleteForm},
	{nameCurrencyDeleteSubmit, http.MethodPost, "/dashboard/finance/currencies/{id}/delete", currencyDeleteSubmit},

	{nameJournalsList, http.MethodGet, "/dashboard/finance/journals", journalsListPage},
	{nameJournalsListQuery, httplib.MethodQuery, "/dashboard/finance/journals", journalsListPage},
	{nameJournalCreate, http.MethodGet, "/dashboard/finance/journals/create", journalCreateForm},
	{nameJournalCreateSubmit, http.MethodPost, "/dashboard/finance/journals/create", journalCreateSubmit},
	{nameJournalSelect, http.MethodGet, "/dashboard/finance/journals/select", journalSelectPage},
	{nameJournalSelectQuery, httplib.MethodQuery, "/dashboard/finance/journals/select", journalSelectPage},
	{nameJournalDetail, http.MethodGet, "/dashboard/finance/journals/{id}", journalDetailPage},
	{nameJournalEdit, http.MethodGet, "/dashboard/finance/journals/{id}/edit", journalEditForm},
	{nameJournalEditSubmit, http.MethodPost, "/dashboard/finance/journals/{id}/edit", journalEditSubmit},
	{nameJournalDelete, http.MethodGet, "/dashboard/finance/journals/{id}/delete", journalDeleteForm},
	{nameJournalDeleteSubmit, http.MethodPost, "/dashboard/finance/journals/{id}/delete", journalDeleteSubmit},
	{nameJournalRegenerate, http.MethodGet, "/dashboard/finance/journals/{id}/regenerate", journalRegenerateForm},
	{nameJournalRegenerateSubmit, http.MethodPost, "/dashboard/finance/journals/{id}/regenerate", journalRegenerateSubmit},
	{nameJournalCopy, http.MethodGet, "/dashboard/finance/journals/{id}/copy", journalCopyForm},
	{nameJournalCopySubmit, http.MethodPost, "/dashboard/finance/journals/{id}/copy", journalCopySubmit},

	{nameJournalEntryCreate, http.MethodGet, "/dashboard/finance/journals/{journal_id}/entries/create", journalEntryCreateForm},
	{nameJournalEntryCreateSubmit, http.MethodPost, "/dashboard/finance/journals/{journal_id}/entries/create", journalEntryCreateSubmit},
	{nameJournalEntrySelect, http.MethodGet, "/dashboard/finance/journal-entries/select", journalEntrySelectPage},
	{nameJournalEntrySelectQuery, httplib.MethodQuery, "/dashboard/finance/journal-entries/select", journalEntrySelectPage},
	{nameJournalEntryDetail, http.MethodGet, "/dashboard/finance/journal-entries/{id}", journalEntryDetailPage},
	{nameJournalEntryEdit, http.MethodGet, "/dashboard/finance/journal-entries/{id}/edit", journalEntryEditForm},
	{nameJournalEntryEditSubmit, http.MethodPost, "/dashboard/finance/journal-entries/{id}/edit", journalEntryEditSubmit},
	{nameJournalEntryDelete, http.MethodGet, "/dashboard/finance/journal-entries/{id}/delete", journalEntryDeleteForm},
	{nameJournalEntryDeleteSubmit, http.MethodPost, "/dashboard/finance/journal-entries/{id}/delete", journalEntryDeleteSubmit},

	{nameCustomDocsList, http.MethodGet, "/dashboard/finance/custom-source-docs", customDocsListPage},
	{nameCustomDocsListQuery, httplib.MethodQuery, "/dashboard/finance/custom-source-docs", customDocsListPage},
	{nameCustomDocSelect, http.MethodGet, "/dashboard/finance/custom-source-docs/select", customDocSelectPage},
	{nameCustomDocSelectQuery, httplib.MethodQuery, "/dashboard/finance/custom-source-docs/select", customDocSelectPage},
	{nameCustomDocCreate, http.MethodGet, "/dashboard/finance/custom-source-docs/create", customDocCreateForm},
	{nameCustomDocCreateSubmit, http.MethodPost, "/dashboard/finance/custom-source-docs/create", customDocCreateSubmit},
	{nameCustomDocFromTemplateSelect, http.MethodGet, "/dashboard/finance/custom-source-docs/from-template", customDocFromTemplateSelectForm},
	{nameCustomDocDetail, http.MethodGet, "/dashboard/finance/custom-source-docs/{id}", customDocDetailPage},
	{nameCustomDocEdit, http.MethodGet, "/dashboard/finance/custom-source-docs/{id}/edit", customDocEditForm},
	{nameCustomDocEditSubmit, http.MethodPost, "/dashboard/finance/custom-source-docs/{id}/edit", customDocEditSubmit},
	{nameCustomDocDelete, http.MethodGet, "/dashboard/finance/custom-source-docs/{id}/delete", customDocDeleteForm},
	{nameCustomDocDeleteSubmit, http.MethodPost, "/dashboard/finance/custom-source-docs/{id}/delete", customDocDeleteSubmit},

	{nameTemplatesList, http.MethodGet, "/dashboard/finance/transaction-templates", templatesListPage},
	{nameTemplatesListQuery, httplib.MethodQuery, "/dashboard/finance/transaction-templates", templatesListPage},
	{nameTemplateCreate, http.MethodGet, "/dashboard/finance/transaction-templates/create", templateCreateForm},
	{nameTemplateCreateSubmit, http.MethodPost, "/dashboard/finance/transaction-templates/create", templateCreateSubmit},
	{nameTemplateSelect, http.MethodGet, "/dashboard/finance/transaction-templates/select", templateSelectPage},
	{nameTemplateSelectQuery, httplib.MethodQuery, "/dashboard/finance/transaction-templates/select", templateSelectPage},
	{nameTemplateDetail, http.MethodGet, "/dashboard/finance/transaction-templates/{id}", templateDetailPage},
	{nameCustomDocCreateFromTemplate, http.MethodGet, "/dashboard/finance/transaction-templates/{id}/create-transaction", customDocCreateFromTemplateForm},
	{nameCustomDocCreateFromTemplateSubmit, http.MethodPost, "/dashboard/finance/transaction-templates/{id}/create-transaction", customDocCreateFromTemplateSubmit},
	{nameTemplateEdit, http.MethodGet, "/dashboard/finance/transaction-templates/{id}/edit", templateEditForm},
	{nameTemplateEditSubmit, http.MethodPost, "/dashboard/finance/transaction-templates/{id}/edit", templateEditSubmit},
	{nameTemplateDelete, http.MethodGet, "/dashboard/finance/transaction-templates/{id}/delete", templateDeleteForm},
	{nameTemplateDeleteSubmit, http.MethodPost, "/dashboard/finance/transaction-templates/{id}/delete", templateDeleteSubmit},

	{nameSourceDocSelect, http.MethodGet, "/dashboard/finance/source-docs/select", sourceDocSelectPage},
	{nameSourceDocSelectQuery, httplib.MethodQuery, "/dashboard/finance/source-docs/select", sourceDocSelectPage},

	{namePreferences, http.MethodGet, "/dashboard/finance/preferences", preferencesPage},
	{namePreferencesSubmit, http.MethodPost, "/dashboard/finance/preferences", preferencesSubmit},
}

func installRoutes(app *core.App) error {
	if err := usersLib.SetAllowlist(app, AllowAccess, nil); err != nil {
		return err
	}
	if err := usersLib.SetAllowlist(app, AllowPreferences, nil); err != nil {
		return err
	}
	for _, spec := range routeTable {
		allow := AllowAccess
		if spec.name == namePreferences || spec.name == namePreferencesSubmit {
			allow = AllowPreferences
		}
		if _, err := httplib.Mount(app, routeOwner, spec.name, spec.method, spec.path, guardedHandler(spec.handle, allow)); err != nil {
			return err
		}
		if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_partial", spec.method, httplib.PartialPath(spec.path), guardedHandler(spec.handle, allow)); err != nil {
				return err
			}
		}
		if spec.method == http.MethodGet {
			if _, err := httplib.Mount(app, routeOwner, spec.name+"_nav", spec.method, httplib.NavPath(spec.path), guardedHandler(spec.handle, allow)); err != nil {
				return err
			}
		}
	}
	return nil
}

func guardedHandler(handle handlerFunc, allow string) func(*core.App) (http.Handler, error) {
	return func(a *core.App) (http.Handler, error) {
		guard, ok := a.GetItem[func(*core.App, http.Handler) http.Handler]("users", "guards", "auth")
		if !ok || guard == nil {
			return nil, fmt.Errorf("users guard \"auth\" not found in the app bus; is lariv.users installed?")
		}
		inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, ok := actorFromBus(a, r.Context())
			if !ok {
				http.Error(w, "unauthenticated", http.StatusUnauthorized)
				return
			}
			if !actor.Superuser && !usersLib.Allowed(a, allow, actor.Role) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			handle(a, w, r)
		})
		return guard(a, inner), nil
	}
}

func routePath(app *core.App, name string, values ...string) string {
	return financecommon.RoutePath(app, routeOwner, name, values...)
}
