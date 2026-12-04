package lib

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/tasks/lib/fragments"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var periodicColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "title", Label: "Title"},
	{Key: "assignee", Label: "Assignee"},
	{Key: "frequency", Label: "Frequency"},
	{Key: "due", Label: "Due"},
}

func periodicListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	pool, err := poolFrom(app)
	if err != nil {
		serverError(w, err)
		return
	}
	rows, err := listPeriodic(r.Context(), pool, actor)
	if err != nil {
		serverError(w, err)
		return
	}
	vals := requestValues(r)
	q := strings.ToLower(strings.TrimSpace(vals.Get("q")))
	cols, enabled, encoded := webcomponents.ParseColumns(vals.Get("columns"), periodicColumnSpecs)
	tz := usersLib.Location(app, r.Context()).String()
	canMutate := actorAllowed(app, allowMutate, actor)
	viewRows := make([]fragments.PeriodicRow, 0, len(rows))
	for _, row := range rows {
		if q != "" && !strings.Contains(strings.ToLower(row.Title), q) && !strings.Contains(strings.ToLower(row.Assignee), q) {
			continue
		}
		var editHref, deleteHref string
		if canMutate {
			editHref = routePath(app, namePeriodicEdit, itoa64(row.ID))
			deleteHref = routePath(app, namePeriodicDelete, itoa64(row.ID))
		}
		viewRows = append(viewRows, fragments.PeriodicRow{
			Title: row.Title, Assignee: row.Assignee, Frequency: formatDuration(row.Frequency),
			Due: formatInZone(row.Due, tz), Href: routePath(app, namePeriodicDetail, itoa64(row.ID)),
			EditHref: editHref, DeleteHref: deleteHref,
		})
	}
	action := routePath(app, namePeriodicList)
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	viewRows, page, pages := slicePage(viewRows, webcomponents.ParsePage(vals.Get("page")), pageSize)
	view := fragments.PeriodicTableView{
		Action: action, Query: vals.Get("q"), Schema: luceneSchema(app, modelPeriodicTask),
		ColumnsEncoded: encoded, Columns: cols, Enabled: enabled, Rows: viewRows,
		CreateHref: routePath(app, namePeriodicCreate), ShowCreate: actorAllowed(app, allowMutate, actor),
		TitleHref: sortHref(action, vals, "title"), AssigneeHref: sortHref(action, vals, "assignee"),
		FrequencyHref: sortHref(action, vals, "frequency"), DueHref: sortHref(action, vals, "due"),
		Page: page, Pages: pages, PageSize: pageSize,
		PrevHref: pageHref(action, vals, page-1, pages, pageSize),
		NextHref: pageHref(action, vals, page+1, pages, pageSize),
	}
	renderPage(app, w, r, http.StatusOK, shell(app, "Periodic", taskCrumbs(app, "Periodic", ""), "periodic", fragments.SidebarSection{}, fragments.PeriodicTable(view), false))
}

func periodicCreateForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	view := blankPeriodicForm(app, r)
	renderPage(app, w, r, http.StatusOK, shell(app, "New periodic task", taskCrumbs(app, "New periodic task", ""), "periodic", fragments.SidebarSection{}, fragments.PeriodicForm(view), true))
}

func periodicCreateSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolFrom(app)
	if err != nil {
		serverError(w, err)
		return
	}
	fields, view, err := readPeriodicForm(app, r)
	if err != nil {
		renderPage(app, w, r, statusFor(err), shell(app, "New periodic task", taskCrumbs(app, "New periodic task", ""), "periodic", fragments.SidebarSection{}, fragments.PeriodicForm(view), true))
		return
	}
	id, err := savePeriodic(r.Context(), pool, 0, fields)
	if err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, statusFor(err), shell(app, "New periodic task", taskCrumbs(app, "New periodic task", ""), "periodic", fragments.SidebarSection{}, fragments.PeriodicForm(view), true))
		return
	}
	if err := catchUpPeriodic(r.Context(), app, pool, id, time.Now().UTC()); err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, statusFor(err), shell(app, "New periodic task", taskCrumbs(app, "New periodic task", ""), "periodic", fragments.SidebarSection{}, fragments.PeriodicForm(view), true))
		return
	}
	seeOther(w, r, routePath(app, namePeriodicDetail, itoa64(id)))
}

func periodicDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	row, err := findPeriodic(r.Context(), pool, actor, id)
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	vals := requestValues(r)
	page := webcomponents.ParsePage(vals.Get("page"))
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	cols, enabled, encoded := webcomponents.ParseColumns(vals.Get("columns"), taskColumnSpecs)
	tz := usersLib.Location(app, r.Context()).String()
	action := routePath(app, namePeriodicDetail, itoa64(row.ID))
	result, listErr := listPeriodicInstances(r.Context(), pool, pool, actor, row.ID, vals.Get("q"), vals.Get("sort"), pageSize, (page-1)*pageSize, luceneSearch(app, modelPeriodicTaskInstance))
	pages := webcomponents.PageCount(int64(result.Total), pageSize)
	if page > pages {
		page = pages
	}
	canMutate := actorAllowed(app, allowMutate, actor)
	instRows := make([]fragments.TaskTableRow, 0, len(result.Rows))
	for _, inst := range result.Rows {
		var editHref, deleteHref string
		if canMutate {
			if mayEditTask(actor, inst.AssignedToID) {
				editHref = routePath(app, namePeriodicInstanceEdit, itoa64(inst.ID))
			}
			deleteHref = routePath(app, namePeriodicInstanceDelete, itoa64(inst.ID))
		}
		instRows = append(instRows, fragments.TaskTableRow{
			IDText:      itoa64(inst.ID),
			Title:       inst.Title,
			Status:      inst.Status,
			StatusColor: u24ToHex(uint32(inst.Color)),
			Assignee:    inst.Assignee,
			Priority:    strconv.FormatInt(int64(inst.Priority), 10),
			Due:         formatInZone(inst.Due, tz),
			Href:        routePath(app, namePeriodicInstanceDetail, itoa64(inst.ID)),
			EditHref:    editHref,
			DeleteHref:  deleteHref,
		})
	}
	instancesTable := fragments.TaskTableView{
		Title:          "Instances",
		Action:         action,
		Query:          vals.Get("q"),
		Schema:         luceneSchema(app, modelPeriodicTaskInstance),
		StorageKey:     "tasks-periodic-instances",
		ColumnsEncoded: encoded,
		Columns:        cols,
		Enabled:        enabled,
		Rows:           instRows,
		Page:           page,
		Pages:          pages,
		PageSize:       pageSize,
		PrevHref:       pageHref(action, vals, page-1, pages, pageSize),
		NextHref:       pageHref(action, vals, page+1, pages, pageSize),
		TitleHref:      sortHref(action, vals, "title"),
		StatusHref:     sortHref(action, vals, "status"),
		AssigneeHref:   sortHref(action, vals, "assignee"),
		PriorityHref:   sortHref(action, vals, "priority"),
		DueHref:        sortHref(action, vals, "due"),
		Empty:          "No instances yet.",
	}
	if listErr != nil {
		instancesTable.Error = listErr.Error()
	}
	parent, parentHref := "(none)", ""
	if row.ParentID > 0 {
		parent = row.ParentTitle
		parentHref = routePath(app, nameTaskDetail, itoa64(row.ParentID))
	}
	canEdit := actorAllowed(app, allowMutate, actor)
	view := fragments.PeriodicDetailView{
		Title: row.Title, Description: row.Description, Assignee: row.Assignee, AssigneeHref: userPath(app, row.AssignedToID),
		Parent: parent, ParentHref: parentHref, Status: row.Status, StatusColor: u24ToHex(uint32(row.Color)),
		Priority: strconv.FormatInt(int64(row.Priority), 10), Due: formatInZone(row.Due, tz),
		Frequency: formatDuration(row.Frequency), LastAdded: formatInZone(row.LastAdded, tz),
		CanEdit: canEdit, EditHref: routePath(app, namePeriodicEdit, itoa64(row.ID)),
		Instances: instancesTable,
	}
	status := http.StatusOK
	if listErr != nil {
		status = statusFor(listErr)
	}
	renderPage(app, w, r, status, shell(app, row.Title, taskCrumbs(app, row.Title, ""), "periodic", periodicMenu(app, row.ID), fragments.PeriodicDetail(view), false))
}

func periodicEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	row, err := findPeriodic(r.Context(), pool, actor, id)
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	view := periodicFormFrom(app, r, row)
	renderPage(app, w, r, http.StatusOK, shell(app, "Edit periodic task", taskCrumbs(app, row.Title, ""), "periodic", periodicMenu(app, row.ID), fragments.PeriodicForm(view), true))
}

func periodicEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	existing, err := findPeriodic(r.Context(), pool, actor, id)
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	fields, view, err := readPeriodicForm(app, r)
	view.Title = "Edit periodic task"
	view.Action = routePath(app, namePeriodicEdit, itoa64(id))
	fields.LastAdded = existing.LastAdded
	if err != nil {
		renderPage(app, w, r, statusFor(err), shell(app, "Edit periodic task", taskCrumbs(app, existing.Title, ""), "periodic", periodicMenu(app, id), fragments.PeriodicForm(view), true))
		return
	}
	if _, err := savePeriodic(r.Context(), pool, id, fields); err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, statusFor(err), shell(app, "Edit periodic task", taskCrumbs(app, existing.Title, ""), "periodic", periodicMenu(app, id), fragments.PeriodicForm(view), true))
		return
	}
	if err := catchUpPeriodic(r.Context(), app, pool, id, time.Now().UTC()); err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, statusFor(err), shell(app, "Edit periodic task", taskCrumbs(app, existing.Title, ""), "periodic", periodicMenu(app, id), fragments.PeriodicForm(view), true))
		return
	}
	seeOther(w, r, routePath(app, namePeriodicDetail, itoa64(id)))
}

func periodicDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	row, err := findPeriodic(r.Context(), pool, actor, id)
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	view := fragments.ConfirmView{Title: "Delete periodic task", Action: routePath(app, namePeriodicDelete, itoa64(id)), Message: "Delete " + row.Title + "?", Cancel: routePath(app, namePeriodicDetail, itoa64(id))}
	renderPage(app, w, r, http.StatusOK, shell(app, "Delete periodic task", taskCrumbs(app, row.Title, ""), "periodic", periodicMenu(app, id), fragments.ConfirmDelete(view), true))
}

func periodicDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	if err := deletePeriodic(r.Context(), pool, id); err != nil {
		view := fragments.ConfirmView{Title: "Delete periodic task", Action: routePath(app, namePeriodicDelete, itoa64(id)), Error: err.Error(), Message: "Delete this periodic task?", Cancel: routePath(app, namePeriodicDetail, itoa64(id))}
		renderPage(app, w, r, statusFor(err), shell(app, "Delete periodic task", taskCrumbs(app, "Delete", ""), "periodic", periodicMenu(app, id), fragments.ConfirmDelete(view), true))
		return
	}
	seeOther(w, r, routePath(app, namePeriodicList))
}

func blankPeriodicForm(app *core.App, r *http.Request) fragments.PeriodicFormView {
	statuses := statusSelect(app, r, 0)
	return fragments.PeriodicFormView{
		Title: "New periodic task", Action: routePath(app, namePeriodicCreate), Submit: "Create",
		Cancel: routePath(app, namePeriodicList), AssigneeHref: userSelectPath(app), ParentHref: webcomponents.AppendQuery(routePath(app, nameTaskSelect), "for", "parent"),
		Statuses: statuses, Priority: "0", Due: time.Now().In(usersLib.Location(app, r.Context())).Format("2006-01-02T15:04"), Frequency: "1 day",
	}
}

func periodicFormFrom(app *core.App, r *http.Request, row periodicRow) fragments.PeriodicFormView {
	view := blankPeriodicForm(app, r)
	view.Title = "Edit periodic task"
	view.Action = routePath(app, namePeriodicEdit, itoa64(row.ID))
	view.Submit = "Save"
	view.Cancel = routePath(app, namePeriodicDetail, itoa64(row.ID))
	view.DeleteHref = routePath(app, namePeriodicDelete, itoa64(row.ID))
	view.TitleValue = row.Title
	view.Description = row.Description
	view.AssigneeID = itoa64(row.AssignedToID)
	view.AssigneeDisplay = row.Assignee
	view.StatusID = itoa64(row.StatusID)
	view.Statuses = statusSelect(app, r, row.StatusID)
	view.Priority = strconv.FormatInt(int64(row.Priority), 10)
	view.Due = row.Due.In(usersLib.Location(app, r.Context())).Format("2006-01-02T15:04")
	view.Frequency = formatDuration(row.Frequency)
	if row.ParentID > 0 {
		view.ParentID = itoa64(row.ParentID)
		view.ParentDisplay = row.ParentTitle
	}
	return view
}

