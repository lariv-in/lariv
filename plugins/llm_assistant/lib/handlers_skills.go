package lib

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/llm_assistant/lib/fragments"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func buildSkillContentHint(app *core.App) string {
	var docs []string
	if fn, ok := app.GetItem[func() []string]("script_env", "services", "binding_docs"); ok && fn != nil {
		docs = fn()
	}
	if len(docs) == 0 {
		return "Skill content is instruction text for the assistant. Use `run_script` (Lua) for computation or deployment bindings. No script_env bindings are registered."
	}
	var sb strings.Builder
	sb.WriteString("Skill content is instruction text for the assistant. Use `run_script` (Lua) to call registered bindings:\n")
	for _, d := range docs {
		sb.WriteString("• ")
		sb.WriteString(d)
		sb.WriteByte('\n')
	}
	return sb.String()
}

var skillsColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "name", Label: "Name"},
	{Key: "description", Label: "Description"},
}

func handleSkillsList(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	vals, err := requestValues(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	query := strings.TrimSpace(vals.Get("q"))
	pageNum := webcomponents.ParsePage(vals.Get("page"))
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(vals.Get("columns"), skillsColumnSpecs)

	m, err := skillModel(app)
	if err != nil {
		serverError(w, err)
		return
	}
	schema, _ := m.LuceneSchema()

	view := &fragments.SkillsListView{
		ActionURL:  routeHref(app, nameSkills),
		CreateURL:  routeHref(app, nameSkillCreateGet),
		ImportURL:  routeHref(app, nameSkillImportGet),
		CanMutate:  canMutateSkills(actor),
		Query:      query,
		SchemaJSON: schema,
		Columns:    colOpts,
		Enabled:    colEnabled,
		Page:       pageNum,
		PageSize:   pageSize,
		PageHref:   func(p int) string { return listPageHref(routeHref(app, nameSkills), query, colEncoded, p, pageSize) },
	}

	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}

	whereSQL := "TRUE"
	var args []any
	if query != "" {
		pred, err := m.EvaluateLuceneQuery(r.Context(), pool, query)
		if err != nil {
			view.Error = err.Error()
			renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
				Title:        "Skills",
				Breadcrumbs:  []fragments.Breadcrumb{{Label: "Assistant", Href: routeHref(app, nameChat)}, {Label: "Skills"}},
				SidebarMenus: buildSidebarMenus(app, actor, "skills"),
				Skills:       view,
			})
			return
		}
		if idField, ok := m.Field("id"); ok {
			subSQL, subArgs, err := m.Select(idField).Where(pred).SQL()
			if err != nil {
				serverError(w, err)
				return
			}
			whereSQL = "id IN (" + subSQL + ")"
			args = append(args, subArgs...)
		}
	}

	var total int
	if err := pool.QueryRow(r.Context(), `SELECT COUNT(*) FROM `+tableSkills+` WHERE `+whereSQL, args...).Scan(&total); err != nil {
		serverError(w, err)
		return
	}
	totalPages := webcomponents.PageCount(int64(total), pageSize)
	if pageNum > totalPages {
		pageNum = totalPages
	}
	offset := (pageNum - 1) * pageSize

	selectCols := []string{"id"}
	if colEnabled["name"] {
		selectCols = append(selectCols, "name")
	}
	if colEnabled["description"] {
		selectCols = append(selectCols, "description")
	}
	listArgs := append(append([]any{}, args...), pageSize, offset)
	rows, err := pool.Query(r.Context(), fmt.Sprintf(`
		SELECT %s
		FROM %s
		WHERE %s
		ORDER BY lower(name) ASC, id ASC
		LIMIT $%d OFFSET $%d
	`, strings.Join(selectCols, ", "), tableSkills, whereSQL, len(args)+1, len(args)+2), listArgs...)
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()

	for rows.Next() {
		var row fragments.SkillRowView
		dests := []any{&row.ID}
		if colEnabled["name"] {
			dests = append(dests, &row.Name)
		}
		if colEnabled["description"] {
			dests = append(dests, &row.Description)
		}
		if err := rows.Scan(dests...); err != nil {
			serverError(w, err)
			return
		}
		row.Href = routeHref(app, nameSkillDetail, row.ID)
		if view.CanMutate {
			row.EditHref = routeHref(app, nameSkillEditGet, row.ID)
			row.DeleteHref = routeHref(app, nameSkillDeleteGet, row.ID)
		}
		view.Rows = append(view.Rows, row)
	}
	view.Page = pageNum
	view.TotalPages = totalPages
	view.TotalCount = total

	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:        "Skills",
		Breadcrumbs:  []fragments.Breadcrumb{{Label: "Assistant", Href: routeHref(app, nameChat)}, {Label: "Skills"}},
		SidebarMenus: buildSidebarMenus(app, actor, "skills"),
		Skills:       view,
	})
}

func handleSkillCreateGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !canMutateSkills(actor) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:        "New Skill",
		Modal:        true,
		Breadcrumbs:  skillBreadcrumbs(app, 0, "", "New"),
		SidebarMenus: buildSidebarMenus(app, actor, "skills"),
		SkillForm: &fragments.SkillFormView{
			Heading:     "New Skill",
			ActionURL:   routeHref(app, nameSkillCreatePost),
			Method:      http.MethodPost,
			ContentHint: buildSkillContentHint(app),
			SubmitLabel: "Create Skill",
		},
	})
}

func handleSkillCreatePost(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !canMutateSkills(actor) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	vals, err := requestValues(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	view := &fragments.SkillFormView{
		Heading:     "New Skill",
		ActionURL:   routeHref(app, nameSkillCreatePost),
		Method:      http.MethodPost,
		Name:        strings.TrimSpace(vals.Get("name")),
		Description: strings.TrimSpace(vals.Get("description")),
		Content:     vals.Get("content"),
		ContentHint: buildSkillContentHint(app),
		SubmitLabel: "Create Skill",
	}
	if view.Name == "" {
		view.Error = "Name is required."
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:        "New Skill",
			Breadcrumbs:  skillBreadcrumbs(app, 0, "", "New"),
			SidebarMenus: buildSidebarMenus(app, actor, "skills"),
			SkillForm:    view,
		})
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:        "New Skill",
			Breadcrumbs:  skillBreadcrumbs(app, 0, "", "New"),
			SidebarMenus: buildSidebarMenus(app, actor, "skills"),
			SkillForm:    view,
		})
		return
	}
	s, err := CreateSkill(r.Context(), pool, view.Name, view.Description, view.Content)
	if err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:        "New Skill",
			Breadcrumbs:  skillBreadcrumbs(app, 0, "", "New"),
			SidebarMenus: buildSidebarMenus(app, actor, "skills"),
			SkillForm:    view,
		})
		return
	}
	http.Redirect(w, r, routeHref(app, nameSkillDetail, s.ID), http.StatusSeeOther)
}

func handleSkillDetail(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	s, found, err := GetSkill(r.Context(), pool, id)
	if err != nil {
		serverError(w, err)
		return
	}
	if !found {
		http.Error(w, "skill not found", http.StatusNotFound)
		return
	}
	fids, _ := ListSkillFileIDs(r.Context(), pool, s.ID)
	var files []fragments.SkillFileView
	for _, fid := range fids {
		if info, ok, _ := fsGetNode(r.Context(), app, fid); ok {
			files = append(files, fragments.SkillFileView{ID: info.ID, Name: info.Name, Path: info.SlashPath})
		}
	}

	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:        s.Name,
		Breadcrumbs:  skillBreadcrumbs(app, s.ID, s.Name, ""),
		SidebarMenus: skillRecordMenus(app, actor, s.ID, s.Name),
		SkillDetail: &fragments.SkillDetailView{
			ID:          s.ID,
			Name:        s.Name,
			Description: s.Description,
			Content:     s.Content,
			Files:       files,
			CanMutate:   canMutateSkills(actor),
			EditURL:     routeHref(app, nameSkillEditGet, s.ID),
			DeleteURL:   routeHref(app, nameSkillDeleteGet, s.ID),
			ExportURL:   routeHref(app, nameSkillExport, s.ID),
		},
	})
}

func handleSkillEditGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !canMutateSkills(actor) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	s, found, err := GetSkill(r.Context(), pool, id)
	if err != nil {
		serverError(w, err)
		return
	}
	if !found {
		http.Error(w, "skill not found", http.StatusNotFound)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:        "Edit Skill",
		Modal:        true,
		Breadcrumbs:  skillBreadcrumbs(app, s.ID, s.Name, "Edit"),
		SidebarMenus: skillRecordMenus(app, actor, s.ID, s.Name),
		SkillForm: &fragments.SkillFormView{
			Heading:     "Edit Skill",
			ActionURL:   routeHref(app, nameSkillEditPost, s.ID),
			Method:      http.MethodPut,
			Name:        s.Name,
			Description: s.Description,
			Content:     s.Content,
			ContentHint: buildSkillContentHint(app),
			SubmitLabel: "Save Changes",
			DeleteURL:   routeHref(app, nameSkillDeleteGet, s.ID),
		},
	})
}

