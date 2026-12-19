package lib

import (
	"context"
	"errors"
	"fmt"
	"html"
	"html/template"
	"maps"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/gomarkdown/markdown"
	mdhtml "github.com/gomarkdown/markdown/html"
	"github.com/gomarkdown/markdown/parser"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	larivmarkdown "github.com/lariv-in/lariv/plugins/lariv_markdown/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const (
	dateLayout            = "2006-01-02"
	dateTimeSecondsLayout = "2006-01-02 15:04:05"
)

var (
	validSQLIdentRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)?$`)
	validSQLColRE   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// RegisterTemplateFunc adds a custom function to website.template_funcs on app.
// Registered functions are wired into both stub compilation and per-request execution.
func RegisterTemplateFunc(app *core.App, name string, fn any) {
	if app == nil || strings.TrimSpace(name) == "" || fn == nil {
		return
	}
	if _, ok := app.GetItem[*map[string]any](busNamespace, busTemplateFuncs); !ok {
		app.SetItem(&map[string]any{}, busNamespace, busTemplateFuncs)
	}
	app.SetItem(fn, busNamespace, busTemplateFuncs, name)
}

func extraTemplateFuncs(app *core.App) template.FuncMap {
	if app == nil {
		return nil
	}
	coll, ok := app.GetItem[*map[string]any](busNamespace, busTemplateFuncs)
	if !ok || coll == nil || len(*coll) == 0 {
		return nil
	}
	out := make(template.FuncMap, len(*coll))
	maps.Copy(out, *coll)
	return out
}

// templateStubFuncs returns the placeholder FuncMap used when pre-compiling templates in RouteCache.
// Every key here must match requestTemplateFuncs 1-to-1 so BaseTmpl.Clone().Funcs(...) overrides cleanly.
func templateStubFuncs(extra template.FuncMap) template.FuncMap {
	fm := template.FuncMap{
		"csrf_token":        func() string { return "" },
		"title":             func() string { return "" },
		"app_manifest_path": func() string { return "" },
		"favicon_path":      func() string { return "" },
		"apple_pwa_head":    func() template.HTML { return "" },
		"pwa_head":          func() template.HTML { return "" },
		"path":              func() string { return "" },
		"slug":              func() string { return "" },
		"param":             func(string) string { return "" },
		"first":             firstItem,
		"media_url":         func(string) string { return "" },
		"format_datetime":   formatDateTimeVal,
		"format_date":       formatDateVal,
		"markdown":          renderMarkdownSafe,
		"markdown_unsafe":   renderMarkdownUnsafe,
		"query":             func(string, ...int) ([]map[string]any, error) { return nil, nil },
		"query_where":       func(string, string, ...any) ([]map[string]any, error) { return nil, nil },
		"m2m_list":          func(string, string, string, any) ([]map[string]any, error) { return nil, nil },
		"m2o":               func(string, string, any) (map[string]any, error) { return nil, nil },
		"get":               func(string, any) (map[string]any, error) { return nil, nil },
	}
	maps.Copy(fm, extra)
	return fm
}

// templateChrome holds document metadata resolved from the bus (with safe defaults).
type templateChrome struct {
	Title           string
	AppManifestPath string
	FaviconPath     string
	AppleHead       string
	PWAHead         string
}

func resolveTemplateChrome(app *core.App, reqPath string) templateChrome {
	chrome := templateChrome{Title: "Lariv"}
	if app == nil {
		return chrome
	}
	if fn, ok := app.GetItem[func(string) string]("pwa", "services", "document_title"); ok && fn != nil {
		if t := strings.TrimSpace(fn(reqPath)); t != "" {
			chrome.Title = t
		}
	} else if t, ok := app.GetItem[string]("app", "document_title"); ok && strings.TrimSpace(t) != "" {
		chrome.Title = strings.TrimSpace(t)
	}
	if fn, ok := app.GetItem[func(string) string]("pwa", "services", "manifest_path"); ok && fn != nil {
		if m := strings.TrimSpace(fn(reqPath)); m != "" {
			chrome.AppManifestPath = m
		}
	} else if m, ok := app.GetItem[string]("app", "manifest_path"); ok && strings.TrimSpace(m) != "" {
		chrome.AppManifestPath = strings.TrimSpace(m)
	}
	if fn, ok := app.GetItem[func(string) string]("pwa", "services", "favicon_path"); ok && fn != nil {
		if f := strings.TrimSpace(fn(reqPath)); f != "" {
			chrome.FaviconPath = f
		}
	} else if f, ok := app.GetItem[string]("app", "favicon_path"); ok && strings.TrimSpace(f) != "" {
		chrome.FaviconPath = strings.TrimSpace(f)
	}
	if fn, ok := app.GetItem[func(string) string]("pwa", "services", "apple_head"); ok && fn != nil {
		chrome.AppleHead = fn(reqPath)
	}
	if fn, ok := app.GetItem[func(string) string]("pwa", "services", "pwa_head"); ok && fn != nil {
		chrome.PWAHead = fn(reqPath)
	}
	return chrome
}

func buildApplePWAHead(c templateChrome) string {
	var b strings.Builder
	b.WriteString(`<meta name="apple-mobile-web-app-capable" content="yes">`)
	b.WriteString(`<meta name="apple-mobile-web-app-status-bar-style" content="default">`)
	if c.Title != "" {
		b.WriteString(`<meta name="apple-mobile-web-app-title" content="`)
		b.WriteString(html.EscapeString(c.Title))
		b.WriteString(`">`)
	}
	return b.String()
}

