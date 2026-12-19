package lib

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	grapejs "github.com/lariv-in/lariv/plugins/lariv_grapejs/lib"
	"github.com/lariv-in/lariv/plugins/website/lib/fragments"
)

func builderConfigJSON(ctx context.Context, app *core.App) (string, error) {
	themes := grapejs.ThemesJSON(app)
	cache := CacheFromApp(app)
	if customTheme, ok := resolveEffectiveTheme(ctx, app, cache, CustomThemeID); ok && customTheme != nil {
		for _, item := range themes {
			if id, _ := item["id"].(string); id == CustomThemeID {
				item["css"] = customTheme.CSS
				item["js"] = customTheme.JS
				break
			}
		}
	}

	payload := map[string]any{
		"blocks":        grapejs.BlocksJSON(app),
		"components":    grapejs.ComponentsJSON(app),
		"traits":        grapejs.TraitsJSON(app),
		"themes":        themes,
		"dotLottieCDN":  grapejs.DotLottieCDNURL,
		"dotLottieAttr": grapejs.DotLottieScriptAttr,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func handleBuilderPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	route, err := getRoute(r.Context(), app, id)
	if errors.Is(err, ErrNotFound) {
		listHref, _ := httplib.Path(app, routeOwner, nameRoutesList)
		http.Redirect(w, r, listHref, http.StatusSeeOther)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}

	cfgJSON, err := builderConfigJSON(r.Context(), app)
	if err != nil {
		serverError(w, err)
		return
	}

	idStr := strconv.FormatInt(route.ID, 10)
	backHref, _ := httplib.Path(app, routeOwner, nameRoutesDetail, idStr)
	loadURL, _ := httplib.Path(app, routeOwner, nameBuilderProjectLoad, idStr)
	storeURL, _ := httplib.Path(app, routeOwner, nameBuilderProjectStore, idStr)
	uploadURL, _ := httplib.Path(app, routeOwner, nameBuilderAssetsUpload)
	themeURL, _ := httplib.Path(app, routeOwner, nameBuilderThemeStore, idStr)

	view := fragments.BuilderView{
		Title:      "Builder: " + route.Path,
		BackHref:   backHref,
		PagePath:   route.Path,
		Theme:      route.Theme,
		LoadURL:    loadURL,
		StoreURL:   storeURL,
		UploadURL:  uploadURL,
		ThemeURL:   themeURL,
		ConfigJSON: cfgJSON,
	}

	reqCtx := httplib.ContextWithApp(withBuilderView(r.Context(), view), app)
	httplib.HTMLFragHandler(fragments.FragBuilderDocument).ServeHTTP(w, r.WithContext(reqCtx))
}

// buildRefPayload separates header/footer partials from page content when a route links
// reference files; standalone pages pass through unchanged.
func buildRefPayload(parts RouteRefParts, pageSrc string) (contentHTML, headerHTML, footerHTML, headerHeadHTML string) {
	hasRefs := parts.HeaderPath != "" || parts.FooterPath != ""
	if !hasRefs {
		return pageSrc, "", "", ""
	}
	extracted := ExtractPageContent(pageSrc)
	if parts.HeaderSrc != "" {
		frag := BuilderHeaderFragment(parts.HeaderSrc)
		headerHTML = frag.BodyHTML
		headerHeadHTML = frag.HeadHTML
	}
	if parts.FooterSrc != "" {
		footerHTML = BuilderFooterFragment(parts.FooterSrc)
	}
	return extracted.Content, headerHTML, footerHTML, headerHeadHTML
}

func handleBuilderProjectLoad(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		http.Error(w, "route not found", http.StatusNotFound)
		return
	}
	route, err := getRoute(r.Context(), app, id)
	if errors.Is(err, ErrNotFound) {
		http.Error(w, "route not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "failed to load route", http.StatusInternalServerError)
		return
	}

	pageSrc, err := readVNodeText(r.Context(), app, route.PageID)
	if err != nil {
		http.Error(w, "page not found", http.StatusNotFound)
		return
	}

	parts, err := loadRouteRefParts(r.Context(), app, route.ID)
	if err != nil {
		http.Error(w, "failed to load route references", http.StatusInternalServerError)
		return
	}

	contentHTML, headerHTML, footerHTML, headerHeadHTML := buildRefPayload(parts, pageSrc)
	contentHTML, contentCSS := SplitContentStyles(contentHTML)

	var projectData any
	if route.GrapesProject != nil && strings.TrimSpace(*route.GrapesProject) != "" {
		var decoded any
		if json.Unmarshal([]byte(strings.TrimSpace(*route.GrapesProject)), &decoded) == nil {
			projectData = decoded
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"data":             projectData,
		"html":             contentHTML,
		"content_html":     contentHTML,
		"content_css":      contentCSS,
		"header_html":      headerHTML,
		"footer_html":      footerHTML,
		"header_head_html": headerHeadHTML,
		"includes": map[string]any{
			"header": nullableString(parts.HeaderPath),
			"footer": nullableString(parts.FooterPath),
		},
	})
}

func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

type builderProjectStorePayload struct {
	Data json.RawMessage `json:"data"`
	HTML string          `json:"html"`
	CSS  string          `json:"css"`
}

func handleBuilderProjectStore(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		http.Error(w, "route not found", http.StatusNotFound)
		return
	}
	route, err := getRoute(r.Context(), app, id)
	if errors.Is(err, ErrNotFound) {
		http.Error(w, "route not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "failed to load route", http.StatusInternalServerError)
		return
	}

	var payload builderProjectStorePayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "invalid JSON payload", http.StatusBadRequest)
		return
	}
	trimmedData := strings.TrimSpace(string(payload.Data))
	if trimmedData == "" || trimmedData == "null" {
		http.Error(w, "project data is required", http.StatusBadRequest)
		return
	}

	pageSrc, err := readVNodeText(r.Context(), app, route.PageID)
	if err != nil {
		http.Error(w, "page not found", http.StatusNotFound)
		return
	}
	extracted := ExtractPageContent(pageSrc)

	parts, err := loadRouteRefParts(r.Context(), app, route.ID)
	if err != nil {
		http.Error(w, "failed to load route references", http.StatusInternalServerError)
		return
	}

	fixedHTML := grapejs.FixNavbarLogos(payload.HTML)
	hasRefs := parts.HeaderPath != "" || parts.FooterPath != ""

	var savedSource string
	if hasRefs {
		headerInc := parts.HeaderPath
		if headerInc == "" {
			headerInc = extracted.LeadingInclude
		}
		footerInc := parts.FooterPath
		if footerInc == "" {
			footerInc = extracted.TrailingInclude
		}
		content := MergeContentCSS(fixedHTML, payload.CSS)
		savedSource = ComposePageTemplate(headerInc, content, footerInc)
	} else {
		var theme *grapejs.Theme
		if t, ok := resolveEffectiveTheme(r.Context(), app, CacheFromApp(app), route.Theme); ok {
			theme = t
		}
		savedSource = grapejs.FinalizePublishedHTML(fixedHTML, payload.CSS, route.Theme, theme)
	}

	if err := fsReplaceContent(r.Context(), app, route.PageID, strings.NewReader(savedSource)); err != nil {
		http.Error(w, "failed to save page content", http.StatusInternalServerError)
		return
	}

	if _, err := updateRouteProject(r.Context(), app, route.ID, &trimmedData); err != nil {
		http.Error(w, "failed to save project", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

type builderThemeStorePayload struct {
	Theme string `json:"theme"`
}

func handleBuilderThemeStore(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		http.Error(w, "route not found", http.StatusNotFound)
		return
	}
	var payload builderThemeStorePayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "invalid JSON payload", http.StatusBadRequest)
		return
	}

	themeID := strings.TrimSpace(payload.Theme)
	if !validRouteTheme(app, themeID) {
		http.Error(w, "unknown theme", http.StatusBadRequest)
		return
	}

	route, err := updateRouteTheme(r.Context(), app, id, themeID)
	if errors.Is(err, ErrNotFound) {
		http.Error(w, "route not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "failed to save theme", http.StatusInternalServerError)
		return
	}

	// Re-inject theme assets onto standalone HTML pages so saved file contents match the new theme.
	if parts, pErr := loadRouteRefParts(r.Context(), app, route.ID); pErr == nil && parts.HeaderPath == "" && parts.FooterPath == "" {
		if node, nErr := fsGetNode(r.Context(), app, route.PageID); nErr == nil && !node.IsDirectory && IsEditableHTMLName(node.Name) {
			if src, rErr := readVNodeText(r.Context(), app, route.PageID); rErr == nil {
				theme, _ := resolveEffectiveTheme(r.Context(), app, CacheFromApp(app), themeID)
				updated := grapejs.InjectThemeAssets(src, themeID, theme)
				if updated != src {
					_ = fsReplaceContent(r.Context(), app, route.PageID, strings.NewReader(updated))
				}
			}
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
}
