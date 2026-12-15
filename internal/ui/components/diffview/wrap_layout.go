package diffview

import (
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"charm.land/bubbles/v2/viewport"
	"github.com/charmbracelet/x/ansi"

	"samouly.fun/twig/internal/diff"
)

const maxWrappedCachedRows = 256

func (m *Model) invalidateWrap(measure bool) {
	m.wrapPrefix = append(m.wrapPrefix[:0], 0)
	m.cache.reset()
	if measure && m.doc != nil {
		m.doc.clearWrapHeights()
	}
}

func (m Model) wrapHeightAt(row int) int {
	logical := m.logicalAt(row)
	if m.doc != nil && logical >= m.doc.rowOffset() {
		if height, ok := m.doc.wrapHeight(logical); ok {
			return height
		}
		m.measureDocWrapRow(logical)
		if height, ok := m.doc.wrapHeight(logical); ok {
			return height
		}
		return 1
	}
	return m.wrapHeightRow(row, m.rowAt(row))
}

func (m Model) wrapHeightRow(row int, r contentRow) int {
	width := max(1, m.wrapContentWidth()-m.foldMarkerWidth(row))
	if r.pre {
		return plainWrapHeight(r.text, width, width, false)
	}
	return m.wrapHeightLine(r.line, m.sourceAt(row), width)
}

func (m Model) wrapHeightLine(l diff.Line, src rowSource, width int) int {
	if l.Kind == diff.Note {
		icon, word, _, _ := m.styles.Note(l.NoteTag)
		label := " " + icon + " " + word + "  "
		if l.NoteTail {
			label = strings.Repeat(" ", ansi.StringWidth(label)-1)
		}
		text := label + l.Text
		if !l.NoteTail && l.NoteID != "" && m.noteDrift != nil && m.noteDrift(l.NoteID) {
			text += "  drifted"
		}
		return plainWrapHeight(text, width, width, true)
	}
	if !isWrapSource(l.Kind) {
		return plainWrapHeight(l.Text, width, width, true)
	}

	textWidth := tabDisplayWidth(l.Text)
	start, marked := m.continuationStartForSource(src, l, width)
	if textWidth <= width {
		return 1
	}
	if !marked {
		text := l.Text
		if isDiffChange(l.Kind) && !m.muted() {
			text += strings.Repeat(" ", changeCodePad(textWidth, width, true))
		}
		return plainWrapHeight(text, width, width, true)
	}
	return plainWrapHeight(l.Text, width, width-start-wrapContinuationPrefixCells, true)
}

type wrapMetric struct {
	cells       int32
	sourceStart int32
}

func (m Model) wrapMetricForLine(l diff.Line, src rowSource, width int) (wrapMetric, int) {
	metric := wrapMetric{cells: -1, sourceStart: -1}
	if l.Kind == diff.Note {
		return metric, m.wrapHeightLine(l, src, width)
	}
	cells, ok := metadataASCIIWidth(l.Text, true)
	if !ok {
		return metric, m.wrapHeightLine(l, src, width)
	}
	metric.cells = int32(cells)
	if isWrapSource(l.Kind) {
		metric.sourceStart = int32(m.sourceStartColumnForSource(src, l))
	}
	return metric, wrapMetricHeight(metric, width)
}

func wrapMetricHeight(metric wrapMetric, width int) int {
	cells := int(metric.cells)
	if cells <= width || width <= 0 {
		return 1
	}
	if metric.sourceStart < 0 || width < wrapContinuationPrefixCells+2 {
		return wrapCutCount(width, cells)
	}
	start := min(int(metric.sourceStart), width-wrapContinuationPrefixCells-2)
	rest := width - start - wrapContinuationPrefixCells
	return 1 + (cells-width+rest-1)/rest
}

func (m Model) wrapHeightsFromMetrics(b *docBlock, start int) ([]int32, bool) {
	heights := make([]int32, len(b.metrics))
	for i, metric := range b.metrics {
		display := m.displayOfLogical(start + i)
		if display < 0 {
			heights[i] = 1
			continue
		}
		width := max(1, m.wrapContentWidth()-m.foldMarkerWidth(display))
		if metric.cells == -2 && i == 0 && b.sep != nil {
			heights[i] = int32(m.wrapHeightLine(*b.sep, rowSource{}, width))
			continue
		}
		if metric.cells < 0 {
			return nil, false
		}
		heights[i] = int32(wrapMetricHeight(metric, width))
	}
	return heights, true
}

