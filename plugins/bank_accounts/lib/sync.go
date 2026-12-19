package lib

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

const (
	githubLatestURL = "https://api.github.com/repos/razorpay/ifsc/releases/latest"
	syncUserAgent   = "lariv-bank-accounts/0.1"
	upsertBatchSize = 1000
	syncInterval    = 24 * time.Hour
	// retryAfterFailure is how long the syncer waits after a failed attempt.
	retryAfterFailure = time.Hour
)

// bankMeta is the per-bank-code metadata from the Razorpay banks.json asset.
type bankMeta struct {
	ACHCredit bool
	ACHDebit  bool
	APBS      bool
	NACHDebit bool
	BankType  *string
}

type banksJSONEntry struct {
	ACHCredit bool   `json:"ach_credit"`
	ACHDebit  bool   `json:"ach_debit"`
	APBS      bool   `json:"apbs"`
	NACHDebit bool   `json:"nach_debit"`
	Type      string `json:"type"`
}

func optCell(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func parseBoolCell(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "1", "yes", "y":
		return true
	}
	return false
}

// bankCodeForIFSC resolves the bank code from an IFSC, honouring Razorpay sublets.
func bankCodeForIFSC(ifsc string, sublets map[string]string) string {
	if code, ok := sublets[ifsc]; ok {
		return code
	}
	runes := []rune(ifsc)
	if len(runes) > 4 {
		runes = runes[:4]
	}
	return string(runes)
}

// joinBranchRow joins one IFSC.csv row with banks.json and sublet.json metadata.
// It returns false when the row has no IFSC.
func joinBranchRow(csvRow map[string]string, banks map[string]bankMeta, sublets map[string]string) (Bank, bool) {
	ifscPtr := optCell(csvRow["IFSC"])
	if ifscPtr == nil {
		return Bank{}, false
	}
	ifsc := *ifscPtr
	code := bankCodeForIFSC(ifsc, sublets)
	meta := banks[code]
	return Bank{
		BankName:   optCell(csvRow["BANK"]),
		BankCode:   code,
		IFSC:       ifsc,
		BranchName: optCell(csvRow["BRANCH"]),
		Center:     optCell(csvRow["CENTRE"]),
		District:   optCell(csvRow["DISTRICT"]),
		State:      optCell(csvRow["STATE"]),
		Address:    optCell(csvRow["ADDRESS"]),
		Contact:    optCell(csvRow["CONTACT"]),
		IMPS:       parseBoolCell(csvRow["IMPS"]),
		RTGS:       parseBoolCell(csvRow["RTGS"]),
		City:       optCell(csvRow["CITY"]),
		ISO3166:    optCell(csvRow["ISO3166"]),
		NEFT:       parseBoolCell(csvRow["NEFT"]),
		MICR:       optCell(csvRow["MICR"]),
		UPI:        parseBoolCell(csvRow["UPI"]),
		Swift:      optCell(csvRow["SWIFT"]),
		ACHCredit:  meta.ACHCredit,
		ACHDebit:   meta.ACHDebit,
		APBS:       meta.APBS,
		NACHDebit:  meta.NACHDebit,
		BankType:   meta.BankType,
	}, true
}

func parseBanksJSON(data []byte) (map[string]bankMeta, error) {
	var raw map[string]banksJSONEntry
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("banks.json: %w", err)
	}
	out := make(map[string]bankMeta, len(raw))
	for code, entry := range raw {
		out[code] = bankMeta{
			ACHCredit: entry.ACHCredit,
			ACHDebit:  entry.ACHDebit,
			APBS:      entry.APBS,
			NACHDebit: entry.NACHDebit,
			BankType:  optCell(entry.Type),
		}
	}
	return out, nil
}

func parseSubletJSON(data []byte) (map[string]string, error) {
	var raw map[string]string
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("sublet.json: %w", err)
	}
	return raw, nil
}

