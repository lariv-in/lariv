package lib

import (
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/filesystem_sync_git/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var syncColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "directory", Label: "Directory", Default: true},
	{Key: "git_url", Label: "Git URL", Default: true},
	{Key: "git_identifier", Label: "Branch / Tag / Commit", Default: true},
	{Key: "subpath", Label: "Subpath", Default: true},
	{Key: "last_synced", Label: "Last Synced Commit", Default: true},
	{Key: "updated_at", Label: "Updated", Default: false},
}

func routePath(app *core.App, name string, args ...string) string {
	p, _ := httplib.Path(app, routeOwner, name, args...)
	return p
}

func optionalRoutePath(app *core.App, owner, name string, args ...string) string {
	p, err := httplib.Path(app, owner, name, args...)
	if err != nil {
		return ""
	}
	return p
}

func requestValues(r *http.Request) url.Values {
	out := url.Values{}
	for k, vs := range r.URL.Query() {
		out[k] = append([]string(nil), vs...)
	}
	if r.Method == http.MethodGet || r.Body == nil {
		return out
	}
	ct, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "multipart/") {
		mr := multipart.NewReader(r.Body, params["boundary"])
		for {
			part, err := mr.NextPart()
			if err == io.EOF || err != nil {
				break
			}
			name := part.FormName()
			if name == "" {
				continue
			}
			b, err := io.ReadAll(io.LimitReader(part, 8<<20))
			if err != nil {
				continue
			}
			out.Add(name, string(b))
		}
		return out
	}
	if err := r.ParseForm(); err == nil {
		for k, vs := range r.PostForm {
			out[k] = append([]string(nil), vs...)
		}
	}
	return out
}

func parseDirectoryID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(strings.TrimSpace(r.PathValue("directory_id")), 10, 64)
	return id, err == nil && id > 0
}

func parsePage(raw string) int {
	p, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || p < 1 {
		return 1
	}
	return p
}

