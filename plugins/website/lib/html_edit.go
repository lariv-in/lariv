package lib

import (
	"path"
	"strings"
)

// BlankPageStarterHTML is written when creating a new HTML file via "Create new HTML file".
const BlankPageStarterHTML = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
  <title>{{ title }}</title>
  {{ pwa_head }}
</head>
<body>
  <h1>New page</h1>
</body>
</html>
`

// IsEditableHTMLName reports whether filename is editable in the GrapesJS visual builder.
func IsEditableHTMLName(name string) bool {
	ext := strings.ToLower(strings.TrimPrefix(path.Ext(strings.TrimSpace(name)), "."))
	switch ext {
	case "html", "htm", "tmpl":
		return true
	default:
		return false
	}
}
