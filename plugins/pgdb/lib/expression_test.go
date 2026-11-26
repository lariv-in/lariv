package lib

import (
	"errors"
	"strings"
	"testing"
)

func expressionField(expr string) func(*testField) {
	return func(f *testField) { f.expression = expr }
}

// nodesLike is a stand-in for a table with a name derived from a path column.
func nodesLike() (*Model, *testField, *testField, *testField) {
	id := newField("id", required(), withDefault(0))
	path := newField("path", required())
	name := newField("name", expressionField("filesystem.decode_label(path)"))
	return &Model{Schema: "filesystem", Table: "filesystem_nodes", Fields: []ModelField{id, path, name}}, id, path, name
}

func TestExpressionFieldSelectsItsExpression(t *testing.T) {
	m, _, _, name := nodesLike()

	sql, _ := mustSQL(t, m.Select(name))
	want := `SELECT (filesystem.decode_label(path)) FROM "filesystem"."filesystem_nodes"`
	if sql != want {
		t.Fatalf("select = %q, want %q", sql, want)
	}
}

func TestExpressionFieldInDefaultSelectAndWhere(t *testing.T) {
	m, _, _, name := nodesLike()

	sql, args := mustSQL(t, m.Select().Where(Eq(name, "notes")))
	if !strings.Contains(sql, `SELECT "filesystem"."filesystem_nodes"."id", "filesystem"."filesystem_nodes"."path", (filesystem.decode_label(path)) FROM`) {
		t.Fatalf("default select omits the expression field: %s", sql)
	}
	if !strings.Contains(sql, `WHERE (filesystem.decode_label(path)) = $1`) {
		t.Fatalf("where does not use the expression: %s", sql)
	}
	if len(args) != 1 || args[0] != "notes" {
		t.Fatalf("args = %#v", args)
	}
}

func TestExpressionFieldRejectedOnWrite(t *testing.T) {
	m, id, _, name := nodesLike()

	if _, _, err := m.Insert(FieldValues{Field: name, Value: "x"}).SQL(); !errors.Is(err, ErrExpressionField) {
		t.Errorf("insert: err = %v, want ErrExpressionField", err)
	}
	if _, _, err := m.Update(FieldValues{Field: name, Value: "x"}).Where(Eq(id, 1)).SQL(); !errors.Is(err, ErrExpressionField) {
		t.Errorf("update: err = %v, want ErrExpressionField", err)
	}
}

func TestExpressionFieldSkippedOnInsertDefaults(t *testing.T) {
	m, _, path, _ := nodesLike()

	sql, _, err := m.Insert(FieldValues{Field: path, Value: "a"}).SQL()
	if err != nil {
		t.Fatalf("insert without the expression field: %v", err)
	}
	if strings.Contains(sql, "decode_label") {
		t.Fatalf("insert names the expression field: %s", sql)
	}
}

func TestExpressionFieldRejectedThroughJoin(t *testing.T) {
	name := newField("name", expressionField("decode_label(path)"))
	userID := newField("id", required())
	users := &Model{Table: "users", Fields: []ModelField{userID, name}}

	rel := ManyToOne{ConstraintName: "owner", Remote: users, RemoteField: userID}
	ownerID := newField("owner_id", required(), withConstraints(rel))
	path := newField("path", required())
	nodes := &Model{Table: "nodes", Fields: []ModelField{path, ownerID}}

	joined := nodes.Select(path).Join(ownerID, rel)
	joined.Select(name)
	if _, _, err := joined.SQL(); !errors.Is(err, ErrExpressionJoin) {
		t.Fatalf("joined expression err = %v, want ErrExpressionJoin", err)
	}
}
