package lib

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	httplib "github.com/lariv-in/lariv/plugins/http_server/lib"
)

func TestScopeAndPriority(t *testing.T) {
	super := actorFromHeader("1:superuser:1")
	assignee := actorFromHeader("7:admin:0")
	if !maySetStatus(super, 7) || !maySetStatus(assignee, 7) || maySetStatus(assignee, 8) {
		t.Fatal("status permission")
	}
	if mayEditTask(assignee, 7) || mayEditTask(super, 1) {
		t.Fatal("assignee must not edit, including a superuser assigned to the task")
	}
	if !mayEditTask(super, 7) {
		t.Fatal("superuser can edit a task assigned to someone else")
	}
}

func TestTaskUpdatePermissions(t *testing.T) {
	super := actorFromHeader("1:superuser:1")
	assigner := actorFromHeader("5:admin:0")
	assignee := actorFromHeader("7:admin:0")
	other := actorFromHeader("9:admin:0")

	row := taskRow{
		ID:           42,
		AssignedToID: 7,
		CreatedByID:  5,
	}

	if !taskVisible(super, row) || !taskVisible(assigner, row) || !taskVisible(assignee, row) || taskVisible(other, row) {
		t.Fatal("unexpected taskVisible result")
	}
	if !mayAddTaskUpdate(super, row) || !mayAddTaskUpdate(assigner, row) || !mayAddTaskUpdate(assignee, row) || mayAddTaskUpdate(other, row) {
		t.Fatal("unexpected mayAddTaskUpdate result")
	}

	update := TaskUpdate{ID: 10, TaskID: 42, CreatedByID: 5}
	if !mayEditTaskUpdate(super, update) || !mayEditTaskUpdate(assigner, update) || mayEditTaskUpdate(assignee, update) || mayEditTaskUpdate(other, update) {
		t.Fatal("unexpected mayEditTaskUpdate result")
	}
}

func TestPathsForestAndDelete(t *testing.T) {
	if joinPath("", 2) != "2" || joinPath("1", 2) != "1.2" {
		t.Fatal("joinPath")
	}
	if !pathCycles("1.2", "1.2") || !pathCycles("1.2", "1.2.3") || pathCycles("1.2", "1") {
		t.Fatal("cycle check")
	}
	got, ok := pathAfterDelete("1.2", "1.2.3.4")
	if !ok || got != "3.4" {
		t.Fatalf("delete rewrite = %q %v", got, ok)
	}
	ancestors := includeAncestors([]string{"1.2.3", "4"})
	joined := strings.Join(ancestors, ",")
	if joined != "1,1.2,1.2.3,4" {
		t.Fatalf("ancestors %s", joined)
	}
}

func TestColorDurationAndDue(t *testing.T) {
	color, ok := hexToU24("#6366f1")
	if !ok || color != seedTodo || u24ToHex(seedInProgress) != "#f59e0b" {
		t.Fatalf("color %x %v", color, ok)
	}
	if _, ok := hexToU24("not-a-color"); ok {
		t.Fatal("invalid hex accepted")
	}
	slug, ok := statusSlug(statusTodo)
	if !ok || slug != slugTodo {
		t.Fatal("slug")
	}
	name, ok := statusNameFromSlug(slug)
	if !ok || name != statusTodo {
		t.Fatal("slug round trip")
	}
	if _, ok := statusNameFromSlug("later"); ok {
		t.Fatal("unknown slug")
	}
	ns, err := parseDuration("1 day")
	if err != nil || ns != day {
		t.Fatalf("parse 1 day: %d %v", ns, err)
	}
	if _, err := parseDuration("0s"); err == nil {
		t.Fatal("zero duration accepted")
	}
	last := time.Date(2026, 10, 11, 10, 0, 0, 0, time.UTC)
	hourNS := int64(time.Hour)
	if !isDue(last, hourNS, last.Add(time.Hour)) || isDue(last, hourNS, last.Add(time.Hour-time.Second)) {
		t.Fatal("isDue")
	}
	if _, ok := addFrequency(last, 0); ok {
		t.Fatal("zero frequency advanced")
	}
	if timeUntilDue(last.Add(time.Hour), last) == "" || !strings.Contains(timeUntilDue(last, last.Add(time.Hour)), "Overdue") {
		t.Fatal("time until due")
	}
}

