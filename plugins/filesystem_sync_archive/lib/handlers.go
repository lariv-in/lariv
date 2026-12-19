package lib

import (
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	syncLib "github.com/lariv-in/lariv/plugins/filesystem_sync/lib"
	"github.com/lariv-in/lariv/plugins/filesystem_sync_archive/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

const archiveAccept = ".zip,.tar,.tgz,.tar.gz,.tar.bz2,.tar.xz,.tar.zst,.7z,.rar,.gz,.bz2,.xz,.zst,.lz4,.br,.sz,.zz"

func archiveForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromBus(app, r.Context())
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	parentID, err := parentIDFromPath(r)
	if err != nil {
		failPage(app, w, r, actor, err)
		return
	}
	authFn, err := authorizeCreateInFromBus(app)
	if err != nil {
		failPage(app, w, r, actor, err)
		return
	}
	allowed, err := authFn(r.Context(), parentID, actor)
	if err != nil {
		failPage(app, w, r, actor, err)
		return
	}
	if !allowed {
		failPage(app, w, r, actor, errForbidden)
		return
	}
	renderUploadForm(app, w, r, parentID, actor, "")
}

// archiveSubmit parses the multipart upload (32 MiB in-memory threshold), reads the archive
// fully into memory, extracts it to a temp directory, runs filesystem_sync, and streams
// progress events to the optional progressHub entry matching progress_id.
func archiveSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, ok := actorFromBus(app, ctx)
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	if err := r.ParseMultipartForm(32 << 20); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		failPage(app, w, r, actor, validationf("could not read the form: %v", err))
		return
	}
	parentID, err := parentIDFromRequest(r)
	if err != nil {
		failPage(app, w, r, actor, err)
		return
	}
	authFn, err := authorizeCreateInFromBus(app)
	if err != nil {
		failPage(app, w, r, actor, err)
		return
	}
	allowed, err := authFn(ctx, parentID, actor)
	if err != nil {
		failPage(app, w, r, actor, err)
		return
	}
	if !allowed {
		failPage(app, w, r, actor, errForbidden)
		return
	}

	if r.MultipartForm == nil || r.MultipartForm.File == nil || len(r.MultipartForm.File["archive_file"]) == 0 || r.MultipartForm.File["archive_file"][0].Filename == "" {
		renderUploadForm(app, w, r, parentID, actor, "Choose an archive.")
		return
	}
	header := r.MultipartForm.File["archive_file"][0]
	file, err := header.Open()
	if err != nil {
		renderUploadForm(app, w, r, parentID, actor, reportError("open archive "+header.Filename, err))
		return
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		renderUploadForm(app, w, r, parentID, actor, reportError("read archive "+header.Filename, err))
		return
	}

	hub, _ := app.GetItem[*progressHub](busNamespace, busProgress)
	meter := newArchiveMeter(data, hub.publisher(progressIDFrom(r), actor.UserID))
	meter.report(true)

	extracted, err := extractArchive(ctx, header.Filename, data, meter)
	if err != nil {
		meter.fail(err)
		renderUploadForm(app, w, r, parentID, actor, reportError("archive sync "+header.Filename, err))
		return
	}
	defer extracted.Cleanup()

	syncFn, err := syncDirectoryFromBus(app)
	if err != nil {
		meter.fail(err)
		failPage(app, w, r, actor, err)
		return
	}

	meter.phase(phaseSyncing)
	var ownerPtr *int64
	if actor.UserID > 0 {
		id := actor.UserID
		ownerPtr = &id
	}
	summary, err := syncFn(ctx, extracted.Entries, syncLib.Options{
		ParentID:    parentID,
		Actor:       actor,
		EnforceAuth: true,
		OwnerID:     ownerPtr,
		OnProgress:  meter.syncProgress,
	})
	if err != nil {
		meter.fail(err)
		renderUploadForm(app, w, r, parentID, actor, reportError("archive sync "+header.Filename, err))
		return
	}

	meter.done(extracted.Telemetry)
	renderArchiveResult(app, w, r, parentID, actor, extracted, summary)
}

func renderUploadForm(app *core.App, w http.ResponseWriter, r *http.Request, parentID int64, actor usersLib.Actor, errMsg string) {
	cancel, err := folderURL(app, parentID)
	if err != nil {
		failPage(app, w, r, actor, err)
		return
	}
	action, err := submitRoute(app, parentID)
	if err != nil {
		failPage(app, w, r, actor, err)
		return
	}
	pid := uuid.NewString()
	pURL, err := progressURL(app, pid)
	if err != nil {
		failPage(app, w, r, actor, err)
		return
	}
	view := fragments.FormView{
		Title:       "Sync folder from archive",
		Action:      action,
		Submit:      "Sync archive",
		Error:       errMsg,
		Cancel:      cancel,
		FileAccept:  archiveAccept,
		Message:     "Updates matching files in place, adds new entries, and removes entries missing from the archive.",
		ProgressID:  pid,
		ProgressURL: pURL,
	}
	page, err := buildPage(app, r, parentID, actor, view.Title, fragments.ArchiveUploadForm(view))
	if err != nil {
		failPage(app, w, r, actor, err)
		return
	}
	renderPage(app, w, r, formStatus(errMsg), page)
}

