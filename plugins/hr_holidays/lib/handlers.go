package lib

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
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
	routeOwner          = "hr_holidays"
	indiaHolidaysICSURL = "https://calendar.google.com/calendar/ical/en.indian%23holiday%40group.v.calendar.google.com/public/basic.ics"
	importYearMin       = 2000
	importYearMax       = 2100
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
	from := ` FROM hr_holidays.hr_holidays`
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
	sql := `SELECT id, title, COALESCE(description,''), to_char(date,'YYYY-MM-DD'), kind` + from +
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
		var t, d, ds, kind string
		if err := rs.Scan(&id, &t, &d, &ds, &kind); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		row := fragments.HolidayRow{Title: t, Description: d, Date: ds, Kind: kind, Href: path(app, "detail", id)}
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
		Menu:  "holidays",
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
	if err := parseMultipartOrForm(r); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	title := strings.TrimSpace(r.PostForm.Get("title"))
	date := strings.TrimSpace(r.PostForm.Get("date"))
	kind := strings.TrimSpace(r.PostForm.Get("kind"))
	if kind != HolidayPublic && kind != HolidayOptional && kind != HolidayWorkingOverride {
		kind = HolidayPublic
	}
	desc := strings.TrimSpace(r.PostForm.Get("description"))
	if title == "" || date == "" {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "New holiday",
			Main:  fragments.HolidayForm("New holiday", path(app, "create_submit", 0), "", fragments.HolidayRow{Title: title, Date: date, Kind: kind, Description: desc}, "title and date required"),
		})
		return
	}
	var id int64
	err = pool.QueryRow(r.Context(), `INSERT INTO hr_holidays.hr_holidays (created_at,updated_at,title,description,date,kind) VALUES (now(),now(),$1,$2,$3::date,$4) RETURNING id`, title, desc, date, kind).Scan(&id)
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
	var t, d, ds, kind string
	err = pool.QueryRow(r.Context(), `SELECT title,COALESCE(description,''),to_char(date,'YYYY-MM-DD'),kind FROM hr_holidays.hr_holidays WHERE id=$1`, id).Scan(&t, &d, &ds, &kind)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: t,
		Main: fragments.HolidayDetail(fragments.HolidayDetailView{
			Title:       t,
			Date:        ds,
			Kind:        kind,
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
	err = pool.QueryRow(r.Context(), `SELECT title,COALESCE(description,''),to_char(date,'YYYY-MM-DD'),kind FROM hr_holidays.hr_holidays WHERE id=$1`, id).Scan(&h.Title, &h.Description, &h.Date, &h.Kind)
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
	if err := parseMultipartOrForm(r); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	title := strings.TrimSpace(r.PostForm.Get("title"))
	date := strings.TrimSpace(r.PostForm.Get("date"))
	kind := strings.TrimSpace(r.PostForm.Get("kind"))
	if kind != HolidayPublic && kind != HolidayOptional && kind != HolidayWorkingOverride {
		kind = HolidayPublic
	}
	desc := strings.TrimSpace(r.PostForm.Get("description"))
	row := fragments.HolidayRow{Title: title, Date: date, Kind: kind, Description: desc}
	if title == "" || date == "" {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Edit holiday",
			Main:  fragments.HolidayForm("Edit holiday", path(app, "edit_submit", id), path(app, "delete", id), row, "title and date required"),
		})
		return
	}
	_, err = pool.Exec(r.Context(), `UPDATE hr_holidays.hr_holidays SET title=$2,description=$3,date=$4::date,kind=$5,updated_at=now() WHERE id=$1`, id, title, desc, date, kind)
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
	_, _ = pool.Exec(r.Context(), `DELETE FROM hr_holidays.hr_holidays WHERE id=$1`, id)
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
	action := path(app, "import_submit", 0)
	renderErr := func(msg string) {
		renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
			Title: "Import holidays",
			Main:  fragments.HolidayImportForm(action, yearStr, msg),
		})
	}
	year, err := strconv.Atoi(yearStr)
	if err != nil || year < importYearMin || year > importYearMax {
		renderErr(fmt.Sprintf("year must be between %d and %d", importYearMin, importYearMax))
		return
	}

	if strings.TrimSpace(r.FormValue("step")) == "confirm" {
		itemsJSON := r.FormValue("items")
		var items []indiaHoliday
		if err := json.Unmarshal([]byte(itemsJSON), &items); err != nil {
			renderErr("invalid holiday selection payload; please fetch again")
			return
		}
		existing, err := existingHolidayKeys(r.Context(), pool, year)
		if err != nil {
			renderErr(err.Error())
			return
		}
		candidates := make([]fragments.ImportCandidate, 0, len(items))
		var selected []indiaHoliday
		for i, item := range items {
			_, exists := existing[item.Date+"|"+item.Title]
			checked := r.FormValue(fmt.Sprintf("pick_%d", i)) != ""
			if checked {
				selected = append(selected, item)
			}
			candidates = append(candidates, fragments.ImportCandidate{
				Index:       i,
				Title:       item.Title,
				Description: item.Description,
				Date:        item.Date,
				Exists:      exists,
				Checked:     checked,
			})
		}
		if len(selected) == 0 {
			renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
				Title: "Import holidays",
				Main:  fragments.HolidayImportSelectForm(action, yearStr, itemsJSON, candidates, "select at least one holiday to import"),
			})
			return
		}
		if _, err := insertIndiaHolidays(r.Context(), pool, year, selected); err != nil {
			renderPage(app, w, r, http.StatusUnprocessableEntity, fragments.Page{
				Title: "Import holidays",
				Main:  fragments.HolidayImportSelectForm(action, yearStr, itemsJSON, candidates, err.Error()),
			})
			return
		}
		http.Redirect(w, r, path(app, "list", 0), http.StatusSeeOther)
		return
	}

	client := &http.Client{Timeout: 30 * time.Second}
	incoming, err := fetchIndiaHolidays(r.Context(), client, indiaHolidaysICSURL, year)
	if err != nil {
		renderErr(err.Error())
		return
	}
	if len(incoming) == 0 {
		renderErr(fmt.Sprintf("no holidays found for %d", year))
		return
	}
	sort.Slice(incoming, func(i, j int) bool {
		if incoming[i].Date != incoming[j].Date {
			return incoming[i].Date < incoming[j].Date
		}
		return incoming[i].Title < incoming[j].Title
	})
	existing, err := existingHolidayKeys(r.Context(), pool, year)
	if err != nil {
		renderErr(err.Error())
		return
	}
	itemsJSON, err := json.Marshal(incoming)
	if err != nil {
		renderErr(err.Error())
		return
	}
	candidates := make([]fragments.ImportCandidate, 0, len(incoming))
	for i, item := range incoming {
		_, exists := existing[item.Date+"|"+item.Title]
		isPublic := strings.Contains(strings.ToLower(item.Description), "public holiday")
		candidates = append(candidates, fragments.ImportCandidate{
			Index:       i,
			Title:       item.Title,
			Description: item.Description,
			Date:        item.Date,
			Exists:      exists,
			Checked:     !exists && isPublic,
		})
	}
	renderPage(app, w, r, http.StatusOK, fragments.Page{
		Title: "Import holidays",
		Main:  fragments.HolidayImportSelectForm(action, yearStr, string(itemsJSON), candidates, ""),
	})
}

