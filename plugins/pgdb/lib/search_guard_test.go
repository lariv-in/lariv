package lib

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestSearchBoxesAreLucene walks every plugin template and fails when a table search box would give
// no autocomplete: an empty schema, or a visible search slot that is not the Lucene input.
func TestSearchBoxesAreLucene(t *testing.T) {
	root := filepath.Join("..", "..")
	searchTag := regexp.MustCompile(`<[a-zA-Z-]+[^<>]*?slot="search"[^<>]*>`)
	var files int
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".templ") {
			return err
		}
		files++
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(src)
		if strings.Contains(text, `schema="{}"`) {
			t.Errorf("%s: lucene search box has an empty schema, so it cannot autocomplete", path)
		}
		for _, tag := range searchTag.FindAllString(text, -1) {
			hidden := strings.Contains(tag, "hidden")
			if !hidden && !strings.HasPrefix(tag, "<lariv-codemirror-singleline") {
				t.Errorf("%s: visible search slot is not a Lucene input: %s", path, tag)
			}
			if strings.HasPrefix(tag, "<lariv-codemirror-singleline") && !strings.Contains(tag, "schema={") {
				t.Errorf("%s: Lucene search input has no schema: %s", path, tag)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files == 0 {
		t.Fatal("no templ files found; the guard walked the wrong directory")
	}
}