func buildPWAHead(c templateChrome) string {
	var b strings.Builder
	if c.FaviconPath != "" {
		b.WriteString(`<link rel="icon" href="`)
		b.WriteString(html.EscapeString(c.FaviconPath))
		b.WriteString(`">`)
	}
	if c.AppManifestPath != "" {
		b.WriteString(`<link rel="manifest" href="`)
		b.WriteString(html.EscapeString(c.AppManifestPath))
		b.WriteString(`">`)
	}
	b.WriteString(buildApplePWAHead(c))
	return b.String()
}

// requestTemplateFuncs builds the per-request html/template.FuncMap bound onto a cloned
// BaseTmpl. Keys must mirror templateStubFuncs so Go's template engine overrides stubs cleanly.
// Notably, query_where replaces '?' placeholders left-to-right with $1..$N while skipping nil
// bind values, m2o falls back to created_by_id, and csrf_token currently returns "".
func requestTemplateFuncs(
	ctx context.Context,
	app *core.App,
	pool *pgxpool.Pool,
	reqPath string,
	query url.Values,
	extra template.FuncMap,
) template.FuncMap {
	chrome := resolveTemplateChrome(app, reqPath)
	slugVal := computeSlug(reqPath)

	appleHead := chrome.AppleHead
	if appleHead == "" {
		appleHead = buildApplePWAHead(chrome)
	}
	pwaHead := chrome.PWAHead
	if pwaHead == "" {
		pwaHead = buildPWAHead(chrome)
	}

	fm := template.FuncMap{
		"csrf_token":        func() string { return "" },
		"title":             func() string { return chrome.Title },
		"app_manifest_path": func() string { return chrome.AppManifestPath },
		"favicon_path":      func() string { return chrome.FaviconPath },
		"apple_pwa_head":    func() template.HTML { return template.HTML(appleHead) },
		"pwa_head":          func() template.HTML { return template.HTML(pwaHead) },
		"path":              func() string { return reqPath },
		"slug":              func() string { return slugVal },
		"param": func(name string) string {
			return query.Get(name)
		},
		"first": firstItem,
		"media_url": func(vpath string) string {
			return resolveMediaURL(ctx, app, vpath)
		},
		"format_datetime": func(val any, _ ...string) string {
			return formatTimeValueIn(val, dateTimeSecondsLayout, usersLib.Location(app, ctx))
		},
		"format_date": func(val any, _ ...string) string {
			return formatTimeValueIn(val, dateLayout, usersLib.Location(app, ctx))
		},
		"markdown":        renderMarkdownSafe,
		"markdown_unsafe": renderMarkdownUnsafe,
		"query": func(table string, args ...int) ([]map[string]any, error) {
			if pool == nil {
				return nil, nil
			}
			limit := 10
			offset := 0
			if len(args) >= 1 && args[0] > 0 {
				limit = args[0]
			}
			if len(args) >= 2 && args[1] >= 0 {
				offset = args[1]
			}
			qt, err := quoteTableIdent(table)
			if err != nil {
				return nil, err
			}
			sqlText := fmt.Sprintf("SELECT * FROM %s LIMIT $1 OFFSET $2", qt)
			return queryMaps(ctx, pool, sqlText, limit, offset)
		},
		"query_where": func(table, whereClause string, bind ...any) ([]map[string]any, error) {
			if pool == nil {
				return nil, nil
			}
			qt, err := quoteTableIdent(table)
			if err != nil {
				return nil, err
			}
			wc := strings.TrimSpace(whereClause)
			if wc == "" {
				return nil, errors.New("where clause cannot be empty")
			}
			var qargs []any
			for _, arg := range bind {
				if arg == nil {
					continue
				}
				if strings.Contains(wc, "?") {
					wc = strings.Replace(wc, "?", fmt.Sprintf("$%d", len(qargs)+1), 1)
				}
				qargs = append(qargs, arg)
			}
			sqlText := fmt.Sprintf("SELECT * FROM %s WHERE %s", qt, wc)
			return queryMaps(ctx, pool, sqlText, qargs...)
		},
		"m2m_list": func(leftTable, m2mTable, rightTable string, id any) ([]map[string]any, error) {
			if pool == nil {
				return nil, nil
			}
			qM2M, err := quoteTableIdent(m2mTable)
			if err != nil {
				return nil, err
			}
			qRight, err := quoteTableIdent(rightTable)
			if err != nil {
				return nil, err
			}
			leftCol, err := fkColumnName(leftTable)
			if err != nil {
				return nil, err
			}
			rightCol, err := fkColumnName(rightTable)
			if err != nil {
				return nil, err
			}
			sqlText := fmt.Sprintf(
				`SELECT _r.* FROM %s AS _r JOIN %s AS _m ON _m.%s = _r.id WHERE _m.%s = $1`,
				qRight, qM2M, rightCol, leftCol,
			)
			return queryMaps(ctx, pool, sqlText, id)
		},
		"m2o": func(leftTable, rightTable string, id any) (map[string]any, error) {
			if pool == nil {
				return nil, nil
			}
			qLeft, err := quoteTableIdent(leftTable)
			if err != nil {
				return nil, err
			}
			qRight, err := quoteTableIdent(rightTable)
			if err != nil {
				return nil, err
			}
			leftRows, err := queryMaps(ctx, pool, fmt.Sprintf("SELECT * FROM %s WHERE id = $1 LIMIT 1", qLeft), id)
			if err != nil || len(leftRows) == 0 {
				return nil, err
			}
			leftRow := leftRows[0]
			fkKey := fkBaseName(rightTable)
			fkVal, ok := leftRow[fkKey]
			if !ok || fkVal == nil {
				fkVal, ok = leftRow["created_by_id"]
			}
			if !ok || fkVal == nil {
				return nil, nil
			}
			rightRows, err := queryMaps(ctx, pool, fmt.Sprintf("SELECT * FROM %s WHERE id = $1 LIMIT 1", qRight), fkVal)
			if err != nil || len(rightRows) == 0 {
				return nil, err
			}
			return rightRows[0], nil
		},
		"get": func(table string, id any) (map[string]any, error) {
			if pool == nil {
				return nil, nil
			}
			qt, err := quoteTableIdent(table)
			if err != nil {
				return nil, err
			}
			rows, err := queryMaps(ctx, pool, fmt.Sprintf("SELECT * FROM %s WHERE id = $1 LIMIT 1", qt), id)
			if err != nil || len(rows) == 0 {
				return nil, err
			}
			return rows[0], nil
		},
	}
	maps.Copy(fm, extra)
	return fm
}

