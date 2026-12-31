package lib

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Default theme configuration values (lightColor / darkColor / accentColor).
const (
	DefaultLightColor        = "oklab(0.9950 0.0000 0.0000)"
	DefaultDarkColor         = "oklab(0.2533 -0.0048 -0.0152)"
	DefaultAccentColor       = "oklab(0.6200 -0.0030 -0.0100)"
	DefaultPriorityIncrement = 5.0

	DefaultDangerLightColor  = "oklab(0.9400 0.0300 0.0120)"
	DefaultDangerDarkColor   = "oklab(0.2800 0.0950 0.0450)"
	DefaultDangerAccentColor = "oklab(0.6200 0.2200 0.1100)"

	DefaultSuccessLightColor  = "oklab(0.9400 -0.0350 0.0200)"
	DefaultSuccessDarkColor   = "oklab(0.2700 -0.0750 0.0450)"
	DefaultSuccessAccentColor = "oklab(0.6300 -0.1550 0.0950)"

	DefaultSelectionLightColor  = "oklab(0.9350 0.0050 -0.0400)"
	DefaultSelectionDarkColor   = "oklab(0.2600 0.0450 -0.1450)"
	DefaultSelectionAccentColor = "oklab(0.5500 0.0850 -0.2200)"

	DefaultTexturePreset    = "none"
	DefaultTextureOpacity   = 0.12
	DefaultTextureScale     = 1.0
	DefaultTextureFrequency = 0.65
	DefaultTextureOctaves   = 4
	DefaultTextureTileSize  = 256
	DefaultTextureSeed      = 1
)

var validTexturePresets = map[string]bool{
	"none":   true,
	"paper":  true,
	"noise":  true,
	"linen":  true,
	"dots":   true,
	"grid":   true,
	"ruled":  true,
	"custom": true,
}

var validTextureSurfaces = map[string]bool{
	"all":           true,
	"background":    true,
	"tables":        true,
	"left-sidebar":  true,
	"right-sidebar": true,
	"topbar":        true,
}

var validTextureBlendModes = map[string]bool{
	"normal":      true,
	"multiply":    true,
	"screen":      true,
	"overlay":     true,
	"darken":      true,
	"lighten":     true,
	"soft-light":  true,
	"hard-light":  true,
	"color-burn":  true,
	"color-dodge": true,
}

// TextureConfig configures optional CSS/SVG surface textures in [web_components.texture].
type TextureConfig struct {
	Preset    string   `toml:"preset" json:"preset"`
	Opacity   *float64 `toml:"opacity" json:"opacity,omitempty"`
	Scale     float64  `toml:"scale" json:"scale,omitempty"`
	BlendMode string   `toml:"blendMode" json:"blendMode,omitempty"`
	Frequency float64  `toml:"frequency" json:"frequency,omitempty"`
	Octaves   int      `toml:"octaves" json:"octaves,omitempty"`
	TileSize  int      `toml:"tileSize" json:"tileSize,omitempty"`
	Seed      *int     `toml:"seed" json:"seed,omitempty"`
	Surfaces  []string `toml:"surfaces" json:"surfaces,omitempty"`
	CSS       string   `toml:"css" json:"css,omitempty"`
}