func shortHash(h *string) string {
	if h == nil || strings.TrimSpace(*h) == "" {
		return ""
	}
	s := strings.TrimSpace(*h)
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

func pageURL(base string, q listQuery, columns string) string {
	v := url.Values{}
	if q.Query != "" {
		v.Set("q", q.Query)
	}
	if q.Sort != "" {
		v.Set("sort", q.Sort)
	}
	if q.Page > 1 {
		v.Set("page", strconv.Itoa(q.Page))
	}
	if q.PageSize > 0 {
		v.Set("page_size", strconv.Itoa(q.PageSize))
	}
	if columns != "" {
		v.Set("columns", columns)
	}
	if enc := v.Encode(); enc != "" {
		return base + "?" + enc
	}
	return base
}

func toggleSort(current, field string) string {
	label, dir := splitSort(current)
	if label == field && dir == "ASC" {
		return field + " DESC"
	}
	return field + " ASC"
}

func moduleMenu(app *core.App, active string) fragments.MenuSection {
	items := []fragments.MenuItem{}
	if fsRoot := optionalRoutePath(app, "filesystem", "root"); fsRoot != "" {
		items = append(items, fragments.MenuItem{Title: "All Files", Href: fsRoot})
	}
	items = append(items, fragments.MenuItem{Title: "Git Sync", Href: routePath(app, nameList), Active: active == "list"})
	return fragments.MenuSection{Title: "Filesystem", Items: items}
}

func luceneSchemaJSON(app *core.App) string {
	m, err := syncModel(app)
	if err != nil {
		return "{}"
	}
	s, err := m.LuceneSchema()
	if err != nil {
		return "{}"
	}
	return s
}

func parseSyncForm(app *core.App, r *http.Request, vals url.Values) (syncWrite, string) {
	gitURL := strings.TrimSpace(vals.Get("git_url"))
	if gitURL == "" {
		return syncWrite{}, "Git URL is required."
	}
	if strings.ContainsAny(gitURL, " \t\r\n") {
		return syncWrite{}, "Git URL cannot contain whitespace."
	}
	identifier, err := NormalizeIdentifier(vals.Get("git_identifier"))
	if err != nil {
		return syncWrite{}, err.Error()
	}
	subpath, err := NormalizeSubpath(vals.Get("subpath"))
	if err != nil {
		return syncWrite{}, err.Error()
	}
	dirID, err := strconv.ParseInt(strings.TrimSpace(vals.Get("directory_vnode_id")), 10, 64)
	if err != nil || dirID <= 0 {
		return syncWrite{}, "Select a directory."
	}
	getNode, err := fsGetNodeFromBus(app)
	if err != nil {
		return syncWrite{}, err.Error()
	}
	info, found, err := getNode(r.Context(), dirID)
	if err != nil {
		return syncWrite{}, err.Error()
	}
	if !found || !info.IsDirectory {
		return syncWrite{}, "Selected directory was not found."
	}
	return syncWrite{
		DirectoryVNodeID: dirID,
		GitURL:           gitURL,
		GitIdentifier:    identifier,
		Subpath:          subpath,
	}, ""
}

func handleList(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	vals := requestValues(r)
	q := listQuery{
		Query:    strings.TrimSpace(vals.Get("q")),
		Sort:     strings.TrimSpace(vals.Get("sort")),
		Page:     parsePage(vals.Get("page")),
		PageSize: webcomponents.ParsePageSize(vals.Get("page_size")),
	}
	colOpts, enabled, colEncoded := webcomponents.ParseColumns(strings.TrimSpace(vals.Get("columns")), syncColumnSpecs)
	colRaw := colEncoded
	listErr := ""
	items, total, err := listGitSyncs(r.Context(), pool, app, q)
	if errors.Is(err, errInvalidSearch) {
		listErr = err.Error()
		items, total = nil, 0
	} else if err != nil {
		serverError(w, err)
		return
	}
	pages := max(1, int((total+int64(q.PageSize)-1)/int64(q.PageSize)))
	base := routePath(app, nameList)
	rows := make([]fragments.SyncRow, 0, len(items))
	for _, s := range items {
		idStr := strconv.FormatInt(s.DirectoryVNodeID, 10)
		dirLabel := s.DirectoryPath
		if dirLabel == "" {
			dirLabel = s.DirectoryName
		}
		if dirLabel == "" {
			dirLabel = "#" + idStr
		}
		rows = append(rows, fragments.SyncRow{
			DirectoryID: idStr,
			Directory:   dirLabel,
			GitURL:      s.GitURL,
			Identifier:  s.GitIdentifier,
			Subpath:     s.Subpath,
			LastSynced:  shortHash(s.LastSyncedCommitHash),
			UpdatedAt:   s.UpdatedAt.Format("2006-01-02 15:04"),
			Href:        routePath(app, nameDetail, idStr),
			RunHref:     routePath(app, nameRun, idStr),
			EditHref:    routePath(app, nameEdit, idStr),
			DeleteHref:  routePath(app, nameDelete, idStr),
		})
	}
	view := fragments.ListView{
		Action:     base,
		Query:      q.Query,
		Sort:       q.Sort,
		Page:       q.Page,
		Pages:      pages,
		PageSize:   q.PageSize,
		Error:      listErr,
		Schema:     luceneSchemaJSON(app),
		Columns:    colOpts,
		Enabled:    enabled,
		Rows:       rows,
		CreateHref: routePath(app, nameCreate),
		URLHref:    pageURL(base, listQuery{Query: q.Query, Sort: toggleSort(q.Sort, "git_url"), Page: 1, PageSize: q.PageSize}, colRaw),
		IdentHref:  pageURL(base, listQuery{Query: q.Query, Sort: toggleSort(q.Sort, "git_identifier"), Page: 1, PageSize: q.PageSize}, colRaw),
		PrevHref:   pageURL(base, listQuery{Query: q.Query, Sort: q.Sort, Page: max(1, q.Page-1), PageSize: q.PageSize}, colRaw),
		NextHref:   pageURL(base, listQuery{Query: q.Query, Sort: q.Sort, Page: min(pages, q.Page+1), PageSize: q.PageSize}, colRaw),
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:  "Git Sync",
		Menus:  []fragments.MenuSection{moduleMenu(app, "list")},
		Crumbs: []fragments.Crumb{{Label: "Filesystem", Href: optionalRoutePath(app, "filesystem", "root")}, {Label: "Git Sync"}},
		Main:   fragments.ListPage(view),
	})
}

