package lib

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

type dbQuerier interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, arguments ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, arguments ...any) pgx.Row
}

// DefaultTagColor is the fallback hex color used when a tag color is omitted or random selection fails.
const DefaultTagColor = "#6366f1"

var tagColorPalette = []string{
	"#ef4444", "#f97316", "#f59e0b", "#84cc16", "#22c55e", "#14b8a6",
	"#06b6d4", "#3b82f6", "#6366f1", "#8b5cf6", "#a855f7", "#ec4899",
}

// RandomTagColor picks a random hex color from the tag palette.
func RandomTagColor() string {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(len(tagColorPalette))))
	if err != nil {
		return DefaultTagColor
	}
	return tagColorPalette[n.Int64()]
}

// ParseTagColor normalizes a 6-digit hex color to lowercase #rrggbb.
func ParseTagColor(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	hex := strings.TrimPrefix(trimmed, "#")
	if len(hex) != 6 {
		return "", false
	}
	for i := 0; i < len(hex); i++ {
		c := hex[i]
		isDigit := c >= '0' && c <= '9'
		isLower := c >= 'a' && c <= 'f'
		isUpper := c >= 'A' && c <= 'F'
		if !isDigit && !isLower && !isUpper {
			return "", false
		}
	}
	return "#" + strings.ToLower(hex), true
}

func appendLeadTimelineTx(ctx context.Context, q dbQuerier, leadID int64, content string) error {
	_, err := q.Exec(ctx,
		`INSERT INTO crm.lead_timelines (created_at, content, lead_id) VALUES ($1, $2, $3)`,
		time.Now().UTC(), content, leadID,
	)
	return err
}

// syncLeadTagsTx replaces all tag links for leadID, deduplicating and sorting IDs so inserts occur deterministically.
func syncLeadTagsTx(ctx context.Context, q dbQuerier, leadID int64, tagIDs []int64) error {
	if _, err := q.Exec(ctx, `DELETE FROM crm.lead_tag_links WHERE lead_id = $1`, leadID); err != nil {
		return err
	}
	seen := make(map[int64]struct{}, len(tagIDs))
	unique := make([]int64, 0, len(tagIDs))
	for _, id := range tagIDs {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		unique = append(unique, id)
	}
	slices.Sort(unique)
	for _, tagID := range unique {
		if _, err := q.Exec(ctx,
			`INSERT INTO crm.lead_tag_links (lead_id, lead_tag_id) VALUES ($1, $2)`,
			leadID, tagID,
		); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23503" {
				return ValidationError{Message: fmt.Sprintf("lead tag %d not found", tagID)}
			}
			return err
		}
	}
	return nil
}

func createLead(ctx context.Context, pool *pgxpool.Pool, input LeadWrite) (int64, error) {
	if input.TransactingPartyID <= 0 {
		return 0, ValidationError{Message: "transacting party is required"}
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := time.Now().UTC()
	var id int64
	err = tx.QueryRow(ctx,
		`INSERT INTO crm.leads (created_at, updated_at, transacting_party_id, source, notes, assigned_to_id, order_expected_date)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 RETURNING id`,
		now, now, input.TransactingPartyID, input.Source, input.Notes, input.AssignedToID, input.OrderExpectedDate,
	).Scan(&id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return 0, ValidationError{Message: "invalid customer or salesperson"}
		}
		return 0, err
	}
	if err := syncLeadTagsTx(ctx, tx, id, input.TagIDs); err != nil {
		return 0, err
	}
	if err := appendLeadTimelineTx(ctx, tx, id, "Lead created"); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return id, nil
}