func computeSlug(reqPath string) string {
	trimmed := strings.TrimRight(reqPath, "/")
	if trimmed == "" {
		return ""
	}
	idx := strings.LastIndexByte(trimmed, '/')
	if idx < 0 {
		return trimmed
	}
	return trimmed[idx+1:]
}

func firstItem(slice any) any {
	if slice == nil {
		return nil
	}
	switch v := slice.(type) {
	case []map[string]any:
		if len(v) > 0 {
			return v[0]
		}
	case []any:
		if len(v) > 0 {
			return v[0]
		}
	case []string:
		if len(v) > 0 {
			return v[0]
		}
	}
	return nil
}

func resolveMediaURL(ctx context.Context, app *core.App, rawPath string) string {
	trimmed := strings.TrimSpace(rawPath)
	if app == nil || trimmed == "" || trimmed == "/" {
		return ""
	}
	node, err := fsGetByPath(ctx, app, trimmed)
	if err != nil || node.IsDirectory || node.ID <= 0 {
		return ""
	}
	return fmt.Sprintf("/media/%d", node.ID)
}

func formatDateTimeVal(val any, _ ...string) string {
	return formatTimeValue(val, dateTimeSecondsLayout)
}

func formatDateVal(val any, _ ...string) string {
	return formatTimeValue(val, dateLayout)
}