func formView(app *core.App, action, title, submit, errMsg string, s GitSync, lockDir bool) fragments.FormView {
	dirID := ""
	if s.DirectoryVNodeID > 0 {
		dirID = strconv.FormatInt(s.DirectoryVNodeID, 10)
	}
	dirDisplay := s.DirectoryPath
	if dirDisplay == "" {
		dirDisplay = s.DirectoryName
	}
	deleteHref := ""
	if s.DirectoryVNodeID > 0 && lockDir {
		deleteHref = routePath(app, nameDelete, dirID)
	}
	return fragments.FormView{
		Action:           action,
		Title:            title,
		Submit:           submit,
		Error:            errMsg,
		DirectoryID:      dirID,
		DirectoryDisplay: dirDisplay,
		DirectoryHref:    optionalRoutePath(app, "filesystem", "select"),
		GitURL:           s.GitURL,
		GitIdentifier:    s.GitIdentifier,
		Subpath:          s.Subpath,
		DeleteHref:       deleteHref,
	}
}

func handleCreateGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	fv := formView(app, routePath(app, nameCreate), "New Git Sync", "Create", "", GitSync{GitIdentifier: "main"}, false)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:  "New Git Sync",
		Modal:  true,
		Menus:  []fragments.MenuSection{moduleMenu(app, "list")},
		Crumbs: []fragments.Crumb{{Label: "Git Sync", Href: routePath(app, nameList)}, {Label: "New"}},
		Main:   fragments.SyncForm(fv),
	})
}

func handleCreateForGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	dirID, ok := parseDirectoryID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	s := GitSync{DirectoryVNodeID: dirID, GitIdentifier: "main"}
	if getNode, err := fsGetNodeFromBus(app); err == nil {
		if info, found, err := getNode(r.Context(), dirID); err == nil && found {
			s.DirectoryName = info.Name
			s.DirectoryPath = info.SlashPath
		}
	}
	fv := formView(app, routePath(app, nameCreate), "New Git Sync", "Create", "", s, false)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:  "New Git Sync",
		Modal:  true,
		Menus:  []fragments.MenuSection{moduleMenu(app, "list")},
		Crumbs: []fragments.Crumb{{Label: "Git Sync", Href: routePath(app, nameList)}, {Label: "New"}},
		Main:   fragments.SyncForm(fv),
	})
}

func handleCreatePost(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	vals := requestValues(r)
	in, errMsg := parseSyncForm(app, r, vals)
	if errMsg == "" {
		err := createGitSync(r.Context(), pool, in)
		if err == nil {
			http.Redirect(w, r, routePath(app, nameDetail, strconv.FormatInt(in.DirectoryVNodeID, 10)), http.StatusSeeOther)
			return
		}
		if !errors.Is(err, errConflict) {
			log.Printf("filesystem_sync_git: create: %v", err)
		}
		errMsg = err.Error()
	}
	s := GitSync{
		DirectoryVNodeID: in.DirectoryVNodeID,
		GitURL:           strings.TrimSpace(vals.Get("git_url")),
		GitIdentifier:    strings.TrimSpace(vals.Get("git_identifier")),
		Subpath:          strings.TrimSpace(vals.Get("subpath")),
	}
	fv := formView(app, routePath(app, nameCreate), "New Git Sync", "Create", errMsg, s, false)
	renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
		Title: "New Git Sync",
		Menus: []fragments.MenuSection{moduleMenu(app, "list")},
		Main:  fragments.SyncForm(fv),
	})
}

