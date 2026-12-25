package lib

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/addresses/lib/fragments"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// pinCodeLabel formats a pin code for pickers and forms: "504273 — KUMURAM BHEEM ASIFABAD, TELANGANA".
func pinCodeLabel(pin, district, state string) string {
	pin = strings.TrimSpace(pin)
	district = strings.TrimSpace(district)
	state = strings.TrimSpace(state)
	switch {
	case district == "" && state == "":
		return pin
	case state == "":
		return pin + " — " + district
	case district == "":
		return pin + " — " + state
	default:
		return pin + " — " + district + ", " + state
	}
}

// pinCodeLabelByCode loads the picker label for a pin code, or "" when unknown.
func pinCodeLabelByCode(ctx context.Context, pool *pgxpool.Pool, raw string) string {
	pin := normalizePinCode(raw)
	if pin == "" || pool == nil {
		return ""
	}
	var district, state string
	err := pool.QueryRow(ctx, `SELECT COALESCE(district, ''), COALESCE(state_name, '') FROM addresses.pin_codes WHERE pincode = $1`, pin).Scan(&district, &state)
	if err != nil {
		return ""
	}
	return pinCodeLabel(pin, district, state)
}

func countPinCodes(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	if pool == nil {
		return 0, nil
	}
	var total int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM addresses.pin_codes`).Scan(&total); err != nil {
		return 0, err
	}
	return total, nil
}

// pinCodeOrderByClause maps a list/picker sort key to SQL over alias pc.
func pinCodeOrderByClause(sort string) string {
	trimmed := strings.TrimSpace(sort)
	desc := strings.HasPrefix(trimmed, "-")
	key := strings.TrimPrefix(trimmed, "-")
	dir := "ASC"
	if desc {
		dir = "DESC"
	}
	switch {
	case strings.EqualFold(key, "Pin Code"):
		return "pc.pincode " + dir
	case strings.EqualFold(key, "Office"):
		return "pc.office_name " + dir + " NULLS LAST, pc.pincode ASC"
	case strings.EqualFold(key, "District"):
		return "pc.district " + dir + " NULLS LAST, pc.pincode ASC"
	case strings.EqualFold(key, "State"):
		return "pc.state_name " + dir + " NULLS LAST, pc.pincode ASC"
	default:
		return "pc.pincode ASC"
	}
}

func listPinCodes(ctx context.Context, pool *pgxpool.Pool, model *pgdb.Model, luceneQuery, sort string, page, pageSize int) ([]PinCode, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	var args []any
	whereClause := ""
	clause, fArgs, err := luceneFilterSQL(ctx, pool, model, "pc", luceneQuery, 1)
	if err != nil {
		return nil, 0, err
	}
	if clause != "" {
		whereClause = " WHERE " + clause
		args = append(args, fArgs...)
	}
	var total int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM addresses.pin_codes pc`+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	listSQL := fmt.Sprintf(
		`SELECT pc.id, pc.pincode, pc.office_name, pc.office_type, pc.delivery, pc.district, pc.state_name,
			pc.circle_name, pc.region_name, pc.division_name, pc.latitude, pc.longitude
		FROM addresses.pin_codes pc%s ORDER BY %s LIMIT $%d OFFSET $%d`,
		whereClause, pinCodeOrderByClause(sort), len(args)+1, len(args)+2,
	)
	args = append(args, pageSize, offset)
	rows, err := pool.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []PinCode
	for rows.Next() {
		var p PinCode
		if err := rows.Scan(&p.ID, &p.PinCode, &p.OfficeName, &p.OfficeType, &p.Delivery, &p.District, &p.StateName,
			&p.CircleName, &p.RegionName, &p.DivisionName, &p.Latitude, &p.Longitude); err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

func findPinCode(ctx context.Context, pool *pgxpool.Pool, raw string) (PinCode, bool, error) {
	pin := normalizePinCode(raw)
	if pin == "" {
		return PinCode{}, false, nil
	}
	var p PinCode
	err := pool.QueryRow(ctx,
		`SELECT pc.id, pc.pincode, pc.office_name, pc.office_type, pc.delivery, pc.district, pc.state_name,
			pc.circle_name, pc.region_name, pc.division_name, pc.latitude, pc.longitude
		FROM addresses.pin_codes pc WHERE pc.pincode = $1`, pin,
	).Scan(&p.ID, &p.PinCode, &p.OfficeName, &p.OfficeType, &p.Delivery, &p.District, &p.StateName,
		&p.CircleName, &p.RegionName, &p.DivisionName, &p.Latitude, &p.Longitude)
	if errors.Is(err, pgx.ErrNoRows) {
		return PinCode{}, false, nil
	}
	if err != nil {
		return PinCode{}, false, err
	}
	return p, true, nil
}

func pinCodesListPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	pinModel, err := PinCodeModel(app)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	sort := strings.TrimSpace(vals.Get("sort"))
	page := parsePositiveInt(vals.Get("page"), 1)
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))

	rows, total, err := listPinCodes(r.Context(), d.pool, pinModel, q, sort, page, pageSize)
	var searchErr string
	if err != nil {
		if valErr, ok := errors.AsType[ValidationError](err); ok {
			searchErr = valErr.Message
		} else {
			d.fail(w, r, err)
			return
		}
	}

	basePath := routePath(app, namePinCodes)
	pages := totalPages(total, pageSize)
	rowViews := make([]fragments.PinCodeRow, 0, len(rows))
	for _, p := range rows {
		rowViews = append(rowViews, fragments.PinCodeRow{
			PinCode:  p.PinCode,
			Office:   derefStr(p.OfficeName),
			District: derefStr(p.District),
			State:    derefStr(p.StateName),
			Delivery: derefStr(p.Delivery),
			Display:  p.DisplayLabel(),
		})
	}
	schema := ""
	if s, err := pinModel.LuceneSchema(); err == nil {
		schema = s
	}
	view := fragments.PinCodeListView{
		Action:          basePath,
		PreferencesHref: routePath(app, namePrefs),
		Query:           q,
		Schema:          schema,
		Sort:            sort,
		PinHref:         buildListHref(basePath, q, nextSort(sort, "Pin Code"), page, "", "", false, pageSize),
		OfficeHref:      buildListHref(basePath, q, nextSort(sort, "Office"), page, "", "", false, pageSize),
		DistrictHref:    buildListHref(basePath, q, nextSort(sort, "District"), page, "", "", false, pageSize),
		StateHref:       buildListHref(basePath, q, nextSort(sort, "State"), page, "", "", false, pageSize),
		Error:           searchErr,
		Rows:            rowViews,
		Page:            page,
		Pages:           pages,
		PageSize:        pageSize,
	}
	if page > 1 {
		view.PrevHref = buildListHref(basePath, q, sort, page-1, "", "", false, pageSize)
	}
	if page < pages {
		view.NextHref = buildListHref(basePath, q, sort, page+1, "", "", false, pageSize)
	}
	crumbs := []fragments.Crumb{
		{Label: "Addresses", Href: routePath(app, nameList)},
		{Label: "Pin Codes"},
	}
	p := d.page("Pin Codes", crumbs, d.sidebar("pin_codes"), fragments.PinCodeListPage(view), false)
	renderPage(app, w, r, http.StatusOK, p)
}

