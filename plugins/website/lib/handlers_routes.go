package lib

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	grapejs "github.com/lariv-in/lariv/plugins/lariv_grapejs/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
	"github.com/lariv-in/lariv/plugins/website/lib/fragments"
)

func formatTS(t time.Time, loc *time.Location) string {
	if t.IsZero() {
		return ""
	}
	if loc == nil {
		loc = time.UTC
	}
	return t.In(loc).Format("2006-01-02 15:04")
}

func routesListCrumbs() []fragments.Crumb {
	return []fragments.Crumb{{Label: "Website"}}
}

func routeDetailCrumbs(app *core.App, route DBRoute) []fragments.Crumb {
	listHref, _ := httplib.Path(app, routeOwner, nameRoutesList)
	return []fragments.Crumb{
		{Label: "Website", Href: listHref},
		{Label: route.Path},
	}
}

func routeFormCrumbs(app *core.App, label string) []fragments.Crumb {
	listHref, _ := httplib.Path(app, routeOwner, nameRoutesList)
	return []fragments.Crumb{
		{Label: "Website", Href: listHref},
		{Label: label},
	}
}

func buildRouteDetailSidebar(app *core.App, route DBRoute, activeSub string) []fragments.SidebarSection {
	idStr := strconv.FormatInt(route.ID, 10)
	detailHref, _ := httplib.Path(app, routeOwner, nameRoutesDetail, idStr)
	editHref, _ := httplib.Path(app, routeOwner, nameRoutesEditGet, idStr)
	deleteHref, _ := httplib.Path(app, routeOwner, nameRoutesDeleteGet, idStr)
	builderHref, _ := httplib.Path(app, routeOwner, nameBuilder, idStr)

	items := []fragments.SidebarItem{
		{Title: "Overview", Href: detailHref, Active: activeSub == "detail"},
	}
	if node, err := fsGetNode(context.Background(), app, route.PageID); err == nil && !node.IsDirectory && IsEditableHTMLName(node.Name) {
		items = append(items, fragments.SidebarItem{Title: "Visual Builder", Href: builderHref, Active: activeSub == "builder"})
	}
	items = append(items,
		fragments.SidebarItem{Title: "Edit", Href: editHref, Active: activeSub == "edit"},
		fragments.SidebarItem{Title: "Delete", Href: deleteHref, Active: activeSub == "delete"},
	)
	return []fragments.SidebarSection{{
		Title: route.Path,
		Items: items,
	}}
}

func routeThemeLabel(app *core.App, themeID string) string {
	trimmed := strings.TrimSpace(themeID)
	if trimmed == "" {
		return "None"
	}
	if trimmed == RawFileTheme {
		return "Raw File"
	}
	if theme, ok := grapejs.ThemeByID(app, trimmed); ok && strings.TrimSpace(theme.Label) != "" {
		return theme.Label
	}
	return trimmed
}

func routeThemeOptions(app *core.App, selected string) []fragments.ThemeOption {
	themes := grapejs.Themes(app)
	opts := make([]fragments.ThemeOption, 0, len(themes)+1)
	opts = append(opts, fragments.ThemeOption{
		Value:    RawFileTheme,
		Label:    "Raw File",
		Selected: selected == RawFileTheme,
	})
	for _, entry := range themes {
		label := strings.TrimSpace(entry.Value.Label)
		if label == "" {
			label = entry.ID
		}
		opts = append(opts, fragments.ThemeOption{
			Value:    entry.ID,
			Label:    label,
			Selected: entry.ID == selected,
		})
	}
	return opts
}

func validRouteTheme(app *core.App, themeID string) bool {
	trimmed := strings.TrimSpace(themeID)
	if trimmed == "" || trimmed == RawFileTheme || trimmed == CustomThemeID {
		return true
	}
	_, ok := grapejs.ThemeByID(app, trimmed)
	return ok
}

var routeColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "path", Label: "Path", Default: true},
	{Key: "page", Label: "Page", Default: true},
	{Key: "status", Label: "Status", Default: true},
	{Key: "theme", Label: "Theme", Default: true},
	{Key: "updated", Label: "Updated"},
}

