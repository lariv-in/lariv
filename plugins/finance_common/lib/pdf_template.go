package lib

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"text/template"
	"time"

	"github.com/lariv-in/lariv/core"
	filesystem "github.com/lariv-in/lariv/plugins/filesystem/lib"
	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

// This file is the shared Typst template engine for every PDF document
// (invoices, purchases, stock movements, ID cards). Templates are Go
// text/template sources whose data is a map[string]any built by TemplateData
// from a typed context struct. Field names are PascalCase and match the keys the
// Rust (minijinja) templates used, so a template differs only in syntax.
//
// Missing names follow the minijinja SemiStrict rule: testing an undefined name
// (`{{ if .Sites }}`) is fine and false, but printing one is an error.

// noValueMarker is what text/template prints for a nil / missing map value.
const noValueMarker = "<no value>"

// TypstMarkup escapes text placed in Typst markup. An unescaped `@` starts a
// label, so a raw email address would fail to compile.
func TypstMarkup(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case '\\', '#', '[', ']', '*', '_', '`', '$', '@', '<', '>':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// TypstString escapes text placed inside a Typst "..." string literal. Typst
// only recognises \\, \", \n, \r and \t there, so markup escapes must not be used.
func TypstString(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case '\\', '"':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// NumToWords spells n in English words using the same converter as the invoice
// amount-in-words line, for example "One Thousand Two Hundred".
func NumToWords(n int64) string { return intToWords(n) }

// NumToWordsAnd is NumToWords with "and" before a trailing sub-hundred part
// ("One Thousand Two Hundred and Five").
func NumToWordsAnd(n int64) string {
	abs := n
	if abs < 0 {
		abs = -abs
	}
	rest := abs % 100
	if abs <= 100 || rest == 0 {
		return intToWords(n)
	}
	prefix := ""
	if n < 0 {
		prefix = "Minus "
	}
	return prefix + intToWords(abs-rest) + " and " + intToWords(rest)
}

// NumToWordsRupeesInt spells a whole-rupee amount, for example "Rupees Five Only".
func NumToWordsRupeesInt(n int64) string {
	d, err := formula.ParseDecimal(strconv.FormatInt(n, 10))
	if err != nil {
		return ""
	}
	return NumToWordsRupees(d)
}

// TemplateData turns a typed context into the map text/template renders. The
// struct's json tags are the template names. Whole numbers become int64 so a
// zero id is falsy, as in Jinja.
func TemplateData(v any) (map[string]any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("serialize PDF context: %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out map[string]any
	if err := dec.Decode(&out); err != nil {
		return nil, fmt.Errorf("decode PDF context: %w", err)
	}
	if out == nil {
		return nil, errors.New("PDF context is not an object")
	}
	normalizeNumbers(out)
	return out, nil
}

// MergeExtras copies extra keys into data without overwriting existing ones,
// matching how the Rust addons merged context (`entry(key).or_insert`).
func MergeExtras(data, extras map[string]any) {
	for key, value := range extras {
		if _, exists := data[key]; !exists {
			data[key] = value
		}
	}
}

// normalizeNumbers converts json.Number values decoded from JSON into int64 when
// lossless, falling back to float64 or the raw string, so zero IDs evaluate falsy.
func normalizeNumbers(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, item := range t {
			t[k] = normalizeNumbers(item)
		}
		return t
	case []any:
		for i, item := range t {
			t[i] = normalizeNumbers(item)
		}
		return t
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return i
		}
		if f, err := t.Float64(); err == nil {
			return f
		}
		return t.String()
	default:
		return v
	}
}

// PDFAssets collects the images a template pulls in (vnodeImage, urlImage).
// Typst compiles in the browser, so assets travel as a filename -> base64 map.
type PDFAssets struct {
	mu    sync.Mutex
	files map[string]string
}

// Add registers file bytes under name (idempotent).
func (a *PDFAssets) Add(name string, data []byte) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.files == nil {
		a.files = map[string]string{}
	}
	a.files[name] = base64.StdEncoding.EncodeToString(data)
}

