package lib

import (
	"context"
	"net/http"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	"github.com/lariv-in/lariv/plugins/website/lib/fragments"
)

func preferencesCrumbs(app *core.App) []fragments.Crumb {
	listHref, _ := httplib.Path(app, routeOwner, nameRoutesList)
	return []fragments.Crumb{
		{Label: "Website", Href: listHref},
		{Label: "Preferences"},
	}
}

func resolveNodeFK(ctx context.Context, app *core.App, nodeID *int64, pickerHref string) fragments.FKValue {
	fk := fragments.FKValue{Href: pickerHref}
	if nodeID == nil || *nodeID <= 0 {
		return fk
	}
	fk.ID = *nodeID
	node, err := fsGetNode(ctx, app, *nodeID)
	if err == nil {
		if node.SlashPath != "" {
			fk.Display = node.SlashPath
		} else {
			fk.Display = node.Name
		}
	}
	return fk
}

func buildPreferencesView(ctx context.Context, app *core.App, cssID, jsID *int64, errMsg string, saved, refreshed bool) fragments.PreferencesView {
	prefsHref, _ := httplib.Path(app, routeOwner, namePrefsGet)
	pickerBase, _ := httplib.Path(app, "filesystem", "file_select")
	cssPicker := ""
	jsPicker := ""
	if pickerBase != "" {
		cssPicker = pickerBase + "?for=custom-theme-css"
		jsPicker = pickerBase + "?for=custom-theme-js"
	}
	return fragments.PreferencesView{
		Action:    prefsHref,
		Error:     errMsg,
		Saved:     saved,
		Refreshed: refreshed,
		CSS:       resolveNodeFK(ctx, app, cssID, cssPicker),
		JS:        resolveNodeFK(ctx, app, jsID, jsPicker),
	}
}

func renderPreferencesPage(app *core.App, w http.ResponseWriter, r *http.Request, status int, view fragments.PreferencesView) {
	renderPage(app, w, r, status, fragments.Page{
		Title:   "Website Preferences",
		Crumbs:  preferencesCrumbs(app),
		Sidebar: websiteAdminSidebar(app, "preferences"),
		Main:    fragments.PreferencesPage(view),
	})
}

func handlePreferencesGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	prefs, err := loadPreferences(r.Context(), app)
	if err != nil {
		serverError(w, err)
		return
	}
	view := buildPreferencesView(r.Context(), app, prefs.CustomThemeCSSVNodeID, prefs.CustomThemeJSVNodeID, "", false, false)
	renderPreferencesPage(app, w, r, http.StatusOK, view)
}

func handlePreferencesRefresh(app *core.App, w http.ResponseWriter, r *http.Request) {
	prefs, err := loadPreferences(r.Context(), app)
	if err != nil {
		serverError(w, err)
		return
	}
	if cache := CacheFromApp(app); cache != nil {
		if err := cache.ReloadAll(r.Context()); err != nil {
			view := buildPreferencesView(r.Context(), app, prefs.CustomThemeCSSVNodeID, prefs.CustomThemeJSVNodeID, err.Error(), false, false)
			renderPreferencesPage(app, w, r, http.StatusUnprocessableEntity, view)
			return
		}
		cache.ResolveCustomTheme(r.Context())
	}
	view := buildPreferencesView(r.Context(), app, prefs.CustomThemeCSSVNodeID, prefs.CustomThemeJSVNodeID, "", false, true)
	renderPreferencesPage(app, w, r, http.StatusOK, view)
}

func handlePreferencesPost(app *core.App, w http.ResponseWriter, r *http.Request) {
	if err := parseRequestForm(r); err != nil {
		view := buildPreferencesView(r.Context(), app, nil, nil, "invalid form submission", false, false)
		renderPreferencesPage(app, w, r, http.StatusUnprocessableEntity, view)
		return
	}
	if r.FormValue("action") == "refresh_website" {
		handlePreferencesRefresh(app, w, r)
		return
	}

	cssID, cssErr := parseOptPositiveID(r.FormValue("custom_theme_css_vnode_id"))
	jsID, jsErr := parseOptPositiveID(r.FormValue("custom_theme_js_vnode_id"))
	var errMsg string
	if cssErr != nil {
		errMsg = "invalid Custom Theme CSS selection"
	} else if jsErr != nil {
		errMsg = "invalid Custom Theme JS selection"
	} else {
		if cssID != nil {
			node, err := fsGetNode(r.Context(), app, *cssID)
			if err != nil || node.IsDirectory {
				errMsg = "Custom Theme CSS must reference a file, not a folder"
			}
		}
		if errMsg == "" && jsID != nil {
			node, err := fsGetNode(r.Context(), app, *jsID)
			if err != nil || node.IsDirectory {
				errMsg = "Custom Theme JS must reference a file, not a folder"
			}
		}
	}

	if errMsg != "" {
		view := buildPreferencesView(r.Context(), app, cssID, jsID, errMsg, false, false)
		renderPreferencesPage(app, w, r, http.StatusUnprocessableEntity, view)
		return
	}

	prefs, err := savePreferences(r.Context(), app, cssID, jsID)
	if err != nil {
		view := buildPreferencesView(r.Context(), app, cssID, jsID, err.Error(), false, false)
		renderPreferencesPage(app, w, r, http.StatusUnprocessableEntity, view)
		return
	}

	view := buildPreferencesView(r.Context(), app, prefs.CustomThemeCSSVNodeID, prefs.CustomThemeJSVNodeID, "", true, false)
	renderPreferencesPage(app, w, r, http.StatusOK, view)
}
