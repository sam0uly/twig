package diffview

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/stage"
	"samouly.fun/twig/internal/ui/styles"
)

func newWrapMarkerModel(width, height int, numbers bool) Model {
	m := New(false, styles.New())
	m.SetSize(width, height)
	m.SetLineNumbers(numbers)
	m.SetWrap(true)
	return m
}

func wrapSourceLine(kind diff.LineKind, source string) diff.Line {
	line := diff.Line{Kind: kind, Old: 6, New: 9}
	sign := " "
	switch kind {
	case diff.Addition:
		sign = "+"
		line.Old = 0
	case diff.Deletion:
		sign = "-"
		line.New = 0
	}
	line.Text = sign + source
	return line
}

func TestWrappedFoldMarkersAndFoldOffsets(t *testing.T) {
	longHunk := "@@ " + strings.Repeat("h", 90)
	longSource := "+" + strings.Repeat("x", 90)
	m := newWrapMarkerModel(18, 5, false)
	m.SetSelectable(true)
	m.SetCursorFocus(true)
	m.SetFile(&diff.File{Lines: []diff.Line{
		{Kind: diff.HunkHeader, Text: longHunk},
		{Kind: diff.Addition, New: 1, Text: longSource},
		{Kind: diff.Addition, New: 2, Text: longSource},
		{Kind: diff.HunkHeader, Text: longHunk},
		{Kind: diff.Addition, New: 3, Text: longSource},
		{Kind: diff.Addition, New: 4, Text: longSource},
	}})
	pieces := m.wrappedPieces(0)
	if len(pieces) < 3 {
		t.Fatalf("first hunk has %d segments, want continuations", len(pieces))
	}
	if !strings.HasPrefix(ansi.Strip(pieces[0].text), ansi.Strip(m.foldMarker(0))) {
		t.Fatalf("first wrapped hunk has no fold marker: %q", ansi.Strip(pieces[0].text))
	}
	if !strings.HasPrefix(ansi.Strip(pieces[1].text), "  ") {
		t.Fatalf("hunk continuation has no blank fold gutter: %q", ansi.Strip(pieces[1].text))
	}
	if got, want := len(pieces), m.wrapPrefix[1]; got != want {
		t.Fatalf("hunk pieces = %d, prefix height = %d", got, want)
	}
	if !m.CursorTo(3) {
		t.Fatal("could not select second hunk")
	}
	wantOffset := m.displayLineOf(3)
	if wantOffset <= 3 {
		t.Fatalf("fixture did not produce display offset %d beyond logical offset", wantOffset)
	}
	m.ToggleFold()
	if got := m.YOffset(); got != wantOffset {
		t.Fatalf("fold moved viewport to %d, want hunk display row %d", got, wantOffset)
	}
	m.ToggleFold()
	if got := m.YOffset(); got != wantOffset {
		t.Fatalf("opening fold moved viewport to %d, want hunk display row %d", got, wantOffset)
	}
}

func TestWrappedDeepMatchRevealsMatchingSegment(t *testing.T) {
	m := newWrapMarkerModel(20, 3, false)
	m.SetFile(&diff.File{Lines: []diff.Line{{Kind: diff.Addition, New: 1, Text: "+" + strings.Repeat("x", 160) + "needle"}}})
	if got, _ := m.Search("needle"); got != 1 {
		t.Fatalf("found %d matches, want 1", got)
	}
	m.matchIdx = 0
	m.showMatch(false)
	target := m.wrappedMatchDisplay(0, m.matches[0])
	if got := m.YOffset(); target < got || target >= got+m.vpHeight() {
		t.Fatalf("matching display row %d is outside viewport [%d,%d)", target, got, got+m.vpHeight())
	}
	if m.YOffset() == m.displayLineOf(0) {
		t.Fatalf("match stayed on first segment at display row %d", m.YOffset())
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "ne") || !strings.Contains(view, "edle") {
		t.Fatalf("matching segments are still off screen: %q", view)
	}
}

func TestWrappedDeepMatchTracksTabsAndWideGraphemes(t *testing.T) {
	m := newWrapMarkerModel(18, 4, true)
	line := wrapSourceLine(diff.Addition, "\t  界"+strings.Repeat("x", 100)+"needle")
	m.SetFile(&diff.File{Lines: []diff.Line{line}})
	if got, _ := m.Search("needle"); got != 1 {
		t.Fatalf("found %d matches, want 1", got)
	}
	m.matchIdx = 0
	m.showMatch(false)
	match := m.matches[0]
	cell := m.sourceCellAtByte(line.Text, match.Start)
	segment := -1
	for i, piece := range m.wrappedPieces(0) {
		if cell >= piece.from && cell < piece.to {
			segment = i
			break
		}
	}
	if segment < 0 {
		t.Fatal("wide/tabbed match has no source segment")
	}
	if target := m.displayLineOf(0) + segment; target < m.YOffset() || target >= m.YOffset()+m.vpHeight() {
		t.Fatalf("wide/tabbed matching segment %d is outside viewport", target)
	}
}

