package lib

import (
	"cmp"
	"net/http"
	"slices"
	"strings"

	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

var fileSelectedColumns = []webcomponents.SelectedColumn{
	{Key: "name", Label: "Name", Sortable: true},
	{Key: "path", Label: "Path", Sortable: true},
}

// fileSelectedPage renders one page of the files selected in a many-to-many file input, as a table.
// The input sends the selected ids with every sort, page or page-size change.
//
// A file the actor may not view stays in the selection, since the input still holds its id, but it
// is listed by id only, without its name or path.
func fileSelectedPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	q := webcomponents.ParseSelectedLines(r, fileSelectedColumns)
	type entry struct {
		id         int64
		name, path string
	}
	entries := make([]entry, 0, len(q.IDs))
	for _, id := range q.Int64IDs() {
		e := entry{id: id, name: "#" + itoa64(id)}
		n, found, err := GetNode(r.Context(), d.model, d.pool, id)
		if err != nil {
			d.fail(w, r, err)
			return
		}
		if found && AuthorizeView(n, d.actor) == nil {
			e.name = n.Name()
			if path, err := pathSuffix(n.Path, 0); err == nil {
				e.path = path
			}
		}
		entries = append(entries, e)
	}

	key, desc := q.SortColumn()
	if key == "" {
		key = "name"
	}
	slices.SortStableFunc(entries, func(a, b entry) int {
		var c int
		if key == "path" {
			c = cmp.Compare(strings.ToLower(a.path), strings.ToLower(b.path))
		} else {
			c = cmp.Compare(strings.ToLower(a.name), strings.ToLower(b.name))
		}
		if c == 0 {
			c = cmp.Compare(a.id, b.id)
		}
		if desc {
			return -c
		}
		return c
	})

	total := int64(len(entries))
	page := min(q.Page, webcomponents.PageCount(total, q.PageSize))
	start := min((page-1)*q.PageSize, len(entries))
	end := min(start+q.PageSize, len(entries))
	rows := make([]webcomponents.SelectedRow, 0, end-start)
	for _, e := range entries[start:end] {
		rows = append(rows, webcomponents.SelectedRow{Key: itoa64(e.id), Cells: []string{e.name, e.path}})
	}
	action, err := routePath(app, nameFileSelected)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	webcomponents.WriteSelectedLines(app, w, r, webcomponents.SelectedLinesView{
		ID:           q.For,
		Action:       action,
		Columns:      fileSelectedColumns,
		ColumnsQuery: q.Columns,
		Rows:         rows,
		Sort:         q.Sort,
		Page:         page,
		PageSize:     q.PageSize,
		Total:        total,
		Empty:        "No files selected.",
	})
}