func updateLead(ctx context.Context, pool *pgxpool.Pool, leadID int64, input LeadWrite) (int64, error) {
	if leadID <= 0 {
		return 0, ValidationError{Message: "invalid lead id"}
	}
	if input.TransactingPartyID <= 0 {
		return 0, ValidationError{Message: "transacting party is required"}
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	now := time.Now().UTC()
	tag, err := tx.Exec(ctx,
		`UPDATE crm.leads
		 SET updated_at = $1, transacting_party_id = $2, source = $3, notes = $4, assigned_to_id = $5, order_expected_date = $6
		 WHERE id = $7`,
		now, input.TransactingPartyID, input.Source, input.Notes, input.AssignedToID, input.OrderExpectedDate, leadID,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return 0, ValidationError{Message: "invalid customer or salesperson"}
		}
		return 0, err
	}
	if tag.RowsAffected() == 0 {
		return 0, NotFoundError{Message: "lead not found"}
	}
	if input.ReplaceTags {
		if err := syncLeadTagsTx(ctx, tx, leadID, input.TagIDs); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return leadID, nil
}

func deleteLead(ctx context.Context, pool *pgxpool.Pool, leadID int64) error {
	if leadID <= 0 {
		return ValidationError{Message: "invalid lead id"}
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var isConverted, isFailed bool
	err = tx.QueryRow(ctx,
		`SELECT
			EXISTS(SELECT 1 FROM crm.converted_leads WHERE lead_id = $1),
			EXISTS(SELECT 1 FROM crm.failed_leads WHERE lead_id = $1)`,
		leadID,
	).Scan(&isConverted, &isFailed)
	if err != nil {
		return err
	}
	if isConverted {
		return ConflictError{Message: "lead is converted and cannot be changed"}
	}
	if isFailed {
		return ConflictError{Message: "lead is failed and cannot be changed"}
	}
	tag, err := tx.Exec(ctx, `DELETE FROM crm.leads WHERE id = $1`, leadID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: "lead not found or not active"}
	}
	return tx.Commit(ctx)
}

func convertLead(ctx context.Context, pool *pgxpool.Pool, leadID int64) (int64, error) {
	if leadID <= 0 {
		return 0, ValidationError{Message: "invalid lead id"}
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var customerID int64
	var isConverted, isFailed bool
	err = tx.QueryRow(ctx,
		`SELECT l.transacting_party_id,
			EXISTS(SELECT 1 FROM crm.converted_leads c WHERE c.lead_id = l.id),
			EXISTS(SELECT 1 FROM crm.failed_leads f WHERE f.lead_id = l.id)
		 FROM crm.leads l WHERE l.id = $1`,
		leadID,
	).Scan(&customerID, &isConverted, &isFailed)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, NotFoundError{Message: "lead not found or not active"}
	}
	if err != nil {
		return 0, err
	}
	if isConverted {
		return 0, ConflictError{Message: "lead is converted and cannot be changed"}
	}
	if isFailed {
		return 0, ConflictError{Message: "lead is failed and cannot be changed"}
	}
	if customerID <= 0 {
		return 0, ValidationError{Message: "transacting party is required to convert a lead"}
	}

	now := time.Now().UTC()
	var convertedID int64
	err = tx.QueryRow(ctx,
		`INSERT INTO crm.converted_leads (created_at, lead_id, converted_at, transacting_party_id)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id`,
		now, leadID, now, customerID,
	).Scan(&convertedID)
	if err != nil {
		return 0, err
	}
	if err := appendLeadTimelineTx(ctx, tx, leadID, "Lead converted"); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return convertedID, nil
}

// failLead transitions an active or converted lead to failed status. Converting back requires reactivateLead.
func failLead(ctx context.Context, pool *pgxpool.Pool, leadID int64, reason *string) (int64, error) {
	if leadID <= 0 {
		return 0, ValidationError{Message: "invalid lead id"}
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var customerID int64
	var isFailed bool
	err = tx.QueryRow(ctx,
		`SELECT l.transacting_party_id,
			EXISTS(SELECT 1 FROM crm.failed_leads f WHERE f.lead_id = l.id)
		 FROM crm.leads l WHERE l.id = $1`,
		leadID,
	).Scan(&customerID, &isFailed)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, NotFoundError{Message: "lead not found"}
	}
	if err != nil {
		return 0, err
	}
	if isFailed {
		return 0, ConflictError{Message: "lead is already failed"}
	}
	if customerID <= 0 {
		return 0, ValidationError{Message: "transacting party is required to fail a lead"}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM crm.converted_leads WHERE lead_id = $1`, leadID); err != nil {
		return 0, err
	}

	var cleanReason *string
	if reason != nil {
		if trimmed := strings.TrimSpace(*reason); trimmed != "" {
			cleanReason = &trimmed
		}
	}

	now := time.Now().UTC()
	var failedID int64
	err = tx.QueryRow(ctx,
		`INSERT INTO crm.failed_leads (created_at, lead_id, failed_at, reason, transacting_party_id)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING id`,
		now, leadID, now, cleanReason, customerID,
	).Scan(&failedID)
	if err != nil {
		return 0, err
	}

	timelineMsg := "Lead marked failed"
	if cleanReason != nil {
		timelineMsg = "Lead marked failed: " + *cleanReason
	}
	if err := appendLeadTimelineTx(ctx, tx, leadID, timelineMsg); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return failedID, nil
}

// reactivateLead deletes a lead's failed_leads row (checked first) or converted_leads row to return it to active.
func reactivateLead(ctx context.Context, pool *pgxpool.Pool, leadID int64) error {
	if leadID <= 0 {
		return ValidationError{Message: "invalid lead id"}
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM crm.leads WHERE id = $1)`, leadID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return NotFoundError{Message: "lead not found"}
	}

	fTag, err := tx.Exec(ctx, `DELETE FROM crm.failed_leads WHERE lead_id = $1`, leadID)
	if err != nil {
		return err
	}
	if fTag.RowsAffected() > 0 {
		if err := appendLeadTimelineTx(ctx, tx, leadID, "Lead reactivated"); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}

	cTag, err := tx.Exec(ctx, `DELETE FROM crm.converted_leads WHERE lead_id = $1`, leadID)
	if err != nil {
		return err
	}
	if cTag.RowsAffected() > 0 {
		if err := appendLeadTimelineTx(ctx, tx, leadID, "Lead made active again"); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}

	return ConflictError{Message: "lead is already active"}
}

func updateFailedReason(ctx context.Context, pool *pgxpool.Pool, leadID int64, reason *string) error {
	var cleanReason *string
	if reason != nil {
		if trimmed := strings.TrimSpace(*reason); trimmed != "" {
			cleanReason = &trimmed
		}
	}
	tag, err := pool.Exec(ctx, `UPDATE crm.failed_leads SET reason = $1 WHERE lead_id = $2`, cleanReason, leadID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: "failed lead not found"}
	}
	return nil
}

