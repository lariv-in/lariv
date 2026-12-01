package lib

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// FormatBankAccountLabel formats a bank account's name, account number, and bank name for display.
func FormatBankAccountLabel(name, accountNumber, bank string) string {
	name = strings.TrimSpace(name)
	accountNumber = strings.TrimSpace(accountNumber)
	bank = strings.TrimSpace(bank)
	if name == "" && accountNumber == "" {
		return bank
	}
	if bank != "" && accountNumber != "" {
		return fmt.Sprintf("%s — %s (%s)", name, bank, accountNumber)
	}
	if accountNumber != "" {
		return fmt.Sprintf("%s (%s)", name, accountNumber)
	}
	return name
}

// BankAccountLabel loads a bank account's display label from bank_accounts.bank_accounts by ID.
func BankAccountLabel(ctx context.Context, db interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, id int64) string {
	if id <= 0 || db == nil {
		return ""
	}
	var name, acctNum, bank string
	if err := db.QueryRow(ctx, `SELECT COALESCE(ba.name, ''), COALESCE(ba.account_number, ''), COALESCE(bk.bank_name, '')
		FROM bank_accounts.bank_accounts ba
		LEFT JOIN bank_accounts.banks bk ON bk.ifsc = ba.ifsc_code
		WHERE ba.id = $1`, id).
		Scan(&name, &acctNum, &bank); err != nil {
		return ""
	}
	return FormatBankAccountLabel(name, acctNum, bank)
}
