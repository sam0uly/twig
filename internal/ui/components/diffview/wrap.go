package diffview

import (
	"sort"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/parser"

	"samouly.fun/twig/internal/diff"
)

// softWrapRow maps one viewport display line back to its logical row. Source
// continuations are rendered ahead of the viewport so they can carry a hanging
// prefix whose column comes from the originating row, rather than from the
// fixed-width line-number gutter.
type softWrapRow struct {
	row          int
	continuation bool
}

type wrapPiece struct {
	text         string
	from, to     int
	continuation bool
}

func isWrapSource(kind diff.LineKind) bool {
	return kind == diff.Context || isDiffChange(kind)
}

func (m Model) sourceStartColumnForSource(src rowSource, l diff.Line) int {
	signCols := src.signColumns()
	indentStart := min(signCols, len(l.Text))
	indentEnd := indentStart
	for indentEnd < len(l.Text) && (l.Text[indentEnd] == ' ' || l.Text[indentEnd] == '\t') {
		indentEnd++
	}
	return signCols + tabDisplayWidth(l.Text[indentStart:indentEnd])
}

// wrapContinuationPadding is visual-only: one measured arrow cell followed by
// one blank display cell before continuation source text.
const wrapContinuationPadding = wrapContinuationMarker + " "

var wrapContinuationPrefixCells = ansi.StringWidth(wrapContinuationPadding)

// continuationStart clamps only pathological indentation that cannot fit in
// the visible row. Two cells remain after the arrow and its blank gap for a
// wide source grapheme, so every continuation makes progress.
func (m Model) continuationStart(row int, l diff.Line, width int) (int, bool) {
	return m.continuationStartForSource(m.sourceAt(row), l, width)
}

func (m Model) continuationStartForSource(src rowSource, l diff.Line, width int) (int, bool) {
	if width < wrapContinuationPrefixCells+2 || m.split || !isWrapSource(l.Kind) {
		return 0, false
	}
	return min(m.sourceStartColumnForSource(src, l), width-wrapContinuationPrefixCells-2), true
}

func wrapCutCount(width, cells int) int {
	if width <= 0 {
		return 0
	}
	return max(1, (cells+width-1)/width)
}

func plainWrapPieces(rendered string, width int) []wrapPiece {
	stops := wrapStopsOf(rendered)
	cells := stops.total
	pieces := make([]wrapPiece, 0, wrapCutCount(width, cells))
	for from := 0; from < cells || from == 0; {
		left, right, used := stops.span(from, from+width)
		segment := stops.cut(left, right, width)
		pieces = append(pieces, wrapPiece{text: segment, from: from, to: from + used})
		if cells == 0 {
			break
		}
		next := from + used
		if next <= from {
			next = min(from+width, cells)
		}
		from = next
	}
	return pieces
}

func clipWrapText(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if ansi.StringWidth(text) > width {
		return ansi.Cut(text, 0, width)
	}
	return text
}

func continuationWrapPieces(rendered string, textWidth, first, rest int) []wrapPiece {
	var pieces []wrapPiece
	capacity := first
	stops := wrapStopsOf(rendered)
	for from := 0; from < textWidth || from == 0; {
		left, right, used := stops.span(from, min(textWidth, from+capacity))
		segment := stops.cut(left, right, capacity)
		pieces = append(pieces, wrapPiece{
			text:         segment,
			from:         from,
			to:           from + used,
			continuation: len(pieces) > 0,
		})
		if from+used >= textWidth || textWidth == 0 {
			break
		}
		if used == 0 {
			used = min(capacity, textWidth-from)
		}
		from += used
		capacity = rest
	}
	return pieces
}

func (m Model) softWrapPieces(row int, rendered string) []wrapPiece {
	width := max(1, m.wrapContentWidth()-m.foldMarkerWidth(row))
	r := m.rowAt(row)
	var pieces []wrapPiece
	if r.pre || m.split {
		pieces = plainWrapPieces(rendered, width)
	} else {
		l := r.line
		if !isWrapSource(l.Kind) {
			pieces = plainWrapPieces(rendered, width)
		} else {
			start, marked := m.continuationStart(row, l, width)
			textWidth := min(ansi.StringWidth(rendered), tabDisplayWidth(l.Text))
			switch {
			case textWidth <= width:
				segment := ansi.Cut(rendered, 0, textWidth)
				pieces = []wrapPiece{{text: segment, from: 0, to: ansi.StringWidth(segment)}}
			case !marked:
				pieces = plainWrapPieces(rendered, width)
			default:
				rest := width - start - wrapContinuationPrefixCells
				pieces = continuationWrapPieces(rendered, textWidth, width, rest)
				for i := 1; i < len(pieces); i++ {
					prefix := strings.Repeat(" ", start) + wrapContinuationPadding
					base := m.lineStyles(l).Foreground(m.styles.HunkEdge().GetForeground())
					pieces[i].text = base.Render(prefix) + pieces[i].text
				}
			}
		}
		for i := range pieces {
			pieces[i].text = m.padWrapSegment(pieces[i].text, l, width)
		}
	}
	if foldWidth := m.foldMarkerWidth(row); foldWidth > 0 {
		for i := range pieces {
			prefix := m.foldContinuationMarker(row, foldWidth)
			if i == 0 {
				prefix = m.foldMarker(row)
			}
			pieces[i].text = clipWrapText(prefix+pieces[i].text, m.wrapContentWidth())
		}
	}
	return pieces
}

