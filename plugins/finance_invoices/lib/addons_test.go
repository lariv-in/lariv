package lib

import (
	"slices"
	"testing"

	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func TestAddonCollectionsAreSeededAndSorted(t *testing.T) {
	app := &core.App{}
	if got := collectHubAddons(app); got != nil {
		t.Fatalf("unseeded hub addons = %v", got)
	}
	SeedExtensions(app)
	if len(collectHubAddons(app)) != 0 || len(collectFormAddons(app)) != 0 {
		t.Fatal("seeded collections must start empty")
	}

	app.SetItem(HubAddon{Key: "b", Order: 1}, "finance_invoices", "hub_addons", "b")
	app.SetItem(HubAddon{Key: "a", Order: 1}, "finance_invoices", "hub_addons", "a")
	app.SetItem(HubAddon{Key: "z", Order: 0}, "finance_invoices", "hub_addons", "z")
	var keys []string
	for _, a := range collectHubAddons(app) {
		keys = append(keys, a.Key)
	}
	if !slices.Equal(keys, []string{"z", "a", "b"}) {
		t.Fatalf("hub addon order = %v", keys)
	}

	app.SetItem(FormAddon{Key: "y", Order: 2}, "finance_invoices", "form_addons", "y")
	app.SetItem(FormAddon{Key: "x", Order: 2}, "finance_invoices", "form_addons", "x")
	app.SetItem(FormAddon{Key: "w", Order: 3}, "finance_invoices", "form_addons", "w")
	keys = nil
	for _, a := range collectFormAddons(app) {
		keys = append(keys, a.Key)
	}
	if !slices.Equal(keys, []string{"x", "y", "w"}) {
		t.Fatalf("form addon order = %v", keys)
	}
}

func TestUsableHubAddonsIgnoresBuiltinAndDuplicateKeys(t *testing.T) {
	app := &core.App{}
	SeedExtensions(app)
	app.SetItem(HubAddon{Key: "total", Order: 1}, "finance_invoices", "hub_addons", "total")
	app.SetItem(HubAddon{Key: "sites", Order: 2}, "finance_invoices", "hub_addons", "sites")
	got := usableHubAddons(app, []webcomponents.ColumnSpec{{Key: "number"}, {Key: "total"}})
	if len(got) != 1 || got[0].Key != "sites" {
		t.Fatalf("usable addons = %+v", got)
	}
	if hubAddonTitle(HubAddon{Key: "sites"}) != "sites" || hubAddonTitle(HubAddon{Key: "k", Title: "Sites"}) != "Sites" {
		t.Fatal("title fallback")
	}
}

func TestHubSearchModelWithoutAddonsIsTheInvoiceModel(t *testing.T) {
	app := &core.App{}
	SeedExtensions(app)
	for _, tab := range []string{"quotations", "drafts", "posted", "cancelled"} {
		m := hubSearchModel(app, tab)
		base := invoiceSearchModel(app, invoiceModelKey(tab))
		if len(m.Fields) != len(base.Fields) {
			t.Fatalf("%s: %d fields, want %d", tab, len(m.Fields), len(base.Fields))
		}
	}
}
