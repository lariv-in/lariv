package lib

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	"github.com/lariv-in/lariv/plugins/logging/lib/fragments"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var logColumnSpecs = []webcomponents.ColumnSpec{
	{Key: "when", Label: "When"},
	{Key: "schema", Label: "Schema"},
	{Key: "table", Label: "Table"},
	{Key: "row", Label: "Row"},
	{Key: "kind", Label: "Kind"},
	{Key: "user", Label: "User"},
	{Key: "description", Label: "Description"},
}

func listPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	actor, ok := actorFromBus(app, r.Context())
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	_ = actor

	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		serverError(w, errors.New("database pool not found; is lariv.pgdb installed?"))
		return
	}
	model, err := Model(app)
	if err != nil {
		serverError(w, err)
		return
	}
	schema, err := model.LuceneSchema()
	if err != nil {
		serverError(w, err)
		return
	}
	base, err := httplib.Path(app, routeOwner, nameList)
	if err != nil {
		serverError(w, err)
		return
	}

	values, err := requestValues(r)
	if err != nil {
		colOpts, colEnabled, colEncoded := webcomponents.ParseColumns("", logColumnSpecs)
		renderListError(app, w, r, base, schema, "", "CreatedAt DESC", colOpts, colEnabled, colEncoded, err.Error(), http.StatusBadRequest)
		return
	}

	query := strings.TrimSpace(values.Get("q"))
	sort := NormalizeSort(values.Get("sort"))
	pageNum := webcomponents.ParsePage(values.Get("page"))
	pageSize := webcomponents.ParsePageSize(values.Get("page_size"))
	colOpts, colEnabled, colEncoded := webcomponents.ParseColumns(values.Get("columns"), logColumnSpecs)

	res, err := LoadLogs(r.Context(), app, pool, ListFilter{
		Query:          query,
		Sort:           sort,
		Page:           pageNum,
		PageSize:       pageSize,
		EnabledColumns: colEnabled,
	})
	if err != nil {
		if validation, ok := errors.AsType[ValidationError](err); ok {
			renderListError(app, w, r, base, schema, query, sort, colOpts, colEnabled, colEncoded, validation.Error(), http.StatusUnprocessableEntity)
			return
		}
		serverError(w, err)
		return
	}

	tz, _ := r.Context().Value(usersLib.CtxTZ).(string)
	if tz == "" {
		tz = "UTC"
	}

	rows, err := buildLogRows(r.Context(), app, pool, res.Logs, tz, colEnabled)
	if err != nil {
		serverError(w, err)
		return
	}

	view := fragments.ListView{
		Query:        query,
		Schema:       schema,
		FilterAction: base,
		Sort:         res.Sort,
		Columns:      colOpts,
		Enabled:      colEnabled,
		Rows:         rows,
		Page:         res.Page,
		Pages:        res.Pages,
		PageSize:     pageSize,
		SortWhen:     sortLink(base, query, res.Sort, "CreatedAt", "When", colEncoded, pageSize),
		SortSchema:   sortLink(base, query, res.Sort, "SchemaName", "Schema", colEncoded, pageSize),
		SortTable:    sortLink(base, query, res.Sort, "TableName", "Table", colEncoded, pageSize),
		SortKind:     sortLink(base, query, res.Sort, "LogKind", "Kind", colEncoded, pageSize),
	}
	if res.Page > 1 {
		view.PrevHref = listHref(base, query, res.Sort, res.Page-1, colEncoded, pageSize)
	}
	if res.Page < res.Pages {
		view.NextHref = listHref(base, query, res.Sort, res.Page+1, colEncoded, pageSize)
	}

	renderPage(app, w, r, http.StatusOK, buildPage(base, r.URL.Path, fragments.ListPage(view)))
}

