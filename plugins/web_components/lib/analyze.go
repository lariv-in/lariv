package lib

import (
	"bytes"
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

// SlotError reports a missing or duplicated loader slot.
type SlotError struct {
	Message string
}

func (e *SlotError) Error() string {
	return e.Message
}

type scanResult struct {
	tags      []string
	slotCount int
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
	var tags []string
	var slotCount int
	var ignoreDepth int

	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			if z.Err() == io.EOF {
				return scanResult{tags: tags, slotCount: slotCount}, nil
			}
			return scanResult{}, z.Err()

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
				collectTag(&tags, seen, tag)
				if hasAttr {
					for {
						key, val, more := z.TagAttr()
						if string(key) == "is" {
							collectTag(&tags, seen, string(val))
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
			}

		case html.CommentToken:
			if string(z.Text()) == slotCommentText {
				slotCount++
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

func fillSlot(app *core.App, htmlBytes []byte, reg Registry, nonce string) ([]byte, error) {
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
	if len(result.tags) > 0 && result.slotCount == 0 {
		return nil, &SlotError{Message: "web components slot comment is missing"}
	}
	if result.slotCount == 0 {
		return htmlBytes, nil
	}

	scripts, err := buildScriptTags(app, result.tags, reg, nonce)
	if err != nil {
		return nil, err
	}
	routes, err := routesScript(app)
	if err != nil {
		return nil, err
	}
	out := bytes.Replace(htmlBytes, []byte(slotMarker), []byte(routes+scripts), 1)
	if result.slotCount > 0 && !bytes.Contains(htmlBytes, []byte(slotMarker)) {
		return nil, &SlotError{Message: "web components slot comment is missing"}
	}
	return out, nil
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
