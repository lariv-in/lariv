package lib

import (
	"context"
	"net/http"
	"regexp"
	"strings"

	"github.com/lariv-in/lariv/core"
	"github.com/lariv-in/lariv/plugins/filesystem/lib/fragments"
)

// pickKind is what a picker offers: folders, files, or any node.
type pickKind int

const (
	pickFolders pickKind = iota
	pickFiles
	pickAny
)

// pickerLimit caps the rows in one picker.
const pickerLimit = 500

var forIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func (k pickKind) accepts(n Node) bool {
	switch k {
	case pickFolders:
		return n.IsDirectory
	case pickFiles:
		return !n.IsDirectory
	default:
		return true
	}
}

// pickerHandler serves a picker fragment. It lists every node under the path's folder (or the
// whole filesystem), flattened to paths, so a nested folder can be chosen in one step. The
// "exclude" query drops a node and its subtree, which keeps a folder from moving into itself.
func pickerHandler(kind pickKind) handlerFunc {
	return func(app *core.App, w http.ResponseWriter, r *http.Request) {
		d, ok := loadDeps(app, w, r)
		if !ok {
			return
		}
		ctx := r.Context()
		scope, err := d.parentFromPath(ctx, r)
		if err != nil {
			d.fail(w, r, err)
			return
		}
		var excluded *Node
		if raw := r.URL.Query().Get("exclude"); raw != "" {
			ex, err := d.parentFromID(ctx, raw)
			if err != nil {
				d.fail(w, r, err)
				return
			}
			excluded = ex
		}
		nodes, err := pickerNodes(ctx, d, scope)
		if err != nil {
			d.fail(w, r, err)
			return
		}
		rows, err := pickerRows(d, nodes, kind, excluded)
		if err != nil {
			d.fail(w, r, err)
			return
		}
		view := fragments.PickerView{
			ForID:    pickerForID(r.URL.Query().Get("for")),
			Title:    pickerTitle(kind),
			Root:     kind != pickFiles,
			RootName: "Filesystem root",
			Rows:     rows,
			Empty:    "Nothing to choose here.",
		}
		renderPage(app, w, r, http.StatusOK, fragments.Page{
			Title: view.Title,
			Main:  fragments.PickerPage(view),
		})
	}
}

// pickerNodes loads the candidates: the subtree under scope, or every node when scope is nil.
func pickerNodes(ctx context.Context, d deps, scope *Node) ([]Node, error) {
	if scope == nil {
		return AllNodes(ctx, d.model, d.pool)
	}
	return Descendants(ctx, d.model, d.pool, *scope)
}

// pickerRows keeps the nodes the viewer can see, of the kind the picker offers.
func pickerRows(d deps, nodes []Node, kind pickKind, excluded *Node) ([]fragments.PickRow, error) {
	var rows []fragments.PickRow
	for _, n := range nodes {
		if !kind.accepts(n) || AuthorizeView(n, d.actor) != nil {
			continue
		}
		if excluded != nil && (n.Path == excluded.Path || strings.HasPrefix(n.Path, excluded.Path+".")) {
			continue
		}
		label, err := pathSuffix(n.Path, 0)
		if err != nil {
			return nil, err
		}
		rows = append(rows, fragments.PickRow{IDText: itoa64(n.ID), Name: label, Display: label})
		if len(rows) >= pickerLimit {
			break
		}
	}
	return rows, nil
}

func pickerTitle(kind pickKind) string {
	switch kind {
	case pickFolders:
		return "Choose a folder"
	case pickFiles:
		return "Choose a file"
	default:
		return "Choose an item"
	}
}

// pickerForID is the foreign-key element id that the picker's rows report to. It is restricted
// to safe characters, so the value can sit in an attribute.
func pickerForID(raw string) string {
	if forIDPattern.MatchString(raw) {
		return raw
	}
	return "destination"
}