func renderListError(app *core.App, w http.ResponseWriter, r *http.Request, base, schema, query, sort string, colOpts []webcomponents.ColumnOption, colEnabled map[string]bool, colEncoded, msg string, status int) {
	view := fragments.ListView{
		Query:        query,
		Error:        msg,
		Schema:       schema,
		FilterAction: base,
		Sort:         sort,
		Columns:      colOpts,
		Enabled:      colEnabled,
		Page:         1,
		Pages:        1,
		SortWhen:     sortLink(base, query, sort, "CreatedAt", "When", colEncoded, webcomponents.ParsePageSize("")),
		SortSchema:   sortLink(base, query, sort, "SchemaName", "Schema", colEncoded, webcomponents.ParsePageSize("")),
		SortTable:    sortLink(base, query, sort, "TableName", "Table", colEncoded, webcomponents.ParsePageSize("")),
		SortKind:     sortLink(base, query, sort, "LogKind", "Kind", colEncoded, webcomponents.ParsePageSize("")),
	}
	renderPage(app, w, r, status, buildPage(base, r.URL.Path, fragments.ListPage(view)))
}

func buildPage(base, currentPath string, main templ.Component) fragments.Page {
	return fragments.Page{
		Title:  "Logs",
		Crumbs: []fragments.Crumb{{Label: "Logs"}},
		Sidebar: fragments.Sidebar(fragments.SidebarView{
			Sections: []fragments.SidebarSection{
				{
					Title: "Logs",
					Items: []fragments.MenuEntry{
						{Href: base, Title: "Logs", Active: currentPath == base},
					},
				},
			},
		}),
		Main: main,
	}
}

func buildLogRows(ctx context.Context, app *core.App, pool *pgxpool.Pool, logs []Log, tz string, enabled map[string]bool) ([]fragments.LogRow, error) {
	wantUser := enabled == nil || enabled["user"]
	wantDesc := enabled == nil || enabled["description"]

	var names map[int64]string
	if wantUser {
		userIDs := make([]*int64, len(logs))
		for i, entry := range logs {
			userIDs[i] = entry.UserID
		}
		var err error
		names, err = lookupUserNames(ctx, pool, userIDs)
		if err != nil {
			log.Printf("logging: lookup user names: %v", err)
			names = map[int64]string{}
		}
	}

	loc := time.UTC
	if tz != "" {
		if loaded, err := time.LoadLocation(tz); err == nil {
			loc = loaded
		}
	}

	rows := make([]fragments.LogRow, 0, len(logs))
	for _, entry := range logs {
		userLabel := ""
		if wantUser && entry.UserID != nil {
			idText := strconv.FormatInt(*entry.UserID, 10)
			if name, ok := names[*entry.UserID]; ok && name != "" {
				userLabel = name
			} else {
				userLabel = idText
			}
		}
		var left, right string
		if wantDesc {
			left, right = LogDescriptionSides(string(entry.LogKind), entry.Description)
		}
		rowHref := ""
		if href, err := httplib.Path(app, routeOwner, nameDetail, strconv.FormatInt(entry.ID, 10)); err == nil {
			rowHref = href
		}
		rows = append(rows, fragments.LogRow{
			Href:       rowHref,
			CreatedAt:  entry.CreatedAt.In(loc).Format("2006-01-02 15:04"),
			SchemaName: entry.SchemaName,
			TableName:  entry.TableName,
			RowID:      strconv.FormatInt(entry.RowID, 10),
			LogKind:    string(entry.LogKind),
			User:       userLabel,
			LeftJSON:   left,
			RightJSON:  right,
		})
	}
	return rows, nil
}

func detailPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	if _, ok := actorFromBus(app, r.Context()); !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	base, err := httplib.Path(app, routeOwner, nameList)
	if err != nil {
		serverError(w, err)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		renderPage(app, w, r, http.StatusNotFound, buildDetailErrorPage(base, r.URL.Path, "Not found", "Audit log entry not found."))
		return
	}
	pool, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || pool == nil {
		serverError(w, errors.New("database pool not found; is lariv.pgdb installed?"))
		return
	}
	entry, err := GetLog(r.Context(), app, pool, id)
	if errors.Is(err, ErrNotFound) {
		renderPage(app, w, r, http.StatusNotFound, buildDetailErrorPage(base, r.URL.Path, "Not found", "Audit log entry not found."))
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}

	tz, _ := r.Context().Value(usersLib.CtxTZ).(string)
	if tz == "" {
		tz = "UTC"
	}
	var names map[int64]string
	if entry.UserID != nil {
		names, err = lookupUserNames(r.Context(), pool, []*int64{entry.UserID})
		if err != nil {
			log.Printf("logging: lookup user names: %v", err)
			names = map[int64]string{}
		}
	}

	view := buildDetailView(app, entry, names, base, tz)
	detailHref, err := httplib.Path(app, routeOwner, nameDetail, view.ID)
	if err != nil {
		detailHref = r.URL.Path
	}
	renderPage(app, w, r, http.StatusOK, buildDetailPage(base, detailHref, entry.ID, view.Title, fragments.DetailPage(view)))
}