func sortHeader(baseHref, query, currentSort, label, ascKey, descKey, columns string, pageSize int) fragments.SortHeader {
	nextSort := ascKey
	dir := ""
	switch currentSort {
	case ascKey:
		dir = "asc"
		nextSort = descKey
	case descKey:
		dir = "desc"
		nextSort = ascKey
	}
	v := url.Values{}
	if query != "" {
		v.Set("q", query)
	}
	v.Set("sort", nextSort)
	if columns != "" {
		v.Set("columns", columns)
	}
	if pageSize != webcomponents.ParsePageSize("") {
		v.Set("page_size", strconv.Itoa(pageSize))
	}
	return fragments.SortHeader{
		Label: label,
		Href:  baseHref + "?" + v.Encode(),
		Dir:   dir,
	}
}

func pageNavHref(baseHref, query, sort string, page int, columns string, pageSize int) string {
	v := url.Values{}
	if query != "" {
		v.Set("q", query)
	}
	if sort != "" {
		v.Set("sort", sort)
	}
	if columns != "" {
		v.Set("columns", columns)
	}
	if pageSize != webcomponents.ParsePageSize("") {
		v.Set("page_size", strconv.Itoa(pageSize))
	}
	v.Set("page", strconv.Itoa(page))
	return baseHref + "?" + v.Encode()
}

// routeQueryValues reads form fields from the multipart body (up to 10 MiB) on RFC 10008
// QUERY requests when present, falling back to URL query parameters.
func routeQueryValues(r *http.Request) url.Values {
	if r.Method == httplib.MethodQuery {
		_ = r.ParseMultipartForm(10 << 20)
		if len(r.Form) > 0 {
			return r.Form
		}
	}
	return r.URL.Query()
}

func handleRoutesList(app *core.App, w http.ResponseWriter, r *http.Request) {
	vals := routeQueryValues(r)
	queryText := strings.TrimSpace(vals.Get("q"))
	sortSpec := NormalizeRouteSort(vals.Get("sort"))
	pageNum := webcomponents.ParsePage(vals.Get("page"))
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(vals.Get("columns"), routeColumnSpecs)

	res, err := listRoutes(r.Context(), app, ListRoutesFilter{
		Query:          queryText,
		Sort:           sortSpec,
		Page:           pageNum,
		PageSize:       pageSize,
		EnabledColumns: colEnabled,
	})
	var errMsg string
	if err != nil {
		if valErr, ok := errors.AsType[ValidationError](err); ok {
			errMsg = valErr.Message
		} else {
			serverError(w, err)
			return
		}
	}

	listHref, _ := httplib.Path(app, routeOwner, nameRoutesList)
	createHref, _ := httplib.Path(app, routeOwner, nameRoutesCreateGet)
	var schemaJSON string
	if m, mErr := Model(app); mErr == nil && m != nil {
		schemaJSON, _ = m.LuceneSchema()
	}

	wantPage := colEnabled["page"]
	wantStatus := colEnabled["status"]
	wantTheme := colEnabled["theme"]
	wantUpdated := colEnabled["updated"]

	rows := make([]fragments.RouteRow, 0, len(res.Routes))
	for _, rt := range res.Routes {
		idStr := strconv.FormatInt(rt.ID, 10)
		detailHref, _ := httplib.Path(app, routeOwner, nameRoutesDetail, idStr)
		editHref, _ := httplib.Path(app, routeOwner, nameRoutesEditGet, idStr)
		deleteHref, _ := httplib.Path(app, routeOwner, nameRoutesDeleteGet, idStr)
		var pageName, pageHref, activeLabel, themeLabel, updatedAt string
		if wantPage {
			pageIDStr := strconv.FormatInt(rt.PageID, 10)
			pageHref, _ = httplib.Path(app, "filesystem", "node", pageIDStr)
			pageName = "#" + pageIDStr
			if node, nErr := fsGetNode(r.Context(), app, rt.PageID); nErr == nil {
				if node.SlashPath != "" {
					pageName = node.SlashPath
				} else {
					pageName = node.Name
				}
			}
		}
		if wantStatus {
			activeLabel = "Inactive"
			if rt.IsActive {
				activeLabel = "Active"
			}
		}
		if wantTheme {
			themeLabel = routeThemeLabel(app, rt.Theme)
		}
		if wantUpdated {
			updatedAt = formatTS(rt.UpdatedAt, usersLib.Location(app, r.Context()))
		}
		rows = append(rows, fragments.RouteRow{
			IDText:      idStr,
			Path:        rt.Path,
			DetailHref:  detailHref,
			PageName:    pageName,
			PageHref:    pageHref,
			ActiveLabel: activeLabel,
			ThemeLabel:  themeLabel,
			UpdatedAt:   updatedAt,
			EditHref:    editHref,
			DeleteHref:  deleteHref,
		})
	}

	var prevHref, nextHref string
	if res.Page > 1 {
		prevHref = pageNavHref(listHref, queryText, res.Sort, res.Page-1, colEncoded, pageSize)
	}
	if res.Page < res.Pages {
		nextHref = pageNavHref(listHref, queryText, res.Sort, res.Page+1, colEncoded, pageSize)
	}

	view := fragments.RouteListView{
		FilterAction: listHref,
		CreateHref:   createHref,
		Query:        queryText,
		Schema:       schemaJSON,
		Sort:         res.Sort,
		Error:        errMsg,
		Columns:      colOpts,
		Enabled:      colEnabled,
		SortPath:     sortHeader(listHref, queryText, res.Sort, "Path", "Path ASC", "Path DESC", colEncoded, pageSize),
		SortActive:   sortHeader(listHref, queryText, res.Sort, "Status", "IsActive DESC", "IsActive ASC", colEncoded, pageSize),
		SortTheme:    sortHeader(listHref, queryText, res.Sort, "Theme", "Theme ASC", "Theme DESC", colEncoded, pageSize),
		SortUpdated:  sortHeader(listHref, queryText, res.Sort, "Updated", "UpdatedAt DESC", "UpdatedAt ASC", colEncoded, pageSize),
		Rows:         rows,
		Page:         res.Page,
		Pages:        res.Pages,
		PageSize:     pageSize,
		PrevHref:     prevHref,
		NextHref:     nextHref,
	}

	status := http.StatusOK
	if errMsg != "" {
		status = http.StatusUnprocessableEntity
	}
	renderPage(app, w, r, status, fragments.Page{
		Title:   "Website Routes",
		Crumbs:  routesListCrumbs(),
		Sidebar: websiteAdminSidebar(app, "routes"),
		Main:    fragments.RoutesListPage(view),
	})
}

