package lib

import (
	"slices"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
)

func buildCatalogApp(t *testing.T) *core.App {
	t.Helper()
	app := &core.App{}
	SeedBus(app)
	if err := SeedDefaults(app); err != nil {
		t.Fatalf("SeedDefaults: %v", err)
	}
	return app
}

func blockHTMLFor(app *core.App, blockID string) (string, bool) {
	for _, entry := range Blocks(app) {
		if entry.ID == blockID {
			s, ok := entry.Value.Content.(string)
			return s, ok
		}
	}
	return "", false
}

func componentEntryByID(app *core.App, typeID string) (Component, bool) {
	for _, entry := range Components(app) {
		if entry.ID == typeID {
			return entry.Value, true
		}
	}
	return Component{}, false
}

func componentTraitNames(app *core.App, typeID string) []string {
	c, ok := componentEntryByID(app, typeID)
	if !ok {
		return nil
	}
	m, ok := c.Model.(map[string]any)
	if !ok {
		return nil
	}
	defaults, ok := m["defaults"].(map[string]any)
	if !ok {
		return nil
	}
	traits, ok := defaults["traits"].([]any)
	if !ok {
		return nil
	}
	var names []string
	for _, raw := range traits {
		if tmap, ok := raw.(map[string]any); ok {
			if name, ok := tmap["name"].(string); ok {
				names = append(names, name)
			}
		}
	}
	return names
}

func componentHasField(app *core.App, typeID, field string) bool {
	c, ok := componentEntryByID(app, typeID)
	if !ok {
		return false
	}
	m, ok := c.Model.(map[string]any)
	if !ok {
		return false
	}
	if s, ok := m[field].(string); ok && s != "" {
		return true
	}
	if defaults, ok := m["defaults"].(map[string]any); ok {
		if s, ok := defaults[field].(string); ok && s != "" {
			return true
		}
	}
	return false
}

func TestLandingComponentTypesRegistered(t *testing.T) {
	app := buildCatalogApp(t)
	comps := Components(app)
	registered := make(map[string]bool, len(comps))
	for _, entry := range comps {
		registered[entry.ID] = true
	}
	landingTypes := []string{
		"p_website.section",
		"p_website.row-2",
		"p_website.row-3",
		"p_website.card",
		"p_website.section-header",
		"p_website.feature-card",
		"p_website.contact-detail",
		"p_website.expand-section",
		"p_website.hero",
		"p_website.hero-media",
		"p_website.hero-inner",
		"p_website.navbar",
		"p_website.cta",
	}
	for _, typeID := range landingTypes {
		if !registered[typeID] {
			t.Errorf("missing component type %q", typeID)
		}
	}
}

func TestLandingBlocksContainMatchingDataGjsType(t *testing.T) {
	app := buildCatalogApp(t)
	blockIDs := []string{
		"p_website.section",
		"p_website.row-3",
		"p_website.section-header",
		"p_website.feature-card",
		"p_website.contact-detail",
		"p_website.expand-section",
		"p_website.hero",
		"p_website.navbar",
		"p_website.cta",
		"p_website.video",
		"p_website.plugin-catalog",
	}
	for _, blockID := range blockIDs {
		htmlStr, ok := blockHTMLFor(app, blockID)
		if !ok {
			t.Fatalf("missing block %q", blockID)
		}
		if !strings.Contains(htmlStr, `data-gjs-type="`+blockID+`"`) {
			t.Errorf("block %q html missing data-gjs-type", blockID)
		}
	}
}

func TestComponentTraitsMatchExpectations(t *testing.T) {
	app := buildCatalogApp(t)
	expected := map[string][]string{
		"p_website.section":        {"data-section-bg"},
		"p_website.section-header": {"data-align", "data-header-style"},
		"p_website.hero":           {"data-show-media", "data-show-button"},
		"p_website.cta":            {"data-show-button"},
		"p_website.navbar":         {"data-logo-src", "data-nav-links", "data-variant"},
		"p_website.contact-detail": {"href"},
		"p_website.heading":        {"data-level"},
		"p_website.video": {
			"data-src-landscape",
			"data-src-portrait",
			"poster",
			"autoplay",
			"muted",
			"loop",
			"playsinline",
		},
	}
	for typeID, wants := range expected {
		names := componentTraitNames(app, typeID)
		for _, want := range wants {
			if !slices.Contains(names, want) {
				t.Errorf("component %q missing trait %q, got %v", typeID, want, names)
			}
		}
	}
}

