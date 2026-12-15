package diffview

import (
	"sort"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/stage"
)

// ItemKind names what the staging cursor sits on, which is what a keystroke acts
// on: one verb covers a file, a hunk and a line, with no mode to be in.
type ItemKind uint8

// The things the cursor can rest on.
const (
	// ItemNone is a row nothing can act on: context, a note, an end-of-file marker.
	ItemNone ItemKind = iota
	// ItemFile is the file's own header row.
	ItemFile
	// ItemHunk is a hunk header.
	ItemHunk
	// ItemLine is an added or a deleted line.
	ItemLine
)

// Item is the object under the cursor.
type Item struct {
	Kind ItemKind
	// Hunk is the file-local hunk index for a line, the document-wide one for a hunk
	// header: a hunk is always resolved through its rows, never by the index.
	Hunk int
	// Line is set when Kind is ItemLine.
	Line diff.Line
}

// barWidth is the column the staging gutter reserves. Reserving rather than
// inserting it keeps the code from shifting sideways when the cursor moves.
func (m Model) barWidth() int {
	if !m.selectable && m.readAnchor() < 0 {
		return 0
	}
	return 1
}

// rowFile is the file a row belongs to: the one on screen, or the block's own in
// a document.
func (m Model) rowFile(row int) *diff.File {
	if m.doc != nil {
		return m.doc.fileForRow(m.logicalAt(row))
	}
	return m.file
}

// CursorFile is the file the cursor's rows belong to.
func (m Model) CursorFile() (string, bool) {
	if !m.HasCursor() {
		return "", false
	}
	if f := m.rowFile(m.cursor); f != nil {
		return f.Path(), true
	}
	return "", false
}

// CursorDiffFile is the diff the cursor's rows belong to, for a discard preview.
func (m Model) CursorDiffFile() *diff.File {
	if !m.HasCursor() {
		return nil
	}
	return m.rowFile(m.cursor)
}

// isBandRow reports whether a row is a file's separator band.
func (m Model) isBandRow(row int) bool {
	if m.doc == nil {
		row = m.logicalAt(row)
		return row >= 0 && row == m.fileHeaderRow()
	}
	row = m.logicalAt(row)
	i := sort.SearchInts(m.fileBands, row)
	return i < len(m.fileBands) && m.fileBands[i] == row
}

// SetSelectable turns the staging cursor on or off. A virtual document keeps the
// plain reader.
func (m *Model) SetSelectable(on bool) {
	if m.selectable == on {
		return
	}
	m.selectable = on
	if !on {
		m.cursor, m.anchor = -1, -1
		m.pending = stage.NewSelection()
	} else {
		m.clearReadSelection()
	}
	// The gutter is part of the width now, so a pane that gains or loses the
	// cursor has to re-wrap around it.
	if m.wrapMode() {
		m.applyWrap()
		m.invalidateWrap(true)
		m.rebuild()
	}
}

// Selectable reports whether the staging cursor is available.
func (m Model) Selectable() bool { return m.selectable }

// SetReadRail turns the fold trail on or off. It marks the section a reader is
// in, so it belongs to the panes that have no staging cursor to show instead.
func (m *Model) SetReadRail(on bool) {
	if m.readRail == on {
		return
	}
	m.readRail = on
	m.cache.reset()
	if m.wrapMode() {
		m.applyWrap()
		m.invalidateWrap(true)
		m.rebuild()
		return
	}
	// The rail takes a cell from every row, which can add a horizontal scrollbar
	// and so a row of height.
	m.vp.SetWidth(m.vpWidth())
	m.vp.SetHeight(m.vpHeight())
}

// SetSelectMode switches between applying each keystroke at once and marking
// lines to apply together.
func (m *Model) SetSelectMode(on bool) { m.selectMode = on }

// SelectMode reports which apply model is in force.
func (m Model) SelectMode() bool { return m.selectMode }

// CursorRow is the row the cursor sits on, or -1.
func (m Model) CursorRow() int { return m.cursor }

// HasCursor reports whether the cursor has been placed.
func (m Model) HasCursor() bool { return m.cursor >= 0 && m.cursor < m.nrows() }

// SetBorderless turns muted unfocused rendering on or off. Bordered panes keep
// full colours and use their border as the focus affordance.
func (m *Model) SetBorderless(on bool) {
	if m.borderless == on {
		// Normalize stale focus state if this was already a bordered view.
		if !on && !m.gut.focused {
			m.gut.focused = true
			m.cache.reset()
			if m.wrapMode() {
				m.pushContent()
			}
		}
		return
	}
	m.borderless = on
	m.gut.focused = true
	m.cache.reset()
	if m.wrapMode() {
		m.pushContent()
	}
}

