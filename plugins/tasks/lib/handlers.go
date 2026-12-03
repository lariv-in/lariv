package lib

import (
	"context"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	"github.com/lariv-in/lariv/plugins/tasks/lib/fragments"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var taskColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "title", Label: "Title"},
	{Key: "status", Label: "Status"},
	{Key: "assignee", Label: "Assignee"},
	{Key: "priority", Label: "Priority"},
	{Key: "due", Label: "Due"},
}

func taskListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderTaskTable(app, w, r, "Tasks", "tasks-list", false, "")
}

func taskSelectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderTaskTable(app, w, r, "Select task", "tasks-picker", true, "")
}

func renderTaskTable(app *core.App, w http.ResponseWriter, r *http.Request, title, storage string, picker bool, parentPath string) {
	actor, _ := actorFromBus(app, r.Context())
	pool, err := poolFrom(app)
	if err != nil {
		serverError(w, err)
		return
	}
	vals := requestValues(r)
	page := webcomponents.ParsePage(vals.Get("page"))
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	assignee := int64(0)
	if seesEveryTask(actor) {
		assignee, _ = strconv.ParseInt(vals.Get("assigned_to"), 10, 64)
	}
	exclude, excludeID := "", ""
	if id, err := strconv.ParseInt(vals.Get("exclude"), 10, 64); err == nil && id > 0 {
		excludeID = itoa64(id)
		if row, err := findTask(r.Context(), pool, id); err == nil {
			exclude = row.Path
		}
	}
	ancestors := parentPath == "" && vals.Get("sort") == ""
	result, err := listTasks(r.Context(), pool, pool, actor, assignee, vals.Get("q"), parentPath, exclude, vals.Get("sort"), ancestors, pageSize, (page-1)*pageSize, luceneSearch(app, modelTask))
	view := taskTableView(app, r, title, storage, vals, result, pageSize, seesEveryTask(actor) && parentPath == "", actorAllowed(app, allowMutate, actor) && !picker)
	if parentPath != "" {
		view.ShowAssigneeFilter = false
		view.ShowCreate = actorAllowed(app, allowMutate, actor)
		view.CreateHref = routePath(app, nameTaskCreate) + "?parent=" + strconv.FormatInt(selfIDFromPath(parentPath), 10)
		view.StorageKey = "tasks-children"
	}
	if picker {
		forID := webcomponents.SanitizeForID(vals.Get("for"))
		action := routePath(app, nameTaskSelect)
		view.Picker = true
		view.ForID = forID
		view.Multi = vals.Get("multi") == "1"
		view.ExcludeID = excludeID
		view.Action = action
		view.PrevHref = pageHref(action, vals, view.Page-1, view.Pages, pageSize)
		view.NextHref = pageHref(action, vals, view.Page+1, view.Pages, pageSize)
		view.TitleHref = sortHref(action, vals, "title")
		view.StatusHref = sortHref(action, vals, "status")
		view.AssigneeHref = sortHref(action, vals, "assignee")
		view.PriorityHref = sortHref(action, vals, "priority")
		view.DueHref = sortHref(action, vals, "due")
		// Creating a task from the picker hands the new task back to the widget through for.
		view.ShowCreate = actorAllowed(app, allowMutate, actor)
		view.CreateHref = webcomponents.AppendQuery(routePath(app, nameTaskCreate), "for", forID)
	}
	active := "tasks"
	if err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, statusFor(err), shell(app, title, taskCrumbs(app, title, ""), active, fragments.SidebarSection{}, fragments.TaskTable(view), false))
		return
	}
	renderPage(app, w, r, http.StatusOK, shell(app, title, taskCrumbs(app, title, ""), active, fragments.SidebarSection{}, fragments.TaskTable(view), picker))
}

