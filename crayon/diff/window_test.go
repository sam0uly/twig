package diff_test

import (
	"path/filepath"
	"slices"
	"testing"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/diff"
)

func fullScanTokens(lines []string, lang *crayon.Language) [][]tok {
	out := make([][]tok, len(lines))
	sc := crayon.NewScanner(lang)
	var buf []crayon.Span
	for i, line := range lines {
		buf = sc.ScanLine(buf[:0], line)
		if len(buf) == 0 {
			continue
		}
		ts := make([]tok, len(buf))
		for k, s := range buf {
			ts[k] = tok{s.Class, line[s.Start:s.End]}
		}
		out[i] = ts
	}
	return out
}

func TestWindowIndexMatchesFullScan(t *testing.T) {
	goLang := crayon.Lookup("go")
	lines := loadFixtureLines(t, filepath.Join("..", "testdata", "sample.go"))
	want := fullScanTokens(lines, goLang)
	w := diff.NewWindowIndex(goLang, lines, 5)
	if w == nil {
		t.Fatal("NewWindowIndex returned nil")
	}
	defer w.Close()

	order := []int{len(lines), 1, 17, 2, 11, 6, 23, 8, 4}
	for _, line := range order {
		got := spansOf(w.Line(line), lines[line-1])
		if !slices.Equal(got, want[line-1]) {
			t.Fatalf("line %d tokens = %v, want full scan %v", line, got, want[line-1])
		}
	}
	for _, line := range []int{-1, 0, len(lines) + 1, 1000} {
		if got := w.Line(line); got != nil {
			t.Fatalf("out-of-range line %d = %v, want nil", line, got)
		}
	}
}

func TestWindowIndexLazyTokenizationAndBounds(t *testing.T) {
	goLang := crayon.Lookup("go")
	lines := make([]string, 100)
	for i := range lines {
		lines[i] = "x := 1"
	}
	w := diff.NewWindowIndex(goLang, lines, 8)
	defer w.Close()
	if got := w.Line(1); len(got) == 0 {
		t.Fatal("line 1 returned no tokens")
	}
	if got := w.TokenizedLines(); got != 8 {
		t.Fatalf("TokenizedLines after first window = %d, want 8", got)
	}
	_ = w.Line(2)
	if got := w.TokenizedLines(); got != 8 {
		t.Fatalf("cached window re-tokenized: TokenizedLines = %d, want 8", got)
	}
	_ = w.Line(41) // window starting at 0-based line 40
	if got := w.TokenizedLines(); got != 16 {
		t.Fatalf("TokenizedLines after second window = %d, want 16", got)
	}
	_ = w.Line(100) // final partial window of 4 lines
	if got := w.TokenizedLines(); got != 20 {
		t.Fatalf("TokenizedLines after final window = %d, want 20", got)
	}
	w.SetMaxWindows(2)
	_ = w.Line(17)
	if got := w.TokenizedLines(); got != 28 {
		t.Fatalf("TokenizedLines after evicted window = %d, want 28", got)
	}
	w.Close()
	if got := w.Line(1); got != nil {
		t.Fatalf("closed WindowIndex.Line = %v, want nil", got)
	}
	w.Close()

	var nilW *diff.WindowIndex
	nilW.SetMaxWindows(1)
	nilW.Close()
	if nilW.Line(1) != nil || nilW.TokenizedLines() != 0 {
		t.Fatal("nil WindowIndex returned non-zero values")
	}
	if diff.NewWindowIndex(nil, lines, 8) != nil {
		t.Fatal("nil language produced WindowIndex")
	}
}

func TestHunkIndexLazyHunksAndCheckpoints(t *testing.T) {
	goLang := crayon.Lookup("go")
	lines := loadFixtureLines(t, filepath.Join("..", "testdata", "sample.go"))
	want := fullScanTokens(lines, goLang)
	hunks := []diff.LineRange{
		{Start: 8, End: 10},  // starts inside a block comment opened earlier
		{Start: 5, End: 7},   // starts inside a raw string opened earlier
		{Start: 50, End: 60}, // out-of-range hunk must be dropped
	}
	h := diff.NewHunkIndex(goLang, lines, hunks, 2)
	if h == nil {
		t.Fatal("NewHunkIndex returned nil")
	}
	defer h.Close()

	// Line 1-based 9 is 0-based 8: inside the hunk that begins mid-comment.
	got := spansOf(h.Line(9), lines[8])
	if !slices.Equal(got, want[8]) || !slices.Contains(got, tok{crayon.Comment, lines[8]}) {
		t.Fatalf("line 9 tokens = %v, want full scan %v", got, want[8])
	}
	tokenized := h.TokenizedLines()
	if tokenized != 2 {
		t.Fatalf("TokenizedLines after first hunk window = %d, want 2", tokenized)
	}

	// Line 1-based 3 is outside every hunk and must not tokenize anything.
	if got := h.Line(3); got != nil {
		t.Fatalf("outside-hunk line 3 = %v, want nil", got)
	}
	if got := h.TokenizedLines(); got != tokenized {
		t.Fatalf("outside-hunk lookup tokenized lines: %d != %d", got, tokenized)
	}

	// Line 1-based 6 is 0-based 5: raw string continuation from a skipped opener.
	got = spansOf(h.Line(6), lines[5])
	if !slices.Equal(got, want[5]) || !slices.Contains(got, tok{crayon.String, lines[5]}) {
		t.Fatalf("line 6 tokens = %v, want full scan %v", got, want[5])
	}
	if got := h.TokenizedLines(); got != 4 {
		t.Fatalf("TokenizedLines after second hunk = %d, want 4", got)
	}

	for _, line := range []int{-1, 0, len(lines) + 1, len(lines) + 50} {
		if got := h.Line(line); got != nil {
			t.Fatalf("out-of-range hunk line %d = %v, want nil", line, got)
		}
	}
	h.SetMaxWindows(1)
	h.Close()
	if got := h.Line(9); got != nil {
		t.Fatalf("closed HunkIndex.Line = %v, want nil", got)
	}
	h.Close()

	var nilH *diff.HunkIndex
	nilH.SetMaxWindows(1)
	nilH.Close()
	if nilH.Line(1) != nil || nilH.TokenizedLines() != 0 {
		t.Fatal("nil HunkIndex returned non-zero values")
	}
	if diff.NewHunkIndex(nil, lines, hunks, 2) != nil {
		t.Fatal("nil language produced HunkIndex")
	}
}

func TestHunkIndexNormalizesHunks(t *testing.T) {
	goLang := crayon.Lookup("go")
	lines := []string{"a", "b", "c", "d", "e"}
	h := diff.NewHunkIndex(goLang, lines, []diff.LineRange{
		{Start: 2, End: 99},
		{Start: -5, End: 2},
		{Start: 3, End: 3},
	}, 1)
	defer h.Close()
	for _, line := range []int{1, 2, 3, 4, 5} {
		if got := h.Line(line); got != nil {
			t.Fatalf("plain line %d unexpectedly tokenized: %v", line, got)
		}
	}
	if got := h.TokenizedLines(); got == 0 || got > len(lines) {
		t.Fatalf("TokenizedLines = %d", got)
	}
	if h.Line(0) != nil || h.Line(6) != nil {
		t.Fatal("out-of-range lines returned tokens")
	}
}
