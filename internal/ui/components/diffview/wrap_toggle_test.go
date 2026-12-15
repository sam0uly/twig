package diffview

import (
	"fmt"
	"strings"
	"testing"

	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/ui/styles"
)

// TestWrapToggleKeepsTheTopRow pins the reader's place across a wrap toggle:
// wrap positions the viewport in display lines, so the offset must be converted,
// not carried over.
func TestWrapToggleKeepsTheTopRow(t *testing.T) {
	m := New(false, styles.New())
	m.SetSize(60, 16)
	m.SetLineNumbers(true)
	m.SetFile(wrapToggleFile(80))
	m.SetScroll(20)

	want := m.topRow()
	m.SetWrap(true)
	if got := m.topRow(); got != want {
		t.Fatalf("wrap on moved the top row: %d, want %d", got, want)
	}
	if m.YOffset() != 0 && m.topRow() != want {
		t.Fatalf("wrap on top row %d, want %d (offset %d)", m.topRow(), want, m.YOffset())
	}

	m.SetScroll(m.YOffset() + 3*m.vpHeight())
	want = m.topRow()
	m.SetWrap(false)
	if got := m.topRow(); got != want {
		t.Fatalf("wrap off moved the top row: %d, want %d", got, want)
	}
	if got, w := m.YOffset(), want; got != w {
		t.Fatalf("wrap off offset = %d, want the row %d", got, w)
	}
}

// TestWrapToggleKeepsTheTopRowWhenFolded covers the fold-visible mapping: hidden
// rows are counted the same in both modes.
func TestWrapToggleKeepsTheTopRowWhenFolded(t *testing.T) {
	m := New(false, styles.New())
	m.SetSize(60, 16)
	m.SetSelectable(true)
	m.SetFile(wrapToggleFile(120))
	if !m.CursorTo(m.hunks[0]) {
		t.Fatal("no hunk row")
	}
	m.ToggleFold()

	m.SetScroll(10)
	want := m.topRow()
	m.SetWrap(true)
	if got := m.topRow(); got != want {
		t.Fatalf("wrap on over a fold moved the top row: %d, want %d", got, want)
	}
	m.SetScroll(m.YOffset() + m.vpHeight())
	want = m.topRow()
	m.SetWrap(false)
	if got := m.topRow(); got != want {
		t.Fatalf("wrap off over a fold moved the top row: %d, want %d", got, want)
	}
	if got, w := m.YOffset(), want; got != w {
		t.Fatalf("wrap off over a fold offset = %d, want %d", got, w)
	}
}

func wrapToggleFile(n int) *diff.File {
	var oldText, newText strings.Builder
	for i := 1; i <= n; i++ {
		line := fmt.Sprintf("line %d %s\n", i, strings.Repeat("x", 90))
		oldText.WriteString(line)
		if i%10 == 0 {
			fmt.Fprintf(&newText, "line %d changed %s\n", i, strings.Repeat("y", 70))
		} else {
			newText.WriteString(line)
		}
	}
	return diff.Generate("wrap.go", diff.Modified, oldText.String(), newText.String(), diff.GenerateOptions{Context: 3})
}