func taskTableView(app *core.App, r *http.Request, title, storage string, vals url.Values, result listPage, pageSize int, showAssignee, showCreate bool) fragments.TaskTableView {
	cols, enabled, encoded := webcomponents.ParseColumns(vals.Get("columns"), taskColumnSpecs)
	pages := webcomponents.PageCount(int64(result.Total), pageSize)
	page := webcomponents.ParsePage(vals.Get("page"))
	if page > pages {
		page = pages
	}
	action := routePath(app, nameTaskList)
	rows := make([]fragments.TaskTableRow, 0, len(result.Rows))
	for _, row := range result.Rows {
		rows = append(rows, fragments.TaskTableRow{
			IDText: itoa64(row.ID), Title: row.Title, Status: row.Status, StatusColor: u24ToHex(uint32(row.Color)), Assignee: row.Assignee,
			Priority: strconv.FormatInt(int64(row.Priority), 10), Due: formatInZone(row.Due, usersLib.Location(app, r.Context()).String()),
			Href: routePath(app, nameTaskDetail, itoa64(row.ID)), Depth: pathDepth(row.Path),
		})
	}
	assigneeID := vals.Get("assigned_to")
	display := ""
	if id, err := strconv.ParseInt(assigneeID, 10, 64); err == nil && id > 0 {
		if pool, err := poolFrom(app); err == nil {
			display, _, _ = userExists(r.Context(), pool, id)
		}
	}
	return fragments.TaskTableView{
		Title: title, Action: action, Query: vals.Get("q"), Schema: luceneSchema(app, modelTask),
		StorageKey: storage, ColumnsEncoded: encoded, Columns: cols, Enabled: enabled, Rows: rows,
		Page: page, Pages: pages, PageSize: pageSize,
		PrevHref: pageHref(action, vals, page-1, pages, pageSize), NextHref: pageHref(action, vals, page+1, pages, pageSize),
		TitleHref: sortHref(action, vals, "title"), StatusHref: sortHref(action, vals, "status"),
		AssigneeHref: sortHref(action, vals, "assignee"), PriorityHref: sortHref(action, vals, "priority"),
		DueHref: sortHref(action, vals, "due"), CreateHref: routePath(app, nameTaskCreate),
		ShowCreate: showCreate, ShowAssigneeFilter: showAssignee,
		AssigneeID: assigneeID, AssigneeDisplay: display, AssigneePickerHref: userSelectPath(app),
		Empty: "No tasks yet.",
	}
}

func taskDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	row, err := loadTaskVisible(r.Context(), pool, actor, id)
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	canEdit := actorAllowed(app, allowMutate, actor) && mayEditTask(actor, row.AssignedToID)
	detailVals := url.Values{}
	for _, key := range []string{"page", "page_size"} {
		if v := r.URL.Query().Get(key); v != "" {
			detailVals.Set(key, v)
		}
	}
	childSize := webcomponents.ParsePageSize(detailVals.Get("page_size"))
	childPage := webcomponents.ParsePage(detailVals.Get("page"))
	children, err := listTasks(r.Context(), pool, pool, actor, 0, "", row.Path, "", "", false, childSize, (childPage-1)*childSize, nil)
	if err != nil {
		serverError(w, err)
		return
	}
	table := taskTableView(app, r, "Subtasks", "tasks-children", detailVals, children, childSize, false, canEdit)
	table.CreateHref = routePath(app, nameTaskCreate) + "?parent=" + itoa64(row.ID)
	table.Action = routePath(app, nameTaskDetail, itoa64(row.ID))
	table.PrevHref = pageHref(table.Action, detailVals, table.Page-1, table.Pages, childSize)
	table.NextHref = pageHref(table.Action, detailVals, table.Page+1, table.Pages, childSize)
	parentTitle, parentHref := "(none)", ""
	if row.parentID() > 0 {
		if parent, err := findTask(r.Context(), pool, row.parentID()); err == nil {
			parentTitle = parent.Title
			parentHref = routePath(app, nameTaskDetail, itoa64(parent.ID))
		}
	}
	detail := fragments.TaskDetailView{
		Title: row.Title, Status: row.Status, StatusColor: u24ToHex(uint32(row.Color)), Description: row.Description,
		Assignee: row.Assignee, AssigneeHref: userPath(app, row.AssignedToID),
		Parent: parentTitle, ParentHref: parentHref,
		Priority: strconv.FormatInt(int64(row.Priority), 10), Due: formatInZone(row.Due, usersLib.Location(app, r.Context()).String()),
		CanEdit: canEdit, EditHref: routePath(app, nameTaskEdit, itoa64(row.ID)),
		PriorityUp:    routePath(app, nameTaskPriority, itoa64(row.ID), "up"),
		PriorityDown:  routePath(app, nameTaskPriority, itoa64(row.ID), "down"),
		StatusActions: statusActions(app, r.Context(), pool, row.StatusID, row.ID, nameTaskStatus), Children: table,
	}
	renderPage(app, w, r, http.StatusOK, shell(app, row.Title, taskCrumbs(app, row.Title, routePath(app, nameTaskDetail, itoa64(row.ID))), "detail", taskMenu(app, row.ID, "detail"), fragments.TaskDetail(detail), false))
}