func renderArchiveResult(app *core.App, w http.ResponseWriter, r *http.Request, parentID int64, actor usersLib.Actor, extracted ExtractResult, summary syncLib.Summary) {
	back, err := folderURL(app, parentID)
	if err != nil {
		failPage(app, w, r, actor, err)
		return
	}
	view := fragments.ArchiveResultView{
		Title:  "Archive synced",
		Format: extracted.Format,
		Rows:   resultRows(extracted, summary),
		Back:   back,
	}
	page, err := buildPage(app, r, parentID, actor, view.Title, fragments.ArchiveResult(view))
	if err != nil {
		failPage(app, w, r, actor, err)
		return
	}
	renderPage(app, w, r, http.StatusOK, page)
}

func resultRows(extracted ExtractResult, summary syncLib.Summary) []fragments.ResultRow {
	t := extracted.Telemetry
	rows := []fragments.ResultRow{
		{Label: "Files created", Value: strconv.FormatInt(summary.FilesCreated, 10)},
		{Label: "Files updated", Value: strconv.FormatInt(summary.FilesUpdated, 10)},
		{Label: "Files unchanged", Value: strconv.FormatInt(summary.FilesUnchanged, 10)},
		{Label: "Folders created", Value: strconv.FormatInt(summary.DirsCreated, 10)},
		{Label: "Folders kept", Value: strconv.FormatInt(summary.DirsKept, 10)},
		{Label: "Items deleted", Value: strconv.FormatInt(summary.NodesDeleted, 10)},
		{Label: "Extracted size", Value: pgdb.BinarySize(t.ExtractionSize).String()},
		{Label: "Archive size", Value: pgdb.BinarySize(t.InputSize).String()},
		{Label: "Duration", Value: t.ExtractionDuration.Round(time.Millisecond).String()},
	}
	if t.UnsupportedFiles > 0 {
		value := strconv.FormatInt(t.UnsupportedFiles, 10) + " skipped, such as symlinks"
		if t.LastUnsupportedFile != "" {
			value += ", last " + t.LastUnsupportedFile
		}
		rows = append(rows, fragments.ResultRow{Label: "Unsupported entries", Value: value})
	}
	if t.PatternMismatches > 0 {
		rows = append(rows, fragments.ResultRow{Label: "Pattern mismatches", Value: strconv.FormatInt(t.PatternMismatches, 10)})
	}
	if t.ExtractionErrors > 0 {
		value := strconv.FormatInt(t.ExtractionErrors, 10)
		if t.LastExtractionError != nil {
			value += ": " + t.LastExtractionError.Error()
		}
		rows = append(rows, fragments.ResultRow{Label: "Errors", Value: value})
	}
	return rows
}

func buildPage(app *core.App, r *http.Request, parentID int64, actor usersLib.Actor, title string, main templ.Component) (fragments.Page, error) {
	var crumbs []fragments.Crumb
	if crumbsFn, err := folderCrumbsFromBus(app); err == nil {
		list, err := crumbsFn(r.Context(), actor, parentID)
		if err != nil {
			return fragments.Page{}, err
		}
		for _, c := range list {
			crumbs = append(crumbs, fragments.Crumb{Label: c.Label, Href: c.Href})
		}
	}
	crumbs = append(crumbs, fragments.Crumb{Label: title})
	var sidebar templ.Component
	if sbFn := folderSidebarFromBus(app); sbFn != nil {
		sidebar = sbFn(r.Context(), actor, parentID, r.URL.Path)
	}
	return fragments.Page{
		Title:   title,
		Crumbs:  crumbs,
		Sidebar: sidebar,
		Main:    main,
		Modal:   true,
	}, nil
}

func failPage(app *core.App, w http.ResponseWriter, r *http.Request, actor usersLib.Actor, err error) {
	status := statusFor(err)
	if status == http.StatusInternalServerError {
		log.Printf("filesystem_sync_archive: %s %s: %v", r.Method, r.URL.Path, err)
	}
	rootHref, _ := httplib.Path(app, "filesystem", "root")
	var sidebar templ.Component
	if sbFn := folderSidebarFromBus(app); sbFn != nil {
		sidebar = sbFn(r.Context(), actor, 0, r.URL.Path)
	}
	page := fragments.Page{
		Title:   "Sync archive",
		Crumbs:  []fragments.Crumb{{Label: "Filesystem", Href: rootHref}},
		Sidebar: sidebar,
		Main:    fragments.ErrorPage("Could not complete that", messageFor(err)),
	}
	renderPage(app, w, r, status, page)
}

func parentIDFromPath(r *http.Request) (int64, error) {
	raw := strings.TrimSpace(r.PathValue("parent_id"))
	if raw == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errNotFound
	}
	return id, nil
}

func parentIDFromRequest(r *http.Request) (int64, error) {
	if r.PathValue("parent_id") != "" {
		return parentIDFromPath(r)
	}
	raw := strings.TrimSpace(r.FormValue("parent_id"))
	if raw == "" || raw == "0" {
		return 0, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errNotFound
	}
	return id, nil
}

func folderURL(app *core.App, parentID int64) (string, error) {
	if parentID <= 0 {
		return httplib.Path(app, "filesystem", "root")
	}
	return httplib.Path(app, "filesystem", "node", strconv.FormatInt(parentID, 10))
}

func submitRoute(app *core.App, parentID int64) (string, error) {
	if parentID <= 0 {
		return httplib.Path(app, routeOwner, nameSubmit)
	}
	return httplib.Path(app, routeOwner, nameSubmitIn, strconv.FormatInt(parentID, 10))
}
