package lib

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	customer "github.com/lariv-in/lariv/plugins/customer/lib"
	llmassistant "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func TestCustomerScriptEnvAndHITLRegistration(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatalf("scriptenv.Install: %v", err)
	}
	app.SetItem(llmassistant.RegisterHITLFunc(func(b llmassistant.HITLBinding) {
		llmassistant.RegisterHITL(app, b)
	}), "llm_assistant", "services", "register_hitl")

	var called bool
	app.SetItem(customer.CreateCustomerFunc(func(_ context.Context, input customer.CustomerWrite) (int64, error) {
		called = true
		if input.CompanyID != 4 {
			t.Fatalf("unexpected company_id: %d", input.CompanyID)
		}
		return 11, nil
	}), "customer", "services", "create_customer")

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	reg, ok := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	if !ok || reg == nil {
		t.Fatal("script_env registry missing")
	}
	names := reg.AllNames()
	for _, want := range []string{"create_customer", "update_customer", "get_customer", "search_customers"} {
		if !slices.Contains(names, want) {
			t.Fatalf("expected %s in script_env names: %v", want, names)
		}
	}

	if _, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.create_customer({ company_id = 0 })`,
		scriptenv.DefaultLimits,
	); err == nil || !strings.Contains(err.Error(), "select a company or a contact") {
		t.Fatalf("empty party error = %v, want select a company or a contact", err)
	}

	if _, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.create_customer({ company_id = 1, individual_id = 2 })`,
		scriptenv.DefaultLimits,
	); err == nil || !strings.Contains(err.Error(), "select a company or a contact") {
		t.Fatalf("both parties error = %v, want select a company or a contact", err)
	}

	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.create_customer({ company_id = 4 })`,
		scriptenv.DefaultLimits,
	)
	if err != nil || !called || (res != int64(11) && res != float64(11)) {
		t.Fatalf("create_customer = (%#v, %v), called=%v, want 11", res, err, called)
	}

	hitls := llmassistant.ListHITLBindings(app)
	var delBinding *llmassistant.HITLBinding
	for i := range hitls {
		if hitls[i].Name == "delete_customer" {
			delBinding = &hitls[i]
		}
	}
	if delBinding == nil {
		t.Fatal("expected delete_customer HITL binding")
	}
	if _, err := delBinding.Run(context.Background(), app, nil, []any{map[string]any{}}); err == nil || !strings.Contains(err.Error(), "positive customer id") {
		t.Errorf("delete_customer missing id error = %v, want positive customer id", err)
	}
}