// SetCursorFocus says whether this pane holds the keys; muted content and the bar
// regain their colors when focused, without moving the cursor. Muting is only
// active in borderless mode.
func (m *Model) SetCursorFocus(on bool) {
	focused := !m.borderless || on
	if m.cursorOn == on && m.gut.focused == focused {
		return
	}
	m.cursorOn = on
	if m.gut.focused != focused {
		m.gut.focused = focused
		m.cache.reset()
		if m.wrapMode() {
			m.pushContent()
		}
	}
}

// CursorOn reports whether the bar is drawn bright.
func (m Model) CursorOn() bool { return m.cursorOn }

// StartReadSelection places the reading rail on a row and begins a drag.
func (m *Model) StartReadSelection(row, col int) {
	m.startReadSelectionSegment(row, 0, col)
}

func (m *Model) startReadSelectionSegment(row, segment, col int) {
	if m.nrows() == 0 || row < 0 {
		return
	}
	row = max(0, min(row, m.nrows()-1))
	m.readSide = -1
	if m.split {
		m.readSide = 0
		markerW := m.foldMarkerWidth(row)
		leftW, _ := splitColumnWidths(m.rowBudget() - markerW)
		if col-m.barWidth()-markerW >= leftW {
			m.readSide = 1
		}
	}
	m.readStart = m.logicalAt(row)
	m.readStartCol = m.contentColumnSegment(row, segment, col, m.readSide)
	m.readEnd, m.readEndCol = m.readStart, m.readStartCol
	m.readDragging, m.readMoved = true, false
	m.cache.reset()
	if m.wrapMode() {
		m.applyWrap()
	}
}

// ExtendReadSelection grows the mouse selection to a row and column.
func (m *Model) ExtendReadSelection(row, col int) {
	m.extendReadSelectionSegment(row, 0, col)
}

func (m *Model) extendReadSelectionSegment(row, segment, col int) {
	if !m.readDragging || m.nrows() == 0 || row < 0 {
		return
	}
	row = max(0, min(row, m.nrows()-1))
	logical := m.logicalAt(row)
	col = m.contentColumnSegment(row, segment, col, m.readSide)
	if logical != m.readStart || col != m.readStartCol {
		m.readMoved = true
	}
	m.readEnd, m.readEndCol = logical, col
	m.cache.reset()
}

func (m Model) contentColumnSegment(row, segment, col, side int) int {
	if m.wrapMode() && row >= 0 && row < m.nrows() {
		pieces := m.wrappedPieces(row)
		if segment >= 0 && segment < len(pieces) {
			piece := pieces[segment]
			base := m.barWidth() + m.gut.prefixCells() + m.foldMarkerWidth(row)
			if piece.continuation {
				r := m.rowAt(row)
				width := max(1, m.wrapContentWidth()-m.foldMarkerWidth(row))
				start, marked := m.continuationStart(row, r.line, width)
				if marked {
					base += start + wrapContinuationPrefixCells
				}
			}
			cell := min(max(col-base, 0), max(0, piece.to-piece.from))
			return piece.from + cell
		}
	}
	markerW := m.foldMarkerWidth(row)
	base := m.barWidth() + markerW
	var contentW int
	if m.split {
		leftW, rightW := splitColumnWidths(m.rowBudget() - markerW)
		gut := 0
		if m.showLineNumbers {
			gut = m.gut.numW + 1
		}
		if side == 1 {
			base += leftW + 1
			contentW = max(1, rightW-gut)
		} else {
			contentW = max(1, leftW-gut)
		}
		base += gut
	} else {
		gutter := m.gut.prefixCells()
		base += gutter
		contentW = max(1, m.rowBudget()-markerW-gutter)
	}
	screen := min(max(col, base), base+max(0, contentW)-1)
	return max(0, screen-base+m.vp.XOffset())
}

func (m Model) readRowText(logical int) string {
	return m.readRowTextSide(logical, -1)
}

func (m Model) readRowTextSide(logical, side int) string {
	display := m.displayOfLogical(logical)
	if display < 0 {
		return ""
	}
	r := m.rowAt(display)
	if r.pre {
		return ansi.Strip(r.text)
	}
	if m.split {
		if side == 0 {
			return r.left.Text
		}
		if side == 1 {
			return r.right.Text
		}
		var parts []string
		if r.hasLeft {
			parts = append(parts, r.left.Text)
		}
		if r.hasRight {
			parts = append(parts, r.right.Text)
		}
		return strings.Join(parts, " ")
	}
	return r.line.Text
}

