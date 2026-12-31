package lib

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func TestParseOKLab(t *testing.T) {
	t.Parallel()
	valid := []struct {
		in   string
		want string
	}{
		{"oklab(0.995 0 0)", "oklab(0.9950 0.0000 0.0000)"},
		{"OKLAB(50% -25% 50%)", "oklab(0.5000 -0.1000 0.2000)"},
		{"  oklab(0.2533 -0.0048 -0.0152) ", "oklab(0.2533 -0.0048 -0.0152)"},
		{"oklab(0 0 0)", "oklab(0.0000 0.0000 0.0000)"},
		{"oklab(100% 0 0)", "oklab(1.0000 0.0000 0.0000)"},
	}
	for _, tc := range valid {
		got, err := ParseOKLab(tc.in)
		if err != nil {
			t.Fatalf("ParseOKLab(%q) unexpected error: %v", tc.in, err)
		}
		if got.String() != tc.want {
			t.Fatalf("ParseOKLab(%q) = %q, want %q", tc.in, got.String(), tc.want)
		}
	}

	invalid := []string{
		"",
		"#ffffff",
		"rgb(255 255 255)",
		"oklch(0.5 0.1 120)",
		"oklab(0.5 0)",
		"oklab(0.5 0 0 0)",
		"oklab(0.5 0 0 / 0.5)",
		"oklab(1.2 0 0)",
		"oklab(-0.1 0 0)",
		"oklab(NaN 0 0)",
		"oklab(0.5 Inf 0)",
	}
	for _, in := range invalid {
		if _, err := ParseOKLab(in); err == nil {
			t.Fatalf("ParseOKLab(%q) expected error, got nil", in)
		}
	}
}

func TestConfigThemeDefaultsAndSubtableFallback(t *testing.T) {
	t.Parallel()
	app := &core.App{}
	app.SetItem(&map[string]any{}, "config")
	if err := (RegisterConfigPhase{}).Begin(app); err != nil {
		t.Fatalf("RegisterConfigPhase: %v", err)
	}
	cfg, _ := app.GetItem[*Config]("config", "web_components")
	cfg.DefaultCountry = "IN"
	cfg.LightPriorityIncrement = 8
	cfg.DarkPriorityIncrement = 6
	cfg.Danger.LightColor = "oklab(95% 10% 5%)"

	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if cfg.LightColor != DefaultLightColor || cfg.DarkColor != DefaultDarkColor || cfg.AccentColor != DefaultAccentColor {
		t.Fatalf("base defaults not applied: %+v", cfg)
	}
	if cfg.Danger.LightColor != "oklab(95% 10% 5%)" {
		t.Fatalf("Danger.LightColor should pass through untouched: %q", cfg.Danger.LightColor)
	}
	if cfg.Danger.LightPriorityIncrement != 8 || cfg.Danger.DarkPriorityIncrement != 6 {
		t.Fatalf("Danger increments should inherit top-level (8, 6), got (%v, %v)", cfg.Danger.LightPriorityIncrement, cfg.Danger.DarkPriorityIncrement)
	}
	if cfg.Success.LightPriorityIncrement != 8 || cfg.Selection.DarkPriorityIncrement != 6 {
		t.Fatalf("Success/Selection increments should inherit top-level")
	}

	// Any CSS color format (hex, named, oklch, hsl, rgb, etc.) is accepted server-side.
	anyColor := *cfg
	anyColor.LightColor = "#ffde59"
	anyColor.DarkColor = "rgb(36, 30, 10)"
	anyColor.AccentColor = "rebeccapurple"
	anyColor.Danger.LightColor = "crimson"
	anyColor.Danger.AccentColor = "#ff0000"
	anyColor.Success.LightColor = "oklch(0.72 0.19 145)"
	anyColor.Selection.LightColor = "hsl(240 80% 60%)"
	if err := anyColor.Validate(); err != nil {
		t.Fatalf("expected any CSS color format to validate, got %v", err)
	}
	if anyColor.LightColor != "#ffde59" || anyColor.AccentColor != "rebeccapurple" || anyColor.Danger.LightColor != "crimson" {
		t.Fatalf("expected raw color strings preserved, got %q / %q / %q", anyColor.LightColor, anyColor.AccentColor, anyColor.Danger.LightColor)
	}

	// Reject out-of-range increments.
	bad := *cfg
	bad.LightPriorityIncrement = -1
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "lightPriorityIncrement") {
		t.Fatalf("expected lightPriorityIncrement error, got %v", err)
	}
	bad = *cfg
	bad.Selection.DarkPriorityIncrement = 101
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "[web_components.selection].darkPriorityIncrement") {
		t.Fatalf("expected selection darkPriorityIncrement error, got %v", err)
	}
}

