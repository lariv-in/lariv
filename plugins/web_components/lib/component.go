package lib

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// Component is a registered custom-element script.
type Component struct {
	Tag    string // custom element name, e.g. "user-card"
	Source string // JavaScript module body
	// Version is the hex SHA-256 of Source, initialized by Register and updated
	// by RegisterEmbedded or RepinVersions to cover rewritten relative imports.
	Version string
}

// Registry maps custom-element tag names to their components.
type Registry map[string]Component

var (
	errEmptySource     = errors.New("web component source must not be empty")
	errRegistryMissing = errors.New("web_components not found in the app bus; is lariv.web_components installed?")
)

// reservedCustomElementNames are hyphenated names the HTML spec forbids as custom elements.
var reservedCustomElementNames = map[string]struct{}{
	"annotation-xml":   {},
	"color-profile":    {},
	"font-face":        {},
	"font-face-src":    {},
	"font-face-uri":    {},
	"font-face-format": {},
	"font-face-name":   {},
	"missing-glyph":    {},
}

// Register stores c on the app bus under its Tag.
// It rejects an empty source, a duplicate tag, and an invalid custom-element name.
// Version is initialized to the hex SHA-256 of Source; call RepinVersions after
// registering components with relative imports outside RegisterEmbedded.
func Register(app *core.App, c Component) error {
	if c.Source == "" {
		return errEmptySource
	}
	if err := validateCustomElementName(c.Tag); err != nil {
		return err
	}

	reg, ok := app.GetItem[*map[string]Component]("web_components")
	if !ok {
		return errRegistryMissing
	}
	if _, exists := (*reg)[c.Tag]; exists {
		return fmt.Errorf("web component %q is already registered", c.Tag)
	}

	sum := sha256.Sum256([]byte(c.Source))
	c.Version = hex.EncodeToString(sum[:])
	(*reg)[c.Tag] = c
	return nil
}

// FromApp returns the component registry from the app bus.
func FromApp(app *core.App) (Registry, error) {
	reg, ok := app.GetItem[*map[string]Component]("web_components")
	if !ok {
		return nil, errRegistryMissing
	}
	return *reg, nil
}

// ScriptPath returns the cache-busted URL for c, built from the component route.
func ScriptPath(app *core.App, c Component) (string, error) {
	src, err := httplib.Path(app, routeOwner, nameComponent, c.Tag+".js")
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s?v=%s", src, c.Version), nil
}

// validateCustomElementName enforces a strict ASCII subset of the HTML
// autonomous custom-element naming rules.
func validateCustomElementName(tag string) error {
	if tag == "" {
		return errors.New("web component tag must not be empty")
	}
	if _, reserved := reservedCustomElementNames[tag]; reserved {
		return fmt.Errorf("web component tag %q is a reserved name", tag)
	}
	if !strings.ContainsRune(tag, '-') {
		return fmt.Errorf("web component tag %q must contain a hyphen", tag)
	}
	runes := []rune(tag)
	if runes[0] < 'a' || runes[0] > 'z' {
		return fmt.Errorf("web component tag %q must start with an ASCII lowercase letter", tag)
	}
	for _, r := range runes {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9':
		case r == '-' || r == '.' || r == '_':
		default:
			return fmt.Errorf("web component tag %q contains an invalid character %q", tag, string(r))
		}
	}
	return nil
}
