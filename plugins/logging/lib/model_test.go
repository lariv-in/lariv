package lib

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/lariv-in/lariv/core"
)

func TestModelLuceneSchemaAndQueries(t *testing.T) {
	app := &core.App{}
	installStubUserModel(app)
	installModel(app)

	m, err := Model(app)
	if err != nil {
		t.Fatalf("Model: %v", err)
	}

	schemaRaw, err := m.LuceneSchema()
	if err != nil {
		t.Fatalf("LuceneSchema: %v", err)
	}
	var schema struct {
		Fields []struct {
			Name string `json:"name"`
		} `json:"fields"`
	}
	if err := json.Unmarshal([]byte(schemaRaw), &schema); err != nil {
		t.Fatalf("unmarshal LuceneSchema: %v", err)
	}
	have := map[string]bool{}
	for _, f := range schema.Fields {
		have[f.Name] = true
	}
	for _, want := range []string{"schema_name", "table_name", "row_id", "log_kind", "user_id", "description", "description_text"} {
		if !have[want] {
			t.Fatalf("LuceneSchema missing %q in %s", want, schemaRaw)
		}
	}

	cases := []struct {
		name      string
		query     string
		wantParts []string
	}{
		{
			name:      "default field table_name",
			query:     "users",
			wantParts: []string{`SELECT t.table_name FROM logging.log_tables t WHERE t.id = table_id`},
		},
		{
			name:      "schema_name and table_name",
			query:     "schema_name:users AND table_name:users",
			wantParts: []string{`SELECT t.schema_name FROM logging.log_tables t WHERE t.id = table_id`, `SELECT t.table_name FROM logging.log_tables t WHERE t.id = table_id`},
		},
		{
			name:      "log_kind and row_id",
			query:     "log_kind:Update AND row_id:42",
			wantParts: []string{`(log_kind::text)`, `"logging"."logs"."row_id"`},
		},
		{
			name:      "description jsonpath",
			query:     "description.after.name:Ada",
			wantParts: []string{`"logging"."logs"."description" @?`},
		},
		{
			name:      "description_text expression",
			query:     "description_text:Ada",
			wantParts: []string{`(description::text)`},
		},
		{
			name:      "user relation",
			query:     "user.name:Ada",
			wantParts: []string{`EXISTS (SELECT "users"."users"."id" FROM "users"."users"`},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pred, err := m.EvaluateLucene(tc.query)
			if err != nil {
				t.Fatalf("EvaluateLucene(%q): %v", tc.query, err)
			}
			sqlText, _, err := m.Select().Where(pred).SQL()
			if err != nil {
				t.Fatalf("Select.SQL: %v", err)
			}
			for _, part := range tc.wantParts {
				if !strings.Contains(sqlText, part) {
					t.Fatalf("SQL %q missing %q", sqlText, part)
				}
			}
		})
	}

	if _, err := m.EvaluateLucene("unknown_field:foo"); err == nil {
		t.Fatal("expected error for unknown lucene field")
	}
}

func TestNormalizeSort(t *testing.T) {
	cases := map[string]string{
		"":                "CreatedAt DESC",
		"  ":              "CreatedAt DESC",
		"CreatedAt DESC":  "CreatedAt DESC",
		"CreatedAt ASC":   "CreatedAt ASC",
		"SchemaName":      "SchemaName ASC",
		"SchemaName ASC":  "SchemaName ASC",
		"SchemaName DESC": "SchemaName DESC",
		"TableName":       "TableName ASC",
		"TableName DESC":  "TableName DESC",
		"LogKind":         "LogKind ASC",
		"LogKind DESC":    "LogKind DESC",
		"bogus":           "CreatedAt DESC",
	}
	for in, want := range cases {
		if got := NormalizeSort(in); got != want {
			t.Fatalf("NormalizeSort(%q) = %q, want %q", in, got, want)
		}
	}
}