func TestWrappedMouseSelectionUsesRawContinuationOffsets(t *testing.T) {
	m := newWrapMarkerModel(20, 8, false)
	line := "+" + strings.Repeat("x", 160) + "needle"
	m.SetFile(&diff.File{Lines: []diff.Line{{Kind: diff.Addition, New: 1, Text: line}}})
	needleCell := m.sourceCellAtByte(line, strings.Index(line, "needle"))
	pieces := m.wrappedPieces(0)
	segment := -1
	var piece wrapPiece
	for i, candidate := range pieces {
		if needleCell >= candidate.from && needleCell < candidate.to {
			segment, piece = i, candidate
			break
		}
	}
	if segment < 0 {
		t.Fatal("needle has no wrapped segment")
	}
	base := m.barWidth() + m.gut.prefixCells() + m.foldMarkerWidth(0)
	if piece.continuation {
		start, marked := m.continuationStart(0, m.rowAt(0).line, m.wrapContentWidth())
		if !marked {
			t.Fatal("long source did not use a continuation prefix")
		}
		base += start + wrapContinuationPrefixCells
	}
	start := base + needleCell - piece.from
	display := m.displayLineOf(0) + segment
	m.StartReadSelectionDisplay(display, start)
	endCell := needleCell + len("needle")
	for i, candidate := range pieces {
		if endCell <= candidate.to {
			endBase := m.barWidth() + m.gut.prefixCells() + m.foldMarkerWidth(0)
			if candidate.continuation {
				contStart, _ := m.continuationStart(0, m.rowAt(0).line, m.wrapContentWidth())
				endBase += contStart + wrapContinuationPrefixCells
			}
			m.ExtendReadSelectionDisplay(m.displayLineOf(0)+i, endBase+endCell-candidate.from)
			break
		}
	}
	if got := m.SelectionText(); got != "needle" {
		t.Fatalf("continuation selection = %q, want needle", got)
	}
}

func TestCombinedSelectionRemovesAllDiffSignColumns(t *testing.T) {
	const raw = "diff --cc merge.go\n" +
		"index 111,222..333\n" +
		"--- a/merge.go\n" +
		"+++ b/merge.go\n" +
		"@@@ -1,1 -1,1 +1,1 @@@\n" +
		"++  ++literal\n"
	f := diff.Aggregate([]*diff.File{diff.Parse(raw).Files[0]})
	m := New(false, styles.New())
	m.SetSize(120, 8)
	m.SetFile(f)
	row := -1
	for i, candidate := range m.rows {
		if candidate.line.Text == "++  ++literal" {
			row = i
			break
		}
	}
	if row < 0 {
		t.Fatal("combined addition fixture is missing")
	}
	m.StartReadSelection(row, 0)
	m.ExtendReadSelection(row, 1000)
	if got, want := m.SelectionText(), "  ++literal"; got != want {
		t.Fatalf("combined selection = %q, want %q", got, want)
	}
}

func TestDisplayOffsetsSurviveScrollAndCursorRestore(t *testing.T) {
	m := newWrapMarkerModel(20, 3, false)
	m.SetFile(&diff.File{Lines: []diff.Line{{Kind: diff.Addition, New: 1, Text: "+" + strings.Repeat("x", 260)}}})
	m.SetScroll(8)
	if m.YOffset() != 8 {
		t.Fatalf("SetScroll produced %d, want display row 8 out of %d", m.YOffset(), m.scrollRows())
	}

	m = newWrapMarkerModel(20, 3, false)
	m.SetSelectable(true)
	lines := []diff.Line{{Kind: diff.HunkHeader, Text: "@@ source"}}
	for i := range 8 {
		lines = append(lines, diff.Line{Kind: diff.Addition, New: i + 1, Text: "+" + strings.Repeat("x", 90)})
	}
	m.SetFile(&diff.File{Lines: lines})
	m.ClearCursor()
	top := 5
	want := m.displayLineOf(m.rowForDiffLine(top))
	if want <= top {
		t.Fatal("restore fixture did not produce expanded display rows")
	}
	m.RestoreCursor(CursorAnchor{Top: top, HasLine: true, Line: stage.NewPost(top), Row: m.rowForDiffLine(top)})
	if m.YOffset() != want {
		t.Fatalf("cursor restore offset = %d, want display row %d", m.YOffset(), want)
	}
}

func TestWrapGeometryMatchesPiecesForControlsAndWideText(t *testing.T) {
	texts := []string{"界", "e\u0301🙂", "\x00\x07", "\u200b", "\t界\u200b"}
	for _, width := range []int{1, 2, 3, 8} {
		for _, text := range texts {
			m := New(false, styles.New())
			m.SetLineNumbers(false)
			m.SetWrap(true)
			m.SetSize(width, 20)
			m.SetFile(&diff.File{Lines: []diff.Line{{Kind: diff.HunkHeader, Text: "@@"}, {Kind: diff.Addition, New: 1, Text: "+" + text}}})
			for row := range m.nrows() {
				pieces := m.wrappedPieces(row)
				if got, want := len(pieces), m.wrapPrefix[row+1]-m.wrapPrefix[row]; got != want {
					t.Fatalf("width %d text %q row %d has %d pieces, metadata has %d", width, text, row, got, want)
				}
			}
			for _, line := range strings.Split(ansi.Strip(m.View()), "\n") {
				if got := ansi.StringWidth(line); got > width {
					t.Fatalf("width %d text %q rendered %d cells: %q", width, text, got, line)
				}
			}
		}
	}
}