func plainWrapHeight(text string, first, rest int, expandTabs bool) int {
	if first <= 0 || rest <= 0 {
		return 1
	}
	if cells, ok := metadataASCIIWidth(text, expandTabs); ok {
		if cells <= first {
			return 1
		}
		return 1 + (cells-first+rest-1)/rest
	}
	if expandTabs && strings.ContainsRune(text, '\t') {
		text = strings.ReplaceAll(text, "\t", "    ")
	}
	if text == "" {
		return 1
	}
	if first == rest {
		return len(plainWrapPieces(text, first))
	}
	return len(continuationWrapPieces(text, ansi.StringWidth(text), first, rest))
}

func metadataASCIIWidth(text string, expandTabs bool) (int, bool) {
	cells := 0
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case c == '\t' && expandTabs:
			cells += 4
		case c == '\t':
		case c < 0x20 || c >= 0x7f:
			return 0, false
		default:
			cells++
		}
	}
	return cells, true
}

func (m Model) wrappedPieces(row int) []wrapPiece {
	if pieces, ok := m.cache.wrapped[row]; ok {
		return pieces
	}
	pieces := m.softWrapPieces(row, m.renderRow(row, m.rowAt(row)))
	if len(m.cache.wrapped) >= maxWrappedCachedRows {
		clear(m.cache.wrapped)
	}
	m.cache.wrapped[row] = pieces
	return pieces
}

func (m Model) wrapRowAtDisplay(display int) softWrapRow {
	row := sort.SearchInts(m.wrapPrefix, display+1) - 1
	if row < 0 || row >= m.nrows() || display >= m.scrollRows() {
		return softWrapRow{row: -1}
	}
	return softWrapRow{row: row, continuation: display > m.wrapPrefix[row]}
}

// DisplayRow resolves a viewport display line to its logical row and wrap segment.
func (m Model) DisplayRow(display int) (row, segment int) {
	if !m.wrapMode() {
		return max(0, display), 0
	}
	mapped := m.wrapRowAtDisplay(display)
	if mapped.row < 0 {
		return -1, 0
	}
	return mapped.row, display - m.wrapPrefix[mapped.row]
}

// StartReadSelectionDisplay begins a reading selection at a display coordinate.
func (m *Model) StartReadSelectionDisplay(display, col int) {
	row, segment := m.DisplayRow(display)
	m.startReadSelectionSegment(row, segment, col)
}

// ExtendReadSelectionDisplay grows a reading selection at a display coordinate.
func (m *Model) ExtendReadSelectionDisplay(display, col int) {
	row, segment := m.DisplayRow(display)
	m.extendReadSelectionSegment(row, segment, col)
}

func (m Model) sourceCellAtByte(text string, at int) int {
	at = min(max(0, at), len(text))
	return tabDisplayWidth(text[:at])
}

func (m Model) wrappedMatchDisplay(row int, match Match) int {
	start := m.displayLineOf(row)
	if !m.wrapMode() || row < 0 || row >= m.nrows() {
		return start
	}
	pieces := m.wrappedPieces(row)
	if len(pieces) == 0 {
		return start
	}
	text := m.readRowText(m.logicalAt(row))
	cell := m.sourceCellAtByte(text, match.Start)
	segment := len(pieces) - 1
	for i, piece := range pieces {
		if cell < piece.to {
			segment = i
			break
		}
	}
	return start + segment
}

func (d *blockDoc) clearWrapHeights() {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i := range d.blocks {
		d.blocks[i].heights = nil
	}
}

func (d *blockDoc) wrapHeight(row int) (int, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if row < d.rowOffset() || len(d.blocks) == 0 {
		return 0, false
	}
	bi, off := d.idx[modeUnified].find(row - d.rowOffset())
	if bi < 0 || bi >= len(d.blocks) {
		return 0, false
	}
	b := &d.blocks[bi]
	if off < 0 || off >= len(b.heights) {
		return 0, false
	}
	return int(b.heights[off]), true
}