func handleRouteDetail(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	route, err := getRoute(r.Context(), app, id)
	if errors.Is(err, ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}

	idStr := strconv.FormatInt(route.ID, 10)
	pageIDStr := strconv.FormatInt(route.PageID, 10)
	pageHref, _ := httplib.Path(app, "filesystem", "node", pageIDStr)
	editHref, _ := httplib.Path(app, routeOwner, nameRoutesEditGet, idStr)
	deleteHref, _ := httplib.Path(app, routeOwner, nameRoutesDeleteGet, idStr)
	builderHref := ""
	pageName := "#" + pageIDStr
	if node, nErr := fsGetNode(r.Context(), app, route.PageID); nErr == nil {
		if node.SlashPath != "" {
			pageName = node.SlashPath
		} else {
			pageName = node.Name
		}
		if !node.IsDirectory && IsEditableHTMLName(node.Name) {
			builderHref, _ = httplib.Path(app, routeOwner, nameBuilder, idStr)
		}
	}

	refIDs, err := getRouteReferences(r.Context(), app, route.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	refs := make([]fragments.RefNodeItem, 0, len(refIDs))
	for _, refID := range refIDs {
		refStr := strconv.FormatInt(refID, 10)
		refHref, _ := httplib.Path(app, "filesystem", "node", refStr)
		name := "#" + refStr
		path := name
		if node, nErr := fsGetNode(r.Context(), app, refID); nErr == nil {
			name = node.Name
			if node.SlashPath != "" {
				path = node.SlashPath
			} else {
				path = node.Name
			}
		}
		refs = append(refs, fragments.RefNodeItem{
			ID:   refID,
			Name: name,
			Path: path,
			Href: refHref,
		})
	}

	activeLabel := "Inactive"
	if route.IsActive {
		activeLabel = "Active"
	}
	liveHref := ""
	if route.IsActive && !strings.ContainsAny(route.Path, "*{") {
		liveHref = route.Path
	}

	refsTable, _ := httplib.Path(app, "filesystem", "file_selected")
	view := fragments.RouteDetailView{
		IDText:        idStr,
		Path:          route.Path,
		LiveHref:      liveHref,
		BuilderHref:   builderHref,
		EditHref:      editHref,
		DeleteHref:    deleteHref,
		PageName:      pageName,
		PageHref:      pageHref,
		ActiveLabel:   activeLabel,
		ThemeLabel:    routeThemeLabel(app, route.Theme),
		UpdatedAt:     formatTS(route.UpdatedAt, usersLib.Location(app, r.Context())),
		CreatedAt:     formatTS(route.CreatedAt, usersLib.Location(app, r.Context())),
		References:    refs,
		RefsTableHref: refsTable,
		RefsJSON:      refItemsJSON(r.Context(), app, refIDs),
	}

	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   route.Path,
		Crumbs:  routeDetailCrumbs(app, route),
		Sidebar: websiteAdminSidebar(app, "", buildRouteDetailSidebar(app, route, "detail")...),
		Main:    fragments.RouteDetailPage(view),
	})
}

