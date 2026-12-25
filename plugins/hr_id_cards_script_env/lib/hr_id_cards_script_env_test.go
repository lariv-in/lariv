package lib

import (
	"context"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
	hridcards "github.com/lariv-in/lariv/plugins/hr_id_cards/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func TestHRIDCardsScriptEnvRejectsSignatureFields(t *testing.T) {
	app := &core.App{}
	_ = scriptenv.Install(app)
	app.SetItem(hridcards.GetPreferencesFunc(func(_ context.Context) (hridcards.TemplatePreferences, error) {
		return hridcards.TemplatePreferences{CardTemplate: "card", LayoutTemplate: "layout"}, nil
	}), "hr_id_cards", "services", "get_preferences")
	app.SetItem(hridcards.UpdatePreferencesFunc(func(_ context.Context, p hridcards.TemplatePreferences) (hridcards.TemplatePreferences, error) {
		return p, nil
	}), "hr_id_cards", "services", "update_preferences")
	if err := Install(app); err != nil {
		t.Fatal(err)
	}
	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	res, err := scriptenv.Run(scriptenv.Ctx{Context: context.Background(), App: app}, reg, `local p = lariv.get_id_card_preferences(); return p.card_template .. ":" .. tostring(p.signing_key)`, scriptenv.DefaultLimits)
	if err != nil || res != "card:nil" {
		t.Fatalf("get_id_card_preferences = (%#v, %v)", res, err)
	}
	hitls := scriptenv.ListHITLBindings(app)
	if len(hitls) != 1 || hitls[0].Name != "update_id_card_preferences" {
		t.Fatalf("unexpected hitls: %+v", hitls)
	}
	for _, bad := range []string{"signing_key", "signature_vnode_id"} {
		if _, err := hitls[0].Run(context.Background(), app, nil, []any{map[string]any{bad: "evil"}}); err == nil || !strings.Contains(err.Error(), "cannot be modified") {
			t.Fatalf("expected error rejecting %s, got %v", bad, err)
		}
	}
}
