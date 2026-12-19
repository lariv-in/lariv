package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

func poolFromBus(app *core.App) (*pgxpool.Pool, error) {
	if app == nil {
		return nil, errors.New("app is nil")
	}
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		return nil, errors.New("db.pg not found on bus")
	}
	return pool, nil
}

func formatID(id int64) string {
	return strconv.FormatInt(id, 10)
}

func parsePositiveInt64(raw string) int64 {
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || v <= 0 {
		return 0
	}
	return v
}

// parsePositiveIDList splits a comma-separated list into unique positive IDs while
// preserving first-seen order and discarding blanks, zero, negative, or non-numeric entries.
func parsePositiveIDList(raw string) []int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	seen := map[int64]struct{}{}
	var out []int64
	for _, part := range strings.Split(raw, ",") {
		id := parsePositiveInt64(part)
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func listDocumentsForTransaction(ctx context.Context, pool *pgxpool.Pool, txID int64) ([]LinkedRecord, error) {
	if pool == nil || txID <= 0 {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
		SELECT d.id, d.document_number, COALESCE(d.name, '')
		FROM finance_transaction_documents.transaction_documents td
		JOIN documents.documents d ON d.id = td.document_id
		WHERE td.custom_source_doc_id = $1
		ORDER BY td.id ASC`, txID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LinkedRecord
	for rows.Next() {
		var id int64
		var num, name string
		if err := rows.Scan(&id, &num, &name); err != nil {
			return nil, err
		}
		label := num
		if strings.TrimSpace(name) != "" {
			label = fmt.Sprintf("%s — %s", num, name)
		}
		out = append(out, LinkedRecord{
			ID:    id,
			Label: label,
			Sub:   name,
			Href:  "/dashboard/documents/" + formatID(id),
		})
	}
	return out, rows.Err()
}

// replaceTransactionDocumentsTx reconciles a transaction's linked documents inside tx
// by replacing all existing join rows for txID with the deduplicated docIDs.
func replaceTransactionDocumentsTx(ctx context.Context, tx pgx.Tx, txID int64, docIDs []int64) error {
	if _, err := tx.Exec(ctx, `DELETE FROM finance_transaction_documents.transaction_documents WHERE custom_source_doc_id = $1`, txID); err != nil {
		return err
	}
	for _, docID := range docIDs {
		if docID <= 0 {
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO finance_transaction_documents.transaction_documents (created_at, updated_at, custom_source_doc_id, document_id)
			VALUES (now(), now(), $1, $2)
			ON CONFLICT (custom_source_doc_id, document_id) DO NOTHING`, txID, docID); err != nil {
			return err
		}
	}
	return nil
}

func listTransactionsForDocument(ctx context.Context, pool *pgxpool.Pool, docID int64) ([]LinkedRecord, error) {
	if pool == nil || docID <= 0 {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
		SELECT c.id, c.title
		FROM finance_transaction_documents.transaction_documents td
		JOIN finance_accounts.custom_source_docs c ON c.id = td.custom_source_doc_id
		WHERE td.document_id = $1
		ORDER BY td.id ASC`, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LinkedRecord
	for rows.Next() {
		var id int64
		var title string
		if err := rows.Scan(&id, &title); err != nil {
			return nil, err
		}
		out = append(out, LinkedRecord{
			ID:    id,
			Label: title,
			Href:  "/dashboard/finance/custom-source-docs/" + formatID(id),
		})
	}
	return out, rows.Err()
}

func getDocumentTemplateForTxTemplate(ctx context.Context, pool *pgxpool.Pool, txTplID int64) (*LinkedRecord, error) {
	if pool == nil || txTplID <= 0 {
		return nil, nil
	}
	var docTplID int64
	var name string
	err := pool.QueryRow(ctx, `
		SELECT dt.id, dt.name
		FROM finance_transaction_documents.transaction_template_document_templates link
		JOIN documents.document_templates dt ON dt.id = link.document_template_id
		WHERE link.custom_source_doc_template_id = $1`, txTplID).Scan(&docTplID, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &LinkedRecord{
		ID:    docTplID,
		Label: name,
		Href:  "/dashboard/document-templates/" + formatID(docTplID),
	}, nil
}

// setTransactionTemplateDocumentTemplateTx upserts the single document template link for
// txTplID, or deletes the link when docTplID <= 0.
func setTransactionTemplateDocumentTemplateTx(ctx context.Context, tx pgx.Tx, txTplID, docTplID int64) error {
	if docTplID <= 0 {
		_, err := tx.Exec(ctx, `
			DELETE FROM finance_transaction_documents.transaction_template_document_templates
			WHERE custom_source_doc_template_id = $1`, txTplID)
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO finance_transaction_documents.transaction_template_document_templates
			(created_at, updated_at, custom_source_doc_template_id, document_template_id)
		VALUES (now(), now(), $1, $2)
		ON CONFLICT (custom_source_doc_template_id)
		DO UPDATE SET updated_at = now(), document_template_id = EXCLUDED.document_template_id`,
		txTplID, docTplID)
	return err
}

