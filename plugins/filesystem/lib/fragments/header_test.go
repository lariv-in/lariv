package fragments

import (
	"strings"
	"testing"
)

// The detail header shows icon buttons for download, edit, move, and permissions, and no delete.
func TestDetailHeaderUsesIconButtons(t *testing.T) {
	t.Parallel()
	markup := renderString(t, DetailPage(DetailView{
		Name: "notes.txt", Kind: "File", DownloadHref: "/fs/2/download", EditHref: "/fs/2/edit",
		MoveHref: "/fs/2/move", PermissionsHref: "/fs/2/permissions", DeleteHref: "/fs/2/delete",
	}))
	for _, want := range []string{
		`icon="download" aria-label="Download"`,
		`icon="pencil" aria-label="Edit"`,
		`icon="arrows-move" aria-label="Move"`,
		`icon="shield-lock" aria-label="Permissions"`,
	} {
		if !strings.Contains(markup, want) {
			t.Errorf("detail header missing icon button %s: %s", want, markup)
		}
	}
	// The text labels are gone. The leading space keeps aria-label from matching.
	for _, gone := range []string{` label="Download"`, ` label="Edit"`, ` label="Move"`, ` label="Permissions"`} {
		if strings.Contains(markup, gone) {
			t.Errorf("detail header still has a text button %s: %s", gone, markup)
		}
	}
	if strings.Contains(markup, `href="/fs/2/delete"`) {
		t.Errorf("detail header still has the delete button: %s", markup)
	}
}

// The edit form carries the delete button beside its actions.
func TestNodeFormShowsDeleteWhenLinked(t *testing.T) {
	t.Parallel()
	markup := renderString(t, NodeForm(FormView{
		Title: "Edit", Action: "/fs/2/edit", Submit: "Save", Cancel: "/fs/2",
		ShowName: true, Name: "notes.txt", DeleteHref: "/fs/2/delete",
	}))
	want := `<lariv-button-modal href="/fs/2/delete" label="Delete" variant="error"`
	if !strings.Contains(markup, want) {
		t.Errorf("edit form missing delete button %s: %s", want, markup)
	}
}

// Without a delete link, the edit form has no delete button.
func TestNodeFormOmitsDeleteWithoutLink(t *testing.T) {
	t.Parallel()
	markup := renderString(t, NodeForm(FormView{
		Title: "Move", Action: "/fs/move", Submit: "Move", Cancel: "/fs/2", ShowMove: true,
	}))
	if strings.Contains(markup, `label="Delete"`) {
		t.Errorf("form without a delete link shows delete: %s", markup)
	}
}