func (tc *TextureConfig) normalize() error {
	tc.Preset = strings.ToLower(strings.TrimSpace(tc.Preset))
	if tc.Preset == "" {
		tc.Preset = DefaultTexturePreset
	}
	if !validTexturePresets[tc.Preset] {
		return fmt.Errorf("invalid [web_components.texture].preset %q", tc.Preset)
	}

	if tc.Opacity == nil {
		v := DefaultTextureOpacity
		tc.Opacity = &v
	} else if math.IsNaN(*tc.Opacity) || math.IsInf(*tc.Opacity, 0) || *tc.Opacity < 0 || *tc.Opacity > 1 {
		return fmt.Errorf("invalid [web_components.texture].opacity %v: must be in [0, 1]", *tc.Opacity)
	}

	if tc.Scale == 0 {
		tc.Scale = DefaultTextureScale
	} else if math.IsNaN(tc.Scale) || math.IsInf(tc.Scale, 0) || tc.Scale < 0 {
		return fmt.Errorf("invalid [web_components.texture].scale %v: must be > 0", tc.Scale)
	}

	tc.BlendMode = strings.ToLower(strings.TrimSpace(tc.BlendMode))
	if tc.BlendMode != "" && !validTextureBlendModes[tc.BlendMode] {
		return fmt.Errorf("invalid [web_components.texture].blendMode %q", tc.BlendMode)
	}

	if tc.Frequency == 0 {
		tc.Frequency = DefaultTextureFrequency
	} else if math.IsNaN(tc.Frequency) || math.IsInf(tc.Frequency, 0) || tc.Frequency < 0 || tc.Frequency > 10 {
		return fmt.Errorf("invalid [web_components.texture].frequency %v: must be in (0, 10]", tc.Frequency)
	}

	if tc.Octaves == 0 {
		tc.Octaves = DefaultTextureOctaves
	} else if tc.Octaves < 1 || tc.Octaves > 5 {
		return fmt.Errorf("invalid [web_components.texture].octaves %d: must be in [1, 5]", tc.Octaves)
	}

	if tc.TileSize == 0 {
		tc.TileSize = DefaultTextureTileSize
	} else if tc.TileSize < 16 || tc.TileSize > 1024 {
		return fmt.Errorf("invalid [web_components.texture].tileSize %d: must be in [16, 1024]", tc.TileSize)
	}

	if tc.Seed == nil {
		s := DefaultTextureSeed
		tc.Seed = &s
	}

	if len(tc.Surfaces) == 0 {
		tc.Surfaces = []string{"background"}
	} else {
		cleaned := make([]string, 0, len(tc.Surfaces))
		for _, s := range tc.Surfaces {
			s = strings.ToLower(strings.TrimSpace(s))
			if s == "" {
				continue
			}
			if !validTextureSurfaces[s] {
				return fmt.Errorf("invalid [web_components.texture].surfaces entry %q", s)
			}
			cleaned = append(cleaned, s)
		}
		if len(cleaned) == 0 {
			cleaned = []string{"background"}
		}
		tc.Surfaces = cleaned
	}

	tc.CSS = strings.TrimSpace(tc.CSS)
	if tc.Preset == "custom" && tc.CSS == "" {
		return fmt.Errorf("[web_components.texture].css is required when preset is \"custom\"")
	}
	return nil
}

// ResolvedTexture returns a normalized copy of the texture config with defaults applied.
func (c *Config) ResolvedTexture() TextureConfig {
	var tc TextureConfig
	if c != nil {
		tc = c.Texture
		if c.Texture.Surfaces != nil {
			tc.Surfaces = append([]string(nil), c.Texture.Surfaces...)
		}
	}
	if tc.Preset == "" {
		tc.Preset = DefaultTexturePreset
	}
	if tc.Opacity == nil {
		v := DefaultTextureOpacity
		tc.Opacity = &v
	}
	if tc.Scale == 0 {
		tc.Scale = DefaultTextureScale
	}
	if tc.Frequency == 0 {
		tc.Frequency = DefaultTextureFrequency
	}
	if tc.Octaves == 0 {
		tc.Octaves = DefaultTextureOctaves
	}
	if tc.TileSize == 0 {
		tc.TileSize = DefaultTextureTileSize
	}
	if tc.Seed == nil {
		s := DefaultTextureSeed
		tc.Seed = &s
	}
	if len(tc.Surfaces) == 0 {
		tc.Surfaces = []string{"background"}
	}
	return tc
}

// OKLab represents a parsed opaque OKLab color.
type OKLab struct {
	L float64
	A float64
	B float64
}

// String formats c in canonical CSS Color 4 oklab(L a b) notation.
func (c OKLab) String() string {
	norm := func(v float64) float64 {
		if v == 0 || math.Abs(v) < 0.00005 {
			return 0
		}
		return v
	}
	return fmt.Sprintf("oklab(%.4f %.4f %.4f)", norm(c.L), norm(c.A), norm(c.B))
}

