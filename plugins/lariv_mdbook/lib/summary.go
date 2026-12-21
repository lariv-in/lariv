package lib

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

// ItemKind distinguishes headings, separators, and chapters in SUMMARY.md.
type ItemKind int

const (
	ItemHeading ItemKind = iota
	ItemSeparator
	ItemChapter
)

// SummaryItem is one entry rendered in the book sidebar.
type SummaryItem struct {
	Kind       ItemKind
	Title      string
	SourcePath string // Relative path under src/, e.g. "chapter/intro.md" (empty for draft/heading/separator).
	OutputPath string // Relative HTML path under build root, e.g. "chapter/intro.html".
	Number     string // Hierarchical section number, e.g. "1.2.", empty for unnumbered items.
	Numbered   bool   // True for list items (- [...]), false for bare prefix/suffix links.
	Draft      bool
	Children   []SummaryItem
}

// NavChapter is a flat ordered chapter entry used for linear prev/next navigation and rendering.
type NavChapter struct {
	Title      string
	SourcePath string
	OutputPath string
	Number     string
	Prev       *NavRef
	Next       *NavRef
}

// NavRef points to an adjacent chapter in reading order.
type NavRef struct {
	Title      string
	OutputPath string
}

// Summary holds the parsed SUMMARY.md tree and flat ordered chapter list.
type Summary struct {
	Title    string
	Items    []SummaryItem
	Chapters []NavChapter
}

var (
	summaryLinkRE = regexp.MustCompile(`^\[([^\]]+)\]\(([^)]*)\)$`)
	summaryListRE = regexp.MustCompile(`^(\s*)[-*+]\s+(.*)$`)
)

// ParseSummary parses mdBook SUMMARY.md content into a sidebar tree and flat chapter list.
func ParseSummary(content string) (Summary, error) {
	var summary Summary
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")

	type stackEntry struct {
		indent int
		item   *SummaryItem
	}
	var rootItems []SummaryItem
	var stack []stackEntry
	inNumberedSection := false
	seenFirstHeading := false

	appendNested := func(indent int, item SummaryItem) *SummaryItem {
		for len(stack) > 0 && indent <= stack[len(stack)-1].indent {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			rootItems = append(rootItems, item)
			ptr := &rootItems[len(rootItems)-1]
			stack = append(stack, stackEntry{indent: indent, item: ptr})
			return ptr
		}
		parent := stack[len(stack)-1].item
		parent.Children = append(parent.Children, item)
		ptr := &parent.Children[len(parent.Children)-1]
		stack = append(stack, stackEntry{indent: indent, item: ptr})
		return ptr
	}

	for lineNo, rawLine := range lines {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" {
			continue
		}
		if trimmed == "---" || trimmed == "***" || trimmed == "___" {
			stack = nil
			rootItems = append(rootItems, SummaryItem{Kind: ItemSeparator})
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			heading := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			if !seenFirstHeading && strings.EqualFold(heading, "Summary") {
				summary.Title = heading
				seenFirstHeading = true
				continue
			}
			seenFirstHeading = true
			stack = nil
			inNumberedSection = true
			rootItems = append(rootItems, SummaryItem{
				Kind:  ItemHeading,
				Title: heading,
			})
			continue
		}
		if m := summaryListRE.FindStringSubmatch(rawLine); m != nil {
			indent := countIndent(m[1])
			body := strings.TrimSpace(m[2])
			item, err := parseSummaryLink(body, lineNo+1)
			if err != nil {
				return Summary{}, err
			}
			item.Numbered = true
			inNumberedSection = true
			appendNested(indent, item)
			continue
		}
		if m := summaryLinkRE.FindStringSubmatch(trimmed); m != nil {
			item, err := parseSummaryLink(trimmed, lineNo+1)
			if err != nil {
				return Summary{}, err
			}
			stack = nil
			if !inNumberedSection {
				// Prefix chapter (unnumbered).
				item.Number = ""
			}
			rootItems = append(rootItems, item)
			continue
		}
	}

	// Assign hierarchical section numbers to numbered list items only (skipping prefix/suffix unnumbered links).
	counters := []int{}
	var flat []NavChapter
	assignNumbers(rootItems, &counters, &flat, false)

	// Wire prev/next pointers.
	for i := range flat {
		if i > 0 {
			flat[i].Prev = &NavRef{Title: flat[i-1].Title, OutputPath: flat[i-1].OutputPath}
		}
		if i+1 < len(flat) {
			flat[i].Next = &NavRef{Title: flat[i+1].Title, OutputPath: flat[i+1].OutputPath}
		}
	}

	summary.Items = rootItems
	summary.Chapters = flat
	return summary, nil
}