func listTxTemplatesForDocumentTemplate(ctx context.Context, pool *pgxpool.Pool, docTplID int64) ([]LinkedRecord, error) {
	if pool == nil || docTplID <= 0 {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
		SELECT t.id, t.name, COALESCE(t.remarks, '')
		FROM finance_transaction_documents.transaction_template_document_templates link
		JOIN finance_accounts.custom_source_doc_templates t ON t.id = link.custom_source_doc_template_id
		WHERE link.document_template_id = $1
		ORDER BY link.id ASC`, docTplID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LinkedRecord
	for rows.Next() {
		var id int64
		var name, remarks string
		if err := rows.Scan(&id, &name, &remarks); err != nil {
			return nil, err
		}
		out = append(out, LinkedRecord{
			ID:    id,
			Label: name,
			Sub:   remarks,
			Href:  "/dashboard/finance/transaction-templates/" + formatID(id),
		})
	}
	return out, rows.Err()
}

// buildLuaVarPrefix builds `local <var name> = <var value>` lines from a Transaction Template's variables JSON.
func buildLuaVarPrefix(varsJSON string) string {
	raw := strings.TrimSpace(varsJSON)
	if raw == "" || raw == "{}" {
		return ""
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &rawMap); err != nil || len(rawMap) == 0 {
		return ""
	}
	names := make([]string, 0, len(rawMap))
	for name := range rawMap {
		if strings.TrimSpace(name) != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		var def formula.VariableDef
		var asString string
		if err := json.Unmarshal(rawMap[name], &asString); err == nil {
			t, err := formula.ParseVariableType(asString)
			if err != nil {
				continue
			}
			def.Type = t
			def.AcceptedUnit = formula.DefaultUnit(t)
		} else if err := json.Unmarshal(rawMap[name], &def); err == nil {
			t, err := formula.ParseVariableType(string(def.Type))
			if err != nil {
				continue
			}
			def.Type = t
			if def.AcceptedUnit == "" {
				def.AcceptedUnit = formula.DefaultUnit(t)
			}
		} else {
			continue
		}
		val := defaultLuaValue(def.Type)
		if def.AcceptedUnit != "" && def.AcceptedUnit != "None" {
			fmt.Fprintf(&b, "local %s = %s -- %s (%s)\n", name, val, def.Type, def.AcceptedUnit)
		} else {
			fmt.Fprintf(&b, "local %s = %s\n", name, val)
		}
	}
	return b.String()
}

func defaultLuaValue(t formula.VariableType) string {
	switch t {
	case formula.TypeLength, formula.TypeWeight, formula.TypeDuration, formula.TypeQuantity, formula.TypeDecimal, formula.TypePercent:
		return "0"
	default:
		return "nil"
	}
}

// prependLuaVarsForDocumentTemplate collects default variable stubs from every
// transaction template linked to docTemplateID and prepends them to luaScript.
func prependLuaVarsForDocumentTemplate(ctx context.Context, pool *pgxpool.Pool, docTemplateID *int64, luaScript string) (string, error) {
	if pool == nil || docTemplateID == nil || *docTemplateID <= 0 {
		return luaScript, nil
	}
	rows, err := pool.Query(ctx, `
		SELECT t.variables
		FROM finance_transaction_documents.transaction_template_document_templates link
		JOIN finance_accounts.custom_source_doc_templates t ON t.id = link.custom_source_doc_template_id
		WHERE link.document_template_id = $1
		ORDER BY link.id ASC`, *docTemplateID)
	if err != nil {
		return luaScript, err
	}
	defer rows.Close()
	var prefixes []string
	for rows.Next() {
		var varsJSON string
		if err := rows.Scan(&varsJSON); err != nil {
			return luaScript, err
		}
		if p := buildLuaVarPrefix(varsJSON); p != "" {
			prefixes = append(prefixes, p)
		}
	}
	if err := rows.Err(); err != nil {
		return luaScript, err
	}
	if len(prefixes) == 0 {
		return luaScript, nil
	}
	return prependLuaPrefix(strings.Join(prefixes, ""), luaScript), nil
}

// buildLuaVarPrefixFromValues builds `local <var name> = <var value>` lines from concrete
// VariableValues. Each value is converted to the variable's accepted_unit in schema so that
// Lua variables match financecommon.EvaluateTemplateLines.
func buildLuaVarPrefixFromValues(schema formula.VariableSchema, vals formula.VariableValues) string {
	if len(schema) == 0 {
		return ""
	}
	names := make([]string, 0, len(schema))
	for name := range schema {
		if strings.TrimSpace(name) != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	var b strings.Builder
	for _, name := range names {
		def := schema[name]
		valStr := defaultLuaValue(def.Type)
		if m, ok := vals[name]; ok {
			if converted, err := m.Convert(def.AcceptedUnit); err == nil {
				valStr = converted.String()
			} else {
				valStr = m.Value.String()
			}
		}
		if def.AcceptedUnit != "" && def.AcceptedUnit != "None" {
			fmt.Fprintf(&b, "local %s = %s -- %s (%s)\n", name, valStr, def.Type, def.AcceptedUnit)
		} else {
			fmt.Fprintf(&b, "local %s = %s\n", name, valStr)
		}
	}
	return b.String()
}

// prependLuaPrefix joins prefix ahead of luaScript without leaving a trailing blank
// line when luaScript is empty.
func prependLuaPrefix(prefix, luaScript string) string {
	if prefix == "" {
		return luaScript
	}
	if strings.TrimSpace(luaScript) == "" {
		return strings.TrimRight(prefix, "\n")
	}
	return prefix + "\n" + luaScript
}

func linkTransactionDocument(ctx context.Context, pool *pgxpool.Pool, txID, docID int64) error {
	if pool == nil || txID <= 0 || docID <= 0 {
		return nil
	}
	_, err := pool.Exec(ctx, `
		INSERT INTO finance_transaction_documents.transaction_documents (created_at, updated_at, custom_source_doc_id, document_id)
		VALUES (now(), now(), $1, $2)
		ON CONFLICT (custom_source_doc_id, document_id) DO NOTHING`, txID, docID)
	return err
}

// encodeManyToManyItems serializes LinkedRecord values using the capitalized Key/Value
// shape expected by the lariv-input-many-to-many web component.
func encodeManyToManyItems(records []LinkedRecord) string {
	type item struct {
		Key   string `json:"Key"`
		Value string `json:"Value"`
	}
	items := make([]item, 0, len(records))
	for _, r := range records {
		items = append(items, item{
			Key:   formatID(r.ID),
			Value: r.Label,
		})
	}
	b, _ := json.Marshal(items)
	return string(b)
}
