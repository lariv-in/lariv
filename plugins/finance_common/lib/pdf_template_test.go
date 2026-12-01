package lib

import (
	"strings"
	"testing"
)

func render(t *testing.T, src string, data map[string]any) (string, error) {
	t.Helper()
	return RenderTypstTemplate("test", src, data, PDFFuncs(PDFFuncOptions{GrandTotalWords: "Rupees Five Only"}))
}

func TestTypstEscaping(t *testing.T) {
	in := "a@b.c <x> #1 [y] *z* _w_ $5 \\ `"
	want := "a\\@b.c \\<x\\> \\#1 \\[y\\] \\*z\\* \\_w\\_ \\$5 \\\\ \\`"
	if got := TypstMarkup(in); got != want {
		t.Fatalf("TypstMarkup = %q, want %q", got, want)
	}
	if got, want := TypstString("say \"hi\"\n\\"), "say \\\"hi\\\"\\n\\\\"; got != want {
		t.Fatalf("TypstString = %q, want %q", got, want)
	}
	// Markup escapes must not leak into a string literal.
	if got := TypstString("#tag"); got != "#tag" {
		t.Fatalf("TypstString escaped markup: %q", got)
	}
}

func TestTemplateDataMakesWholeNumbersInts(t *testing.T) {
	data, err := TemplateData(struct {
		ID    int64   `json:"ID"`
		Price float64 `json:"Price"`
		Rows  []struct {
			N int `json:"N"`
		} `json:"Rows"`
	}{ID: 0, Price: 2.5, Rows: []struct {
		N int `json:"N"`
	}{{N: 3}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := data["ID"].(int64); !ok {
		t.Fatalf("ID is %T, want int64 so a zero id is falsy", data["ID"])
	}
	out, err := render(t, `{{ if .ID }}set{{ else }}unset{{ end }} {{ .Price }} {{ range .Rows }}{{ .N }}{{ end }}`, data)
	if err != nil || out != "unset 2.5 3" {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}

func TestUndefinedNamesAreTestableButNotPrintable(t *testing.T) {
	data := map[string]any{"A": "x"}
	if out, err := render(t, `{{ if .Missing }}y{{ else }}n{{ end }}`, data); err != nil || out != "n" {
		t.Fatalf("testing an undefined name: out = %q, err = %v", out, err)
	}
	if _, err := render(t, `{{ .Missing }}`, data); err == nil {
		t.Fatal("printing an undefined name must fail")
	}
}

func TestJinjaStatementsAreRejectedUpFront(t *testing.T) {
	for _, src := range []string{`{% if a %}x{% endif %}`, `{# note #}text`} {
		_, err := render(t, src, map[string]any{})
		if err == nil || !strings.Contains(err.Error(), "jinja_to_gotemplate.py") {
			t.Fatalf("%q: got %v", src, err)
		}
	}
}

func TestJinjaHelpers(t *testing.T) {
	data := map[string]any{
		"S":     "202600042",
		"N":     int64(5),
		"Items": []any{"a", "b", "c"},
		"Empty": "",
	}
	cases := map[string]string{
		`{{ jslice .S nil 4 }}`:            "2026",
		`{{ jslice .S 4 nil }}`:            "00042",
		`{{ jslice .S -2 nil }}`:           "42",
		`{{ jslice .Items 1 nil }}`:        "[b c]",
		`{{ jif .Empty "yes" "no" }}`:      "no",
		`{{ jif .S "yes" "no" }}`:          "yes",
		`{{ format "%05d" .N }}`:           "00005",
		`{{ jeq .N 5 }}`:                   "true",
		`{{ jeq .S "x" }}`:                 "false",
		`{{ jne .Missing "x" }}`:           "true",
		`{{ jin "b" .Items }}`:             "true",
		`{{ jin "z" .Items }}`:             "false",
		`{{ jlen .Items }}`:                "3",
		`{{ jadd .N 1 }}`:                  "6",
		`{{ jgt (jlen .Items) 2 }}`:        "true",
		`{{ default .Empty "fallback" }}`:  "fallback",
		`{{ join .Items ", " }}`:           "a, b, c",
		`{{ replace "a@b" "@" "\\@" }}`:    `a\@b`,
		`{{ upper "ab" }}{{ lower "CD" }}`: "ABcd",
		`{{ typst "a<b" }}`:                `a\<b`,
		`{{ typstStr "say \"x\"" }}`:       `say \"x\"`,
		`{{ num2words 21 }}`:               "Twenty One",
		`{{ purchaseGrandTotalWords }}`:    "Rupees Five Only",
		`{{ invoiceGrandTotalWords }}`:     "Rupees Five Only",
	}
	for src, want := range cases {
		got, err := render(t, src, data)
		if err != nil || got != want {
			t.Errorf("%s = %q (err %v), want %q", src, got, err, want)
		}
	}
}

func TestPDFAssetsJSON(t *testing.T) {
	var a PDFAssets
	if a.JSON() != "" {
		t.Fatal("empty assets must serialize to an empty string")
	}
	a.Add("logo.png", []byte("png"))
	if got, want := a.JSON(), `{"logo.png":"cG5n"}`; got != want {
		t.Fatalf("JSON = %s, want %s", got, want)
	}
}

func TestSanitizers(t *testing.T) {
	data := map[string]any{
		"Customer":       map[string]any{"Email": `a_b@x.com`},
		"CurrencySymbol": "$",
	}
	SanitizePartyEmail(data, "Customer")
	SanitizeCurrencySymbol(data)
	customer := data["Customer"].(map[string]any)
	if customer["Email"] != `a\_b\@x.com` || customer["EmailHref"] != "a_b@x.com" {
		t.Fatalf("customer = %v", customer)
	}
	if data["CurrencySymbol"] != `\$` {
		t.Fatalf("CurrencySymbol = %v", data["CurrencySymbol"])
	}
}
