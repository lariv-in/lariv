package lib

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	hr "github.com/lariv-in/lariv/plugins/hr/lib"
	"github.com/lariv-in/lariv/plugins/hr_id_cards/lib/fragments"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func routePath(app *core.App, name string, args ...string) string {
	p, err := httplib.Path(app, routeOwner, name, args...)
	if err != nil {
		return ""
	}
	return p
}

func renderFragment(_ *core.App, w http.ResponseWriter, r *http.Request, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := c.Render(r.Context(), w); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// findScopedEmployee loads an employee via hr.services.get_employee and hides
// other employees' records from non-superuser actors.
func findScopedEmployee(ctx context.Context, app *core.App, id int64, actor usersLib.Actor) (hr.Employee, bool, error) {
	getEmp, ok := app.GetItem[hr.GetEmployeeFunc]("hr", "services", "get_employee")
	if !ok || getEmp == nil {
		return hr.Employee{}, false, fmt.Errorf("hr.services.get_employee not found")
	}
	emp, found, err := getEmp(ctx, id)
	if err != nil || !found {
		return hr.Employee{}, false, err
	}
	if !actor.Superuser && emp.UserID != actor.UserID {
		return hr.Employee{}, false, nil
	}
	return emp, true, nil
}

func lookupManagerAndRole(ctx context.Context, app *core.App, pool *pgxpool.Pool, emp hr.Employee) (manager, userName, roleDisplay, roleCode string) {
	if pool == nil {
		return "", "", "", ""
	}
	if emp.ManagerID != nil && *emp.ManagerID > 0 {
		var name *string
		_ = pool.QueryRow(ctx, `SELECT name FROM users.users WHERE id = $1`, *emp.ManagerID).Scan(&name)
		if name != nil {
			manager = *name
		}
	}
	if emp.UserID > 0 {
		var uName, r *string
		_ = pool.QueryRow(ctx, `SELECT name, role FROM users.users WHERE id = $1`, emp.UserID).Scan(&uName, &r)
		if uName != nil {
			userName = strings.TrimSpace(*uName)
		}
		if r != nil {
			roleCode = *r
			roleDisplay = usersLib.TitleOf(app, roleCode)
		}
	}
	return manager, userName, roleDisplay, roleCode
}

func singleIDCardModal(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, ok := hr.CurrentActor(app, ctx)
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		renderFragment(app, w, r, fragments.SingleIDCardModal(fragments.SingleCardView{
			Title: "ID Card",
			Error: "Invalid employee ID",
		}))
		return
	}
	emp, found, err := findScopedEmployee(ctx, app, id, actor)
	if err != nil {
		renderFragment(app, w, r, fragments.SingleIDCardModal(fragments.SingleCardView{
			Title: "ID Card",
			Error: err.Error(),
		}))
		return
	}
	if !found {
		renderFragment(app, w, r, fragments.SingleIDCardModal(fragments.SingleCardView{
			Title: "ID Card",
			Error: "Employee not found",
		}))
		return
	}

	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	prefs, err := LoadPreferences(ctx, pool)
	if err != nil {
		renderFragment(app, w, r, fragments.SingleIDCardModal(fragments.SingleCardView{
			Title: "ID Card",
			Error: err.Error(),
		}))
		return
	}
	_, signingKey, err := EnsureSigningKey(ctx, pool)
	if err != nil {
		renderFragment(app, w, r, fragments.SingleIDCardModal(fragments.SingleCardView{
			Title: "ID Card",
			Error: err.Error(),
		}))
		return
	}
	manager, _, roleDisplay, roleCode := lookupManagerAndRole(ctx, app, pool, emp)
	data := IDCardContext(emp, manager, roleDisplay, "")
	data["RoleCode"] = roleCode
	if prefs.SignatureVNodeID != nil && *prefs.SignatureVNodeID > 0 {
		data["SignatureVnodeId"] = *prefs.SignatureVNodeID
	}
	src, assets, qrJWT, err := RenderIDCardWithQR(ctx, app, prefs.CardTemplate, data, signingKey)
	if err != nil {
		renderFragment(app, w, r, fragments.SingleIDCardModal(fragments.SingleCardView{
			Title: "ID Card",
			Error: err.Error(),
		}))
		return
	}
	filename := fmt.Sprintf("%s-id-card.pdf", emp.EmployeeCode)
	if emp.EmployeeCode == "" {
		filename = fmt.Sprintf("employee-%d-id-card.pdf", emp.ID)
	}
	renderFragment(app, w, r, fragments.SingleIDCardModal(fragments.SingleCardView{
		Title:    "ID Card",
		Filename: filename,
		Source:   src,
		Assets:   assets,
		QrJwt:    qrJWT,
	}))
}