// parseIFSCCSV parses IFSC.csv. Rows repeated for the same IFSC keep the last one.
func parseIFSCCSV(data []byte, banks map[string]bankMeta, sublets map[string]string) ([]Bank, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	headers, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("IFSC.csv headers: %w", err)
	}
	index := map[string]int{}
	for i, name := range headers {
		index[strings.TrimPrefix(strings.TrimSpace(name), "\ufeff")] = i
	}
	byIFSC := map[string]int{}
	var rows []Bank
	for line := 2; ; line++ {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("IFSC.csv row %d: %w", line, err)
		}
		cells := make(map[string]string, len(index))
		for name, i := range index {
			if i < len(record) {
				cells[name] = record[i]
			}
		}
		row, ok := joinBranchRow(cells, banks, sublets)
		if !ok {
			continue
		}
		if at, seen := byIFSC[row.IFSC]; seen {
			rows[at] = row
			continue
		}
		byIFSC[row.IFSC] = len(rows)
		rows = append(rows, row)
	}
	return rows, nil
}

var bankUpsertColumns = []string{
	"created_at", "updated_at", "bank_name", "bank_code", "ifsc", "branch_name", "center",
	"district", "state", "address", "contact", "imps", "rtgs", "city", "iso3166", "neft",
	"micr", "upi", "swift", "ach_credit", "ach_debit", "apbs", "nach_debit", "bank_type",
}

// upsertBanks inserts or updates banks keyed by ifsc, in batches.
func upsertBanks(ctx context.Context, pool *pgxpool.Pool, rows []Bank) error {
	now := time.Now().UTC()
	for start := 0; start < len(rows); start += upsertBatchSize {
		end := min(start+upsertBatchSize, len(rows))
		if err := upsertBankChunk(ctx, pool, rows[start:end], now); err != nil {
			return err
		}
	}
	return nil
}

func upsertBankChunk(ctx context.Context, pool *pgxpool.Pool, rows []Bank, now time.Time) error {
	if len(rows) == 0 {
		return nil
	}
	ncols := len(bankUpsertColumns)
	args := make([]any, 0, len(rows)*ncols)
	var values strings.Builder
	for i, b := range rows {
		if i > 0 {
			values.WriteString(", ")
		}
		values.WriteByte('(')
		for c := range ncols {
			if c > 0 {
				values.WriteString(", ")
			}
			values.WriteString("$" + strconv.Itoa(i*ncols+c+1))
		}
		values.WriteByte(')')
		args = append(args,
			now, now, b.BankName, b.BankCode, b.IFSC, b.BranchName, b.Center,
			b.District, b.State, b.Address, b.Contact, b.IMPS, b.RTGS, b.City, b.ISO3166, b.NEFT,
			b.MICR, b.UPI, b.Swift, b.ACHCredit, b.ACHDebit, b.APBS, b.NACHDebit, b.BankType,
		)
	}
	updates := make([]string, 0, ncols)
	for _, col := range bankUpsertColumns {
		if col == "created_at" || col == "ifsc" {
			continue
		}
		updates = append(updates, col+" = EXCLUDED."+col)
	}
	sql := "INSERT INTO bank_accounts.banks (" + strings.Join(bankUpsertColumns, ", ") + ") VALUES " +
		values.String() + " ON CONFLICT (ifsc) DO UPDATE SET " + strings.Join(updates, ", ")
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin bank upsert tx: %w", err)
	}
	defer tx.Rollback(ctx)
	// Disable transaction-local audit triggers so bulk IFSC directory syncs do not flood logging.logs.
	if _, err := tx.Exec(ctx, `SELECT set_config('app.audit_disabled', 'true', true)`); err != nil {
		return fmt.Errorf("disable audit for bank upsert: %w", err)
	}
	if _, err := tx.Exec(ctx, sql, args...); err != nil {
		return fmt.Errorf("upsert banks: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit bank upsert tx: %w", err)
	}
	return nil
}

func lastSyncSuccess(ctx context.Context, pool *pgxpool.Pool) (*time.Time, error) {
	var at time.Time
	err := pool.QueryRow(ctx, `SELECT last_success_at FROM bank_accounts.bank_directory_syncs WHERE id = 1`).Scan(&at)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &at, nil
}