func (m Model) measureDocWrapRow(row int) {
	d := m.doc
	d.mu.Lock()
	if len(d.blocks) == 0 {
		d.mu.Unlock()
		return
	}
	bi, off := d.idx[modeUnified].find(max(0, row-d.rowOffset()))
	if bi < 0 || bi >= len(d.blocks) {
		d.mu.Unlock()
		return
	}
	start := d.rowOffset() + d.idx[modeUnified].prefix(bi)
	block := d.blocks[bi]
	hasMetrics := len(block.metrics) == block.rows[modeUnified]
	if off >= 0 && off < len(block.heights) {
		d.mu.Unlock()
		return
	}
	d.mu.Unlock()

	if hasMetrics {
		if heights, ok := m.wrapHeightsFromMetrics(&block, start); ok {
			d.mu.Lock()
			d.blocks[bi].heights = heights
			d.mu.Unlock()
			return
		}
	}

	d.mu.Lock()
	b := &d.blocks[bi]
	if off >= 0 && off < len(b.heights) {
		d.mu.Unlock()
		return
	}
	loaded := false
	f := d.source(b)
	if f == nil {
		d.loads++
		if d.load != nil {
			d.loadMu.Lock()
			f = d.load(bi)
			d.loadMu.Unlock()
			b.file = f
			loaded = f != nil
		}
	}
	rows := max(0, b.rows[modeUnified])
	sep := b.sep
	lines := b.lines
	first := b.first
	src := singleSource(f)
	d.mu.Unlock()

	heights := make([]int32, rows)
	metrics := make([]wrapMetric, rows)
	for i := range metrics {
		metrics[i] = wrapMetric{cells: -1, sourceStart: -1}
	}
	m.fillWrapMetrics(heights, metrics, start, rows, sep, src, lines, f, first)

	d.mu.Lock()
	defer d.mu.Unlock()
	b = &d.blocks[bi]
	b.metrics = metrics
	b.heights = heights
	if loaded && b.built[0] == nil && b.built[1] == nil {
		b.file = nil
	}
}

// wrapMeasureThreshold is the row count above which one block's heights are
// measured across the cores. Below it the goroutines cost more than they save.
const wrapMeasureThreshold = 2048

// fillWrapMetrics computes the wrap metrics and heights of every row of one
// block, whose rows begin at document row start. A large block is split across
// the cores; every row is independent, so the result is the same either way.
func (m Model) fillWrapMetrics(heights []int32, metrics []wrapMetric, start, rows int, sep *diff.Line, src rowSource, lines []diff.Line, f *diff.File, first int) {
	sepCount := 0
	if sep != nil && rows > 0 {
		sepCount = 1
	}
	base := m.wrapContentWidth()
	fill := func(lo, hi int) {
		if lo == 0 && sepCount == 1 {
			width := base
			if display := m.displayOfLogical(start); display >= 0 {
				width = max(1, width-m.foldMarkerWidth(display))
			}
			metric, height := m.wrapMetricForLine(*sep, rowSource{}, width)
			metric.cells = -2
			metrics[0] = metric
			heights[0] = int32(height)
			lo = 1
		}
		if lo >= hi {
			return
		}
		off := lo - sepCount
		count := hi - lo
		var ls []diff.Line
		if lines != nil {
			if off < 0 || off+count > len(lines) {
				return
			}
			ls = lines[off : off+count]
		} else if f != nil {
			ls = f.LinesRange(first+off, first+off+count)
		}
		for i := 0; i < count && i < len(ls); i++ {
			at := lo + i
			width := base
			if display := m.displayOfLogical(start + at); display >= 0 {
				width = max(1, width-m.foldMarkerWidth(display))
			}
			metric, height := m.wrapMetricForLine(ls[i], src, width)
			metrics[at] = metric
			heights[at] = int32(height)
		}
	}

	workers := 1
	if rows >= wrapMeasureThreshold {
		workers = max(1, min(runtime.GOMAXPROCS(0), rows/wrapMeasureThreshold+1))
	}
	if workers == 1 {
		fill(0, rows)
	} else {
		var wg sync.WaitGroup
		chunk := (rows + workers - 1) / workers
		for w := 0; w < workers; w++ {
			lo := w * chunk
			if lo >= rows {
				break
			}
			hi := min(lo+chunk, rows)
			wg.Add(1)
			go func(lo, hi int) {
				defer wg.Done()
				fill(lo, hi)
			}(lo, hi)
		}
		wg.Wait()
	}
	// Rows without a source keep height 1, as the serial path always did.
	for i := range heights {
		if heights[i] == 0 {
			heights[i] = 1
		}
	}
}

