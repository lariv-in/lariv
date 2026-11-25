package lib

import (
	"slices"
	"testing"
)

func TestServicesArePublishedOnBus(t *testing.T) {
	app := newTestApp(t)
	if _, ok := app.GetItem[FindByIdentifierFunc]("users", "services", "find_by_identifier"); !ok {
		t.Fatal("find_by_identifier service not published")
	}
	if _, ok := app.GetItem[SetPasswordFunc]("users", "services", "set_password"); !ok {
		t.Fatal("set_password service not published")
	}
	if _, ok := app.GetItem[IssueSessionFunc]("users", "services", "issue_session"); !ok {
		t.Fatal("issue_session service not published")
	}
}

func TestLoginLinkFragmentsAreSortedByKey(t *testing.T) {
	app := newTestApp(t)
	links, ok := app.GetItem[*map[string]any]("users", "login_links")
	if !ok {
		t.Fatal("login_links not published")
	}
	(*links)["b.frag"] = "b.frag"
	(*links)["a.frag"] = "a.frag"
	(*links)["c.frag"] = 42
	got := loginLinkFragments(app)
	if want := []string{"a.frag", "b.frag"}; !slices.Equal(got, want) {
		t.Fatalf("loginLinkFragments = %v, want %v", got, want)
	}
}
