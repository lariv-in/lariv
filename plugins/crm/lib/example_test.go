package lib_test

import (
	"fmt"

	"github.com/lariv-in/lariv/core"
	crmlib "github.com/lariv-in/lariv/plugins/crm/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
	migrationlib "github.com/lariv-in/lariv/plugins/migration/lib"
)

func ExampleParseLeadSource() {
	for _, raw := range []string{"", "referral", "web_form", "unknown"} {
		parsed, ok := crmlib.ParseLeadSource(raw)
		fmt.Printf("%q -> (%q, %v, label=%q)\n", raw, parsed, ok, crmlib.LeadSourceLabel(parsed))
	}
	// Output:
	// "" -> ("", true, label="")
	// "referral" -> ("referral", true, label="Referral")
	// "web_form" -> ("web_form", true, label="Web form")
	// "unknown" -> ("", false, label="")
}

func ExampleParseTagColor() {
	for _, raw := range []string{"AABBCC", " #3b82F6 ", "#fff", "#zzzzzz"} {
		color, ok := crmlib.ParseTagColor(raw)
		fmt.Printf("%q -> (%q, %v)\n", raw, color, ok)
	}
	// Output:
	// "AABBCC" -> ("#aabbcc", true)
	// " #3b82F6 " -> ("#3b82f6", true)
	// "#fff" -> ("", false)
	// "#zzzzzz" -> ("", false)
}

func ExampleInstall() {
	app := &core.App{}
	routes := map[string]core.AppGetter[httplib.Route]{}
	frags := map[string]httplib.HTMLFrag{}
	app.SetItem(&routes, "routes")
	app.SetItem(&frags, "html_frags")
	app.SetItem(&migrationlib.Registry{}, "migrations")

	if err := crmlib.Install(app); err != nil {
		fmt.Println("error:", err)
		return
	}
	leadModel, err := crmlib.LeadModel(app)
	fmt.Println("lead model:", leadModel.Schema+"."+leadModel.Table, "err:", err)
	fmt.Println("mounted routes:", len(routes))
	fmt.Println("registered fragments:", len(frags))
	// Output:
	// lead model: crm.leads err: <nil>
	// mounted routes: 95
	// registered fragments: 3
}
