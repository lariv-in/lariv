package lib

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// docKind is one finance header a job can own. Schema and Table are constants,
// never request input.
type docKind struct {
	Key            string
	Label          string
	Noun           string
	Schema         string
	Table          string
	CustomerScoped bool
	RouteOwner     string
	RouteName      string
}

func (k docKind) qualified() string { return k.Schema + "." + k.Table }

var docKinds = []docKind{
	{Key: "quotation", Label: "Quotations", Noun: "quotation", Schema: "finance_invoices", Table: "quotation_invoices", CustomerScoped: true, RouteOwner: "finance_invoices", RouteName: "quotation_detail"},
	{Key: "draft_invoice", Label: "Draft invoices", Noun: "draft invoice", Schema: "finance_invoices", Table: "draft_invoices", CustomerScoped: true, RouteOwner: "finance_invoices", RouteName: "draft_detail"},
	{Key: "posted_invoice", Label: "Posted invoices", Noun: "posted invoice", Schema: "finance_invoices", Table: "posted_invoices", CustomerScoped: true, RouteOwner: "finance_invoices", RouteName: "posted_detail"},
	{Key: "cancelled_invoice", Label: "Cancelled invoices", Noun: "cancelled invoice", Schema: "finance_invoices", Table: "cancelled_invoices", CustomerScoped: true, RouteOwner: "finance_invoices", RouteName: "cancelled_detail"},
	{Key: "draft_purchase", Label: "Draft purchases", Noun: "draft purchase", Schema: "finance_purchases", Table: "draft_purchases", RouteOwner: "finance_purchases", RouteName: "draft_detail"},
	{Key: "posted_purchase", Label: "Posted purchases", Noun: "posted purchase", Schema: "finance_purchases", Table: "posted_purchases", RouteOwner: "finance_purchases", RouteName: "posted_detail"},
	{Key: "cancelled_purchase", Label: "Cancelled purchases", Noun: "cancelled purchase", Schema: "finance_purchases", Table: "cancelled_purchases", RouteOwner: "finance_purchases", RouteName: "cancelled_detail"},
	{Key: "payment", Label: "Payments", Noun: "payment", Schema: "finance_payments", Table: "payments", CustomerScoped: true, RouteOwner: "finance_payments", RouteName: "detail"},
}

func docKindByKey(key string) (docKind, bool) {
	for _, kind := range docKinds {
		if kind.Key == key {
			return kind, true
		}
	}
	return docKind{}, false
}

// linkedDoc is one finance header currently pointing at a job.
type linkedDoc struct {
	ID       int64
	Number   string
	Datetime time.Time
}

type rowQueryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

func listJobs(ctx context.Context, pool *pgxpool.Pool, query string) ([]Job, error) {
	q := strings.TrimSpace(query)
	rows, err := pool.Query(ctx, `
		SELECT id, created_at, updated_at, name, created_by_id, remarks, transacting_party_id
		FROM job_tracker.jobs
		WHERE ($1 = '' OR name ILIKE '%' || $1 || '%')
		ORDER BY created_at DESC, id DESC
		LIMIT 100`, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Job
	for rows.Next() {
		job, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, job)
	}
	return out, rows.Err()
}

func loadJob(ctx context.Context, pool *pgxpool.Pool, id int64) (Job, error) {
	row := pool.QueryRow(ctx, `
		SELECT id, created_at, updated_at, name, created_by_id, remarks, transacting_party_id
		FROM job_tracker.jobs WHERE id = $1`, id)
	job, err := scanJob(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, NotFoundError{Message: "job not found"}
	}
	return job, err
}

func scanJob(row pgx.Row) (Job, error) {
	var job Job
	err := row.Scan(&job.ID, &job.CreatedAt, &job.UpdatedAt, &job.Name, &job.CreatedByID, &job.Remarks, &job.TransactingPartyID)
	return job, err
}