// padWrapSegment restores a background wash after source-only cutting. The
// logical rendered row retains its original padding and remains marker-free.
func (m Model) padWrapSegment(segment string, l diff.Line, width int) string {
	pad := width - ansi.StringWidth(segment)
	if pad <= 0 {
		return segment
	}
	switch l.Kind {
	case diff.Addition, diff.Deletion:
		return segment + m.styles.PadSyntax(syntaxKind(l.Kind), pad)
	case diff.HunkHeader:
		base := m.lineStyles(l)
		if hasBackground(base) {
			return segment + base.Render(strings.Repeat(" ", pad))
		}
	case diff.Note:
		_, _, _, body := m.styles.Note(l.NoteTag)
		return segment + body.Render(strings.Repeat(" ", pad))
	}
	return segment
}

// wrapEscape is one ANSI escape sequence in a rendered line, at the byte
// offset it starts.
type wrapEscape struct {
	off int
	seq string
}

// wrapStop is one place soft wrap may cut: the display cell it sits after and
// the byte offset where the text after that cell resumes.
type wrapStop struct {
	cell int
	off  int
}

// wrapStops is the cut points of one rendered line: the display cell after
// every printable unit, and the escape sequences around them.
type wrapStops struct {
	text    string
	stops   []wrapStop
	escapes []wrapEscape
	total   int
}

// wrapStopsOf walks text once, recording a cut point after every printable cell
// and every grapheme cluster. ansi.Cut re-scans a line from its start for every
// piece, which made a minified 100k-column row cost seconds to measure; the same
// cuts are byte offsets found here.
func wrapStopsOf(text string) wrapStops {
	stops := make([]wrapStop, 0, len(text)/2+1)
	stops = append(stops, wrapStop{})
	escapes := make([]wrapEscape, 0, 8)
	cell := 0
	pstate := parser.GroundState
	for i := 0; i < len(text); {
		state, action := parser.Table.Transition(pstate, text[i])
		switch {
		case state == parser.Utf8State:
			cluster, width := ansi.FirstGraphemeCluster(text[i:], ansi.GraphemeWidth)
			i += len(cluster)
			cell += width
			stops = append(stops, wrapStop{cell: cell, off: i})
			pstate = parser.GroundState
		case action == parser.PrintAction:
			cell++
			i++
			stops = append(stops, wrapStop{cell: cell, off: i})
			pstate = state
		case action == parser.ExecuteAction:
			// A tab or other control takes no cells but is still text: it
			// stays with the cut it follows.
			i++
			stops[len(stops)-1].off = i
			pstate = state
		default:
			// An escape sequence runs until the parser is back in ground.
			from := i
			pstate = state
			i++
			for i < len(text) && pstate != parser.GroundState {
				state, _ = parser.Table.Transition(pstate, text[i])
				pstate = state
				i++
			}
			escapes = append(escapes, wrapEscape{off: from, seq: text[from:i]})
		}
	}
	return wrapStops{text: text, stops: stops, escapes: escapes, total: cell}
}

// at is the last cut point at or before cell, so a cut inside a wide cluster
// keeps the whole cluster, as ansi.Cut does.
func (w wrapStops) at(cell int) int {
	return sort.Search(len(w.stops), func(i int) bool { return w.stops[i].cell > cell }) - 1
}

// span is the byte range between two cell cuts, and the cells they cover. A
// control that follows the unit ending at the cut is kept on both sides, which
// is what ansi.Cut and ansi.TruncateLeft each did.
func (w wrapStops) span(from, to int) (left, right, used int) {
	li, ri := w.at(from), w.at(to)
	if li < 0 {
		li = 0
	}
	if ri < li {
		ri = li
	}
	left = w.stops[li].off
	right = w.stops[ri].off
	if right < left {
		right = left
	}
	return left, right, w.stops[ri].cell - w.stops[li].cell
}

// cut is the piece between two cell cuts. ansi.Cut re-emits every escape
// sequence around the cut, so styles stay open or closed across pieces; the
// stops copy them from their places in the line.
func (w wrapStops) cut(left, right, capacity int) string {
	var b strings.Builder
	for _, e := range w.escapes {
		if e.off < left {
			b.WriteString(e.seq)
		}
	}
	b.WriteString(clipWrapText(w.text[left:right], capacity))
	for _, e := range w.escapes {
		if e.off >= right {
			b.WriteString(e.seq)
		}
	}
	return b.String()
}
