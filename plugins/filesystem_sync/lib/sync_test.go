package lib

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/lariv-in/lariv/core"
	fsLib "github.com/lariv-in/lariv/plugins/filesystem/lib"
	usersLib "github.com/lariv-in/lariv/plugins/users/lib"
)

func testSanitize(name string) string {
	parts := strings.FieldsFunc(strings.TrimSpace(name), func(r rune) bool {
		return r == '/' || r == '\\'
	})
	if len(parts) == 0 {
		return ""
	}
	c := parts[len(parts)-1]
	if c == "." || c == ".." {
		return ""
	}
	return c
}

func testEncode(name string) (string, error) {
	if name == "" {
		return "", errors.New("name is required")
	}
	if !utf8.ValidString(name) {
		return "", errors.New("name must be valid UTF-8")
	}
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "_%02x", c)
	}
	return b.String(), nil
}

type memStore struct {
	files map[string][]byte
	open  func(string) error
}

func (m *memStore) Save(_ context.Context, r io.Reader, ext string) (string, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	if m.files == nil {
		m.files = map[string][]byte{}
	}
	key := fmt.Sprintf("blob-%d%s", len(m.files)+1, ext)
	m.files[key] = data
	return key, nil
}

func (m *memStore) Open(_ context.Context, key string) (io.ReadCloser, int64, error) {
	if m.open != nil {
		if err := m.open(key); err != nil {
			return nil, 0, err
		}
	}
	data, ok := m.files[key]
	if !ok {
		return nil, 0, errors.New("missing blob")
	}
	return io.NopCloser(bytes.NewReader(data)), int64(len(data)), nil
}

func (m *memStore) Size(_ context.Context, key string) (int64, error) {
	data, ok := m.files[key]
	if !ok {
		return 0, errors.New("missing blob")
	}
	return int64(len(data)), nil
}

func (m *memStore) Delete(_ context.Context, key string) error {
	delete(m.files, key)
	return nil
}

func TestNormalizeTreeValidation(t *testing.T) {
	t.Parallel()

	order, byPath, err := normalizeTree("root", "", []Entry{
		{
			Name: "docs",
			Kind: KindDirectory,
			Children: []Entry{
				{Name: "a.txt", Kind: KindFile, Content: []byte("hello")},
			},
		},
		{Name: "top.txt", Kind: KindFile, Content: []byte("world")},
	}, testSanitize, testEncode)
	if err != nil {
		t.Fatalf("valid tree failed: %v", err)
	}
	if len(order) != 3 || len(byPath) != 3 {
		t.Fatalf("len(order)=%d len(byPath)=%d, want 3", len(order), len(byPath))
	}
	if order[0].ltreePath != "root.docs" || order[1].ltreePath != "root.docs.a_2etxt" || order[2].ltreePath != "root.top_2etxt" {
		t.Fatalf("unexpected order: %+v", order)
	}

	for name, bad := range map[string][]Entry{
		"empty name": {{Name: "", Kind: KindFile}},
		"dot name":   {{Name: "..", Kind: KindFile}},
		"duplicate file": {
			{Name: "a.txt", Kind: KindFile},
			{Name: "a.txt", Kind: KindFile},
		},
		"nested duplicate": {
			{
				Name: "docs",
				Kind: KindDirectory,
				Children: []Entry{
					{Name: "x.txt", Kind: KindFile},
					{Name: "x.txt", Kind: KindFile},
				},
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, _, err := normalizeTree("", "", bad, testSanitize, testEncode)
			var se *SyncError
			if !errors.As(err, &se) || se.Code != ErrCodeValidation {
				t.Fatalf("%s: got err=%v, want SyncError(ErrCodeValidation)", name, err)
			}
		})
	}
}

