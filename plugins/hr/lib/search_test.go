package lib

import (
	"context"
	"fmt"
	"strings"
	"testing"

	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func TestListSearchConditions(t *testing.T) {
	ctx := context.Background()
	joined := func(n int) string { return fmt.Sprintf("LOWER(COALESCE(u.name, '')) LIKE $%d", n) }

	s, err := NewListSearch(ctx, nil, AttendanceSearchModel(), "")
	if err != nil {
		t.Fatal(err)
	}
	if cond, args := s.Condition("a", []any{7}, joined); cond != "" || len(args) != 1 {
		t.Fatalf("empty query: %q %v", cond, args)
	}

	s, _ = NewListSearch(ctx, nil, AttendanceSearchModel(), "Alice")
	cond, args := s.Condition("a", []any{7}, joined)
	if args[len(args)-1] != "%alice%" || len(args) != 2 {
		t.Fatalf("plain args %v", args)
	}
	if !strings.Contains(cond, "LOWER(COALESCE(u.name, '')) LIKE $2") {
		t.Fatalf("plain cond must cover joined name: %q", cond)
	}

	s, err = NewListSearch(ctx, nil, AttendanceSearchModel(), "user_id:2")
	if err != nil || s.Error != "" {
		t.Fatalf("lucene: %v %q", err, s.Error)
	}
	cond, args = s.Condition("a", []any{7}, joined)
	if !strings.HasPrefix(cond, "a.id IN (") || !strings.Contains(cond, "$2") || len(args) < 2 || args[0] != 7 {
		t.Fatalf("lucene cond: %q %v", cond, args)
	}

	s, err = NewListSearch(ctx, nil, AttendanceSearchModel(), "bogus:1")
	if err != nil || s.Error == "" {
		t.Fatalf("bad query must set Error, got err=%v error=%q", err, s.Error)
	}
	if cond, _ := s.Condition("a", nil, joined); cond != "FALSE" {
		t.Fatalf("bad query cond %q", cond)
	}
}

func TestListSearchSchemasListEveryColumn(t *testing.T) {
	for name, tc := range map[string]struct {
		model *pgdb.Model
		want  []string
	}{
		"attendance": {AttendanceSearchModel(), []string{"user_id", "started_at", "ended_at", "updated_at"}},
	} {
		schema := pgdb.LuceneSchemaJSON(tc.model)
		for _, w := range tc.want {
			if !strings.Contains(schema, `"`+w+`"`) {
				t.Errorf("%s schema lacks %s: %s", name, w, schema)
			}
		}
	}
}
