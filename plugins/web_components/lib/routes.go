package lib

import (
	"encoding/json"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

// routeOwner is the bus namespace under which web_components mounts its routes.
const routeOwner = "web_components"

// Names of the web_components routes on the bus.
const (
	nameComponent  = "component"
	nameIcon       = "icon"
	nameMaplibre   = "maplibre"
	nameCalendarJS = "calendarjs"
	nameKatex      = "katex"
)

// RegisterRoutes mounts the component script, icon, MapLibre, CalendarJS, and KaTeX routes.
// The raw paths appear only here. Other code resolves them with httplib.Path or httplib.Template
// under routeOwner. A component route name ends in .js, so the route serves tag.js.
func RegisterRoutes(app *core.App) error {
	if _, err := httplib.Mount(app, routeOwner, nameComponent, http.MethodGet, "/web-components/{name}", func(a *core.App) (http.Handler, error) {
		reg, err := FromApp(a)
		if err != nil {
			return nil, err
		}
		return Handler(reg), nil
	}); err != nil {
		return err
	}
	if _, err := httplib.Mount(app, routeOwner, nameIcon, http.MethodGet, "/web-components/icons/{name}", func(*core.App) (http.Handler, error) {
		return IconHandler(), nil
	}); err != nil {
		return err
	}
	if _, err := httplib.Mount(app, routeOwner, nameMaplibre, http.MethodGet, "/web-components/maplibre/{name}", func(*core.App) (http.Handler, error) {
		return MaplibreHandler(), nil
	}); err != nil {
		return err
	}
	if _, err := httplib.Mount(app, routeOwner, nameCalendarJS, http.MethodGet, "/web-components/calendarjs/{name}", func(*core.App) (http.Handler, error) {
		return CalendarJSHandler(), nil
	}); err != nil {
		return err
	}
	_, err := httplib.Mount(app, routeOwner, nameKatex, http.MethodGet, "/web-components/katex/{name...}", func(*core.App) (http.Handler, error) {
		return KatexHandler(), nil
	})
	return err
}

// clientRoutes holds the route templates the browser fills in, such as the icon URL for a name.
type clientRoutes struct {
	Component         string `json:"component"`
	Icon              string `json:"icon"`
	Maplibre          string `json:"maplibre"`
	MaplibreVersion   string `json:"maplibreVersion"`
	CalendarJS        string `json:"calendarjs"`
	CalendarJSVersion string `json:"calendarjsVersion"`
	Katex             string `json:"katex"`
	KatexVersion      string `json:"katexVersion"`
}

// routesScript writes the route templates into the page as a data block. The browser reads it
// instead of hardcoding the paths. json.Marshal escapes <, > and &, so the block cannot close early.
func routesScript(app *core.App) (string, error) {
	component, err := httplib.Template(app, routeOwner, nameComponent)
	if err != nil {
		return "", err
	}
	icon, err := httplib.Template(app, routeOwner, nameIcon)
	if err != nil {
		return "", err
	}
	maplibre, err := httplib.Template(app, routeOwner, nameMaplibre)
	if err != nil {
		return "", err
	}
	calendarjs, err := httplib.Template(app, routeOwner, nameCalendarJS)
	if err != nil {
		return "", err
	}
	katex, err := httplib.Template(app, routeOwner, nameKatex)
	if err != nil {
		return "", err
	}
	data, err := json.Marshal(clientRoutes{
		Component:         component,
		Icon:              icon,
		Maplibre:          maplibre,
		MaplibreVersion:   MaplibreVersion(),
		CalendarJS:        calendarjs,
		CalendarJSVersion: CalendarJSVersion(),
		Katex:             katex,
		KatexVersion:      KatexVersion(),
	})
	if err != nil {
		return "", err
	}
	return `<script type="application/json" data-lariv-routes>` + string(data) + `</script>`, nil
}

// versionsScript writes the registered component tag-to-version map as a separate JSON data block.
func versionsScript(app *core.App) (string, error) {
	reg, err := FromApp(app)
	if err != nil {
		return "", err
	}
	versions := make(map[string]string, len(reg))
	for tag, c := range reg {
		versions[tag] = c.Version
	}
	data, err := json.Marshal(versions)
	if err != nil {
		return "", err
	}
	return `<script type="application/json" data-lariv-versions>` + string(data) + `</script>`, nil
}

type clientConfig struct {
	DefaultCountry string         `json:"defaultCountry,omitempty"`
	Theme          *ThemeConfig   `json:"theme,omitempty"`
	Texture        *TextureConfig `json:"texture,omitempty"`
}

// configScript writes client-side configuration (defaultCountry, base OKLab
// theme scales, and optional texture settings) as a JSON data block. All priority
// interpolation, contrast, and texture CSS generation happen client-side in lariv-theme.js.
func configScript(app *core.App) (string, error) {
	var country string
	var cfg *Config
	if c, ok := app.GetItem[*Config]("config", "web_components"); ok && c != nil {
		cfg = c
		country = c.DefaultCountry
	}
	theme := cfg.ResolvedTheme()
	texture := cfg.ResolvedTexture()
	data, err := json.Marshal(clientConfig{
		DefaultCountry: country,
		Theme:          &theme,
		Texture:        &texture,
	})
	if err != nil {
		return "", err
	}
	return `<script type="application/json" data-lariv-config>` + string(data) + `</script>`, nil
}
