package lib

import (
	"bytes"
	_ "embed"
	"html"
	"html/template"
	"strings"
)

//go:embed assets/book.css
var defaultBookCSS []byte

//go:embed assets/book.js
var defaultBookJS []byte

//go:embed assets/page.html.tmpl
var pageTemplateSource string

//go:embed assets/404.html.tmpl
var notFoundTemplateSource string

var (
	pageTmpl     = template.Must(template.New("page").Parse(pageTemplateSource))
	notFoundTmpl = template.Must(template.New("404").Parse(notFoundTemplateSource))
)

type pageData struct {
	Language         string
	PageTitle        string
	BookTitle        string
	Description      string
	SiteURL          string
	RootPrefix       string
	AdditionalCSS    []string
	AdditionalJS     []string
	GitRepositoryURL string
	SidebarHTML      template.HTML
	ContentHTML      template.HTML
	Prev             *NavRef
	PrevHref         string
	Next             *NavRef
	NextHref         string
}

func renderSidebarHTML(items []SummaryItem, currentOutDir, activeOutPath string) template.HTML {
	var b strings.Builder
	writeSidebarList(&b, items, currentOutDir, activeOutPath)
	return template.HTML(b.String())
}

func writeSidebarList(b *strings.Builder, items []SummaryItem, currentOutDir, activeOutPath string) {
	b.WriteString(`<ul class="book-nav-list">`)
	for _, it := range items {
		switch it.Kind {
		case ItemHeading:
			b.WriteString(`<li class="book-nav-heading">`)
			b.WriteString(html.EscapeString(it.Title))
			b.WriteString(`</li>`)
		case ItemSeparator:
			b.WriteString(`<li><hr class="book-nav-sep"></li>`)
		case ItemChapter:
			b.WriteString(`<li>`)
			if it.Draft || it.OutputPath == "" {
				b.WriteString(`<span class="book-nav-draft">`)
				if it.Number != "" {
					b.WriteString(`<span class="book-nav-num">`)
					b.WriteString(html.EscapeString(it.Number))
					b.WriteString(`</span>`)
				}
				b.WriteString(html.EscapeString(it.Title))
				b.WriteString(`</span>`)
			} else {
				href := relativePath(currentOutDir, it.OutputPath)
				cls := "book-nav-link"
				if it.OutputPath == activeOutPath {
					cls += " active"
				}
				b.WriteString(`<a class="`)
				b.WriteString(cls)
				b.WriteString(`" href="`)
				b.WriteString(html.EscapeString(href))
				b.WriteString(`">`)
				if it.Number != "" {
					b.WriteString(`<span class="book-nav-num">`)
					b.WriteString(html.EscapeString(it.Number))
					b.WriteString(`</span>`)
				}
				b.WriteString(html.EscapeString(it.Title))
				b.WriteString(`</a>`)
			}
			if len(it.Children) > 0 {
				writeSidebarList(b, it.Children, currentOutDir, activeOutPath)
			}
			b.WriteString(`</li>`)
		}
	}
	b.WriteString(`</ul>`)
}

func renderPage(data pageData) ([]byte, error) {
	var buf bytes.Buffer
	if err := pageTmpl.Execute(&buf, data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func renderNotFound(cfg Config, siteURL string) ([]byte, error) {
	var buf bytes.Buffer
	err := notFoundTmpl.Execute(&buf, map[string]string{
		"Language":  cfg.Book.Language,
		"BookTitle": cfg.Book.Title,
		"SiteURL":   siteURL,
	})
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
