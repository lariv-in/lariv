package lib

import (
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/tasks/lib/fragments"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var logColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "when", Label: "When"},
	{Key: "description", Label: "Description"},
}

// renderLogTablePage filters q as a case-insensitive substring of Description in
// memory; the Lucene schema is supplied only for search editor assistance.
func renderLogTablePage(app *core.App, w http.ResponseWriter, r *http.Request, actor usersLib.Actor, logs []logRow, action, active string, crumbs []fragments.Crumb, menu fragments.SidebarSection) {
	vals := requestValues(r)
	q := strings.ToLower(strings.TrimSpace(vals.Get("q")))
	cols, enabled, encoded := webcomponents.ParseColumns(vals.Get("columns"), logColumnSpecs)
	tz := usersLib.Location(app, r.Context()).String()
	canEdit := actorAllowed(app, allowMutate, actor)
	rows := make([]fragments.LogRow, 0, len(logs))
	for _, row := range logs {
		if q != "" && !strings.Contains(strings.ToLower(row.Description), q) {
			continue
		}
		var editHref, deleteHref string
		if canEdit {
			editHref = routePath(app, nameLogEdit, itoa64(row.ID))
			deleteHref = routePath(app, nameLogDelete, itoa64(row.ID))
		}
		rows = append(rows, fragments.LogRow{
			When:        formatInZone(row.At, tz),
			Description: row.Description,
			Href:        routePath(app, nameLogDetail, itoa64(row.ID)),
			EditHref:    editHref,
			DeleteHref:  deleteHref,
		})
	}
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	rows, page, pages := slicePage(rows, webcomponents.ParsePage(vals.Get("page")), pageSize)
	view := fragments.LogTableView{
		Action: action, Query: vals.Get("q"), Schema: luceneSchema(app, modelTaskLog),
		ColumnsEncoded: encoded, Columns: cols, Enabled: enabled, Rows: rows,
		WhenHref: sortHref(action, vals, "when"), DescriptionHref: sortHref(action, vals, "description"),
		ShowAdd: canEdit,
		Add:     fragments.LogFormView{Title: "Add activity", Action: action, Submit: "Add", Description: "", When: time.Now().In(usersLib.Location(app, r.Context())).Format("2006-01-02T15:04")},
		Page:    page, Pages: pages, PageSize: pageSize,
		PrevHref: pageHref(action, vals, page-1, pages, pageSize),
		NextHref: pageHref(action, vals, page+1, pages, pageSize),
	}
	renderPage(app, w, r, http.StatusOK, shell(app, "Activity", crumbs, active, menu, fragments.LogTable(view), false))
}

func logListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	pool, err := poolFrom(app)
	if err != nil {
		serverError(w, err)
		return
	}
	id, err := pathID(r, "id")
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	task, err := loadTaskVisible(r.Context(), pool, actor, id)
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	logs, err := listLogs(r.Context(), pool, task.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	action := routePath(app, nameTaskLogs, itoa64(task.ID))
	renderLogTablePage(app, w, r, actor, logs, action, "logs", taskCrumbs(app, task.Title, routePath(app, nameTaskDetail, itoa64(task.ID))), taskMenu(app, task.ID, "logs"))
}

func periodicInstanceLogListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	pool, err := poolFrom(app)
	if err != nil {
		serverError(w, err)
		return
	}
	id, err := pathID(r, "id")
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	inst, err := loadPeriodicInstanceVisible(r.Context(), pool, actor, id)
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	logs, err := listInstanceLogs(r.Context(), pool, inst.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	action := routePath(app, namePeriodicInstanceLogs, itoa64(inst.ID))
	renderLogTablePage(app, w, r, actor, logs, action, "periodic", periodicInstanceCrumbs(app, inst, "Activity"), periodicInstanceMenu(app, inst.ID, "logs"))
}

func logAddSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	pool, err := poolFrom(app)
	if err != nil {
		serverError(w, err)
		return
	}
	id, err := pathID(r, "id")
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	task, err := loadTaskVisible(r.Context(), pool, actor, id)
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	vals := requestValues(r)
	when, err := parseDue(vals.Get("datetime"), usersLib.Location(app, r.Context()))
	if err != nil {
		http.Error(w, err.Error(), statusFor(err))
		return
	}
	if err := insertLog(r.Context(), pool, task.ID, vals.Get("description"), when); err != nil {
		http.Error(w, err.Error(), statusFor(err))
		return
	}
	seeOther(w, r, routePath(app, nameTaskLogs, itoa64(task.ID)))
}

func periodicInstanceLogAddSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	pool, err := poolFrom(app)
	if err != nil {
		serverError(w, err)
		return
	}
	id, err := pathID(r, "id")
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	inst, err := loadPeriodicInstanceVisible(r.Context(), pool, actor, id)
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	vals := requestValues(r)
	when, err := parseDue(vals.Get("datetime"), usersLib.Location(app, r.Context()))
	if err != nil {
		http.Error(w, err.Error(), statusFor(err))
		return
	}
	if err := insertInstanceLog(r.Context(), pool, inst.ID, vals.Get("description"), when); err != nil {
		http.Error(w, err.Error(), statusFor(err))
		return
	}
	seeOther(w, r, routePath(app, namePeriodicInstanceLogs, itoa64(inst.ID)))
}

type logParent struct {
	Title      string
	DetailHref string
	LogsHref   string
	Active     string
	Crumbs     []fragments.Crumb
	Menu       fragments.SidebarSection
}

func logDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	_, parent, row, ok := loadVisibleLog(app, w, r, actor)
	if !ok {
		return
	}
	canEdit := actorAllowed(app, allowMutate, actor)
	view := fragments.LogDetailView{
		When: formatInZone(row.At, usersLib.Location(app, r.Context()).String()), Description: row.Description, Task: parent.Title,
		TaskHref: parent.DetailHref, CanEdit: canEdit,
		EditHref: routePath(app, nameLogEdit, itoa64(row.ID)),
	}
	renderPage(app, w, r, http.StatusOK, shell(app, "Activity", parent.Crumbs, parent.Active, parent.Menu, fragments.LogDetail(view), false))
}

func logEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	_, parent, row, ok := loadVisibleLog(app, w, r, actor)
	if !ok {
		return
	}
	view := fragments.LogFormView{
		Title: "Edit activity", Action: routePath(app, nameLogEdit, itoa64(row.ID)), Submit: "Save",
		Description: row.Description,
		When:        row.At.In(usersLib.Location(app, r.Context())).Format("2006-01-02T15:04"), DeleteHref: routePath(app, nameLogDelete, itoa64(row.ID)),
	}
	renderPage(app, w, r, http.StatusOK, shell(app, "Edit activity", parent.Crumbs, parent.Active, parent.Menu, fragments.LogForm(view), true))
}

func logEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	pool, parent, row, ok := loadVisibleLog(app, w, r, actor)
	if !ok {
		return
	}
	vals := requestValues(r)
	when, err := parseDue(vals.Get("datetime"), usersLib.Location(app, r.Context()))
	view := fragments.LogFormView{Title: "Edit activity", Action: routePath(app, nameLogEdit, itoa64(row.ID)), Submit: "Save", Description: vals.Get("description"), When: vals.Get("datetime")}
	if err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, statusFor(err), shell(app, "Edit activity", parent.Crumbs, parent.Active, parent.Menu, fragments.LogForm(view), true))
		return
	}
	if err := updateLog(r.Context(), pool, row.ID, vals.Get("description"), when); err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, statusFor(err), shell(app, "Edit activity", parent.Crumbs, parent.Active, parent.Menu, fragments.LogForm(view), true))
		return
	}
	seeOther(w, r, routePath(app, nameLogDetail, itoa64(row.ID)))
}

func logDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	_, parent, row, ok := loadVisibleLog(app, w, r, actor)
	if !ok {
		return
	}
	view := fragments.ConfirmView{Title: "Delete activity", Action: routePath(app, nameLogDelete, itoa64(row.ID)), Message: "Delete this activity entry?", Cancel: routePath(app, nameLogDetail, itoa64(row.ID))}
	renderPage(app, w, r, http.StatusOK, shell(app, "Delete activity", parent.Crumbs, parent.Active, parent.Menu, fragments.ConfirmDelete(view), true))
}

func logDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	pool, parent, row, ok := loadVisibleLog(app, w, r, actor)
	if !ok {
		return
	}
	if err := deleteLog(r.Context(), pool, row.ID); err != nil {
		view := fragments.ConfirmView{Title: "Delete activity", Action: routePath(app, nameLogDelete, itoa64(row.ID)), Error: err.Error(), Message: "Delete this activity entry?", Cancel: parent.LogsHref}
		renderPage(app, w, r, statusFor(err), shell(app, "Delete activity", parent.Crumbs, parent.Active, parent.Menu, fragments.ConfirmDelete(view), true))
		return
	}
	seeOther(w, r, parent.LogsHref)
}

func loadVisibleLog(app *core.App, w http.ResponseWriter, r *http.Request, actor usersLib.Actor) (*pgxpool.Pool, logParent, logRow, bool) {
	pool, err := poolFrom(app)
	if err != nil {
		serverError(w, err)
		return nil, logParent{}, logRow{}, false
	}
	id, err := pathID(r, "id")
	if err != nil {
		renderMissing(app, w, r, err)
		return nil, logParent{}, logRow{}, false
	}
	row, err := findLog(r.Context(), pool, id)
	if err != nil {
		renderMissing(app, w, r, err)
		return nil, logParent{}, logRow{}, false
	}
	if row.PeriodicTaskInstanceID > 0 {
		inst, err := loadPeriodicInstanceVisible(r.Context(), pool, actor, row.PeriodicTaskInstanceID)
		if err != nil {
			renderMissing(app, w, r, err)
			return nil, logParent{}, logRow{}, false
		}
		return pool, logParent{
			Title:      inst.Title,
			DetailHref: routePath(app, namePeriodicInstanceDetail, itoa64(inst.ID)),
			LogsHref:   routePath(app, namePeriodicInstanceLogs, itoa64(inst.ID)),
			Active:     "periodic",
			Crumbs:     periodicInstanceCrumbs(app, inst, "Activity"),
			Menu:       periodicInstanceMenu(app, inst.ID, "logs"),
		}, row, true
	}
	task, err := loadTaskVisible(r.Context(), pool, actor, row.TaskID)
	if err != nil {
		renderMissing(app, w, r, err)
		return nil, logParent{}, logRow{}, false
	}
	return pool, logParent{
		Title:      task.Title,
		DetailHref: routePath(app, nameTaskDetail, itoa64(task.ID)),
		LogsHref:   routePath(app, nameTaskLogs, itoa64(task.ID)),
		Active:     "logs",
		Crumbs:     taskCrumbs(app, task.Title, routePath(app, nameTaskLogs, itoa64(task.ID))),
		Menu:       taskMenu(app, task.ID, "logs"),
	}, row, true
}
