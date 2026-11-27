package lib

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	contacts "github.com/lariv-in/lariv/plugins/contacts/lib"
	llmassistant "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func TestContactsScriptEnvAndHITLRegistration(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatalf("scriptenv.Install: %v", err)
	}
	app.SetItem(llmassistant.RegisterHITLFunc(func(b llmassistant.HITLBinding) {
		llmassistant.RegisterHITL(app, b)
	}), "llm_assistant", "services", "register_hitl")

	var called bool
	app.SetItem(contacts.CreateContactFunc(func(_ context.Context, input contacts.ContactWrite) (contacts.Contact, error) {
		called = true
		return contacts.Contact{ID: 9, Name: input.Name, CompanyID: input.CompanyID}, nil
	}), "contacts", "services", "create_contact")

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	reg, ok := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	if !ok || reg == nil {
		t.Fatal("script_env registry missing")
	}
	names := reg.AllNames()
	for _, want := range []string{"create_contact", "update_contact", "get_contact", "search_contacts"} {
		if !slices.Contains(names, want) {
			t.Fatalf("expected %s in script_env names: %v", want, names)
		}
	}

	if _, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.create_contact({ name = "" })`,
		scriptenv.DefaultLimits,
	); err == nil || !strings.Contains(err.Error(), "name is required") {
		t.Fatalf("empty name error = %v, want name is required", err)
	}

	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.create_contact({ name = "Ada", company_id = 1 })`,
		scriptenv.DefaultLimits,
	)
	if err != nil || !called || (res != int64(9) && res != float64(9)) {
		t.Fatalf("create_contact = (%#v, %v), called=%v, want 9", res, err, called)
	}

	hitls := llmassistant.ListHITLBindings(app)
	var delBinding *llmassistant.HITLBinding
	for i := range hitls {
		if hitls[i].Name == "delete_contact" {
			delBinding = &hitls[i]
		}
	}
	if delBinding == nil {
		t.Fatal("expected delete_contact HITL binding")
	}
	if _, err := delBinding.Run(context.Background(), app, nil, []any{map[string]any{}}); err == nil || !strings.Contains(err.Error(), "positive contact id") {
		t.Errorf("delete_contact missing id error = %v, want positive contact id", err)
	}
}
