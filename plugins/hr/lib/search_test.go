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

	s, err := NewListSearch(ctx, nil, LeaveSearchModel(), "")
	if err != nil {
		t.Fatal(err)
	}
	if cond, args := s.Condition("l", []any{7}, joined); cond != "" || len(args) != 1 {
		t.Fatalf("empty query: %q %v", cond, args)
	}

	s, _ = NewListSearch(ctx, nil, LeaveSearchModel(), "Sick")
	cond, args := s.Condition("l", []any{7}, joined)
	if args[len(args)-1] != "%sick%" || len(args) != 2 {
		t.Fatalf("plain args %v", args)
	}
	if !strings.Contains(cond, "LOWER(COALESCE(u.name, '')) LIKE $2") ||
		!strings.Contains(cond, "LOWER(COALESCE(l.leave_type::text, '')) LIKE $2") ||
		!strings.Contains(cond, "LOWER(COALESCE(l.reason::text, '')) LIKE $2") {
		t.Fatalf("plain cond must cover name, leave_type and reason: %q", cond)
	}

	s, err = NewListSearch(ctx, nil, LeaveSearchModel(), "leave_type:casual")
	if err != nil || s.Error != "" {
		t.Fatalf("lucene: %v %q", err, s.Error)
	}
	cond, args = s.Condition("l", []any{7}, joined)
	if !strings.HasPrefix(cond, "l.id IN (") || !strings.Contains(cond, "$2") || len(args) < 2 || args[0] != 7 {
		t.Fatalf("lucene cond: %q %v", cond, args)
	}

	s, err = NewListSearch(ctx, nil, LeaveSearchModel(), "bogus:1")
	if err != nil || s.Error == "" {
		t.Fatalf("bad query must set Error, got err=%v error=%q", err, s.Error)
	}
	if cond, _ := s.Condition("l", nil, joined); cond != "FALSE" {
		t.Fatalf("bad query cond %q", cond)
	}
}

func TestListSearchSchemasListEveryColumn(t *testing.T) {
	for name, tc := range map[string]struct {
		model *pgdb.Model
		want  []string
	}{
		"holidays":   {HolidaySearchModel(), []string{"title", "description", "date", "created_at"}},
		"attendance": {AttendanceSearchModel(), []string{"user_id", "started_at", "ended_at", "updated_at"}},
		"leaves":     {LeaveSearchModel(), []string{"leave_type", "reason", "applied_by_id", "date"}},
		"overtime":   {OvertimeSearchModel(), []string{"reason", "start_time", "end_time", "user_id"}},
		"approved":   {ApprovedOvertimeSearchModel(), []string{"approved_at", "approved_by_id", "overtime_application_id"}},
	} {
		schema := pgdb.LuceneSchemaJSON(tc.model)
		for _, w := range tc.want {
			if !strings.Contains(schema, `"`+w+`"`) {
				t.Errorf("%s schema lacks %s: %s", name, w, schema)
			}
		}
	}
}