// JSON returns the asset map the lariv-typst component expects, or "" when empty.
func (a *PDFAssets) JSON() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.files) == 0 {
		return ""
	}
	raw, err := json.Marshal(a.files)
	if err != nil {
		return ""
	}
	return string(raw)
}

// PDFFuncOptions configures the per-render template functions.
type PDFFuncOptions struct {
	// App and Ctx enable vnodeImage; Assets receives the image bytes.
	App    *core.App
	Ctx    context.Context
	Assets *PDFAssets
	// GrandTotalWords, when set, backs invoiceGrandTotalWords()/purchaseGrandTotalWords().
	GrandTotalWords string
	// AllowURLImages enables urlImage, which fetches remote images.
	AllowURLImages bool
}

// PDFFuncs returns the template functions shared by every document type:
//
//	typst, typstStr           escape markup / string literals (minijinja filters of the same name)
//	num2words, num2wordsAnd, num2wordsRupees
//	invoiceGrandTotalWords, purchaseGrandTotalWords
//	vnodeImage, urlImage      register an image and return its filename
//	replace, upper, lower, trim, default, join, string   Jinja-filter equivalents
func PDFFuncs(opts PDFFuncOptions) template.FuncMap {
	words := opts.GrandTotalWords
	fm := template.FuncMap{
		"typst":                   func(v any) string { return TypstMarkup(toText(v)) },
		"typstStr":                func(v any) string { return TypstString(toText(v)) },
		"num2words":               func(v any) (string, error) { n, err := toInt64(v); return NumToWords(n), err },
		"num2wordsAnd":            func(v any) (string, error) { n, err := toInt64(v); return NumToWordsAnd(n), err },
		"num2wordsRupees":         func(v any) (string, error) { n, err := toInt64(v); return NumToWordsRupeesInt(n), err },
		"invoiceGrandTotalWords":  func() string { return words },
		"purchaseGrandTotalWords": func() string { return words },
		"replace":                 func(v any, old, repl string) string { return strings.ReplaceAll(toText(v), old, repl) },
		"upper":                   func(v any) string { return strings.ToUpper(toText(v)) },
		"lower":                   func(v any) string { return strings.ToLower(toText(v)) },
		"trim":                    func(v any) string { return strings.TrimSpace(toText(v)) },
		"string":                  toText,
		"default": func(v any, def any) any {
			if truthy(v) {
				return v
			}
			return def
		},
		"join": func(v any, sep string) string {
			items, _ := v.([]any)
			parts := make([]string, 0, len(items))
			for _, item := range items {
				parts = append(parts, toText(item))
			}
			return strings.Join(parts, sep)
		},
		"vnodeImage": func(v any) (string, error) {
			if opts.App == nil || opts.Assets == nil {
				return "", errors.New("vnodeImage is not available in this template")
			}
			id, err := toInt64(v)
			if err != nil {
				return "", err
			}
			return addVnodeImage(opts.Ctx, opts.App, opts.Assets, id)
		},
		"urlImage": func(url string) (string, error) {
			if !opts.AllowURLImages || opts.Assets == nil {
				return "", errors.New("urlImage is not available in this template")
			}
			return addURLImage(opts.Ctx, opts.Assets, url)
		},
	}
	for name, fn := range jinjaHelperFuncs() {
		fm[name] = fn
	}
	return fm
}

func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case string:
		return t != ""
	case bool:
		return t
	case int64:
		return t != 0
	case int:
		return t != 0
	case float64:
		return t != 0
	case []any:
		return len(t) > 0
	case map[string]any:
		return len(t) > 0
	default:
		return true
	}
}

func toText(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	default:
		return fmt.Sprint(t)
	}
}

func toInt64(v any) (int64, error) {
	switch t := v.(type) {
	case int64:
		return t, nil
	case int:
		return int64(t), nil
	case int32:
		return int64(t), nil
	case float64:
		return int64(t), nil
	case *int64:
		if t == nil {
			return 0, nil
		}
		return *t, nil
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("expected a whole number, got %q", t)
		}
		return n, nil
	case nil:
		return 0, nil
	default:
		return 0, fmt.Errorf("expected a whole number, got %T", v)
	}
}

