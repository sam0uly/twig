package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"samouly.fun/twig/internal/diff"
)

func TestWrappedMouseUsesDisplayRowsForCursorAndCopiedText(t *testing.T) {
	m := testModel(28, 14)
	m.lastLoaded.path = "wrap.go"
	m.view.SetWrap(true)
	m.view.SetLineNumbers(false)
	m.view.SetSelectable(true)
	lines := []diff.Line{{Kind: diff.HunkHeader, Text: "@@ -1 +1 @@"}}
	for row := range 3 {
		lines = append(lines, diff.Line{Kind: diff.Addition, New: row + 1, Text: "+" + strings.Repeat("x", 90)})
	}
	m.view.SetFile(&diff.File{Lines: lines})

	y := m.mainRect.Min.Y + m.paneInset()
	for row, _ := m.view.DisplayRow(m.mainRow(y)); row != 1; row, _ = m.view.DisplayRow(m.mainRow(y)) {
		y++
		if y >= m.mainRect.Max.Y {
			t.Fatal("second logical row has no display line inside the pane")
		}
	}
	x := m.mainRect.Min.X + m.paneInset() + 2
	next, _ := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	m = next.(model)
	if got := m.view.CursorRow(); got != 1 {
		t.Fatalf("wrapped click selected logical row %d, want second row", got)
	}
	next, _ = m.Update(tea.MouseMotionMsg{X: x + 6, Y: y, Button: tea.MouseLeft})
	m = next.(model)
	if got, want := m.view.SelectionText(), strings.Repeat("x", 6); got != want {
		t.Fatalf("wrapped drag copied %q, want %q", got, want)
	}
	next, cmd := m.Update(tea.MouseReleaseMsg{X: x + 6, Y: y, Button: tea.MouseLeft})
	m = next.(model)
	if cmd == nil || !strings.Contains(m.message, "copied") {
		t.Fatalf("wrapped release did not copy selection: cmd=%v message=%q", cmd != nil, m.message)
	}
}