func countIndent(ws string) int {
	n := 0
	for _, r := range ws {
		if r == '\t' {
			n += 4
		} else {
			n++
		}
	}
	return n
}

func parseSummaryLink(raw string, lineNo int) (SummaryItem, error) {
	m := summaryLinkRE.FindStringSubmatch(strings.TrimSpace(raw))
	if m == nil {
		return SummaryItem{}, fmt.Errorf("SUMMARY.md line %d: invalid link %q", lineNo, raw)
	}
	title := strings.TrimSpace(m[1])
	target := strings.TrimSpace(m[2])
	if target == "" {
		return SummaryItem{
			Kind:  ItemChapter,
			Title: title,
			Draft: true,
		}, nil
	}
	srcPath, err := cleanRelativePath(strings.TrimPrefix(target, "./"), "")
	if err != nil || srcPath == "" {
		return SummaryItem{}, fmt.Errorf("SUMMARY.md line %d: invalid chapter path %q", lineNo, target)
	}
	return SummaryItem{
		Kind:       ItemChapter,
		Title:      title,
		SourcePath: srcPath,
		OutputPath: markdownToHTMLPath(srcPath),
	}, nil
}

func assignNumbers(items []SummaryItem, counters *[]int, flat *[]NavChapter, insideChild bool) {
	for i := range items {
		it := &items[i]
		switch it.Kind {
		case ItemHeading:
			// Reset numbering under a new top-level section heading.
			continue
		case ItemSeparator:
			continue
		case ItemChapter:
			hasChildren := len(it.Children) > 0
			if it.Numbered || insideChild {
				depth := len(*counters)
				if !insideChild {
					if depth == 0 {
						*counters = append(*counters, 1)
					} else {
						(*counters)[0]++
						*counters = (*counters)[:1]
					}
				} else {
					(*counters)[depth-1]++
				}
				parts := make([]string, len(*counters))
				for idx, v := range *counters {
					parts[idx] = fmt.Sprintf("%d", v)
				}
				it.Number = strings.Join(parts, ".") + "."
			}
			if !it.Draft && it.SourcePath != "" {
				*flat = append(*flat, NavChapter{
					Title:      it.Title,
					SourcePath: it.SourcePath,
					OutputPath: it.OutputPath,
					Number:     it.Number,
				})
			}
			if hasChildren {
				*counters = append(*counters, 0)
				assignNumbers(it.Children, counters, flat, true)
				*counters = (*counters)[:len(*counters)-1]
			}
		}
	}
}

// markdownToHTMLPath converts a chapter source path (e.g. "guide/README.md" or "intro.md")
// into its relative HTML output path.
func markdownToHTMLPath(srcPath string) string {
	cleaned := path.Clean(srcPath)
	ext := strings.ToLower(path.Ext(cleaned))
	if ext == ".md" || ext == ".markdown" {
		base := strings.TrimSuffix(cleaned, path.Ext(cleaned))
		if strings.EqualFold(path.Base(base), "README") {
			dir := path.Dir(base)
			if dir == "." {
				return "index.html"
			}
			return path.Join(dir, "index.html")
		}
		return base + ".html"
	}
	return cleaned
}
