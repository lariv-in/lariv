package lib

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/bank_accounts/lib/fragments"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// bankLabel formats a bank branch for pickers and forms: "IFSC — Bank / Branch".
func bankLabel(ifsc, bank, branch string) string {
	ifsc = strings.TrimSpace(ifsc)
	bank = strings.TrimSpace(bank)
	branch = strings.TrimSpace(branch)
	switch {
	case bank == "" && branch == "":
		return ifsc
	case branch == "":
		return ifsc + " — " + bank
	case bank == "":
		return ifsc + " — " + branch
	default:
		return ifsc + " — " + bank + " / " + branch
	}
}

// bankLabelByIFSC loads the picker label for an IFSC, or "" when it is unknown.
func bankLabelByIFSC(ctx context.Context, pool *pgxpool.Pool, ifsc string) string {
	ifsc = normalizeIFSC(ifsc)
	if ifsc == "" || pool == nil {
		return ""
	}
	var bank, branch string
	err := pool.QueryRow(ctx, `SELECT COALESCE(bank_name, ''), COALESCE(branch_name, '') FROM bank_accounts.banks WHERE ifsc = $1`, ifsc).Scan(&bank, &branch)
	if err != nil {
		return ""
	}
	return bankLabel(ifsc, bank, branch)
}

// bankOrderByClause maps a picker sort key to SQL over alias bk.
func bankOrderByClause(sort string) string {
	trimmed := strings.TrimSpace(sort)
	desc := strings.HasPrefix(trimmed, "-")
	key := strings.TrimPrefix(trimmed, "-")
	dir := "ASC"
	if desc {
		dir = "DESC"
	}
	switch {
	case strings.EqualFold(key, "IFSC"):
		return "bk.ifsc " + dir
	case strings.EqualFold(key, "Bank"):
		return "bk.bank_name " + dir + " NULLS LAST, bk.ifsc ASC"
	case strings.EqualFold(key, "Branch"):
		return "bk.branch_name " + dir + " NULLS LAST, bk.ifsc ASC"
	case strings.EqualFold(key, "City"):
		return "bk.city " + dir + " NULLS LAST, bk.ifsc ASC"
	default:
		return "bk.bank_name ASC NULLS LAST, bk.ifsc ASC"
	}
}

// listBanks searches and paginates the bank directory.
func listBanks(ctx context.Context, pool *pgxpool.Pool, model *pgdb.Model, luceneQuery, sort string, page, pageSize int) ([]Bank, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	var args []any
	whereClause := ""
	clause, fArgs, err := luceneFilterSQL(ctx, pool, model, "bk", luceneQuery, 1)
	if err != nil {
		return nil, 0, err
	}
	if clause != "" {
		whereClause = " WHERE " + clause
		args = append(args, fArgs...)
	}
	var total int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM bank_accounts.banks bk`+whereClause, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	listSQL := fmt.Sprintf(
		`SELECT bk.id, bk.bank_name, bk.bank_code, bk.ifsc, bk.branch_name, bk.city, bk.state
		FROM bank_accounts.banks bk%s ORDER BY %s LIMIT $%d OFFSET $%d`,
		whereClause, bankOrderByClause(sort), len(args)+1, len(args)+2,
	)
	args = append(args, pageSize, offset)
	rows, err := pool.Query(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []Bank
	for rows.Next() {
		var b Bank
		if err := rows.Scan(&b.ID, &b.BankName, &b.BankCode, &b.IFSC, &b.BranchName, &b.City, &b.State); err != nil {
			return nil, 0, err
		}
		out = append(out, b)
	}
	return out, total, rows.Err()
}

// bankSelectPage serves the IFSC picker used by the account form's foreign-key input.
func bankSelectPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	bankModel, err := BankModel(app)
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

	rows, total, err := listBanks(r.Context(), d.pool, bankModel, q, sort, page, pageSize)
	var searchErr string
	if err != nil {
		if valErr, ok := errors.AsType[ValidationError](err); ok {
			searchErr = valErr.Message
		} else {
			d.fail(w, r, err)
			return
		}
	}

	basePath := routePath(app, nameBankSelect)
	pages := totalPages(total, pageSize)
	rowViews := make([]fragments.BankRow, 0, len(rows))
	for _, b := range rows {
		rowViews = append(rowViews, fragments.BankRow{
			IFSC:    b.IFSC,
			Bank:    derefStr(b.BankName),
			Branch:  derefStr(b.BranchName),
			City:    derefStr(b.City),
			Display: b.DisplayLabel(),
		})
	}
	schema := ""
	if s, err := bankModel.LuceneSchema(); err == nil {
		schema = s
	}
	view := fragments.BankPickerView{
		Action:     basePath,
		ForID:      forID,
		Query:      q,
		Schema:     schema,
		Sort:       sort,
		IFSCHref:   buildListHref(basePath, q, nextSort(sort, "IFSC"), page, "", forID, false, pageSize),
		BankHref:   buildListHref(basePath, q, nextSort(sort, "Bank"), page, "", forID, false, pageSize),
		BranchHref: buildListHref(basePath, q, nextSort(sort, "Branch"), page, "", forID, false, pageSize),
		CityHref:   buildListHref(basePath, q, nextSort(sort, "City"), page, "", forID, false, pageSize),
		Error:      searchErr,
		Rows:       rowViews,
		Page:       page,
		Pages:      pages,
		PageSize:   pageSize,
	}
	if page > 1 {
		view.PrevHref = buildListHref(basePath, q, sort, page-1, "", forID, false, pageSize)
	}
	if page < pages {
		view.NextHref = buildListHref(basePath, q, sort, page+1, "", forID, false, pageSize)
	}
	crumbs := []fragments.Crumb{
		{Label: "Bank Accounts", Href: routePath(app, nameList)},
		{Label: "Select IFSC"},
	}
	p := d.page("Select IFSC", crumbs, d.listSidebar(), fragments.BankPickerPage(view), true)
	renderPage(app, w, r, http.StatusOK, p)
}
