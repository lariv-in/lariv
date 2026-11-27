package lib

import (
	"bytes"
	"context"
	"fmt"
	stdhtml "html"
	"io"
	"strings"

	"github.com/lariv-in/lariv/core"
	"golang.org/x/net/html"
)

const slotMarker = "<!--lariv:web-components-->"
const slotCommentText = "lariv:web-components"

// NotFoundError lists custom-element tags that were used but not registered.
type NotFoundError struct {
	Tags []string
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("web components not registered: %s", strings.Join(e.Tags, ", "))
}

// SlotError reports a duplicated loader slot.
type SlotError struct {
	Message string
}

func (e *SlotError) Error() string {
	return e.Message
}

type scanResult struct {
	tags         []string
	slotCount    int
	slotStart    int
	slotEnd      int
	slotInHead   bool
	headClosePos int
	htmlOpenEnd  int
}

// Check scans htmlBytes for custom elements and reports unregistered tags.
// It does not fill the loader slot.
func Check(htmlBytes []byte, reg Registry) error {
	result, err := scanHTML(htmlBytes)
	if err != nil {
		return err
	}
	return missingComponents(result.tags, reg)
}

func scanHTML(htmlBytes []byte) (scanResult, error) {
	z := html.NewTokenizer(bytes.NewReader(htmlBytes))
	seen := make(map[string]struct{})
	result := scanResult{
		slotStart:    -1,
		slotEnd:      -1,
		headClosePos: -1,
		htmlOpenEnd:  -1,
	}
	var ignoreDepth int
	var offset int
	var inHead bool

	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			if z.Err() == io.EOF {
				return result, nil
			}
			return scanResult{}, z.Err()
		}
		tokenStart := offset
		offset += len(z.Raw())

		switch tt {
		case html.StartTagToken, html.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			tag := string(name)
			collecting := ignoreDepth == 0
			if tag == "script" || tag == "style" {
				if tt == html.StartTagToken {
					ignoreDepth++
				}
			}
			if collecting {
				if tt == html.StartTagToken {
					if tag == "head" {
						inHead = true
					}
					if tag == "html" && result.htmlOpenEnd < 0 {
						result.htmlOpenEnd = offset
					}
				}
				collectTag(&result.tags, seen, tag)
				if hasAttr {
					for {
						key, val, more := z.TagAttr()
						if string(key) == "is" {
							collectTag(&result.tags, seen, string(val))
						}
						if !more {
							break
						}
					}
				}
			} else if hasAttr {
				// Drain attributes so the tokenizer stays in sync.
				for {
					_, _, more := z.TagAttr()
					if !more {
						break
					}
				}
			}

		case html.EndTagToken:
			name, _ := z.TagName()
			tag := string(name)
			if (tag == "script" || tag == "style") && ignoreDepth > 0 {
				ignoreDepth--
			} else if ignoreDepth == 0 && tag == "head" {
				inHead = false
				if result.headClosePos < 0 {
					result.headClosePos = tokenStart
				}
			}

		case html.CommentToken:
			if string(z.Text()) == slotCommentText {
				result.slotCount++
				if result.slotCount == 1 {
					result.slotStart = tokenStart
					result.slotEnd = offset
					result.slotInHead = inHead
				}
			}
		}
	}
}

func collectTag(tags *[]string, seen map[string]struct{}, tag string) {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if tag == "" || !strings.ContainsRune(tag, '-') {
		return
	}
	if _, reserved := reservedCustomElementNames[tag]; reserved {
		return
	}
	if _, ok := seen[tag]; ok {
		return
	}
	seen[tag] = struct{}{}
	*tags = append(*tags, tag)
}

func missingComponents(tags []string, reg Registry) error {
	var missing []string
	for _, tag := range tags {
		if _, ok := reg[tag]; !ok {
			missing = append(missing, tag)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return &NotFoundError{Tags: missing}
}

func insertAndStrip(src []byte, insertPos int, insertion string, stripStart, stripEnd int) []byte {
	var b bytes.Buffer
	if stripStart < 0 {
		b.Grow(len(src) + len(insertion))
		b.Write(src[:insertPos])
		b.WriteString(insertion)
		b.Write(src[insertPos:])
		return b.Bytes()
	}

	b.Grow(len(src) + len(insertion) - (stripEnd - stripStart))
	if insertPos <= stripStart {
		b.Write(src[:insertPos])
		b.WriteString(insertion)
		b.Write(src[insertPos:stripStart])
		b.Write(src[stripEnd:])
	} else if insertPos >= stripEnd {
		b.Write(src[:stripStart])
		b.Write(src[stripEnd:insertPos])
		b.WriteString(insertion)
		b.Write(src[insertPos:])
	} else {
		b.Write(src[:stripStart])
		b.WriteString(insertion)
		b.Write(src[stripEnd:])
	}
	return b.Bytes()
}

func fillSlot(app *core.App, ctx context.Context, htmlBytes []byte, reg Registry, nonce string) ([]byte, error) {
	result, err := scanHTML(htmlBytes)
	if err != nil {
		return nil, err
	}
	if err := missingComponents(result.tags, reg); err != nil {
		return nil, err
	}
	if result.slotCount > 1 {
		return nil, &SlotError{Message: "web components slot comment appears more than once"}
	}
	isFullDoc := result.headClosePos >= 0 || result.htmlOpenEnd >= 0
	if len(result.tags) == 0 && !isFullDoc {
		if result.slotCount == 0 {
			return htmlBytes, nil
		}
		return insertAndStrip(htmlBytes, 0, "", result.slotStart, result.slotEnd), nil
	}

	var headNodes string
	if isFullDoc {
		headNodes, err = RenderHeadNodes(app, ctx)
		if err != nil {
			return nil, err
		}
	}

	scripts, err := buildScriptTags(app, result.tags, reg, nonce)
	if err != nil {
		return nil, err
	}
	routes, err := routesScript(app)
	if err != nil {
		return nil, err
	}
	payload := headNodes + routes + scripts

	switch {
	case result.slotCount == 1 && result.slotInHead:
		return insertAndStrip(htmlBytes, result.slotStart, payload, result.slotStart, result.slotEnd), nil
	case result.headClosePos >= 0:
		return insertAndStrip(htmlBytes, result.headClosePos, payload, result.slotStart, result.slotEnd), nil
	case result.htmlOpenEnd >= 0:
		return insertAndStrip(htmlBytes, result.htmlOpenEnd, "<head>"+payload+"</head>", result.slotStart, result.slotEnd), nil
	default:
		return insertAndStrip(htmlBytes, 0, payload, result.slotStart, result.slotEnd), nil
	}
}

func buildScriptTags(app *core.App, tags []string, reg Registry, nonce string) (string, error) {
	if len(tags) == 0 {
		return "", nil
	}
	var b strings.Builder
	for i, tag := range tags {
		c := reg[tag]
		src, err := ScriptPath(app, c)
		if err != nil {
			return "", err
		}
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(`<script type="module" src="`)
		b.WriteString(src)
		b.WriteByte('"')
		if nonce != "" {
			b.WriteString(` nonce="`)
			b.WriteString(stdhtml.EscapeString(nonce))
			b.WriteByte('"')
		}
		b.WriteString(`></script>`)
	}
	return b.String(), nil
}