func statusActions(app *core.App, ctx context.Context, q querier, currentStatusID, id int64, routeName string) []fragments.PostAction {
	statuses, err := listStatuses(ctx, q)
	if err != nil {
		return nil
	}
	actions := make([]fragments.PostAction, 0, len(statuses))
	for _, s := range statuses {
		if s.ID == currentStatusID {
			continue
		}
		actions = append(actions, fragments.PostAction{
			Label:   s.Name,
			Variant: "outline",
			Color:   u24ToHex(uint32(s.Color)),
			Action:  routePath(app, routeName, itoa64(id), itoa64(s.ID)),
		})
	}
	return actions
}

func resolveStatusParam(ctx context.Context, q querier, raw string) (statusRow, error) {
	if statusID, err := strconv.ParseInt(raw, 10, 64); err == nil && statusID > 0 {
		return findStatus(ctx, q, statusID)
	}
	if name, ok := statusNameFromSlug(raw); ok {
		return findStatusByName(ctx, q, name)
	}
	return statusRow{}, NotFoundError{Message: "unknown status"}
}

func taskCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	parentID, _ := strconv.ParseInt(r.URL.Query().Get("parent"), 10, 64)
	view := blankTaskForm(app, r, parentID)
	renderPage(app, w, r, http.StatusOK, shell(app, "New task", taskCrumbs(app, "New task", ""), "tasks", fragments.SidebarSection{}, fragments.TaskForm(view), true))
}

func taskCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFrom(app)
	if err != nil {
		serverError(w, err)
		return
	}
	fields, view, err := readTaskForm(app, r, 0)
	if err != nil {
		renderPage(app, w, r, statusFor(err), shell(app, "New task", taskCrumbs(app, "New task", ""), "tasks", fragments.SidebarSection{}, fragments.TaskForm(view), true))
		return
	}
	row, err := createTask(r.Context(), pool, fields)
	if err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, statusFor(err), shell(app, "New task", taskCrumbs(app, "New task", ""), "tasks", fragments.SidebarSection{}, fragments.TaskForm(view), true))
		return
	}
	notifyTask(r.Context(), app, pool, row)
	if webcomponents.RespondFkeyCreatedRequest(w, r, itoa64(row.ID), row.Title, nil) {
		return
	}
	seeOther(w, r, routePath(app, nameTaskDetail, itoa64(row.ID)))
}

func taskEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	pool, row, ok := loadMutableTask(app, w, r, actor)
	if !ok {
		return
	}
	if !mayEditTask(actor, row.AssignedToID) {
		http.Error(w, "assignees change status from the task page", http.StatusUnauthorized)
		return
	}
	view := taskFormFrom(app, r, row)
	view.Title = "Edit task"
	view.Action = routePath(app, nameTaskEdit, itoa64(row.ID))
	view.Submit = "Save"
	view.DeleteHref = routePath(app, nameTaskDelete, itoa64(row.ID))
	_ = pool
	renderPage(app, w, r, http.StatusOK, shell(app, "Edit task", taskCrumbs(app, row.Title, routePath(app, nameTaskDetail, itoa64(row.ID))), "detail", taskMenu(app, row.ID, "detail"), fragments.TaskForm(view), true))
}

func taskEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	pool, existing, ok := loadMutableTask(app, w, r, actor)
	if !ok {
		return
	}
	if !mayEditTask(actor, existing.AssignedToID) {
		http.Error(w, "assignees change status from the task page", http.StatusUnauthorized)
		return
	}
	fields, view, err := readTaskForm(app, r, existing.ID)
	view.Title = "Edit task"
	view.Action = routePath(app, nameTaskEdit, itoa64(existing.ID))
	view.DeleteHref = routePath(app, nameTaskDelete, itoa64(existing.ID))
	if err != nil {
		renderPage(app, w, r, statusFor(err), shell(app, "Edit task", taskCrumbs(app, existing.Title, ""), "detail", taskMenu(app, existing.ID, "detail"), fragments.TaskForm(view), true))
		return
	}
	saved, err := updateTask(r.Context(), pool, actor, existing.ID, fields)
	if err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, statusFor(err), shell(app, "Edit task", taskCrumbs(app, existing.Title, ""), "detail", taskMenu(app, existing.ID, "detail"), fragments.TaskForm(view), true))
		return
	}
	if saved.AssignedToID != existing.AssignedToID {
		notifyTask(r.Context(), app, pool, saved)
	}
	seeOther(w, r, routePath(app, nameTaskDetail, itoa64(saved.ID)))
}

func taskDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	_, row, ok := loadMutableTask(app, w, r, actor)
	if !ok {
		return
	}
	view := fragments.ConfirmView{Title: "Delete task", Action: routePath(app, nameTaskDelete, itoa64(row.ID)), Message: "Delete " + row.Title + "?", Cancel: routePath(app, nameTaskDetail, itoa64(row.ID))}
	renderPage(app, w, r, http.StatusOK, shell(app, "Delete task", taskCrumbs(app, row.Title, ""), "detail", taskMenu(app, row.ID, "detail"), fragments.ConfirmDelete(view), true))
}

func taskDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	pool, row, ok := loadMutableTask(app, w, r, actor)
	if !ok {
		return
	}
	if err := deleteTask(r.Context(), pool, actor, row.ID); err != nil {
		view := fragments.ConfirmView{Title: "Delete task", Action: routePath(app, nameTaskDelete, itoa64(row.ID)), Message: "Delete " + row.Title + "?", Cancel: routePath(app, nameTaskDetail, itoa64(row.ID)), Error: err.Error()}
		renderPage(app, w, r, statusFor(err), shell(app, "Delete task", taskCrumbs(app, row.Title, ""), "detail", taskMenu(app, row.ID, "detail"), fragments.ConfirmDelete(view), true))
		return
	}
	seeOther(w, r, routePath(app, nameTaskList))
}

func taskStatusSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	row, err := loadTaskVisible(r.Context(), pool, actor, id)
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	if !maySetStatus(actor, row.AssignedToID) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	status, err := resolveStatusParam(r.Context(), pool, r.PathValue("slug"))
	if err != nil {
		if statusFor(err) == http.StatusNotFound {
			http.Error(w, "unknown status", http.StatusNotFound)
		} else {
			serverError(w, err)
		}
		return
	}
	fields := writeFrom(row)
	fields.StatusID = status.ID
	if _, err := updateTask(r.Context(), pool, actor, row.ID, fields); err != nil {
		serverError(w, err)
		return
	}
	seeOther(w, r, routePath(app, nameTaskDetail, itoa64(row.ID)))
}

func taskPrioritySubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	pool, row, ok := loadMutableTask(app, w, r, actor)
	if !ok {
		return
	}
	next, ok := steppedPriority(row.Priority, r.PathValue("direction"))
	if !ok {
		http.Error(w, "unknown direction", http.StatusNotFound)
		return
	}
	fields := writeFrom(row)
	fields.Priority = next
	if _, err := updateTask(r.Context(), pool, actor, row.ID, fields); err != nil {
		serverError(w, err)
		return
	}
	target := routePath(app, nameTaskList)
	if requestValues(r).Get("view") == "children" {
		target = routePath(app, nameTaskDetail, itoa64(row.ID))
	}
	seeOther(w, r, target)
}

