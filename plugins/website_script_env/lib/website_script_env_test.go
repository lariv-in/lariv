package lib

import (
	"context"
	"slices"
	"testing"

	"github.com/lariv-in/lariv/core"
	llmassistant "github.com/lariv-in/lariv/plugins/llm_assistant/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
	websitelib "github.com/lariv-in/lariv/plugins/website/lib"
)

func TestWebsiteScriptEnvAndHITLRegistration(t *testing.T) {
	app := &core.App{}
	if err := scriptenv.Install(app); err != nil {
		t.Fatalf("scriptenv.Install: %v", err)
	}
	app.SetItem(llmassistant.RegisterHITLFunc(func(b llmassistant.HITLBinding) {
		llmassistant.RegisterHITL(app, b)
	}), "llm_assistant", "services", "register_hitl")

	var createdPath string
	app.SetItem(websitelib.CreateRouteFunc(func(_ context.Context, in websitelib.CreateRouteInput) (int64, error) {
		createdPath = in.Path
		return 42, nil
	}), "website", "services", "create_route")
	app.SetItem(websitelib.GetRouteFunc(func(_ context.Context, id int64) (websitelib.RouteInfo, error) {
		return websitelib.RouteInfo{ID: id, Path: "/about", PageID: 7, IsActive: true}, nil
	}), "website", "services", "get_route")
	app.SetItem(websitelib.DeleteRouteFunc(func(_ context.Context, id int64) error {
		if id != 42 {
			t.Fatalf("unexpected delete id: %d", id)
		}
		return nil
	}), "website", "services", "delete_route")

	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}

	reg, ok := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	if !ok || reg == nil {
		t.Fatal("script_env registry missing")
	}
	names := reg.AllNames()
	for _, want := range []string{"create_website_route", "update_website_route", "get_website_route", "search_website_routes"} {
		if !slices.Contains(names, want) {
			t.Fatalf("expected %s in script_env names: %v", want, names)
		}
	}

	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`return lariv.create_website_route({ path = "/about", page_id = 7 })`,
		scriptenv.DefaultLimits,
	)
	if err != nil {
		t.Fatalf("create_website_route failed: %v", err)
	}
	if createdPath != "/about" || (res != int64(42) && res != float64(42)) {
		t.Fatalf("unexpected create_website_route result: path=%q res=%#v", createdPath, res)
	}

	hitls := llmassistant.ListHITLBindings(app)
	var delBinding *llmassistant.HITLBinding
	for i := range hitls {
		if hitls[i].Name == "delete_website_route" {
			delBinding = &hitls[i]
		}
	}
	if delBinding == nil {
		t.Fatal("expected delete_website_route HITL binding")
	}
	delRes, err := delBinding.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(42)}})
	if err != nil {
		t.Fatalf("delete_website_route Run: %v", err)
	}
	if m, ok := delRes.(map[string]any); !ok || m["deleted"] != true {
		t.Fatalf("unexpected delete result: %#v", delRes)
	}
}
