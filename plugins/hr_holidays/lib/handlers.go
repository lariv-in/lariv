package lib

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	"github.com/lariv-in/lariv/plugins/hr_holidays/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

const (
	routeOwner     = "hr_holidays"
	indiaCMSURL    = "https://www.india.gov.in/internal/cms"
	importPageSize = 100
	importMaxPages = 20
	importYearMin  = 2000
	importYearMax  = 2100
)

var errPool = errors.New("pg pool not found")

func poolOf(app *core.App) (*pgxpool.Pool, error) {
	p, ok := app.GetItem[*pgxpool.Pool]("db", "pg")
	if !ok || p == nil {
		return nil, errPool
	}
	return p, nil
}

func installFragments(app *core.App) error {
	if err := httplib.Register(app, fragments.FragDocument, httplib.HTMLFragFunc(renderDocument)); err != nil {
		return err
	}
	if err := httplib.Register(app, fragments.FragNav, httplib.HTMLFragFunc(renderNav)); err != nil {
		return err
	}
	return httplib.Register(app, fragments.FragBody, httplib.HTMLFragFunc(renderBody))
}

func renderDocument(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Shell(app, ctx, fragments.PageFrom(ctx)))
}

func renderNav(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Nav(app, fragments.PageFrom(ctx)))
}

func renderBody(app *core.App, ctx context.Context) templ.Component {
	reg, err := webcomponents.FromApp(app)
	if err != nil {
		return fragments.Fail(err)
	}
	return webcomponents.Document(app, reg, fragments.Body(fragments.PageFrom(ctx)))
}

func renderPage(app *core.App, w http.ResponseWriter, r *http.Request, status int, page fragments.Page) {
	isPartial := httplib.IsPartial(r)
	name := fragments.FragDocument
	if httplib.IsNav(r) {
		name = fragments.FragNav
	} else if isPartial {
		name = fragments.FragBody
	}
	page.Modal = page.Modal && r.Method == http.MethodGet && isPartial
	if page.Menu == "" {
		page.Menu = "holidays"
	}
	req := r.WithContext(httplib.ContextWithApp(fragments.WithPage(r.Context(), page), app))
	if status == http.StatusOK {
		httplib.HTMLFragHandler(name).ServeHTTP(w, req)
		return
	}
	reg, err := httplib.FromApp(app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	frag, ok := reg[name]
	if !ok || frag == nil {
		http.Error(w, fmt.Sprintf("html fragment %q is not registered", name), http.StatusInternalServerError)
		return
	}
	comp := frag.Render(app, req.Context())
	if comp == nil {
		http.Error(w, "nil component", http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := comp.Render(req.Context(), &buf); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func list(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	vals := requestValues(r)
	q := trimQ(vals)
	from := ` FROM hr.hr_holidays`
	search, err := hr.NewListSearch(r.Context(), pool, hr.HolidaySearchModel(), q)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	cond, args := search.Condition("", nil, nil)
	if cond != "" {
		from += " WHERE " + cond
	}
	action := path(app, "list", 0)

	var total int64
	if err := pool.QueryRow(r.Context(), `SELECT COUNT(*)`+from, args...).Scan(&total); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	pg := newPaging(action, vals, total)
	sql := `SELECT id, title, COALESCE(description,''), to_char(date,'YYYY-MM-DD')` + from +
		fmt.Sprintf(` ORDER BY date, id LIMIT $%d OFFSET $%d`, len(args)+1, len(args)+2)
	args = append(args, pg.PageSize, pg.Offset())

	rs, err := pool.Query(r.Context(), sql, args...)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	defer rs.Close()
	actor, ok := hr.CurrentActor(app, r.Context())
	canMutate := ok && (actor.Superuser || hr.Allowed(app, AllowMutate, actor.Role))
	var out []fragments.HolidayRow
	for rs.Next() {
		var id int64
		var t, d, ds string
		if err := rs.Scan(&id, &t, &d, &ds); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		row := fragments.HolidayRow{Title: t, Description: d, Date: ds, Href: path(app, "detail", id)}
		if canMutate {
			row.EditHref = path(app, "edit", id)
			row.DeleteHref = path(app, "delete", id)
		}
		out = append(out, row)
	}
	if err := rs.Err(); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Holidays",
		Main: fragments.HolidayList(app, out, path(app, "create", 0), path(app, "import", 0), fragments.HolidayListView{
			Action: action, Query: q, Schema: search.Schema, Error: search.Error,
			Page: pg.Page, Pages: pg.Pages, PageSize: pg.PageSize, PrevHref: pg.PrevHref, NextHref: pg.NextHref,
		}),
	})
}

func createForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "New holiday",
		Modal: true,
		Main:  fragments.HolidayForm("New holiday", path(app, "create_submit", 0), "", fragments.HolidayRow{}, ""),
	})
}

func createSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	title := strings.TrimSpace(r.PostForm.Get("title"))
	date := strings.TrimSpace(r.PostForm.Get("date"))
	desc := strings.TrimSpace(r.PostForm.Get("description"))
	if title == "" || date == "" {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "New holiday",
			Main:  fragments.HolidayForm("New holiday", path(app, "create_submit", 0), "", fragments.HolidayRow{Title: title, Date: date, Description: desc}, "title and date required"),
		})
		return
	}
	var id int64
	err = pool.QueryRow(r.Context(), `INSERT INTO hr.hr_holidays (created_at,updated_at,title,description,date) VALUES (now(),now(),$1,$2,$3::date) RETURNING id`, title, desc, date).Scan(&id)
	if err != nil {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "New holiday",
			Main:  fragments.HolidayForm("New holiday", path(app, "create_submit", 0), "", fragments.HolidayRow{Title: title, Date: date, Description: desc}, err.Error()),
		})
		return
	}
	http.Redirect(w, r, path(app, "detail", id), http.StatusSeeOther)
}

func detail(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	var t, d, ds string
	err = pool.QueryRow(r.Context(), `SELECT title,COALESCE(description,''),to_char(date,'YYYY-MM-DD') FROM hr.hr_holidays WHERE id=$1`, id).Scan(&t, &d, &ds)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: t,
		Main: fragments.HolidayDetail(fragments.HolidayDetailView{
			Title:       t,
			Date:        ds,
			Description: d,
			EditHref:    path(app, "edit", id),
			DeleteHref:  path(app, "delete", id),
		}),
	})
}

func editForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	var h fragments.HolidayRow
	err = pool.QueryRow(r.Context(), `SELECT title,COALESCE(description,''),to_char(date,'YYYY-MM-DD') FROM hr.hr_holidays WHERE id=$1`, id).Scan(&h.Title, &h.Description, &h.Date)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Edit holiday",
		Modal: true,
		Main:  fragments.HolidayForm("Edit holiday", path(app, "edit_submit", id), path(app, "delete", id), h, ""),
	})
}

func editSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	title := strings.TrimSpace(r.PostForm.Get("title"))
	date := strings.TrimSpace(r.PostForm.Get("date"))
	desc := strings.TrimSpace(r.PostForm.Get("description"))
	row := fragments.HolidayRow{Title: title, Date: date, Description: desc}
	if title == "" || date == "" {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Edit holiday",
			Main:  fragments.HolidayForm("Edit holiday", path(app, "edit_submit", id), path(app, "delete", id), row, "title and date required"),
		})
		return
	}
	_, err = pool.Exec(r.Context(), `UPDATE hr.hr_holidays SET title=$2,description=$3,date=$4::date,updated_at=now() WHERE id=$1`, id, title, desc, date)
	if err != nil {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Edit holiday",
			Main:  fragments.HolidayForm("Edit holiday", path(app, "edit_submit", id), path(app, "delete", id), row, err.Error()),
		})
		return
	}
	http.Redirect(w, r, path(app, "detail", id), http.StatusSeeOther)
}

func deleteForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Delete holiday",
		Modal: true,
		Main:  fragments.DeleteConfirm(path(app, "delete_submit", id), "this holiday"),
	})
}

func deleteSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	_, _ = pool.Exec(r.Context(), `DELETE FROM hr.hr_holidays WHERE id=$1`, id)
	http.Redirect(w, r, path(app, "list", 0), http.StatusSeeOther)
}

func importForm(app *core.App, w http.ResponseWriter, r *http.Request) {
	yearStr := strconv.Itoa(time.Now().Year())
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Import holidays",
		Modal: true,
		Main:  fragments.HolidayImportForm(path(app, "import_submit", 0), yearStr, ""),
	})
}

func importSubmit(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	yearStr := strings.TrimSpace(r.FormValue("year"))
	renderErr := func(msg string) {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Import holidays",
			Main:  fragments.HolidayImportForm(path(app, "import_submit", 0), yearStr, msg),
		})
	}
	year, err := strconv.Atoi(yearStr)
	if err != nil || year < importYearMin || year > importYearMax {
		renderErr(fmt.Sprintf("year must be between %d and %d", importYearMin, importYearMax))
		return
	}
	if _, err := importIndiaHolidays(r.Context(), pool, year); err != nil {
		renderErr(err.Error())
		return
	}
	http.Redirect(w, r, path(app, "list", 0), http.StatusSeeOther)
}