// wrapSpan is a contiguous run of document rows inside one block, or a single
// row no block owns: the notes and header above a single-file document.
type wrapSpan struct {
	bi, start, end int
	block          bool
}

// appendBlockWrapPrefix extends wrapPrefix over [from, n) by block instead of by
// row. The blocks covering the range are measured first — across the cores when
// there are several — and their heights are then appended in one pass, so
// appending a chunk of a virtual document costs one lookup per file rather than
// one per row.
func (m *Model) appendBlockWrapPrefix(from, n int) {
	spans := make([]wrapSpan, 0, 32)
	for row := from; row < n; {
		bi, start, end, ok := m.doc.blockAtRow(row)
		if !ok || start > row || end <= row {
			spans = append(spans, wrapSpan{start: row, end: row + 1})
			row++
			continue
		}
		if end > n {
			end = n
		}
		spans = append(spans, wrapSpan{bi: bi, start: start, end: end, block: true})
		row = end
	}
	m.measureWrapSpans(spans)
	lines := m.wrapPrefix[from]
	for _, sp := range spans {
		if !sp.block {
			lines += max(1, m.wrapHeightAt(sp.start))
			m.wrapPrefix = append(m.wrapPrefix, lines)
			continue
		}
		heights, hstart, ok := m.doc.blockHeights(sp.bi)
		if !ok || hstart != sp.start {
			// A block that stayed unmeasured falls back to the row-by-row path.
			for row := sp.start; row < sp.end; row++ {
				lines += max(1, m.wrapHeightAt(row))
				m.wrapPrefix = append(m.wrapPrefix, lines)
			}
			continue
		}
		for i := sp.start - hstart; i < len(heights) && hstart+i < sp.end; i++ {
			lines += max(1, int(heights[i]))
			m.wrapPrefix = append(m.wrapPrefix, lines)
		}
	}
}

// measureWrapSpans measures every block in spans once. The blocks are
// independent, so several may be measured at the same time; each one's result
// does not depend on the order it was reached in.
func (m *Model) measureWrapSpans(spans []wrapSpan) {
	blocks := make([]int, 0, len(spans))
	for i, sp := range spans {
		if sp.block {
			blocks = append(blocks, i)
		}
	}
	if len(blocks) == 0 {
		return
	}
	workers := min(runtime.GOMAXPROCS(0), len(blocks))
	if workers <= 1 {
		for _, i := range blocks {
			m.measureDocWrapRow(spans[i].start)
		}
		return
	}
	var wg sync.WaitGroup
	var next atomic.Int64
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				j := int(next.Add(1)) - 1
				if j >= len(blocks) {
					return
				}
				m.measureDocWrapRow(spans[blocks[j]].start)
			}
		}()
	}
	wg.Wait()
}

func (m Model) wrappedViewLines() []string {
	height := m.vpHeight()
	if m.width <= 0 || m.height <= 0 {
		return nil
	}
	lines := make([]string, 0, height)
	yoff := m.vp.YOffset()
	row := max(0, sort.SearchInts(m.wrapPrefix, yoff+1)-1)
	segment := 0
	if row < len(m.wrapPrefix) {
		segment = yoff - m.wrapPrefix[row]
	}
	for len(lines) < height {
		if row < 0 || row >= m.nrows() {
			// Past the last row there is nothing to number: the non-wrap path
			// pads these rows blank, so do the same. Asking the gutter for an
			// index at the fold-visible edge would resolve it to a hidden row
			// and paint its line number down the whole empty half of the pane.
			lines = append(lines, strings.Repeat(" ", m.vpWidth()))
			continue
		}
		segments := m.wrappedPieces(row)
		if segment >= len(segments) {
			row++
			segment = 0
			continue
		}
		line := gutterText(m.gut, viewport.GutterContext{
			Index:      row,
			TotalLines: m.scrollRows(),
			Soft:       segment > 0,
		}) + segments[segment].text
		line += strings.Repeat(" ", max(0, m.vpWidth()-ansi.StringWidth(line)))
		lines = append(lines, line)
		segment++
		if segment >= len(segments) {
			row++
			segment = 0
		}
	}
	return lines
}
