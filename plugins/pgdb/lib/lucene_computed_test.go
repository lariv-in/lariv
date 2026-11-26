package lib

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/grindlemire/go-lucene"
)

func computedSizeModel() *Model {
	id := &Field[int64]{Column: "id", HasDef: true}
	size := &Field[BinarySize]{
		Column:   "size",
		Computed: true,
		Compute:  func(_ context.Context, rows []Row) ([]any, error) { return make([]any, len(rows)), nil },
	}
	return &Model{Table: "files", Fields: []ModelField{id, size}, DefaultSearchField: "size"}
}

func TestComputedFieldWithComputeIsOfferedToLucene(t *testing.T) {
	schema, err := computedSizeModel().LuceneSchema()
	if err != nil {
		t.Fatalf("LuceneSchema() error: %v", err)
	}
	if !strings.Contains(schema, `"size"`) {
		t.Fatalf("schema omits computed field with Compute: %s", schema)
	}
}

func TestComputedFieldNeedsQueryOnPlainEvaluate(t *testing.T) {
	if _, err := computedSizeModel().EvaluateLucene("size:>10"); !errors.Is(err, ErrComputedQuery) {
		t.Fatalf("EvaluateLucene size err = %v, want ErrComputedQuery", err)
	}
}

// computedTest decides each comparison in Go. These cases cover the operators a size query uses.
func TestComputedTestComparesValues(t *testing.T) {
	cases := []struct {
		query string
		value any
		want  bool
	}{
		{"size:>10", BinarySize(20), true},
		{"size:>10", BinarySize(5), false},
		{"size:>10", nil, false},
		{"size:>=10", BinarySize(10), true},
		{"size:<2", BinarySize(1), true},
		{"size:<=2", BinarySize(3), false},
		{"size:5", BinarySize(5), true},
		{"size:5", BinarySize(6), false},
		{`size:"1 KiB"`, BinarySize(1024), true},
		{`size:"1 KiB"`, BinarySize(1023), false},
		{"size:[1 TO 10]", BinarySize(10), true},
		{"size:[1 TO 10]", BinarySize(11), false},
		{"size:[1 TO 10]", BinarySize(0), false},
		{"n:>3", int64(4), true},
		{"n:>3", int64(2), false},
		{`name:"Ada"`, "ada", true},
		{`name:"Ada"`, "Grace", false},
	}
	for _, tc := range cases {
		ast, err := lucene.Parse(tc.query)
		if err != nil {
			t.Fatalf("parse %q: %v", tc.query, err)
		}
		test, err := computedTest(ast)
		if err != nil {
			t.Fatalf("computedTest(%q): %v", tc.query, err)
		}
		got, err := test(tc.value)
		if err != nil {
			t.Fatalf("%q on %v: %v", tc.query, tc.value, err)
		}
		if got != tc.want {
			t.Errorf("%q on %v = %v, want %v", tc.query, tc.value, got, tc.want)
		}
	}
}

func TestComputedTestRejectsUnsupportedForms(t *testing.T) {
	for _, query := range []string{"size:f*", "size:/a.*/"} {
		ast, err := lucene.Parse(query)
		if err != nil {
			t.Fatalf("parse %q: %v", query, err)
		}
		if _, err := computedTest(ast); !errors.Is(err, ErrUnsupportedComputed) {
			t.Errorf("computedTest(%q) err = %v, want ErrUnsupportedComputed", query, err)
		}
	}
}