func readPeriodicForm(app *core.App, r *http.Request) (periodicWrite, fragments.PeriodicFormView, error) {
	vals := requestValues(r)
	view := blankPeriodicForm(app, r)
	view.TitleValue = vals.Get("title")
	view.Description = vals.Get("description")
	view.AssigneeID = vals.Get("assigned_to_id")
	view.ParentID = vals.Get("parent_id")
	view.StatusID = vals.Get("status_id")
	view.Priority = vals.Get("priority")
	view.Due = vals.Get("due_datetime")
	view.Frequency = vals.Get("frequency")
	statusID, _ := strconv.ParseInt(view.StatusID, 10, 64)
	view.Statuses = statusSelect(app, r, statusID)
	title := strings.TrimSpace(view.TitleValue)
	if title == "" {
		view.Error = "title is required"
		return periodicWrite{}, view, ValidationError{Message: view.Error}
	}
	assignee, err := strconv.ParseInt(strings.TrimSpace(view.AssigneeID), 10, 64)
	if err != nil || assignee <= 0 {
		view.Error = "assignee is required"
		return periodicWrite{}, view, ValidationError{Message: view.Error}
	}
	if statusID <= 0 {
		view.Error = "status is required"
		return periodicWrite{}, view, ValidationError{Message: view.Error}
	}
	priority, err := parsePriority(view.Priority)
	if err != nil {
		view.Error = err.Error()
		return periodicWrite{}, view, err
	}
	due, err := parseDue(view.Due, usersLib.Location(app, r.Context()))
	if err != nil {
		view.Error = err.Error()
		return periodicWrite{}, view, err
	}
	frequency, err := parseDuration(view.Frequency)
	if err != nil {
		view.Error = err.Error()
		return periodicWrite{}, view, err
	}
	if frequency < minFrequencyNS {
		view.Error = "frequency must be at least 1 second"
		return periodicWrite{}, view, ValidationError{Message: view.Error}
	}
	parent, _ := strconv.ParseInt(strings.TrimSpace(view.ParentID), 10, 64)
	return periodicWrite{
		Title: title, Description: view.Description, AssignedToID: assignee, StatusID: statusID,
		ParentID: parent, Priority: priority, Due: due, Frequency: frequency,
	}, view, nil
}

func statusSelect(app *core.App, r *http.Request, selected int64) []fragments.SelectOption {
	pool, err := poolFrom(app)
	if err != nil {
		return nil
	}
	rows, err := listStatuses(r.Context(), pool)
	if err != nil {
		return nil
	}
	opts := make([]fragments.SelectOption, 0, len(rows))
	for _, row := range rows {
		opts = append(opts, fragments.SelectOption{Value: itoa64(row.ID), Label: row.Name, Selected: row.ID == selected})
	}
	return opts
}

func periodicMenu(app *core.App, id int64) fragments.SidebarSection {
	return fragments.SidebarSection{Title: "Periodic task", Items: []fragments.SidebarItem{
		{Title: "Detail", Href: routePath(app, namePeriodicDetail, itoa64(id)), Active: true},
	}}
}

func periodicInstanceMenu(app *core.App, id int64, active string) fragments.SidebarSection {
	return fragments.SidebarSection{Title: "Periodic instance", Items: []fragments.SidebarItem{
		{Title: "Detail", Href: routePath(app, namePeriodicInstanceDetail, itoa64(id)), Active: active == "detail"},
		{Title: "Logs", Href: routePath(app, namePeriodicInstanceLogs, itoa64(id)), Active: active == "logs"},
	}}
}

func periodicInstanceCrumbs(app *core.App, row periodicInstanceRow, active string) []fragments.Crumb {
	crumbs := []fragments.Crumb{
		{Label: "Tasks", Href: routePath(app, nameTaskList)},
		{Label: "Periodic", Href: routePath(app, namePeriodicList)},
	}
	if row.PeriodicTaskID > 0 {
		label := row.PeriodicTitle
		if label == "" {
			label = "#" + itoa64(row.PeriodicTaskID)
		}
		crumbs = append(crumbs, fragments.Crumb{Label: label, Href: routePath(app, namePeriodicDetail, itoa64(row.PeriodicTaskID))})
	}
	if active != "" {
		crumbs = append(crumbs, fragments.Crumb{Label: row.Title, Href: routePath(app, namePeriodicInstanceDetail, itoa64(row.ID))})
		crumbs = append(crumbs, fragments.Crumb{Label: active})
	} else {
		crumbs = append(crumbs, fragments.Crumb{Label: row.Title, Href: routePath(app, namePeriodicInstanceDetail, itoa64(row.ID))})
	}
	return crumbs
}

func periodicInstanceDetailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	row, err := loadPeriodicInstanceVisible(r.Context(), pool, actor, id)
	if err != nil {
		renderMissing(app, w, r, err)
		return
	}
	canEdit := actorAllowed(app, allowMutate, actor) && mayEditTask(actor, row.AssignedToID)
	parent, parentHref := "(none)", ""
	if row.ParentID > 0 {
		parent = row.ParentTitle
		parentHref = routePath(app, nameTaskDetail, itoa64(row.ParentID))
	}
	tz := usersLib.Location(app, r.Context()).String()
	detail := fragments.PeriodicInstanceDetailView{
		Title:         row.Title,
		PeriodicTitle: row.PeriodicTitle,
		PeriodicHref:  routePath(app, namePeriodicDetail, itoa64(row.PeriodicTaskID)),
		Status:        row.Status,
		StatusColor:   u24ToHex(uint32(row.Color)),
		Description:   row.Description,
		Assignee:      row.Assignee,
		AssigneeHref:  userPath(app, row.AssignedToID),
		Parent:        parent,
		ParentHref:    parentHref,
		Priority:      strconv.FormatInt(int64(row.Priority), 10),
		Due:           formatInZone(row.Due, tz),
		CanEdit:       canEdit,
		EditHref:      routePath(app, namePeriodicInstanceEdit, itoa64(row.ID)),
		StatusActions: statusActions(app, r.Context(), pool, row.StatusID, row.ID, namePeriodicInstanceStatus),
	}
	renderPage(app, w, r, http.StatusOK, shell(app, row.Title, periodicInstanceCrumbs(app, row, ""), "periodic", periodicInstanceMenu(app, row.ID, "detail"), fragments.PeriodicInstanceDetail(detail), false))
}

func loadMutablePeriodicInstance(app *core.App, w http.ResponseWriter, r *http.Request, actor usersLib.Actor) (*pgxpool.Pool, periodicInstanceRow, bool) {
	pool, err := poolFrom(app)
	if err != nil {
		serverError(w, err)
		return nil, periodicInstanceRow{}, false
	}
	id, err := pathID(r, "id")
	if err != nil {
		renderMissing(app, w, r, err)
		return nil, periodicInstanceRow{}, false
	}
	row, err := loadPeriodicInstanceVisible(r.Context(), pool, actor, id)
	if err != nil {
		renderMissing(app, w, r, err)
		return nil, periodicInstanceRow{}, false
	}
	return pool, row, true
}

func periodicInstanceFormFrom(app *core.App, r *http.Request, row periodicInstanceRow) fragments.TaskFormView {
	view := blankTaskForm(app, r, row.ParentID)
	view.Title = "Edit periodic instance"
	view.Action = routePath(app, namePeriodicInstanceEdit, itoa64(row.ID))
	view.Submit = "Save"
	view.Cancel = routePath(app, namePeriodicInstanceDetail, itoa64(row.ID))
	view.DeleteHref = routePath(app, namePeriodicInstanceDelete, itoa64(row.ID))
	view.TitleValue = row.Title
	view.Description = row.Description
	view.AssigneeID = itoa64(row.AssignedToID)
	view.AssigneeDisplay = row.Assignee
	view.StatusID = itoa64(row.StatusID)
	view.Statuses = statusSelect(app, r, row.StatusID)
	view.Priority = strconv.FormatInt(int64(row.Priority), 10)
	view.Due = row.Due.In(usersLib.Location(app, r.Context())).Format("2006-01-02T15:04")
	if row.ParentID > 0 {
		view.ParentID = itoa64(row.ParentID)
		view.ParentDisplay = row.ParentTitle
	}
	return view
}

func periodicInstanceEditForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	_, row, ok := loadMutablePeriodicInstance(app, w, r, actor)
	if !ok {
		return
	}
	if !mayEditTask(actor, row.AssignedToID) {
		http.Error(w, "assignees change status from the instance page", http.StatusUnauthorized)
		return
	}
	view := periodicInstanceFormFrom(app, r, row)
	renderPage(app, w, r, http.StatusOK, shell(app, "Edit periodic instance", periodicInstanceCrumbs(app, row, ""), "periodic", periodicInstanceMenu(app, row.ID, "detail"), fragments.TaskForm(view), true))
}

func periodicInstanceEditSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	pool, existing, ok := loadMutablePeriodicInstance(app, w, r, actor)
	if !ok {
		return
	}
	if !mayEditTask(actor, existing.AssignedToID) {
		http.Error(w, "assignees change status from the instance page", http.StatusUnauthorized)
		return
	}
	fields, view, err := readTaskForm(app, r, existing.ID)
	view.Title = "Edit periodic instance"
	view.Action = routePath(app, namePeriodicInstanceEdit, itoa64(existing.ID))
	view.Submit = "Save"
	view.Cancel = routePath(app, namePeriodicInstanceDetail, itoa64(existing.ID))
	view.DeleteHref = routePath(app, namePeriodicInstanceDelete, itoa64(existing.ID))
	if err != nil {
		renderPage(app, w, r, statusFor(err), shell(app, "Edit periodic instance", periodicInstanceCrumbs(app, existing, ""), "periodic", periodicInstanceMenu(app, existing.ID, "detail"), fragments.TaskForm(view), true))
		return
	}
	saved, err := updatePeriodicInstance(r.Context(), pool, actor, existing.ID, periodicInstanceWrite{
		PeriodicTaskID: existing.PeriodicTaskID,
		Title:          fields.Title,
		Description:    fields.Description,
		AssignedToID:   fields.AssignedToID,
		StatusID:       fields.StatusID,
		ParentID:       fields.ParentID,
		Priority:       fields.Priority,
		Due:            fields.Due,
	})
	if err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, statusFor(err), shell(app, "Edit periodic instance", periodicInstanceCrumbs(app, existing, ""), "periodic", periodicInstanceMenu(app, existing.ID, "detail"), fragments.TaskForm(view), true))
		return
	}
	if saved.AssignedToID != existing.AssignedToID {
		notifyPeriodicInstance(r.Context(), app, pool, saved)
	}
	seeOther(w, r, routePath(app, namePeriodicInstanceDetail, itoa64(saved.ID)))
}

func periodicInstanceDeleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	_, row, ok := loadMutablePeriodicInstance(app, w, r, actor)
	if !ok {
		return
	}
	view := fragments.ConfirmView{
		Title:   "Delete periodic instance",
		Action:  routePath(app, namePeriodicInstanceDelete, itoa64(row.ID)),
		Message: "Delete " + row.Title + "?",
		Cancel:  routePath(app, namePeriodicInstanceDetail, itoa64(row.ID)),
	}
	renderPage(app, w, r, http.StatusOK, shell(app, "Delete periodic instance", periodicInstanceCrumbs(app, row, ""), "periodic", periodicInstanceMenu(app, row.ID, "detail"), fragments.ConfirmDelete(view), true))
}

func periodicInstanceDeleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, _ := actorFromBus(app, r.Context())
	pool, row, ok := loadMutablePeriodicInstance(app, w, r, actor)
	if !ok {
		return
	}
	if err := deletePeriodicInstance(r.Context(), pool, actor, row.ID); err != nil {
		view := fragments.ConfirmView{
			Title:   "Delete periodic instance",
			Action:  routePath(app, namePeriodicInstanceDelete, itoa64(row.ID)),
			Message: "Delete " + row.Title + "?",
			Cancel:  routePath(app, namePeriodicInstanceDetail, itoa64(row.ID)),
			Error:   err.Error(),
		}
		renderPage(app, w, r, statusFor(err), shell(app, "Delete periodic instance", periodicInstanceCrumbs(app, row, ""), "periodic", periodicInstanceMenu(app, row.ID, "detail"), fragments.ConfirmDelete(view), true))
		return
	}
	seeOther(w, r, routePath(app, namePeriodicDetail, itoa64(row.PeriodicTaskID)))
}

func periodicInstanceStatusSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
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
	row, err := loadPeriodicInstanceVisible(r.Context(), pool, actor, id)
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
	if _, err := updatePeriodicInstance(r.Context(), pool, actor, row.ID, periodicInstanceWrite{
		PeriodicTaskID: row.PeriodicTaskID,
		Title:          row.Title,
		Description:    row.Description,
		AssignedToID:   row.AssignedToID,
		StatusID:       status.ID,
		ParentID:       row.ParentID,
		Priority:       row.Priority,
		Due:            row.Due,
	}); err != nil {
		serverError(w, err)
		return
	}
	seeOther(w, r, routePath(app, namePeriodicInstanceDetail, itoa64(row.ID)))
}