func formatTimeValue(val any, layout string) string {
	return formatTimeValueIn(val, layout, time.UTC)
}

func formatTimeValueIn(val any, layout string, loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}
	if val == nil {
		return ""
	}
	switch t := val.(type) {
	case time.Time:
		if t.IsZero() {
			return ""
		}
		return t.In(loc).Format(layout)
	case *time.Time:
		if t == nil || t.IsZero() {
			return ""
		}
		return t.In(loc).Format(layout)
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return ""
		}
		for _, candidate := range []string{time.RFC3339Nano, time.RFC3339, dateTimeSecondsLayout, dateLayout} {
			if parsed, err := time.Parse(candidate, s); err == nil {
				return parsed.In(loc).Format(layout)
			}
		}
		return s
	default:
		return fmt.Sprint(val)
	}
}

func renderMarkdownSafe(val any) template.HTML {
	raw := stringifyMarkdownInput(val)
	if raw == "" {
		return ""
	}
	return template.HTML(larivmarkdown.RenderSafe(raw))
}

func renderMarkdownUnsafe(val any) template.HTML {
	raw := stringifyMarkdownInput(val)
	if raw == "" {
		return ""
	}
	exts := parser.CommonExtensions | parser.AutoHeadingIDs | parser.NoEmptyLineBeforeBlock
	p := parser.NewWithExtensions(exts)
	doc := p.Parse([]byte(raw))
	renderer := mdhtml.NewRenderer(mdhtml.RendererOptions{Flags: mdhtml.CommonFlags})
	return template.HTML(markdown.Render(doc, renderer))
}

func stringifyMarkdownInput(val any) string {
	switch v := val.(type) {
	case nil:
		return ""
	case string:
		return v
	default:
		return fmt.Sprint(v)
	}
}

func quoteTableIdent(ident string) (string, error) {
	clean := strings.TrimSpace(ident)
	if !validSQLIdentRE.MatchString(clean) {
		return "", fmt.Errorf("invalid SQL table identifier %q", ident)
	}
	parts := strings.Split(clean, ".")
	for i, part := range parts {
		parts[i] = `"` + part + `"`
	}
	return strings.Join(parts, "."), nil
}

func fkBaseName(table string) string {
	base := strings.TrimSpace(table)
	if idx := strings.LastIndexByte(base, '.'); idx >= 0 {
		base = base[idx+1:]
	}
	base = strings.TrimSuffix(base, "s")
	return base + "_id"
}

func fkColumnName(table string) (string, error) {
	col := fkBaseName(table)
	if !validSQLColRE.MatchString(col) {
		return "", fmt.Errorf("invalid SQL column identifier %q", col)
	}
	return `"` + col + `"`, nil
}

func queryMaps(ctx context.Context, pool *pgxpool.Pool, sqlText string, args ...any) ([]map[string]any, error) {
	rows, err := pool.Query(ctx, sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	descs := rows.FieldDescriptions()
	var result []map[string]any
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, err
		}
		rowMap := make(map[string]any, len(descs))
		for i, fd := range descs {
			rowMap[string(fd.Name)] = vals[i]
		}
		result = append(result, rowMap)
	}
	return result, rows.Err()
}
