package diff_test

import (
	"testing"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/diff"
)

func TestRangeDiff(t *testing.T) {
	goLang := crayon.Lookup("go")
	oldLines := []string{"package main", "func a() {", "    x := 1", "}", "func b() {", "}"}
	newLines := []string{"package main", "func a() {", "    x := 2", "    y := 3", "}", "func b() {", "}", "// tail"}

	got := diff.RangeDiff(goLang, oldLines, newLines)
	want := []diff.RangeChange{
		{Kind: diff.RangeEqual, Old: diff.LineRange{Start: 0, End: 2}, New: diff.LineRange{Start: 0, End: 2}},
		{Kind: diff.RangeModified, Old: diff.LineRange{Start: 2, End: 3}, New: diff.LineRange{Start: 2, End: 3}},
		{Kind: diff.RangeAdded, Old: diff.LineRange{Start: 3, End: 3}, New: diff.LineRange{Start: 3, End: 4}},
		{Kind: diff.RangeEqual, Old: diff.LineRange{Start: 3, End: 6}, New: diff.LineRange{Start: 4, End: 7}},
		{Kind: diff.RangeAdded, Old: diff.LineRange{Start: 6, End: 6}, New: diff.LineRange{Start: 7, End: 8}},
	}
	if len(got) != len(want) {
		t.Fatalf("RangeDiff = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("RangeDiff[%d] = %v, want %v (all %v)", i, got[i], want[i], got)
		}
	}

	deleted := diff.RangeDiff(goLang, []string{"a line", "gone line", "last line"}, []string{"a line", "last line"})
	wantDeleted := []diff.RangeChange{
		{Kind: diff.RangeEqual, Old: diff.LineRange{Start: 0, End: 1}, New: diff.LineRange{Start: 0, End: 1}},
		{Kind: diff.RangeDeleted, Old: diff.LineRange{Start: 1, End: 2}, New: diff.LineRange{Start: 1, End: 1}},
		{Kind: diff.RangeEqual, Old: diff.LineRange{Start: 2, End: 3}, New: diff.LineRange{Start: 1, End: 2}},
	}
	if len(deleted) != len(wantDeleted) {
		t.Fatalf("deleted RangeDiff = %v, want %v", deleted, wantDeleted)
	}
	for i := range wantDeleted {
		if deleted[i] != wantDeleted[i] {
			t.Fatalf("deleted RangeDiff[%d] = %v, want %v", i, deleted[i], wantDeleted[i])
		}
	}

	identical := diff.RangeDiff(goLang, oldLines, oldLines)
	if len(identical) != 1 || identical[0].Kind != diff.RangeEqual ||
		identical[0].Old.Len() != len(oldLines) || identical[0].New.Len() != len(oldLines) {
		t.Fatalf("identical RangeDiff = %v", identical)
	}
	if got := diff.RangeDiff(goLang, nil, nil); got != nil {
		t.Fatalf("empty RangeDiff = %v, want nil", got)
	}
	if diff.RangeKind(99).String() != "unknown" || diff.RangeEqual.String() != "equal" ||
		diff.RangeModified.String() != "modified" || diff.RangeDeleted.String() != "deleted" ||
		diff.RangeAdded.String() != "added" {
		t.Fatal("RangeKind.String mismatch")
	}
	if (diff.LineRange{Start: 3, End: 1}).Len() != 0 || !(diff.LineRange{Start: 2, End: 2}).Empty() {
		t.Fatal("LineRange Len/Empty mismatch")
	}
}

func TestMovedBlocks(t *testing.T) {
	goLang := crayon.Lookup("go")
	oldLines := []string{"one", "two", "three", "move1", "move2", "four", "five"}
	newLines := []string{"one", "two", "three", "four", "five", "move1", "move2"}
	got := diff.MovedBlocks(goLang, oldLines, newLines)
	want := []diff.MovedBlock{
		{Old: diff.LineRange{Start: 3, End: 5}, New: diff.LineRange{Start: 5, End: 7}, Renamed: false, Similarity: 1},
	}
	if len(got) != 1 {
		t.Fatalf("MovedBlocks = %v, want %v", got, want)
	}
	b := got[0]
	if b.Old != want[0].Old || b.New != want[0].New || b.Renamed != want[0].Renamed || b.Similarity != want[0].Similarity {
		t.Fatalf("moved block = %+v, want %+v", b, want[0])
	}

	// Renamed block moved across an unchanged middle anchor.
	oldRen := []string{
		"header",
		"x := oldOne()",
		"y := oldTwo()",
		"middle",
		"footer",
	}
	newRen := []string{
		"header",
		"middle",
		"x := newOne()",
		"y := newTwo()",
		"footer",
	}
	renamed := diff.MovedBlocks(goLang, oldRen, newRen)
	if len(renamed) != 1 {
		t.Fatalf("renamed MovedBlocks = %v, want 1", renamed)
	}
	rb := renamed[0]
	if rb.Old != (diff.LineRange{Start: 1, End: 3}) || rb.New != (diff.LineRange{Start: 2, End: 4}) {
		t.Fatalf("renamed block ranges = %+v", rb)
	}
	if !rb.Renamed || rb.Similarity >= 1 || rb.Similarity < 0.65 {
		t.Fatalf("renamed block metadata = %+v", rb)
	}

	if got := diff.MovedBlocks(goLang, oldLines, oldLines); len(got) != 0 {
		t.Fatalf("identical MovedBlocks = %v, want none", got)
	}
	if got := diff.MovedBlocks(goLang, nil, newLines); len(got) != 0 {
		t.Fatalf("empty old MovedBlocks = %v, want none", got)
	}
}

func TestAnchorsStableByContentAndContext(t *testing.T) {
	base := []string{"package main", "", "func f() {", "    x := 1", "    return x", "}", ""}
	id := diff.AnchorID(base, 3)
	if id == "" || len(id) != 16 {
		t.Fatalf("AnchorID = %q, want 16 hex chars", id)
	}
	if got := diff.AnchorID(base, -1); got != "" {
		t.Fatalf("AnchorID(-1) = %q, want empty", got)
	}
	if got := diff.AnchorID(base, len(base)); got != "" {
		t.Fatalf("AnchorID(out of range) = %q, want empty", got)
	}

	inserted := append([]string{"// new top", "// second new"}, base...)
	if got := diff.AnchorID(inserted, 5); got != id {
		t.Fatalf("anchor changed after unrelated insertion: %q != %q", got, id)
	}

	sameA := []string{"a", "same", "b"}
	sameB := []string{"c", "same", "d"}
	if diff.AnchorID(sameA, 1) == diff.AnchorID(sameB, 1) {
		t.Fatal("same line with different context produced identical anchor")
	}

	anchors := diff.LineAnchors(base)
	if len(anchors) != len(base) {
		t.Fatalf("LineAnchors len = %d, want %d", len(anchors), len(base))
	}
	for i, a := range anchors {
		if a.Line != i || a.ID != diff.AnchorID(base, i) {
			t.Fatalf("anchor %d = %+v, want line %d id %q", i, a, i, diff.AnchorID(base, i))
		}
	}
	if got := diff.LineAnchors(nil); got != nil {
		t.Fatalf("LineAnchors(nil) = %v, want nil", got)
	}
}