func (m Model) selectionSpan(row, side int) (int, int, bool) {
	if m.readStart < 0 || m.readEnd < 0 {
		return 0, 0, false
	}
	logical := m.logicalAt(row)
	fromRow, toRow := m.readStart, m.readEnd
	fromCol, toCol := m.readStartCol, m.readEndCol
	if fromRow > toRow || (fromRow == toRow && fromCol > toCol) {
		fromRow, toRow = toRow, fromRow
		fromCol, toCol = toCol, fromCol
	}
	if logical < fromRow || logical > toRow {
		return 0, 0, false
	}
	if m.split && side != m.readSide {
		return 0, 0, false
	}
	text := m.readRowTextSide(logical, m.readSide)
	start, end := 0, len(text)
	if logical == fromRow {
		start = columnByte(text, fromCol)
	}
	if logical == toRow {
		end = columnByte(text, toCol)
	}
	if start > end {
		start, end = end, start
	}
	if start == 0 {
		start = min(m.selectionSignSkip(logical, m.readSide, text), end)
	}
	return start, end, start < end
}

// signSkip is the width of a row's diff sign. A selection that starts at the
// row's left edge begins after it, because the sign names the change rather than
// its text and the copied text leaves it out too.
func (m Model) selectionSignSkip(logical, side int, text string) int {
	display := m.displayOfLogical(logical)
	if display < 0 {
		return 0
	}
	r := m.rowAt(display)
	line := r.line
	if m.split {
		switch side {
		case 0:
			line = r.left
		case 1:
			line = r.right
		}
	}
	if !isWrapSource(line.Kind) {
		return 0
	}
	return min(m.sourceAt(display).signColumns(), len(text))
}

func columnByte(text string, col int) int {
	if col <= 0 {
		return 0
	}
	used := 0
	for i, r := range text {
		w := ansi.StringWidth(string(r))
		if r == '\t' {
			w = 4
		}
		if used+w > col {
			return i
		}
		used += w
	}
	return len(text)
}

// FinishReadSelection ends a drag and returns its copied text when the mouse moved.
func (m *Model) FinishReadSelection() (string, bool) {
	if !m.readDragging {
		return "", false
	}
	m.readDragging = false
	if !m.readMoved {
		return "", false
	}
	text := m.SelectionText()
	m.clearReadSelection()
	return text, true
}

