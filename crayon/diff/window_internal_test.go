package diff

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"samouly.fun/twig/crayon"
)

func loadInternalFixture(t *testing.T) ([]string, *crayon.Language) {
	t.Helper()
	path := filepath.Join("..", "testdata", "sample.go")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	return lines, crayon.Lookup("go")
}

func fullCursorAt(lang *crayon.Language, lines []string, line int) crayon.Cursor {
	sc := crayon.NewScanner(lang)
	var buf []crayon.Span
	for i := 0; i < line && i < len(lines); i++ {
		buf = sc.ScanLine(buf[:0], lines[i])
	}
	return sc.Cursor()
}

func TestWindowIndexCheckpointsMatchFullScan(t *testing.T) {
	lines, lang := loadInternalFixture(t)
	w := NewWindowIndex(lang, lines, 4)
	defer w.Close()
	for _, line := range []int{1, 21, 15, 9, 29} {
		_ = w.Line(line)
	}
	if len(w.checkpoints.entries) == 0 {
		t.Fatal("no checkpoints recorded")
	}
	for key, saved := range w.checkpoints.entries {
		if !saved.Equal(fullCursorAt(lang, lines, key)) {
			t.Fatalf("checkpoint at line %d differs from full scan", key)
		}
	}

	w.SetMaxWindows(2)
	for line := 1; line <= len(lines); line += 4 {
		_ = w.Line(line)
	}
	if len(w.cache.entries) > 2 {
		t.Fatalf("cache holds %d windows, want <= 2", len(w.cache.entries))
	}
	w.Close()
	if len(w.cache.entries) != 0 || len(w.checkpoints.entries) != 0 || w.lines != nil {
		t.Fatal("Close did not release caches or lines")
	}
}

func TestHunkIndexSeedsCheckpointAtHunkStart(t *testing.T) {
	lines, lang := loadInternalFixture(t)
	h := NewHunkIndex(lang, lines, []LineRange{{Start: 2, End: 15}}, 3)
	defer h.Close()

	// 1-based line 12 is 0-based 11: a later window in hunk [2,15).
	if got := h.Line(12); len(got) == 0 {
		t.Fatalf("line 12 returned no tokens")
	}
	if got := h.TokenizedLines(); got != 3 {
		t.Fatalf("TokenizedLines = %d, want 3 (one window)", got)
	}
	cp, ok := h.checkpoints.get(2)
	if !ok {
		t.Fatal("hunk start checkpoint was not seeded")
	}
	if !cp.Equal(fullCursorAt(lang, lines, 2)) {
		t.Fatal("hunk start checkpoint differs from full scan")
	}
}