func loadTagsForLead(ctx context.Context, q dbQuerier, leadID int64) ([]LeadTag, error) {
	rows, err := q.Query(ctx,
		`SELECT t.id, t.created_at, t.updated_at, t.name, t.color
		 FROM crm.lead_tags t
		 INNER JOIN crm.lead_tag_links l ON l.lead_tag_id = t.id
		 WHERE l.lead_id = $1
		 ORDER BY t.name ASC, t.id ASC`,
		leadID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tags []LeadTag
	for rows.Next() {
		var t LeadTag
		if err := rows.Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt, &t.Name, &t.Color); err != nil {
			return nil, err
		}
		tags = append(tags, t)
	}
	return tags, rows.Err()
}

func lookupUserNames(ctx context.Context, q dbQuerier, ids []int64) map[int64]string {
	result := make(map[int64]string)
	if len(ids) == 0 {
		return result
	}
	rows, err := q.Query(ctx, `SELECT id, name FROM users.users WHERE id = ANY($1)`, ids)
	if err != nil {
		return result
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err == nil {
			result[id] = name
		}
	}
	return result
}

func userExists(ctx context.Context, q dbQuerier, userID int64) bool {
	if userID <= 0 {
		return false
	}
	var ok bool
	_ = q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users.users WHERE id = $1)`, userID).Scan(&ok)
	return ok
}

func getLeadRecord(app *core.App, ctx context.Context, pool *pgxpool.Pool, leadID int64) (LeadRecord, error) {
	if leadID <= 0 {
		return LeadRecord{}, ValidationError{Message: "invalid lead id"}
	}
	var rec LeadRecord
	var convID *int64
	var convAt *time.Time
	var failID *int64
	var failAt *time.Time
	var failReason *string

	err := pool.QueryRow(ctx,
		`SELECT l.id, l.created_at, l.updated_at, l.transacting_party_id, l.source, l.notes, l.assigned_to_id, l.order_expected_date,
			c.id, c.converted_at,
			f.id, f.failed_at, f.reason
		 FROM crm.leads l
		 LEFT JOIN crm.converted_leads c ON c.lead_id = l.id
		 LEFT JOIN crm.failed_leads f ON f.lead_id = l.id
		 WHERE l.id = $1`,
		leadID,
	).Scan(
		&rec.ID, &rec.CreatedAt, &rec.UpdatedAt, &rec.TransactingPartyID, &rec.Source, &rec.Notes, &rec.AssignedToID, &rec.OrderExpectedDate,
		&convID, &convAt,
		&failID, &failAt, &failReason,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return LeadRecord{}, NotFoundError{Message: "lead not found"}
	}
	if err != nil {
		return LeadRecord{}, err
	}

	switch {
	case convID != nil:
		rec.Status = LeadStatusConverted
		rec.ConvertedID = *convID
		rec.ConvertedAt = convAt
	case failID != nil:
		rec.Status = LeadStatusFailed
		rec.FailedID = *failID
		rec.FailedAt = failAt
		if failReason != nil {
			rec.FailedReason = *failReason
		}
	default:
		rec.Status = LeadStatusActive
	}

	if cust, err := getCustomerFromBus(app, ctx, rec.TransactingPartyID); err == nil {
		rec.DisplayName = cust.Name
		rec.TransactingPartyHref = cust.Href
		if cust.CompanyID != nil {
			rec.CompanyID = *cust.CompanyID
			rec.CompanyName = companyDisplayLabelFromBus(app, ctx, *cust.CompanyID)
		}
	}
	if rec.DisplayName == "" {
		rec.DisplayName = fmt.Sprintf("Lead #%d", rec.ID)
	}

	if rec.AssignedToID != nil && *rec.AssignedToID > 0 {
		names := lookupUserNames(ctx, pool, []int64{*rec.AssignedToID})
		rec.AssignedToName = names[*rec.AssignedToID]
	}

	tags, err := loadTagsForLead(ctx, pool, rec.ID)
	if err != nil {
		return LeadRecord{}, err
	}
	rec.Tags = tags
	rec.TagIDs = make([]int64, 0, len(tags))
	for _, t := range tags {
		rec.TagIDs = append(rec.TagIDs, t.ID)
	}
	return rec, nil
}

func resolveLeadIDByConvertedID(ctx context.Context, pool *pgxpool.Pool, convertedID int64) (int64, error) {
	var leadID int64
	err := pool.QueryRow(ctx, `SELECT lead_id FROM crm.converted_leads WHERE id = $1`, convertedID).Scan(&leadID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, NotFoundError{Message: "converted lead not found"}
	}
	return leadID, err
}

func resolveLeadIDByFailedID(ctx context.Context, pool *pgxpool.Pool, failedID int64) (int64, error) {
	var leadID int64
	err := pool.QueryRow(ctx, `SELECT lead_id FROM crm.failed_leads WHERE id = $1`, failedID).Scan(&leadID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, NotFoundError{Message: "failed lead not found"}
	}
	return leadID, err
}

func leadOrderByClause(sort string) string {
	trimmed := strings.TrimSpace(sort)
	desc := strings.HasPrefix(trimmed, "-")
	key := strings.TrimPrefix(trimmed, "-")
	switch {
	case strings.EqualFold(key, "Name"):
		if desc {
			return "COALESCE(ct.name, co.name, '') DESC, l.id DESC"
		}
		return "COALESCE(ct.name, co.name, '') ASC, l.id ASC"
	case strings.EqualFold(key, "Company"):
		if desc {
			return "COALESCE(co.name, ct_co.name, '') DESC, l.id DESC"
		}
		return "COALESCE(co.name, ct_co.name, '') ASC, l.id ASC"
	case strings.EqualFold(key, "Email"):
		if desc {
			return "COALESCE(ct.email, '') DESC, l.id DESC"
		}
		return "COALESCE(ct.email, '') ASC, l.id ASC"
	case strings.EqualFold(key, "Source"):
		if desc {
			return "l.source DESC NULLS LAST, l.id DESC"
		}
		return "l.source ASC NULLS LAST, l.id ASC"
	default:
		return "l.id DESC"
	}
}

// LeadListRow is a summary row returned by listLeads and crm.services.search_leads.
// ConvertedID or FailedID is populated when the lead is in that terminal state.
type LeadListRow struct {
	LeadID             int64
	ConvertedID        int64
	FailedID           int64
	TransactingPartyID int64
	Name               string
	Company            string
	Email              string
	Source             string
	Status             string
}

func listLeads(
	ctx context.Context,
	pool *pgxpool.Pool,
	model *pgdb.Model,
	tab string,
	tagID int64,
	luceneQuery string,
	sort string,
	page, pageSize int,
) ([]LeadListRow, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 12
	}

	var whereParts []string
	var args []any
	nextArg := 1

	switch tab {
	case LeadStatusConverted:
		whereParts = append(whereParts, "c.id IS NOT NULL")
	case LeadStatusFailed:
		whereParts = append(whereParts, "f.id IS NOT NULL")
	case LeadStatusActive:
		whereParts = append(whereParts, "c.id IS NULL AND f.id IS NULL")
	case "":
		// all statuses
	default:
		whereParts = append(whereParts, "c.id IS NULL AND f.id IS NULL")
	}

	if tagID > 0 {
		whereParts = append(whereParts, fmt.Sprintf("EXISTS (SELECT 1 FROM crm.lead_tag_links ltl WHERE ltl.lead_id = l.id AND ltl.lead_tag_id = $%d)", nextArg))
		args = append(args, tagID)
		nextArg++
	}

	if q := strings.TrimSpace(luceneQuery); q != "" && model != nil {
		pred, err := model.EvaluateLuceneQuery(ctx, pool, q)
		if err != nil {
			return nil, 0, ValidationError{Message: fmt.Sprintf("invalid search: %v", err)}
		}
		idField, ok := model.Field("id")
		if !ok {
			return nil, 0, errors.New("lead model missing id field")
		}
		subSQL, subArgs, err := model.Select(idField).Where(pred).SQL()
		if err != nil {
			return nil, 0, ValidationError{Message: fmt.Sprintf("invalid search: %v", err)}
		}
		shiftedSQL := shiftPlaceholders(subSQL, nextArg-1)
		whereParts = append(whereParts, "l.id IN ("+shiftedSQL+")")
		args = append(args, subArgs...)
		nextArg += len(subArgs)
	}

	whereClause := ""
	if len(whereParts) > 0 {
		whereClause = " WHERE " + strings.Join(whereParts, " AND ")
	}

	fromClause := ` FROM crm.leads l
		LEFT JOIN crm.converted_leads c ON c.lead_id = l.id
		LEFT JOIN crm.failed_leads f ON f.lead_id = l.id
		LEFT JOIN transacting_party.transacting_parties cu ON cu.id = l.transacting_party_id
		LEFT JOIN companies.companies co ON co.id = cu.company_id
		LEFT JOIN contacts.contacts ct ON ct.id = cu.individual_id
		LEFT JOIN companies.companies ct_co ON ct_co.id = ct.company_id`

	var total int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*)`+fromClause+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (page - 1) * pageSize
	listSQL := fmt.Sprintf(
		`SELECT l.id, COALESCE(c.id, 0), COALESCE(f.id, 0), l.transacting_party_id,
			COALESCE(NULLIF(ct.name, ''), NULLIF(co.name, ''), 'Lead #' || l.id::text),
			COALESCE(co.name, ct_co.name, ''),
			COALESCE(ct.email, ''),
			COALESCE(l.source, ''),
			CASE WHEN c.id IS NOT NULL THEN 'Converted' WHEN f.id IS NOT NULL THEN 'Failed' ELSE 'Active' END
		 %s%s ORDER BY %s LIMIT $%d OFFSET $%d`,
		fromClause, whereClause, leadOrderByClause(sort), nextArg, nextArg+1,
	)
	listArgs := append(append([]any{}, args...), pageSize, offset)

	rows, err := pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var result []LeadListRow
	for rows.Next() {
		var r LeadListRow
		var src string
		if err := rows.Scan(&r.LeadID, &r.ConvertedID, &r.FailedID, &r.TransactingPartyID, &r.Name, &r.Company, &r.Email, &src, &r.Status); err != nil {
			return nil, 0, err
		}
		r.Source = LeadSourceLabel(src)
		result = append(result, r)
	}
	return result, total, rows.Err()
}

