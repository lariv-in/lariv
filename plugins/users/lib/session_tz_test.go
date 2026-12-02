package lib

import (
	"context"
	"testing"
	"time"

	"github.com/lariv-in/lariv/core"
)

func TestDefaultTimezoneAndLocationFromConfig(t *testing.T) {
	app := &core.App{}
	if got := DefaultTimezone(app); got != defaultTimezone {
		t.Fatalf("DefaultTimezone(empty) = %q, want %q", got, defaultTimezone)
	}

	app.SetItem(&Config{DefaultTimezone: "Europe/Berlin"}, "config", "users")
	if got := DefaultTimezone(app); got != "Europe/Berlin" {
		t.Fatalf("DefaultTimezone(configured) = %q, want %q", got, "Europe/Berlin")
	}

	// Missing CtxTZ falls back to configured DefaultTimezone.
	if loc := Location(app, context.Background()); loc.String() != "Europe/Berlin" {
		t.Fatalf("Location(missing CtxTZ) = %q, want Europe/Berlin", loc.String())
	}

	// Explicit CtxTZ overrides configured DefaultTimezone.
	ctx := context.WithValue(context.Background(), CtxTZ, "America/New_York")
	if loc := Location(app, ctx); loc.String() != "America/New_York" {
		t.Fatalf("Location(CtxTZ=America/New_York) = %q, want America/New_York", loc.String())
	}

	// Invalid CtxTZ falls back to configured DefaultTimezone.
	badCtx := context.WithValue(context.Background(), CtxTZ, "Invalid/Zone")
	if loc := Location(app, badCtx); loc.String() != "Europe/Berlin" {
		t.Fatalf("Location(invalid CtxTZ) = %q, want Europe/Berlin", loc.String())
	}

	// LocationFromContext without app falls back to UTC when unset.
	if loc := LocationFromContext(context.Background()); loc != time.UTC {
		t.Fatalf("LocationFromContext(empty) = %q, want UTC", loc.String())
	}

	// withSessionDefaultTZ populates CtxTZ when user's Timezone is empty.
	sCtx := withSessionDefaultTZ(context.Background(), Session{Effective: User{ID: 1}}, DefaultTimezone(app))
	if got, _ := sCtx.Value(CtxTZ).(string); got != "Europe/Berlin" {
		t.Fatalf("withSessionDefaultTZ CtxTZ = %q, want Europe/Berlin", got)
	}
}
