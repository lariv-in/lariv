package lib

import (
	"net/http"
	"strings"

	"github.com/lariv-in/lariv/core"
	webcomponents "github.com/lariv-in/lariv/plugins/web_components/lib"
)

func fileSelectedColumns() []webcomponents.SelectedColumn {
	cols := make([]webcomponents.SelectedColumn, len(fsColumnSpecs))
	for i, s := range fsColumnSpecs {
		cols[i] = webcomponents.SelectedColumn{Key: s.Key, Label: s.Label, Sortable: true}
	}
	return cols
}

func fsSortSpecFromSelected(sort string) string {
	if sort == "" {
		return "Name ASC"
	}
	dir := "ASC"
	key := sort
	if strings.HasPrefix(sort, "-") {
		dir = "DESC"
		key = strings.TrimPrefix(sort, "-")
	}
	switch key {
	case "name":
		return "Name " + dir
	case "kind":
		return "Kind " + dir
	case "size":
		return "Size " + dir
	case "owner":
		return "Owner " + dir
	case "modified":
		return "Modified " + dir
	default:
		return "Name ASC"
	}
}

// fileSelectedPage renders one page of the files selected in a many-to-many file input, as a table.
// The input sends the selected ids with every sort, page or page-size change.
//
// A file the actor may not view stays in the selection, since the input still holds its id, but it
// is listed by id only, without its metadata.
func fileSelectedPage(app *core.App, w http.ResponseWriter, r *http.Request) {
	d, ok := loadDeps(app, w, r)
	if !ok {
		return
	}
	cols := fileSelectedColumns()
	q := webcomponents.ParseSelectedLines(r, cols)
	nodes := make([]Node, 0, len(q.IDs))
	authorized := make(map[int64]bool, len(q.IDs))
	for _, id := range q.Int64IDs() {
		n, found, err := GetNode(r.Context(), d.model, d.pool, id)
		if err != nil {
			d.fail(w, r, err)
			return
		}
		if found && AuthorizeView(n, d.actor) == nil {
			nodes = append(nodes, n)
			authorized[id] = true
		} else {
			nodes = append(nodes, Node{ID: id, Path: "#" + itoa64(id)})
		}
	}

	d.sortNodes(r.Context(), nodes, fsSortSpecFromSelected(q.Sort))

	total := int64(len(nodes))
	page := min(q.Page, webcomponents.PageCount(total, q.PageSize))
	start := min((page-1)*q.PageSize, len(nodes))
	end := min(start+q.PageSize, len(nodes))
	slice := nodes[start:end]

	built, err := d.buildRows(r.Context(), slice, nil, nil)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	rows := make([]webcomponents.SelectedRow, 0, len(built))
	for _, row := range built {
		if !authorized[row.ID] {
			rows = append(rows, webcomponents.SelectedRow{
				Key:   row.IDText,
				Cells: []string{"#" + row.IDText, "", "", "", ""},
			})
			continue
		}
		rows = append(rows, webcomponents.SelectedRow{
			Key:   row.IDText,
			Cells: []string{row.Name, row.Kind, row.Size, row.Owner, row.Modified},
		})
	}
	action, err := routePath(app, nameFileSelected)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	webcomponents.WriteSelectedLines(app, w, r, webcomponents.SelectedLinesView{
		ID:           q.For,
		Action:       action,
		Columns:      cols,
		ColumnsQuery: q.Columns,
		Rows:         rows,
		Sort:         q.Sort,
		Page:         page,
		PageSize:     q.PageSize,
		Total:        total,
		Empty:        "No files selected.",
		ReadOnly:     q.ReadOnly,
	})
}
