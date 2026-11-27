package lib

import (
	"context"
	"strings"

	"github.com/lariv-in/lariv/core"
	grapejs "github.com/lariv-in/lariv/plugins/lariv_grapejs/lib"
)

// CustomThemeID is the GrapesJS theme key resolved from WebsitePreferences CSS/JS VNodes.
const CustomThemeID = "p_website.custom"

func loadCustomThemeText(ctx context.Context, app *core.App, nodeID *int64) string {
	if nodeID == nil || *nodeID <= 0 {
		return ""
	}
	node, err := fsGetNode(ctx, app, *nodeID)
	if err != nil || node.IsDirectory {
		return ""
	}
	text, err := readVNodeText(ctx, app, node.ID)
	if err != nil {
		return ""
	}
	return text
}

func resolveEffectiveTheme(ctx context.Context, app *core.App, cache *RouteCache, themeID string) (*grapejs.Theme, bool) {
	trimmed := strings.TrimSpace(themeID)
	if trimmed == "" || trimmed == RawFileTheme {
		return nil, false
	}
	if trimmed == CustomThemeID {
		if cache != nil {
			if theme, ok := cache.ResolveCustomTheme(ctx); ok && theme != nil {
				return theme, true
			}
		}
		prefs, err := loadPreferences(ctx, app)
		if err != nil {
			t := grapejs.Theme{Label: "Custom"}
			return &t, true
		}
		t := grapejs.Theme{
			Label: "Custom",
			CSS:   loadCustomThemeText(ctx, app, prefs.CustomThemeCSSVNodeID),
			JS:    loadCustomThemeText(ctx, app, prefs.CustomThemeJSVNodeID),
		}
		return &t, true
	}
	theme, ok := grapejs.ThemeByID(app, trimmed)
	if !ok {
		return nil, false
	}
	return &theme, true
}
