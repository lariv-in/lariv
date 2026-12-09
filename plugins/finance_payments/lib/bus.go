package lib

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/lariv-in/lariv/core"
	financeaccounts "github.com/lariv-in/lariv/plugins/finance_accounts/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const (
	busNamespace         = "finance_payments"
	PaymentSourceDocType = "p_finance_payments.Payment"
	defaultPaymentNumFmt = "PAY/{{FISCAL_CODE}}/{{POSTED_SEQ}}"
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

// CreatePaymentInput holds parameters for creating a payment atomically.
type CreatePaymentInput struct {
	TransactingPartyID int64
	Amount             formula.Decimal
	Datetime           time.Time
	TaxIDs             []int64
	JournalID          int64
	JournalLines       []financeaccounts.JournalLineSpec
}

// CreatePaymentFunc is published at finance_payments.services.create_payment.
type CreatePaymentFunc = func(ctx context.Context, tx pgx.Tx, in CreatePaymentInput) (int64, string, error)

// SuggestPaymentLinesFunc is published at finance_payments.services.suggest_payment_lines.
type SuggestPaymentLinesFunc = func(ctx context.Context, amount formula.Decimal, taxIDs []int64) (int64, []financeaccounts.JournalLineSpec, error)

// PaymentRecord is a summary row for customer/invoice queries.
type PaymentRecord struct {
	ID                 int64
	Number             string
	TransactingPartyID int64
	Amount             formula.Decimal
	Datetime           time.Time
	JournalEntryID     int64
}

// GetPaymentFunc is published at finance_payments.services.get_payment.
type GetPaymentFunc = func(ctx context.Context, id int64) (PaymentRecord, error)

// ListCustomerPaymentsFunc is published at finance_payments.services.list_customer_payments.
type ListCustomerPaymentsFunc = func(ctx context.Context, customerID int64, limit int) ([]PaymentRecord, error)

// BeforeDeletePaymentHook runs inside the payment deletion transaction before
// deleting the finance_payments.payments row.
type BeforeDeletePaymentHook = func(ctx context.Context, tx pgx.Tx, paymentID int64) error

func collectBeforeDeleteHooks(app *core.App) []BeforeDeletePaymentHook {
	m, ok := app.GetItem[*map[string]any](busNamespace, "before_delete_hooks")
	if !ok || m == nil {
		return nil
	}
	var hooks []BeforeDeletePaymentHook
	for _, v := range *m {
		if h, ok := v.(BeforeDeletePaymentHook); ok && h != nil {
			hooks = append(hooks, h)
		}
	}
	return hooks
}

// PreviewDeletePaymentHook returns dependent records that will be deleted or
// unlinked when the payment is deleted.
type PreviewDeletePaymentHook = func(ctx context.Context, paymentID int64) ([]financeaccounts.DependentDoc, error)

func collectPreviewDeleteHooks(app *core.App) []PreviewDeletePaymentHook {
	m, ok := app.GetItem[*map[string]any](busNamespace, "preview_delete_hooks")
	if !ok || m == nil {
		return nil
	}
	var hooks []PreviewDeletePaymentHook
	for _, v := range *m {
		if h, ok := v.(PreviewDeletePaymentHook); ok && h != nil {
			hooks = append(hooks, h)
		}
	}
	return hooks
}