type indiaHoliday struct {
	Title       string
	Description string
	Date        string
}

type indiaCMSResponse struct {
	Data struct {
		Data []struct {
			Attributes struct {
				Title       string `json:"title"`
				Date        string `json:"date"`
				HolidayType string `json:"holiday_type"`
				Description string `json:"description"`
			} `json:"attributes"`
		} `json:"data"`
		Meta struct {
			Pagination struct {
				PageCount int `json:"pageCount"`
			} `json:"pagination"`
		} `json:"meta"`
	} `json:"data"`
}

func fetchIndiaCalendarPage(ctx context.Context, client *http.Client, year, page int) ([]indiaHoliday, int, error) {
	route := fmt.Sprintf("/api/calendar-holidays?filters[date][$gte]=%d-01-01&filters[date][$lte]=%d-12-31&pagination[page]=%d&pagination[pageSize]=%d", year, year, page, importPageSize)
	payload, err := json.Marshal(map[string]string{"route": route})
	if err != nil {
		return nil, 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, indiaCMSURL, bytes.NewReader(payload))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Origin", "https://www.india.gov.in")
	req.Header.Set("Referer", "https://www.india.gov.in/calendar")
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")

	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("calendar request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, 0, fmt.Errorf("calendar request failed: %s", resp.Status)
	}
	var parsed indiaCMSResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, 0, errors.New("calendar response was not valid json")
	}
	out := make([]indiaHoliday, 0, len(parsed.Data.Data))
	for _, item := range parsed.Data.Data {
		title := strings.TrimSpace(item.Attributes.Title)
		date := strings.TrimSpace(item.Attributes.Date)
		if len(date) > 10 {
			date = date[:10]
		}
		if title == "" || date == "" {
			continue
		}
		desc := formatIndiaHolidayDescription(item.Attributes.HolidayType, item.Attributes.Description)
		out = append(out, indiaHoliday{Title: title, Description: desc, Date: date})
	}
	return out, parsed.Data.Meta.Pagination.PageCount, nil
}

func formatIndiaHolidayDescription(rawType, rawExtra string) string {
	norm := strings.ToLower(strings.TrimSpace(rawType))
	kind := strings.TrimSpace(rawType)
	switch {
	case norm == "":
		kind = ""
	case strings.Contains(norm, "gazetted"):
		kind = "Gazetted holiday"
	case strings.Contains(norm, "restricted"):
		kind = "Restricted holiday"
	}
	extra := strings.TrimSpace(rawExtra)
	switch {
	case kind != "" && extra != "":
		return kind + ". " + extra
	case kind != "":
		return kind
	default:
		return extra
	}
}

func importIndiaHolidays(ctx context.Context, pool *pgxpool.Pool, year int) (int, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	var incoming []indiaHoliday
	for page := 1; page <= importMaxPages; page++ {
		items, pageCount, err := fetchIndiaCalendarPage(ctx, client, year, page)
		if err != nil {
			return 0, err
		}
		incoming = append(incoming, items...)
		if page >= pageCount {
			break
		}
	}

	startDate := fmt.Sprintf("%d-01-01", year)
	endDate := fmt.Sprintf("%d-12-31", year)
	rs, err := pool.Query(ctx, `SELECT to_char(date,'YYYY-MM-DD'), title FROM hr.hr_holidays WHERE date >= $1::date AND date <= $2::date`, startDate, endDate)
	if err != nil {
		return 0, err
	}
	existing := make(map[string]struct{})
	for rs.Next() {
		var ds, t string
		if err := rs.Scan(&ds, &t); err == nil {
			existing[ds+"|"+strings.TrimSpace(t)] = struct{}{}
		}
	}
	rs.Close()

	inserted := 0
	for _, h := range incoming {
		key := h.Date + "|" + h.Title
		if _, exists := existing[key]; exists {
			continue
		}
		existing[key] = struct{}{}
		if _, err := pool.Exec(ctx,
			`INSERT INTO hr.hr_holidays (created_at, updated_at, title, description, date) VALUES (now(), now(), $1, $2, $3::date)`,
			h.Title, h.Description, h.Date); err != nil {
			return inserted, err
		}
		inserted++
	}
	return inserted, nil
}

func path(app *core.App, name string, id int64, extra ...string) string {
	args := append([]string{}, extra...)
	if id > 0 {
		args = append([]string{strconv.FormatInt(id, 10)}, args...)
	}
	p, _ := httplib.Path(app, routeOwner, name, args...)
	return p
}
