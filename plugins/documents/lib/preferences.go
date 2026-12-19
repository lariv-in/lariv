package lib

import (
	"context"
	"errors"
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

// DefaultHTMLTemplate is used when neither the document's template nor
// SetDefaultHTMLTemplate specifies a custom HTML template.
const DefaultHTMLTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>{{if .Name}}{{.Name}} ({{.DocumentNumber}}){{else}}{{.DocumentNumber}}{{end}}</title>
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
		return Preferences{}, nil
	}
	var out Preferences
	err := pool.QueryRow(ctx, `
		SELECT id, created_at, updated_at, default_template_id
		FROM documents.document_preferences
		WHERE id = 1`,
	).Scan(&out.ID, &out.CreatedAt, &out.UpdatedAt, &out.DefaultTemplateID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Preferences{}, nil
	}
	if err != nil {
		return Preferences{}, err
	}
	return out, nil
}

// savePreferences validates and persists the singleton document preferences.
func savePreferences(ctx context.Context, pool *pgxpool.Pool, prefs Preferences) error {
	if pool == nil {
		return errors.New("database pool not found; is lariv.pgdb installed?")
	}
	if prefs.DefaultTemplateID != nil {
		if _, err := findDocumentTemplate(ctx, pool, *prefs.DefaultTemplateID); err != nil {
			if errors.As(err, &NotFoundError{}) {
				return ValidationError{Message: "Selected default document template was not found."}
			}
			return err
		}
	}
	_, err := pool.Exec(ctx, `
		INSERT INTO documents.document_preferences (id, created_at, updated_at, default_template_id)
		VALUES (1, now(), now(), $1)
		ON CONFLICT (id) DO UPDATE SET
			default_template_id = EXCLUDED.default_template_id,
			updated_at = now()
	`, prefs.DefaultTemplateID)
	return err
}