// ParseOKLab parses an opaque CSS Color 4 oklab(L a b) color string.
// L may be a unitless number in [0, 1] or a percentage in [0%, 100%].
// a and b may be finite numbers or percentages mapped to [-0.4, 0.4] per CSS Color 4.
func ParseOKLab(raw string) (OKLab, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(strings.ToLower(s), "oklab(") || !strings.HasSuffix(s, ")") {
		return OKLab{}, fmt.Errorf("expected oklab(L a b), got %q", raw)
	}
	inner := strings.TrimSpace(s[len("oklab(") : len(s)-1])
	if strings.Contains(inner, "/") {
		return OKLab{}, fmt.Errorf("oklab alpha channel is not supported: %q", raw)
	}
	fields := strings.Fields(inner)
	if len(fields) != 3 {
		return OKLab{}, fmt.Errorf("expected 3 components in oklab(L a b), got %q", raw)
	}

	lVal, err := parseOKLabComponent(fields[0], true)
	if err != nil {
		return OKLab{}, fmt.Errorf("invalid L component in %q: %w", raw, err)
	}
	if lVal < 0 || lVal > 1 {
		return OKLab{}, fmt.Errorf("L component out of range [0, 1] in %q: %v", raw, lVal)
	}
	aVal, err := parseOKLabComponent(fields[1], false)
	if err != nil {
		return OKLab{}, fmt.Errorf("invalid a component in %q: %w", raw, err)
	}
	bVal, err := parseOKLabComponent(fields[2], false)
	if err != nil {
		return OKLab{}, fmt.Errorf("invalid b component in %q: %w", raw, err)
	}
	return OKLab{L: lVal, A: aVal, B: bVal}, nil
}

func parseOKLabComponent(tok string, isLightness bool) (float64, error) {
	if pct, ok := strings.CutSuffix(tok, "%"); ok {
		v, err := strconv.ParseFloat(pct, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, fmt.Errorf("invalid percentage %q", tok)
		}
		if isLightness {
			return v / 100.0, nil
		}
		return (v / 100.0) * 0.4, nil
	}
	v, err := strconv.ParseFloat(tok, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("invalid number %q", tok)
	}
	return v, nil
}

// ColorScaleConfig configures one OKLab priority-based color scale in config.toml.
// Priority p >= 0 starts at lightColor in light mode and moves toward accentColor in
// lightPriorityIncrement percent steps, and starts at darkColor in dark mode and
// moves toward accentColor in darkPriorityIncrement percent steps (clamped to 100%).
type ColorScaleConfig struct {
	LightColor             string  `toml:"lightColor" json:"lightColor"`
	DarkColor              string  `toml:"darkColor" json:"darkColor"`
	AccentColor            string  `toml:"accentColor" json:"accentColor"`
	LightPriorityIncrement float64 `toml:"lightPriorityIncrement" json:"lightPriorityIncrement"`
	DarkPriorityIncrement  float64 `toml:"darkPriorityIncrement" json:"darkPriorityIncrement"`
}

// ThemeConfig holds the four normalized color scales sent to the client via
// <script type="application/json" data-lariv-config>. All priority interpolation
// and WCAG black/white text contrast calculation happens client-side.
type ThemeConfig struct {
	Color     ColorScaleConfig `json:"color"`
	Danger    ColorScaleConfig `json:"danger"`
	Success   ColorScaleConfig `json:"success"`
	Selection ColorScaleConfig `json:"selection"`
}

func normalizeScale(prefix string, sc *ColorScaleConfig, defaultLight, defaultDark, defaultAccent string, fallbackLightInc, fallbackDarkInc float64) error {
	sc.LightColor = strings.TrimSpace(sc.LightColor)
	if sc.LightColor == "" {
		sc.LightColor = defaultLight
	}
	sc.DarkColor = strings.TrimSpace(sc.DarkColor)
	if sc.DarkColor == "" {
		sc.DarkColor = defaultDark
	}
	sc.AccentColor = strings.TrimSpace(sc.AccentColor)
	if sc.AccentColor == "" {
		sc.AccentColor = defaultAccent
	}

	if sc.LightPriorityIncrement == 0 {
		sc.LightPriorityIncrement = fallbackLightInc
	}
	if sc.DarkPriorityIncrement == 0 {
		sc.DarkPriorityIncrement = fallbackDarkInc
	}
	if math.IsNaN(sc.LightPriorityIncrement) || math.IsInf(sc.LightPriorityIncrement, 0) || sc.LightPriorityIncrement < 0 || sc.LightPriorityIncrement > 100 {
		return fmt.Errorf("invalid %s.lightPriorityIncrement %v: must be in (0, 100]", prefix, sc.LightPriorityIncrement)
	}
	if math.IsNaN(sc.DarkPriorityIncrement) || math.IsInf(sc.DarkPriorityIncrement, 0) || sc.DarkPriorityIncrement < 0 || sc.DarkPriorityIncrement > 100 {
		return fmt.Errorf("invalid %s.darkPriorityIncrement %v: must be in (0, 100]", prefix, sc.DarkPriorityIncrement)
	}
	return nil
}

