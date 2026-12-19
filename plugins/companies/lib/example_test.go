package lib_test

import (
	"fmt"

	"github.com/lariv-in/lariv/core"
	companieslib "github.com/lariv-in/lariv/plugins/companies/lib"
)

func ExampleParseState() {
	blank, err := companieslib.ParseState("   ")
	fmt.Println("blank:", blank, err)

	for _, raw := range []string{"07", "Karnataka", "odisha", "27 — MAHARASHTRA"} {
		code, err := companieslib.ParseState(raw)
		fmt.Printf("%q -> %q (%v)\n", raw, *code, err)
	}

	_, err = companieslib.ParseState("Atlantis")
	fmt.Println("unknown:", err)
	// Output:
	// blank: <nil> <nil>
	// "07" -> "7" (<nil>)
	// "Karnataka" -> "29" (<nil>)
	// "odisha" -> "21" (<nil>)
	// "27 — MAHARASHTRA" -> "27" (<nil>)
	// unknown: select a state from the list
}

func ExampleStateWithCode() {
	fmt.Println(companieslib.StateWithCode("Karnataka", ""))
	fmt.Println(companieslib.StateWithCode("07", ""))
	fmt.Println(companieslib.StateWithCode("odisha", ""))
	fmt.Println(companieslib.StateWithCode("Custom Place", "27ABCDE1234F1Z5"))
	fmt.Println(companieslib.StateWithCode("Custom Place", "not-a-gstin"))
	// Output:
	// 29 — KARNATAKA
	// 7 — DELHI
	// 21 — ORISSA
	// Custom Place (27)
	// Custom Place
}

func ExampleGSTStateCode() {
	for _, raw := range []string{"Karnataka", "7", "27ABCDE1234F1Z5", "25ABCDE1234F1Z5", ""} {
		code, ok := companieslib.GSTStateCode(raw)
		fmt.Printf("%q -> (%q, %v)\n", raw, code, ok)
	}
	// Output:
	// "Karnataka" -> ("29", true)
	// "7" -> ("07", true)
	// "27ABCDE1234F1Z5" -> ("27", true)
	// "25ABCDE1234F1Z5" -> ("25", true)
	// "" -> ("", false)
}

func ExampleDropdownValue() {
	fmt.Println(companieslib.DropdownValue(" maharashtra "))
	fmt.Println(companieslib.DropdownValue("Custom"))
	// Output:
	// 27
	// Custom
}

func ExampleCompany_FormattedAddressForTypst() {
	line1 := "12 MG Road"
	city := "Bengaluru"
	state := "Karnataka"
	c := companieslib.Company{
		AddressLine1: &line1,
		City:         &city,
		State:        &state,
	}
	fmt.Println(c.FormattedAddressForTypst())
	// Output:
	// 12 MG Road \ Bengaluru \ 29 — KARNATAKA
}

func ExampleSeedExtensions() {
	app := &core.App{}
	companieslib.SeedExtensions(app)

	hooks, ok := app.GetItem[*map[string]any]("companies", "after_create")
	fmt.Println("seeded:", ok && hooks != nil, "len:", len(*hooks))
	// Output:
	// seeded: true len: 0
}
