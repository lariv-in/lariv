package lib

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	pgdb "github.com/lariv-in/lariv/plugins/pgdb/lib"
)

func TestModelColumns(t *testing.T) {
	app := newTestApp(t)
	model, err := Model(app)
	if err != nil {
		t.Fatal(err)
	}
	if model.Schema != "users" || model.Table != "users" {
		t.Fatalf("model path schema=%s table=%s", model.Schema, model.Table)
	}
	want := []string{"id", "created_at", "updated_at", "name", "email", "phone", "role", "password", "password_salt", "timezone", "last_login_time"}
	if len(model.Fields) != len(want) {
		t.Fatalf("fields = %d, want %d", len(model.Fields), len(want))
	}
	for _, name := range want {
		field, ok := model.Field(name)
		if !ok {
			t.Fatalf("missing column %s", name)
		}
		if field.Name() != name {
			t.Fatalf("column %s name = %s", name, field.Name())
		}
	}
	for _, name := range []string{"role_id", "is_superuser", "deleted_at"} {
		if _, ok := model.Field(name); ok {
			t.Fatalf("column %s should not exist", name)
		}
	}
	role, ok := model.Field("role")
	if !ok {
		t.Fatal("role")
	}
	sqlType, err := role.SqlType()
	if err != nil {
		t.Fatal(err)
	}
	if sqlType != "text" {
		t.Fatalf("role sql type = %s", sqlType)
	}
	password, ok := model.Field("password")
	if !ok {
		t.Fatal("password")
	}
	sqlType, err = password.SqlType()
	if err != nil {
		t.Fatal(err)
	}
	if sqlType != "bytea" {
		t.Fatalf("password sql type = %s", sqlType)
	}
}

func TestListQueryUsesLoadedColumnName(t *testing.T) {
	app := newTestApp(t)
	model, err := Model(app)
	if err != nil {
		t.Fatal(err)
	}
	field, ok := model.Field("name")
	if !ok {
		t.Fatal("name")
	}
	if _, ok := field.(*pgdb.Field[string]); !ok {
		t.Fatalf("name field type %T", field)
	}

	sql, args, err := buildListSQL(app, listFilter{Name: "Ada", Page: 2})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sql, `"`+field.Name()+`"`) {
		t.Fatalf("sql does not use the loaded column name: %s", sql)
	}
	if !strings.Contains(sql, `"users"."users"`) {
		t.Fatalf("sql table: %s", sql)
	}
	if !strings.Contains(sql, "ILIKE") || !strings.Contains(sql, "LIMIT $") || !strings.Contains(sql, "OFFSET $") {
		t.Fatalf("sql: %s", sql)
	}
	if len(args) != 3 || args[0] != "%Ada%" || args[1] != 12 || args[2] != 12 {
		t.Fatalf("args = %#v", args)
	}
	if strings.Contains(sql, "deleted_at") || strings.Contains(sql, "role_id") {
		t.Fatalf("sql mentions a dropped column: %s", sql)
	}
}

func TestDeleteAndLoginSQL(t *testing.T) {
	app := newTestApp(t)
	sql, args, err := deleteQuery(app, 4)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sql, "DELETE") || !strings.Contains(sql, `"users"."users"`) || strings.Contains(sql, "deleted_at") {
		t.Fatalf("delete sql: %s", sql)
	}
	if len(args) != 1 || args[0] != int64(4) {
		t.Fatalf("delete args = %#v", args)
	}

	sql, args, err = touchLoginQuery(app, 4)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sql, `"last_login_time"`) || !strings.Contains(sql, "now()") {
		t.Fatalf("login sql: %s", sql)
	}
	if len(args) != 1 || args[0] != int64(4) {
		t.Fatalf("login args = %#v", args)
	}
}

func TestListQueryLuceneFilter(t *testing.T) {
	app := newTestApp(t)
	sql, args, err := buildListSQL(app, listFilter{Query: "name:Ada AND email:*example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sql, `"name"`) || !strings.Contains(sql, `"email"`) || !strings.Contains(sql, "AND") {
		t.Fatalf("lucene sql: %s", sql)
	}
	if first, _ := args[0].(string); len(args) < 3 || !strings.EqualFold(first, "Ada") {
		t.Fatalf("lucene args = %#v", args)
	}

	countSQL, _, err := countQuery(app, listFilter{Query: "name:Ada"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(countSQL, "SELECT count(*) FROM (") {
		t.Fatalf("count sql: %s", countSQL)
	}
}

func TestListQueryLuceneRejectsPrivateColumns(t *testing.T) {
	app := newTestApp(t)
	for _, query := range []string{"password:secret", "password_salt:x", "nope:1"} {
		_, _, err := buildListSQL(app, listFilter{Query: query})
		if !errors.Is(err, errInvalidSearch) {
			t.Fatalf("Query(%q) err = %v, want errInvalidSearch", query, err)
		}
	}
}

func TestSearchSchemaJSON(t *testing.T) {
	app := newTestApp(t)
	model, err := Model(app)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := model.LuceneSchema()
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Fields []struct {
			Name string `json:"name"`
		} `json:"fields"`
	}
	if err := json.Unmarshal([]byte(raw), &schema); err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(schema.Fields))
	for _, f := range schema.Fields {
		got = append(got, f.Name)
	}
	want := "id,created_at,updated_at,name,email,phone,role,timezone,last_login_time"
	if strings.Join(got, ",") != want {
		t.Fatalf("schema fields = %v, want %s", got, want)
	}
}

func TestSortWhitelist(t *testing.T) {
	app := newTestApp(t)
	sql, _, err := buildListSQL(app, listFilter{Sort: "Last login DESC"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sql, `"last_login_time" DESC`) || !strings.Contains(sql, `"id" DESC`) {
		t.Fatalf("last login hidden: %s", sql)
	}

	sql, _, err = buildListSQL(app, listFilter{Sort: "Last login DESC", ShowLastLogin: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sql, `"last_login_time" DESC`) {
		t.Fatalf("last login shown: %s", sql)
	}

	sql, _, err = buildListSQL(app, listFilter{Sort: "Name DESC"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sql, `"name" DESC`) {
		t.Fatalf("name sort: %s", sql)
	}
}

func TestBuildListSQLHonorsPageSize(t *testing.T) {
	app := newTestApp(t)
	_, args, err := buildListSQL(app, listFilter{Page: 3, PageSize: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 2 || args[0] != 50 || args[1] != 100 {
		t.Fatalf("args = %#v", args)
	}
	_, args, err = buildListSQL(app, listFilter{Page: 2, PageSize: 7})
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 2 || args[0] != 12 || args[1] != 12 {
		t.Fatalf("unsupported size should fall back to 12: %#v", args)
	}
}