// LeadTag CRUD

func createLeadTag(ctx context.Context, pool *pgxpool.Pool, name, color string) (LeadTag, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return LeadTag{}, ValidationError{Message: "name is required"}
	}
	normColor := DefaultTagColor
	if strings.TrimSpace(color) != "" {
		parsed, ok := ParseTagColor(color)
		if !ok {
			return LeadTag{}, ValidationError{Message: "color must be a 6-digit hex code like #6366f1"}
		}
		normColor = parsed
	}
	now := time.Now().UTC()
	var t LeadTag
	err := pool.QueryRow(ctx,
		`INSERT INTO crm.lead_tags (created_at, updated_at, name, color)
		 VALUES ($1, $2, $3, $4)
		 RETURNING id, created_at, updated_at, name, color`,
		now, now, trimmed, normColor,
	).Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt, &t.Name, &t.Color)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return LeadTag{}, ConflictError{Message: "a tag with this name already exists"}
		}
		return LeadTag{}, err
	}
	return t, nil
}

func updateLeadTag(ctx context.Context, pool *pgxpool.Pool, tagID int64, name, color string) (LeadTag, error) {
	if tagID <= 0 {
		return LeadTag{}, ValidationError{Message: "invalid lead tag id"}
	}
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return LeadTag{}, ValidationError{Message: "name is required"}
	}
	normColor := DefaultTagColor
	if strings.TrimSpace(color) != "" {
		parsed, ok := ParseTagColor(color)
		if !ok {
			return LeadTag{}, ValidationError{Message: "color must be a 6-digit hex code like #6366f1"}
		}
		normColor = parsed
	}
	now := time.Now().UTC()
	var t LeadTag
	err := pool.QueryRow(ctx,
		`UPDATE crm.lead_tags
		 SET updated_at = $1, name = $2, color = $3
		 WHERE id = $4
		 RETURNING id, created_at, updated_at, name, color`,
		now, trimmed, normColor, tagID,
	).Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt, &t.Name, &t.Color)
	if errors.Is(err, pgx.ErrNoRows) {
		return LeadTag{}, NotFoundError{Message: fmt.Sprintf("lead tag %d not found", tagID)}
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return LeadTag{}, ConflictError{Message: "a tag with this name already exists"}
		}
		return LeadTag{}, err
	}
	return t, nil
}

