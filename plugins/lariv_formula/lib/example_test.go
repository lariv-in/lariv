package lib_test

import (
	"fmt"

	formulalib "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

func ExampleDecimal() {
	a, _ := formulalib.ParseDecimal("12.345")
	b, _ := formulalib.ParseDecimal("0.005")
	sum := a.Add(b)
	quot, _ := sum.Div(formulalib.DecimalFromInt(3))
	fmt.Println("sum:", sum.String())
	fmt.Println("quot:", quot.String())
	fmt.Println("fixed2:", quot.FormatFixed(2))
	fmt.Println("currency:", quot.FormatCurrency("₹", 2))
	// Output:
	// sum: 12.35
	// quot: 4.116667
	// fixed2: 4.12
	// currency: ₹ 4.12
}

func ExampleEvalFormula() {
	schema, _ := formulalib.ParseSchema(`{"length":{"type":"length","accepted_unit":"m"},"rate":{"type":"decimal"}}`)
	if err := formulalib.ValidateFormula("ceil(length * rate)", schema); err != nil {
		fmt.Println("error:", err)
		return
	}
	values, _ := formulalib.ParseValues(`{"length":{"kind":"length","value":"150","unit":"cm"},"rate":{"kind":"decimal","value":200,"unit":"None"}}`)
	got, _ := formulalib.EvalFormula("ceil(length * rate)", schema, values)
	fmt.Println("display:", formulalib.FormatValuesDisplay(values))
	fmt.Println("result:", got.String())
	// Output:
	// display: length: 150 cm, rate: 200
	// result: 300
}
