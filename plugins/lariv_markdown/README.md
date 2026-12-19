# `lariv.markdown`

`lariv.markdown` (`v0.0.1`, fingerprint `478366aa-2a57-4073-9c73-2251e6ed8be9`) is a library plugin that renders Markdown to sanitized HTML using `gomarkdown` and an `golang.org/x/net/html` allowlist sanitizer.

## Lifecycle & Dependencies

```mermaid
flowchart LR
    IN["Raw Markdown"] --> P["gomarkdown parser<br/>(Extensions)"]
    P --> R["HTML renderer<br/>(Safelink + RenderNodeHook)"]
    R --> S["x/net/html sanitizer<br/>(tag/attr/URL/style allowlist)"]
    S --> OUT["Safe HTML"]
```

No plugin dependencies and no lifecycle phases (`GetPlugin` returns metadata only).

## Bus Keys

None.

## Surface Area

- `Extensions` — bitmask of safe `gomarkdown/parser` flags (tables, fenced code, autolinks, strikethrough, lax HTML blocks, space headings, non-breaking space, tab size 8, footnotes, no empty line before block, heading IDs, titleblock, auto heading IDs, backslash line break, definition lists, MathJax, ordered list start, attributes, superscript/subscript).
- `RenderSafe(raw string) string` — parses Markdown with `Extensions`, renders HTML with `CommonFlags | Safelink | FootnoteReturnLinks` plus custom footnote and text-align hooks, and passes the result through the HTML sanitizer. Returns `""` for empty input.
- `GetPlugin() core.Plugin` — plugin metadata (re-exported by [main.go](./main.go)).

## Examples

Verified in [example_test.go](./lib/example_test.go):

### Basic Markdown with XSS stripping

```go
src := "# Hello\n\n**bold** and ~~old~~\n\n<script>alert(1)</script>\n\n[ok](https://example.com) [bad](javascript:alert(1))"
out := mdlib.RenderSafe(src)
fmt.Println("heading:", strings.Contains(out, `<h1 id="hello">Hello</h1>`))
fmt.Println("formatting:", strings.Contains(out, `<p><strong>bold</strong> and <del>old</del></p>`))
fmt.Println("safe link:", strings.Contains(out, `<a href="https://example.com">ok</a>`))
fmt.Println("bad link neutralized:", strings.Contains(out, `<tt>bad</tt>`))
fmt.Println("script stripped:", !strings.Contains(out, "script") && !strings.Contains(out, "alert(1)"))
// Output:
// heading: true
// formatting: true
// safe link: true
// bad link neutralized: true
// script stripped: true
```

### Text-aligned blocks and style sanitization

```go
src := `<p style="text-align: center">Centered **text**</p>

<div class="note" onclick="alert(1)" style="color: red; text-align: right">Keep</div>`
fmt.Print(mdlib.RenderSafe(src))
// Output:
// <p style="text-align: center">Centered <strong>text</strong></p>
// <p></p><div class="note" style="text-align: right">Keep</div><p></p>
```

## Key Design Decisions

- **Unsafe parser extensions excluded**: `Extensions` omits file-inclusion and non-standard extensions such as `Includes` and `Mmark`.
- **Footnote `Safelink` workaround**: `gomarkdown`'s `Safelink` check runs on raw `link.Destination` (e.g. `"1"`, `"note"`) before `FootnoteRef` prepends `"#fn:"`, which would otherwise emit `<tt></tt>`. The `RenderNodeHook` intercepts `*ast.Link` nodes with `NoteID != 0`, emits `mdhtml.FootnoteRef("", link)`, and skips children.
- **Inline Markdown inside aligned blocks**: HTML blocks matching `<p|h1-h6 style="text-align: left|center|right|justify">...</p|h1-h6>` (with matching opening and closing tags) are recursively passed through `RenderSafe` and unwrapped from a single outer `<p>...</p>`.
- **Drop vs unwrap sanitization**: Dangerous element subtrees (`script`, `style`, `iframe`, `object`, `embed`, `applet`, `svg`, `math`, `form`, `input`, `button`, `textarea`, `select`, `option`, `meta`, `link`, `base`) and HTML comments are removed completely; other non-allowlisted tags are unwrapped while preserving their sanitized children.
- **Strict attribute, URL, and style filtering**: Namespaced and `on*` attributes are dropped; `href` is allowed only on `<a>` and `src` only on `<img>` when `isSafeURL` permits `#`, `/`, `./`, `../`, empty-scheme relative paths, or `http`/`https`/`mailto`; `style` keeps only `text-align` in `{left, center, right, justify}`; other attributes must be in `allowedAttrs` (`id`, `class`, `title`, `alt`, `colspan`, `rowspan`, `start`, `type`, `reversed`, `width`, `height`).
- **Silent parse failure fallback**: If `html.ParseFragment` returns an error, `sanitizeHTML` returns `""`.
- **Line breaks**: Soft line breaks do not emit `<br>`; backslash line breaks (`\`) emit `<br>`.
- **Inline raw `<div>` wrapping**: `gomarkdown` parses raw `<div>...</div>` HTML blocks inside paragraphs, which `html.ParseFragment` splits into `<p></p><div>...</div><p></p>` during sanitization.
