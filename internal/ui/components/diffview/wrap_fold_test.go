package diffview

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/ui/styles"
)

// foldWrapFixture is one modified file whose lines wrap to two display rows,
// the shape that once filled the folded pane with a column of stale line
// numbers.
func foldWrapFixture() *diff.File {
	var old, new strings.Builder
	for i := 1; i <= 40; i++ {
		line := fmt.Sprintf("line %d %s\n", i, strings.Repeat("x", 80))
		old.WriteString(line)
		if i == 20 {
			new.WriteString("line 20 changed\n")
			continue
		}
		new.WriteString(line)
	}
	return diff.Generate("a.go", diff.Modified, old.String(), new.String(),
		diff.GenerateOptions{Context: 3})
}

// bodyRows are the view rows past the content, with the scrollbar track and
// trailing spaces removed: a folded pane must leave these blank rather than
// painting line numbers down them.
func bodyRows(view string, content int) []string {
	rows := strings.Split(ansi.Strip(view), "\n")
	out := rows[content:]
	for i, row := range out {
		out[i] = strings.Trim(row, " │┃")
	}
	return out
}

func TestWrappedFoldHunkKeepsPaneBlankBelowContent(t *testing.T) {
	m := New(false, styles.New())
	m.SetSize(60, 20)
	m.SetWrap(true)
	m.SetLineNumbers(true)
	m.SetSelectable(true)
	m.SetFile(foldWrapFixture())
	if !m.CursorTo(m.hunks[0]) {
		t.Fatal("could not place the cursor on the hunk")
	}
	before := m.nrows()

	m.ToggleFold()
	if got := m.nrows(); got >= before {
		t.Fatalf("folded hunk rows = %d, want fewer than %d", got, before)
	}
	view := m.View()
	if !strings.Contains(view, foldOpenMarker+" ") {
		t.Fatalf("folded hunk has no marker:\n%s", view)
	}
	if strings.Contains(view, "line 20 changed") || strings.Contains(view, strings.Repeat("x", 40)) {
		t.Fatalf("folded hunk body is still on screen:\n%s", ansi.Strip(view))
	}
	// The fold leaves the file header and the hunk header: everything below
	// them must be blank, not a line-number column. The stray gutter rendered
	// the first hidden line's number ("17") down the whole empty pane.
	for i, row := range bodyRows(view, 2) {
		if strings.TrimSpace(row) != "" {
			t.Fatalf("row below the folded content is %q, want blank: pane row %d\n%s", row, i+2, ansi.Strip(view))
		}
	}

	m.ToggleFold()
	if got := m.nrows(); got != before {
		t.Fatalf("unfolded hunk rows = %d, want %d", got, before)
	}
	if view := ansi.Strip(m.View()); !strings.Contains(view, "line 20 changed") {
		t.Fatalf("unfolded hunk did not come back:\n%s", view)
	}
}

func TestWrappedFoldFileBandKeepsPaneBlankBelowContent(t *testing.T) {
	files := []*diff.File{
		diff.Generate("a.go", diff.Modified, "one\n", "one changed\n", diff.GenerateOptions{Context: 3}),
		diff.Generate("b.go", diff.Modified, "two\n", "two changed\n", diff.GenerateOptions{Context: 3}),
	}
	m := New(false, styles.New())
	m.SetSize(100, 30)
	m.SetWrap(true)
	m.SetLineNumbers(true)
	m.SetSelectable(true)
	m.SetFile(diff.Aggregate(files))
	before := m.nrows()
	if !m.CursorTo(m.fileBands[0]) {
		t.Fatal("could not place the cursor on the file band")
	}

	m.ToggleFold()
	if got := m.nrows(); got >= before {
		t.Fatalf("folded file rows = %d, want fewer than %d", got, before)
	}
	view := m.View()
	if !strings.Contains(view, foldOpenMarker+" ") {
		t.Fatalf("folded file has no marker:\n%s", view)
	}
	if strings.Contains(view, "one changed") {
		t.Fatalf("folded file body is still on screen:\n%s", ansi.Strip(view))
	}
	// The folded band leaves its header and the next file's rows; a band
	// cannot be checked by count alone, so the pane below the last content row
	// must be blank.
	rows := strings.Split(ansi.Strip(view), "\n")
	last := len(rows) - 1
	for ; last >= 0 && strings.TrimSpace(rows[last]) == ""; last-- {
	}
	for i, row := range bodyRows(view, last+1) {
		if strings.TrimSpace(row) != "" {
			t.Fatalf("row below the folded content is %q, want blank: pane row %d\n%s", row, i+last+1, ansi.Strip(view))
		}
	}

	m.ToggleFold()
	if got := m.nrows(); got != before {
		t.Fatalf("unfolded file rows = %d, want %d", got, before)
	}
	if view := ansi.Strip(m.View()); !strings.Contains(view, "one changed") {
		t.Fatalf("unfolded file did not come back:\n%s", view)
	}
}

func TestWrappedFoldNotesKeepPaneBlankBelowContent(t *testing.T) {
	m := New(false, styles.New())
	m.SetSize(60, 20)
	m.SetWrap(true)
	m.SetLineNumbers(true)
	m.SetFile(foldWrapFixture())
	m.SetNotes([]string{"hash sam", "subject", "body", "2 files changed"})
	before := m.nrows()

	m.ToggleFold()
	if got := m.nrows(); got != before-3 {
		t.Fatalf("folded notes rows = %d, want %d", got, before-3)
	}
	view := m.View()
	if !strings.Contains(view, foldOpenMarker+" ") {
		t.Fatalf("folded notes have no marker:\n%s", view)
	}
	if strings.Contains(view, "body") {
		t.Fatalf("folded notes are still on screen:\n%s", ansi.Strip(view))
	}
	// The first note row stays; everything below the document's first rows is
	// the diff, so only the trailing rows are blank here.
	rows := strings.Split(ansi.Strip(view), "\n")
	last := len(rows) - 1
	for ; last >= 0 && strings.TrimSpace(rows[last]) == ""; last-- {
	}
	for i, row := range bodyRows(view, last+1) {
		if strings.TrimSpace(row) != "" {
			t.Fatalf("row below the folded content is %q, want blank: pane row %d\n%s", row, i+last+1, ansi.Strip(view))
		}
	}

	m.ToggleFold()
	if got := m.nrows(); got != before {
		t.Fatalf("unfolded notes rows = %d, want %d", got, before)
	}
	if view := ansi.Strip(m.View()); !strings.Contains(view, "body") {
		t.Fatalf("unfolded notes did not come back:\n%s", view)
	}
}
