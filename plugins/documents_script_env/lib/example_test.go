package lib_test

import (
	"context"
	"fmt"

	"github.com/lariv-in/lariv/core"
	documents "github.com/lariv-in/lariv/plugins/documents/lib"
	documentsenv "github.com/lariv-in/lariv/plugins/documents_script_env/lib"
	scriptenv "github.com/lariv-in/lariv/plugins/script_env/lib"
)

func ExampleInstall() {
	app := &core.App{}
	_ = scriptenv.Install(app)

	tmplID := int64(3)
	app.SetItem(documents.CreateDocumentFunc(func(_ context.Context, input documents.DocumentWrite) (documents.Document, error) {
		return documents.Document{
			ID:             7,
			DocumentNumber: "DOC-7",
			Name:           input.Name,
			Content:        input.Content,
			LuaScript:      input.LuaScript,
			TemplateID:     input.TemplateID,
		}, nil
	}), "documents", "services", "create_document")
	app.SetItem(documents.GetDocumentFunc(func(_ context.Context, id int64) (documents.Document, error) {
		return documents.Document{
			ID:             id,
			DocumentNumber: "DOC-7",
			Name:           "Proposal",
			Content:        "# Hello {{.target}}",
			LuaScript:      `return { target = "World" }`,
			TemplateID:     &tmplID,
		}, nil
	}), "documents", "services", "get_document")
	app.SetItem(documents.GetDocumentTemplateFunc(func(_ context.Context, id int64) (documents.DocumentTemplate, error) {
		return documents.DocumentTemplate{
			ID:           id,
			HTMLTemplate: `<article>{{.Content}}</article>`,
		}, nil
	}), "documents", "services", "get_document_template")
	app.SetItem(documents.DeleteDocumentFunc(func(_ context.Context, id int64) error {
		return nil
	}), "documents", "services", "delete_document")

	_ = documentsenv.Install(app)

	reg, _ := app.GetItem[*scriptenv.Registry]("script_env", "registry")
	res, err := scriptenv.Run(
		scriptenv.Ctx{Context: context.Background(), App: app},
		reg,
		`local id = lariv.create_document({ name = "Proposal", template_id = 3 })
		 return lariv.get_document_html({ id = id })`,
		scriptenv.DefaultLimits,
	)
	fmt.Println("html:", res, "err:", err)

	for _, b := range scriptenv.ListHITLBindings(app) {
		if b.Name == "delete_document" {
			out, err := b.Run(context.Background(), app, nil, []any{map[string]any{"id": int64(7)}})
			fmt.Println("hitl:", out, "err:", err)
		}
	}
	// Output:
	// html: <article><h1 id="hello-world">Hello World</h1>
	// </article> err: <nil>
	// hitl: map[deleted:true id:7] err: <nil>
}