// ResolvedTheme returns the four theme scales with defaults and sub-table
// increment fallbacks applied.
func (c *Config) ResolvedTheme() ThemeConfig {
	base := ColorScaleConfig{
		LightColor:             DefaultLightColor,
		DarkColor:              DefaultDarkColor,
		AccentColor:            DefaultAccentColor,
		LightPriorityIncrement: DefaultPriorityIncrement,
		DarkPriorityIncrement:  DefaultPriorityIncrement,
	}
	danger := ColorScaleConfig{
		LightColor:  DefaultDangerLightColor,
		DarkColor:   DefaultDangerDarkColor,
		AccentColor: DefaultDangerAccentColor,
	}
	success := ColorScaleConfig{
		LightColor:  DefaultSuccessLightColor,
		DarkColor:   DefaultSuccessDarkColor,
		AccentColor: DefaultSuccessAccentColor,
	}
	selection := ColorScaleConfig{
		LightColor:  DefaultSelectionLightColor,
		DarkColor:   DefaultSelectionDarkColor,
		AccentColor: DefaultSelectionAccentColor,
	}
	if c != nil {
		if strings.TrimSpace(c.LightColor) != "" {
			base.LightColor = c.LightColor
		}
		if strings.TrimSpace(c.DarkColor) != "" {
			base.DarkColor = c.DarkColor
		}
		if strings.TrimSpace(c.AccentColor) != "" {
			base.AccentColor = c.AccentColor
		}
		if c.LightPriorityIncrement != 0 {
			base.LightPriorityIncrement = c.LightPriorityIncrement
		}
		if c.DarkPriorityIncrement != 0 {
			base.DarkPriorityIncrement = c.DarkPriorityIncrement
		}
		if strings.TrimSpace(c.Danger.LightColor) != "" {
			danger.LightColor = c.Danger.LightColor
		}
		if strings.TrimSpace(c.Danger.DarkColor) != "" {
			danger.DarkColor = c.Danger.DarkColor
		}
		if strings.TrimSpace(c.Danger.AccentColor) != "" {
			danger.AccentColor = c.Danger.AccentColor
		}
		danger.LightPriorityIncrement = c.Danger.LightPriorityIncrement
		danger.DarkPriorityIncrement = c.Danger.DarkPriorityIncrement

		if strings.TrimSpace(c.Success.LightColor) != "" {
			success.LightColor = c.Success.LightColor
		}
		if strings.TrimSpace(c.Success.DarkColor) != "" {
			success.DarkColor = c.Success.DarkColor
		}
		if strings.TrimSpace(c.Success.AccentColor) != "" {
			success.AccentColor = c.Success.AccentColor
		}
		success.LightPriorityIncrement = c.Success.LightPriorityIncrement
		success.DarkPriorityIncrement = c.Success.DarkPriorityIncrement

		if strings.TrimSpace(c.Selection.LightColor) != "" {
			selection.LightColor = c.Selection.LightColor
		}
		if strings.TrimSpace(c.Selection.DarkColor) != "" {
			selection.DarkColor = c.Selection.DarkColor
		}
		if strings.TrimSpace(c.Selection.AccentColor) != "" {
			selection.AccentColor = c.Selection.AccentColor
		}
		selection.LightPriorityIncrement = c.Selection.LightPriorityIncrement
		selection.DarkPriorityIncrement = c.Selection.DarkPriorityIncrement
	}

	if danger.LightPriorityIncrement == 0 {
		danger.LightPriorityIncrement = base.LightPriorityIncrement
	}
	if danger.DarkPriorityIncrement == 0 {
		danger.DarkPriorityIncrement = base.DarkPriorityIncrement
	}
	if success.LightPriorityIncrement == 0 {
		success.LightPriorityIncrement = base.LightPriorityIncrement
	}
	if success.DarkPriorityIncrement == 0 {
		success.DarkPriorityIncrement = base.DarkPriorityIncrement
	}
	if selection.LightPriorityIncrement == 0 {
		selection.LightPriorityIncrement = base.LightPriorityIncrement
	}
	if selection.DarkPriorityIncrement == 0 {
		selection.DarkPriorityIncrement = base.DarkPriorityIncrement
	}

	return ThemeConfig{
		Color:     base,
		Danger:    danger,
		Success:   success,
		Selection: selection,
	}
}