func refItemsJSON(ctx context.Context, app *core.App, refIDs []int64) string {
	type chipItem struct {
		Key   int64  `json:"Key"`
		Value string `json:"Value"`
	}
	items := make([]chipItem, 0, len(refIDs))
	for _, refID := range refIDs {
		label := "#" + strconv.FormatInt(refID, 10)
		if node, err := fsGetNode(ctx, app, refID); err == nil {
			if node.SlashPath != "" {
				label = node.SlashPath
			} else {
				label = node.Name
			}
		}
		items = append(items, chipItem{Key: refID, Value: label})
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

func buildRouteFormView(ctx context.Context, app *core.App, route *DBRoute, pathVal, pageSource, newPageName string, pageID *int64, refIDs []int64, isActive bool, theme, errMsg string) fragments.RouteFormView {
	pickerBase, _ := httplib.Path(app, "filesystem", "file_select")
	pagePicker := ""
	refsPicker := ""
	if pickerBase != "" {
		pagePicker = pickerBase + "?for=page"
		refsPicker = pickerBase + "?for=references&multi=1"
	}
	refsTable, _ := httplib.Path(app, "filesystem", "file_selected")
	refsCreate, _ := httplib.Path(app, "filesystem", "upload")
	listHref, _ := httplib.Path(app, routeOwner, nameRoutesList)

	var action, title, cancelHref, deleteHref string
	isEdit := route != nil
	if isEdit {
		idStr := strconv.FormatInt(route.ID, 10)
		action, _ = httplib.Path(app, routeOwner, nameRoutesEditPost, idStr)
		cancelHref, _ = httplib.Path(app, routeOwner, nameRoutesDetail, idStr)
		deleteHref, _ = httplib.Path(app, routeOwner, nameRoutesDeleteGet, idStr)
		title = "Edit Route"
	} else {
		action, _ = httplib.Path(app, routeOwner, nameRoutesCreatePost)
		cancelHref = listHref
		title = "Create Route"
	}
	if pageSource != "create_new" {
		pageSource = "existing"
	}

	return fragments.RouteFormView{
		IsEdit:        isEdit,
		Title:         title,
		Action:        action,
		CancelHref:    cancelHref,
		DeleteHref:    deleteHref,
		Error:         errMsg,
		Path:          pathVal,
		PageSource:    pageSource,
		Page:          resolveNodeFK(ctx, app, pageID, pagePicker),
		NewPageName:   newPageName,
		RefsHref:       refsPicker,
		RefsCreateHref: refsCreate,
		RefsTableHref:  refsTable,
		RefsJSON:      refItemsJSON(ctx, app, refIDs),
		IsActive:      isActive,
		Theme:         theme,
		ThemeOptions:  routeThemeOptions(app, theme),
	}
}

func handleRouteCreateGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	view := buildRouteFormView(r.Context(), app, nil, "", "existing", "", nil, nil, true, "", "")
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   view.Title,
		Modal:   true,
		Crumbs:  routeFormCrumbs(app, "Create"),
		Sidebar: websiteAdminSidebar(app, "routes"),
		Main:    fragments.RouteForm(view),
	})
}