func createJob(ctx context.Context, pool *pgxpool.Pool, input JobWrite) (Job, error) {
	if err := validateJobWrite(input, true); err != nil {
		return Job{}, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return Job{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	job, err := scanJob(tx.QueryRow(ctx, `
		INSERT INTO job_tracker.jobs (created_at, updated_at, name, created_by_id, remarks, transacting_party_id)
		VALUES (now(), now(), $1, $2, NULLIF($3, ''), $4)
		RETURNING id, created_at, updated_at, name, created_by_id, remarks, transacting_party_id`,
		input.Name, input.CreatedByID, input.Remarks, input.TransactingPartyID))
	if err != nil {
		return Job{}, err
	}
	if err := appendJobLog(ctx, tx, job.ID, input.CreatedByID, "Job created"); err != nil {
		return Job{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Job{}, err
	}
	return job, nil
}

func updateJob(ctx context.Context, pool *pgxpool.Pool, id int64, input JobWrite) (Job, error) {
	if err := validateJobWrite(input, false); err != nil {
		return Job{}, err
	}
	job, err := scanJob(pool.QueryRow(ctx, `
		UPDATE job_tracker.jobs
		SET updated_at = now(), name = $2, remarks = NULLIF($3, ''), transacting_party_id = $4
		WHERE id = $1
		RETURNING id, created_at, updated_at, name, created_by_id, remarks, transacting_party_id`,
		id, input.Name, input.Remarks, input.TransactingPartyID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, NotFoundError{Message: "job not found"}
	}
	return job, err
}

func deleteJob(ctx context.Context, pool *pgxpool.Pool, id int64) error {
	tag, err := pool.Exec(ctx, `DELETE FROM job_tracker.jobs WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return NotFoundError{Message: "job not found"}
	}
	return nil
}

func validateJobWrite(input JobWrite, creating bool) error {
	if strings.TrimSpace(input.Name) == "" {
		return ValidationError{Message: "name is required"}
	}
	if input.TransactingPartyID <= 0 {
		return ValidationError{Message: "transacting party is required"}
	}
	if creating && input.CreatedByID <= 0 {
		return ValidationError{Message: "created by is required"}
	}
	return nil
}

func userName(ctx context.Context, pool *pgxpool.Pool, userID int64) string {
	if userID <= 0 {
		return ""
	}
	var name string
	err := pool.QueryRow(ctx, `SELECT name FROM users.users WHERE id = $1`, userID).Scan(&name)
	if err != nil || strings.TrimSpace(name) == "" {
		return fmt.Sprintf("User %d", userID)
	}
	return name
}

func listLinked(ctx context.Context, pool *pgxpool.Pool, kind docKind, jobID int64) ([]linkedDoc, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, COALESCE(NULLIF(number, ''), '#' || id::text), datetime
		FROM `+kind.qualified()+`
		WHERE job_id = $1
		ORDER BY datetime DESC, id DESC`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []linkedDoc
	for rows.Next() {
		var doc linkedDoc
		if err := rows.Scan(&doc.ID, &doc.Number, &doc.Datetime); err != nil {
			return nil, err
		}
		out = append(out, doc)
	}
	return out, rows.Err()
}

func linkDocument(ctx context.Context, pool *pgxpool.Pool, job Job, kind docKind, docID, actorID int64) error {
	if docID <= 0 {
		return ValidationError{Message: "document is required"}
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	number, err := claimDocument(ctx, tx, job, kind, docID)
	if err != nil {
		return err
	}
	if err := appendJobLog(ctx, tx, job.ID, actorID, "Linked "+kind.Noun+" "+number); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func unlinkDocument(ctx context.Context, pool *pgxpool.Pool, job Job, kind docKind, docID, actorID int64) error {
	if docID <= 0 {
		return ValidationError{Message: "document is required"}
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var number string
	err = tx.QueryRow(ctx, `
		UPDATE `+kind.qualified()+`
		SET job_id = NULL, updated_at = now()
		WHERE id = $1 AND job_id = $2
		RETURNING COALESCE(NULLIF(number, ''), '#' || id::text)`, docID, job.ID).Scan(&number)
	if errors.Is(err, pgx.ErrNoRows) {
		return ValidationError{Message: "document is not linked to this job"}
	}
	if err != nil {
		return err
	}
	if err := appendJobLog(ctx, tx, job.ID, actorID, "Unlinked "+kind.Noun+" "+number); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func claimDocument(ctx context.Context, tx rowQueryer, job Job, kind docKind, docID int64) (string, error) {
	var customerID int64
	var existing *int64
	var number string
	var err error
	if kind.CustomerScoped {
		err = tx.QueryRow(ctx, `
			SELECT transacting_party_id, job_id, COALESCE(NULLIF(number, ''), '#' || id::text)
			FROM `+kind.qualified()+` WHERE id = $1 FOR UPDATE`, docID).Scan(&customerID, &existing, &number)
	} else {
		err = tx.QueryRow(ctx, `
			SELECT job_id, COALESCE(NULLIF(number, ''), '#' || id::text)
			FROM `+kind.qualified()+` WHERE id = $1 FOR UPDATE`, docID).Scan(&existing, &number)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ValidationError{Message: "document not found"}
	}
	if err != nil {
		return "", err
	}
	if kind.CustomerScoped && customerID != job.TransactingPartyID {
		return "", ValidationError{Message: "document belongs to a different customer"}
	}
	if existing != nil && *existing != job.ID {
		return "", ValidationError{Message: "document is already linked to another job"}
	}
	tag, err := tx.Exec(ctx, `UPDATE `+kind.qualified()+` SET job_id = $1, updated_at = now() WHERE id = $2`, job.ID, docID)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", ValidationError{Message: "document not found"}
	}
	return number, nil
}

func appendJobLog(ctx context.Context, q rowQueryer, jobID, userID int64, description string) error {
	description = strings.TrimSpace(description)
	if description == "" {
		return ValidationError{Message: "description is required"}
	}
	if userID <= 0 {
		return ValidationError{Message: "created by is required"}
	}
	_, err := q.Exec(ctx, `
		INSERT INTO job_tracker.job_logs (created_at, updated_at, job_id, created_by_id, datetime, description)
		VALUES (now(), now(), $1, $2, now(), $3)`, jobID, userID, description)
	return err
}

func listJobLogs(ctx context.Context, pool *pgxpool.Pool, jobID int64) ([]JobLog, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, created_at, updated_at, job_id, created_by_id, datetime, description
		FROM job_tracker.job_logs
		WHERE job_id = $1
		ORDER BY datetime DESC, id DESC`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []JobLog
	for rows.Next() {
		var row JobLog
		if err := rows.Scan(&row.ID, &row.CreatedAt, &row.UpdatedAt, &row.JobID, &row.CreatedByID, &row.Datetime, &row.Description); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func loadJobLog(ctx context.Context, pool *pgxpool.Pool, id int64) (JobLog, error) {
	var row JobLog
	err := pool.QueryRow(ctx, `
		SELECT id, created_at, updated_at, job_id, created_by_id, datetime, description
		FROM job_tracker.job_logs WHERE id = $1`, id).
		Scan(&row.ID, &row.CreatedAt, &row.UpdatedAt, &row.JobID, &row.CreatedByID, &row.Datetime, &row.Description)
	if errors.Is(err, pgx.ErrNoRows) {
		return JobLog{}, NotFoundError{Message: "log not found"}
	}
	return row, err
}

func createJobNote(ctx context.Context, pool *pgxpool.Pool, jobID, userID int64, when time.Time, description string) (JobLog, error) {
	description = strings.TrimSpace(description)
	if description == "" {
		return JobLog{}, ValidationError{Message: "description is required"}
	}
	if userID <= 0 {
		return JobLog{}, ValidationError{Message: "created by is required"}
	}
	if when.IsZero() {
		when = time.Now().UTC()
	}
	var row JobLog
	err := pool.QueryRow(ctx, `
		INSERT INTO job_tracker.job_logs (created_at, updated_at, job_id, created_by_id, datetime, description)
		VALUES (now(), now(), $1, $2, $3, $4)
		RETURNING id, created_at, updated_at, job_id, created_by_id, datetime, description`,
		jobID, userID, when.UTC(), description).
		Scan(&row.ID, &row.CreatedAt, &row.UpdatedAt, &row.JobID, &row.CreatedByID, &row.Datetime, &row.Description)
	if err != nil {
		return JobLog{}, err
	}
	return row, nil
}

func updateJobNote(ctx context.Context, pool *pgxpool.Pool, id int64, when time.Time, description string) (JobLog, error) {
	description = strings.TrimSpace(description)
	if description == "" {
		return JobLog{}, ValidationError{Message: "description is required"}
	}
	if when.IsZero() {
		return JobLog{}, ValidationError{Message: "datetime is required"}
	}
	var row JobLog
	err := pool.QueryRow(ctx, `
		UPDATE job_tracker.job_logs
		SET updated_at = now(), datetime = $2, description = $3
		WHERE id = $1
		RETURNING id, created_at, updated_at, job_id, created_by_id, datetime, description`,
		id, when.UTC(), description).
		Scan(&row.ID, &row.CreatedAt, &row.UpdatedAt, &row.JobID, &row.CreatedByID, &row.Datetime, &row.Description)
	if errors.Is(err, pgx.ErrNoRows) {
		return JobLog{}, NotFoundError{Message: "log not found"}
	}
	return row, err
}

func deleteJobNote(ctx context.Context, pool *pgxpool.Pool, id int64) (int64, error) {
	var jobID int64
	err := pool.QueryRow(ctx, `DELETE FROM job_tracker.job_logs WHERE id = $1 RETURNING job_id`, id).Scan(&jobID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, NotFoundError{Message: "log not found"}
	}
	return jobID, err
}

// auditLog is one logging.logs row for this job or its notes.
type auditLog struct {
	ID        int64
	CreatedAt time.Time
	TableName string
	Kind      string
	Summary   string
}

func listAuditLogs(ctx context.Context, pool *pgxpool.Pool, jobID int64, noteIDs []int64) ([]auditLog, error) {
	if noteIDs == nil {
		noteIDs = []int64{}
	}
	rows, err := pool.Query(ctx, `
		SELECT id, created_at, table_name, log_kind, description::text
		FROM logging.logs
		WHERE schema_name = 'job_tracker'
		  AND (
		    (table_name = 'jobs' AND row_id = $1)
		    OR (table_name = 'job_logs' AND row_id = ANY($2::bigint[]))
		  )
		ORDER BY created_at DESC, id DESC
		LIMIT 100`, jobID, noteIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []auditLog
	for rows.Next() {
		var row auditLog
		if err := rows.Scan(&row.ID, &row.CreatedAt, &row.TableName, &row.Kind, &row.Summary); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