func deleteLeadTag(ctx context.Context, pool *pgxpool.Pool, tagID int64) error {
	if tagID <= 0 {
		return ValidationError{Message: "delete_lead_tag requires a positive lead tag id"}
	}
	tag, err := pool.Exec(ctx, `DELETE FROM crm.lead_tags WHERE id = $1`, tagID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: fmt.Sprintf("lead tag %d not found", tagID)}
	}
	return nil
}

func getLeadTag(ctx context.Context, pool *pgxpool.Pool, tagID int64) (LeadTag, error) {
	if tagID <= 0 {
		return LeadTag{}, ValidationError{Message: "get_lead_tag requires a positive lead tag id"}
	}
	var t LeadTag
	err := pool.QueryRow(ctx,
		`SELECT id, created_at, updated_at, name, color FROM crm.lead_tags WHERE id = $1`,
		tagID,
	).Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt, &t.Name, &t.Color)
	if errors.Is(err, pgx.ErrNoRows) {
		return LeadTag{}, NotFoundError{Message: fmt.Sprintf("lead tag %d not found", tagID)}
	}
	return t, err
}

func loadLeadTagsByIDs(ctx context.Context, pool *pgxpool.Pool, ids []int64) ([]LeadTag, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := pool.Query(ctx,
		`SELECT id, created_at, updated_at, name, color FROM crm.lead_tags WHERE id = ANY($1) ORDER BY name ASC, id ASC`,
		ids,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LeadTag
	for rows.Next() {
		var t LeadTag
		if err := rows.Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt, &t.Name, &t.Color); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// listLeadTagsByIDs returns one page of the tags with the given ids, and how many of them exist.
// sortCol is "name" or "color", with a leading "-" for descending; anything else sorts by name.
func listLeadTagsByIDs(ctx context.Context, pool *pgxpool.Pool, ids []int64, sortCol string, page, pageSize int) ([]LeadTag, int64, error) {
	if len(ids) == 0 {
		return nil, 0, nil
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	var total int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM crm.lead_tags WHERE id = ANY($1)`, ids).Scan(&total); err != nil {
		return nil, 0, err
	}
	// Past the last page, show the last one, so a removed row never leaves an empty page behind.
	page = min(page, totalPages(total, pageSize))

	col, dir := "name", "ASC"
	if strings.HasPrefix(sortCol, "-") {
		dir = "DESC"
	}
	if strings.TrimPrefix(sortCol, "-") == "color" {
		col = "color"
	}
	rows, err := pool.Query(ctx,
		fmt.Sprintf(`SELECT id, created_at, updated_at, name, color FROM crm.lead_tags WHERE id = ANY($1) ORDER BY %s %s, id %s LIMIT $2 OFFSET $3`, col, dir, dir),
		ids, pageSize, (page-1)*pageSize,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []LeadTag
	for rows.Next() {
		var t LeadTag
		if err := rows.Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt, &t.Name, &t.Color); err != nil {
			return nil, 0, err
		}
		out = append(out, t)
	}
	return out, total, rows.Err()
}

func listLeadTags(
	ctx context.Context,
	pool *pgxpool.Pool,
	model *pgdb.Model,
	luceneQuery string,
	sortCol string,
	page, pageSize int,
) ([]LeadTag, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 12
	}
	var whereParts []string
	var args []any
	nextArg := 1

	if q := strings.TrimSpace(luceneQuery); q != "" && model != nil {
		pred, err := model.EvaluateLuceneQuery(ctx, pool, q)
		if err != nil {
			return nil, 0, ValidationError{Message: fmt.Sprintf("invalid search: %v", err)}
		}
		idField, ok := model.Field("id")
		if !ok {
			return nil, 0, errors.New("lead_tag model missing id field")
		}
		subSQL, subArgs, err := model.Select(idField).Where(pred).SQL()
		if err != nil {
			return nil, 0, ValidationError{Message: fmt.Sprintf("invalid search: %v", err)}
		}
		shiftedSQL := shiftPlaceholders(subSQL, nextArg-1)
		whereParts = append(whereParts, "t.id IN ("+shiftedSQL+")")
		args = append(args, subArgs...)
		nextArg += len(subArgs)
	}

	whereClause := ""
	if len(whereParts) > 0 {
		whereClause = " WHERE " + strings.Join(whereParts, " AND ")
	}

	var total int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM crm.lead_tags t`+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	orderBy := "t.id DESC"
	trimmedSort := strings.TrimSpace(sortCol)
	if strings.EqualFold(strings.TrimPrefix(trimmedSort, "-"), "Name") {
		if strings.HasPrefix(trimmedSort, "-") {
			orderBy = "t.name DESC, t.id DESC"
		} else {
			orderBy = "t.name ASC, t.id ASC"
		}
	}

	offset := (page - 1) * pageSize
	listSQL := fmt.Sprintf(
		`SELECT t.id, t.created_at, t.updated_at, t.name, t.color
		 FROM crm.lead_tags t%s ORDER BY %s LIMIT $%d OFFSET $%d`,
		whereClause, orderBy, nextArg, nextArg+1,
	)
	listArgs := append(append([]any{}, args...), pageSize, offset)
	rows, err := pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var result []LeadTag
	for rows.Next() {
		var t LeadTag
		if err := rows.Scan(&t.ID, &t.CreatedAt, &t.UpdatedAt, &t.Name, &t.Color); err != nil {
			return nil, 0, err
		}
		result = append(result, t)
	}
	return result, total, rows.Err()
}

// LeadUpdate & LeadTimeline CRUD

func createLeadUpdate(ctx context.Context, pool *pgxpool.Pool, input LeadUpdateWrite) (LeadUpdate, error) {
	if input.LeadID <= 0 {
		return LeadUpdate{}, ValidationError{Message: "lead not found"}
	}
	desc := strings.TrimSpace(input.Description)
	if desc == "" {
		return LeadUpdate{}, ValidationError{Message: "description is required"}
	}
	if input.CreatedByID <= 0 {
		return LeadUpdate{}, ValidationError{Message: "created by is required"}
	}
	dt := input.Datetime
	if dt.IsZero() {
		dt = time.Now().UTC()
	}
	now := time.Now().UTC()
	var u LeadUpdate
	err := pool.QueryRow(ctx,
		`INSERT INTO crm.lead_updates (created_at, updated_at, lead_id, created_by_id, datetime, description)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING id, created_at, updated_at, lead_id, created_by_id, datetime, description`,
		now, now, input.LeadID, input.CreatedByID, dt, desc,
	).Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt, &u.LeadID, &u.CreatedByID, &u.Datetime, &u.Description)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return LeadUpdate{}, ValidationError{Message: "invalid lead or user"}
		}
		return LeadUpdate{}, err
	}
	return u, nil
}

