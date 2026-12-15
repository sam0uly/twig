package diffview

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/ui/styles"
)

// manyMatches is a hundred-line rewrite where every line matches "xx".
func manyMatches(t *testing.T) *diff.File {
	t.Helper()
	var oldText, newText strings.Builder
	for i := range 100 {
		fmt.Fprintf(&oldText, "old xx %d\n", i)
		fmt.Fprintf(&newText, "new xx %d\n", i)
	}
	return diff.Generate("a.go", diff.Modified, oldText.String(), newText.String(), diff.GenerateOptions{Context: 3})
}

// searchAll runs the search for "xx" and installs the background results, the
// way the app does on the search message.
func searchAll(t *testing.T, m *Model) {
	t.Helper()
	_, cmd := m.Search("xx")
	if cmd == nil {
		t.Fatal("search returned no background command")
	}
	msg, ok := cmd().(SearchResultsMsg)
	if !ok {
		t.Fatalf("search command returned %T", cmd())
	}
	if !m.ApplySearchResults(msg) {
		t.Fatal("fresh results were rejected")
	}
}

// n walks every match, not just the two around the reader: pressing it without
// scrolling advances through the whole list one match at a time, gliding or not.
func TestSearchNextWalksEveryMatch(t *testing.T) {
	for _, smooth := range []bool{false, true} {
		m := New(smooth, styles.New())
		m.SetSize(80, 10)
		m.SetFile(manyMatches(t))
		searchAll(t, &m)

		if len(m.matches) < 20 {
			t.Fatalf("smooth=%v: only %d matches", smooth, len(m.matches))
		}
		prev := m.matchIdx
		for i := range 10 {
			m.HighlightNext()
			if m.matchIdx <= prev && (prev != len(m.matches)-1 || m.matchIdx != 0) {
				t.Fatalf("smooth=%v: press %d did not advance: %d then %d", smooth, i+1, prev, m.matchIdx)
			}
			prev = m.matchIdx
		}
		if prev < 10 {
			t.Fatalf("smooth=%v: after ten presses the walk is only at match %d", smooth, prev)
		}
	}
}

// N walks back the same way, one match per press.
func TestSearchPrevWalksEveryMatch(t *testing.T) {
	m := New(false, styles.New())
	m.SetSize(80, 10)
	m.SetFile(manyMatches(t))
	searchAll(t, &m)

	m.HighlightNext()
	m.HighlightNext()
	prev := m.matchIdx
	for i := range 5 {
		m.HighlightPrevious()
		want := (prev - 1 + len(m.matches)) % len(m.matches)
		if m.matchIdx != want {
			t.Fatalf("press %d went to match %d, want %d", i+1, m.matchIdx, want)
		}
		prev = m.matchIdx
	}
}

// A staging pane has a cursor, which does not move for a text match. n must
// still walk the list instead of bouncing between the matches around the cursor.
func TestSearchNextWalksWithCursor(t *testing.T) {
	m := New(false, styles.New())
	m.SetSize(80, 10)
	m.SetSelectable(true)
	m.SetCursorFocus(true)
	m.SetFile(manyMatches(t))
	m.PlaceCursor()
	searchAll(t, &m)

	prev := m.matchIdx
	for i := range 8 {
		m.HighlightNext()
		if m.matchIdx <= prev {
			t.Fatalf("press %d did not advance from %d, got %d", i+1, prev, m.matchIdx)
		}
		prev = m.matchIdx
	}
}

// Scrolling away from the selected match re-anchors n to where the reader is.
func TestSearchNextReanchorsAfterScroll(t *testing.T) {
	m := New(false, styles.New())
	m.SetSize(80, 10)
	m.SetFile(manyMatches(t))
	searchAll(t, &m)

	m.HighlightNext()
	m.HighlightNext()
	if m.matchIdx != 2 {
		t.Fatalf("two presses landed on match %d", m.matchIdx)
	}

	for range 30 {
		m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	}
	if m.topRow() == 0 {
		t.Fatal("paging did not scroll")
	}
	m.HighlightNext()
	if m.matchIdx <= 2 {
		t.Fatalf("n kept walking from match 2 instead of re-anchoring, got %d", m.matchIdx)
	}
	if row := m.rowForLine(m.matches[m.matchIdx].Line); row <= m.readerRow() {
		t.Fatalf("n landed on row %d, above the reader at row %d", row, m.readerRow())
	}
}
