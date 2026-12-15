package diffview

import (
	"fmt"
	"image/color"
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/syntax"
	"samouly.fun/twig/internal/ui/styles"
)

func newWashTestModel(width int, lines []diff.Line, wrap, split, syntaxOn bool) Model {
	m := New(false, styles.New())
	m.SetSize(width, 8)
	m.SetLineNumbers(false)
	m.SetSyntax(syntaxOn)
	m.SetWrap(wrap)
	m.SetSplit(split)
	m.SetFile(&diff.File{Lines: lines})
	return m
}

func renderedCells(s string) []uv.Line {
	return uv.NewStyledString(s).Lines(ansi.GraphemeWidth)
}

func equalColors(a, b color.Color) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}

func requireWash(t *testing.T, cells uv.Line, from, to int, want color.Color, label string) {
	t.Helper()
	if from < 0 || to < from || to > len(cells) {
		t.Fatalf("%s: cell range [%d,%d) is outside %d rendered cells", label, from, to, len(cells))
	}
	for x := from; x < to; x++ {
		if got := cells[x].Style.Bg; !equalColors(got, want) {
			t.Fatalf("%s: cell %d background = %v, want %v (content %q)", label, x, got, want, cells[x].Content)
		}
	}
}

func requireRenderedCell(t *testing.T, cells uv.Line, at int, want, label string) {
	t.Helper()
	if at < 0 || at >= len(cells) {
		t.Fatalf("%s: cell %d is outside %d rendered cells", label, at, len(cells))
	}
	expected := renderedCells(want)[0][0]
	got := cells[at]
	if got.Content != expected.Content || !equalColors(got.Style.Fg, expected.Style.Fg) || !equalColors(got.Style.Bg, expected.Style.Bg) {
		t.Fatalf("%s: cell %d = %q (fg %v, bg %v), want %q (fg %v, bg %v)",
			label, at, got.Content, got.Style.Fg, got.Style.Bg, expected.Content, expected.Style.Fg, expected.Style.Bg)
	}
}

func changeWashCases() []struct {
	name string
	kind diff.LineKind
	sign string
	syn  int
} {
	return []struct {
		name string
		kind diff.LineKind
		sign string
		syn  int
	}{
		{name: "addition", kind: diff.Addition, sign: "+", syn: styles.SyntaxAdd},
		{name: "deletion", kind: diff.Deletion, sign: "-", syn: styles.SyntaxDel},
	}
}

func TestUnifiedChangeWashFillsPlainRows(t *testing.T) {
	for _, tc := range changeWashCases() {
		for _, syntaxOn := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/syntax=%t", tc.name, syntaxOn), func(t *testing.T) {
				line := diff.Line{Kind: tc.kind, Text: tc.sign + "new"}
				m := newWashTestModel(24, []diff.Line{line}, false, false, syntaxOn)
				lines := renderedCells(m.View())
				want := m.styles.Syntax(tc.syn, syntax.Plain).GetBackground()
				requireWash(t, lines[0], tabDisplayWidth(line.Text), m.rowBudget(), want, "plain row padding")
			})
		}
	}
}

func TestUnifiedChangeWashSurvivesHorizontalScrolling(t *testing.T) {
	for _, tc := range changeWashCases() {
		t.Run(tc.name, func(t *testing.T) {
			lines := []diff.Line{
				{Kind: diff.Context, Text: " " + strings.Repeat("c", 60)},
				{Kind: tc.kind, Text: tc.sign + "new"},
			}
			m := newWashTestModel(24, lines, false, false, true)
			m.vp.SetXOffset(12)
			if got := m.vp.XOffset(); got != 12 {
				t.Fatalf("horizontal offset = %d, want 12", got)
			}
			rendered := renderedCells(m.View())
			want := m.styles.Syntax(tc.syn, syntax.Plain).GetBackground()
			// The short change is scrolled completely out of view. Every code
			// cell is therefore padding and must retain its row wash.
			requireWash(t, rendered[1], 0, m.rowBudget(), want, "scrolled row")
		})
	}
}

func TestUnifiedChangeWashFillsWrappedRows(t *testing.T) {
	for _, tc := range changeWashCases() {
		for _, syntaxOn := range []bool{false, true} {
			for _, test := range []struct {
				name string
				text string
			}{
				{name: "single segment", text: "new"},
				{name: "empty source", text: ""},
				{name: "continuation", text: strings.Repeat("x", 25)},
			} {
				t.Run(fmt.Sprintf("%s/syntax=%t/%s", tc.name, syntaxOn, test.name), func(t *testing.T) {
					line := diff.Line{Kind: tc.kind, Text: tc.sign + test.text}
					m := newWashTestModel(20, []diff.Line{line}, true, false, syntaxOn)
					lines := renderedCells(m.View())
					want := m.styles.Syntax(tc.syn, syntax.Plain).GetBackground()
					for segment := range m.vp.TotalLineCount() {
						requireWash(t, lines[segment], 0, m.rowBudget(), want, fmt.Sprintf("visual segment %d", segment))
					}
				})
			}
		}
	}
}

