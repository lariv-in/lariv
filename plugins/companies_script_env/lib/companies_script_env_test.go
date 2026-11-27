package lib

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	companies "github.com/lariv-in/lariv/plugins/companies/lib"
	llmassistant "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func TestCompaniesScriptEnvAndHITLRegistration(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatalf("scriptenv.Install: %v", err)
	}
	app.SetItem(llmassistant.RegisterHITLFunc(func(b llmassistant.HITLBinding) {
		llmassistant.RegisterHITL(app, b)
	}), "llm_assistant", "services", "register_hitl")

	var called bool
	app.SetItem(companies.CreateCompanyFunc(func(_ context.Context, input companies.CompanyWrite, ownerID int64) (companies.Company, error) {
		called = true
		return companies.Company{ID: 7, Name: input.Name}, nil
	}), "companies", "services", "create_company")
	app.SetItem(func(context.Context) (int64, string, bool, bool) {
		return 1, "admin", false, true
	}, "users", "current_user")

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	reg, ok := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	if !ok || reg == nil {
		t.Fatal("script_env registry missing")
	}
	names := reg.AllNames()
	for _, want := range []string{"create_company", "update_company", "get_company", "search_companies"} {
		if !slices.Contains(names, want) {
			t.Fatalf("expected %s in script_env names: %v", want, names)
		}
	}

	if _, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.create_company({ name = "" })`,
		scriptenv.DefaultLimits,
	); err == nil || !strings.Contains(err.Error(), "name is required") {
		t.Fatalf("empty name error = %v, want name is required", err)
	}

	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.create_company({ name = "Acme", state = "Maharashtra" })`,
		scriptenv.DefaultLimits,
	)
	if err != nil || !called || (res != int64(7) && res != float64(7)) {
		t.Fatalf("create_company = (%#v, %v), called=%v, want 7", res, err, called)
	}

	hitls := llmassistant.ListHITLBindings(app)
	var delBinding *llmassistant.HITLBinding
	for i := range hitls {
		if hitls[i].Name == "delete_company" {
			delBinding = &hitls[i]
		}
	}
	if delBinding == nil {
		t.Fatal("expected delete_company HITL binding")
	}
	if _, err := delBinding.Run(context.Background(), app, nil, []any{map[string]any{}}); err == nil || !strings.Contains(err.Error(), "positive company id") {
		t.Errorf("delete_company missing id error = %v, want positive company id", err)
	}
}