// SelectionText is the plain text of the current reading selection.
func (m Model) SelectionText() string {
	if m.readStart < 0 || m.readEnd < 0 {
		return ""
	}
	fromRow, toRow := m.readStart, m.readEnd
	fromCol, toCol := m.readStartCol, m.readEndCol
	if fromRow > toRow || (fromRow == toRow && fromCol > toCol) {
		fromRow, toRow = toRow, fromRow
		fromCol, toCol = toCol, fromCol
	}
	var b strings.Builder
	for row := fromRow; row <= toRow; row++ {
		text := m.readRowTextSide(row, m.readSide)
		start, end := 0, len(text)
		if row == fromRow {
			start = columnByte(text, fromCol)
		}
		if row == toRow {
			end = columnByte(text, toCol)
		}
		if start > end {
			start, end = end, start
		}
		segment := text[start:end]
		if start == 0 && segment != "" {
			segment = segment[m.selectionSignSkip(row, m.readSide, segment):]
		}
		b.WriteString(segment)
		if row < toRow {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// displayIndex is the row a logical row paints on, or -1 when a fold hides it.
func (m Model) displayIndex(logical int) int {
	if logical < 0 {
		return -1
	}
	if m.visibleRows == nil {
		if logical < m.logicalRows() {
			return logical
		}
		return -1
	}
	if i := sort.SearchInts(m.visibleRows, logical); i < len(m.visibleRows) && m.visibleRows[i] == logical {
		return i
	}
	return -1
}

// topRow is the row painted at the top of the viewport, following soft wrap's
// display lines back to the row they came from.
func (m Model) topRow() int {
	top := m.vp.YOffset()
	if !m.wrapMode() {
		return max(0, min(top, m.nrows()-1))
	}
	i := sort.SearchInts(m.wrapPrefix, top+1) - 1
	return max(0, min(i, m.nrows()-1))
}

// readAnchor is the fold anchor the commits rail marks: the section that owns
// the top of the viewport. Every way of moving the window (arrows, page keys,
// the wheel) carries it along, and it holds on a section while that section's
// rows fill the screen, even once its title has scrolled off. -1 when this is a
// staging pane or nothing folds.
func (m Model) readAnchor() int {
	if m.selectable || !m.readRail || m.nrows() == 0 {
		return -1
	}
	top := m.logicalAt(m.topRow())
	anchor := -1
	if len(m.noteRows) > 1 && m.displayIndex(0) >= 0 {
		anchor = 0
	}
	if i := sort.SearchInts(m.hunks, top+1) - 1; i >= 0 {
		if row := m.hunks[i]; row > anchor && m.displayIndex(row) >= 0 {
			anchor = row
		}
	}
	if i := sort.SearchInts(m.fileBands, top+1) - 1; i >= 0 {
		if row := m.fileBands[i]; row > anchor && m.displayIndex(row) >= 0 {
			anchor = row
		}
	}
	if anchor >= 0 {
		return anchor
	}
	// The view sits above every anchor: mark the first one below it, so the rail
	// still names where the diff starts.
	for row := m.topRow(); row < m.nrows(); row++ {
		if _, ok := m.foldKey(m.logicalAt(row)); ok {
			return m.logicalAt(row)
		}
	}
	return -1
}

// ReadRow is the logical row the commits rail marks, or -1.
func (m Model) ReadRow() int { return m.readAnchor() }

// readBarRow is the row the commits trail paints on: the anchor's own row while
// it is on screen, or the top row once the section's title has scrolled above the
// view, so the mark stays on the section the reader is in.
func (m Model) readBarRow() int {
	anchor := m.readAnchor()
	if anchor < 0 {
		return -1
	}
	display := m.displayIndex(anchor)
	if display < 0 {
		return -1
	}
	return max(display, m.topRow())
}

// ReadSelecting reports whether a mouse drag is in progress.
func (m Model) ReadSelecting() bool { return m.readDragging }

// ReadSelectionActive reports whether a mouse text selection exists.
func (m Model) ReadSelectionActive() bool { return m.readStart >= 0 }

// ClearReadSelection removes the mouse text selection.
func (m *Model) ClearReadSelection() { m.clearReadSelection() }

// SelectedText returns the full plain text of a V-selected line range.
func (m Model) SelectedText() (string, bool) {
	if !m.HasRange() {
		return "", false
	}
	from, to := min(m.anchor, m.cursor), max(m.anchor, m.cursor)
	var b strings.Builder
	for row := from; row <= to && row < m.nrows(); row++ {
		b.WriteString(m.readRowText(m.logicalAt(row)))
		if row < to {
			b.WriteByte('\n')
		}
	}
	return b.String(), true
}

func (m *Model) clearReadSelection() {
	if m.readStart < 0 && m.readEnd < 0 {
		return
	}
	m.readStart, m.readEnd = -1, -1
	m.readStartCol, m.readEndCol = 0, 0
	m.readDragging, m.readMoved = false, false
	m.cache.reset()
	if m.wrapMode() {
		m.applyWrap()
	}
}

// resetCursor drops the cursor when the document behind it changes.
func (m *Model) resetCursor() {
	m.cursor, m.anchor = -1, -1
	m.pending = stage.NewSelection()
	m.markPath = ""
	m.clearReadSelection()
}

// ClearCursor drops the cursor before the document is replaced.
func (m *Model) ClearCursor() { m.resetCursor() }

// linesAt returns the diff lines a row holds: split mode pairs two.
func (m Model) linesAt(row int) []diff.Line {
	if row < 0 || row >= m.nrows() {
		return nil
	}
	r := m.rowAt(row)
	if r.pre {
		return nil
	}
	if m.split {
		var out []diff.Line
		if r.hasLeft {
			out = append(out, r.left)
		}
		if r.hasRight {
			out = append(out, r.right)
		}
		return out
	}
	return []diff.Line{r.line}
}

// eachLine calls fn for every line a row holds, stopping at the first true. It
// is linesAt without the slice, for the scans that run over a whole document.
func (m Model) eachLine(row int, fn func(diff.Line) bool) bool {
	if row < 0 || row >= m.nrows() {
		return false
	}
	r := m.rowAt(row)
	if r.pre {
		return false
	}
	if m.split {
		if r.hasLeft && fn(r.left) {
			return true
		}
		if r.hasRight && fn(r.right) {
			return true
		}
		return false
	}
	return fn(r.line)
}

// hunkAtRow reports the file-local hunk whose header is on this row.
func (m Model) hunkAtRow(row int) (int, bool) {
	row = m.logicalAt(row)
	i := sort.SearchInts(m.hunks, row)
	if i < len(m.hunks) && m.hunks[i] == row {
		return i, true
	}
	return -1, false
}

// fileHeaderRow is the row holding the file's own header, or -1.
func (m Model) fileHeaderRow() int {
	if !m.hasFileHeader() || m.doc != nil {
		return -1
	}
	return len(m.noteRows)
}

// itemAt resolves a row to the object a keystroke would act on.
func (m Model) itemAt(row int) Item {
	if row < 0 || row >= m.nrows() {
		return Item{}
	}
	// A band and a hunk header are named by the layout, so they need no rows. Asking
	// a row for its file first would hide every row of an evicted block.
	if m.isBandRow(row) {
		return Item{Kind: ItemFile, Hunk: -1}
	}
	if h, ok := m.hunkAtRow(row); ok {
		return Item{Kind: ItemHunk, Hunk: h}
	}
	f := m.rowFile(row)
	if f == nil {
		return Item{}
	}
	for _, l := range m.linesAt(row) {
		if l.Kind == diff.Note {
			return Item{Kind: ItemLine, Hunk: m.hunkOfRow(row), Line: l}
		}
		if l.Kind != diff.Addition && l.Kind != diff.Deletion {
			continue
		}
		// The hunk is the last header above the row, which the layout already knows.
		// Asking the diff would walk and materialise every hunk body on the way.
		return Item{Kind: ItemLine, Hunk: m.hunkOfRow(row), Line: l}
	}
	return Item{}
}

// hunkOfRow names the hunk a row falls in: the last header above it, or -1.
func (m Model) hunkOfRow(row int) int {
	return sort.SearchInts(m.hunks, m.logicalAt(row)) - 1
}

// CursorItem is the object under the cursor.
func (m Model) CursorItem() Item { return m.itemAt(m.cursor) }

// nextItemRow finds the next actionable row in a direction, or -1.
func (m Model) nextItemRow(from, dir int) int {
	for row := from + dir; row >= 0 && row < m.nrows(); row += dir {
		if m.itemAt(row).Kind != ItemNone {
			return row
		}
	}
	return -1
}

// lastItemRow finds the last actionable row in the document, or -1.
func (m Model) lastItemRow() int {
	for row := m.nrows() - 1; row >= 0; row-- {
		if m.itemAt(row).Kind != ItemNone {
			return row
		}
	}
	return -1
}

// moveByPage moves the cursor a screenful, the way j and k move it a line. With a
// range anchored the selection is extended by the same amount.
func (m *Model) moveByPage(rows int) {
	dir, steps := 1, rows
	if rows < 0 {
		dir, steps = -1, -rows
	}
	if !m.HasCursor() && !m.PlaceCursor() {
		return
	}
	// A page walks over rows the document has not built yet, and a row whose
	// block is evicted answers nothing: without these blocks the cursor would
	// stop on a band or a hunk header instead of the line under it.
	m.materialiseSpan(m.logicalAt(m.cursor), m.logicalAt(m.cursor)+dir*m.vpHeight())
	if m.RangeActive() {
		m.ExtendCursor(dir * steps)
		return
	}
	m.MoveCursor(dir * steps)
}

// materialiseSpan builds every block the rows between two positions fall into,
// which is the span of a screen: the work a paint would do anyway.
func (m *Model) materialiseSpan(from, to int) {
	if m.doc == nil || len(m.fileBands) == 0 {
		return
	}
	lo, hi := min(from, to), max(from, to)
	for i, start := range m.fileBands {
		end := m.logicalRows() - 1
		if i+1 < len(m.fileBands) {
			end = m.fileBands[i+1] - 1
		}
		if end < lo || start > hi {
			continue
		}
		m.rowAt(start)
	}
}

// firstItemRow finds the first actionable row at or after from.
func (m Model) firstItemRow(from int) int {
	for row := max(0, from); row < m.nrows(); row++ {
		if m.itemAt(row).Kind != ItemNone {
			return row
		}
	}
	for row := max(0, from) - 1; row >= 0; row-- {
		if m.itemAt(row).Kind != ItemNone {
			return row
		}
	}
	return -1
}

// MoveCursor moves the cursor by delta actionable rows and drops any range. At the
// end of the diff it scrolls instead, so an arrow key is never dead.
func (m *Model) MoveCursor(delta int) bool {
	if !m.Selectable() || m.nrows() == 0 {
		return false
	}
	m.ClearRange()
	if m.cursor < 0 {
		return m.setCursor(m.firstItemRow(m.topRow()))
	}
	dir := 1
	if delta < 0 {
		dir, delta = -1, -delta
	}
	next := m.cursor
	moved := false
	for i := 0; i < delta; i++ {
		n := m.nextItemRow(next, dir)
		if n < 0 {
			// Nothing further that way: stop on the last item, or scroll if it could not
			// move at all.
			if !moved {
				return m.scrollPastEdge(dir)
			}
			break
		}
		next, moved = n, true
	}
	if !moved {
		return false
	}
	return m.setCursor(next)
}

// ExtendCursor moves the cursor and keeps the anchor. It stops at the ends of the
// document rather than scrolling: a range whose far end the reader cannot see is
// not one they can check.
func (m *Model) ExtendCursor(delta int) bool {
	if !m.Selectable() || m.nrows() == 0 || delta == 0 {
		return false
	}
	if !m.HasCursor() {
		if !m.PlaceCursor() {
			return false
		}
	}
	if m.anchor < 0 {
		m.anchor = m.cursor
	}
	dir, step := 1, delta
	if delta < 0 {
		dir, step = -1, -delta
	}
	// A range is one file's lines, not files.
	file := m.rowFile(m.anchor)
	next := m.cursor
	for i := 0; i < step; i++ {
		n := m.nextItemRow(next, dir)
		if n < 0 || m.rowFile(n) != file {
			break
		}
		next = n
	}
	return m.setCursor(next)
}

// StartRange anchors a range at the cursor and reports whether one is active.
func (m *Model) StartRange() bool {
	if !m.Selectable() || !m.HasCursor() {
		return false
	}
	m.anchor = m.cursor
	return true
}

// ClearRange drops an active range, keeping the cursor where it is.
func (m *Model) ClearRange() { m.anchor = -1 }

// RangeActive reports whether a range is anchored, even before it moves.
func (m Model) RangeActive() bool { return m.anchor >= 0 }

// HasRange reports whether more than one row is under selection.
func (m Model) HasRange() bool { return m.anchor >= 0 && m.anchor != m.cursor }

// scrollPastEdge scrolls one row when the cursor has nowhere left to go.
func (m *Model) scrollPastEdge(dir int) bool {
	if m.wrapMode() {
		m.ensureContent()
	}
	before := m.vp.YOffset()
	if dir > 0 {
		m.vp.ScrollDown(1)
	} else {
		m.vp.ScrollUp(1)
	}
	return m.vp.YOffset() != before
}

// CursorAnchor is where the cursor was, in a form that survives a reload.
type CursorAnchor struct {
	// Path is the file the cursor was in.
	Path string
	// Line is the change under the cursor, if it was on one.
	Line stage.Line
	// HasLine says whether Line was set.
	HasLine bool
	// Row is the row it sat on, used when the line is gone.
	Row int
	// Top is the diff line at the top of the viewport: restoring it keeps the screen
	// still when staging removes rows above the reader.
	Top int
}

// AnchorCursor records where the reader is: the top of the viewport and the
// change under the cursor.
func (m Model) AnchorCursor(path string) CursorAnchor {
	a := CursorAnchor{Path: path, Row: m.cursor, Top: m.TopLine()}
	if m.cursor < 0 {
		return a
	}
	if l, ok := stage.LineOf(m.CursorItem().Line); ok {
		a.Line, a.HasLine = l, true
	}
	return a
}

// PlaceCursor puts the cursor on the first change on screen, so a freshly opened
// file shows where the next keystroke lands. A change beats the file header, which
// acts on the whole file.
func (m *Model) PlaceCursor() bool {
	if !m.Selectable() || m.HasCursor() {
		return false
	}
	// What is on screen comes first, so opening a file does not scroll.
	top := m.topRow()
	bottom := min(m.nrows(), m.rowAtDisplay(m.vp.YOffset()+m.vpHeight()))
	for row := top; row < bottom; row++ {
		if m.itemAt(row).Kind == ItemLine {
			m.cursor = row
			return true
		}
	}
	for row := top; row < bottom; row++ {
		if m.itemAt(row).Kind == ItemHunk {
			m.cursor = row
			return true
		}
	}
	// Nothing visible: the changes are below the fold, so go to the next one.
	for row := bottom; row < m.nrows(); row++ {
		if m.itemAt(row).Kind == ItemLine {
			return m.setCursor(row)
		}
	}
	return false
}

// RestoreCursor puts the cursor back on the line it was on, or on the nearest
// change when that line is gone. It never falls back to the file header, and does
// nothing when the cursor is already placed.
func (m *Model) RestoreCursor(a CursorAnchor) {
	if !m.Selectable() || m.HasCursor() {
		return
	}
	// Put the top of the pane back first: a diff that lost rows above it would
	// otherwise slide everything the reader was looking at down the screen.
	if a.Top > 0 {
		m.JumpTo(m.displayLineOf(m.rowForDiffLine(a.Top)))
	}
	// A document holds several files, so the line alone does not name the place.
	inFile := func(row int) bool {
		if a.Path == "" {
			return true
		}
		f := m.rowFile(row)
		return f != nil && f.Path() == a.Path
	}
	if a.HasLine {
		for row := 0; row < m.nrows(); row++ {
			if !inFile(row) {
				continue
			}
			for _, l := range m.linesAt(row) {
				if key, ok := stage.LineOf(l); ok && key == a.Line {
					m.setCursor(row)
					return
				}
			}
		}
	}
	// The line is gone: continue from the next change, then the one before it.
	for row := max(0, a.Row); row < m.nrows(); row++ {
		if k := m.itemAt(row).Kind; inFile(row) && (k == ItemLine || k == ItemHunk) {
			m.setCursor(row)
			return
		}
	}
	for row := min(a.Row, m.nrows()) - 1; row >= 0; row-- {
		if k := m.itemAt(row).Kind; inFile(row) && (k == ItemLine || k == ItemHunk) {
			m.setCursor(row)
			return
		}
	}
}

// CursorToBand puts the cursor on the first thing that acts inside block i, so the
// sidebar and the pane name the same file.
func (m *Model) CursorToBand(i int) bool {
	if !m.Selectable() || !m.HasBand(i) {
		return false
	}
	start := m.displayOfLogical(m.fileBands[i])
	end := m.nrows()
	if i+1 < len(m.fileBands) {
		end = m.displayOfLogical(m.fileBands[i+1])
	}
	for row := max(0, start); row < min(end, m.nrows()); row++ {
		if k := m.itemAt(row).Kind; k == ItemLine || k == ItemHunk {
			return m.setCursor(row)
		}
	}
	return false
}

// CursorTo places the cursor on a row directly, which is what a click does.
func (m *Model) CursorTo(row int) bool {
	if !m.Selectable() {
		return false
	}
	if m.itemAt(row).Kind == ItemNone {
		return false
	}
	return m.setCursor(row)
}

// setCursor places the cursor and keeps it in view; the same row is not a move.
func (m *Model) setCursor(row int) bool {
	if row < 0 || row >= m.nrows() {
		return false
	}
	if row == m.cursor {
		return false
	}
	m.cursor = row
	m.CancelScroll()
	m.scrollCursorIntoView()
	return true
}

// scrollCursorIntoView glides the window only as far as the cursor needs. Wrapped
// rows are several display lines tall, so this asks the mapping that paints the bar
// rather than comparing row numbers.
func (m *Model) scrollCursorIntoView() {
	if m.cursor < 0 {
		return
	}
	h := m.vpHeight()
	y := m.vp.YOffset()
	line := m.displayLineOf(m.cursor)
	switch {
	case line < y:
		m.glideTo(line)
	case line >= y+h:
		m.glideTo(line - h + 1)
	}
}

// cursorInWindow reports whether the row the cursor names is on screen.
func (m Model) cursorInWindow() bool {
	if m.cursor < 0 {
		return false
	}
	line := m.displayLineOf(m.cursor)
	y := m.vp.YOffset()
	return line >= y && line < y+m.vpHeight()
}

// firstItemBetween finds the first actionable row whose display line is in
// [top, bottom), searching from the top down when dir is forward.
func (m Model) firstItemBetween(top, bottom, dir int) int {
	if dir > 0 {
		for row := m.rowAtDisplay(top); row < m.nrows() && m.displayLineOf(row) < bottom; row++ {
			if m.itemAt(row).Kind != ItemNone {
				return row
			}
		}
		return -1
	}
	// Search from the row that starts last inside the window, so a row whose
	// display line begins above the window is not mistaken for the bottom one.
	for row := min(m.rowAtDisplay(bottom), m.nrows()) - 1; row >= 0; row-- {
		if m.displayLineOf(row) < top {
			return -1
		}
		if m.itemAt(row).Kind != ItemNone {
			return row
		}
	}
	return -1
}

// rowAtDisplay is the first row that starts at or below a display line.
func (m Model) rowAtDisplay(line int) int {
	if !m.wrapMode() {
		return max(0, line)
	}
	return sort.Search(m.nrows(), func(i int) bool { return m.displayLineOf(i) >= line })
}

// keepCursorInView keeps a scroll that names no row honest: the cursor names what a
// keystroke acts on, so it is pulled to the nearest actionable row in the window.
// With a range anchored the window comes back instead, since the selection is not
// the scroll's to change.
func (m *Model) keepCursorInView() {
	if !m.Selectable() || !m.HasCursor() || m.cursorInWindow() {
		return
	}
	if m.RangeActive() {
		m.scrollCursorIntoView()
		return
	}
	top := m.vp.YOffset()
	bottom := top + m.vpHeight()
	dir := 1
	if m.displayLineOf(m.cursor) < top {
		dir = -1
	}
	if row := m.firstItemBetween(top, bottom, dir); row >= 0 {
		m.setCursor(row)
		return
	}
	// Nothing on screen can be acted on: bring the cursor's own rows back.
	m.scrollCursorIntoView()
}

// Selection is the set of changed lines the cursor names: the file on a band, the
// hunk on a header, the line on a change, every change in a range. A replacement is
// one decision, so a line brings its pair.
func (m Model) Selection() *stage.Selection {
	sel := stage.NewSelection()
	if !m.Selectable() || !m.HasCursor() {
		return sel
	}
	file := m.rowFile(m.cursor)
	if file == nil {
		return sel
	}
	from, to := m.cursor, m.cursor
	if m.HasRange() {
		from, to = min(m.anchor, m.cursor), max(m.anchor, m.cursor)
	}
	if from == to {
		switch item := m.itemAt(m.cursor); item.Kind {
		case ItemFile:
			return stage.AllSelection(file)
		case ItemHunk:
			// A hunk is named by its rows: a document numbers them across files.
			start, end := m.logicalHunkRows(item.Hunk)
			for row := start; row <= end; row++ {
				if !m.visible(row) {
					continue
				}
				if m.rowFile(row) != file {
					continue
				}
				for _, l := range m.linesAt(row) {
					if key, ok := stage.LineOf(l); ok {
						sel.Add(key)
					}
				}
			}
			return stage.Pair(file, sel)
		}
	}
	for row := from; row <= to; row++ {
		// A range stays in the file it started in: a row past a band is another file.
		if m.rowFile(row) != file {
			continue
		}
		for _, l := range m.linesAt(row) {
			if key, ok := stage.LineOf(l); ok {
				sel.Add(key)
			}
		}
	}
	return stage.Pair(file, sel)
}

// SelectionScope is the noun for what the cursor covers, for the footer.
func (m Model) SelectionScope() string {
	if m.HasRange() {
		return "range"
	}
	switch m.CursorItem().Kind {
	case ItemFile:
		return "file"
	case ItemHunk:
		return "hunk"
	case ItemLine:
		return "line"
	}
	return ""
}

// Pending is the set of lines marked in select mode.
func (m Model) Pending() *stage.Selection {
	if m.pending == nil {
		return stage.NewSelection()
	}
	return m.pending
}

// ToggleMark flips the pending state of what the cursor names, as one decision.
func (m *Model) ToggleMark() {
	sel := m.Selection()
	if sel.Empty() {
		return
	}
	path := ""
	if f := m.rowFile(m.cursor); f != nil {
		path = f.Path()
	}
	if m.pending == nil || m.markPath != path {
		// Marks belong to one file at a time: a selection names lines, not files.
		m.pending = stage.NewSelection()
		m.markPath = path
	}
	marked := false
	for _, l := range sel.Lines() {
		if m.pending.Has(l) {
			marked = true
			break
		}
	}
	if marked {
		m.pending.Difference(sel)
		return
	}
	m.pending.Merge(sel)
}

// ClearPending drops every mark.
func (m *Model) ClearPending() {
	m.pending = stage.NewSelection()
	m.markPath = ""
}

// rowPending reports whether a row holds a marked line.
func (m Model) rowPending(row int) bool {
	if m.pending == nil || m.pending.Empty() {
		return false
	}
	for _, l := range m.linesAt(row) {
		key, ok := stage.LineOf(l)
		if ok && m.pending.Has(key) {
			return true
		}
	}
	return false
}

// barAt renders the staging rail for one row, never the line itself, so the
// wash and syntax colours stay as they were.
func (m Model) barAt(row int) string {
	if m.barWidth() == 0 {
		return ""
	}
	if !m.selectable && row == m.readBarRow() {
		return m.styles.CursorBar().Render("┃")
	}
	switch {
	case m.inRange(row) && m.cursorOn:
		return m.styles.CursorBar().Render("┃")
	case m.cursor == row && m.cursorOn:
		return m.styles.CursorBar().Render("┃")
	case m.rowPending(row):
		return m.styles.PendingMark().Render("│")
	case m.cursor == row:
		return m.styles.HunkEdge().Render("│")
	case m.inHunkBody(row):
		return m.styles.HunkEdge().Render("│")
	default:
		if _, ok := m.hunkAtRow(row); ok {
			return m.styles.HunkEdge().Render("│")
		}
		return " "
	}
}

// inRange reports whether a row lies between the two ends of a range, in the
// file the range belongs to.
func (m Model) inRange(row int) bool {
	if !m.HasRange() {
		return false
	}
	if m.rowFile(row) != m.rowFile(m.cursor) {
		return false
	}
	return row >= min(m.anchor, m.cursor) && row <= max(m.anchor, m.cursor)
}

// inHunkBody reports whether a row sits inside a hunk but is not its header.
func (m Model) inHunkBody(row int) bool {
	row = m.logicalAt(row)
	i := sort.SearchInts(m.hunks, row)
	if i == 0 || i > len(m.hunks) {
		return false
	}
	start, end := m.logicalHunkRows(i - 1)
	return row > start && row <= end
}