func handleSkillEditPost(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !canMutateSkills(actor) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	vals, err := requestValues(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	view := &fragments.SkillFormView{
		Heading:     "Edit Skill",
		ActionURL:   routeHref(app, nameSkillEditPost, id),
		Method:      http.MethodPut,
		Name:        strings.TrimSpace(vals.Get("name")),
		Description: strings.TrimSpace(vals.Get("description")),
		Content:     vals.Get("content"),
		ContentHint: buildSkillContentHint(app),
		SubmitLabel: "Save Changes",
		DeleteURL:   routeHref(app, nameSkillDeleteGet, id),
	}
	if view.Name == "" {
		view.Error = "Name is required."
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:        "Edit Skill",
			Breadcrumbs:  skillBreadcrumbs(app, id, view.Name, "Edit"),
			SidebarMenus: skillRecordMenus(app, actor, id, view.Name),
			SkillForm:    view,
		})
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:        "Edit Skill",
			Breadcrumbs:  skillBreadcrumbs(app, id, view.Name, "Edit"),
			SidebarMenus: skillRecordMenus(app, actor, id, view.Name),
			SkillForm:    view,
		})
		return
	}
	if err := UpdateSkill(r.Context(), pool, id, view.Name, view.Description, view.Content); err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:        "Edit Skill",
			Breadcrumbs:  skillBreadcrumbs(app, id, view.Name, "Edit"),
			SidebarMenus: skillRecordMenus(app, actor, id, view.Name),
			SkillForm:    view,
		})
		return
	}
	http.Redirect(w, r, routeHref(app, nameSkillDetail, id), http.StatusSeeOther)
}

func handleSkillDeleteGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !canMutateSkills(actor) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	s, found, err := GetSkill(r.Context(), pool, id)
	if err != nil {
		serverError(w, err)
		return
	}
	if !found {
		http.Error(w, "skill not found", http.StatusNotFound)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:        "Delete Skill",
		Modal:        true,
		Breadcrumbs:  skillBreadcrumbs(app, s.ID, s.Name, "Delete"),
		SidebarMenus: skillRecordMenus(app, actor, s.ID, s.Name),
		SkillDelete: &fragments.SkillDeleteView{
			ID:        s.ID,
			Name:      s.Name,
			ActionURL: routeHref(app, nameSkillDeletePost, s.ID),
		},
	})
}

func handleSkillDeletePost(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !canMutateSkills(actor) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	if err := DeleteSkill(r.Context(), pool, id); err != nil {
		serverError(w, err)
		return
	}
	http.Redirect(w, r, routeHref(app, nameSkills), http.StatusSeeOther)
}

func handleSkillExportZip(app *core.App, w http.ResponseWriter, r *http.Request) {
	if _, ok := currentActor(app, r); !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	id, err := parseIDParam(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		serverError(w, err)
		return
	}
	data, filename, err := ExportSkillZip(r.Context(), app, pool, id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	_, _ = w.Write(data)
}

func handleSkillImportGet(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !canMutateSkills(actor) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title:        "Import Skill",
		Modal:        true,
		Breadcrumbs:  skillBreadcrumbs(app, 0, "", "Import"),
		SidebarMenus: buildSidebarMenus(app, actor, "skills"),
		SkillImport: &fragments.SkillImportView{
			ActionURL: routeHref(app, nameSkillImportPost),
		},
	})
}

func handleSkillImportPost(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := currentActor(app, r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if !canMutateSkills(actor) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	view := &fragments.SkillImportView{ActionURL: routeHref(app, nameSkillImportPost)}
	if err := r.ParseMultipartForm(MaxUploadBytes); err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:        "Import Skill",
			Breadcrumbs:  skillBreadcrumbs(app, 0, "", "Import"),
			SidebarMenus: buildSidebarMenus(app, actor, "skills"),
			SkillImport:  view,
		})
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		view.Error = "Please select an archive file."
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:        "Import Skill",
			Breadcrumbs:  skillBreadcrumbs(app, 0, "", "Import"),
			SidebarMenus: buildSidebarMenus(app, actor, "skills"),
			SkillImport:  view,
		})
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, MaxUploadBytes+1))
	if err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:        "Import Skill",
			Breadcrumbs:  skillBreadcrumbs(app, 0, "", "Import"),
			SidebarMenus: buildSidebarMenus(app, actor, "skills"),
			SkillImport:  view,
		})
		return
	}
	pool, err := dbPool(app)
	if err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:        "Import Skill",
			Breadcrumbs:  skillBreadcrumbs(app, 0, "", "Import"),
			SidebarMenus: buildSidebarMenus(app, actor, "skills"),
			SkillImport:  view,
		})
		return
	}
	uid := actor.UserID
	s, err := ImportSkillZip(r.Context(), app, pool, data, &uid)
	if err != nil {
		view.Error = err.Error()
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title:        "Import Skill",
			Breadcrumbs:  skillBreadcrumbs(app, 0, "", "Import"),
			SidebarMenus: buildSidebarMenus(app, actor, "skills"),
			SkillImport:  view,
		})
		return
	}
	http.Redirect(w, r, routeHref(app, nameSkillDetail, s.ID), http.StatusSeeOther)
}

var _ = scriptenv.KindFunction
