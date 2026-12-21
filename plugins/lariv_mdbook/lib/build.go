package lib

import (
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"

	larivmarkdown "github.com/lariv-in/lariv/plugins/lariv_markdown/lib"
)

// Options configures a pure-Go book build.
type Options struct {
	// SiteURL overrides [output.html].site-url when non-empty (e.g. "/book/").
	SiteURL string
}

// File is one generated static file relative to the book output root.
type File struct {
	Path string
	Data []byte
}

// Result holds the built book config and output files.
type Result struct {
	Config Config
	Files  []File
}

// MissingSummaryError reports that {src}/SUMMARY.md was not found in the source tree.
type MissingSummaryError struct {
	Relative string
}

// Error implements error.
func (e *MissingSummaryError) Error() string {
	return fmt.Sprintf("missing summary file %q", e.Relative)
}

type searchDoc struct {
	Title string `json:"title"`
	Path  string `json:"path"`
	Body  string `json:"body"`
}

// BuildDir builds an mdBook rooted at the OS directory root.
func BuildDir(root string, opts Options) (*Result, error) {
	return Build(os.DirFS(root), opts)
}

// Build compiles an mdBook contained in fsys into static HTML, CSS, JS, assets, and searchindex.json.
func Build(fsys fs.FS, opts Options) (*Result, error) {
	if fsys == nil {
		return nil, errors.New("book filesystem is nil")
	}
	cfg := DefaultConfig()
	if rawCfg, err := fs.ReadFile(fsys, "book.toml"); err == nil {
		parsed, err := ParseConfig(rawCfg)
		if err != nil {
			return nil, err
		}
		cfg = parsed
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read book.toml: %w", err)
	}

	siteURL := strings.TrimSpace(opts.SiteURL)
	if siteURL == "" {
		siteURL = strings.TrimSpace(cfg.Output.HTML.SiteURL)
	}
	if siteURL == "" {
		siteURL = "/"
	}
	if !strings.HasPrefix(siteURL, "/") {
		siteURL = "/" + siteURL
	}
	if !strings.HasSuffix(siteURL, "/") {
		siteURL += "/"
	}

	summaryRel := path.Join(cfg.Book.Src, "SUMMARY.md")
	summaryBytes, err := fs.ReadFile(fsys, summaryRel)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, &MissingSummaryError{Relative: summaryRel}
		}
		return nil, fmt.Errorf("read %s: %w", summaryRel, err)
	}
	summary, err := ParseSummary(string(summaryBytes))
	if err != nil {
		return nil, err
	}

	out := make(map[string][]byte)
	setOut := func(rel string, data []byte) error {
		cleaned, err := cleanRelativePath(rel, "")
		if err != nil || cleaned == "" {
			return fmt.Errorf("invalid output path %q", rel)
		}
		out[cleaned] = data
		return nil
	}

	if err := setOut("css/book.css", defaultBookCSS); err != nil {
		return nil, err
	}
	if err := setOut("js/book.js", defaultBookJS); err != nil {
		return nil, err
	}

	var extraCSS, extraJS []string
	for _, cssPath := range cfg.Output.HTML.AdditionalCSS {
		data, err := fs.ReadFile(fsys, cssPath)
		if err != nil {
			return nil, fmt.Errorf("read additional-css %q: %w", cssPath, err)
		}
		if err := setOut(cssPath, data); err != nil {
			return nil, err
		}
		extraCSS = append(extraCSS, cssPath)
	}
	for _, jsPath := range cfg.Output.HTML.AdditionalJS {
		data, err := fs.ReadFile(fsys, jsPath)
		if err != nil {
			return nil, fmt.Errorf("read additional-js %q: %w", jsPath, err)
		}
		if err := setOut(jsPath, data); err != nil {
			return nil, err
		}
		extraJS = append(extraJS, jsPath)
	}

	var searchDocs []searchDoc
	var firstHTML []byte
	hasIndex := false

	for _, ch := range summary.Chapters {
		srcFile := path.Join(cfg.Book.Src, ch.SourcePath)
		rawMD, err := fs.ReadFile(fsys, srcFile)
		if err != nil {
			return nil, fmt.Errorf("read chapter %q: %w", srcFile, err)
		}
		renderedHTML := larivmarkdown.RenderSafe(string(rawMD))
		renderedHTML = RewriteLinks(renderedHTML, ch.SourcePath)

		outDir := path.Dir(ch.OutputPath)
		if outDir == "." {
			outDir = ""
		}
		rootPrefix := relativeRootPrefix(outDir)

		var prevHref, nextHref string
		if ch.Prev != nil {
			prevHref = relativePath(outDir, ch.Prev.OutputPath)
		}
		if ch.Next != nil {
			nextHref = relativePath(outDir, ch.Next.OutputPath)
		}

		pageTitle := ch.Title
		if cfg.Book.Title != "" && ch.Title != "" {
			pageTitle = ch.Title + " - " + cfg.Book.Title
		} else if cfg.Book.Title != "" {
			pageTitle = cfg.Book.Title
		}

		pageBytes, err := renderPage(pageData{
			Language:         cfg.Book.Language,
			PageTitle:        pageTitle,
			BookTitle:        cfg.Book.Title,
			Description:      cfg.Book.Description,
			SiteURL:          siteURL,
			RootPrefix:       rootPrefix,
			AdditionalCSS:    extraCSS,
			AdditionalJS:     extraJS,
			GitRepositoryURL: cfg.Output.HTML.GitRepositoryURL,
			SidebarHTML:      renderSidebarHTML(summary.Items, outDir, ch.OutputPath),
			ContentHTML:      template.HTML(renderedHTML),
			Prev:             ch.Prev,
			PrevHref:         prevHref,
			Next:             ch.Next,
			NextHref:         nextHref,
		})
		if err != nil {
			return nil, fmt.Errorf("render chapter %q: %w", ch.OutputPath, err)
		}
		if err := setOut(ch.OutputPath, pageBytes); err != nil {
			return nil, err
		}
		if ch.OutputPath == "index.html" {
			hasIndex = true
		}
		if firstHTML == nil {
			firstHTML = pageBytes
		}
		searchDocs = append(searchDocs, searchDoc{
			Title: ch.Title,
			Path:  ch.OutputPath,
			Body:  ExtractPlainText(renderedHTML),
		})
	}

	if !hasIndex {
		if firstHTML == nil {
			return nil, errors.New("book SUMMARY.md has no chapters to build index.html")
		}
		if err := setOut("index.html", firstHTML); err != nil {
			return nil, err
		}
	}

	// Copy non-Markdown static assets living under {src}/.
	if err := fs.WalkDir(fsys, cfg.Book.Src, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		rel := strings.TrimPrefix(p, cfg.Book.Src)
		rel = strings.TrimPrefix(rel, "/")
		if rel == "" {
			return nil
		}
		ext := strings.ToLower(path.Ext(rel))
		if ext == ".md" || ext == ".markdown" {
			return nil
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		return setOut(rel, data)
	}); err != nil {
		return nil, fmt.Errorf("copy static assets: %w", err)
	}

	notFoundBytes, err := renderNotFound(cfg, siteURL)
	if err != nil {
		return nil, fmt.Errorf("render 404.html: %w", err)
	}
	if err := setOut("404.html", notFoundBytes); err != nil {
		return nil, err
	}

	searchBytes, err := json.Marshal(searchDocs)
	if err != nil {
		return nil, fmt.Errorf("marshal searchindex.json: %w", err)
	}
	if err := setOut("searchindex.json", searchBytes); err != nil {
		return nil, err
	}

	keys := make([]string, 0, len(out))
	for k := range out {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	files := make([]File, 0, len(keys))
	for _, k := range keys {
		files = append(files, File{Path: k, Data: out[k]})
	}
	return &Result{Config: cfg, Files: files}, nil
}

func relativeRootPrefix(outDir string) string {
	if outDir == "" || outDir == "." {
		return ""
	}
	depth := strings.Count(path.Clean(outDir), "/") + 1
	return strings.Repeat("../", depth)
}