func handleDetail(app *core.App, w http.ResponseWriter, r *http.Request) {
	dirID, ok := parseDirectoryID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	s, err := getGitSync(r.Context(), pool, app, dirID)
	if errors.Is(err, errNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	idStr := strconv.FormatInt(dirID, 10)
	dirLabel := s.DirectoryPath
	if dirLabel == "" {
		dirLabel = s.DirectoryName
	}
	if dirLabel == "" {
		dirLabel = "#" + idStr
	}
	lastSynced := ""
	if s.LastSyncedCommitHash != nil {
		lastSynced = *s.LastSyncedCommitHash
	}
	itemMenu := fragments.MenuSection{
		Title: dirLabel,
		Items: []fragments.MenuItem{
			{Title: "Git Sync", Href: routePath(app, nameDetail, idStr), Active: true},
		},
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:  "Git Sync: " + dirLabel,
		Menus:  []fragments.MenuSection{itemMenu, moduleMenu(app, "list")},
		Crumbs: []fragments.Crumb{{Label: "Git Sync", Href: routePath(app, nameList)}, {Label: dirLabel}},
		Main: fragments.DetailPage(fragments.DetailView{
			Directory:     dirLabel,
			DirectoryHref: optionalRoutePath(app, "filesystem", "node", idStr),
			GitURL:        s.GitURL,
			Identifier:    s.GitIdentifier,
			Subpath:       s.Subpath,
			LastSynced:    lastSynced,
			UpdatedAt:     s.UpdatedAt.Format("2006-01-02 15:04"),
			RunHref:       routePath(app, nameRun, idStr),
			ForceHref:     routePath(app, nameForce, idStr),
			EditHref:      routePath(app, nameEdit, idStr),
			DeleteHref:    routePath(app, nameDelete, idStr),
		}),
	})
}

func handleEditGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	dirID, ok := parseDirectoryID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	s, err := getGitSync(r.Context(), pool, app, dirID)
	if errors.Is(err, errNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	idStr := strconv.FormatInt(dirID, 10)
	fv := formView(app, routePath(app, nameEdit, idStr), "Edit Git Sync", "Save changes", "", s, true)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:  "Edit Git Sync",
		Modal:  true,
		Menus:  []fragments.MenuSection{moduleMenu(app, "list")},
		Crumbs: []fragments.Crumb{{Label: "Git Sync", Href: routePath(app, nameList)}, {Label: "Edit"}},
		Main:   fragments.SyncForm(fv),
	})
}

func handleEditPost(app *core.App, w http.ResponseWriter, r *http.Request) {
	dirID, ok := parseDirectoryID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	vals := requestValues(r)
	in, errMsg := parseSyncForm(app, r, vals)
	if errMsg == "" {
		err := updateGitSync(r.Context(), pool, dirID, in)
		if err == nil {
			http.Redirect(w, r, routePath(app, nameDetail, strconv.FormatInt(in.DirectoryVNodeID, 10)), http.StatusSeeOther)
			return
		}
		if errors.Is(err, errNotFound) {
			http.NotFound(w, r)
			return
		}
		if !errors.Is(err, errConflict) {
			log.Printf("filesystem_sync_git: update %d: %v", dirID, err)
		}
		errMsg = err.Error()
	}
	idStr := strconv.FormatInt(dirID, 10)
	s := GitSync{
		DirectoryVNodeID: dirID,
		GitURL:           strings.TrimSpace(vals.Get("git_url")),
		GitIdentifier:    strings.TrimSpace(vals.Get("git_identifier")),
		Subpath:          strings.TrimSpace(vals.Get("subpath")),
	}
	fv := formView(app, routePath(app, nameEdit, idStr), "Edit Git Sync", "Save changes", errMsg, s, true)
	renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
		Title: "Edit Git Sync",
		Menus: []fragments.MenuSection{moduleMenu(app, "list")},
		Main:  fragments.SyncForm(fv),
	})
}

func handleDeleteGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	dirID, ok := parseDirectoryID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	s, err := getGitSync(r.Context(), pool, app, dirID)
	if errors.Is(err, errNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	idStr := strconv.FormatInt(dirID, 10)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Delete Git Sync",
		Modal: true,
		Main: fragments.ConfirmForm(fragments.ConfirmView{
			Action:  routePath(app, nameDelete, idStr),
			Title:   "Delete Git Sync",
			Message: fmt.Sprintf("Remove git sync configuration for %s? Files in the directory are not deleted.", s.GitURL),
			Submit:  "Delete",
			Variant: "error",
		}),
	})
}