func loadMutableTask(app *core.App, w http.ResponseWriter, r *http.Request, actor usersLib.Actor) (*pgxpool.Pool, taskRow, bool) {
	pool, err := poolFrom(app)
	if err != nil {
		serverError(w, err)
		return nil, taskRow{}, false
	}
	id, err := pathID(r, "id")
	if err != nil {
		renderMissing(app, w, r, err)
		return nil, taskRow{}, false
	}
	row, err := loadTaskVisible(r.Context(), pool, actor, id)
	if err != nil {
		renderMissing(app, w, r, err)
		return nil, taskRow{}, false
	}
	return pool, row, true
}

func writeFrom(row taskRow) taskWrite {
	return taskWrite{
		Title: row.Title, Description: row.Description, AssignedToID: row.AssignedToID,
		StatusID: row.StatusID, ParentID: row.parentID(), Priority: row.Priority, Due: row.Due,
	}
}

func blankTaskForm(app *core.App, r *http.Request, parentID int64) fragments.TaskFormView {
	var defaultStatusID int64
	if pool, err := poolFrom(app); err == nil {
		if todo, err := findStatusByName(r.Context(), pool, statusTodo); err == nil {
			defaultStatusID = todo.ID
		}
	}
	view := fragments.TaskFormView{
		Title: "New task", Action: webcomponents.WithFor(routePath(app, nameTaskCreate), r), Submit: "Create",
		Cancel: routePath(app, nameTaskList), AssigneeHref: userSelectPath(app), ParentHref: webcomponents.AppendQuery(routePath(app, nameTaskSelect), "for", "parent"),
		StatusID: itoa64(defaultStatusID), Statuses: statusSelect(app, r, defaultStatusID),
		Priority: "0", Due: time.Now().In(usersLib.Location(app, r.Context())).Format("2006-01-02T15:04"),
	}
	if parentID > 0 {
		view.ParentID = itoa64(parentID)
		if pool, err := poolFrom(app); err == nil {
			if parent, err := findTask(r.Context(), pool, parentID); err == nil {
				view.ParentDisplay = parent.Title
			}
		}
	}
	return view
}

func taskFormFrom(app *core.App, r *http.Request, row taskRow) fragments.TaskFormView {
	view := blankTaskForm(app, r, row.parentID())
	view.TitleValue = row.Title
	view.Description = row.Description
	view.AssigneeID = itoa64(row.AssignedToID)
	view.AssigneeDisplay = row.Assignee
	view.StatusID = itoa64(row.StatusID)
	view.Statuses = statusSelect(app, r, row.StatusID)
	view.Priority = strconv.FormatInt(int64(row.Priority), 10)
	view.Due = row.Due.In(usersLib.Location(app, r.Context())).Format("2006-01-02T15:04")
	view.Cancel = routePath(app, nameTaskDetail, itoa64(row.ID))
	if row.parentID() > 0 {
		view.ParentDisplay = ""
		if pool, err := poolFrom(app); err == nil {
			if parent, err := findTask(r.Context(), pool, row.parentID()); err == nil {
				view.ParentDisplay = parent.Title
			}
		}
	}
	return view
}

