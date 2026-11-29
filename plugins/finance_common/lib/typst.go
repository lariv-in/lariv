package lib

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	formula "github.com/lariv-in/lariv/plugins/lariv_formula/lib"
)

// CompileTypstPDF compiles a Typst document server-side using the typst CLI.
// assets maps relative filenames (e.g. "logo.png") to raw bytes written into the
// temporary compile directory so Typst #image("logo.png") calls resolve safely.
func CompileTypstPDF(ctx context.Context, source string, assets map[string][]byte) ([]byte, error) {
	tmpDir, err := os.MkdirTemp("", "lariv-typst-*")
	if err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	for name, data := range assets {
		clean := filepath.Base(name)
		if clean == "." || clean == ".." || clean == "" {
			continue
		}
		if err := os.WriteFile(filepath.Join(tmpDir, clean), data, 0o600); err != nil {
			return nil, fmt.Errorf("write asset %s: %w", clean, err)
		}
	}

	mainPath := filepath.Join(tmpDir, "main.typ")
	outPath := filepath.Join(tmpDir, "main.pdf")
	if err := os.WriteFile(mainPath, []byte(source), 0o600); err != nil {
		return nil, fmt.Errorf("write typst source: %w", err)
	}

	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "typst", "compile", "--root", tmpDir, mainPath, outPath)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("typst compile failed: %s", msg)
	}

	pdf, err := os.ReadFile(outPath)
	if err != nil {
		return nil, fmt.Errorf("read compiled PDF: %w", err)
	}
	return pdf, nil
}

// TypstEscape escapes a string for safe interpolation inside Typst markup or string literals.
func TypstEscape(s string) string {
	r := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		`#`, `\#`,
		`[`, `\[`,
		`]`, `\]`,
		`<`, `\<`,
		`>`, `\>`,
		`*`, `\*`,
		`_`, `\_`,
		`$`, `\$`,
		`@`, `\@`,
		"`", "\\`",
		"\r", "",
		"\n", `\n`,
	)
	return r.Replace(s)
}

var onesWords = []string{
	"", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine",
	"Ten", "Eleven", "Twelve", "Thirteen", "Fourteen", "Fifteen", "Sixteen",
	"Seventeen", "Eighteen", "Nineteen",
}

var tensWords = []string{
	"", "", "Twenty", "Thirty", "Forty", "Fifty", "Sixty", "Seventy", "Eighty", "Ninety",
}

func intToWords(n int64) string {
	if n == 0 {
		return "Zero"
	}
	if n < 0 {
		return "Minus " + intToWords(-n)
	}
	var parts []string
	scales := []struct {
		val  int64
		name string
	}{
		{1_000_000_000_000_000, "Quadrillion"},
		{1_000_000_000_000, "Trillion"},
		{1_000_000_000, "Billion"},
		{1_000_000, "Million"},
		{1_000, "Thousand"},
	}
	for _, sc := range scales {
		if n >= sc.val {
			parts = append(parts, belowThousand(n/sc.val)+" "+sc.name)
			n %= sc.val
		}
	}
	if n > 0 {
		parts = append(parts, belowThousand(n))
	}
	return strings.Join(parts, " ")
}

func belowThousand(n int64) string {
	if n >= 1000 {
		return intToWords(n)
	}
	var parts []string
	if n >= 100 {
		parts = append(parts, onesWords[n/100]+" Hundred")
		n %= 100
	}
	if n >= 20 {
		w := tensWords[n/10]
		if n%10 != 0 {
			w += " " + onesWords[n%10]
		}
		parts = append(parts, w)
	} else if n > 0 {
		parts = append(parts, onesWords[n])
	}
	return strings.Join(parts, " ")
}

// NumToWordsRupees formats a Decimal amount in Indian Rupees and Paise words.
func NumToWordsRupees(d formula.Decimal) string {
	abs := d.Abs()
	totalPaise := (abs.Scaled() + 5_000) / 10_000 // round to 2 decimal places
	rupees := totalPaise / 100
	paise := totalPaise % 100
	prefix := ""
	if d.Sign() < 0 {
		prefix = "Minus "
	}
	if paise == 0 {
		return prefix + "Rupees " + intToWords(rupees) + " Only"
	}
	return prefix + "Rupees " + intToWords(rupees) + " and " + intToWords(paise) + " Paise Only"
}
