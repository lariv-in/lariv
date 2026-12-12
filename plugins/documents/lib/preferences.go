package lib

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
)

const (
	// BusNamespace is the top-level bus key owned by lariv.documents.
	BusNamespace           = "documents"
	defaultHTMLTemplateKey = "default_html_template"
)

// SetDefaultHTMLTemplate registers a default document HTML template on app,
// overriding DefaultHTMLTemplate when no template is configured in preferences.
func SetDefaultHTMLTemplate(app *core.App, tmpl string) {
	if app == nil {
		return
	}
	app.SetItem(tmpl, BusNamespace, defaultHTMLTemplateKey)
}

// DefaultHTMLTemplateForApp returns the registered default document HTML template on app,
// falling back to DefaultHTMLTemplate when none is registered.
func DefaultHTMLTemplateForApp(app *core.App) string {
	if app != nil {
		if tmpl, ok := app.GetItem[string](BusNamespace, defaultHTMLTemplateKey); ok && strings.TrimSpace(tmpl) != "" {
			return tmpl
		}
	}
	return DefaultHTMLTemplate
}

// DefaultHTMLTemplate is used when no custom HTML template is saved in preferences.
const DefaultHTMLTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>{{.DocumentNumber}}</title>
<style>
  body {
    font-family: system-ui, -apple-system, sans-serif;
    line-height: 1.6;
    color: #18181b;
    max-width: 48rem;
    margin: 2rem auto;
    padding: 0 1.5rem;
  }
  header {
    border-bottom: 1px solid #e4e4e7;
    padding-bottom: 0.75rem;
    margin-bottom: 1.5rem;
    display: flex;
    justify-content: space-between;
    align-items: baseline;
    gap: 1rem;
  }
  .doc-number {
    font-size: 0.875rem;
    font-weight: 600;
    color: #52525b;
    letter-spacing: 0.02em;
  }
  .issued-date {
    font-size: 0.8125rem;
    color: #71717a;
  }
  pre {
    background: #f4f4f5;
    padding: 0.75rem 1rem;
    border-radius: 0.375rem;
    overflow-x: auto;
  }
  code {
    font-family: ui-monospace, monospace;
    font-size: 0.9em;
  }
  table {
    border-collapse: collapse;
    width: 100%;
    margin: 1rem 0;
  }
  th, td {
    border: 1px solid #d4d4d8;
    padding: 0.5rem 0.75rem;
    text-align: left;
  }
  @page {
    margin: 0;
  }
  @media print {
    body { margin: 0; padding: 15mm; max-width: none; }
  }
</style>
</head>
<body>
  <header>
    <div class="doc-number">{{.DocumentNumber}}{{if .RevisionNumber}} <span class="revision-number">(Rev {{.RevisionNumber}})</span>{{end}}</div>
    {{if .IssuedDate}}<div class="issued-date">Issued: {{.IssuedDate}}</div>{{end}}
  </header>
  <main>{{.Content}}</main>
</body>
</html>`

// loadPreferences loads the singleton document preferences row, returning defaults if absent.
func loadPreferences(ctx context.Context, pool *pgxpool.Pool) (Preferences, error) {
	if pool == nil {
		return Preferences{DocumentNumberFormat: defaultDocumentNumberFormat}, nil
	}
	var out Preferences
	var numFmt, tmpl *string
	err := pool.QueryRow(ctx, `
		SELECT id, created_at, updated_at, document_number_format, html_template
		FROM documents.document_preferences
		WHERE id = 1`,
	).Scan(&out.ID, &out.CreatedAt, &out.UpdatedAt, &numFmt, &tmpl)
	if errors.Is(err, pgx.ErrNoRows) {
		return Preferences{DocumentNumberFormat: defaultDocumentNumberFormat}, nil
	}
	if err != nil {
		return Preferences{}, err
	}
	if numFmt != nil && strings.TrimSpace(*numFmt) != "" {
		out.DocumentNumberFormat = strings.TrimSpace(*numFmt)
	} else {
		out.DocumentNumberFormat = defaultDocumentNumberFormat
	}
	if tmpl != nil {
		out.HTMLTemplate = *tmpl
	}
	return out, nil
}

// savePreferences validates and persists the singleton document preferences.
func savePreferences(ctx context.Context, pool *pgxpool.Pool, prefs Preferences) error {
	if pool == nil {
		return errors.New("database pool not found; is lariv.pgdb installed?")
	}
	numFmt := strings.TrimSpace(prefs.DocumentNumberFormat)
	if numFmt == "" {
		numFmt = defaultDocumentNumberFormat
	}
	trimmed := strings.TrimSpace(prefs.HTMLTemplate)
	if trimmed != "" {
		if _, err := template.New("document").Parse(trimmed); err != nil {
			return ValidationError{Message: fmt.Sprintf("invalid HTML template: %v", err)}
		}
	}
	var storedTmpl *string
	if trimmed != "" {
		storedTmpl = &trimmed
	}
	_, err := pool.Exec(ctx, `
		INSERT INTO documents.document_preferences (id, created_at, updated_at, document_number_format, html_template)
		VALUES (1, now(), now(), $1, $2)
		ON CONFLICT (id) DO UPDATE SET
			document_number_format = EXCLUDED.document_number_format,
			html_template = EXCLUDED.html_template,
			updated_at = now()
	`, numFmt, storedTmpl)
	return err
}
