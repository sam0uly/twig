package diff_test

import (
	"testing"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/diff"
)

func changeTexts(oldLine, newLine string, changes []diff.Change) (oldParts, newParts []string) {
	for _, c := range changes {
		oldParts = append(oldParts, oldLine[c.OldStart:c.OldEnd])
		newParts = append(newParts, newLine[c.NewStart:c.NewEnd])
	}
	return oldParts, newParts
}

func assertChanges(t *testing.T, oldLine, newLine string, got []diff.Change, wantOld, wantNew []string) {
	t.Helper()
	oldParts, newParts := changeTexts(oldLine, newLine, got)
	if len(oldParts) != len(wantOld) || len(newParts) != len(wantNew) {
		t.Fatalf("changes = %v (old %q new %q), want old %q new %q", got, oldParts, newParts, wantOld, wantNew)
	}
	for i := range wantOld {
		if oldParts[i] != wantOld[i] {
			t.Fatalf("old part %d = %q, want %q (all changes %v)", i, oldParts[i], wantOld[i], got)
		}
		if newParts[i] != wantNew[i] {
			t.Fatalf("new part %d = %q, want %q (all changes %v)", i, newParts[i], wantNew[i], got)
		}
	}
}

func TestWordDiffIdenticalAndEmpty(t *testing.T) {
	if got := diff.WordDiff("same line", "same line"); got != nil {
		t.Fatalf("identical WordDiff = %v, want nil", got)
	}
	if got := diff.WordDiff("", ""); got != nil {
		t.Fatalf("empty WordDiff = %v, want nil", got)
	}
	assertChanges(t, "", "abc", diff.WordDiff("", "abc"), []string{""}, []string{"abc"})
	assertChanges(t, "abc", "", diff.WordDiff("abc", ""), []string{"abc"}, []string{""})
	assertChanges(t, " ", "", diff.WordDiff(" ", ""), []string{" "}, []string{""})

	if got := diff.DiffLineTokens(crayon.Lookup("go"), "x := 1", "x := 1"); got != nil {
		t.Fatalf("identical DiffLineTokens = %v, want nil", got)
	}
	if got := diff.DiffLineTokens(crayon.Lookup("go"), "", ""); got != nil {
		t.Fatalf("empty DiffLineTokens = %v, want nil", got)
	}
}

func TestWordDiffPrefixSuffixWordsAndPunctuation(t *testing.T) {
	const oldA, newA = "hello beautiful world", "hello awesome world"
	got := diff.WordDiff(oldA, newA)
	if len(got) != 1 || got[0] != (diff.Change{OldStart: 6, OldEnd: 15, NewStart: 6, NewEnd: 13}) {
		t.Fatalf("word change = %v, want [{6 15 6 13}]", got)
	}
	assertChanges(t, "start middleA end", "start middleB end",
		diff.WordDiff("start middleA end", "start middleB end"),
		[]string{"middleA"}, []string{"middleB"})

	assertChanges(t, "foo(a, b)", "foo(a, c)",
		diff.WordDiff("foo(a, b)", "foo(a, c)"),
		[]string{"b"}, []string{"c"})
	assertChanges(t, "a+b", "a-b",
		diff.WordDiff("a+b", "a-b"),
		[]string{"+"}, []string{"-"})
	assertChanges(t, "a  b", "a b",
		diff.WordDiff("a  b", "a b"),
		[]string{"  "}, []string{" "})
	assertChanges(t, "alpha=1; beta=2", "alpha=9; beta=8",
		diff.WordDiff("alpha=1; beta=2", "alpha=9; beta=8"),
		[]string{"1", "2"}, []string{"9", "8"})
}

func TestWordDiffUnicodeAndBytes(t *testing.T) {
	const oldU, newU = "say 你好", "say 世界"
	got := diff.WordDiff(oldU, newU)
	if len(got) != 1 {
		t.Fatalf("unicode changes = %v, want 1", got)
	}
	if oldU[got[0].OldStart:got[0].OldEnd] != "你好" || newU[got[0].NewStart:got[0].NewEnd] != "世界" {
		t.Fatalf("unicode change = %v slices %q/%q", got[0], oldU[got[0].OldStart:got[0].OldEnd], newU[got[0].NewStart:got[0].NewEnd])
	}
	if got[0].OldStart != 4 || got[0].OldEnd != 10 || got[0].NewStart != 4 || got[0].NewEnd != 10 {
		t.Fatalf("unicode byte range = %v, want [4,10)", got[0])
	}

	const oldG, newG = "α = 1", "β = 1"
	got = diff.WordDiff(oldG, newG)
	if len(got) != 1 || oldG[got[0].OldStart:got[0].OldEnd] != "α" || newG[got[0].NewStart:got[0].NewEnd] != "β" {
		t.Fatalf("greek change = %v", got)
	}
	if got[0].OldStart != 0 || got[0].OldEnd != 2 || got[0].NewStart != 0 || got[0].NewEnd != 2 {
		t.Fatalf("greek byte range = %v, want [0,2)", got[0])
	}

	const oldE, newE = "x😀y", "x😎y"
	got = diff.WordDiff(oldE, newE)
	if len(got) != 1 || oldE[got[0].OldStart:got[0].OldEnd] != "😀" || newE[got[0].NewStart:got[0].NewEnd] != "😎" {
		t.Fatalf("emoji change = %v", got)
	}
	if got[0].OldStart != 1 || got[0].OldEnd != 5 || got[0].NewStart != 1 || got[0].NewEnd != 5 {
		t.Fatalf("emoji byte range = %v, want [1,5)", got[0])
	}
}

func TestDiffLineTokens(t *testing.T) {
	goLang := crayon.Lookup("go")
	const oldLine, newLine = `const greeting = "hello"`, `const greeting = "hi"`
	got := diff.DiffLineTokens(goLang, oldLine, newLine)
	assertChanges(t, oldLine, newLine, got, []string{"hello"}, []string{"hi"})

	const oldIf, newIf = "if x {", "for x {"
	got = diff.DiffLineTokens(goLang, oldIf, newIf)
	assertChanges(t, oldIf, newIf, got, []string{"if"}, []string{"for"})

	const oldOp, newOp = "x := foo()", "x = foo()"
	got = diff.DiffLineTokens(goLang, oldOp, newOp)
	assertChanges(t, oldOp, newOp, got, []string{":"}, []string{""})

	if got, want := diff.DiffLineTokens(nil, oldIf, newIf), diff.WordDiff(oldIf, newIf); len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("nil lang DiffLineTokens = %v, want WordDiff %v", got, want)
	}
}