func addVnodeImage(ctx context.Context, app *core.App, assets *PDFAssets, id int64) (string, error) {
	if id <= 0 {
		return "", errors.New("vnodeImage: invalid file id")
	}
	open, found := app.GetItem[filesystem.OpenNodeFunc]("filesystem", "services", "open_node")
	if !found || open == nil {
		return "", errors.New("vnodeImage: filesystem service is unavailable")
	}
	rc, info, _, err := open(ctx, id)
	if err != nil {
		return "", fmt.Errorf("vnodeImage %d: %w", id, err)
	}
	defer rc.Close()
	if info.IsDirectory {
		return "", fmt.Errorf("vnodeImage %d: is a directory", id)
	}
	data, err := io.ReadAll(io.LimitReader(rc, maxImageBytes+1))
	if err != nil {
		return "", fmt.Errorf("vnodeImage %d: %w", id, err)
	}
	if len(data) == 0 || len(data) > maxImageBytes {
		return "", fmt.Errorf("vnodeImage %d: empty or larger than %d bytes", id, maxImageBytes)
	}
	name := fmt.Sprintf("vnode-%d%s", id, path.Ext(info.Name))
	assets.Add(name, data)
	return name, nil
}

const maxImageBytes = 10 << 20

func addURLImage(ctx context.Context, assets *PDFAssets, rawURL string) (string, error) {
	rawURL = strings.TrimSpace(rawURL)
	if !strings.HasPrefix(rawURL, "https://") && !strings.HasPrefix(rawURL, "http://") {
		return "", fmt.Errorf("urlImage: %q is not an http(s) URL", rawURL)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", fmt.Errorf("urlImage: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("urlImage: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("urlImage: %s returned %s", rawURL, resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxImageBytes+1))
	if err != nil {
		return "", fmt.Errorf("urlImage: %w", err)
	}
	if len(data) == 0 || len(data) > maxImageBytes {
		return "", fmt.Errorf("urlImage: empty or larger than %d bytes", maxImageBytes)
	}
	ext, ok := imageExtension(data)
	if !ok {
		return "", fmt.Errorf("urlImage: %s is not an image", rawURL)
	}
	sum := sha256.Sum256([]byte(rawURL))
	name := "url-" + hex.EncodeToString(sum[:8]) + ext
	assets.Add(name, data)
	return name, nil
}

func imageExtension(data []byte) (string, bool) {
	switch http.DetectContentType(data) {
	case "image/png":
		return ".png", true
	case "image/jpeg":
		return ".jpg", true
	case "image/gif":
		return ".gif", true
	case "image/webp":
		return ".webp", true
	}
	head := data
	if len(head) > 512 {
		head = head[:512]
	}
	if bytes.Contains(bytes.ToLower(head), []byte("<svg")) {
		return ".svg", true
	}
	return "", false
}

// RenderTypstTemplate parses src as a text/template and executes it against
// data. Printing an undefined name is an error, like minijinja SemiStrict. A
// template still in Jinja syntax (saved by the Rust version) fails with a hint
// to convert it with scripts/jinja_to_gotemplate.py.
func RenderTypstTemplate(name, src string, data map[string]any, funcs template.FuncMap) (string, error) {
	if err := RejectJinjaStatements(src); err != nil {
		return "", fmt.Errorf("invalid %s template: %w", name, err)
	}
	tmpl, err := template.New(name).Funcs(funcs).Parse(src)
	if err != nil {
		return "", JinjaHintError(src, fmt.Errorf("invalid %s template: %w", name, err))
	}
	var out bytes.Buffer
	if err := tmpl.Execute(&out, data); err != nil {
		return "", JinjaHintError(src, fmt.Errorf("rendering %s template failed: %w", name, err))
	}
	rendered := out.String()
	if i := strings.Index(rendered, noValueMarker); i >= 0 {
		return "", fmt.Errorf("rendering %s template failed: a name used in the template is undefined (near %q)",
			name, snippetAround(rendered, i))
	}
	return rendered, nil
}

func snippetAround(s string, at int) string {
	start := max(0, at-40)
	end := min(len(s), at+40)
	return strings.ReplaceAll(s[start:end], "\n", " ")
}
