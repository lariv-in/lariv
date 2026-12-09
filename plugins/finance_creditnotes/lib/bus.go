package lib

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const (
	busNamespace            = "finance_creditnotes"
	CreditNoteSourceDocType = "p_finance_creditnotes.CreditNote"
	defaultCreditNoteNumFmt = "CN/{{FISCAL_CODE}}/{{POSTED_SEQ}}"
)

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

// CreateCreditNoteInput holds parameters to create a credit note + reversing journal entry.
type CreateCreditNoteInput struct {
	Datetime               time.Time
	Reason                 string
	OriginalNoteNumber     string
	OriginalNoteDate       *time.Time
	ReversedJournalEntryID int64
	OverrideLines          []financeaccounts.JournalLineSpec
}

// CreateCreditNoteFunc is published at finance_creditnotes.services.create_credit_note.
type CreateCreditNoteFunc = func(ctx context.Context, tx pgx.Tx, in CreateCreditNoteInput) (int64, string, error)

// BeforeDeleteCreditNoteHook runs inside the credit note deletion transaction before
// deleting the finance_creditnotes.credit_notes row.
type BeforeDeleteCreditNoteHook = func(ctx context.Context, tx pgx.Tx, creditNoteID int64) error

func collectBeforeDeleteHooks(app *core.App) []BeforeDeleteCreditNoteHook {
	m, ok := app.GetItem[*map[string]any](busNamespace, "before_delete_hooks")
	if !ok || m == nil {
		return nil
	}
	var hooks []BeforeDeleteCreditNoteHook
	for _, v := range *m {
		if h, ok := v.(BeforeDeleteCreditNoteHook); ok && h != nil {
			hooks = append(hooks, h)
		}
	}
	return hooks
}

// PreviewDeleteCreditNoteHook returns dependent records that will be deleted or
// unlinked when the credit note is deleted.
type PreviewDeleteCreditNoteHook = func(ctx context.Context, creditNoteID int64) ([]financeaccounts.DependentDoc, error)

func collectPreviewDeleteHooks(app *core.App) []PreviewDeleteCreditNoteHook {
	m, ok := app.GetItem[*map[string]any](busNamespace, "preview_delete_hooks")
	if !ok || m == nil {
		return nil
	}
	var hooks []PreviewDeleteCreditNoteHook
	for _, v := range *m {
		if h, ok := v.(PreviewDeleteCreditNoteHook); ok && h != nil {
			hooks = append(hooks, h)
		}
	}
	return hooks
}