func buildDetailView(app *core.App, entry Log, names map[int64]string, base, tz string) fragments.DetailView {
	loc := time.UTC
	if tz != "" {
		if loaded, err := time.LoadLocation(tz); err == nil {
			loc = loaded
		}
	}

	userLabel := "System / Unauthenticated"
	userHref := ""
	if entry.UserID != nil {
		idText := strconv.FormatInt(*entry.UserID, 10)
		if name, ok := names[*entry.UserID]; ok && name != "" {
			userLabel = fmt.Sprintf("%s (#%s)", name, idText)
		} else {
			userLabel = "#" + idText
		}
		if href, err := httplib.Path(app, "users", "user", idText); err == nil {
			userHref = href
		}
	}

	companyID := "None"
	if entry.CompanyID != nil {
		companyID = strconv.FormatInt(*entry.CompanyID, 10)
	}

	left, right := LogDescriptionSides(string(entry.LogKind), entry.Description)
	rawJSON := prettyJSON(entry.Description)

	return fragments.DetailView{
		ID:           strconv.FormatInt(entry.ID, 10),
		Title:        fmt.Sprintf("%s %s.%s #%d", entry.LogKind, entry.SchemaName, entry.TableName, entry.RowID),
		CreatedAt:    entry.CreatedAt.In(loc).Format("2006-01-02 15:04:05 MST"),
		CreatedAtUTC: entry.CreatedAt.UTC().Format(time.RFC3339),
		SchemaName:   entry.SchemaName,
		TableName:    entry.TableName,
		RowID:        strconv.FormatInt(entry.RowID, 10),
		LogKind:      string(entry.LogKind),
		User:         userLabel,
		UserHref:     userHref,
		CompanyID:    companyID,
		LeftJSON:     left,
		RightJSON:    right,
		RawJSON:      rawJSON,
	}
}

func prettyJSON(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "null"
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		return string(raw)
	}
	return buf.String()
}

func buildDetailPage(base, detailHref string, id int64, title string, main templ.Component) fragments.Page {
	label := fmt.Sprintf("Log #%d", id)
	return fragments.Page{
		Title: title,
		Crumbs: []fragments.Crumb{
			{Label: "Logs", Href: base},
			{Label: label},
		},
		Sidebar: fragments.Sidebar(fragments.SidebarView{
			Sections: []fragments.SidebarSection{
				{
					Title: label,
					Items: []fragments.MenuEntry{
						{Href: detailHref, Title: "Detail", Active: true},
					},
				},
				{
					Title: "Logs",
					Items: []fragments.MenuEntry{
						{Href: base, Title: "Logs", Active: false},
					},
				},
			},
		}),
		Main: main,
	}
}

func buildDetailErrorPage(base, currentPath, title, msg string) fragments.Page {
	return buildPage(base, currentPath, fragments.ErrorPage(title, msg))
}

func sortLink(base, query, currentSort, column, label, columns string, pageSize int) fragments.SortHeader {
	dir := ""
	next := column + " ASC"
	switch currentSort {
	case column + " ASC":
		dir = "asc"
		next = column + " DESC"
	case column + " DESC":
		dir = "desc"
		next = column + " ASC"
	}
	return fragments.SortHeader{
		Label: label,
		Dir:   dir,
		Href:  listHref(base, query, next, 1, columns, pageSize),
	}
}

func listHref(base, query, sort string, page int, columns string, pageSize int) string {
	values := url.Values{}
	if query != "" {
		values.Set("q", query)
	}
	if sort != "" {
		values.Set("sort", sort)
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	if columns != "" {
		values.Set("columns", columns)
	}
	if pageSize != webcomponents.ParsePageSize("") {
		values.Set("page_size", strconv.Itoa(pageSize))
	}
	encoded := values.Encode()
	if encoded == "" {
		return base
	}
	return base + "?" + encoded
}
