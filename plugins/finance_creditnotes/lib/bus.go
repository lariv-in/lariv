// Package lib implements the lariv.finance_creditnotes plugin: credit note
// persistence, reversing journal entry creation and regeneration, deletion
// hooks, Accounting sidebar and preferences add-ons, guarded read-only HTTP
// routes, and HTML fragments.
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
	// busNamespace prefixes app-bus keys owned by lariv.finance_creditnotes.
	busNamespace = "finance_creditnotes"
	// CreditNoteSourceDocType identifies credit note source documents in lariv.finance_accounts.
	CreditNoteSourceDocType = "p_finance_creditnotes.CreditNote"
	// defaultCreditNoteNumFmt is the fallback number template when preferences are unset or blank.
	defaultCreditNoteNumFmt = "CN/{{FISCAL_CODE}}/{{POSTED_SEQ}}"
)

// currentUserFunc matches the unnamed signature published at users.current_user.
type currentUserFunc = func(context.Context) (int64, string, bool, bool)

// actorFromBus reads the effective authenticated actor from users.current_user.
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

// CreateCreditNoteInput holds parameters to create a credit note and its reversing journal entry.
type CreateCreditNoteInput struct {
	// Datetime is the effective timestamp for both the credit note and its reversing journal entry.
	Datetime time.Time
	// Reason is an optional explanation; blank values are stored as NULL.
	Reason string
	// OriginalNoteNumber optionally records the referenced source document number; blank values are stored as NULL.
	OriginalNoteNumber string
	// OriginalNoteDate optionally records the date of the referenced original note.
	OriginalNoteDate *time.Time
	// ReversedJournalEntryID identifies the existing journal entry being reversed.
	ReversedJournalEntryID int64
	// OverrideLines optionally overrides the generated reversing journal lines at creation time.
	OverrideLines []financeaccounts.JournalLineSpec
}

// CreateCreditNoteFunc is published at finance_creditnotes.services.create_credit_note.
// It inserts the source document link, reversing journal entry, and credit note row inside tx,
// returning the new credit note ID and formatted credit note number.
type CreateCreditNoteFunc = func(ctx context.Context, tx pgx.Tx, in CreateCreditNoteInput) (int64, string, error)

// BeforeDeleteCreditNoteHook runs inside the credit note deletion transaction before
// deleting the finance_creditnotes.credit_notes row.
type BeforeDeleteCreditNoteHook = func(ctx context.Context, tx pgx.Tx, creditNoteID int64) error

// collectBeforeDeleteHooks returns non-nil hooks registered under finance_creditnotes.before_delete_hooks.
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

// collectPreviewDeleteHooks returns non-nil hooks registered under finance_creditnotes.preview_delete_hooks.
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