func handleRouteCreatePost(app *core.App, w http.ResponseWriter, r *http.Request) {
	if err := parseRequestForm(r); err != nil {
		view := buildRouteFormView(r.Context(), app, nil, "", "existing", "", nil, nil, true, "", "invalid form submission")
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:   view.Title,
			Crumbs:  routeFormCrumbs(app, "Create"),
			Sidebar: websiteAdminSidebar(app, "routes"),
			Main:    fragments.RouteForm(view),
		})
		return
	}

	rawPath := r.FormValue("path")
	normPath := NormalizeRoutePath(rawPath)
	pageSource := strings.TrimSpace(r.FormValue("page_source"))
	if pageSource != "create_new" {
		pageSource = "existing"
	}
	newPageName := strings.TrimSpace(r.FormValue("new_page_name"))
	pageIDOpt, pageIDErr := parseOptPositiveID(r.FormValue("page_id"))
	refIDs := parseRefIDs(r.Form["references"])
	isActive := parseCheckbox(r.Form["is_active"])
	theme := strings.TrimSpace(r.FormValue("theme"))

	var errMsg string
	if strings.TrimSpace(rawPath) == "" {
		errMsg = "Path is required"
	} else if !validRouteTheme(app, theme) {
		errMsg = "Unknown theme selected"
	}

	var resolvedPageID int64
	if errMsg == "" {
		if pageSource == "create_new" {
			if newPageName == "" || strings.ContainsAny(newPageName, `/\`) {
				errMsg = "Enter a valid file name without slashes"
			} else {
				if !strings.Contains(newPageName, ".") {
					newPageName += ".html"
				}
				cfg := Config(app)
				createdNode, err := fsCreateFileAt(r.Context(), app, cfg.NewPageRootSegments(), newPageName, strings.NewReader(BlankPageStarterHTML))
				if err != nil {
					errMsg = "Failed to create HTML file: " + err.Error()
				} else {
					resolvedPageID = createdNode.ID
					pageIDOpt = &createdNode.ID
				}
			}
		} else {
			if pageIDErr != nil || pageIDOpt == nil {
				errMsg = "Template Page is required"
			} else {
				node, err := fsGetNode(r.Context(), app, *pageIDOpt)
				if err != nil || node.IsDirectory {
					errMsg = "Template Page must be a valid file"
				} else {
					resolvedPageID = node.ID
				}
			}
		}
	}

	if errMsg == "" {
		for _, refID := range refIDs {
			node, err := fsGetNode(r.Context(), app, refID)
			if err != nil || node.IsDirectory {
				errMsg = "All reference entries must be files"
				break
			}
		}
	}

	if errMsg != "" {
		view := buildRouteFormView(r.Context(), app, nil, rawPath, pageSource, newPageName, pageIDOpt, refIDs, isActive, theme, errMsg)
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:   view.Title,
			Crumbs:  routeFormCrumbs(app, "Create"),
			Sidebar: websiteAdminSidebar(app, "routes"),
			Main:    fragments.RouteForm(view),
		})
		return
	}

	route, err := createRoute(r.Context(), app, normPath, resolvedPageID, isActive, theme, refIDs)
	if errors.Is(err, ErrDuplicatePath) {
		view := buildRouteFormView(r.Context(), app, nil, normPath, pageSource, newPageName, pageIDOpt, refIDs, isActive, theme, "A route with this path already exists")
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:   view.Title,
			Crumbs:  routeFormCrumbs(app, "Create"),
			Sidebar: websiteAdminSidebar(app, "routes"),
			Main:    fragments.RouteForm(view),
		})
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}

	detailHref, _ := httplib.Path(app, routeOwner, nameRoutesDetail, strconv.FormatInt(route.ID, 10))
	http.Redirect(w, r, detailHref, http.StatusSeeOther)
}

func handleRouteEditGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	route, err := getRoute(r.Context(), app, id)
	if errors.Is(err, ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	refIDs, err := getRouteReferences(r.Context(), app, route.ID)
	if err != nil {
		serverError(w, err)
		return
	}

	view := buildRouteFormView(r.Context(), app, &route, route.Path, "existing", "", &route.PageID, refIDs, route.IsActive, route.Theme, "")
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   view.Title,
		Modal:   true,
		Crumbs:  routeDetailCrumbs(app, route),
		Sidebar: websiteAdminSidebar(app, "", buildRouteDetailSidebar(app, route, "edit")...),
		Main:    fragments.RouteForm(view),
	})
}

func handleRouteEditPost(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	route, err := getRoute(r.Context(), app, id)
	if errors.Is(err, ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}

	if err := parseRequestForm(r); err != nil {
		view := buildRouteFormView(r.Context(), app, &route, route.Path, "existing", "", &route.PageID, nil, route.IsActive, route.Theme, "invalid form submission")
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:   view.Title,
			Crumbs:  routeDetailCrumbs(app, route),
			Sidebar: websiteAdminSidebar(app, "", buildRouteDetailSidebar(app, route, "edit")...),
			Main:    fragments.RouteForm(view),
		})
		return
	}

	rawPath := r.FormValue("path")
	normPath := NormalizeRoutePath(rawPath)
	pageIDOpt, pageIDErr := parseOptPositiveID(r.FormValue("page_id"))
	refIDs := parseRefIDs(r.Form["references"])
	isActive := parseCheckbox(r.Form["is_active"])
	theme := strings.TrimSpace(r.FormValue("theme"))

	var errMsg string
	if strings.TrimSpace(rawPath) == "" {
		errMsg = "Path is required"
	} else if !validRouteTheme(app, theme) {
		errMsg = "Unknown theme selected"
	} else if pageIDErr != nil || pageIDOpt == nil {
		errMsg = "Template Page is required"
	} else {
		node, err := fsGetNode(r.Context(), app, *pageIDOpt)
		if err != nil || node.IsDirectory {
			errMsg = "Template Page must be a valid file"
		}
	}

	if errMsg == "" {
		for _, refID := range refIDs {
			node, err := fsGetNode(r.Context(), app, refID)
			if err != nil || node.IsDirectory {
				errMsg = "All reference entries must be files"
				break
			}
		}
	}

	if errMsg != "" {
		view := buildRouteFormView(r.Context(), app, &route, rawPath, "existing", "", pageIDOpt, refIDs, isActive, theme, errMsg)
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:   view.Title,
			Crumbs:  routeDetailCrumbs(app, route),
			Sidebar: websiteAdminSidebar(app, "", buildRouteDetailSidebar(app, route, "edit")...),
			Main:    fragments.RouteForm(view),
		})
		return
	}

	updated, err := updateRoute(r.Context(), app, route.ID, normPath, *pageIDOpt, isActive, theme, refIDs)
	if errors.Is(err, ErrDuplicatePath) {
		view := buildRouteFormView(r.Context(), app, &route, normPath, "existing", "", pageIDOpt, refIDs, isActive, theme, "A route with this path already exists")
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:   view.Title,
			Crumbs:  routeDetailCrumbs(app, route),
			Sidebar: websiteAdminSidebar(app, "", buildRouteDetailSidebar(app, route, "edit")...),
			Main:    fragments.RouteForm(view),
		})
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}

	detailHref, _ := httplib.Path(app, routeOwner, nameRoutesDetail, strconv.FormatInt(updated.ID, 10))
	http.Redirect(w, r, detailHref, http.StatusSeeOther)
}

func buildDeleteView(app *core.App, route DBRoute, errMsg string) fragments.DeleteView {
	idStr := strconv.FormatInt(route.ID, 10)
	action, _ := httplib.Path(app, routeOwner, nameRoutesDeletePost, idStr)
	cancelHref, _ := httplib.Path(app, routeOwner, nameRoutesDetail, idStr)
	return fragments.DeleteView{
		Title:      "Delete Route",
		Action:     action,
		CancelHref: cancelHref,
		Error:      errMsg,
		Message:    "Delete website route " + route.Path + "? The linked filesystem file will remain intact.",
	}
}

func handleRouteDeleteGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	route, err := getRoute(r.Context(), app, id)
	if errors.Is(err, ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}

	view := buildDeleteView(app, route, "")
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:   view.Title,
		Modal:   true,
		Crumbs:  routeDetailCrumbs(app, route),
		Sidebar: websiteAdminSidebar(app, "", buildRouteDetailSidebar(app, route, "delete")...),
		Main:    fragments.RouteDeleteForm(view),
	})
}

func handleRouteDeletePost(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, ok := parsePositiveID(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	route, err := getRoute(r.Context(), app, id)
	if errors.Is(err, ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}

	if err := deleteRoute(r.Context(), app, id); err != nil {
		view := buildDeleteView(app, route, err.Error())
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:   view.Title,
			Crumbs:  routeDetailCrumbs(app, route),
			Sidebar: websiteAdminSidebar(app, "", buildRouteDetailSidebar(app, route, "delete")...),
			Main:    fragments.RouteDeleteForm(view),
		})
		return
	}

	listHref, _ := httplib.Path(app, routeOwner, nameRoutesList)
	http.Redirect(w, r, listHref, http.StatusSeeOther)
}