func updateLeadUpdate(ctx context.Context, pool *pgxpool.Pool, updateID int64, input LeadUpdateWrite) (LeadUpdate, error) {
	if updateID <= 0 {
		return LeadUpdate{}, ValidationError{Message: "invalid lead update id"}
	}
	if input.LeadID <= 0 {
		return LeadUpdate{}, ValidationError{Message: "lead not found"}
	}
	desc := strings.TrimSpace(input.Description)
	if desc == "" {
		return LeadUpdate{}, ValidationError{Message: "description is required"}
	}
	if input.CreatedByID <= 0 {
		return LeadUpdate{}, ValidationError{Message: "created by is required"}
	}
	dt := input.Datetime
	if dt.IsZero() {
		dt = time.Now().UTC()
	}
	now := time.Now().UTC()
	var u LeadUpdate
	err := pool.QueryRow(ctx,
		`UPDATE crm.lead_updates
		 SET updated_at = $1, lead_id = $2, created_by_id = $3, datetime = $4, description = $5
		 WHERE id = $6
		 RETURNING id, created_at, updated_at, lead_id, created_by_id, datetime, description`,
		now, input.LeadID, input.CreatedByID, dt, desc, updateID,
	).Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt, &u.LeadID, &u.CreatedByID, &u.Datetime, &u.Description)
	if errors.Is(err, pgx.ErrNoRows) {
		return LeadUpdate{}, NotFoundError{Message: fmt.Sprintf("lead update %d not found", updateID)}
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return LeadUpdate{}, ValidationError{Message: "invalid lead or user"}
		}
		return LeadUpdate{}, err
	}
	return u, nil
}