func handleDeletePost(app *core.App, w http.ResponseWriter, r *http.Request) {
	dirID, ok := parseDirectoryID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if err := deleteGitSync(r.Context(), pool, dirID); err != nil && !errors.Is(err, errNotFound) {
		log.Printf("filesystem_sync_git: delete %d: %v", dirID, err)
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Delete Git Sync",
			Main: fragments.ConfirmForm(fragments.ConfirmView{
				Action:  routePath(app, nameDelete, strconv.FormatInt(dirID, 10)),
				Title:   "Delete Git Sync",
				Error:   err.Error(),
				Submit:  "Delete",
				Variant: "error",
			}),
		})
		return
	}
	http.Redirect(w, r, routePath(app, nameList), http.StatusSeeOther)
}

func handleRunGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderSyncConfirm(app, w, r, false)
}

func handleForceGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderSyncConfirm(app, w, r, true)
}

func renderSyncConfirm(app *core.App, w http.ResponseWriter, r *http.Request, force bool) {
	dirID, ok := parseDirectoryID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	actor, ok := actorFromBus(app, r.Context())
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	authFn, err := authorizeCreateInFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	allowed, err := authFn(r.Context(), dirID, actor)
	if err != nil {
		serverError(w, err)
		return
	}
	if !allowed {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	s, err := getGitSync(r.Context(), pool, app, dirID)
	if errors.Is(err, errNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	idStr := strconv.FormatInt(dirID, 10)
	title, actionName, submit, msg := "Git Sync", nameRun, "Run Git Sync", fmt.Sprintf("Fetch %s (%s) and merge if the commit changed.", s.GitURL, s.GitIdentifier)
	if force {
		title, actionName, submit, msg = "Force Sync", nameForce, "Force Sync", fmt.Sprintf("Fetch %s (%s) and merge unconditionally, even if the commit hash matches.", s.GitURL, s.GitIdentifier)
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: title,
		Modal: true,
		Main: fragments.ConfirmForm(fragments.ConfirmView{
			Action:  routePath(app, actionName, idStr),
			Title:   title,
			Message: msg,
			Submit:  submit,
		}),
	})
}

func handleRunPost(app *core.App, w http.ResponseWriter, r *http.Request) {
	executeSyncPost(app, w, r, false)
}

func handleForcePost(app *core.App, w http.ResponseWriter, r *http.Request) {
	executeSyncPost(app, w, r, true)
}

func executeSyncPost(app *core.App, w http.ResponseWriter, r *http.Request, force bool) {
	dirID, ok := parseDirectoryID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	actor, ok := actorFromBus(app, r.Context())
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	authFn, err := authorizeCreateInFromBus(app)
	if err != nil {
		serverError(w, err)
		return
	}
	allowed, err := authFn(r.Context(), dirID, actor)
	if err != nil {
		serverError(w, err)
		return
	}
	if !allowed {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	idStr := strconv.FormatInt(dirID, 10)
	title, actionName := "Git Sync", nameRun
	if force {
		title, actionName = "Force Sync", nameForce
	}
	outcome, err := runGitSync(r.Context(), app, dirID, actor, force)
	if err != nil {
		log.Printf("filesystem_sync_git: %s dir=%d: %v", actionName, dirID, err)
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: title,
			Main: fragments.ConfirmForm(fragments.ConfirmView{
				Action: routePath(app, actionName, idStr),
				Title:  title,
				Error:  err.Error(),
				Submit: title,
			}),
		})
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: title + " Result",
		Main: fragments.SyncResult(fragments.ResultView{
			Title:    title + " complete",
			Skipped:  outcome.Skipped,
			CommitID: outcome.CommitID,
			Rows: []fragments.StatRow{
				{Label: "Directories created", Value: strconv.FormatInt(outcome.Summary.DirsCreated, 10)},
				{Label: "Directories kept", Value: strconv.FormatInt(outcome.Summary.DirsKept, 10)},
				{Label: "Files created", Value: strconv.FormatInt(outcome.Summary.FilesCreated, 10)},
				{Label: "Files updated", Value: strconv.FormatInt(outcome.Summary.FilesUpdated, 10)},
				{Label: "Files unchanged", Value: strconv.FormatInt(outcome.Summary.FilesUnchanged, 10)},
				{Label: "Nodes deleted", Value: strconv.FormatInt(outcome.Summary.NodesDeleted, 10)},
			},
			BackHref: optionalRoutePath(app, "filesystem", "node", idStr),
		}),
	})
}