func readTaskForm(app *core.App, r *http.Request, id int64) (taskWrite, fragments.TaskFormView, error) {
	vals := requestValues(r)
	statusID, _ := strconv.ParseInt(strings.TrimSpace(vals.Get("status_id")), 10, 64)
	view := fragments.TaskFormView{
		Title: "New task", Action: webcomponents.WithFor(routePath(app, nameTaskCreate), r), Submit: "Create", Cancel: routePath(app, nameTaskList),
		TitleValue: vals.Get("title"), Description: vals.Get("description"),
		AssigneeID: vals.Get("assigned_to_id"), ParentID: vals.Get("parent_id"),
		StatusID: vals.Get("status_id"), Statuses: statusSelect(app, r, statusID),
		Priority: vals.Get("priority"), Due: vals.Get("due_datetime"),
		AssigneeHref: userSelectPath(app), ParentHref: webcomponents.AppendQuery(routePath(app, nameTaskSelect), "for", "parent"),
	}
	if id > 0 {
		view.Cancel = routePath(app, nameTaskDetail, itoa64(id))
	}
	if pool, err := poolFrom(app); err == nil {
		if aid, err := strconv.ParseInt(view.AssigneeID, 10, 64); err == nil && aid > 0 {
			view.AssigneeDisplay, _, _ = userExists(r.Context(), pool, aid)
		}
		if pid, err := strconv.ParseInt(view.ParentID, 10, 64); err == nil && pid > 0 {
			if parent, err := findTask(r.Context(), pool, pid); err == nil {
				view.ParentDisplay = parent.Title
			}
		}
	}
	title := strings.TrimSpace(vals.Get("title"))
	if title == "" {
		view.Error = "title is required"
		return taskWrite{}, view, ValidationError{Message: view.Error}
	}
	assignee, err := strconv.ParseInt(strings.TrimSpace(vals.Get("assigned_to_id")), 10, 64)
	if err != nil || assignee <= 0 {
		view.Error = "assignee is required"
		return taskWrite{}, view, ValidationError{Message: view.Error}
	}
	if statusID <= 0 {
		view.Error = "status is required"
		return taskWrite{}, view, ValidationError{Message: view.Error}
	}
	parent, _ := strconv.ParseInt(strings.TrimSpace(vals.Get("parent_id")), 10, 64)
	priority, err := parsePriority(vals.Get("priority"))
	if err != nil {
		view.Error = err.Error()
		return taskWrite{}, view, err
	}
	due, err := parseDue(vals.Get("due_datetime"), usersLib.Location(app, r.Context()))
	if err != nil {
		view.Error = err.Error()
		return taskWrite{}, view, err
	}
	return taskWrite{Title: title, Description: vals.Get("description"), AssignedToID: assignee, StatusID: statusID, ParentID: parent, Priority: priority, Due: due}, view, nil
}

func shell(app *core.App, title string, crumbs []fragments.Crumb, active string, record fragments.SidebarSection, main templ.Component, modal bool) fragments.Page {
	return fragments.Page{Title: title, Crumbs: crumbs, Sidebar: sidebar(app, active, record), Main: main, Modal: modal}
}

func sidebar(app *core.App, active string, record fragments.SidebarSection) templ.Component {
	module := fragments.SidebarSection{Title: "Tasks", Items: []fragments.SidebarItem{
		{Title: "Tasks", Href: routePath(app, nameTaskList), Active: active == "tasks" || active == "detail"},
		{Title: "Periodic", Href: routePath(app, namePeriodicList), Active: active == "periodic"},
		{Title: "Statuses", Href: routePath(app, nameStatusList), Active: active == "statuses"},
	}}
	sections := []fragments.SidebarSection{}
	if len(record.Items) > 0 {
		sections = append(sections, record)
	}
	sections = append(sections, module)
	return fragments.Sidebar(fragments.SidebarView{Sections: sections})
}

func taskMenu(app *core.App, id int64, active string) fragments.SidebarSection {
	return fragments.SidebarSection{Title: "Task", Items: []fragments.SidebarItem{
		{Title: "Detail", Href: routePath(app, nameTaskDetail, itoa64(id)), Active: active == "detail"},
		{Title: "Logs", Href: routePath(app, nameTaskLogs, itoa64(id)), Active: active == "logs"},
	}}
}

func taskCrumbs(app *core.App, label, href string) []fragments.Crumb {
	crumbs := []fragments.Crumb{{Label: "Tasks", Href: routePath(app, nameTaskList)}}
	if label != "" && label != "Tasks" {
		crumbs = append(crumbs, fragments.Crumb{Label: label, Href: href})
	}
	return crumbs
}