type indiaHoliday struct {
	Title       string
	Description string
	Date        string
}

func fetchIndiaHolidays(ctx context.Context, client *http.Client, icsURL string, year int) ([]indiaHoliday, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, icsURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/calendar, text/plain;q=0.9, */*;q=0.8")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("calendar request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("calendar request failed: %s", resp.Status)
	}
	return parseICSHolidays(resp.Body, year)
}

func parseICSHolidays(r io.Reader, year int) ([]indiaHoliday, error) {
	lines, err := unfoldICSLines(r)
	if err != nil {
		return nil, fmt.Errorf("calendar response could not be read: %w", err)
	}

	yearPrefix := fmt.Sprintf("%04d-", year)
	var out []indiaHoliday
	inEvent := false
	var summary, description, dateStr string

	for _, line := range lines {
		switch line {
		case "BEGIN:VEVENT":
			inEvent = true
			summary, description, dateStr = "", "", ""
			continue
		case "END:VEVENT":
			if inEvent && summary != "" && strings.HasPrefix(dateStr, yearPrefix) {
				out = append(out, indiaHoliday{
					Title:       summary,
					Description: cleanICSDescription(description),
					Date:        dateStr,
				})
			}
			inEvent = false
			continue
		}
		if !inEvent {
			continue
		}

		colonIdx := strings.IndexByte(line, ':')
		if colonIdx < 0 {
			continue
		}
		propName := line[:colonIdx]
		if semiIdx := strings.IndexByte(propName, ';'); semiIdx >= 0 {
			propName = propName[:semiIdx]
		}
		propName = strings.ToUpper(strings.TrimSpace(propName))
		value := line[colonIdx+1:]

		switch propName {
		case "DTSTART":
			if parsed, ok := parseICSDate(value); ok {
				dateStr = parsed
			}
		case "SUMMARY":
			summary = strings.TrimSpace(unescapeICSText(value))
		case "DESCRIPTION":
			description = strings.TrimSpace(unescapeICSText(value))
		}
	}
	return out, nil
}

func unfoldICSLines(r io.Reader) ([]string, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var lines []string
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if len(line) > 0 && (line[0] == ' ' || line[0] == '\t') && len(lines) > 0 {
			lines[len(lines)-1] += line[1:]
			continue
		}
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return lines, nil
}

func parseICSDate(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if len(raw) < 8 {
		return "", false
	}
	t, err := time.Parse("20060102", raw[:8])
	if err != nil {
		return "", false
	}
	return t.Format("2006-01-02"), true
}

func unescapeICSText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 >= len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n', 'N':
			b.WriteByte('\n')
		case ',', ';', '\\':
			b.WriteByte(s[i])
		default:
			b.WriteByte('\\')
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func cleanICSDescription(raw string) string {
	var kept []string
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "To hide observances,") {
			continue
		}
		kept = append(kept, trimmed)
	}
	return strings.Join(kept, " ")
}

func existingHolidayKeys(ctx context.Context, pool *pgxpool.Pool, year int) (map[string]struct{}, error) {
	startDate := fmt.Sprintf("%d-01-01", year)
	endDate := fmt.Sprintf("%d-12-31", year)
	rs, err := pool.Query(ctx, `SELECT to_char(date,'YYYY-MM-DD'), title FROM hr_holidays.hr_holidays WHERE date >= $1::date AND date <= $2::date`, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	existing := make(map[string]struct{})
	for rs.Next() {
		var ds, t string
		if err := rs.Scan(&ds, &t); err == nil {
			existing[ds+"|"+strings.TrimSpace(t)] = struct{}{}
		}
	}
	return existing, rs.Err()
}

func insertIndiaHolidays(ctx context.Context, pool *pgxpool.Pool, year int, incoming []indiaHoliday) (int, error) {
	existing, err := existingHolidayKeys(ctx, pool, year)
	if err != nil {
		return 0, err
	}

	inserted := 0
	for _, h := range incoming {
		key := h.Date + "|" + h.Title
		if _, exists := existing[key]; exists {
			continue
		}
		existing[key] = struct{}{}
		if _, err := pool.Exec(ctx,
			`INSERT INTO hr_holidays.hr_holidays (created_at, updated_at, title, description, date, kind) VALUES (now(), now(), $1, $2, $3::date, 'public_holiday')`,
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
