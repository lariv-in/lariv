package lib

import (
	"context"
	"log"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/lariv-in/lariv/core"
	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

// usableHubAddons returns the registered hub addons, in (Order, Key) order, whose Key does not
// collide with a column in builtin. A collision is logged and the addon is ignored.
func usableHubAddons(app *core.App, builtin []webcomponents.ColumnSpec) []HubAddon {
	all := collectHubAddons(app)
	if len(all) == 0 {
		return nil
	}
	taken := make(map[string]bool, len(builtin))
	for _, c := range builtin {
		taken[c.Key] = true
	}
	out := make([]HubAddon, 0, len(all))
	for _, a := range all {
		if taken[a.Key] {
			log.Printf("finance_invoices: hub addon %q ignored: column key already in use", a.Key)
			continue
		}
		taken[a.Key] = true
		out = append(out, a)
	}
	return out
}

func hubAddonTitle(a HubAddon) string {
	if strings.TrimSpace(a.Title) == "" {
		return a.Key
	}
	return a.Title
}

// hubAddonCells calls Cells of every enabled addon once with the ids of summaries and returns
// the cell text keyed by invoice id, then addon key. It returns nil when there is nothing to show.
func hubAddonCells(ctx context.Context, pool *pgxpool.Pool, kind DetailKind, addons []HubAddon, enabled map[string]bool, summaries []InvoiceSummary) (map[int64]map[string]string, error) {
	if len(addons) == 0 || len(summaries) == 0 {
		return nil, nil
	}
	ids := make([]int64, len(summaries))
	for i, s := range summaries {
		ids[i] = s.ID
	}
	out := make(map[int64]map[string]string, len(summaries))
	for _, a := range addons {
		if a.Cells == nil || !lineColEnabledMap(enabled, a.Key) {
			continue
		}
		cells, err := a.Cells(ctx, pool, kind, ids)
		if err != nil {
			return nil, err
		}
		for id, text := range cells {
			if out[id] == nil {
				out[id] = map[string]string{}
			}
			out[id][a.Key] = text
		}
	}
	return out, nil
}

// lineColEnabledMap mirrors the table's rule: an empty map enables every column.
func lineColEnabledMap(enabled map[string]bool, key string) bool {
	return len(enabled) == 0 || enabled[key]
}

// hubKindOfTab is the DetailKind of an invoice tab ("quotations", "drafts", "posted", "cancelled").
func hubKindOfTab(tab string) DetailKind {
	switch tab {
	case "quotations":
		return KindQuotation
	case "posted":
		return KindPosted
	case "cancelled":
		return KindCancelled
	default:
		return KindDraft
	}
}

// hubSearchModel is the Lucene search model of tab's hub: the tab's invoice model plus the
// read-only fields that hub addons contribute through SearchField. The registered model on the
// bus stays unchanged, so addons registered after Install are still honoured.
func hubSearchModel(app *core.App, tab string) *pgdb.Model {
	m := invoiceSearchModel(app, invoiceModelKey(tab))
	kind := hubKindOfTab(tab)
	var extra []pgdb.ModelField
	for _, a := range collectHubAddons(app) {
		if a.SearchField == nil {
			continue
		}
		if f := a.SearchField(kind); f != nil {
			extra = append(extra, f)
		}
	}
	return m.WithExtraFields(extra...)
}