func deleteLeadUpdate(ctx context.Context, pool *pgxpool.Pool, updateID int64) error {
	if updateID <= 0 {
		return ValidationError{Message: "delete_lead_update requires a positive lead update id"}
	}
	tag, err := pool.Exec(ctx, `DELETE FROM crm.lead_updates WHERE id = $1`, updateID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: fmt.Sprintf("lead update %d not found", updateID)}
	}
	return nil
}

func getLeadUpdate(ctx context.Context, pool *pgxpool.Pool, updateID int64) (LeadUpdate, error) {
	if updateID <= 0 {
		return LeadUpdate{}, ValidationError{Message: "get_lead_update requires a positive lead update id"}
	}
	var u LeadUpdate
	err := pool.QueryRow(ctx,
		`SELECT id, created_at, updated_at, lead_id, created_by_id, datetime, description
		 FROM crm.lead_updates WHERE id = $1`,
		updateID,
	).Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt, &u.LeadID, &u.CreatedByID, &u.Datetime, &u.Description)
	if errors.Is(err, pgx.ErrNoRows) {
		return LeadUpdate{}, NotFoundError{Message: fmt.Sprintf("lead update %d not found", updateID)}
	}
	return u, err
}

func listLeadUpdates(ctx context.Context, pool *pgxpool.Pool, leadID int64, query string, limit int) ([]LeadUpdate, error) {
	if limit <= 0 {
		limit = 50
	}
	var whereParts []string
	var args []any
	nextArg := 1

	if leadID > 0 {
		whereParts = append(whereParts, fmt.Sprintf("lead_id = $%d", nextArg))
		args = append(args, leadID)
		nextArg++
	}
	if q := strings.TrimSpace(query); q != "" {
		whereParts = append(whereParts, fmt.Sprintf("LOWER(description) LIKE $%d", nextArg))
		escaped := strings.NewReplacer("%", "\\%", "_", "\\_").Replace(strings.ToLower(q))
		args = append(args, "%"+escaped+"%")
		nextArg++
	}
	whereClause := ""
	if len(whereParts) > 0 {
		whereClause = " WHERE " + strings.Join(whereParts, " AND ")
	}
	sql := fmt.Sprintf(
		`SELECT id, created_at, updated_at, lead_id, created_by_id, datetime, description
		 FROM crm.lead_updates%s ORDER BY id DESC LIMIT $%d`,
		whereClause, nextArg,
	)
	args = append(args, limit)
	rows, err := pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []LeadUpdate
	for rows.Next() {
		var u LeadUpdate
		if err := rows.Scan(&u.ID, &u.CreatedAt, &u.UpdatedAt, &u.LeadID, &u.CreatedByID, &u.Datetime, &u.Description); err != nil {
			return nil, err
		}
		result = append(result, u)
	}
	return result, rows.Err()
}