func TestInteractiveComponentsDefineInitScripts(t *testing.T) {
	app := buildCatalogApp(t)
	for _, typeID := range []string{
		"p_website.hero",
		"p_website.cta",
		"p_website.section",
		"p_website.section-header",
		"p_website.navbar",
	} {
		if !componentHasField(app, typeID, "init") {
			t.Errorf("component %q should define an init script", typeID)
		}
	}
}

func TestLandingFixturePublishesWithKDSTheme(t *testing.T) {
	app := buildCatalogApp(t)
	fixture, err := mustAssetString("fixtures/landing_page.html")
	if err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	kds, ok := ThemeByID(app, "p_website.kds")
	if !ok {
		t.Fatal("missing p_website.kds theme")
	}
	htmlStr := FinalizePublishedHTML(fixture, "", "p_website.kds", &kds)
	for _, want := range []string{
		"<html",
		`data-lariv-theme="p_website.kds"`,
		"--color-accent: #f4ca4a",
		"Rajdhani",
		"Manufacturing Services",
		`data-gjs-type="p_website.feature-card"`,
		`data-gjs-type="p_website.contact-detail"`,
		`data-variant="kds"`,
		`data-show-media="true"`,
		`class="gjs-feature-card feature"`,
		`class="gjs-cta-box cta-box"`,
		"__kdsThemeBound",
		".expand-section, .machine-card",
	} {
		if !strings.Contains(htmlStr, want) {
			t.Errorf("published fixture missing %q", want)
		}
	}
}

func TestPluginCatalogAndVideo(t *testing.T) {
	app := buildCatalogApp(t)
	if !componentHasField(app, "p_website.plugin-catalog", "script") {
		t.Error("plugin-catalog should define a script")
	}
	htmlStr, ok := blockHTMLFor(app, "p_website.plugin-catalog")
	if !ok {
		t.Fatal("missing p_website.plugin-catalog block")
	}
	for _, want := range []string{
		`data-gjs-type="p_website.plugin-catalog"`,
		"gjs-plugin-catalog-list",
		"gjs-plugin-catalog-detail",
		"gjs-plugin-catalog-icon",
		"gjs-plugin-catalog-brand",
		`data-plugin="website"`,
	} {
		if !strings.Contains(htmlStr, want) {
			t.Errorf("plugin-catalog missing %q", want)
		}
	}

	if !componentHasField(app, "p_website.video", "script") {
		t.Error("video should define a script")
	}
	videoHTML, ok := blockHTMLFor(app, "p_website.video")
	if !ok {
		t.Fatal("missing p_website.video block")
	}
	for _, want := range []string{
		`data-gjs-type="p_website.video"`,
		"<video",
		"data-src-landscape",
		"data-src-portrait",
	} {
		if !strings.Contains(videoHTML, want) {
			t.Errorf("video block missing %q", want)
		}
	}
}

func TestRegistryCountsOrderingAndOverwrite(t *testing.T) {
	app := buildCatalogApp(t)
	if got := len(Blocks(app)); got != 37 {
		t.Errorf("Blocks count = %d, want 37", got)
	}
	if got := len(Components(app)); got != 42 {
		t.Errorf("Components count = %d, want 42", got)
	}
	if got := len(Traits(app)); got != 2 {
		t.Errorf("Traits count = %d, want 2", got)
	}
	if got := len(Themes(app)); got != 10 {
		t.Errorf("Themes count = %d, want 10", got)
	}

	// Same-key overwrite keeps original order and updates label.
	RegisterTheme(app, "p_website.default", Theme{Label: "Overwritten Default"})
	gotTheme, ok := ThemeByID(app, "p_website.default")
	if !ok || gotTheme.Label != "Overwritten Default" {
		t.Fatalf("Theme overwrite failed: %+v, %v", gotTheme, ok)
	}
	if themes := Themes(app); themes[0].ID != "p_website.default" {
		t.Fatalf("first theme after overwrite = %q, want p_website.default", themes[0].ID)
	}
}
