package lib

import (
	"testing"

	"github.com/lariv-in/lariv/core"
	"github.com/spf13/cobra"
)

func TestRegisterStoresCommandByName(t *testing.T) {
	t.Parallel()
	app := newTestApp()
	cmd := &cobra.Command{Use: "serve", Short: "Start the HTTP server"}
	if err := Register(app, cmd); err != nil {
		t.Fatalf("Register: %v", err)
	}

	reg, ok := app.GetItem[*map[string]*cobra.Command]("commands")
	if !ok {
		t.Fatal("commands registry missing")
	}
	got, ok := (*reg)["serve"]
	if !ok {
		t.Fatal("expected serve in registry")
	}
	if got != cmd {
		t.Fatal("registry stored a different command")
	}
}

func TestRegisterRejectsNilEmptyMissingAndDuplicate(t *testing.T) {
	t.Parallel()

	withRegistry := newTestApp()
	if err := Register(withRegistry, nil); err == nil {
		t.Fatal("expected error for nil command")
	}
	if err := Register(withRegistry, &cobra.Command{}); err == nil {
		t.Fatal("expected error for empty command name")
	}
	if err := Register(&core.App{}, &cobra.Command{Use: "serve"}); err == nil {
		t.Fatal("expected error for missing registry")
	}

	cmd := &cobra.Command{Use: "serve"}
	if err := Register(withRegistry, cmd); err != nil {
		t.Fatalf("first Register: %v", err)
	}
	if err := Register(withRegistry, &cobra.Command{Use: "serve"}); err == nil {
		t.Fatal("expected duplicate error")
	}
}

func newTestApp() *core.App {
	app := &core.App{}
	app.SetItem(&map[string]*cobra.Command{}, "commands")
	return app
}
