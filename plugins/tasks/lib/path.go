package lib

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

func joinPath(parent string, id int64) string {
	label := strconv.FormatInt(id, 10)
	if parent == "" {
		return label
	}
	return parent + "." + label
}

func pathCycles(node, parent string) bool {
	if node == "" || parent == "" {
		return false
	}
	return parent == node || strings.HasPrefix(parent, node+".")
}

func ancestorPaths(path string) []string {
	if path == "" {
		return nil
	}
	parts := strings.Split(path, ".")
	out := make([]string, 0, len(parts))
	for i := 1; i <= len(parts); i++ {
		out = append(out, strings.Join(parts[:i], "."))
	}
	return out
}

// includeAncestors expands ltree paths to include every ancestor prefix, sorted
// numerically by segment so parent rows precede their descendants.
func includeAncestors(paths []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(paths))
	for _, path := range paths {
		for _, ancestor := range ancestorPaths(path) {
			if _, ok := seen[ancestor]; ok {
				continue
			}
			seen[ancestor] = struct{}{}
			out = append(out, ancestor)
		}
	}
	slices.SortFunc(out, comparePath)
	return out
}

// pathAfterDelete strips a deleted node so each direct child becomes a root.
// Child 1.2.3.4 of deleted 1.2 becomes 3.4.
func pathAfterDelete(deleted, child string) (string, bool) {
	prefix := deleted + "."
	if deleted == "" || !strings.HasPrefix(child, prefix) {
		return "", false
	}
	next := strings.TrimPrefix(child, prefix)
	if next == "" {
		return "", false
	}
	return next, true
}

func parentIDFromPath(path string) int64 {
	parts := strings.Split(path, ".")
	if len(parts) < 2 {
		return 0
	}
	id, err := strconv.ParseInt(parts[len(parts)-2], 10, 64)
	if err != nil {
		return 0
	}
	return id
}

func selfIDFromPath(path string) int64 {
	parts := strings.Split(path, ".")
	if len(parts) == 0 {
		return 0
	}
	id, err := strconv.ParseInt(parts[len(parts)-1], 10, 64)
	if err != nil {
		return 0
	}
	return id
}

func pathDepth(path string) int {
	if path == "" {
		return 0
	}
	return strings.Count(path, ".")
}

// comparePath compares dot-separated ltree labels numerically when both sides
// parse as int64 (so "2" sorts before "10"), falling back to lexical order.
func comparePath(a, b string) int {
	as := strings.Split(a, ".")
	bs := strings.Split(b, ".")
	n := min(len(as), len(bs))
	for i := 0; i < n; i++ {
		ai, aerr := strconv.ParseInt(as[i], 10, 64)
		bi, berr := strconv.ParseInt(bs[i], 10, 64)
		if aerr != nil || berr != nil {
			if c := cmp.Compare(as[i], bs[i]); c != 0 {
				return c
			}
			continue
		}
		if c := cmp.Compare(ai, bi); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(as), len(bs))
}
