package lib_test

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/lariv-in/lariv/core"
	docslib "github.com/lariv-in/lariv/plugins/documents/lib"
	userslib "github.com/lariv-in/lariv/plugins/users/lib"
)

func ExamplePermissions_Allows() {
	ownerID := int64(42)
	role := "editors"
	access := docslib.Access{
		OwnerID:     &ownerID,
		Role:        &role,
		Permissions: docslib.DefaultNew(), // owner rwx, role r--
	}

	owner := userslib.Actor{UserID: 42, Role: "editors"}
	peer := userslib.Actor{UserID: 7, Role: "editors"}
	other := userslib.Actor{UserID: 99, Role: "viewers"}
	super := userslib.Actor{UserID: 1, Superuser: true}

	fmt.Println("summary:", access.Permissions.Summary())
	fmt.Println("owner write:", access.Allows(docslib.RightWrite, owner))
	fmt.Println("peer read:", access.Allows(docslib.RightRead, peer))
	fmt.Println("peer write:", access.Allows(docslib.RightWrite, peer))
	fmt.Println("other read:", access.Allows(docslib.RightRead, other))
	fmt.Println("superuser write:", access.Allows(docslib.RightWrite, super))

	// Output:
	// summary: user rwx | role r-- | other --- | all ---
	// owner write: true
	// peer read: true
	// peer write: false
	// other read: false
	// superuser write: true
}

func ExampleFormatTagColor() {
	fmt.Println(docslib.FormatTagColor(0x006366f1))
	fmt.Println(docslib.FormatTagColor(0x0000ff00))

	// Output:
	// #6366f1
	// #00ff00
}

func ExampleRenderDocumentHTML() {
	issued := time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)
	doc := docslib.Document{
		DocumentNumber: "INV-26-27-1",
		Name:           "Quarterly Report",
		RevisionNumber: "2",
		IssuedDate:     &issued,
		LuaScript:      `return { client = "Acme", total = 1500 }`,
		Content:        "Prepared for **{{.client}}**: ${{.total}}.",
	}
	tmpl := `<article><h1>{{.Name}} ({{.DocumentNumber}}, Rev {{.RevisionNumber}})</h1><time>{{.IssuedDate}}</time>{{.Content}}</article>`

	html, err := docslib.RenderDocumentHTML(context.Background(), &core.App{}, doc, tmpl)
	fmt.Println("err:", err)
	fmt.Println(strings.TrimSpace(html))

	// Output:
	// err: <nil>
	// <article><h1>Quarterly Report (INV-26-27-1, Rev 2)</h1><time>2026-04-15</time><p>Prepared for <strong>Acme</strong>: $1500.</p>
	// </article>
}

func ExampleBuildLuaTooltip() {
	app := &core.App{}
	_ = docslib.RegisterLuaTooltipPatch(app, "20_second", func(_ context.Context, _ *core.App, current string) string {
		return current + "\nExtra: company"
	})
	_ = docslib.RegisterLuaTooltipPatch(app, "10_first", func(_ context.Context, _ *core.App, current string) string {
		return current + "\nExtra: invoice"
	})

	tip := docslib.BuildLuaTooltip(context.Background(), app)
	lines := strings.Split(tip, "\n")
	fmt.Println(lines[len(lines)-2])
	fmt.Println(lines[len(lines)-1])

	// Output:
	// Extra: invoice
	// Extra: company
}

func ExampleSetDefaultHTMLTemplate() {
	app := &core.App{}
	fmt.Println("before matches builtin:", docslib.DefaultHTMLTemplateForApp(app) == docslib.DefaultHTMLTemplate)

	docslib.SetDefaultHTMLTemplate(app, `<main>{{.Content}}</main>`)
	fmt.Println("after:", docslib.DefaultHTMLTemplateForApp(app))

	// Output:
	// before matches builtin: true
	// after: <main>{{.Content}}</main>
}
