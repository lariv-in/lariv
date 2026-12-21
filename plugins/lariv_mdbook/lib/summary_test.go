package lib

import "testing"

func TestParseSummaryHierarchyAndNavigation(t *testing.T) {
	src := `# Summary

[Introduction](intro.md)

# Guide

- [Getting Started](guide/README.md)
  - [Install](guide/install.md)
  - [Draft Chapter]()
- [Usage](usage.md)

---

[Appendix](appendix.md)
`
	sum, err := ParseSummary(src)
	if err != nil {
		t.Fatalf("ParseSummary: %v", err)
	}
	if sum.Title != "Summary" {
		t.Fatalf("got title %q, want Summary", sum.Title)
	}
	// Draft chapter is omitted from linear reading order.
	if len(sum.Chapters) != 5 {
		t.Fatalf("got %d chapters, want 5: %+v", len(sum.Chapters), sum.Chapters)
	}
	if sum.Chapters[0].OutputPath != "intro.html" || sum.Chapters[0].Prev != nil || sum.Chapters[0].Next == nil || sum.Chapters[0].Next.OutputPath != "guide/index.html" {
		t.Fatalf("unexpected first chapter: %+v", sum.Chapters[0])
	}
	if sum.Chapters[1].OutputPath != "guide/index.html" || sum.Chapters[1].Number != "1." {
		t.Fatalf("unexpected second chapter: %+v", sum.Chapters[1])
	}
	if sum.Chapters[2].OutputPath != "guide/install.html" || sum.Chapters[2].Number != "1.1." {
		t.Fatalf("unexpected third chapter: %+v", sum.Chapters[2])
	}
	if sum.Chapters[3].OutputPath != "usage.html" || sum.Chapters[3].Number != "2." {
		t.Fatalf("unexpected fourth chapter: %+v", sum.Chapters[3])
	}
	if sum.Chapters[4].OutputPath != "appendix.html" || sum.Chapters[4].Next != nil {
		t.Fatalf("unexpected fifth chapter: %+v", sum.Chapters[4])
	}
}

func TestParseSummaryRejectsParentEscape(t *testing.T) {
	_, err := ParseSummary("- [Bad](../secret.md)\n")
	if err == nil {
		t.Fatal("expected error for parent traversal path")
	}
}
