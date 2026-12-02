package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

// JournalLineItem represents a journal entry line for <lariv-input-journal-lines>.
type JournalLineItem struct {
	AccountID      int64           `json:"account_id"`
	AccountDisplay string          `json:"account_display,omitempty"`
	Amount         formula.Decimal `json:"amount"`
}

// BuildJournalLinesJSON resolves display labels for journalID and items from finance_accounts
// and encodes items as JSON for <lariv-input-journal-lines>.
func BuildJournalLinesJSON(ctx context.Context, pool *pgxpool.Pool, journalID int64, items []JournalLineItem) (string, string, error) {
	var journalDisplay string
	if journalID > 0 {
		var code, name string
		if err := pool.QueryRow(ctx, `SELECT COALESCE(code, ''), COALESCE(name, '') FROM finance_accounts.journals WHERE id = $1`, journalID).Scan(&code, &name); err == nil {
			journalDisplay = strings.TrimSpace(strings.TrimSpace(code + " " + name))
		}
	}

	acctNames := make(map[int64]string)
	if len(items) > 0 {
		ids := make([]int64, 0, len(items))
		seen := make(map[int64]bool, len(items))
		for _, it := range items {
			if it.AccountID > 0 && !seen[it.AccountID] {
				seen[it.AccountID] = true
				ids = append(ids, it.AccountID)
			}
		}
		if len(ids) > 0 {
			rows, err := pool.Query(ctx, `SELECT id, COALESCE(code, ''), COALESCE(name, '') FROM finance_accounts.accounts WHERE id = ANY($1)`, ids)
			if err == nil {
				defer rows.Close()
				for rows.Next() {
					var id int64
					var code, name string
					if err := rows.Scan(&id, &code, &name); err == nil {
						acctNames[id] = strings.TrimSpace(code + " " + name)
					}
				}
			}
		}
	}

	out := make([]JournalLineItem, 0, len(items))
	for _, it := range items {
		disp := it.AccountDisplay
		if disp == "" {
			disp = acctNames[it.AccountID]
		}
		if disp == "" && it.AccountID > 0 {
			disp = fmt.Sprintf("Account #%d", it.AccountID)
		}
		out = append(out, JournalLineItem{
			AccountID:      it.AccountID,
			AccountDisplay: disp,
			Amount:         it.Amount,
		})
	}
	b, err := json.Marshal(out)
	if err != nil {
		return journalDisplay, "[]", err
	}
	return journalDisplay, string(b), nil
}

// ResolveJournalLinesJSON returns raw journal lines JSON (as submitted by
// <lariv-input-journal-lines>) with every account's display label filled in, so a
// form re-rendered with it shows account codes and names instead of bare ids.
// raw is returned unchanged when it cannot be parsed.
func ResolveJournalLinesJSON(ctx context.Context, pool *pgxpool.Pool, raw string) string {
	var items []JournalLineItem
	if err := json.Unmarshal([]byte(raw), &items); err != nil || len(items) == 0 {
		return raw
	}
	_, resolved, err := BuildJournalLinesJSON(ctx, pool, 0, items)
	if err != nil {
		return raw
	}
	return resolved
}

// ParsePostJEInput parses journal_id, datetime, and lines JSON from a posting form submission.
func ParsePostJEInput(r *http.Request) (journalID int64, dt time.Time, items []JournalLineItem, rawLines string, err error) {
	_ = ParseRequestForm(r)
	jid, _ := strconv.ParseInt(strings.TrimSpace(r.FormValue("journal_id")), 10, 64)
	dtStr := strings.TrimSpace(r.FormValue("datetime"))
	rawLines = strings.TrimSpace(r.FormValue("lines"))
	if rawLines == "" {
		rawLines = "[]"
	}
	if jid <= 0 {
		return 0, time.Time{}, nil, rawLines, errors.New("journal is required")
	}
	parsedDT, err := ParseDatetime(dtStr, usersLib.LocationFromContext(r.Context()))
	if err != nil {
		return jid, time.Time{}, nil, rawLines, errors.New("posting date & time must be valid")
	}
	if err := json.Unmarshal([]byte(rawLines), &items); err != nil {
		return jid, parsedDT, nil, rawLines, fmt.Errorf("invalid journal lines: %w", err)
	}
	if len(items) == 0 {
		return jid, parsedDT, nil, rawLines, errors.New("at least one journal line is required")
	}
	return jid, parsedDT, items, rawLines, nil
}
