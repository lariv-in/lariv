package lib

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/tasks/lib/fragments"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var statusColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "name", Label: "Name"},
	{Key: "color", Label: "Color"},
}

func statusListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	pool, err := poolFrom(app)
	if err != nil {
		serverError(w, err)
		return
	}
	rows, err := listStatuses(r.Context(), pool)
	if err != nil {
		serverError(w, err)
		return
	}
	vals := requestValues(r)
	q := strings.ToLower(strings.TrimSpace(vals.Get("q")))
	cols, enabled, encoded := webcomponents.ParseColumns(vals.Get("columns"), statusColumnSpecs)
	canMutate := actorAllowed(app, allowMutate, actor)
	viewRows := make([]fragments.StatusRow, 0, len(rows))
	for _, row := range rows {
		if q != "" && !strings.Contains(strings.ToLower(row.Name), q) && !strings.Contains(u24ToHex(uint32(row.Color)), q) {
			continue
		}
		var editHref, deleteHref string
		if canMutate {
			editHref = routePath(app, nameStatusEdit, itoa64(row.ID))
			deleteHref = routePath(app, nameStatusDelete, itoa64(row.ID))
		}
		viewRows = append(viewRows, fragments.StatusRow{
			Name:       row.Name,
			Color:      u24ToHex(uint32(row.Color)),
			Href:       routePath(app, nameStatusDetail, itoa64(row.ID)),
			EditHref:   editHref,
			DeleteHref: deleteHref,
		})
	}
	action := routePath(app, nameStatusList)
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	viewRows, page, pages := slicePage(viewRows, webcomponents.ParsePage(vals.Get("page")), pageSize)
	view := fragments.StatusTableView{
		Action: action, Query: vals.Get("q"), Schema: luceneSchema(app, modelTaskStatus),
		ColumnsEncoded: encoded, Columns: cols, Enabled: enabled, Rows: viewRows,
		CreateHref: routePath(app, nameStatusCreate), ShowCreate: actorAllowed(app, allowMutate, actor),
		NameHref: sortHref(action, vals, "name"), ColorHref: sortHref(action, vals, "color"),
		Page: page, Pages: pages, PageSize: pageSize,
		PrevHref: pageHref(action, vals, page-1, pages, pageSize),
		NextHref: pageHref(action, vals, page+1, pages, pageSize),
	}
	renderPage(app, w, r, http.StatusOK, shell(app, "Statuses", append(taskCrumbs(app, "Statuses", ""), []fragments.Crumb{}...), "statuses", fragments.SidebarSection{}, fragments.StatusTable(view), false))
}

func statusCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	view := blankStatusForm(app)
	renderPage(app, w, r, http.StatusOK, shell(app, "New status", taskCrumbs(app, "New status", ""), "statuses", fragments.SidebarSection{}, fragments.StatusForm(view), true))
}

func statusCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFrom(app)
	if err != nil {
		serverError(w, err)
		return
	}
	name, color, view, err := readStatusForm(app, r)
	if err != nil {
		renderPage(app, w, r, statusFor(err), shell(app, "New status", taskCrumbs(app, "New status", ""), "statuses", fragments.SidebarSection{}, fragments.StatusForm(view), true))
		return
	}
	row, err := insertStatus(r.Context(), pool, name, color)
	if err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, statusFor(err), shell(app, "New status", taskCrumbs(app, "New status", ""), "statuses", fragments.SidebarSection{}, fragments.StatusForm(view), true))
		return
	}
	seeOther(w, r, routePath(app, nameStatusDetail, itoa64(row.ID)))
}

func statusDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	row, err := findStatus(r.Context(), pool, id)
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	scope := ""
	args := []any{row.ID}
	if !seesEveryTask(actor) {
		scope = " AND (t.assigned_to_id = $2 OR t.created_by_id = $2)"
		args = append(args, actor.UserID)
	}
	matched, err := scanTasks(r.Context(), pool, `SELECT t.id, t.title, t.description, COALESCE(t.created_by_id, 0), t.assigned_to_id, COALESCE(u.name, ''),
		t.status_id, COALESCE(s.name, ''), COALESCE(s.color, 0), t.priority, t.due_datetime, t.path::text
		FROM tasks.tasks t
		LEFT JOIN users.users u ON u.id = t.assigned_to_id
		LEFT JOIN tasks.task_statuses s ON s.id = t.status_id
		WHERE t.status_id = $1`+scope+` ORDER BY t.path`, args...)
	if err != nil {
		serverError(w, err)
		return
	}
	statusVals := url.Values{}
	for _, key := range []string{"page", "page_size"} {
		if v := r.URL.Query().Get(key); v != "" {
			statusVals.Set(key, v)
		}
	}
	statusSize := webcomponents.ParsePageSize(statusVals.Get("page_size"))
	statusPage := min(webcomponents.ParsePage(statusVals.Get("page")), webcomponents.PageCount(int64(len(matched)), statusSize))
	lo := min((statusPage-1)*statusSize, len(matched))
	hi := min(lo+statusSize, len(matched))
	filtered := listPage{Rows: matched[lo:hi], Total: len(matched)}
	table := taskTableView(app, r, "Tasks", "tasks-status-tasks", statusVals, filtered, statusSize, false, false)
	statusAction := routePath(app, nameStatusDetail, itoa64(row.ID))
	table.PrevHref = pageHref(statusAction, statusVals, table.Page-1, table.Pages, statusSize)
	table.NextHref = pageHref(statusAction, statusVals, table.Page+1, table.Pages, statusSize)
	canEdit := actorAllowed(app, allowMutate, actor)
	view := fragments.StatusDetailView{
		Name: row.Name, Color: u24ToHex(uint32(row.Color)), CanEdit: canEdit,
		EditHref: routePath(app, nameStatusEdit, itoa64(row.ID)),
		Tasks:    table,
	}
	renderPage(app, w, r, http.StatusOK, shell(app, row.Name, taskCrumbs(app, row.Name, ""), "statuses", statusMenu(app, row.ID), fragments.StatusDetail(view), false))
}

func statusEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	row, err := findStatus(r.Context(), pool, id)
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	view := blankStatusForm(app)
	view.Title = "Edit status"
	view.Action = routePath(app, nameStatusEdit, itoa64(row.ID))
	view.Submit = "Save"
	view.Name = row.Name
	view.Color = u24ToHex(uint32(row.Color))
	view.DeleteHref = routePath(app, nameStatusDelete, itoa64(row.ID))
	view.Cancel = routePath(app, nameStatusDetail, itoa64(row.ID))
	renderPage(app, w, r, http.StatusOK, shell(app, "Edit status", taskCrumbs(app, row.Name, ""), "statuses", statusMenu(app, row.ID), fragments.StatusForm(view), true))
}

func statusEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	name, color, view, err := readStatusForm(app, r)
	view.Title = "Edit status"
	view.Action = routePath(app, nameStatusEdit, itoa64(id))
	if err != nil {
		renderPage(app, w, r, statusFor(err), shell(app, "Edit status", taskCrumbs(app, "Edit status", ""), "statuses", statusMenu(app, id), fragments.StatusForm(view), true))
		return
	}
	row, err := updateStatus(r.Context(), pool, id, name, color)
	if err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, statusFor(err), shell(app, "Edit status", taskCrumbs(app, "Edit status", ""), "statuses", statusMenu(app, id), fragments.StatusForm(view), true))
		return
	}
	seeOther(w, r, routePath(app, nameStatusDetail, itoa64(row.ID)))
}

func statusDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	row, err := findStatus(r.Context(), pool, id)
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	view := fragments.ConfirmView{Title: "Delete status", Action: routePath(app, nameStatusDelete, itoa64(id)), Message: "Delete " + row.Name + "? Tasks using it must be reassigned first.", Cancel: routePath(app, nameStatusDetail, itoa64(id))}
	renderPage(app, w, r, http.StatusOK, shell(app, "Delete status", taskCrumbs(app, row.Name, ""), "statuses", statusMenu(app, id), fragments.ConfirmDelete(view), true))
}

func statusDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	if err := deleteStatus(r.Context(), pool, id); err != nil {
		view := fragments.ConfirmView{Title: "Delete status", Action: routePath(app, nameStatusDelete, itoa64(id)), Cancel: routePath(app, nameStatusDetail, itoa64(id)), Error: err.Error(), Message: "Delete this status?"}
		renderPage(app, w, r, statusFor(err), shell(app, "Delete status", taskCrumbs(app, "Delete status", ""), "statuses", statusMenu(app, id), fragments.ConfirmDelete(view), true))
		return
	}
	seeOther(w, r, routePath(app, nameStatusList))
}

func blankStatusForm(app *core.App) fragments.StatusFormView {
	hex := u24ToHex(defaultStatusColor)
	return fragments.StatusFormView{
		Title: "New status", Action: routePath(app, nameStatusCreate), Submit: "Create",
		Cancel: routePath(app, nameStatusList), Color: hex,
	}
}

func readStatusForm(app *core.App, r *http.Request) (string, int32, fragments.StatusFormView, error) {
	vals := requestValues(r)
	view := blankStatusForm(app)
	view.Name = vals.Get("name")
	view.Color = vals.Get("color")
	name := strings.TrimSpace(view.Name)
	if name == "" {
		view.Error = "name is required"
		return "", 0, view, ValidationError{Message: view.Error}
	}
	color, ok := hexToU24(view.Color)
	if !ok {
		view.Error = "color must be a valid hex color"
		return "", 0, view, ValidationError{Message: view.Error}
	}
	return name, int32(color), view, nil
}

func statusMenu(app *core.App, id int64) fragments.SidebarSection {
	return fragments.SidebarSection{Title: "Status", Items: []fragments.SidebarItem{
		{Title: "Detail", Href: routePath(app, nameStatusDetail, itoa64(id)), Active: true},
	}}
}