func markSyncSuccess(ctx context.Context, pool *pgxpool.Pool, at time.Time) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT set_config('app.audit_disabled', 'true', true)`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO bank_accounts.bank_directory_syncs (id, last_success_at) VALUES (1, $1)
		ON CONFLICT (id) DO UPDATE SET last_success_at = EXCLUDED.last_success_at`, at); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func httpGetBytes(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", syncUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("GET %s: HTTP %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("GET %s body: %w", url, err)
	}
	return body, nil
}

func resolveLatestTag(ctx context.Context, client *http.Client) (string, error) {
	data, err := httpGetBytes(ctx, client, githubLatestURL)
	if err != nil {
		return "", err
	}
	var release struct {
		TagName string `json:"tag_name"`
	}
	if err := json.Unmarshal(data, &release); err != nil {
		return "", fmt.Errorf("release json: %w", err)
	}
	if strings.TrimSpace(release.TagName) == "" {
		return "", errors.New("release tag_name empty")
	}
	return release.TagName, nil
}

func assetURL(tag, name string) string {
	return "https://github.com/razorpay/ifsc/releases/download/" + tag + "/" + name
}

// syncDirectory downloads, joins and upserts the latest Razorpay IFSC release.
func syncDirectory(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	client := &http.Client{Timeout: 5 * time.Minute}
	tag, err := resolveLatestTag(ctx, client)
	if err != nil {
		return 0, err
	}
	log.Printf("bank_accounts: downloading Razorpay IFSC release %s", tag)

	banksBytes, err := httpGetBytes(ctx, client, assetURL(tag, "banks.json"))
	if err != nil {
		return 0, err
	}
	subletBytes, err := httpGetBytes(ctx, client, assetURL(tag, "sublet.json"))
	if err != nil {
		return 0, err
	}
	csvBytes, err := httpGetBytes(ctx, client, assetURL(tag, "IFSC.csv"))
	if err != nil {
		return 0, err
	}
	banks, err := parseBanksJSON(banksBytes)
	if err != nil {
		return 0, err
	}
	sublets, err := parseSubletJSON(subletBytes)
	if err != nil {
		return 0, err
	}
	rows, err := parseIFSCCSV(csvBytes, banks, sublets)
	if err != nil {
		return 0, err
	}
	if err := upsertBanks(ctx, pool, rows); err != nil {
		return 0, err
	}
	if err := markSyncSuccess(ctx, pool, time.Now().UTC()); err != nil {
		return 0, err
	}
	return len(rows), nil
}

// sleepUntilNextSync is how long to wait before the next sync attempt.
func sleepUntilNextSync(lastSuccess *time.Time, now time.Time) time.Duration {
	if lastSuccess == nil {
		return 0
	}
	due := lastSuccess.Add(syncInterval)
	if !due.After(now) {
		return 0
	}
	return due.Sub(now)
}

var syncStarted atomic.Bool

// installSync starts the daily directory syncer when the server starts (not on migrate or seed).
func installSync(app *core.App) {
	httplib.RegisterServeStartup(app, func(a *core.App) error {
		pool, err := poolFromBus(a)
		if err != nil {
			return err
		}
		if !syncStarted.CompareAndSwap(false, true) {
			return nil
		}
		go func() {
			for {
				ctx := context.Background()
				last, err := lastSyncSuccess(ctx, pool)
				if err != nil {
					log.Printf("bank_accounts: load directory sync state: %v", err)
					time.Sleep(retryAfterFailure)
					continue
				}
				if pause := sleepUntilNextSync(last, time.Now().UTC()); pause > 0 {
					time.Sleep(pause)
				}
				count, err := syncDirectory(ctx, pool)
				if err != nil {
					log.Printf("bank_accounts: bank directory sync failed: %v", err)
					time.Sleep(retryAfterFailure)
					continue
				}
				log.Printf("bank_accounts: bank directory sync complete (%d branches)", count)
			}
		}()
		return nil
	})
}