func TestConfigScriptSendsOnlyBaseThemeScales(t *testing.T) {
	t.Parallel()
	app := routedApp(t)
	cfg := &Config{
		DefaultCountry:         "IN",
		LightPriorityIncrement: 10,
		DarkPriorityIncrement:  5,
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	app.SetItem(cfg, "config", "web_components")
	if err := RegisterEmbedded(app); err != nil {
		t.Fatalf("RegisterEmbedded: %v", err)
	}

	ctx := httplib.ContextWithApp(context.Background(), app)
	var buf bytes.Buffer
	if err := Slot().Render(ctx, &buf); err != nil {
		t.Fatalf("Slot: %v", err)
	}
	out := buf.String()
	marker := `<script type="application/json" data-lariv-config>`
	start := strings.Index(out, marker)
	if start < 0 {
		t.Fatalf("missing data-lariv-config:\n%s", out)
	}
	rest := out[start+len(marker):]
	end := strings.Index(rest, `</script>`)
	var parsed clientConfig
	if err := json.Unmarshal([]byte(rest[:end]), &parsed); err != nil {
		t.Fatalf("unmarshal config: %v", err)
	}
	if parsed.DefaultCountry != "IN" {
		t.Fatalf("defaultCountry = %q, want IN", parsed.DefaultCountry)
	}
	if parsed.Theme == nil {
		t.Fatal("expected theme payload in data-lariv-config")
	}
	if parsed.Theme.Color.LightPriorityIncrement != 10 || parsed.Theme.Color.DarkPriorityIncrement != 5 {
		t.Fatalf("unexpected color increments: %+v", parsed.Theme.Color)
	}
	if parsed.Theme.Color.AccentColor != DefaultAccentColor ||
		parsed.Theme.Danger.AccentColor != DefaultDangerAccentColor ||
		parsed.Theme.Success.AccentColor != DefaultSuccessAccentColor ||
		parsed.Theme.Selection.AccentColor != DefaultSelectionAccentColor {
		t.Fatalf("unexpected accent defaults: %+v", parsed.Theme)
	}
	if parsed.Theme.Danger.LightColor != DefaultDangerLightColor ||
		parsed.Theme.Success.DarkColor != DefaultSuccessDarkColor ||
		parsed.Theme.Selection.DarkColor != DefaultSelectionDarkColor {
		t.Fatalf("unexpected semantic defaults: %+v", parsed.Theme)
	}
	if parsed.Texture == nil || parsed.Texture.Preset != DefaultTexturePreset {
		t.Fatalf("unexpected texture defaults: %+v", parsed.Texture)
	}
}

func TestConfigTextureValidation(t *testing.T) {
	t.Parallel()
	opacity := 0.12
	seed := 7
	cfg := &Config{
		DefaultCountry: "IN",
		Texture: TextureConfig{
			Preset:    "paper",
			Opacity:   &opacity,
			Scale:     1.2,
			BlendMode: "overlay",
			Frequency: 0.65,
			Octaves:   4,
			TileSize:  256,
			Seed:      &seed,
			Surfaces:  []string{"background", "tables"},
		},
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	// Custom preset requires css.
	custom := &Config{DefaultCountry: "IN", Texture: TextureConfig{Preset: "custom"}}
	if err := custom.Validate(); err == nil || !strings.Contains(err.Error(), "css is required") {
		t.Fatalf("expected custom css error, got %v", err)
	}
	custom.Texture.CSS = `url("/static/paper.png")`
	if err := custom.Validate(); err != nil {
		t.Fatalf("custom Validate: %v", err)
	}

	// Reject invalid preset, opacity, octaves, blendMode, surface.
	badOpacity := 1.5
	cases := []struct {
		name string
		tex  TextureConfig
		want string
	}{
		{"preset", TextureConfig{Preset: "marble"}, "preset"},
		{"opacity", TextureConfig{Preset: "paper", Opacity: &badOpacity}, "opacity"},
		{"octaves", TextureConfig{Preset: "paper", Octaves: 9}, "octaves"},
		{"blendMode", TextureConfig{Preset: "paper", BlendMode: "xor"}, "blendMode"},
		{"surface", TextureConfig{Preset: "paper", Surfaces: []string{"footer"}}, "surfaces"},
	}
	for _, tc := range cases {
		c := &Config{DefaultCountry: "IN", Texture: tc.tex}
		if err := c.Validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: expected error containing %q, got %v", tc.name, tc.want, err)
		}
	}
}

func TestNoHardcodedColorsInCoreWebComponents(t *testing.T) {
	t.Parallel()
	// lariv-theme.js holds the canonical OKLab defaults and WCAG #000000/#ffffff resolver;
	// lariv-calendarjs.js is a minified third-party vendor bundle.
	exempt := map[string]bool{
		"lariv-theme.js":      true,
		"lariv-calendarjs.js": true,
	}
	forbidden := regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|\brgba?\(|\bhsla?\(|\boklch\(|\boklab\(|:host-context\(\[data-theme`)

	entries, err := os.ReadDir("js")
	if err != nil {
		t.Fatalf("ReadDir(js): %v", err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".js") || exempt[e.Name()] {
			continue
		}
		path := filepath.Join("js", e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if m := forbidden.FindString(string(data)); m != "" {
			t.Errorf("%s contains forbidden hardcoded color/theme override %q; use --lariv-<role>-<p> tokens instead", path, m)
		}
	}
}
