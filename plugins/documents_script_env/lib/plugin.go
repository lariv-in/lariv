// Package lib implements the lariv.documents_script_env plugin, which registers
// document, document-tag, and document-template CRUD/search bindings (plus HTML
// rendering via get_document_html) and HITL-gated delete
// bindings in lariv.script_env.
//
// Bus keys read during Install (optional; skipped if absent or nil):
//
//	script_env.services.register_contextual  scriptenv.RegisterContextualFunc  (from lariv.script_env)
//	script_env.services.register_hitl        scriptenv.RegisterHITLFunc        (from lariv.script_env)
//
// Bus keys read when a binding is invoked:
//
//	documents.services.create_document           documents.CreateDocumentFunc          (from lariv.documents)
//	documents.services.update_document           documents.UpdateDocumentFunc          (from lariv.documents)
//	documents.services.get_document              documents.GetDocumentFunc             (from lariv.documents)
//	documents.services.search_documents          documents.SearchDocumentsFunc         (from lariv.documents)
//	documents.services.delete_document           documents.DeleteDocumentFunc          (from lariv.documents)
//	documents.services.create_document_tag       documents.CreateDocumentTagFunc       (from lariv.documents)
//	documents.services.update_document_tag       documents.UpdateDocumentTagFunc       (from lariv.documents)
//	documents.services.get_document_tag          documents.GetDocumentTagFunc          (from lariv.documents)
//	documents.services.search_document_tags      documents.SearchDocumentTagsFunc      (from lariv.documents)
//	documents.services.delete_document_tag       documents.DeleteDocumentTagFunc       (from lariv.documents)
//	documents.services.create_document_template  documents.CreateDocumentTemplateFunc  (from lariv.documents)
//	documents.services.update_document_template  documents.UpdateDocumentTemplateFunc  (from lariv.documents)
//	documents.services.get_document_template     documents.GetDocumentTemplateFunc     (from lariv.documents)
//	documents.services.search_document_templates documents.SearchDocumentTemplatesFunc (from lariv.documents)
//	documents.services.delete_document_template  documents.DeleteDocumentTemplateFunc  (from lariv.documents)
//
// It publishes no bus keys of its own.
package lib

import (
	"github.com/google/uuid"
	"github.com/lariv-in/lariv/core"
	documentslib "github.com/lariv-in/lariv/plugins/documents/lib"
	scriptenvlib "github.com/lariv-in/lariv/plugins/script_env/lib"
)

var (
	// RegisterPhaseMeta identifies the Register phase that installs document script and HITL bindings.
	RegisterPhaseMeta = core.PhaseMeta{
		Name:        "lariv.documents_script_env.register",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("399ce189-2468-49e3-9f80-0a893c8d8a5b"),
		Url:         "https://github.com/lariv-in/lariv/plugins/documents_script_env",
	}
)

// GetPlugin returns the lariv.documents_script_env plugin descriptor, dependencies, and Register phase.
func GetPlugin() core.Plugin {
	return core.Plugin{
		Name:        "lariv.documents_script_env",
		Version:     "v0.0.1",
		Fingerprint: uuid.MustParse("9209e111-4f9b-4137-93f4-cd57479586e8"),
		Url:         "https://github.com/lariv-in/lariv/plugins/documents_script_env",
		Dependencies: []core.PluginMeta{
			{
				Name:        "lariv.html_template",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("69594f49-91ea-45f2-8a28-a11051d81810"),
				Url:         "https://github.com/lariv-in/lariv/plugins/html_template",
			},
			{
				Name:        "lariv.documents",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("ab608158-26ad-4680-9dbb-5bccc047e373"),
				Url:         "https://github.com/lariv-in/lariv/plugins/documents",
			},
			{
				Name:        "lariv.script_env",
				Version:     "v0.0.1",
				Fingerprint: uuid.MustParse("78e58945-58c0-41e5-936b-2f3415654750"),
				Url:         "https://github.com/lariv-in/lariv/plugins/script_env",
			},
		},
		Register: []core.Phase{
			{
				PhaseInterface: RegisterPhase{},
				PhaseMeta:      RegisterPhaseMeta,
				Dependencies: []core.PhaseMeta{
					documentslib.RegisterPhaseMeta,
					scriptenvlib.RegisterPhaseMeta,
				},
			},
		},
	}
}