func renderMissing(app *core.App, w http.ResponseWriter, r *http.Request, err error) {
	renderPage(app, w, r, statusFor(err), shell(app, "Not found", taskCrumbs(app, "Not found", ""), "tasks", fragments.SidebarSection{}, fragments.ErrorPage("Not found", err.Error()), false))
}

func luceneSearch(app *core.App, modelKey string) func(context.Context, *pgxpool.Pool, string) (string, []any, error) {
	return func(ctx context.Context, pool *pgxpool.Pool, q string) (string, []any, error) {
		model, err := modelFromBus(app, modelKey)
		if err != nil {
			return "", nil, err
		}
		pred, err := model.EvaluateLuceneQuery(ctx, pool, q)
		if err != nil {
			return "", nil, err
		}
		idField, ok := model.Field("id")
		if !ok {
			return "", nil, fmt.Errorf("%s model missing id", modelKey)
		}
		return model.Select(idField).Where(pred).SQL()
	}
}

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, NotFoundError{Message: "not found"}
	}
	return id, nil
}

func parsePriority(raw string) (int32, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return 0, ValidationError{Message: "priority is invalid"}
	}
	return int32(n), nil
}

func parseDue(raw string, loc *time.Location) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, ValidationError{Message: "due date is required"}
	}
	if loc == nil {
		loc = time.UTC
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04"} {
		if t, err := time.ParseInLocation(layout, raw, loc); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, ValidationError{Message: "due date is invalid"}
}

func slicePage[T any](rows []T, page, pageSize int) ([]T, int, int) {
	pages := webcomponents.PageCount(int64(len(rows)), pageSize)
	if page > pages {
		page = pages
	}
	if page < 1 {
		page = 1
	}
	start := (page - 1) * pageSize
	if start > len(rows) {
		start = len(rows)
	}
	end := start + pageSize
	if end > len(rows) {
		end = len(rows)
	}
	return rows[start:end], page, pages
}

func pageHref(action string, vals url.Values, page, pages, pageSize int) string {
	if page < 1 || page > pages {
		return ""
	}
	return webcomponents.PageSizeHref(action, vals, page, pageSize)
}

func sortHref(action string, vals url.Values, col string) string {
	q := cloneValues(vals)
	next := col
	if q.Get("sort") == col {
		next = "-" + col
	}
	q.Set("sort", next)
	q.Del("page")
	return action + "?" + q.Encode()
}

func cloneValues(vals url.Values) url.Values {
	out := url.Values{}
	for k, vs := range vals {
		out[k] = append([]string(nil), vs...)
	}
	return out
}

func itoa64(v int64) string { return strconv.FormatInt(v, 10) }

func userSelectPath(app *core.App) string {
	p, err := httplib.Path(app, "users", "select")
	if err != nil {
		return ""
	}
	return webcomponents.AppendQuery(p, "for", "assigned_to")
}

func userPath(app *core.App, id int64) string {
	if id <= 0 {
		return ""
	}
	p, err := httplib.Path(app, "users", "user", itoa64(id))
	if err != nil {
		return ""
	}
	return p
}

func requestValues(r *http.Request) url.Values {
	vals := url.Values{}
	for k, vs := range r.URL.Query() {
		vals[k] = append([]string(nil), vs...)
	}
	if r.Method == http.MethodGet || r.Body == nil {
		return vals
	}
	ct := r.Header.Get("Content-Type")
	mediaType, params, err := mime.ParseMediaType(ct)
	if err == nil && strings.HasPrefix(mediaType, "multipart/") {
		if boundary := params["boundary"]; boundary != "" {
			mr := multipart.NewReader(io.LimitReader(r.Body, 4<<20), boundary)
			for {
				part, err := mr.NextPart()
				if err != nil {
					break
				}
				name := part.FormName()
				if name != "" {
					data, _ := io.ReadAll(io.LimitReader(part, 1<<20))
					vals.Add(name, string(data))
				}
				_ = part.Close()
			}
			return vals
		}
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		return vals
	}
	parsed, err := url.ParseQuery(string(body))
	if err != nil {
		return vals
	}
	for k, vs := range parsed {
		vals[k] = append(vals[k], vs...)
	}
	return vals
}