func listLeadTimelines(ctx context.Context, pool *pgxpool.Pool, leadID int64) ([]LeadTimeline, error) {
	rows, err := pool.Query(ctx,
		`SELECT id, created_at, content, lead_id FROM crm.lead_timelines WHERE lead_id = $1 ORDER BY id DESC`,
		leadID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []LeadTimeline
	for rows.Next() {
		var tl LeadTimeline
		if err := rows.Scan(&tl.ID, &tl.CreatedAt, &tl.Content, &tl.LeadID); err != nil {
			return nil, err
		}
		result = append(result, tl)
	}
	return result, rows.Err()
}

// shiftPlaceholders bumps positional SQL placeholders ($1, $2, ...) by offset so a
// model-generated subquery can be embedded inside a larger parameterized query.
func shiftPlaceholders(sql string, offset int) string {
	if offset == 0 {
		return sql
	}
	var b strings.Builder
	b.Grow(len(sql) + 8)
	for i := 0; i < len(sql); i++ {
		if sql[i] == '$' && i+1 < len(sql) && sql[i+1] >= '0' && sql[i+1] <= '9' {
			j := i + 1
			for j < len(sql) && sql[j] >= '0' && sql[j] <= '9' {
				j++
			}
			n, err := strconv.Atoi(sql[i+1 : j])
			if err == nil {
				b.WriteByte('$')
				b.WriteString(strconv.Itoa(n + offset))
				i = j - 1
				continue
			}
		}
		b.WriteByte(sql[i])
	}
	return b.String()
}
