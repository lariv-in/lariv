package lib

import (
	"context"
	"reflect"
	"slices"
	"testing"
)

func TestSlashPathRoundTrip(t *testing.T) {
	cases := []string{
		"/index.html",
		"/website/pages/about-us.html",
		"/assets/hero image_1.png",
	}
	for _, want := range cases {
		ltree, err := encodeSlashPath(want)
		if err != nil {
			t.Fatalf("encodeSlashPath(%q): %v", want, err)
		}
		got := decodeSlashPath(ltree)
		if got != want {
			t.Fatalf("roundtrip(%q): got %q via %q", want, got, ltree)
		}
	}
	if got, err := encodeSlashPath("/"); err != nil || got != "" {
		t.Fatalf("encodeSlashPath(/): got %q, %v", got, err)
	}
	if _, err := encodeSlashPath("/../secret"); err == nil {
		t.Fatal("expected .. segment to fail")
	}
}

func TestServicesPublishedOnBus(t *testing.T) {
	app := newTestApp(t)

	if fn, ok := app.GetItem[GetNodeFunc]("filesystem", "services", "get_node"); !ok || fn == nil {
		t.Fatal("filesystem.services.get_node missing or wrong type")
	}
	if fn, ok := app.GetItem[GetNodeByPathFunc]("filesystem", "services", "get_by_path"); !ok || fn == nil {
		t.Fatal("filesystem.services.get_by_path missing or wrong type")
	}
	if fn, ok := app.GetItem[OpenNodeFunc]("filesystem", "services", "open_node"); !ok || fn == nil {
		t.Fatal("filesystem.services.open_node missing or wrong type")
	}
	if fn, ok := app.GetItem[ReplaceContentFunc]("filesystem", "services", "replace_content"); !ok || fn == nil {
		t.Fatal("filesystem.services.replace_content missing or wrong type")
	}
	if fn, ok := app.GetItem[CreateFileAtFunc]("filesystem", "services", "create_file_at"); !ok || fn == nil {
		t.Fatal("filesystem.services.create_file_at missing or wrong type")
	}
	if fn, ok := app.GetItem[GetStoreFunc]("filesystem", "services", "get_store"); !ok || fn == nil {
		t.Fatal("filesystem.services.get_store missing or wrong type")
	}
	if fn, ok := app.GetItem[NotifyChangeFunc]("filesystem", "services", "notify_change"); !ok || fn == nil {
		t.Fatal("filesystem.services.notify_change missing or wrong type")
	}
	if fn, ok := app.GetItem[EncodeLabelFunc]("filesystem", "services", "encode_label"); !ok || fn == nil {
		t.Fatal("filesystem.services.encode_label missing or wrong type")
	}
	if fn, ok := app.GetItem[DecodeLabelFunc]("filesystem", "services", "decode_label"); !ok || fn == nil {
		t.Fatal("filesystem.services.decode_label missing or wrong type")
	}
	if fn, ok := app.GetItem[SanitizeNameFunc]("filesystem", "services", "sanitize_name"); !ok || fn == nil {
		t.Fatal("filesystem.services.sanitize_name missing or wrong type")
	}
	if fn, ok := app.GetItem[AuthorizeCreateInFunc]("filesystem", "services", "authorize_create_in"); !ok || fn == nil {
		t.Fatal("filesystem.services.authorize_create_in missing or wrong type")
	}
	if fn, ok := app.GetItem[AuthorizeChangeFunc]("filesystem", "services", "authorize_change"); !ok || fn == nil {
		t.Fatal("filesystem.services.authorize_change missing or wrong type")
	}
	if fn, ok := app.GetItem[FolderSidebarFunc]("filesystem", "services", "folder_sidebar"); !ok || fn == nil {
		t.Fatal("filesystem.services.folder_sidebar missing or wrong type")
	}
	if fn, ok := app.GetItem[FolderCrumbsFunc]("filesystem", "services", "folder_crumbs"); !ok || fn == nil {
		t.Fatal("filesystem.services.folder_crumbs missing or wrong type")
	}

	var order []string
	app.SetItem(OnNodeChangeFunc(func(_ context.Context, ev NodeChangeEvent) {
		order = append(order, "b:"+ev.NodeIDString())
	}), "filesystem", "on_change", "b")
	app.SetItem(OnNodeChangeFunc(func(_ context.Context, ev NodeChangeEvent) {
		order = append(order, "a:"+ev.NodeIDString())
	}), "filesystem", "on_change", "a")

	notifyNodeChange(app, context.Background(), NodeChangeEvent{NodeID: 42, Subtree: false})
	want := []string{"a:42", "b:42"}
	if !slices.Equal(order, want) {
		t.Fatalf("on_change order = %v, want %v", order, want)
	}
	_ = reflect.TypeFor[NodeInfo]()
}

func (e NodeChangeEvent) NodeIDString() string {
	return itoa64(e.NodeID)
}