func TestUnifiedChangeWashWrapsWideAndTabbedText(t *testing.T) {
	for _, tc := range changeWashCases() {
		t.Run(tc.name, func(t *testing.T) {
			// After fixed-width tab expansion this occupies 12 cells. With seven
			// code cells per row, the second holds "🙂abc" and two padding cells.
			line := diff.Line{Kind: tc.kind, Text: tc.sign + "\t界🙂abc"}
			m := newWashTestModel(9, []diff.Line{line}, true, false, true)
			lines := renderedCells(m.View())
			want := m.styles.Syntax(tc.syn, syntax.Plain).GetBackground()
			// Ultraviolet indexes graphemes here, not the extra terminal cell of
			// each wide glyph. Check every styled grapheme and ANSI display width.
			requireWash(t, lines[1], 0, len(lines[1])-1, want, "wide continuation")
			requireRenderedCell(t, lines[1], len(lines[1])-1, m.styles.ScrollTrack("│"), "wide continuation scrollbar")
			if got := ansi.StringWidth(strings.Split(ansi.Strip(m.View()), "\n")[1]); got != m.rowBudget()+scrollbarSize {
				t.Fatalf("wide continuation width = %d, want %d", got, m.rowBudget())
			}
		})
	}
}

func TestUnifiedChangeWashDoesNotAddExactWidthContinuation(t *testing.T) {
	m := newWashTestModel(20, nil, true, false, true)
	line := diff.Line{Kind: diff.Addition, Text: "+" + strings.Repeat("x", m.changeCodeWidth(0)-1)}
	m.SetFile(&diff.File{Lines: []diff.Line{line}})
	if got := m.vp.TotalLineCount(); got != 1 {
		t.Fatalf("exact-width row has %d visual lines, want 1", got)
	}
	lines := renderedCells(m.View())
	want := m.styles.Syntax(styles.SyntaxAdd, syntax.Plain).GetBackground()
	requireWash(t, lines[0], 0, m.rowBudget(), want, "exact-width row")
}

func TestUnifiedWrappedWashKeepsGutterCursorAndSearch(t *testing.T) {
	line := diff.Line{Kind: diff.Addition, New: 1, Text: "+" + strings.Repeat("x", 16)}
	m := newWashTestModel(20, []diff.Line{line}, true, false, true)
	m.SetLineNumbers(true)
	m.SetSelectable(true)
	m.SetCursorFocus(true)
	if !m.CursorTo(0) {
		t.Fatal("could not place the staging cursor")
	}
	m.matches = []Match{{Line: 0, Start: 1, End: 4}}
	m.matchIdx = -1
	m.rebuild()

	lines := renderedCells(m.View())
	codeStart := m.barWidth() + m.gut.cells()
	codeWidth := m.changeCodeWidth(0)
	requireWash(t, lines[0], codeStart+1, codeStart+4, m.styles.SearchHi().GetBackground(), "search overlay")
	addBg := m.styles.Syntax(styles.SyntaxAdd, syntax.Plain).GetBackground()
	requireWash(t, lines[1], codeStart+3, codeStart+codeWidth, addBg, "continuation padding with gutters")
	if got := ansi.Strip(m.View()); !strings.Contains(strings.Split(got, "\n")[0], "┃") {
		t.Fatalf("staging cursor is missing from the wrapped row: %q", got)
	}
}

func TestSplitChangeWashStillFillsOwningColumns(t *testing.T) {
	for _, syntaxOn := range []bool{false, true} {
		t.Run(fmt.Sprintf("syntax=%t", syntaxOn), func(t *testing.T) {
			m := newWashTestModel(25, []diff.Line{
				{Kind: diff.Deletion, Text: "-old"},
				{Kind: diff.Addition, Text: "+new"},
			}, false, true, syntaxOn)
			leftW, rightW := splitColumnWidths(m.rowBudget())
			lines := renderedCells(m.View())
			delBg := m.styles.Syntax(styles.SyntaxDel, syntax.Plain).GetBackground()
			addBg := m.styles.Syntax(styles.SyntaxAdd, syntax.Plain).GetBackground()
			requireWash(t, lines[0], 4, leftW, delBg, "deleted column padding")
			rightStart := leftW + 1
			requireWash(t, lines[0], rightStart+4, rightStart+rightW, addBg, "added column padding")
			if got := lines[0][leftW].Style.Bg; got != nil {
				t.Fatalf("split separator background = %v, want no wash", got)
			}
		})
	}
}

func TestSplitMissingSideKeepsFiller(t *testing.T) {
	m := newWashTestModel(25, []diff.Line{{Kind: diff.Addition, Text: "+new"}}, false, true, true)
	leftW, _ := splitColumnWidths(m.rowBudget())
	lines := renderedCells(m.View())
	for x := range leftW {
		cell := lines[0][x]
		if cell.Content != "╱" || cell.Style.Bg != nil {
			t.Fatalf("missing-side cell %d = %q with background %v, want unwashed split filler", x, cell.Content, cell.Style.Bg)
		}
	}
}
