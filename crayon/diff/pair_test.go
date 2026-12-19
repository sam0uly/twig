package diff_test

import (
	"testing"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/diff"
)

func checkPairInvariants(t *testing.T, oldLines, newLines []string, pairs []diff.Pair) {
	t.Helper()
	oldSeen := make([]bool, len(oldLines))
	newSeen := make([]bool, len(newLines))
	lastOld, lastNew := -1, -1
	for _, p := range pairs {
		if p.Old < -1 || p.Old >= len(oldLines) {
			t.Fatalf("pair old index out of range: %+v", p)
		}
		if p.New < -1 || p.New >= len(newLines) {
			t.Fatalf("pair new index out of range: %+v", p)
		}
		if p.Old == -1 && p.New == -1 {
			t.Fatalf("empty pair: %+v", p)
		}
		if p.Old >= 0 {
			if oldSeen[p.Old] || p.Old <= lastOld {
				t.Fatalf("old index %d repeated or out of order in %v", p.Old, pairs)
			}
			oldSeen[p.Old] = true
			lastOld = p.Old
		}
		if p.New >= 0 {
			if newSeen[p.New] || p.New <= lastNew {
				t.Fatalf("new index %d repeated or out of order in %v", p.New, pairs)
			}
			newSeen[p.New] = true
			lastNew = p.New
		}
	}
	for i, ok := range oldSeen {
		if !ok {
			t.Fatalf("old line %d missing from %v", i, pairs)
		}
	}
	for j, ok := range newSeen {
		if !ok {
			t.Fatalf("new line %d missing from %v", j, pairs)
		}
	}
}

func TestPairLinesInsertDeleteAndEmpty(t *testing.T) {
	goLang := crayon.Lookup("go")
	oldLines := []string{"package main", "func a() {", "    x := 1", "}", "func b() {", "}"}
	newLines := []string{"package main", "func a() {", "    x := 1", "    y := 2", "}", "func b() {", "}"}
	pairs := diff.PairLines(goLang, oldLines, newLines)
	checkPairInvariants(t, oldLines, newLines, pairs)
	want := []diff.Pair{
		{Old: 0, New: 0},
		{Old: 1, New: 1},
		{Old: 2, New: 2},
		{Old: -1, New: 3},
		{Old: 3, New: 4},
		{Old: 4, New: 5},
		{Old: 5, New: 6},
	}
	if len(pairs) != len(want) {
		t.Fatalf("insert pairs = %v, want %v", pairs, want)
	}
	for i := range want {
		if pairs[i] != want[i] {
			t.Fatalf("insert pair %d = %v, want %v (all %v)", i, pairs[i], want[i], pairs)
		}
	}

	deleted := diff.PairLines(goLang, newLines, oldLines)
	checkPairInvariants(t, newLines, oldLines, deleted)
	foundDelete := false
	for _, p := range deleted {
		if p.Old == 3 && p.New == -1 {
			foundDelete = true
		}
	}
	if !foundDelete {
		t.Fatalf("deletion not reported: %v", deleted)
	}

	if got := diff.PairLines(goLang, nil, nil); got != nil {
		t.Fatalf("empty PairLines = %v, want nil", got)
	}
	pairs = diff.PairLines(goLang, []string{"a"}, nil)
	if len(pairs) != 1 || pairs[0] != (diff.Pair{Old: 0, New: -1}) {
		t.Fatalf("delete-only pairs = %v", pairs)
	}
	pairs = diff.PairLines(goLang, nil, []string{"a", "b"})
	if len(pairs) != 2 || pairs[0] != (diff.Pair{Old: -1, New: 0}) || pairs[1] != (diff.Pair{Old: -1, New: 1}) {
		t.Fatalf("insert-only pairs = %v", pairs)
	}
}

func TestPairLinesRenameAndBraceMoves(t *testing.T) {
	goLang := crayon.Lookup("go")
	oldLines := []string{"package main", "func old() int {", "    return 1", "}"}
	newLines := []string{"package main", "func next() int {", "    return 2", "}"}
	pairs := diff.PairLines(goLang, oldLines, newLines)
	checkPairInvariants(t, oldLines, newLines, pairs)
	for i, p := range pairs {
		if p.Old != i || p.New != i {
			t.Fatalf("rename-ish pair %d = %v, want {%d %d} (all %v)", i, p, i, i, pairs)
		}
	}

	// An inserted closing brace shifts duplicate brace lines; braces must pair
	// with braces and a moved body line must pair with its own new location.
	oldBrace := []string{
		"func f() {",
		"    if x {",
		"        a()",
		"    }",
		"    b()",
		"}",
	}
	newBrace := []string{
		"func f() {",
		"    if x {",
		"        a()",
		"        b()",
		"    }",
		"}",
	}
	pairs = diff.PairLines(goLang, oldBrace, newBrace)
	checkPairInvariants(t, oldBrace, newBrace, pairs)
	for _, p := range pairs {
		if p.Old == 3 && p.New >= 0 && newBrace[p.New] != "    }" {
			t.Fatalf("closing brace paired with %q in %v", newBrace[p.New], pairs)
		}
		if p.Old == 5 && p.New >= 0 && newBrace[p.New] != "}" {
			t.Fatalf("outer brace paired with %q in %v", newBrace[p.New], pairs)
		}
		if p.Old == 4 && p.New >= 0 && newBrace[p.New] != "        b()" {
			t.Fatalf("b() paired with %q in %v", newBrace[p.New], pairs)
		}
	}

	// Brace block moved from before b() to after it.
	oldMoved := []string{"func f() {", "    if x {", "        a()", "    }", "    b()", "}"}
	newMoved := []string{"func f() {", "    if x {", "        a()", "        b()", "    }", "}"}
	pairs = diff.PairLines(goLang, oldMoved, newMoved)
	checkPairInvariants(t, oldMoved, newMoved, pairs)
}

func TestPairLinesNilLangAndDeterministic(t *testing.T) {
	oldLines := []string{"alpha beta", "gamma delta", "epsilon zeta"}
	newLines := []string{"alpha beta", "gamma changed", "epsilon zeta", "eta theta"}
	first := diff.PairLines(nil, oldLines, newLines)
	second := diff.PairLines(nil, oldLines, newLines)
	if len(first) != len(second) {
		t.Fatalf("non-deterministic pairs: %v vs %v", first, second)
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("non-deterministic pair %d: %v vs %v", i, first[i], second[i])
		}
	}
	checkPairInvariants(t, oldLines, newLines, first)
}
