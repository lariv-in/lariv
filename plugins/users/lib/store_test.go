package lib

import (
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
	if !strings.Contains(sql, "ILIKE") || !strings.Contains(sql, "LIMIT 12") || !strings.Contains(sql, "OFFSET 12") {
		t.Fatalf("sql: %s", sql)
	}
	if len(args) != 1 || args[0] != "%Ada%" {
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