// pinCodeSelectPage serves the pin-code picker used by address forms' foreign-key input.
func pinCodeSelectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	pinModel, err := PinCodeModel(app)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	vals := requestValues(r)
	q := strings.TrimSpace(vals.Get("q"))
	sort := strings.TrimSpace(vals.Get("sort"))
	page := parsePositiveInt(vals.Get("page"), 1)
	pageSize := webcomponents.ParsePageSize(vals.Get("page_size"))
	forID := strings.TrimSpace(vals.Get("for"))

	rows, total, err := listPinCodes(r.Context(), d.pool, pinModel, q, sort, page, pageSize)
	var searchErr string
	if err != nil {
		if valErr, ok := errors.AsType[ValidationError](err); ok {
			searchErr = valErr.Message
		} else {
			d.fail(w, r, err)
			return
		}
	}

	basePath := routePath(app, namePinCodeSelect)
	pages := totalPages(total, pageSize)
	rowViews := make([]fragments.PinCodeRow, 0, len(rows))
	for _, p := range rows {
		rowViews = append(rowViews, fragments.PinCodeRow{
			PinCode:  p.PinCode,
			Office:   derefStr(p.OfficeName),
			District: derefStr(p.District),
			State:    derefStr(p.StateName),
			Delivery: derefStr(p.Delivery),
			Display:  p.DisplayLabel(),
		})
	}
	schema := ""
	if s, err := pinModel.LuceneSchema(); err == nil {
		schema = s
	}
	view := fragments.PinCodePickerView{
		Action:       basePath,
		ForID:        forID,
		Query:        q,
		Schema:       schema,
		Sort:         sort,
		PinHref:      buildListHref(basePath, q, nextSort(sort, "Pin Code"), page, "", forID, false, pageSize),
		OfficeHref:   buildListHref(basePath, q, nextSort(sort, "Office"), page, "", forID, false, pageSize),
		DistrictHref: buildListHref(basePath, q, nextSort(sort, "District"), page, "", forID, false, pageSize),
		StateHref:    buildListHref(basePath, q, nextSort(sort, "State"), page, "", forID, false, pageSize),
		Error:        searchErr,
		Rows:         rowViews,
		Page:         page,
		Pages:        pages,
		PageSize:     pageSize,
	}
	if page > 1 {
		view.PrevHref = buildListHref(basePath, q, sort, page-1, "", forID, false, pageSize)
	}
	if page < pages {
		view.NextHref = buildListHref(basePath, q, sort, page+1, "", forID, false, pageSize)
	}
	crumbs := []fragments.Crumb{
		{Label: "Addresses", Href: routePath(app, nameList)},
		{Label: "Select Pin Code"},
	}
	p := d.page("Select Pin Code", crumbs, d.sidebar("pin_codes"), fragments.PinCodePickerPage(view), true)
	renderPage(app, w, r, http.StatusOK, p)
}
