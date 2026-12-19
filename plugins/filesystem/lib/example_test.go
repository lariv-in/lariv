package lib_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/a-h/templ"
	"github.com/lariv-in/lariv/core"
	fslib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
)

func ExampleEncodeLabel() {
	clean := fslib.SanitizeName("  docs/report final.pdf  ")
	label, err := fslib.EncodeLabel(clean)
	path := fslib.JoinPath("docs", label)
	decoded, _ := fslib.DecodeLabel(fslib.LastLabel(path))
	fmt.Println("err:", err)
	fmt.Println("path:", path)
	fmt.Println("parent:", fslib.ParentPath(path))
	fmt.Println("decoded:", decoded)
	// Output:
	// err: <nil>
	// path: docs.report_20final_2epdf
	// parent: docs
	// decoded: report final.pdf
}

func ExamplePermissions_Allows() {
	perms := fslib.UserRead | fslib.UserWrite | fslib.RoleRead | fslib.OtherRead
	owner := userslib.Actor{UserID: 1, Role: "staff"}
	teammate := userslib.Actor{UserID: 2, Role: "staff"}
	stranger := userslib.Actor{UserID: 3}

	fmt.Println("summary:", perms.Summary())
	fmt.Println("owner write:", perms.Allows(fslib.RightWrite, true, true, owner))
	fmt.Println("teammate read:", perms.Allows(fslib.RightRead, false, true, teammate))
	fmt.Println("teammate write:", perms.Allows(fslib.RightWrite, false, true, teammate))
	fmt.Println("stranger read:", perms.Allows(fslib.RightRead, false, false, stranger))
	fmt.Println("owner desc:", perms.Describe().Owner)
	// Output:
	// summary: user rw- | role r-- | other r-- | all ---
	// owner write: true
	// teammate read: true
	// teammate write: false
	// stranger read: true
	// owner desc: Read and Write
}

func ExampleAuthorizeCreateIn() {
	ownerID := int64(7)
	role := "editors"
	root := fslib.Preferences{Permissions: fslib.ForDirectory()}
	folder := fslib.Node{
		ID:          10,
		Path:        "docs",
		IsDirectory: true,
		OwnerID:     &ownerID,
		Role:        &role,
		Permissions: fslib.ForDirectory(),
	}

	owner := userslib.Actor{UserID: 7, Role: "editors"}
	editor := userslib.Actor{UserID: 8, Role: "editors"}
	super := userslib.Actor{UserID: 9, Superuser: true}

	fmt.Println("owner create in folder:", fslib.AuthorizeCreateIn(&folder, root, owner) == nil)
	fmt.Println("editor create in folder:", fslib.AuthorizeCreateIn(&folder, root, editor) == nil)
	fmt.Println("editor view folder:", fslib.AuthorizeView(folder, editor) == nil)
	fmt.Println("super create at root:", fslib.AuthorizeCreateIn(nil, root, super) == nil)
	// Output:
	// owner create in folder: true
	// editor create in folder: false
	// editor view folder: true
	// super create at root: true
}

func ExampleNewLocalFilestore() {
	dir, err := os.MkdirTemp("", "lariv-fs-example-*")
	if err != nil {
		fmt.Println("mkdir err:", err)
		return
	}
	defer os.RemoveAll(dir)

	store, err := fslib.NewLocalFilestore(dir)
	if err != nil {
		fmt.Println("store err:", err)
		return
	}
	ctx := context.Background()
	key, err := store.Save(ctx, strings.NewReader("hello world"), ".txt")
	if err != nil {
		fmt.Println("save err:", err)
		return
	}
	size, _ := store.Size(ctx, key)
	rc, _, _ := store.Open(ctx, key)
	body, _ := io.ReadAll(rc)
	_ = rc.Close()
	_ = store.Delete(ctx, key)
	_, _, afterDelete := store.Open(ctx, key)

	fmt.Println("size:", size)
	fmt.Println("body:", string(body))
	fmt.Println("missing after delete:", errors.Is(afterDelete, fslib.ErrMissingBlob))
	// Output:
	// size: 11
	// body: hello world
	// missing after delete: true
}

func ExampleSidebarItems() {
	app := &core.App{}
	fslib.SeedExtensions(app)

	app.SetItem(fslib.SidebarItem{Key: "z_trash", Order: 10, RootURL: "/trash"}, "filesystem", "sidebar_items", "z_trash")
	app.SetItem(fslib.SidebarItem{Key: "a_shared", Order: 10, RootURL: "/shared"}, "filesystem", "sidebar_items", "a_shared")
	app.SetItem(fslib.SidebarItem{Key: "recent", Order: 1, RootURL: "/recent"}, "filesystem", "sidebar_items", "recent")

	noop := func(*core.App, context.Context, fslib.Node, bool) templ.Component { return nil }
	app.SetItem(fslib.DetailAction{Key: "preview", Order: 2, Render: noop}, "filesystem", "detail_actions", "preview")
	app.SetItem(fslib.DetailAction{Key: "share", Order: 1, Render: noop}, "filesystem", "detail_actions", "share")

	var sidebarKeys, actionKeys []string
	for _, item := range fslib.SidebarItems(app) {
		sidebarKeys = append(sidebarKeys, item.Key)
	}
	for _, act := range fslib.DetailActions(app) {
		actionKeys = append(actionKeys, act.Key)
	}
	fmt.Println("sidebar:", sidebarKeys)
	fmt.Println("urls:", fslib.RootURLs(app))
	fmt.Println("actions:", actionKeys)
	// Output:
	// sidebar: [recent a_shared z_trash]
	// urls: [/recent /shared /trash]
	// actions: [share preview]
}
