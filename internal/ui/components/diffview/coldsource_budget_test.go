package diffview

import (
	"fmt"
	"strings"
	"testing"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/internal/diff"
)

func TestColdWindowRequiresExactPrefix(t *testing.T) {
	var source strings.Builder
	source.WriteString("/* cold comment opener\n")
	for i := 1; i < hugeFileLines+600; i++ {
		fmt.Fprintf(&source, "func f%d() { return %d }\n", i, i)
	}
	source.WriteString("*/\n")
	file := diff.Generate("cold.go", diff.Added, "", source.String(), diff.GenerateOptions{Context: 3})
	if !file.Paged() {
		t.Fatal("expected paged source")
	}
	src := singleSource(file)

	exact := buildWindowIndex(src, 1, 1+syntaxWindowLines, false, nil)
	if exact == nil {
		t.Fatal("window starting at source line 1 should have exact highlighting")
	}
	if got := exact.New(1); len(got) != 1 {
		t.Fatalf("source line 1 has %d tokens, want one comment token", len(got))
	} else if _, _, class := got[0].Unpack(); class != crayon.Comment {
		t.Fatalf("source line 1 class = %v, want Comment", class)
	}

	cold := buildWindowIndex(src, 1+syntaxWindowLines, 1+2*syntaxWindowLines, false, nil)
	if cold != nil {
		t.Fatal("cold window used heuristic highlighting without an exact prefix")
	}
}

func TestDegradedIndexRendersPlain(t *testing.T) {
	file := diff.Generate("deep.rs", diff.Added, "", strings.Repeat("/*", 16)+"*/\n", diff.GenerateOptions{Context: 3})
	if idx := buildIndex(singleSource(file)); idx != nil {
		t.Fatal("saturated scanner state produced an index instead of falling back to plain")
	}
}

func TestBuildIndexBudgetDuringConstruction(t *testing.T) {
	var source strings.Builder
	for i := range 20_000 {
		fmt.Fprintf(&source, "func f%d(a int, b string, c float64) { return a }\n", i)
	}
	file := diff.Generate("large.go", diff.Added, "", source.String(), diff.GenerateOptions{Context: 3})
	if idx := buildIndexBudget(singleSource(file), 300<<10); idx != nil {
		t.Fatal("oversized index exceeded its construction budget")
	}
}