func TestPlanDiffMergeSemantics(t *testing.T) {
	t.Parallel()

	existing := []fsLib.Node{
		{ID: 1, Path: "parent.keep_2etxt", IsDirectory: false},
		{ID: 2, Path: "parent.sub", IsDirectory: true},
		{ID: 3, Path: "parent.gone_2etxt", IsDirectory: false},
		{ID: 4, Path: "parent.kindflip_5fdir", IsDirectory: true},
		{ID: 5, Path: "parent.kindflip_5ffile", IsDirectory: false},
		{ID: 6, Path: "parent.oldfolder", IsDirectory: true},
		{ID: 7, Path: "parent.sub.inner_2etxt", IsDirectory: false},
		{ID: 8, Path: "parent.kindflip_5fdir.nested_2etxt", IsDirectory: false},
		{ID: 9, Path: "parent.oldfolder.child_2etxt", IsDirectory: false},
	}

	desired := []Entry{
		{Name: "keep.txt", Kind: KindFile, Content: []byte("new")},
		{
			Name: "sub",
			Kind: KindDirectory,
			Children: []Entry{
				{Name: "inner.txt", Kind: KindFile, Content: []byte("stay")},
				{Name: "added.txt", Kind: KindFile, Content: []byte("add")},
			},
		},
		{Name: "kindflip_dir", Kind: KindFile, Content: []byte("now a file")},
		{
			Name: "kindflip_file",
			Kind: KindDirectory,
			Children: []Entry{
				{Name: "inside.txt", Kind: KindFile, Content: []byte("in")},
			},
		},
		{Name: "fresh.txt", Kind: KindFile, Content: []byte("fresh")},
	}

	order, byPath, err := normalizeTree("parent", "", desired, testSanitize, testEncode)
	if err != nil {
		t.Fatal(err)
	}
	plan := planDiff(existing, order, byPath)

	var delPaths []string
	for _, d := range plan.deletes {
		delPaths = append(delPaths, d.Path)
	}
	wantDels := []string{"parent.gone_2etxt", "parent.kindflip_5fdir", "parent.kindflip_5ffile", "parent.oldfolder"}
	if !slices.Equal(delPaths, wantDels) {
		t.Fatalf("deletes = %v, want %v", delPaths, wantDels)
	}
	if _, ok := plan.keptDirs["parent.sub"]; !ok || len(plan.keptDirs) != 1 {
		t.Fatalf("keptDirs = %v, want only parent.sub", plan.keptDirs)
	}
	if _, ok := plan.fileMatches["parent.keep_2etxt"]; !ok {
		t.Fatalf("expected parent.keep_2etxt in fileMatches")
	}
	if _, ok := plan.fileMatches["parent.sub.inner_2etxt"]; !ok {
		t.Fatalf("expected parent.sub.inner_2etxt in fileMatches")
	}

	var insPaths []string
	for _, ins := range plan.inserts {
		insPaths = append(insPaths, ins.ltreePath)
	}
	wantIns := []string{
		"parent.sub.added_2etxt",
		"parent.kindflip_5fdir",
		"parent.kindflip_5ffile",
		"parent.kindflip_5ffile.inside_2etxt",
		"parent.fresh_2etxt",
	}
	if !slices.Equal(insPaths, wantIns) {
		t.Fatalf("inserts = %v, want %v", insPaths, wantIns)
	}
}

func TestSameContentComparison(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := &memStore{
		files: map[string][]byte{
			"k1": []byte("hello world"),
		},
	}
	size11 := int64(11)
	node := fsLib.Node{ID: 1, FilePath: "k1", SizeBytes: &size11}

	if !sameContent(ctx, store, node, Entry{Name: "a.txt", Kind: KindFile, Content: []byte("hello world")}) {
		t.Fatal("identical bytes should match")
	}
	if sameContent(ctx, store, node, Entry{Name: "a.txt", Kind: KindFile, Content: []byte("hello EARTH")}) {
		t.Fatal("different bytes of same length must not match")
	}

	openCalls := 0
	store.open = func(string) error {
		openCalls++
		return nil
	}
	if sameContent(ctx, store, node, Entry{Name: "a.txt", Kind: KindFile, Content: []byte("short")}) {
		t.Fatal("different size must not match")
	}
	if openCalls != 0 {
		t.Fatalf("size mismatch should skip opening blob, opened %d times", openCalls)
	}

	if sameContent(ctx, store, fsLib.Node{ID: 2, FilePath: "missing"}, Entry{Name: "a.txt", Kind: KindFile, Content: []byte("hello")}) {
		t.Fatal("missing blob should not match")
	}
	if sameContent(ctx, store, fsLib.Node{ID: 3, FilePath: ""}, Entry{Name: "a.txt", Kind: KindFile, Content: nil}) {
		t.Fatal("empty FilePath should not match")
	}
}

func TestInstallPublishesSyncService(t *testing.T) {
	t.Parallel()
	app := &core.App{}
	if err := Install(app); err != nil {
		t.Fatalf("Install: %v", err)
	}
	fn, ok := app.GetItem[SyncDirectoryFunc]("filesystem_sync", "services", "sync_directory")
	if !ok || fn == nil {
		t.Fatal("filesystem_sync.services.sync_directory not published")
	}
}

func TestVerifyChangeAuthChecksUpdatesAndDeletedSubtrees(t *testing.T) {
	t.Parallel()
	existing := []fsLib.Node{
		{ID: 1, Path: "root.dir", IsDirectory: true},
		{ID: 2, Path: "root.dir.secret_2etxt", IsDirectory: false},
		{ID: 3, Path: "root.keep_2etxt", IsDirectory: false},
	}
	denyID2 := func(n fsLib.Node, _ usersLib.Actor) bool { return n.ID != 2 }
	allowAll := func(fsLib.Node, usersLib.Actor) bool { return true }

	if err := verifyChangeAuth(existing, []fsLib.Node{{ID: 1, Path: "root.dir"}}, nil, allowAll, usersLib.Actor{}); err != nil {
		t.Fatalf("allowAll failed: %v", err)
	}
	err := verifyChangeAuth(existing, []fsLib.Node{{ID: 1, Path: "root.dir"}}, nil, denyID2, usersLib.Actor{})
	var se *SyncError
	if !errors.As(err, &se) || se.Code != ErrCodeForbidden {
		t.Fatalf("expected ErrCodeForbidden when deleted descendant is unauthorized, got %v", err)
	}
	err = verifyChangeAuth(existing, nil, []fileMatch{{existing: fsLib.Node{ID: 2}}}, denyID2, usersLib.Actor{})
	if !errors.As(err, &se) || se.Code != ErrCodeForbidden {
		t.Fatalf("expected ErrCodeForbidden when updated file is unauthorized, got %v", err)
	}
}