func TestChangeSummaryAndPayload(t *testing.T) {
	before := taskSnapshot{Title: "A", Description: "one", AssignedToID: 1, StatusID: 1, ParentID: 0, Priority: 0, Due: time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)}
	after := before
	after.Title = "B"
	after.Priority = 2
	summary := summarizeTaskChanges(before, after, changeLabels{DueBefore: "a", DueAfter: "a", ParentBefore: "(none)", ParentAfter: "(none)", AssignedBefore: "Ada", AssignedAfter: "Ada", StatusBefore: "To Do", StatusAfter: "To Do"})
	if !strings.Contains(summary, `Title changed from "A" to "B".`) || !strings.Contains(summary, "Priority changed from 0 to 2.") {
		t.Fatalf("summary %q", summary)
	}
	if summarizeTaskChanges(before, before, changeLabels{DueBefore: "a", DueAfter: "a"}) != "" {
		t.Fatal("unchanged task logged")
	}
	raw := notificationPayload("Ship", "notes", before.Due, before.Due, "UTC", statusTodo, "/dashboard/tasks/1")
	if !strings.Contains(string(raw), `"title":"Ship"`) || !strings.Contains(string(raw), "Due now") {
		t.Fatalf("payload %s", raw)
	}
}

func TestPageHrefKeepsNonDefaultPageSize(t *testing.T) {
	if got := pageHref("/t", nil, 2, 3, 50); got != "/t?page=2&page_size=50" {
		t.Fatalf("got %q", got)
	}
	if got := pageHref("/t", nil, 2, 3, 12); got != "/t?page=2" {
		t.Fatalf("got %q", got)
	}
	if pageHref("/t", nil, 4, 3, 12) != "" {
		t.Fatal("out of range page should have no link")
	}
}

func TestRouteTableNoServeMuxConflicts(t *testing.T) {
	mux := http.NewServeMux()
	noop := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	for _, spec := range routeTable() {
		mux.Handle(spec.method+" "+spec.path, noop)
		if spec.raw {
			continue
		}
		if spec.method == http.MethodGet || spec.method == httplib.MethodQuery {
			mux.Handle(spec.method+" "+httplib.PartialPath(spec.path), noop)
		}
		if spec.method == http.MethodGet {
			mux.Handle(spec.method+" "+httplib.NavPath(spec.path), noop)
		}
	}
}

func TestParseVNodeIDsAndAttachmentItemsJSON(t *testing.T) {
	got := parseVNodeIDs([]string{"12", "0", "-5", "15,12,abc, 18"})
	if len(got) != 3 || got[0] != 12 || got[1] != 15 || got[2] != 18 {
		t.Fatalf("parseVNodeIDs = %v, want [12 15 18]", got)
	}

	app := &core.App{}
	var getNode fsLib.GetNodeFunc = func(_ context.Context, id int64) (fsLib.NodeInfo, bool, error) {
		if id == 12 {
			return fsLib.NodeInfo{ID: 12, Name: "spec.pdf", SlashPath: "/docs/spec.pdf"}, true, nil
		}
		return fsLib.NodeInfo{}, false, nil
	}
	app.SetItem(getNode, "filesystem", "services", "get_node")

	encoded := attachmentItemsJSON(context.Background(), app, []int64{12, 99})
	want := `[{"Key":12,"Value":"/docs/spec.pdf"},{"Key":99,"Value":"#99"}]`
	if encoded != want {
		t.Fatalf("attachmentItemsJSON = %s, want %s", encoded, want)
	}
}
