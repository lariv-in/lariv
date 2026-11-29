package lib

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	crm "github.com/lariv-in/lariv/plugins/crm/lib"
	llmassistant "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func TestCRMScriptEnvAndHITLRegistration(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatalf("scriptenv.Install: %v", err)
	}
	app.SetItem(llmassistant.RegisterHITLFunc(func(b llmassistant.HITLBinding) {
		llmassistant.RegisterHITL(app, b)
	}), "llm_assistant", "services", "register_hitl")

	var createdTransactingPartyID int64
	app.SetItem(crm.CreateLeadFunc(func(_ context.Context, input crm.LeadWrite) (int64, error) {
		createdTransactingPartyID = input.TransactingPartyID
		return 42, nil
	}), "crm", "services", "create_lead")

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	reg, ok := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	if !ok || reg == nil {
		t.Fatal("script_env registry missing")
	}
	names := reg.AllNames()
	for _, want := range []string{
		"create_lead", "update_lead", "get_lead", "search_leads",
		"search_active_leads", "search_converted_leads", "search_failed_leads",
		"convert_lead", "fail_lead", "reactivate_lead",
		"create_lead_update", "update_lead_update", "get_lead_update", "search_lead_updates",
		"create_lead_tag", "update_lead_tag", "get_lead_tag", "search_lead_tags",
	} {
		if !slices.Contains(names, want) {
			t.Fatalf("expected %s in script_env names: %v", want, names)
		}
	}

	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.create_lead({ transacting_party_id = 7, source = "referral" })`,
		scriptenv.DefaultLimits,
	)
	if err != nil || createdTransactingPartyID != 7 || (res != int64(42) && res != float64(42)) {
		t.Fatalf("create_lead = (%#v, %v), customer=%d, want 42", res, err, createdTransactingPartyID)
	}

	hitls := llmassistant.ListHITLBindings(app)
	for _, want := range []string{"delete_lead", "delete_lead_update", "delete_lead_tag"} {
		var found *llmassistant.HITLBinding
		for i := range hitls {
			if hitls[i].Name == want {
				found = &hitls[i]
			}
		}
		if found == nil {
			t.Fatalf("expected %s HITL binding", want)
		}
		if _, err := found.Run(context.Background(), app, nil, []any{map[string]any{}}); err == nil || !strings.Contains(err.Error(), "positive") {
			t.Errorf("%s missing id error = %v", want, err)
		}
	}
}