func parseIDs(raw []string) []int64 {
	seen := make(map[int64]bool, len(raw))
	out := make([]int64, 0, len(raw))
	for _, s := range raw {
		for part := range strings.SplitSeq(s, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			id, err := strconv.ParseInt(part, 10, 64)
			if err == nil && id > 0 && !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
	}
	return out
}

type m2mItem struct {
	Key   string `json:"Key"`
	Value string `json:"Value"`
}

func bulkIDCardsModal(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, ok := hr.CurrentActor(app, ctx)
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	prefs, err := LoadPreferences(ctx, pool)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	ids := parseIDs(r.URL.Query()["id"])
	items := make([]m2mItem, 0, len(ids))
	for _, id := range ids {
		emp, found, err := findScopedEmployee(ctx, app, id, actor)
		if err != nil || !found {
			continue
		}
		label := strconv.FormatInt(emp.ID, 10)
		if strings.TrimSpace(emp.User.Name) != "" {
			label = emp.User.Name
		}
		items = append(items, m2mItem{
			Key:   strconv.FormatInt(emp.ID, 10),
			Value: label,
		})
	}
	itemsJSON, _ := json.Marshal(items)

	renderFragment(app, w, r, fragments.BulkIDCardsModal(fragments.BulkModalView{
		SelectedItemsJSON: string(itemsJSON),
		PickerHref:        routePath(app, namePicker),
		BulkDataHref:      routePath(app, nameBulkData),
		PageSize:          "a4",
		CardMargin:        "4mm",
		PageMargin:        "10mm",
		LayoutTemplate:    EffectiveLayoutTemplate(prefs.LayoutTemplate),
	}))
}

type bulkCardItem struct {
	ID           int64  `json:"id"`
	EmployeeCode string `json:"employee_code"`
	Name         string `json:"name"`
	Source       string `json:"source"`
	Assets       string `json:"assets"`
	QrJwt        string `json:"qr_jwt"`
}

type bulkDataResponse struct {
	LayoutTemplate string         `json:"layout_template"`
	Cards          []bulkCardItem `json:"cards"`
}

func bulkIDCardsData(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, ok := hr.CurrentActor(app, ctx)
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	prefs, err := LoadPreferences(ctx, pool)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	_, signingKey, err := EnsureSigningKey(ctx, pool)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	ids := parseIDs(r.URL.Query()["id"])
	cards := make([]bulkCardItem, 0, len(ids))
	for _, id := range ids {
		emp, found, err := findScopedEmployee(ctx, app, id, actor)
		if err != nil || !found {
			continue
		}
		manager, userName, roleDisplay, roleCode := lookupManagerAndRole(ctx, app, pool, emp)
		data := IDCardContext(emp, manager, roleDisplay, "")
		data["RoleCode"] = roleCode
		if prefs.SignatureVNodeID != nil && *prefs.SignatureVNodeID > 0 {
			data["SignatureVnodeId"] = *prefs.SignatureVNodeID
		}
		src, assets, qrJWT, err := RenderIDCardWithQR(ctx, app, prefs.CardTemplate, data, signingKey)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		name := userName
		if strings.TrimSpace(emp.User.Name) != "" {
			name = strings.TrimSpace(emp.User.Name)
		}
		cards = append(cards, bulkCardItem{
			ID:           emp.ID,
			EmployeeCode: emp.EmployeeCode,
			Name:         name,
			Source:       src,
			Assets:       assets,
			QrJwt:        qrJWT,
		})
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(bulkDataResponse{
		LayoutTemplate: EffectiveLayoutTemplate(prefs.LayoutTemplate),
		Cards:          cards,
	})
}

func employeePicker(app *core.App, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, ok := hr.CurrentActor(app, ctx)
	if !ok {
		http.Error(w, "unauthenticated", http.StatusUnauthorized)
		return
	}
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	forID := r.URL.Query().Get("for")
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	page := webcomponents.ParsePage(r.URL.Query().Get("page"))
	const pageSize = 20

	where := "1=1"
	var args []any
	if !actor.Superuser {
		where = "e.user_id = $1"
		args = append(args, actor.UserID)
	}
	if q != "" {
		idx := len(args) + 1
		where += fmt.Sprintf(" AND (coalesce(u.name,'') ILIKE $%d OR coalesce(e.employee_code,'') ILIKE $%d OR coalesce(u.email,'') ILIKE $%d)", idx, idx, idx)
		args = append(args, "%"+q+"%")
	}

	var total int64
	_ = pool.QueryRow(ctx, "SELECT count(*) FROM hr.hr_employees e LEFT JOIN users.users u ON u.id = e.user_id WHERE "+where, args...).Scan(&total)
	pages := max(int((total+int64(pageSize)-1)/int64(pageSize)), 1)

	limitIdx := len(args) + 1
	offsetIdx := len(args) + 2
	sql := "SELECT e.id, coalesce(u.name,''), coalesce(e.employee_code,''), coalesce(u.email,'') FROM hr.hr_employees e LEFT JOIN users.users u ON u.id = e.user_id WHERE " +
		where + fmt.Sprintf(" ORDER BY e.id DESC LIMIT $%d OFFSET $%d", limitIdx, offsetIdx)
	rs, err := pool.Query(ctx, sql, append(args, pageSize, (page-1)*pageSize)...)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rs.Close()

	var rows []fragments.PickerRow
	for rs.Next() {
		var id int64
		var name, code, email string
		if err := rs.Scan(&id, &name, &code, &email); err == nil {
			idStr := strconv.FormatInt(id, 10)
			if name == "" {
				name = idStr
			}
			rows = append(rows, fragments.PickerRow{
				ID:           idStr,
				Name:         name,
				EmployeeCode: code,
				Email:        email,
			})
		}
	}

	action := routePath(app, namePicker)
	pageHref := func(p int) string {
		return fmt.Sprintf("%s?for=%s&q=%s&page=%d", action, url.QueryEscape(forID), url.QueryEscape(q), p)
	}
	prev, next := "", ""
	if page > 1 {
		prev = pageHref(page - 1)
	}
	if page < pages {
		next = pageHref(page + 1)
	}

	renderFragment(app, w, r, fragments.EmployeePicker(fragments.PickerView{
		For:      forID,
		Action:   action,
		Query:    q,
		Rows:     rows,
		Page:     page,
		Pages:    pages,
		PrevHref: prev,
		NextHref: next,
	}))
}

func publicIDCardKey(app *core.App, w http.ResponseWriter, r *http.Request) {
	pool, err := poolOf(app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	secretKey, _, err := EnsureSigningKey(r.Context(), pool)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	pub := secretKey.Public()
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = w.Write(pub.ExportBytes())
}
