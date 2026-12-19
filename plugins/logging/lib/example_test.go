package lib_test

import (
	"encoding/json"
	"fmt"

	"github.com/lariv-in/lariv/core"
	logginglib "github.com/lariv-in/lariv/plugins/logging/lib"
)

func ExampleSetAllowedRoles() {
	app := &core.App{}
	roles := []string{"auditor", "admin"}
	logginglib.SetAllowedRoles(app, roles)
	roles[0] = "mutated" // SetAllowedRoles clones the slice

	stored, _ := app.GetItem[[]string]("logging", "allowed_roles")
	fmt.Println("allowed:", stored)
	// Output:
	// allowed: [auditor admin]
}

func ExampleLogDescriptionSides() {
	left, right := logginglib.LogDescriptionSides(string(logginglib.KindCreate), json.RawMessage(`{"name":"Ada"}`))
	fmt.Printf("create: %s -> %s\n", left, right)

	left, right = logginglib.LogDescriptionSides(string(logginglib.KindUpdate), json.RawMessage(`{"name":{"from":"Ada","to":"Grace"}}`))
	fmt.Printf("update v2: %s -> %s\n", left, right)

	left, right = logginglib.LogDescriptionSides(string(logginglib.KindUpdate), json.RawMessage(`{"before":{"name":"Ada"},"after":{"name":"Grace"}}`))
	fmt.Printf("update v1: %s -> %s\n", left, right)

	left, right = logginglib.LogDescriptionSides(string(logginglib.KindDelete), json.RawMessage(`{"name":"Grace"}`))
	fmt.Printf("delete: %s -> %s\n", left, right)

	_, escaped := logginglib.LogDescriptionSides(string(logginglib.KindCreate), json.RawMessage(`{"note":"</script>"}`))
	fmt.Printf("escaped: %s\n", escaped)
	// Output:
	// create: null -> {"name":"Ada"}
	// update v2: {"name":"Ada"} -> {"name":"Grace"}
	// update v1: {"name":"Ada"} -> {"name":"Grace"}
	// delete: {"name":"Grace"} -> null
	// escaped: {"note":"\u003c/script\u003e"}
}

func ExampleNormalizeSort() {
	for _, raw := range []string{"", "SchemaName", "TableName DESC", "LogKind", "unknown"} {
		fmt.Printf("%q -> %q\n", raw, logginglib.NormalizeSort(raw))
	}
	// Output:
	// "" -> "CreatedAt DESC"
	// "SchemaName" -> "SchemaName ASC"
	// "TableName DESC" -> "TableName DESC"
	// "LogKind" -> "LogKind ASC"
	// "unknown" -> "CreatedAt DESC"
}
