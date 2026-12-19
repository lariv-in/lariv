package lib

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const defaultDocumentNumberFormat = "DOC-{{YYYY}}-{{SEQ}}"

// fiscalCode returns an April-to-March fiscal year code (e.g. "26-27" for 2026-04-01).
func fiscalCode(dt time.Time) string {
	y := dt.Year()
	if dt.Month() < time.April {
		y--
	}
	return fmt.Sprintf("%02d-%02d", y%100, (y+1)%100)
}

// formatDocumentNumber expands {{FISCAL_CODE}}, {{YYYY}}, {{YY}}, {{MM}}, {{DD}}, and {{SEQ}} in UTC.
func formatDocumentNumber(format string, dt time.Time, seq int64) string {
	if strings.TrimSpace(format) == "" {
		format = defaultDocumentNumberFormat
	}
	utc := dt.UTC()
	return strings.NewReplacer(
		"{{FISCAL_CODE}}", fiscalCode(utc),
		"{{YYYY}}", fmt.Sprintf("%04d", utc.Year()),
		"{{YY}}", fmt.Sprintf("%02d", utc.Year()%100),
		"{{MM}}", fmt.Sprintf("%02d", int(utc.Month())),
		"{{DD}}", fmt.Sprintf("%02d", utc.Day()),
		"{{SEQ}}", fmt.Sprintf("%d", seq),
	).Replace(format)
}

func templateNumberFormat(ctx context.Context, pool *pgxpool.Pool, templateID *int64) (string, error) {
	if pool == nil || templateID == nil || *templateID <= 0 {
		return defaultDocumentNumberFormat, nil
	}
	tmpl, err := findDocumentTemplate(ctx, pool, *templateID)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(tmpl.DocumentNumberFormat) == "" {
		return defaultDocumentNumberFormat, nil
	}
	return tmpl.DocumentNumberFormat, nil
}

// previewNextDocumentNumber computes the next document number without consuming the sequence.
func previewNextDocumentNumber(ctx context.Context, pool *pgxpool.Pool, templateID *int64) (string, error) {
	if pool == nil {
		return formatDocumentNumber(defaultDocumentNumberFormat, time.Now().UTC(), 1), nil
	}
	format, err := templateNumberFormat(ctx, pool, templateID)
	if err != nil {
		return "", err
	}
	return previewNextDocumentNumberForFormat(ctx, pool, format)
}

func previewNextDocumentNumberForFormat(ctx context.Context, pool *pgxpool.Pool, format string) (string, error) {
	if pool == nil {
		return formatDocumentNumber(format, time.Now().UTC(), 1), nil
	}
	var nextSeq int64 = 1
	var count int64
	if err := pool.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) + 1 FROM documents.documents`).Scan(&count); err == nil && count > nextSeq {
		nextSeq = count
	}
	return formatDocumentNumber(format, time.Now().UTC(), nextSeq), nil
}

// nextDocumentNumber allocates a sequence value and formats the next document number.
func nextDocumentNumber(ctx context.Context, pool *pgxpool.Pool, templateID *int64) (string, error) {
	if pool == nil {
		return formatDocumentNumber(defaultDocumentNumberFormat, time.Now().UTC(), 1), nil
	}
	format, err := templateNumberFormat(ctx, pool, templateID)
	if err != nil {
		return "", err
	}
	var seq int64
	if err := pool.QueryRow(ctx, `SELECT nextval('documents.document_number_seq')`).Scan(&seq); err != nil {
		return "", err
	}
	return formatDocumentNumber(format, time.Now().UTC(), seq), nil
}
