package lib

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	llmassistant "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	party "github.com/lariv-in/lariv/plugins/transacting_party/lib"
)

func TestTransactingPartyScriptEnvAndHITLRegistration(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatalf("scriptenv.Install: %v", err)
	}
	app.SetItem(llmassistant.RegisterHITLFunc(func(b llmassistant.HITLBinding) {
		llmassistant.RegisterHITL(app, b)
	}), "llm_assistant", "services", "register_hitl")

	var called bool
	app.SetItem(party.CreateTransactingPartyFunc(func(_ context.Context, input party.TransactingPartyWrite) (int64, error) {
		called = true
		if input.CompanyID != 4 {
			t.Fatalf("unexpected company_id: %d", input.CompanyID)
		}
		return 11, nil
	}), "transacting_party", "services", "create_transacting_party")

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	reg, ok := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	if !ok || reg == nil {
		t.Fatal("script_env registry missing")
	}
	names := reg.AllNames()
	for _, want := range []string{"create_transacting_party", "update_transacting_party", "get_transacting_party", "search_transacting_parties"} {
		if !slices.Contains(names, want) {
			t.Fatalf("expected %s in script_env names: %v", want, names)
		}
	}

	if _, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.create_transacting_party({ company_id = 0 })`,
		scriptenv.DefaultLimits,
	); err == nil || !strings.Contains(err.Error(), "select a company or a contact") {
		t.Fatalf("empty party error = %v, want select a company or a contact", err)
	}

	if _, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.create_transacting_party({ company_id = 1, individual_id = 2 })`,
		scriptenv.DefaultLimits,
	); err == nil || !strings.Contains(err.Error(), "select a company or a contact") {
		t.Fatalf("both parties error = %v, want select a company or a contact", err)
	}

	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.create_transacting_party({ company_id = 4 })`,
		scriptenv.DefaultLimits,
	)
	if err != nil || !called || (res != int64(11) && res != float64(11)) {
		t.Fatalf("create_transacting_party = (%#v, %v), called=%v, want 11", res, err, called)
	}

	hitls := llmassistant.ListHITLBindings(app)
	var delBinding *llmassistant.HITLBinding
	for i := range hitls {
		if hitls[i].Name == "delete_transacting_party" {
			delBinding = &hitls[i]
		}
	}
	if delBinding == nil {
		t.Fatal("expected delete_transacting_party HITL binding")
	}
	if _, err := delBinding.Run(context.Background(), app, nil, []any{map[string]any{}}); err == nil || !strings.Contains(err.Error(), "positive transacting party id") {
		t.Errorf("delete_transacting_party missing id error = %v, want positive transacting party id", err)
	}
}
