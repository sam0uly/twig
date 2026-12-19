// Package diffview renders one file's diff as a pager: a full-bleed viewport
// with its own scrollbars, word-level highlights and search matches, unified or
// side by side. A large diff becomes a virtual document, so only the rows around
// the window are built.
package diffview

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/harmonica"
	"github.com/charmbracelet/x/ansi"

	"samouly.fun/twig/crayon"
	crayondiff "samouly.fun/twig/crayon/diff"
	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/notes"
	"samouly.fun/twig/internal/stage"
	"samouly.fun/twig/internal/ui/styles"
)

const (
	frameInterval = time.Second / 60
	// baseSpringFreq is the stiffness of the scroll spring for a short step, in
	// radians per second; it rises with the distance left, so long jumps arrive fast.
	baseSpringFreq = 26.0
	// maxSpringFreq caps that rise, so a long jump stays quick without becoming a cut.
	maxSpringFreq = 60.0
	// smallStepRows is the distance a scroll may move before gliding is worth it: a
	// line or a wheel tick lands at once, or the view feels behind the keyboard.
	smallStepRows = 3
	// scrollbarSize is the cells reserved at the right and the bottom for scrollbars.
	scrollbarSize = 1
	// maxCachedRows bounds the memoised row cache.
	maxCachedRows = 1 << 16
)

// Match is a search match in rendered content coordinates.
type Match struct {
	Line       int
	Start, End int
}

// gutterState tracks line-number rendering and the rows above a diff.
type gutterState struct {
	file  *diff.File
	notes int
	show  bool
	split bool
	// header is 1 when a file header row is drawn above the diff, 0 for a commit
	// document.
	header int
	// numW is the cells reserved for a line number.
	numW int
	// lineFor resolves a document row to its diff line, for the virtual document.
	lineFor func(row int) (diff.Line, bool)
	theme   styles.Styles
	focused bool
	visible []int
}

// contentRow is one rendered row: one line unified, a deleted/added pair in split.
type contentRow struct {
	// pre marks rows whose text is already rendered (notes, file header).
	pre  bool
	text string
	// fullWidth rows span both columns even in split mode (hunk headers, markers,
	// notes).
	fullWidth bool
	line      diff.Line
	flat      int
	hunk      bool

	left, right         diff.Line
	hasLeft, hasRight   bool
	leftFlat, rightFlat int
}

// rowCache memoises styled rows for one mode, so a scroll frame only styles the
// rows entering the window. Shared by pointer, since Model is copied by value.
type rowCache struct {
	rows        map[int]string
	wrapped     map[int][]wrapPiece
	xoff, width int
}

// reset drops every memoised row.
func (c *rowCache) reset() {
	clear(c.rows)
	clear(c.wrapped)
}

// Model renders one file's diff.
type Model struct {
	vp     viewport.Model
	styles styles.Styles
	file   *diff.File
	// doc is the virtual multi-file document, nil when one file is shown.
	doc   *blockDoc
	gut   *gutterState
	cache *rowCache

	notes []string // metadata lines above the diff
	// noteRows is those lines wrapped to the viewport width, notePlain their
	// searchable text.
	noteRows  []string
	notePlain []string
	rows      []contentRow
	indexed   int // rows already folded into hunks, bands and width
	laid      int // document lines already laid out as rows
	// wrapPrefix[i] is the display line row i starts at when soft wrap is on.
	wrapPrefix []int
	// blank is the row placeholder buffer handed to the viewport, reused across
	// rebuilds.
	blank     []string
	plain     []string // plain text, search coordinates
	hunks     []int    // rendered-line indexes of hunk headers
	fileBands []int    // rendered-line indexes of per-file bands
	// hunkBlock and hunkLocal map a global hunk index back to its block.
	hunkBlock []int32
	hunkLocal []int32
	// hunkCur is the hunk targeted by the last hunk jump, or -1.
	hunkCur int

	contentWidth int // widest rendered line, drives the horizontal scrollbar

	term string
	// tagMatch is set while a "tag:" search runs: it picks the note rows.
	tagMatch func(diff.Line) bool
	// noteDrift answers whether a note's anchor moved, so its row can say so.
	noteDrift func(id string) bool
	matches   []Match
	matchIdx  int
	// matchStale says the reader has scrolled since a match was picked, so n and
	// N re-anchor instead of stepping through matches elsewhere.
	matchStale bool
	// searchSeq numbers the running search so late results can be dropped.
	searchSeq int
	// search owns the in-flight background scan so ClearSearch and a new
	// Search cancel an older scan instead of leaving it to finish.
	search *searchScan
	// searchRead, if set, is the background scan's line reader. Nil reads the
	// document. A reader may block until the scan context is cancelled.
	searchRead func(context.Context, int) string
	// folded is an ASCII-lowercased mirror of plain, so search can use strings.Index
	// and match offsets stay valid.
	folded []string

	// folds keys collapsible sections; visibleRows maps display rows onto the
	// full layout so folding is reversible without rebuilding the document.
	folds       map[string]bool
	visibleRows []int
	foldLaid    int

	// cursor is the row the staging cursor sits on, or -1 before it is placed; anchor
	// is the other end of a range, or -1. pending is the mark set select mode applies
	// in one go, markPath the file it belongs to, since a selection names lines and
	// not files. selectable says staging is available here, cursorOn that this pane
	// holds the keys.
	cursor     int
	anchor     int
	pending    *stage.Selection
	markPath   string
	selectable bool
	selectMode bool
	cursorOn   bool
	// readStart and readEnd are a mouse-selected display-row range in a
	// non-staging pane. readDragging marks an unfinished drag.
	readStart    int
	readEnd      int
	readStartCol int
	readEndCol   int
	readSide     int
	readDragging bool
	readMoved    bool
	// readRail marks the commits reader's fold trail: the pane has no staging
	// cursor, so the rail follows the section the reader is looking at instead.
	readRail bool
	// fileStaged is which half of the file on screen this pane shows; blockStaged
	// carries one for each block of a document, where a file can appear twice.
	fileStaged  bool
	blockStaged []bool

	smooth  bool
	spring  harmonica.Spring
	pos     float64
	vel     float64
	target  float64
	anim    bool
	animSeq int
	// scrollCmd is the frame command of a glide a cursor move started: a cursor
	// movement has no command to return it in, so the caller takes it here.
	scrollCmd tea.Cmd
	// lastFrame is when the previous frame ran, so the spring advances by real time.
	lastFrame time.Time

	// syn is the token index of each drawn file, built on first paint; syntaxOn gates
	// the feature so the off path is the plain renderer.
	syn      map[rowSource]*crayondiff.Index
	synMeta  *synMeta
	syntaxOn bool

	split bool
	wrap  bool
	// borderless enables the muted unfocused rendering; bordered panes use
	// their border colour as the focus affordance.
	borderless      bool
	rx              *regexp.Regexp
	width, height   int
	showLineNumbers bool
}

// scrollFrameMsg drives one animation frame. The sequence number makes stale
// frames from a superseded animation harmless; the timestamp gives the spring the
// real elapsed time.
type scrollFrameMsg struct {
	seq int
	at  time.Time
}

// New builds a diff view.
func New(smooth bool, st styles.Styles) Model {
	gut := &gutterState{show: true, numW: 4, theme: st, focused: true}

	vp := viewport.New()
	vp.MouseWheelEnabled = true
	vp.MouseWheelDelta = 3
	vp.FillHeight = true
	// Keep the pager-style bindings, but free "u" for the app's unstage key.
	vp.KeyMap = viewport.DefaultKeyMap()
	vp.KeyMap.HalfPageUp = key.NewBinding(
		key.WithKeys("ctrl+u"),
		key.WithHelp("^u", "½ page up"),
	)
	vp.LeftGutterFunc = func(ctx viewport.GutterContext) string {
		return gutterText(gut, ctx)
	}

	return Model{
		vp:              vp,
		styles:          st,
		gut:             gut,
		cache:           &rowCache{rows: make(map[int]string), wrapped: make(map[int][]wrapPiece)},
		syn:             make(map[rowSource]*crayondiff.Index),
		synMeta:         newSynMeta(),
		syntaxOn:        true,
		smooth:          smooth,
		spring:          harmonica.NewSpring(frameInterval.Seconds(), baseSpringFreq, 1.0),
		showLineNumbers: true,
		hunkCur:         -1,
		cursor:          -1,
		anchor:          -1,
		readStart:       -1,
		readEnd:         -1,
		pending:         stage.NewSelection(),
		search:          newSearchScan(),
	}
}

// SetStyles updates the theme and re-renders the content.
func (m *Model) SetStyles(st styles.Styles) {
	m.styles = st
	m.gut.theme = st
	if m.doc == nil {
		m.setContent()
		return
	}
	m.rebuild()
}

// SetSyntax turns token colouring on or off and drops the indexes either way.
func (m *Model) SetSyntax(on bool) {
	if m.syntaxOn == on {
		return
	}
	m.syntaxOn = on
	m.clearSyntax()
	m.rebuild()
}

// SetSize resizes the viewport; the scrollbars live inside the given box.
func (m *Model) SetSize(width, height int) {
	widthChanged := m.width != width
	changed := widthChanged || m.height != height
	m.width, m.height = width, height
	m.vp.SetWidth(m.vpWidth())
	m.vp.SetHeight(m.vpHeight())
	if changed && (m.file != nil || m.doc != nil) {
		m.invalidateWrap(true)
		m.refreshNoteRows()
		m.gut.notes = len(m.noteRows)
		if widthChanged {
			m.relayoutMetadata()
			return
		}
		m.rebuild()
	}
}

// bars reports whether the vertical scrollbar has room to be shown.
func (m Model) bars() bool { return m.width >= 3 && m.height >= 3 }

func (m Model) vpWidth() int {
	w := m.width
	if m.bars() {
		w -= scrollbarSize
	}
	// Wrapped rows carry the staging bar inside them; the unwrapped path paints it
	// outside the row cache and rowBudget accounts for it instead.
	if m.wrapMode() && m.barWidth() > 0 {
		w -= m.barWidth()
	}
	return max(1, w)
}

// rowBudget is the cells a row's content may fill: the viewport minus the staging
// bar that paintRow prepends.
func (m Model) rowBudget() int {
	if m.wrapMode() {
		// vpWidth already took the bar off.
		return m.vpWidth()
	}
	return max(1, m.vpWidth()-m.barWidth())
}

func (m Model) vpHeight() int {
	if !m.bars() {
		return max(1, m.height)
	}
	// The bottom bar only takes a row when there is something to scroll sideways.
	if m.hscroll() {
		return max(1, m.height-scrollbarSize)
	}
	return max(1, m.height)
}

// hscroll reports whether the horizontal scrollbar is needed at all.
func (m Model) hscroll() bool {
	return !m.wrapMode() && m.bars() && m.contentWidth > m.rowBudget()
}

// SetWrap toggles soft wrapping, which split mode disables. The row the reader
// has at the top of the pane stays there: wrap positions the viewport in display
// lines, so reinterpreting its offset across the toggle would jump the view.
func (m *Model) SetWrap(wrap bool) {
	if m.wrap == wrap {
		return
	}
	anchor := m.viewAnchor()
	m.wrap = wrap
	m.applyWrap()
	m.invalidateWrap(true)
	m.relayoutMetadata()
	m.restoreViewAnchor(anchor)
}

// viewAnchor is the row, and the wrapped segment of it, at the top of the pane.
// The row is a visible-row index, so folds map it the same in both modes.
type viewAnchor struct {
	row     int
	segment int
}

func (m Model) viewAnchor() viewAnchor {
	row := m.topRow()
	segment := 0
	if m.wrapMode() && row >= 0 && row < len(m.wrapPrefix) {
		segment = max(0, m.vp.YOffset()-m.wrapPrefix[row])
	}
	return viewAnchor{row: row, segment: segment}
}

// restoreViewAnchor puts the anchored row back at the top after a re-layout.
func (m *Model) restoreViewAnchor(anchor viewAnchor) {
	if anchor.row < 0 || m.nrows() == 0 {
		return
	}
	row := min(anchor.row, m.nrows()-1)
	offset := row
	if m.wrapMode() {
		m.ensureContent()
		offset = m.displayLineOf(row) + anchor.segment
	}
	m.vp.SetYOffset(max(0, min(offset, m.maxScroll())))
}

func (m *Model) applyWrap() {
	m.vp.SoftWrap = false
	m.vp.SetWidth(m.vpWidth())
	m.vp.SetHeight(m.vpHeight())
}

func (m Model) wrapMode() bool { return m.wrap && !m.split }

// SetLineNumbers toggles the line-number gutter.
func (m *Model) SetLineNumbers(show bool) {
	if m.showLineNumbers == show {
		return
	}
	m.showLineNumbers = show
	m.gut.show = show
	m.invalidateWrap(true)
	m.rebuild()
}

// ShowLineNumbers reports whether line numbers are shown.
func (m Model) ShowLineNumbers() bool { return m.showLineNumbers }

// SetSplit switches between the unified (false) and side-by-side (true)
// rendering of the diff.
func (m *Model) SetSplit(split bool) {
	if m.split == split {
		return
	}
	m.split = split
	m.gut.split = split
	m.applyWrap()
	m.invalidateWrap(true)
	m.setContent()
}

// ToggleSplit flips between unified and split rendering.
func (m *Model) ToggleSplit() { m.SetSplit(!m.split) }

// Split reports whether the split rendering is active.
func (m Model) Split() bool { return m.split }

// SetFile renders the given file, or clears the view when nil. Notes are
// metadata lines (e.g. commit details) rendered above the diff. A very large
// diff is laid out as a virtual document, so only the rows around the viewport
// are ever materialised.
func (m *Model) SetFile(f *diff.File) {
	if f != nil && f.NLines() > hugeFileLines {
		m.SetLines(f)
		return
	}
	m.setFlat(f)
}

// hugeFileLines is where a single diff switches to the virtual layout.
const hugeFileLines = 50_000

// setFlat lays the diff out as one flat row slice, the reference the virtual
// layout has to match.
func (m *Model) setFlat(f *diff.File) {
	m.releaseRows()
	m.invalidateWrap(true)
	m.doc = nil
	m.gut.lineFor = nil
	m.file = f
	m.gut.file = f
	m.resetFolds()
	m.cancelSearch()
	m.term = ""
	m.matches = nil
	m.matchIdx = -1
	m.hunkCur = -1
	m.pruneSyntax()
	m.resetCursor()
	m.blank = m.blank[:0] // a new document needs an exact line count
	m.cancelAnim()
	m.setContent()
	m.vp.GotoTop()
}

// lineForRow returns the diff line painted at row i, if any. It is what the
// gutter shows, and what the tests compare layouts with.
func (m Model) lineForRow(i int) (diff.Line, bool) {
	if m.doc != nil {
		return m.doc.lineForRow(i)
	}
	if m.file == nil {
		return diff.Line{}, false
	}
	idx := i - m.gut.header - len(m.noteRows)
	if idx < 0 {
		return diff.Line{}, false
	}
	return m.file.LineAt(idx)
}

// textAt returns the searchable text of document line i.
func (m Model) textAt(i int) string {
	if m.doc != nil {
		return m.doc.textAt(i)
	}
	if i < 0 || i >= len(m.plain) {
		return ""
	}
	return m.plain[i]
}

// SetLines lays a single file's diff out as a virtual document: fixed-size
// line blocks, only the ones in view carry rows.
func (m *Model) SetLines(f *diff.File) {
	m.releaseRows()
	m.invalidateWrap(true)
	m.refreshNoteRows()
	m.doc = newLineDoc(f, m.preRows(f), m.preText(f), docBlockLines)
	m.gut.lineFor = m.doc.lineForRow
	m.gut.file = nil
	m.file = f
	m.resetFolds()
	m.cancelSearch()
	m.term = ""
	m.matches = nil
	m.matchIdx = -1
	m.hunkCur = -1
	m.pruneSyntax()
	m.cancelAnim()
	m.doc.setMode(m.split)
	m.rebuildNav()
	m.rebuildDoc()
	m.vp.GotoTop()
}

// preRows are the rows above the diff: the notes, then the file header.
func (m Model) preRows(f *diff.File) []contentRow {
	rows := make([]contentRow, 0, len(m.noteRows)+1)
	for _, n := range m.noteRows {
		rows = append(rows, contentRow{pre: true, text: n})
	}
	// An aggregate document has no path: its totals already live in the notes,
	// so a header row would only repeat them as a bare "+N -M" line.
	if f != nil && f.Path() != "" {
		rows = append(rows, contentRow{pre: true, text: m.renderHeader(f)})
	}
	return rows
}

// preText is the searchable text of those rows, matching what a flat document
// would have put in plain.
func (m Model) preText(f *diff.File) []string {
	out := make([]string, 0, len(m.notePlain)+1)
	out = append(out, m.notePlain...)
	if f != nil && f.Path() != "" {
		out = append(out, f.Path())
	}
	return out
}

// Refresh re-lays the rows without moving the cursor.
func (m *Model) Refresh() { m.setContent() }

// SetNotes replaces the metadata lines rendered above the diff.
func (m *Model) SetNotes(lines []string) {
	m.notes = lines
	m.invalidateSearchCoordinates()
	m.invalidateWrap(true)
	m.refreshNoteRows()
	m.gut.notes = len(m.noteRows)
	m.resetFolds()
	m.setContent()
	m.reindex()
}

// File returns the file currently rendered, or nil.
func (m Model) File() *diff.File { return m.file }

// CurrentFilePatch is the patch of the file in view: the whole file in single
// mode, the block under the viewport in a virtual document.
func (m Model) CurrentFilePatch() string {
	if m.doc != nil {
		return m.doc.blockPatchAt(m.logicalAt(m.topRow()))
	}
	if m.file == nil {
		return ""
	}
	return m.file.Patch()
}

// Empty reports whether there is nothing to display.
func (m Model) Empty() bool {
	if m.doc != nil {
		return m.doc.count() == 0
	}
	return m.file == nil || len(m.rows) == 0
}

// nrows is the number of rows shown after folds.
func (m Model) nrows() int {
	if m.visibleRows != nil {
		return len(m.visibleRows)
	}
	if m.doc != nil {
		return m.doc.count()
	}
	return len(m.rows)
}

// rowAt returns display row i, mapping folded views onto the full layout.
func (m Model) rowAt(i int) contentRow {
	i = m.logicalAt(i)
	if m.doc != nil {
		return m.doc.row(i)
	}
	if i < 0 || i >= len(m.rows) {
		return contentRow{}
	}
	return m.rows[i]
}

// Rows reports the number of rows shown after folds.
func (m Model) Rows() int { return m.nrows() }

// nlines is the number of document lines, which is what search indexes.
func (m Model) nlines() int {
	if m.doc != nil {
		return m.doc.nlines()
	}
	return len(m.plain)
}

// lineAt returns the searchable text of document line i.
func (m Model) lineAt(i int) string {
	if m.doc != nil {
		return m.doc.textAt(i)
	}
	return m.plain[i]
}

// SetDocument replaces the view with a virtual multi-file document. load
// materialises block i's diff on demand: only a window of blocks keeps its rows.
func (m *Model) SetDocument(load func(i int) *diff.File) {
	m.releaseRows()
	m.invalidateWrap(true)
	m.ensureSyntaxState()
	m.doc = newBlockDoc(load)
	syn, meta := m.syn, m.synMeta
	m.doc.onEvict = func(f *diff.File) {
		forgetFileSyntax(syn, meta, f)
	}
	m.gut.file = nil
	m.gut.lineFor = m.doc.lineForRow
	m.file = nil
	m.resetFolds()
	m.cancelSearch()
	m.term = ""
	m.matches = nil
	m.matchIdx = -1
	m.hunkCur = -1
	m.folds = nil
	m.visibleRows = nil
	m.pruneSyntax()
	m.resetCursor()
	m.cancelAnim()
	m.blank = m.blank[:0] // a new document needs an exact line count
	m.hunks = m.hunks[:0]
	m.fileBands = m.fileBands[:0]
	m.hunkBlock = m.hunkBlock[:0]
	m.hunkLocal = m.hunkLocal[:0]
	m.blockStaged = m.blockStaged[:0]
	m.doc.setMode(m.split)
	m.rebuildDoc()
	m.vp.GotoTop()
}

// AppendBlocks adds the next files to the virtual document. Their layout is
// recorded immediately, their rows only while they stay in the view window.
func (m *Model) AppendBlocks(files []*diff.File) { m.appendBlocks(files, nil) }

// appendBlocks is AppendBlocks with the band label of each block.
func (m *Model) appendBlocks(files []*diff.File, tags []string) {
	if m.doc == nil || len(files) == 0 {
		return
	}
	m.refreshNoteRows()
	pre := len(m.noteRows)
	if m.hasFileHeader() {
		pre++
	}
	before, preCount := m.doc.nblocks(), m.doc.preCount()
	m.doc.addPending(files, pre, tags)
	m.doc.setMode(m.split)
	if before == 0 || preCount != pre {
		// The first blocks, or the rows above them moved: rebuild the whole nav.
		m.rebuildNav()
	} else {
		// Streaming a chunk must not re-walk the blocks before it.
		m.appendNav(before)
	}
	m.extendDoc(before == 0 || preCount != pre)
	m.doc.evictAfterAppend()
}

// appendNav records the hunk and band entries for the blocks added since from.
func (m *Model) appendNav(from int) {
	n := m.doc.nblocks()
	for i := max(0, from); i < n; i++ {
		start, hunks := m.doc.layout(i)
		for j, rel := range hunks {
			m.hunks = append(m.hunks, start+rel)
			m.hunkBlock = append(m.hunkBlock, int32(i))
			m.hunkLocal = append(m.hunkLocal, int32(j))
		}
		// A band is a file, not a block: a single-file document is laid out
		// in many blocks, and every one of them would otherwise act on the
		// whole file from a row nobody would call a file header.
		if i == 0 || !m.doc.single() {
			m.fileBands = append(m.fileBands, start)
		}
	}
}

// rebuildNav recomputes the hunk and band lists from the document layout.
func (m *Model) rebuildNav() {
	m.hunks = m.hunks[:0]
	m.fileBands = m.fileBands[:0]
	m.hunkBlock = m.hunkBlock[:0]
	m.hunkLocal = m.hunkLocal[:0]

	n := m.doc.nblocks()
	for i := 0; i < n; i++ {
		start, hunks := m.doc.layout(i)
		for j, rel := range hunks {
			m.hunks = append(m.hunks, start+rel)
			m.hunkBlock = append(m.hunkBlock, int32(i))
			m.hunkLocal = append(m.hunkLocal, int32(j))
		}
		if i == 0 || !m.doc.single() {
			m.fileBands = append(m.fileBands, start)
		}
	}
}

// rebuildDoc refreshes everything derived from the layout: nav, width, rows.
func (m *Model) rebuildDoc() {
	m.cache.reset()
	m.updateGutterWidth()
	m.doc.setGutter(m.gut.cells(), m.gut.numCells()+1)
	m.contentWidth = m.doc.width(m.vpWidth(), m.split, m.showLineNumbers)
	m.rebuildFolds()
	m.pushContent()
}

func (m *Model) extendDoc(reset bool) {
	before := m.gut.prefixCells()
	m.updateGutterWidth()
	if before != m.gut.prefixCells() {
		m.invalidateWrap(true)
	}
	m.doc.setGutter(m.gut.cells(), m.gut.numCells()+1)
	m.contentWidth = m.doc.width(m.vpWidth(), m.split, m.showLineNumbers)
	if reset {
		m.rebuildFolds()
	} else {
		m.extendFolds()
	}
	m.pushContent()
}

// BlockUpdate says which block of a document a fresh diff belongs to.
type BlockUpdate struct {
	// Index is the block, in document order, which is the listing's row order.
	Index int
	File  *diff.File
}

// ReplaceBlocks swaps fresh diffs into blocks the document already holds and lays
// it out again around them, so a live change costs one file. Blocks keep their
// position, so bands, hunks and the cursor's block stay what they were.
func (m *Model) ReplaceBlocks(updates []BlockUpdate) bool {
	if m.doc == nil || len(updates) == 0 {
		return false
	}
	files := make(map[int]*diff.File, len(updates))
	for _, u := range updates {
		files[u.Index] = u.File
	}
	olds := make([]*diff.File, 0, len(updates))
	for _, u := range updates {
		olds = append(olds, m.doc.fileAt(u.Index))
	}
	if !m.doc.replace(files) {
		return false
	}
	m.forgetSyntax(olds)
	// A block's row count can change with its content: recount exactly.
	m.blank = m.blank[:0]
	m.invalidateSearchCoordinates()
	m.invalidateWrap(false)
	m.rebuildNav()
	m.rebuildDoc()
	m.reindex()
	return true
}

// forgetSyntax drops the token indexes of diffs the document no longer shows.
func (m *Model) forgetSyntax(files []*diff.File) {
	if len(m.syn) == 0 && (m.synMeta == nil || len(m.synMeta.checkpoints) == 0) {
		return
	}
	if m.synMeta != nil {
		m.synMeta.mu.Lock()
		defer m.synMeta.mu.Unlock()
	}
	for _, f := range files {
		if f == nil {
			continue
		}
		for src := range m.syn {
			if src.file == f {
				delete(m.syn, src)
				if m.synMeta != nil {
					delete(m.synMeta.used, src)
					delete(m.synMeta.pending, src)
				}
			}
		}
		if m.synMeta != nil {
			delete(m.synMeta.checkpoints, f)
		}
	}
}

// DocCounts is the changed lines the document holds, which the header reports.
func (m Model) DocCounts() (adds, dels int) {
	if m.doc == nil {
		return 0, 0
	}
	return m.doc.counts()
}

// DocBlocks reports how many blocks a document holds and how many carry rows.
func (m Model) DocBlocks() (blocks, materialised int) {
	if m.doc == nil {
		return 0, 0
	}
	return m.doc.nblocks(), m.doc.materialised()
}

// Update processes animation frames and forwards everything else to the
// viewport. With smooth scrolling on, a discrete step moves the animation target
// instead of the viewport, so every way of moving glides and presses accumulate.
func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	if ready, ok := msg.(SyntaxReadyMsg); ok {
		m.applySyntaxReady(ready)
		return m, nil
	}
	if frame, ok := msg.(scrollFrameMsg); ok {
		if frame.seq != m.animSeq {
			return m, nil
		}
		return m, m.updateScroll(frame.at)
	}

	scroll := isScrollInput(msg)
	before := m.vp.YOffset()
	var cmd tea.Cmd
	m.vp, cmd = m.vp.Update(msg)
	if scroll && m.contentTrails() && m.vp.YOffset() >= m.vp.TotalLineCount()-m.vpHeight() {
		// The move reached the edge of the count the viewport knows while the
		// document goes on. That edge is the only place a trailing count can be
		// felt: make it exact and apply the same move once more from where it
		// started, so the reader never stops early and the step is not doubled.
		// A move that stays inside the known rows pays nothing, which is what
		// keeps a keystroke cheap on a huge stream.
		m.vp.SetYOffset(before)
		m.ensureContent()
		m.vp, cmd = m.vp.Update(msg)
	}
	if m.wrapMode() {
		m.vp.SetXOffset(0)
	}
	after := m.vp.YOffset()
	if scroll && after != before {
		// The reader moved: a search step must start from here, not from the
		// match the last n or N picked.
		m.matchStale = true
	}

	// Only a message that moved the window may touch the cursor: a stray one arriving
	// during a glide would drag the cursor and cancel the animation halfway.
	if !scroll || after == before {
		return m, cmd
	}

	if !m.smooth {
		m.keepCursorInView()
		return m, cmd
	}

	step := float64(after - before)
	if m.anim {
		// Retarget the running animation; the step is undone on the viewport so the frame
		// does not jump ahead of the spring, and the cursor is left alone.
		m.target = m.clampTarget(m.target + step)
		m.vp.SetYOffset(before)
		return m, cmd
	}
	if math.Abs(step) <= smallStepRows {
		// A line or a wheel tick lands now; only the cursor has to catch up.
		m.keepCursorInView()
		return m, cmd
	}

	// Start the animation from the offset the step began at.
	m.vp.SetYOffset(before)
	return m, tea.Batch(cmd, m.ScrollTo(max(0, min(after, m.maxScroll()))))
}

// clampTarget keeps an animation target inside the scrollable range.
func (m Model) clampTarget(target float64) float64 {
	return math.Max(0, math.Min(target, float64(m.maxScroll())))
}

// maxScroll is the highest viewport offset that still shows content.
func (m Model) maxScroll() int {
	return max(0, m.scrollRows()-m.vpHeight())
}

func (m Model) scrollRows() int {
	if m.wrapMode() {
		if len(m.wrapPrefix) > 0 {
			return m.wrapPrefix[len(m.wrapPrefix)-1]
		}
		return m.vp.TotalLineCount()
	}
	return m.nrows()
}

// View renders the visible window with its scrollbars. Painting is O(viewport),
// not O(file): only the rows in view are styled.
func (m Model) View() string {
	if m.wrapMode() {
		return m.wrapWithBar()
	}
	if !m.bars() {
		if m.barWidth() == 0 {
			return m.vp.View()
		}
		return m.wrapWithBar()
	}

	w, h := m.vpWidth(), m.vpHeight()
	lines := m.visibleLines(w, h)

	thumbStart, thumbLen := m.vbar(len(lines))
	vThumb := m.styles.ScrollThumb("┃")
	vTrack := m.styles.ScrollTrack("│")
	for i := range lines {
		if pad := w - lipgloss.Width(lines[i]); pad > 0 {
			lines[i] += strings.Repeat(" ", pad)
		}
		if i >= thumbStart && i < thumbStart+thumbLen {
			lines[i] += vThumb
		} else {
			lines[i] += vTrack
		}
	}

	if m.hscroll() {
		// The bar closes the diff. When the search line is showing the app
		// sizes this pane one row shorter, so the bar lands right above it.
		lines = append(lines, m.hbar())
	}
	return strings.Join(lines, "\n")
}

// vbar computes the vertical scrollbar thumb position and size.
func (m Model) vbar(visible int) (start, length int) {
	total := m.scrollRows()
	if total <= visible {
		return 0, 0
	}
	length = max(1, visible*visible/total)
	maxOff := total - visible
	pos := min(max(0, m.vp.YOffset()), maxOff)
	start = pos * (visible - length) / maxOff
	return start, length
}

// hbar renders the horizontal scrollbar row.
func (m Model) hbar() string {
	w := m.vpWidth()
	if w <= 0 {
		return ""
	}
	if m.contentWidth <= w {
		return strings.Repeat(" ", w+scrollbarSize)
	}

	thumbLen := max(1, w*w/m.contentWidth)
	maxOff := m.contentWidth - w
	pos := min(max(0, m.vp.XOffset()), maxOff)
	start := pos * (w - thumbLen) / maxOff

	var b strings.Builder
	if start > 0 {
		b.WriteString(m.styles.ScrollTrack(strings.Repeat("─", start)))
	}
	if thumbLen > 0 {
		b.WriteString(m.styles.ScrollThumb(strings.Repeat("━", thumbLen)))
	}
	if tail := w - (start + thumbLen); tail > 0 {
		b.WriteString(m.styles.ScrollTrack(strings.Repeat("─", tail)))
	}
	b.WriteString(strings.Repeat(" ", scrollbarSize))
	return b.String()
}

// XOffset returns the horizontal scroll position.
func (m Model) XOffset() int { return m.vp.XOffset() }

// YOffset returns the vertical scroll position, in rendered rows.
func (m Model) YOffset() int { return m.vp.YOffset() }

// ScrollPercent returns the vertical scroll position, 0..1.
func (m Model) ScrollPercent() float64 {
	if !m.wrapMode() {
		return m.vp.ScrollPercent()
	}
	total := m.scrollRows()
	if m.vpHeight() >= total {
		return 1
	}
	return max(0, min(1, float64(m.vp.YOffset())/float64(total-m.vpHeight())))
}

// PastBottom reports whether the viewport has scrolled past the bottom.
func (m Model) PastBottom() bool {
	if m.wrapMode() {
		return m.vp.YOffset() > m.maxScroll()
	}
	return m.vp.PastBottom()
}

// MatchCount returns the number of search matches for the current term.
func (m Model) MatchCount() int { return len(m.matches) }

// SearchTerm returns the active search term, if any.
func (m Model) SearchTerm() string { return m.term }

// searchCancelEvery is the most lines a background scan may walk between
// context checks. A superseded search has to stop, not finish the document.
const searchCancelEvery = 256

// searchScan is the in-flight background search. Stored by pointer so every
// copy of Model cancels the same scan.
type searchScan struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	ctx    context.Context
}

func newSearchScan() *searchScan { return &searchScan{} }

// stop cancels the in-flight scan, if any.
func (s *searchScan) stop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopLocked()
}

func (s *searchScan) stopLocked() {
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	s.ctx = nil
}

// begin cancels any in-flight scan and returns the context of the next one.
func (s *searchScan) begin() context.Context {
	if s == nil {
		return context.Background()
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopLocked()
	s.cancel = cancel
	s.ctx = ctx
	return ctx
}

// current is the context of the in-flight scan, or nil when none is running.
func (s *searchScan) current() context.Context {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ctx
}

// cancelSearch stops the background scan. A zero model grows a slot so later
// copies still share it.
func (m *Model) cancelSearch() {
	if m.search == nil {
		m.search = newSearchScan()
		return
	}
	m.search.stop()
}

// SearchResultsMsg carries the complete match list of a background search. Seq
// identifies the search it belongs to, so stale results are dropped.
type SearchResultsMsg struct {
	Seq     int
	Term    string
	Matches []Match
}

// searchMsg is the message a background scan publishes. A cancelled scan
// carries no matches, so a partial list is never installed.
func searchMsg(ctx context.Context, seq int, term string, matches []Match) SearchResultsMsg {
	if ctx != nil && ctx.Err() != nil {
		return SearchResultsMsg{Seq: seq, Term: term}
	}
	return SearchResultsMsg{Seq: seq, Term: term, Matches: matches}
}

// searchStopped reports whether a scan that has walked n lines should abandon
// its work. n is counted from the start of this scan, so the first line is
// checked too.
func searchStopped(ctx context.Context, n int) bool {
	return ctx != nil && n%searchCancelEvery == 0 && ctx.Err() != nil
}

// Search scans the rows in view first, so highlights appear at once, then the
// whole document in the background, delivered as SearchResultsMsg.
func (m *Model) Search(term string) (int, tea.Cmd) {
	m.cancelSearch()
	m.term = term
	m.tagMatch, _ = noteFilter(term)
	m.rx = nil
	if m.tagMatch == nil {
		m.rx = searchRegexp(term)
	}
	m.searchSeq++
	m.matches = nil
	m.matchIdx = -1
	if term == "" {
		m.rebuild()
		return 0, nil
	}

	// Phase one: what is on screen right now.
	m.ensureFolded()
	from, to := m.visibleLineRange()
	m.matches = m.scanWindow(term, from, to)
	m.rebuild()

	// Phase two: everything, off the UI goroutine.
	return len(m.matches), m.scanAllCmd(term)
}

// scanWindow finds the matches of term in document lines [from, to).
func (m Model) scanWindow(term string, from, to int) []Match {
	if m.tagMatch != nil {
		return m.scanNotes(from, to)
	}
	if m.rx != nil {
		return scanRegex(context.Background(), m.nlines(), m.lineAt, m.rx, from, to, m.lineBase())
	}
	if got, ok := m.sourceMatches(term, from, to); ok {
		return got
	}
	return scanLines(context.Background(), m.nlines(), m.lineAt, m.foldedFor(), term, from, to, m.lineBase())
}

// scanNotes finds note rows in document lines [from, to), one match per note: a
// wrapped body is several rows of the same note.
func (m Model) scanNotes(from, to int) []Match {
	return m.scanNotesContext(context.Background(), from, to)
}

// scanNotesContext is scanNotes with a context. A cancelled scan returns no
// matches, not the partial list.
func (m Model) scanNotesContext(ctx context.Context, from, to int) []Match {
	if m.tagMatch == nil {
		return nil
	}
	if m.doc != nil {
		var out []Match
		for i, n := max(0, from), 0; i < min(to, m.doc.nlines()); i, n = i+1, n+1 {
			if searchStopped(ctx, n) {
				return nil
			}
			if l, ok := m.doc.lineForRow(i); ok && m.tagMatch(l) {
				out = append(out, Match{Line: m.lineBase() + i})
			}
		}
		if ctx != nil && ctx.Err() != nil {
			return nil
		}
		return out
	}
	if m.file == nil {
		return nil
	}
	// Rows carry the metadata and the file header; a diff line does not.
	pre := len(m.plain) - len(m.file.Lines)
	from, to = max(0, from-pre), min(to-pre, len(m.file.Lines))
	var out []Match
	for i, n := from, 0; i < to; i, n = i+1, n+1 {
		if searchStopped(ctx, n) {
			return nil
		}
		if m.tagMatch(m.file.Lines[i]) {
			out = append(out, Match{Line: m.lineBase() + pre + i})
		}
	}
	if ctx != nil && ctx.Err() != nil {
		return nil
	}
	return out
}

// noteFilter reads "tag:" and "tag:<tag>" as a predicate over note rows.
func noteFilter(term string) (func(diff.Line) bool, bool) {
	rest, ok := strings.CutPrefix(strings.ToLower(strings.TrimSpace(term)), "tag:")
	if !ok {
		return nil, false
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return func(l diff.Line) bool { return l.Kind == diff.Note && !l.NoteTail }, true
	}
	tag, err := notes.ParseTag(rest)
	if err != nil {
		return func(diff.Line) bool { return false }, true
	}
	return func(l diff.Line) bool {
		return l.Kind == diff.Note && !l.NoteTail && l.NoteTag == tag
	}, true
}

// scanAllCmd scans the whole document off the UI goroutine. A single paged file
// scans its sources; everything else folds line by line. Every path watches
// the scan context, so a superseded search stops instead of finishing.
func (m Model) scanAllCmd(term string) tea.Cmd {
	if m.nlines() == 0 {
		return nil
	}
	seq := m.searchSeq
	ctx := m.search.begin()
	if m.tagMatch != nil {
		return func() tea.Msg {
			if ctx.Err() != nil {
				return searchMsg(ctx, seq, term, nil)
			}
			return searchMsg(ctx, seq, term, m.scanNotesContext(ctx, 0, m.nlines()))
		}
	}
	text, folded := m.backgroundLines(ctx)
	if m.rx != nil {
		rx, count, base := m.rx, m.nlines(), m.lineBase()
		return func() tea.Msg {
			if ctx.Err() != nil {
				return searchMsg(ctx, seq, term, nil)
			}
			return searchMsg(ctx, seq, term, scanRegex(ctx, count, text, rx, 0, count, base))
		}
	}
	if m.doc != nil && m.doc.src != nil && m.doc.src.Paged() {
		src, pre, preTxt, base := m.doc.src, len(m.doc.pre), m.doc.preTxt, m.lineBase()
		count := m.nlines()
		return func() tea.Msg {
			if ctx.Err() != nil {
				return searchMsg(ctx, seq, term, nil)
			}
			matches, ok := sourceMatches(ctx, src, pre, preTxt, base, term, 0, pre+src.NLines())
			if ctx.Err() != nil {
				return searchMsg(ctx, seq, term, nil)
			}
			if !ok {
				// The term needs the rendered text (a sign, or non-ASCII):
				// scan the lines instead.
				matches = scanLines(ctx, count, text, folded, term, 0, count, base)
			}
			return searchMsg(ctx, seq, term, matches)
		}
	}
	return scanLinesCmd(ctx, m.nlines(), text, folded, term, seq, m.lineBase())
}

// backgroundLines is the line reader the background scan uses. searchRead, a
// test hook, lets a reader block on the scan context; folded stays nil for it
// so the scanner calls the reader. Production keeps searchRead nil.
func (m Model) backgroundLines(ctx context.Context) (func(int) string, []string) {
	if m.searchRead != nil {
		read := m.searchRead
		return func(i int) string { return read(ctx, i) }, nil
	}
	return m.lineAt, m.foldedFor()
}

// sourceMatches finds term in document lines [from, to) by searching a paged file's
// own sources, which keeps a search over millions of rows cheap.
func (m Model) sourceMatches(term string, from, to int) ([]Match, bool) {
	if m.doc == nil || m.doc.src == nil || !m.doc.src.Paged() {
		return nil, false
	}
	return sourceMatches(context.Background(), m.doc.src, len(m.doc.pre), m.doc.preTxt, m.lineBase(), term, from, to)
}

// sourceMatches is the scan behind sourceMatches, split out so it never touches the
// model. A cancelled context returns no rows and false, so the caller must
// check ctx.Err() before treating false as a fallback.
func sourceMatches(ctx context.Context, src *diff.File, pre int, preTxt []string, base int, term string, from, to int) ([]Match, bool) {
	var out []Match
	lo, hi := max(0, from), min(to, pre)
	for line, n := lo, 0; line < hi; line, n = line+1, n+1 {
		if searchStopped(ctx, n) {
			return nil, false
		}
		for _, r := range findAllFold(preTxt[line], term) {
			out = append(out, Match{Line: base + line, Start: r[0], End: r[1]})
		}
	}

	rowFrom, rowTo := from-pre, to-pre
	if rowTo > 0 {
		rows, ok := src.MatchRowsContext(ctx, term, rowFrom, rowTo)
		if ctx != nil && ctx.Err() != nil {
			return nil, false
		}
		if !ok {
			return nil, false
		}
		for _, r := range rows {
			out = append(out, Match{Line: base + pre + r.Row, Start: r.Start, End: r.End})
		}
	}
	if ctx != nil && ctx.Err() != nil {
		return nil, false
	}
	return out, true
}

// lineBase converts a document line index into the flat index the rows use: the two
// coincide for a flat document, a virtual one starts after the notes and header.
func (m Model) lineBase() int {
	if m.doc != nil {
		return m.doc.flatBase()
	}
	return 0
}

// visibleLineRange is the span of lines the rows in view cover.
func (m Model) visibleLineRange() (int, int) {
	if m.doc != nil {
		from := m.topRow()
		to := m.rowAtDisplay(m.vp.YOffset() + m.vpHeight())
		return m.doc.lineRange(from, max(1, to-from))
	}
	if m.split {
		// A split row holds two lines, so a row offset is not a line offset. The
		// file behind a split is small enough to scan whole.
		return 0, m.nlines()
	}
	if m.wrapMode() {
		from := max(0, m.logicalAt(m.topRow()))
		to := m.logicalAt(m.rowAtDisplay(m.vp.YOffset() + m.vpHeight()))
		return from, min(m.nlines(), max(from, to))
	}
	from := max(0, m.logicalAt(m.vp.YOffset()))
	return from, min(m.nlines(), from+m.vpHeight())
}

// foldedFor returns the lowercase mirror of a flat document, if built.
func (m Model) foldedFor() []string {
	if m.doc != nil {
		return nil
	}
	return m.folded
}

// ApplySearchResults installs the completed match list.
func (m *Model) ApplySearchResults(msg SearchResultsMsg) bool {
	if msg.Seq != m.searchSeq || msg.Term != m.term || m.term == "" {
		return false
	}
	m.matches = msg.Matches
	m.matchIdx = -1
	if len(m.matches) > 0 {
		m.matchIdx = m.nearestMatch(m.topRow())
	}
	m.rebuild()
	if m.matchIdx >= 0 {
		m.showMatch(false)
	}
	m.matchStale = false
	return true
}

// ensureFolded builds the ASCII-lowercase mirror the fast scanner uses.
func (m *Model) ensureFolded() {
	if m.doc != nil {
		m.folded = nil
		return
	}
	if len(m.folded) == len(m.plain) {
		return
	}
	m.folded = make([]string, len(m.plain))
	for i, line := range m.plain {
		m.folded[i] = foldASCII(line)
	}
}

// scanLines collects the matches of term in lines[from:to] in row coordinates;
// folded is an optional lowercase mirror of the whole document. A cancelled
// scan returns nil, not the partial list.
func scanLines(ctx context.Context, count int, text func(int) string, folded []string, term string, from, to, lineBase int) []Match {
	from = max(0, from)
	to = min(to, count)
	if from >= to || term == "" {
		return nil
	}

	if isASCII(term) {
		lower := foldASCII(term)
		if lower == "" {
			return nil
		}
		var out []Match

		if folded != nil {
			// Flat document: the mirror is built once, so every line is a plain search.
			for i, n := from, 0; i < to && i < len(folded); i, n = i+1, n+1 {
				if searchStopped(ctx, n) {
					return nil
				}
				line := folded[i]
				for at := 0; at <= len(line)-len(lower); {
					j := strings.Index(line[at:], lower)
					if j < 0 {
						break
					}
					start := at + j
					out = append(out, Match{Line: lineBase + i, Start: start, End: start + len(lower)})
					at = start + len(lower)
				}
			}
			if ctx != nil && ctx.Err() != nil {
				return nil
			}
			return out
		}

		// Virtual document: fold into a scratch buffer, which keeps the scan
		// allocation-free.
		lowerB := []byte(lower)
		var scratch []byte
		for i, n := from, 0; i < to; i, n = i+1, n+1 {
			if searchStopped(ctx, n) {
				return nil
			}
			scratch = foldInto(scratch[:0], text(i))
			for at := 0; at <= len(scratch)-len(lowerB); {
				j := bytes.Index(scratch[at:], lowerB)
				if j < 0 {
					break
				}
				start := at + j
				out = append(out, Match{Line: lineBase + i, Start: start, End: start + len(lowerB)})
				at = start + len(lowerB)
			}
		}
		if ctx != nil && ctx.Err() != nil {
			return nil
		}
		return out
	}

	var out []Match
	for i, n := from, 0; i < to; i, n = i+1, n+1 {
		if searchStopped(ctx, n) {
			return nil
		}
		for _, r := range findAllFold(text(i), term) {
			out = append(out, Match{Line: lineBase + i, Start: r[0], End: r[1]})
		}
	}
	if ctx != nil && ctx.Err() != nil {
		return nil
	}
	return out
}

// searchRegexp compiles term as a case-insensitive pattern when it reads as one.
// A plain word stays a substring search; a bad pattern falls back to literal.
func searchRegexp(term string) *regexp.Regexp {
	if !strings.ContainsAny(term, `\.+*?()[]{}^$|`) {
		return nil
	}
	rx, err := regexp.Compile("(?i)" + term)
	if err != nil {
		return nil
	}
	return rx
}

// scanRegex finds every match of rx in document lines [from, to). A cancelled
// scan returns nil, not the partial list.
func scanRegex(ctx context.Context, count int, text func(int) string, rx *regexp.Regexp, from, to, lineBase int) []Match {
	from = max(0, from)
	to = min(to, count)
	var out []Match
	for i, n := from, 0; i < to; i, n = i+1, n+1 {
		if searchStopped(ctx, n) {
			return nil
		}
		for _, loc := range rx.FindAllStringIndex(text(i), -1) {
			if loc[1] > loc[0] {
				out = append(out, Match{Line: lineBase + i, Start: loc[0], End: loc[1]})
			}
		}
	}
	if ctx != nil && ctx.Err() != nil {
		return nil
	}
	return out
}

// foldInto appends the ASCII-lowercased form of s to dst.
func foldInto(dst []byte, s string) []byte {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		dst = append(dst, c)
	}
	return dst
}

// scanLinesCmd scans the whole document off the UI goroutine, watching the
// scan context so a superseded search stops early.
func scanLinesCmd(ctx context.Context, count int, text func(int) string, folded []string, term string, seq, lineBase int) tea.Cmd {
	if count == 0 {
		return nil
	}
	return func() tea.Msg {
		if ctx != nil && ctx.Err() != nil {
			return searchMsg(ctx, seq, term, nil)
		}
		return searchMsg(ctx, seq, term, scanLines(ctx, count, text, folded, term, 0, count, lineBase))
	}
}

// indexAll recomputes the match list without scrolling.
func (m *Model) indexAll() {
	m.matches = nil
	if m.term == "" {
		m.matchIdx = -1
		return
	}
	switch {
	case m.tagMatch != nil:
		m.matches = m.scanNotes(0, m.nlines())
	case m.rx != nil:
		m.matches = scanRegex(context.Background(), m.nlines(), m.lineAt, m.rx, 0, m.nlines(), m.lineBase())
	default:
		m.matches = scanLines(context.Background(), m.nlines(), m.lineAt, m.foldedFor(), m.term, 0, m.nlines(), m.lineBase())
	}
	if m.matchIdx >= len(m.matches) {
		m.matchIdx = len(m.matches) - 1
	}
}

// reindex refreshes the search state after the plain text grew.
func (m *Model) reindex() {
	if m.term == "" {
		return
	}
	m.indexAll()
}

// foldASCII lowers ASCII letters without changing byte offsets.
func foldASCII(s string) string {
	needs := false
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'A' && c <= 'Z' {
			needs = true
			break
		}
	}
	if !needs {
		return s
	}
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

// isASCII reports whether every byte is plain ASCII.
func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// ClearSearch removes the search highlights and stops the background scan.
func (m *Model) ClearSearch() {
	m.cancelSearch()
	m.searchSeq++
	m.term = ""
	m.tagMatch = nil
	m.rx = nil
	m.matches = nil
	m.matchIdx = -1
	m.matchStale = true
	m.rebuild()
}

// HighlightNext moves to the next match. It starts from the reader, so a search
// and its n begin from the same place; once a match is picked, pressing n again
// walks on from it instead of landing on it a second time.
func (m *Model) HighlightNext() {
	if i, ok := m.stepMatch(false); ok {
		m.matchIdx = i
		m.matchStale = false
		m.rebuild()
		m.showMatch(true)
	}
}

// HighlightPrevious moves to the previous match, the mirror of HighlightNext.
func (m *Model) HighlightPrevious() {
	if i, ok := m.stepMatch(true); ok {
		m.matchIdx = i
		m.matchStale = false
		m.rebuild()
		m.showMatch(true)
	}
}

// stepMatch answers where n or N goes. A selected match steps to its neighbour,
// which is what makes repeated presses walk the whole list; a reader who has
// scrolled since gets the nearest match from where they now are.
func (m Model) stepMatch(back bool) (int, bool) {
	n := len(m.matches)
	if n == 0 {
		return 0, false
	}
	if m.matchIdx >= 0 && m.matchIdx < n && !m.matchStale {
		if back {
			return (m.matchIdx - 1 + n) % n, true
		}
		return (m.matchIdx + 1) % n, true
	}
	return m.matchAfter(m.readerRow(), back)
}

func (m *Model) showMatch(moveCursor bool) {
	if m.matchIdx < 0 || m.matchIdx >= len(m.matches) {
		return
	}
	mt := m.matches[m.matchIdx]
	row := m.rowForLine(mt.Line)
	before := m.vp.YOffset()
	if m.wrapMode() {
		m.ensureContent()
	}
	m.vp.EnsureVisible(m.wrappedMatchDisplay(row, mt), mt.Start, mt.End)
	if m.wrapMode() {
		m.vp.SetXOffset(0)
	}
	if after := m.vp.YOffset(); after != before {
		// EnsureVisible scrolls sideways, which is wanted; the vertical part glides.
		m.vp.SetYOffset(before)
		m.glideTo(after)
	}
	// A note has no text to highlight, so the cursor is what says which one this
	// is. While the term is still being typed it stays put.
	if moveCursor && m.selectable {
		if l, ok := m.RowAnchor(row); ok && l.Kind == diff.Note {
			m.CursorTo(row)
		}
	}
}

// readerRow is the row the reader is on: the cursor when the pane has one, the
// reading rail when it does not, and the top of the window otherwise.
func (m Model) readerRow() int {
	if m.cursor >= 0 && m.cursorOn {
		return m.cursor
	}
	if row := m.readBarRow(); row >= 0 {
		return row
	}
	return m.topRow()
}

// matchAfter is the nearest match below (or above) row, wrapping to the other
// end when there is none, which is what n and N do at the edges.
func (m Model) matchAfter(row int, back bool) (int, bool) {
	best := -1
	for i := range m.matches {
		at := m.rowForLine(m.matches[i].Line)
		if at < 0 {
			continue
		}
		if back {
			if at < row && (best < 0 || at > m.rowForLine(m.matches[best].Line)) {
				best = i
			}
			continue
		}
		if at > row && (best < 0 || at < m.rowForLine(m.matches[best].Line)) {
			best = i
		}
	}
	if best >= 0 {
		return best, true
	}
	if len(m.matches) == 0 {
		return 0, false
	}
	if back {
		return len(m.matches) - 1, true
	}
	return 0, true
}

// nearestMatch is the first match at or below row from.
func (m Model) nearestMatch(from int) int {
	for i, mt := range m.matches {
		if m.rowForLine(mt.Line) >= from {
			return i
		}
	}
	return len(m.matches) - 1
}

// rowForLine maps a flat line index onto the row that paints it. Split mode
// pairs two lines into one row, so the row is not the index.
func (m Model) rowForLine(flat int) int {
	if m.doc != nil {
		return m.displayOfLogical(m.doc.rowForLine(flat - m.lineBase()))
	}
	if m.split {
		for i, r := range m.rows {
			if r.pre {
				continue
			}
			if (r.hasLeft && r.leftFlat == flat) || (r.hasRight && r.rightFlat == flat) {
				return m.displayOfLogical(i)
			}
		}
	}
	return m.displayOfLogical(flat)
}

// ScrollTo glides (or jumps) to a rendered-line offset and returns the command
// that drives the animation.
func (m *Model) ScrollTo(line int) tea.Cmd {
	if m.wrapMode() {
		m.ensureContent()
	}
	line = max(0, min(line, m.maxScroll()))
	if !m.smooth {
		m.vp.SetYOffset(line)
		return nil
	}
	m.pos = float64(m.vp.YOffset())
	m.vel = 0
	m.target = float64(line)
	if math.Abs(m.target-m.pos) <= smallStepRows {
		// Too short to be worth animating: land on it right away.
		m.cancelAnim()
		m.vp.SetYOffset(line)
		return nil
	}
	m.anim = true
	m.lastFrame = time.Time{}
	m.animSeq++
	return tickScroll(m.animSeq)
}

func (m *Model) JumpTo(line int) {
	m.cancelAnim()
	m.ensureContent()
	m.vp.SetYOffset(max(0, line))
	m.matchStale = true
}

// SetScroll puts the top of the viewport at a row, clamped to the document, which
// is how a reload puts the reader back.
func (m *Model) SetScroll(row int) {
	m.cancelAnim()
	limit := max(0, m.nrows()-1)
	if m.wrapMode() {
		m.ensureContent()
		limit = m.maxScroll()
	}
	m.vp.SetYOffset(max(0, min(row, limit)))
	m.matchStale = true
}

// Anchor is where the reader is: the flat line at the top of the viewport, which a
// refresh replays with SetFileAt. A flat document has no line index, so rows serve.
func (m Model) Anchor() int {
	if m.doc != nil {
		return m.doc.lineAtRow(m.logicalAt(m.topRow())) + m.lineBase()
	}
	logical := m.logicalAt(m.topRow())
	if m.split && logical >= 0 && logical < len(m.rows) {
		r := m.rows[logical]
		switch {
		case r.pre:
			return logical
		case r.fullWidth:
			return r.flat
		case r.hasLeft:
			return r.leftFlat
		case r.hasRight:
			return r.rightFlat
		}
	}
	return logical
}

// TopLine is the diff line painted at the top of the pane, the reader's place in the
// content rather than in the rows: staging removes rows above them.
func (m Model) TopLine() int {
	if m.doc != nil {
		return m.Anchor()
	}
	idx := m.logicalAt(m.topRow()) - m.gut.header - len(m.noteRows)
	if m.file == nil {
		return max(0, idx)
	}
	return max(0, min(idx, m.file.NLines()-1))
}

// rowForDiffLine is the row that paints a diff line.
func (m Model) rowForDiffLine(line int) int {
	if m.doc != nil {
		return m.displayOfLogical(m.doc.rowForLine(line - m.lineBase()))
	}
	return m.displayOfLogical(line + m.gut.header + len(m.noteRows))
}

// SetFileAt shows f with the viewport on flat line, without animating.
func (m *Model) SetFileAt(f *diff.File, line int) {
	m.SetFile(f)
	m.JumpToLine(line)
}

// RowLine is the diff line a row paints, if it paints one.
func (m Model) RowLine(row int) (diff.Line, bool) {
	lines := m.linesAt(row)
	if len(lines) == 0 {
		return diff.Line{}, false
	}
	return lines[0], true
}

// SetNoteDrift installs the predicate that marks drifted note rows.
func (m *Model) SetNoteDrift(fn func(id string) bool) {
	m.noteDrift = fn
	m.invalidateWrap(true)
	m.pushContent()
}

// RowAnchor is the line a note on this row anchors to. A split row can hold a
// deletion on the left and its replacement on the right, and only the side with
// a new number is somewhere a note can live.
func (m Model) RowAnchor(row int) (diff.Line, bool) {
	lines := m.linesAt(row)
	for _, l := range lines {
		if l.New != 0 {
			return l, true
		}
	}
	if len(lines) == 0 {
		return diff.Line{}, false
	}
	return lines[0], true
}

// PreRows is how many rows the pane draws above the first diff line.
func (m Model) PreRows() int { return len(m.preRows(m.file)) }

// Wraps reports whether rows soft-wrap.
func (m Model) Wraps() bool { return m.wrapMode() }

// NoteWidth is the cells a note body has, or 0 when rows soft-wrap.
func (m Model) NoteWidth() int {
	if m.wrapMode() {
		return 0
	}
	w := m.rowBudget()
	if m.showLineNumbers && !m.split {
		w -= m.gut.cells()
	}
	return max(1, w)
}

// JumpToLine puts the viewport on the row that paints flat line, immediately.
func (m *Model) JumpToLine(line int) {
	row := m.rowForLine(max(0, line))
	m.JumpTo(m.displayLineOf(row))
}

// CancelScroll stops any running scroll animation.
func (m *Model) CancelScroll() { m.cancelAnim() }

// glideTo moves the window to a row, gliding when smooth scrolling is on. The frame
// command is kept for TakeScrollCmd, since a cursor movement cannot return it.
func (m *Model) glideTo(row int) { m.scrollCmd = m.ScrollTo(row) }

// TakeScrollCmd hands over the command driving the last glide, and forgets it.
func (m *Model) TakeScrollCmd() tea.Cmd {
	c := m.scrollCmd
	m.scrollCmd = nil
	return c
}

func (m *Model) cancelAnim() {
	m.anim = false
	m.vel = 0
	m.lastFrame = time.Time{}
	m.animSeq++
	m.scrollCmd = nil
}

func (m *Model) updateScroll(now time.Time) tea.Cmd {
	if !m.anim {
		return nil
	}

	// Advance by the time that actually elapsed, capped so a long gap does not fling
	// the view.
	dt := now.Sub(m.lastFrame)
	if m.lastFrame.IsZero() || dt <= 0 {
		dt = frameInterval
	}
	dt = max(frameInterval/4, min(dt, 50*time.Millisecond))
	m.lastFrame = now

	m.target = max(0, min(m.target, float64(m.maxScroll())))
	// Stiffness grows with the distance left; rebuilt per frame because the spring
	// bakes its timestep into its coefficients.
	freq := baseSpringFreq + math.Min(math.Abs(m.target-m.pos)*0.6, maxSpringFreq-baseSpringFreq)
	m.spring = harmonica.NewSpring(dt.Seconds(), freq, 1.0)
	m.pos, m.vel = m.spring.Update(m.pos, m.vel, m.target)

	if math.Abs(m.target-m.pos) < 0.02 && math.Abs(m.vel) < 0.5 {
		m.pos, m.vel, m.anim = m.target, 0, false
		m.vp.SetYOffset(int(math.Round(m.target)))
		// A wheel scroll names no row, so once it lands the cursor is brought back on
		// screen. During the glide it is left alone: dragging it would cancel it.
		m.keepCursorInView()
		// Bringing the cursor back is itself a move of the window, and it glides.
		return m.TakeScrollCmd()
	}
	m.vp.SetYOffset(int(math.Round(m.pos)))
	return tickScroll(m.animSeq)
}

func tickScroll(seq int) tea.Cmd {
	return tea.Tick(frameInterval, func(at time.Time) tea.Msg {
		return scrollFrameMsg{seq: seq, at: at}
	})
}

// NextHunk moves to the next hunk header. The first press from above the first
// hunk lands on that hunk.
func (m *Model) NextHunk() tea.Cmd {
	next := m.CurrentHunkIndex() + 1
	if next < 0 || next >= len(m.hunks) {
		return nil
	}
	m.hunkCur = next
	return m.goToRow(m.hunks[next])
}

// PrevHunk moves to the previous hunk header, if any.
func (m *Model) PrevHunk() tea.Cmd {
	cur := m.CurrentHunkIndex()
	if cur > 0 {
		m.hunkCur = cur - 1
		return m.goToRow(m.hunks[cur-1])
	}
	m.hunkCur = 0
	return m.goToRow(0)
}

// goToRow is how a navigation key moves the pane: with a staging cursor the cursor
// goes to the row, without one only the window moves.
func (m *Model) goToRow(row int) tea.Cmd {
	if !m.Selectable() {
		return m.ScrollTo(m.displayLineOf(row))
	}
	m.setCursor(row)
	// A jump reads best with its row at the top of the pane.
	m.glideTo(m.displayLineOf(row))
	return nil
}

// PageDown moves the reader a screenful on, and PageUp a screenful back.
func (m *Model) PageDown() tea.Cmd {
	if !m.Selectable() {
		return m.ScrollTo(min(m.vp.YOffset()+m.vpHeight(), m.maxScroll()))
	}
	m.moveByPage(m.vpHeight())
	return nil
}

// PageUp moves the reader a screenful back.
func (m *Model) PageUp() tea.Cmd {
	if !m.Selectable() {
		return m.ScrollTo(max(0, m.vp.YOffset()-m.vpHeight()))
	}
	m.moveByPage(-m.vpHeight())
	return nil
}

// GotoTop moves to the first row a keystroke can act on.
func (m *Model) GotoTop() tea.Cmd {
	if !m.Selectable() {
		return m.ScrollTo(0)
	}
	// A document materialises only a window of blocks: bring this row's back.
	m.rowAt(0)
	if row := m.firstItemRow(0); row >= 0 {
		m.setCursor(row)
	}
	m.glideTo(0)
	return nil
}

// GotoBottom moves to the last row a keystroke can act on; the trailing context
// is not something to act on.
func (m *Model) GotoBottom() tea.Cmd {
	if !m.Selectable() {
		m.ensureContent()
		return m.scrollToEnd()
	}
	m.ensureContent()
	m.rowAt(max(0, m.nrows()-1))
	if row := m.lastItemRow(); row >= 0 {
		m.setCursor(row)
	}
	// The last thing to act on is rarely the last row, so the window goes to the end.
	m.glideTo(m.maxScroll())
	return nil
}

// scrollToEnd puts the window at the bottom without touching the cursor.
func (m *Model) scrollToEnd() tea.Cmd {
	if !m.smooth {
		m.vp.GotoBottom()
		return nil
	}
	m.pos = float64(m.vp.YOffset())
	m.vel = 0
	m.target = float64(m.maxScroll())
	m.anim = true
	m.animSeq++
	return tickScroll(m.animSeq)
}

// JumpToBand scrolls smoothly to the per-file band with the given index.
func (m *Model) JumpToBand(i int) tea.Cmd {
	if i < 0 || i >= len(m.fileBands) {
		return nil
	}
	return m.ScrollTo(m.displayLineOf(m.fileBands[i]))
}

// JumpToBandNow jumps to a band immediately, so rapid selection changes never
// queue animations.
func (m *Model) JumpToBandNow(i int) {
	if i < 0 || i >= len(m.fileBands) {
		return
	}
	m.hunkCur = -1
	m.JumpTo(m.displayLineOf(m.fileBands[i]))
}

// GotoBand moves the cursor into block i and glides the window to it, so the
// sidebar and the pane agree about which file a keystroke acts on.
func (m *Model) GotoBand(i int) {
	if !m.HasBand(i) {
		return
	}
	if m.Selectable() {
		m.CursorToBand(i)
	}
	m.glideTo(max(0, m.displayLineOf(m.fileBands[i])))
}

// HasBand reports whether band i has been laid out yet.
func (m Model) HasBand(i int) bool { return i >= 0 && i < len(m.fileBands) }

// CurrentHunkIndex returns the hunk a keystroke acts on, or -1: the one the cursor
// is in, or without a cursor the one at the top of the window.
func (m Model) CurrentHunkIndex() int {
	cur := m.topRow()
	if m.HasCursor() {
		cur = m.cursor
	}
	if m.hunkCur >= 0 && m.hunkCur < len(m.hunks) {
		h := m.displayLineOf(m.hunks[m.hunkCur])
		if h >= m.vp.YOffset() && h < m.vp.YOffset()+m.vpHeight() {
			return m.hunkCur
		}
	}
	idx := -1
	for i, h := range m.hunks {
		if h <= cur {
			idx = i
		}
	}
	return idx
}

// CurrentHunkPatch returns the raw patch text of the hunk in view.
func (m Model) CurrentHunkPatch() string {
	idx := m.CurrentHunkIndex()
	if idx < 0 {
		return ""
	}
	if m.doc != nil {
		block, local := -1, -1
		if idx < len(m.hunkBlock) {
			block, local = int(m.hunkBlock[idx]), int(m.hunkLocal[idx])
		}
		return m.doc.patchAt(idx, block, local)
	}
	if m.file == nil || idx >= m.file.NHunks() {
		return ""
	}
	return m.file.HunkPatch(idx)
}

func clearBacking[T any](values []T) {
	if cap(values) > 0 {
		clear(values[:cap(values)])
	}
}

func (m *Model) releaseRows() {
	clearBacking(m.rows)
	clearBacking(m.plain)
	clearBacking(m.folded)
	m.rows = nil
	m.plain = nil
	m.folded = nil
	m.blank = nil
	m.wrapPrefix = nil
	m.cache.reset()
}

func (m *Model) invalidateSearchCoordinates() {
	if m.term == "" {
		return
	}
	m.searchSeq++
	m.matches = nil
	m.matchIdx = -1
}

func (m *Model) relayoutMetadata() {
	m.invalidateSearchCoordinates()
	m.setContent()
	m.reindex()
}

// buildRows lays out the content rows and their searchable text for this mode.
func (m *Model) buildRows() {
	clearBacking(m.rows)
	clearBacking(m.plain)
	clearBacking(m.folded)
	m.invalidateWrap(false)
	m.rows = m.rows[:0]
	m.plain = m.plain[:0]
	m.folded = nil
	m.indexed = 0
	m.laid = 0

	for _, n := range m.noteRows {
		m.rows = append(m.rows, contentRow{pre: true, text: n})
	}
	m.plain = append(m.plain, m.notePlain...)

	if m.file != nil && m.file.Path() != "" {
		m.rows = append(m.rows, contentRow{pre: true, text: m.renderHeader(m.file)})
		m.plain = append(m.plain, m.file.Path())
	}
	if m.file != nil {
		m.appendRows(0)
	}
}

// appendRows lays out lines from index from onwards, keeping the rows before it.
func (m *Model) appendRows(from int) {
	if m.file == nil || from >= m.file.NLines() {
		return
	}
	base := len(m.noteRows)
	if m.hasFileHeader() {
		base++
	}
	lines := m.file.LinesRange(from, m.file.NLines())

	if m.split {
		m.rows = append(m.rows, splitRows(lines, base+from)...)
	} else {
		for i, l := range lines {
			m.rows = append(m.rows, contentRow{
				fullWidth: true,
				line:      l,
				flat:      base + from + i,
				hunk:      l.Kind == diff.HunkHeader,
			})
		}
	}
	for _, l := range lines {
		m.plain = append(m.plain, l.Text)
	}
	m.laid = from + len(lines)
}

// splitRows pairs deletion and addition runs into side-by-side rows.
func splitRows(lines []diff.Line, base int) []contentRow {
	rows := make([]contentRow, 0, len(lines))

	for i := 0; i < len(lines); {
		l := lines[i]
		if l.Kind == diff.Deletion || l.Kind == diff.Addition {
			start := i
			for i < len(lines) && (lines[i].Kind == diff.Deletion || lines[i].Kind == diff.Addition) {
				i++
			}
			var dels, adds []int
			for j := start; j < i; j++ {
				switch lines[j].Kind {
				case diff.Deletion:
					dels = append(dels, j)
				case diff.Addition:
					adds = append(adds, j)
				}
			}
			for k := 0; k < max(len(dels), len(adds)); k++ {
				var r contentRow
				if k < len(dels) {
					r.left, r.hasLeft, r.leftFlat = lines[dels[k]], true, base+dels[k]
				}
				if k < len(adds) {
					r.right, r.hasRight, r.rightFlat = lines[adds[k]], true, base+adds[k]
				}
				rows = append(rows, r)
			}
			continue
		}

		full := l.Kind == diff.HunkHeader || l.Kind == diff.NoNewline || l.Kind == diff.Note
		rows = append(rows, contentRow{
			fullWidth: full,
			line:      l,
			flat:      base + i,
			hunk:      l.Kind == diff.HunkHeader,
			left:      l,
			hasLeft:   true,
			leftFlat:  base + i,
			right:     l,
			hasRight:  true,
			rightFlat: base + i,
		})
		i++
	}

	return rows
}

// setContent lays out the rows for this mode and refreshes the viewport index.
func (m *Model) setContent() {
	m.refreshNoteRows()
	if m.doc != nil {
		m.rebuild()
		return
	}
	m.buildRows()
	m.rebuild()
}

// rebuild refreshes the search index, navigation stops, content width and the line
// count. Wrap mode records row heights without rendering their text.
func (m *Model) rebuild() {
	m.refreshNoteRows()
	m.gut.header = 0
	if m.hasFileHeader() {
		m.gut.header = 1
	}
	m.updateGutterWidth()
	if m.doc != nil {
		m.doc.setMode(m.split)
		// The rows above the document are replaced every time: a note wraps
		// into a different number of rows when the window changes width, and a
		// document built from one file has to follow that.
		m.doc.setPre(m.preRows(m.file), m.preText(m.file))
		m.rebuildNav()
		m.rebuildDoc()
		return
	}

	m.cache.reset()

	m.hunks = m.hunks[:0]
	m.fileBands = m.fileBands[:0]
	m.hunkBlock = m.hunkBlock[:0]
	m.hunkLocal = m.hunkLocal[:0]
	m.contentWidth = 0
	m.indexed = 0
	m.indexRows()
	m.rebuildFolds()
	m.pushContent()
}

// indexRows folds the rows laid out since the last pass into the navigation stops
// and the content width; appending only adds rows at the end.
func (m *Model) indexRows() {
	for i := m.indexed; i < len(m.rows); i++ {
		r := m.rows[i]
		if r.hunk {
			m.hunks = append(m.hunks, i)
			if strings.HasPrefix(r.line.Text, "── ") {
				m.fileBands = append(m.fileBands, i)
			}
		}
		m.contentWidth = max(m.contentWidth, m.rowWidth(i, r))
	}
	m.indexed = len(m.rows)
}

// contentSyncStep is the smallest lag the viewport's line count may build up
// behind the document while it streams.
const contentSyncStep = 1024

// contentSyncFactor is how far that lag may scale with the document. Syncing
// the viewport hands it every blank line, which the viewport walks once each,
// so a resync costs O(total rows): a stream that resynced per chunk would pay
// O(rows * chunks) overall, and soft wrap multiplies the row count by the wrap
// factor. Tolerating a proportional lag bounds the total resync work to a
// constant multiple of the final row count instead.
//
// The count stays exact whenever the reader can perceive it: scrolling, the
// cursor, jumps and the end of the stream all force a resync through
// ensureContent or SyncContent.
const contentSyncFactor = 16

// contentLagTolerance is how far the viewport's line count may trail the
// document before pushContent resyncs it.
func contentLagTolerance(known int) int {
	return max(contentSyncStep, known/contentSyncFactor)
}

// pushContent hands the row count to the viewport and styles rows on demand.
func (m *Model) pushContent() {
	m.vp.SetWidth(m.vpWidth())
	m.vp.SetHeight(m.vpHeight())
	n := m.nrows()
	count := n
	if m.wrapMode() {
		if m.width <= 0 || m.height <= 0 {
			m.wrapPrefix = append(m.wrapPrefix[:0], 0)
			m.syncViewport(0)
			return
		}
		if len(m.wrapPrefix) == 0 {
			m.wrapPrefix = append(m.wrapPrefix, 0)
		}
		if len(m.wrapPrefix) > n+1 {
			m.wrapPrefix = append(m.wrapPrefix[:0], 0)
		}
		m.appendWrapPrefix(n)
		count = m.wrapPrefix[len(m.wrapPrefix)-1]
	}
	m.syncViewport(count)
}

// appendWrapPrefix extends wrapPrefix across the logical rows it has not reached
// yet. A virtual document measures a whole block at a time, so the per-row
// bookkeeping of the generic path only runs for flat documents or folds, and the
// rows a stream adds cost one block lookup each rather than one per row.
func (m *Model) appendWrapPrefix(n int) {
	from := len(m.wrapPrefix) - 1
	if from >= n {
		return
	}
	// At least one display row per logical row; wrapped lines may need more and
	// append grows again for those.
	if cap(m.wrapPrefix) < n+1 {
		m.wrapPrefix = slices.Grow(m.wrapPrefix, n+1-len(m.wrapPrefix))
	}
	if m.visibleRows == nil && m.doc != nil {
		m.appendBlockWrapPrefix(from, n)
		return
	}
	lines := m.wrapPrefix[from]
	for row := from; row < n; row++ {
		lines += max(1, m.wrapHeightAt(row))
		m.wrapPrefix = append(m.wrapPrefix, lines)
	}
}

func (m *Model) syncViewport(n int) {
	if len(m.blank) > 0 && n > len(m.blank) && n-len(m.blank) < contentLagTolerance(len(m.blank)) {
		return
	}
	m.setViewportLines(n)
}

// setViewportLines makes the viewport's line count exactly n. The viewport has
// no way to set the count alone: SetContentLines walks every line, so it is the
// expensive half of a resync. The slice is kept with spare capacity and only
// resized in place, and callers that can leave the count behind (a stream) do.
func (m *Model) setViewportLines(n int) {
	if cap(m.blank) < n {
		capacity := max(n, max(16, 2*cap(m.blank)))
		grown := make([]string, n, capacity)
		if len(m.blank) > 0 {
			grown[0] = m.blank[0]
		}
		m.blank = grown
	} else {
		m.blank = m.blank[:n]
	}
	if n > 0 {
		m.blank[0] = " "
		if !m.wrapMode() && m.contentWidth > m.vpWidth() {
			m.blank[0] = strings.Repeat(" ", m.contentWidth)
		}
	}
	m.vp.SetContentLines(m.blank)
}

// ExtendFile appends blocks, keeping the rows already laid out, the scroll position
// and the search, so a document never jumps under the reader.
func (m *Model) ExtendFile(f *diff.File) {
	if m.file == nil || f == nil {
		m.SetFile(f)
		return
	}

	from := m.laid
	m.file = f
	m.gut.file = f
	if from > f.NLines() {
		// Not an append: relayout from scratch.
		m.setContent()
		m.reindex()
		return
	}

	m.appendRows(from)
	clearBacking(m.folded)
	m.folded = nil
	m.reindex()
	m.indexRows()
	m.extendFolds()
	if m.wrapMode() {
		m.blank = m.blank[:0]
	}
	m.pushContent()
}

// tabDisplayWidth returns the rendered cell width of s, counting each tab as
// 4 spaces to match styles.WriteSyntax / styles.WriteHighlight.
func tabDisplayWidth(s string) int {
	tabs := strings.Count(s, "\t")
	if tabs == 0 {
		return ansi.StringWidth(s)
	}
	return ansi.StringWidth(s) + 4*tabs
}

// rowWidth is one row's contribution to the content width, which drives the
// horizontal scrollbar.
func (m Model) rowWidth(row int, r contentRow) int {
	foldW := m.foldMarkerWidth(row)
	if m.split {
		colW, _ := splitColumnWidths(m.rowBudget() - foldW)
		gut := 0
		if m.showLineNumbers {
			gut = m.gut.numW + 1
		}
		contentW := max(1, colW-gut)
		widest := 0
		if r.hasLeft {
			widest = max(widest, tabDisplayWidth(r.left.Text))
		}
		if r.hasRight {
			widest = max(widest, tabDisplayWidth(r.right.Text))
		}
		if widest <= contentW {
			return m.rowBudget()
		}
		return m.rowBudget() + (widest - contentW)
	}

	if r.pre {
		return foldW + tabDisplayWidth(r.text)
	}
	gut := 0
	if m.showLineNumbers {
		gut = m.gut.cells()
	}
	return foldW + gut + tabDisplayWidth(r.line.Text)
}

// visibleLines renders the rows currently in view.
func (m Model) visibleLines(w, h int) []string {
	yoff := m.vp.YOffset()
	start := min(yoff, m.nrows())
	end := min(start+h, m.nrows())

	if m.cache.xoff != m.vp.XOffset() || m.cache.width != w {
		m.cache.xoff, m.cache.width = m.vp.XOffset(), w
		m.cache.reset()
	}

	out := make([]string, 0, h)
	for i := start; i < end; i++ {
		line, ok := m.cache.rows[i]
		if !ok {
			line = m.paintRow(i)
			if len(m.cache.rows) < maxCachedRows {
				m.cache.rows[i] = line
			}
		}
		// The cursor bar is prepended outside the cache: it changes with a keystroke.
		out = append(out, m.barAt(i)+line)
	}
	for len(out) < h {
		out = append(out, strings.Repeat(" ", w))
	}
	return out
}

// paintRow styles, clips and pads one row. The result depends only on the row, the
// width and the horizontal offset, which is what the cache keys on.
func (m Model) paintRow(i int) string {
	gutW := 0
	if m.showLineNumbers && !m.split {
		gutW = m.gut.cells()
	}
	marker := m.foldMarker(i)
	markerW := ansi.StringWidth(marker)
	contentW := max(0, m.rowBudget()-gutW-markerW)
	x := m.vp.XOffset()

	var text string
	var r contentRow
	if m.split {
		// Split columns are laid out to the width they are given, so the bar comes out of
		// the budget instead of overflowing.
		text = m.splitRow(i, contentW)
	} else {
		r = m.rowAt(i)
		text = m.renderRow(i, r)
		switch {
		case x > 0:
			text = ansi.Cut(text, x, x+contentW)
		case ansi.StringWidth(text) > contentW:
			text = ansi.Cut(text, 0, contentW)
		}
	}

	// The bar is prepended by visibleLines, so this depends only on document and width.
	line := gutterText(m.gut, viewport.GutterContext{Index: i, TotalLines: m.nrows()}) + marker + text
	if pad := m.rowBudget() - ansi.StringWidth(line); pad > 0 {
		if !m.split && isDiffChange(r.line.Kind) {
			// Horizontal clipping happens after renderLine pads its row. Restore
			// the cells cut from that padding at the visible row's right edge.
			var b strings.Builder
			b.Grow(len(line) + pad + 48)
			b.WriteString(line)
			m.styles.WritePad(&b, syntaxKind(r.line.Kind), pad)
			return b.String()
		}
		line += strings.Repeat(" ", pad)
	}
	return line
}

// spansFor returns the match run of one line; matches are sorted, so this is a
// binary search instead of a map. The three-index slice prevents callers from
// overwriting subsequent entries in m.matches when appending temporary spans.
func (m Model) spansFor(line int) []Match {
	i := sort.Search(len(m.matches), func(k int) bool { return m.matches[k].Line >= line })
	if i >= len(m.matches) || m.matches[i].Line != line {
		return nil
	}
	j := i
	for j < len(m.matches) && m.matches[j].Line == line {
		j++
	}
	return m.matches[i:j:j]
}

func (m Model) renderRow(row int, r contentRow) string {
	switch {
	case r.pre:
		return r.text
	case r.fullWidth:
		return m.renderLine(row, r.line, r.flat)
	default:
		return m.renderSplitRow(row)
	}
}

func (m Model) renderHeader(f *diff.File) string {
	if m.split {
		// Split mode gets a header per column, with the change counts.
		leftW, rightW := splitColumnWidths(m.rowBudget())
		return m.headerSide(pathOr(f.OldPath, f), f, leftW) + " " +
			m.headerSide(pathOr(f.NewPath, f), f, rightW)
	}

	var b strings.Builder
	b.WriteString(m.styles.GrayFg(f.Path()))
	if f.Binary {
		b.WriteString(" ")
		b.WriteString(m.styles.DiffBinary().Render("binary"))
		return b.String()
	}
	adds, dels := m.diffStats(f)
	b.WriteString(adds)
	b.WriteString(dels)
	return b.String()
}

func (m Model) diffStats(f *diff.File) (adds, dels string) {
	addText := fmt.Sprintf("  +%d", f.Additions)
	delText := fmt.Sprintf(" -%d", f.Deletions)
	if m.muted() {
		return m.styles.DimBrightGrayFg(addText), m.styles.DimBrightGrayFg(delText)
	}
	return m.styles.GreenFg(addText), m.styles.RedFg(delText)
}

// headerSide renders one column of the split header, truncated to its
// column and padded so the two halves line up.
func (m Model) headerSide(path string, f *diff.File, width int) string {
	if width <= 0 {
		return ""
	}
	stats := ""
	if !f.Binary {
		adds, dels := m.diffStats(f)
		stats = adds + dels
	} else {
		stats = " " + m.styles.DiffBinary().Render("binary")
	}

	pathBudget := width - ansi.StringWidth(stats) - 1
	if pathBudget < 1 {
		pathBudget = 1
	}

	var b strings.Builder
	b.WriteString(m.styles.GrayFg(tailTruncate(path, pathBudget)))
	b.WriteString(stats)
	out := ansi.Truncate(b.String(), max(1, width), "…")
	if pad := width - ansi.StringWidth(out); pad > 0 {
		out += strings.Repeat(" ", pad)
	}
	return out
}

func pathOr(path string, f *diff.File) string {
	if path != "" {
		return path
	}
	return f.Path()
}

// tailTruncate shortens a path from the left so the file name stays visible.
func tailTruncate(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= w {
		return s
	}
	const ellipsis = "…"
	return ansi.TruncateLeft(s, ansi.StringWidth(s)-w+ansi.StringWidth(ellipsis), ellipsis)
}

// renderLine renders one full-width diff line with word-level highlights and
// search matches baked in. flatIdx is the line's index into the plain lines.
func (m Model) renderLine(row int, l diff.Line, flatIdx int) string {
	if l.Kind == diff.Note {
		return m.renderNote(row, l)
	}
	if l.Text == "" && !isDiffChange(l.Kind) {
		return ""
	}
	foldW := m.foldMarkerWidth(row)
	padTarget := 0
	if m.vpWidth() > 0 && !m.muted() && isDiffChange(l.Kind) {
		padTarget = m.changeCodeWidth(foldW)
	}
	base, out, padded := m.styledTextSidePad(row, l, flatIdx, -1, padTarget)
	if padded {
		return out
	}
	if isDiffChange(l.Kind) {
		return m.padChangeLine(out, l.Kind, foldW)
	}
	return m.padLine(out, base, foldW)
}

// renderNote draws the tag pill and the body; a tail row paints the pill's
// width as blank.
func (m Model) renderNote(row int, l diff.Line) string {
	icon, word, pill, body := m.styles.Note(l.NoteTag)
	label := " " + icon + " " + word + " "

	var b strings.Builder
	if l.NoteTail {
		b.WriteString(body.Render(strings.Repeat(" ", lipgloss.Width(label))))
	} else {
		b.WriteString(pill.Render(label))
		b.WriteString(body.Render(" "))
	}
	if l.Text != "" {
		if l.NoteID == "" {
			// Typing: the bubble paints itself, cursor and spacing included.
			b.WriteString(l.Text)
		} else {
			b.WriteString(body.Render(l.Text))
		}
	}
	if !l.NoteTail && l.NoteID != "" && m.noteDrift != nil && m.noteDrift(l.NoteID) {
		b.WriteString(m.styles.NoteDrift().Render("  drifted"))
	}
	return m.padLine(b.String(), body, m.foldMarkerWidth(row))
}

// styledText renders one line's text, resolving token, word and search styles
// per boundary. Lines with nothing to highlight take the fast path.
func (m Model) styledText(row int, l diff.Line, flatIdx int) (lipgloss.Style, string) {
	return m.styledTextSide(row, l, flatIdx, -1)
}

// styledTextSide renders one line's text for unified (side -1) or split mode.
func (m Model) styledTextSide(row int, l diff.Line, flatIdx, side int) (lipgloss.Style, string) {
	base, out, _ := m.styledTextSidePad(row, l, flatIdx, side, 0)
	return base, out
}

func isDiffChange(kind diff.LineKind) bool {
	return kind == diff.Addition || kind == diff.Deletion
}

// changeCodeWidth is the width available to source text in a unified row.
func (m Model) changeCodeWidth(foldW int) int {
	width := m.rowBudget() - foldW
	if !m.split {
		width -= m.gut.prefixCells()
	}
	return width
}

// changeCodePad returns the styled spaces needed at a changed row's right
// edge. Wrapped rows stop at the next segment boundary rather than adding a
// whole extra segment when their source already ends at an exact boundary.
func changeCodePad(textWidth, codeWidth int, wrap bool) int {
	if codeWidth <= 0 {
		return 0
	}
	if textWidth == 0 {
		return codeWidth
	}
	if wrap {
		return (codeWidth - textWidth%codeWidth) % codeWidth
	}
	return max(0, codeWidth-textWidth)
}

// padChangeLine is the Unicode/muted counterpart to the ASCII fast path in
// styledTextSidePad. It is also what paints wholly empty changed rows.
func (m Model) padChangeLine(out string, kind diff.LineKind, foldW int) string {
	pad := changeCodePad(lipgloss.Width(out), m.changeCodeWidth(foldW), m.wrapMode())
	if pad <= 0 {
		return out
	}
	return out + m.styles.PadSyntax(syntaxKind(kind), pad)
}

// asciiDisplayWidth returns the display column width of s when every byte is
// printable ASCII or a tab (expanded to 4 cells to match lipgloss), avoiding
// ANSI parsing when padding unified diff rows.
func asciiDisplayWidth(s string) (int, bool) {
	w := 0
	for i := range len(s) {
		c := s[i]
		if c >= 0x20 && c < 0x7f {
			w++
		} else if c == '\t' {
			w += 4
		} else {
			return 0, false
		}
	}
	return w, true
}

func (m Model) styledTextSidePad(row int, l diff.Line, flatIdx, side, padTarget int) (lipgloss.Style, string, bool) {
	base := m.lineStyles(l)
	if l.Text == "" {
		return base, "", false
	}
	if m.muted() {
		return base, base.Render(l.Text), false
	}

	kind := syntaxKind(l.Kind)
	isDiffRow := l.Kind == diff.Addition || l.Kind == diff.Deletion || l.Kind == diff.Context
	pad, canPad := 0, false
	if padTarget > 0 && isDiffChange(l.Kind) {
		if w, ok := asciiDisplayWidth(l.Text); ok {
			canPad = true
			pad = changeCodePad(w, padTarget, m.wrapMode())
		}
	}

	toks, signCols := m.tokensWithSign(row, l, side)
	spans := m.spansFor(flatIdx)
	words := l.WordRanges()
	selectionStart, selectionEnd, hasSelection := m.selectionSpan(row, side)
	if len(toks) == 0 && len(words) == 0 && len(spans) == 0 && !hasSelection {
		if isDiffRow {
			var b strings.Builder
			b.Grow(len(l.Text) + pad + 48)
			if isDiffChange(l.Kind) && signCols > 0 && len(l.Text) >= signCols {
				m.styles.WriteDiffSign(&b, kind, l.Text[:signCols])
				if len(l.Text) > signCols {
					m.styles.WriteSyntax(&b, kind, crayon.Plain, false, l.Text[signCols:])
				}
			} else {
				m.styles.WriteSyntax(&b, kind, crayon.Plain, false, l.Text)
			}
			if canPad && pad > 0 {
				m.styles.WritePad(&b, kind, pad)
			}
			return base, b.String(), canPad
		}
		return base, base.Render(l.Text), false
	}

	var selected [2]int
	var hasSel bool
	if m.matchIdx >= 0 && m.matchIdx < len(m.matches) {
		sel := m.matches[m.matchIdx]
		if sel.Line == flatIdx {
			selected = [2]int{sel.Start, sel.End}
			hasSel = true
		}
	}

	allSpans := spans
	if hasSelection {
		allSpans = append(allSpans, Match{Start: selectionStart, End: selectionEnd})
	}
	var boundBuf [64]int
	bounds := tokenBounds(boundarySetInto(boundBuf[:0], 0, len(l.Text), words, allSpans), toks, len(l.Text), signCols)

	var b strings.Builder
	b.Grow(len(l.Text) + len(bounds)*36 + 32)
	tokIdx := 0
	for i := 0; i+1 < len(bounds); i++ {
		a, z := bounds[i], bounds[i+1]
		if a == z {
			continue
		}
		mid := (a + z) / 2
		class := crayon.Plain
		for tokIdx < len(toks) {
			ts, te, tc := toks[tokIdx].Unpack()
			if int(te)+signCols <= mid {
				tokIdx++
				continue
			}
			if int(ts)+signCols <= mid {
				class = tc
			}
			break
		}
		seg := l.Text[a:z]
		switch {
		case hasSel && posInSpan(selected, mid):
			m.styles.WriteHighlight(&b, 1, seg)
		case hasSelection && mid >= selectionStart && mid < selectionEnd:
			m.styles.WriteHighlight(&b, 2, seg)
		case containsMatch(spans, mid):
			m.styles.WriteHighlight(&b, 0, seg)
		case containsSpan(words, mid):
			m.styles.WriteSyntax(&b, kind, class, true, seg)
		case class != crayon.Plain || isDiffRow:
			if a < signCols && class == crayon.Plain && isDiffChange(l.Kind) && signCols > 0 {
				signEnd := min(z, signCols)
				m.styles.WriteDiffSign(&b, kind, l.Text[a:signEnd])
				if signEnd < z {
					m.styles.WriteSyntax(&b, kind, class, false, l.Text[signEnd:z])
				}
			} else {
				m.styles.WriteSyntax(&b, kind, class, false, seg)
			}
		default:
			// Text no token owns on a hunk header or no-newline marker keeps
			// its own band style instead of taking the context wash.
			b.WriteString(base.Render(seg))
		}
	}
	if canPad && pad > 0 {
		m.styles.WritePad(&b, kind, pad)
	}
	return base, b.String(), canPad
}

// syntaxKind maps a line kind to the row kind the token styles are indexed by.
func syntaxKind(k diff.LineKind) int {
	switch k {
	case diff.Addition:
		return styles.SyntaxAdd
	case diff.Deletion:
		return styles.SyntaxDel
	default:
		return styles.SyntaxContext
	}
}

// tokenBounds merges the edges of a line's tokens into a sorted boundary set.
// Token offsets are source offsets, so they move past the diff sign columns.
func tokenBounds(set []int, toks []crayon.Token, n, signCols int) []int {
	if len(toks) == 0 {
		return set
	}
	for _, w := range toks {
		start, end, _ := w.Unpack()
		set = append(set, clampIndex(int(start)+signCols, n), clampIndex(int(end)+signCols, n))
	}
	slices.Sort(set)
	return slices.Compact(set)
}

// clampIndex keeps a boundary inside a line of n bytes.
func clampIndex(v, n int) int { return min(max(v, 0), n) }

// fileAtRow returns the file behind a document row, which decides the language.
// Only the all-changes view and a commit hold several files in one document.
// The commit view is one flat row slice, and the rows of it are told apart by
// the segments Aggregate recorded.
//
// rowSource is where a rendered row's tokens come from. A row belongs to a
// document, to the rows of that document written in one language, and to the
// path that names the language. Most documents are one file from top to bottom;
// a commit is one band of the aggregate per file.
type rowSource struct {
	file *diff.File
	path string
	from int
	to   int
	// signCols is set for aggregate segments: their synthetic File is Modified,
	// while each originating band may have a different combined sign width.
	signCols int
	side     int8 // 0 = full file or new-side window, 1 = old-side window
}

func (s rowSource) signColumns() int {
	if s.signCols > 0 {
		return s.signCols
	}
	return s.file.SignCols()
}

// combined reports whether rows use combined-diff numbering: deletion rows
// carry their positive result line in New and leave Old zero. Standalone files
// retain Unmerged; aggregate segments recover it from their per-segment signs.
func (s rowSource) combined() bool {
	return s.file != nil && s.file.Kind == diff.Unmerged || s.signCols > 1
}

// synCheckpoints caches resumable per-chunk scanner cursors for a huge paged
// diff so scrolling or jumping forward avoids re-scanning from line 1.
type synCheckpoints struct {
	lang *crayon.Language
	step int // syntaxWindowLines (512)
	// oldCur[k] / newCur[k] is the Cursor at the start of chunk k (line k*step + 1).
	// Entry 0 is the zero Cursor (start of file, line 1).
	oldCur []crayon.Cursor
	newCur []crayon.Cursor
}

// synMeta holds mutable syntax cache bookkeeping shared by pointer across
// value-receiver copies of Model: LRU access timestamps, paged-file
// checkpoints, and a leaf lock protecting concurrent blockDoc evictions.
type synMeta struct {
	mu          sync.Mutex
	clock       uint64
	used        map[rowSource]uint64
	checkpoints map[*diff.File]*synCheckpoints
	// pending marks sources whose background index build is in flight so
	// repeated ticks do not launch duplicate work.
	pending map[rowSource]bool
}

func newSynMeta() *synMeta {
	return &synMeta{
		used:        make(map[rowSource]uint64),
		checkpoints: make(map[*diff.File]*synCheckpoints),
		pending:     make(map[rowSource]bool),
	}
}

func (m *Model) ensureSyntaxState() {
	if m.syn == nil {
		m.syn = make(map[rowSource]*crayondiff.Index)
	}
	if m.synMeta == nil {
		m.synMeta = newSynMeta()
	}
}

func (m *Model) clearSyntax() {
	if m.synMeta != nil {
		m.synMeta.mu.Lock()
		defer m.synMeta.mu.Unlock()
		clear(m.syn)
		clear(m.synMeta.used)
		clear(m.synMeta.checkpoints)
		clear(m.synMeta.pending)
		return
	}
	clear(m.syn)
}

func forgetFileSyntax(syn map[rowSource]*crayondiff.Index, meta *synMeta, f *diff.File) {
	if f == nil {
		return
	}
	if meta != nil {
		meta.mu.Lock()
		defer meta.mu.Unlock()
	}
	for src := range syn {
		if src.file == f {
			delete(syn, src)
			if meta != nil {
				delete(meta.used, src)
				delete(meta.pending, src)
			}
		}
	}
	if meta != nil {
		delete(meta.checkpoints, f)
	}
}

// sourceAt is the source of display row i (translated to logical row space so
// folded files and notes never shift syntax indices onto the wrong file).
func (m Model) sourceAt(row int) rowSource {
	row = m.logicalAt(row)
	var f *diff.File
	if m.doc != nil {
		f = m.doc.fileForRow(row)
		if !m.doc.single() {
			return singleSource(f)
		}
	} else {
		f = m.file
	}
	if f == nil {
		return rowSource{}
	}
	if segs := f.Segments; len(segs) > 0 {
		// A segment records the line its file starts at, but row is a screen
		// row, and split mode folds a run of replaced lines into max(dels,
		// adds) rows: from the first change on, every row sits above its line
		// and raw row subtraction would reach back into an earlier file.
		// Bands live in row space, and the aggregate writes one per file in
		// segment order, so they name the right file where lines cannot; when
		// band counts do not match segments, resolve the row back to its flat
		// f.Lines index first.
		var j int
		if len(m.fileBands) == len(segs) {
			j = sort.Search(len(m.fileBands), func(k int) bool { return m.fileBands[k] > row }) - 1
		} else {
			i := m.flatLineAtLogical(row)
			j = sort.Search(len(segs), func(k int) bool { return segs[k].Row > i }) - 1
		}
		if j >= 0 {
			to := f.NLines()
			if j+1 < len(segs) {
				to = segs[j+1].Row
			}
			return rowSource{file: f, path: segs[j].Path, from: segs[j].Row, to: to, signCols: f.SegmentSignCols(j)}
		}
	}
	return singleSource(f)
}

// flatLineAtLogical resolves a logical visual row to its 0-based index in
// f.Lines, accounting for pre rows (notes/header) and split-mode pairing.
func (m Model) flatLineAtLogical(row int) int {
	if m.doc != nil {
		if m.split {
			r := m.doc.row(row)
			if r.pre {
				return -1
			}
			pre := m.doc.preCount()
			switch {
			case r.fullWidth:
				return r.flat - pre
			case r.hasLeft:
				return r.leftFlat - pre
			case r.hasRight:
				return r.rightFlat - pre
			}
		}
		return m.doc.lineAtRow(row) - m.doc.preCount()
	}
	pre := m.gut.header + len(m.noteRows)
	if m.split && row >= 0 && row < len(m.rows) {
		r := m.rows[row]
		if r.pre {
			return -1
		}
		switch {
		case r.fullWidth:
			return r.flat - pre
		case r.hasLeft:
			return r.leftFlat - pre
		case r.hasRight:
			return r.rightFlat - pre
		default:
			return -1
		}
	}
	return row - pre
}

// singleSource is a whole file read in one language.
func singleSource(f *diff.File) rowSource {
	if f == nil {
		return rowSource{}
	}
	return rowSource{file: f, path: f.Path(), to: f.NLines()}
}

// syntaxMaxLine is the longest line worth colouring. A generated bundle or a
// minified file arrives as one enormous line, and past this length the tokens
// cost more to paint than they are worth reading, so the line keeps its diff
// wash alone. 2048 covers long HTML, SQL, JSX and Go struct-tag lines well
// within crayondiff.Index's 16,383-byte offset limit.
const syntaxMaxLine = 2048

// syntaxWindowLines is the chunk size of windowed syntax highlighting for
// single files larger than hugeFileLines. syntaxWindowLookback bounds exact
// warm-up from source line 1; a cold window without an exact checkpoint stays
// plain instead of guessing from a longer lookback. syntaxCheckpointGap is the
// largest forward gap bridged via exact cursor checkpointing on paged diffs.
const (
	syntaxWindowLines    = 512
	syntaxWindowLookback = 128
	syntaxCheckpointGap  = 16384
)

// tokensWithSign returns the token run of a diff line along with its sign
// column width, or nil when the file is not indexed and the line is painted
// with the diff wash alone. In split mode (side 0 = old/left, side 1 = new/right),
// context lines pull from their own side so divergent multiline state renders
// accurately in each column.
func (m Model) tokensWithSign(row int, l diff.Line, side int) ([]crayon.Token, int) {
	src := m.sourceAt(row)
	signCols := src.signColumns()
	if !m.syntaxOn || len(l.Text) > syntaxMaxLine {
		return nil, signCols
	}
	var idx *crayondiff.Index
	if src.to-src.from > hugeFileLines {
		idx = m.windowIndexFor(src, l, side)
	} else {
		idx = m.indexFor(src)
	}
	if src.combined() {
		switch l.Kind {
		case diff.Addition, diff.Context:
			return idx.New(l.New), signCols
		case diff.Deletion:
			return idx.Old(l.New), signCols
		}
		return nil, signCols
	}
	switch l.Kind {
	case diff.Addition:
		return idx.New(l.New), signCols
	case diff.Deletion:
		return idx.Old(l.Old), signCols
	case diff.Context:
		if side == 1 && l.New > 0 {
			return idx.New(l.New), signCols
		}
		if side == -1 && l.New > 0 {
			return idx.New(l.New), signCols
		}
		return idx.Old(l.Old), signCols
	}
	return nil, signCols
}

// windowIndexFor builds and caches a 512-line syntax index around line l in a
// huge (>50k line) file. Paged files restore exact cursor checkpoints; otherwise
// warm-up is exact only when it starts at source line 1. Unproven or degraded
// windows return nil so the renderer uses its plain diff wash instead of
// guessing. Because crayondiff.Index anchors each side at its first indexed line,
// chunks even past line 1,000,000 use only a few KiB.
func (m Model) windowIndexFor(src rowSource, l diff.Line, side int) *crayondiff.Index {
	if !m.syntaxOn || src.file == nil {
		return nil
	}
	wantOld := l.Kind == diff.Deletion || (l.Kind == diff.Context && side == 0) || l.New <= 0
	if src.combined() {
		wantOld = false
	}
	ln := l.New
	if wantOld {
		ln = l.Old
	}
	if ln <= 0 {
		return nil
	}
	chunkStart := ((ln-1)/syntaxWindowLines)*syntaxWindowLines + 1
	chunkEnd := chunkStart + syntaxWindowLines
	var keySide int8
	if wantOld && !src.file.Paged() {
		keySide = 1
	}
	key := rowSource{file: src.file, path: src.path, from: -chunkStart, to: -chunkEnd, signCols: src.signColumns(), side: keySide}
	if idx, ok := m.synGet(key); ok {
		return idx
	}
	idx := buildWindowIndex(src, chunkStart, chunkEnd, wantOld, m.synMeta)
	m.synPut(key, idx)
	return idx
}

// buildWindowIndex tokenises source lines [chunkStart, chunkEnd) on a huge diff
// after restoring an exact cursor checkpoint or advancing from source line 1.
// It returns nil when no exact continuation can be proven. For non-paged diffs,
// wantOld selects which side's line numbers drive the search and stop bound so
// old/new drift and non-code rows (Note, NoNewline) never abort indexing early.
func buildWindowIndex(src rowSource, chunkStart, chunkEnd int, wantOld bool, meta *synMeta) *crayondiff.Index {
	lang := detectSourceLang(src)
	if lang == nil {
		return nil
	}
	b := crayondiff.NewBuilderCap(lang, chunkEnd-chunkStart)
	b.SetMaxLineBytes(syntaxMaxLine)
	if src.file.Paged() {
		const (
			cpFallback = iota
			cpHit
			cpAdvance
		)
		targetIdx := (chunkStart - 1) / syntaxWindowLines
		mode := cpFallback
		var cp *synCheckpoints
		var startOld, startNew crayon.Cursor
		var resumeIdx, haveLen int

		if meta != nil && chunkStart >= 1 {
			meta.mu.Lock()
			cp = meta.checkpoints[src.file]
			if cp == nil || cp.lang != lang || cp.step != syntaxWindowLines {
				cp = &synCheckpoints{
					lang:   lang,
					step:   syntaxWindowLines,
					oldCur: []crayon.Cursor{{}},
					newCur: []crayon.Cursor{{}},
				}
				meta.checkpoints[src.file] = cp
			}
			haveLen = len(cp.oldCur)
			if targetIdx < haveLen {
				startOld, startNew = cp.oldCur[targetIdx], cp.newCur[targetIdx]
				mode = cpHit
			} else if lastIdx := haveLen - 1; chunkStart-(lastIdx*syntaxWindowLines+1) <= syntaxCheckpointGap {
				startOld, startNew = cp.oldCur[lastIdx], cp.newCur[lastIdx]
				resumeIdx = lastIdx
				mode = cpAdvance
			}
			meta.mu.Unlock()
		}

		var addedOld, addedNew []crayon.Cursor
		switch mode {
		case cpHit:
			if targetIdx > 0 {
				if startOld.Degraded() || startNew.Degraded() {
					return nil
				}
				b.SetCursors(startOld, startNew)
			}
		case cpAdvance:
			if resumeIdx > 0 {
				if startOld.Degraded() || startNew.Degraded() {
					return nil
				}
				b.SetCursors(startOld, startNew)
			}
			addedOld = make([]crayon.Cursor, 0, targetIdx-resumeIdx+1)
			addedNew = make([]crayon.Cursor, 0, targetIdx-resumeIdx+1)
			lastLine := resumeIdx*syntaxWindowLines + 1
			for ln := lastLine; ln < chunkStart; ln++ {
				skipPagedLine(b, src.file, ln)
				if ln%syntaxWindowLines == 0 {
					oc, nc := b.Cursors()
					addedOld = append(addedOld, oc)
					addedNew = append(addedNew, nc)
				}
			}
		default:
			warmStart := max(1, chunkStart-syntaxWindowLookback)
			if warmStart > 1 {
				return nil
			}
			oldFirst, newFirst := pagedFirstLines(src.file)
			b.SeedMidFile(oldFirst, newFirst, warmStart, warmStart)
			for ln := warmStart; ln < chunkStart; ln++ {
				skipPagedLine(b, src.file, ln)
			}
		}

		for ln := chunkStart; ln < chunkEnd; ln++ {
			if syntaxIndexOverBudget(b, ln-chunkStart, maxSyntaxBytes) {
				return nil
			}
			oldLine, hasOld := src.file.SourceLine(true, ln)
			newLine, hasNew := src.file.SourceLine(false, ln)
			if hasOld && hasNew && oldLine == newLine {
				b.Context(oldLine, ln, ln)
				continue
			}
			if hasOld {
				b.Old(oldLine, ln)
			}
			if hasNew {
				b.New(newLine, ln)
			}
		}

		if meta != nil && cp != nil {
			switch mode {
			case cpHit:
				if targetIdx+1 == haveLen {
					oc, nc := b.Cursors()
					meta.mu.Lock()
					if meta.checkpoints[src.file] == cp && len(cp.oldCur) == targetIdx+1 {
						cp.oldCur = append(cp.oldCur, oc)
						cp.newCur = append(cp.newCur, nc)
					}
					meta.mu.Unlock()
				}
			case cpAdvance:
				oc, nc := b.Cursors()
				addedOld = append(addedOld, oc)
				addedNew = append(addedNew, nc)
				meta.mu.Lock()
				if meta.checkpoints[src.file] == cp && len(cp.oldCur) == resumeIdx+1 {
					cp.oldCur = append(cp.oldCur, addedOld...)
					cp.newCur = append(cp.newCur, addedNew...)
				}
				meta.mu.Unlock()
			}
		}
	} else {
		if chunkStart > syntaxWindowLookback+1 {
			return nil
		}
		warmStart := max(1, chunkStart-syntaxWindowLookback)
		limit := min(src.to, src.file.NLines())
		signCols := src.signColumns()
		unmerged := src.combined()
		searchOld := wantOld && !unmerged
		searchLo, searchHi := windowSearchBounds(src.file, src.from, limit, warmStart, searchOld)
		startIdx := searchLo + sort.Search(max(0, searchHi-searchLo), func(k int) bool {
			return windowLineNumAt(src.file, searchLo+k, searchHi, searchOld) >= warmStart
		})
		for startIdx < limit {
			l, ok := src.file.LineAt(startIdx)
			if !ok {
				break
			}
			if searchOld {
				if l.Old >= warmStart {
					break
				}
			} else {
				if l.New >= warmStart {
					break
				}
			}
			startIdx++
		}
		var oldFirst, newFirst string
		if len(src.file.Segments) == 0 {
			oldFirst, newFirst = src.file.OldFirstLine, src.file.NewFirstLine
		}
		seedOld, seedNew := warmStart, warmStart
		if l, ok := src.file.LineAt(startIdx); ok {
			if l.Old > seedOld {
				seedOld = l.Old
			}
			if l.New > seedNew {
				seedNew = l.New
			}
		}
		if seedOld > 1 || seedNew > 1 {
			b.SeedMidFile(oldFirst, newFirst, seedOld, seedNew)
		}
		lastOld, lastNew := 0, 0
		for i := startIdx; i < limit; i++ {
			if syntaxIndexOverBudget(b, i-startIdx, maxSyntaxBytes) {
				return nil
			}
			l, ok := src.file.LineAt(i)
			if !ok {
				continue
			}
			if l.Kind == diff.HunkHeader {
				if lastOld > 0 || lastNew > 0 {
					b.Reset()
					lastOld, lastNew = 0, 0
					hOld, _ := hunkStartLine(l.Text, true)
					hNew, _ := hunkStartLine(l.Text, false)
					if unmerged && hOld == 0 {
						hOld = hNew
					}
					if hOld > 1 || hNew > 1 {
						b.SeedMidFile(oldFirst, newFirst, hOld, hNew)
					}
				}
				continue
			}
			if l.Kind != diff.Addition && l.Kind != diff.Deletion && l.Kind != diff.Context {
				continue
			}
			if len(l.Text) < signCols {
				continue
			}
			if unmerged {
				if l.New >= chunkEnd {
					break
				}
				text := l.Text[signCols:]
				switch l.Kind {
				case diff.Addition, diff.Context:
					if l.New < chunkStart {
						b.SkipNew(text)
					} else {
						b.New(text, l.New)
					}
					if l.New > lastNew {
						lastNew = l.New
					}
				case diff.Deletion:
					if lastOld > 0 && l.New > lastOld+1 {
						b.ResetOld()
					}
					if l.New < chunkStart {
						b.SkipOld(text)
					} else {
						b.Old(text, l.New)
					}
					if l.New > lastOld {
						lastOld = l.New
					}
				}
				continue
			}
			if wantOld {
				if l.Old >= chunkEnd {
					break
				}
			} else {
				if l.New >= chunkEnd {
					break
				}
			}
			text := l.Text[signCols:]
			switch l.Kind {
			case diff.Addition:
				if lastNew > 0 && l.New > lastNew+1 {
					b.ResetNew()
				}
				if wantOld || l.New < chunkStart || l.New >= chunkEnd {
					b.SkipNew(text)
				} else {
					b.New(text, l.New)
				}
				if l.New > lastNew {
					lastNew = l.New
				}
			case diff.Deletion:
				if lastOld > 0 && l.Old > lastOld+1 {
					b.ResetOld()
				}
				if !wantOld || l.Old < chunkStart || l.Old >= chunkEnd {
					b.SkipOld(text)
				} else {
					b.Old(text, l.Old)
				}
				if l.Old > lastOld {
					lastOld = l.Old
				}
			case diff.Context:
				oldGap := lastOld > 0 && l.Old > lastOld+1
				newGap := lastNew > 0 && l.New > lastNew+1
				if oldGap && newGap {
					b.Reset()
				} else if oldGap {
					b.ResetOld()
				} else if newGap {
					b.ResetNew()
				}
				inWindow := (!wantOld && l.New >= chunkStart && l.New < chunkEnd) ||
					(wantOld && l.Old >= chunkStart && l.Old < chunkEnd)
				if !inWindow {
					b.SkipContext(text)
				} else {
					b.Context(text, l.Old, l.New)
				}
				if l.Old > lastOld {
					lastOld = l.Old
				}
				if l.New > lastNew {
					lastNew = l.New
				}
			}
		}
	}
	oldCursor, newCursor := b.Cursors()
	if oldCursor.Degraded() || newCursor.Degraded() {
		return nil
	}
	idx := b.Build()
	if idx.Bytes() > maxSyntaxBytes {
		return nil
	}
	return idx
}

func skipPagedLine(b *crayondiff.Builder, f *diff.File, ln int) {
	oldLine, hasOld := f.SourceLine(true, ln)
	newLine, hasNew := f.SourceLine(false, ln)
	if hasOld && hasNew && oldLine == newLine {
		b.SkipContext(oldLine)
		return
	}
	if hasOld {
		b.SkipOld(oldLine)
	}
	if hasNew {
		b.SkipNew(newLine)
	}
}

func pagedFirstLines(f *diff.File) (oldFirst, newFirst string) {
	oldFirst, newFirst = f.OldFirstLine, f.NewFirstLine
	if oldFirst == "" {
		if line, ok := f.SourceLine(true, 1); ok {
			oldFirst = line
		}
	}
	if newFirst == "" {
		if line, ok := f.SourceLine(false, 1); ok {
			newFirst = line
		}
	}
	return oldFirst, newFirst
}

// windowProbeCap bounds how far windowLineNumAt scans forward per binary-search
// step so huge opposite-side runs stay O(log N) instead of degrading to O(N log N).
const windowProbeCap = 64

// windowSearchBounds narrows the binary-search range [from, limit) for a huge
// non-paged diff to the hunk containing warmStart via f.Hunks in O(log H).
func windowSearchBounds(f *diff.File, from, limit, warmStart int, wantOld bool) (int, int) {
	if len(f.Hunks) == 0 {
		return from, limit
	}
	hLo := sort.Search(len(f.Hunks), func(i int) bool { return f.Hunks[i].LineIndex >= from })
	hHi := sort.Search(len(f.Hunks), func(i int) bool { return f.Hunks[i].LineIndex >= limit })
	hunks := f.Hunks[hLo:hHi]
	if len(hunks) == 0 {
		return from, limit
	}
	if _, ok := hunkStartLine(hunks[0].Header, wantOld); !ok {
		return from, limit
	}
	next := sort.Search(len(hunks), func(i int) bool {
		st, ok := hunkStartLine(hunks[i].Header, wantOld)
		return ok && st > warmStart
	})
	hi := max(0, next-1)
	lo := from
	if idx := hunks[hi].LineIndex; idx >= from && idx < limit {
		lo = idx
	}
	end := limit
	if hi+1 < len(hunks) {
		if nextIdx := hunks[hi+1].LineIndex; nextIdx > lo && nextIdx < limit {
			if l, ok := f.LineAt(nextIdx); ok && l.Kind == diff.HunkHeader && l.Text == hunks[hi+1].Header {
				end = nextIdx
			}
		}
	}
	return lo, end
}

// windowLineNumAt returns the source line number on the requested side at row
// idx (or within the next windowProbeCap lines carrying that side) for
// binary-searching huge non-paged diffs safely without O(N log N) worst-case scans.
func windowLineNumAt(f *diff.File, idx, limit int, wantOld bool) int {
	end := min(idx+windowProbeCap, limit)
	for i := idx; i < end; i++ {
		l, ok := f.LineAt(i)
		if !ok {
			break
		}
		if wantOld {
			if l.Old > 0 {
				return l.Old
			}
		} else {
			if l.New > 0 {
				return l.New
			}
		}
	}
	return math.MaxInt
}

// hunkStartLine extracts the 1-based starting line number for the old or new
// side from a unified ("@@ -a,b +c,d @@") or combined ("@@@ -a -b +c @@@")
// hunk header.
func hunkStartLine(header string, wantOld bool) (int, bool) {
	if strings.HasPrefix(header, "@@@") {
		if wantOld {
			return 0, false
		}
		at := 0
		for at < len(header) && header[at] == '@' {
			at++
		}
		rest := header[at:]
		if end := strings.Index(rest, " "+header[:at]); end >= 0 {
			rest = rest[:end]
		}
		i := strings.LastIndex(rest, " +")
		if i < 0 {
			return 0, false
		}
		return parseLeadingInt(rest[i+2:])
	}
	if !strings.HasPrefix(header, "@@ ") {
		return 0, false
	}
	rest := header[3:]
	if end := strings.Index(rest, " @@"); end >= 0 {
		rest = rest[:end]
	}
	if wantOld {
		if len(rest) == 0 || rest[0] != '-' {
			return 0, false
		}
		return parseLeadingInt(rest[1:])
	}
	i := strings.Index(rest, " +")
	if i < 0 {
		return 0, false
	}
	return parseLeadingInt(rest[i+2:])
}

func parseLeadingInt(s string) (int, bool) {
	n := 0
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		n = n*10 + int(s[i]-'0')
		i++
	}
	if i == 0 {
		return 0, false
	}
	return n, true
}

// pruneSyntax drops the token indexes and checkpoints of files that are no
// longer on screen. They are keyed by the file they were built from, and every
// reload builds a new one, so an index kept past its document is weight nothing
// will ask for again.
func (m *Model) pruneSyntax() {
	if m.synMeta != nil {
		m.synMeta.mu.Lock()
		defer m.synMeta.mu.Unlock()
	}
	for src := range m.syn {
		if src.file != m.file {
			delete(m.syn, src)
			if m.synMeta != nil {
				delete(m.synMeta.used, src)
			}
		}
	}
	if m.synMeta != nil {
		for src := range m.synMeta.pending {
			if src.file != m.file && src.file != nil && m.doc == nil {
				delete(m.synMeta.pending, src)
			}
		}
		for f := range m.synMeta.checkpoints {
			if f != m.file {
				delete(m.synMeta.checkpoints, f)
			}
		}
	}
}

// synGet looks up key in m.syn and bumps its LRU timestamp on hit.
func (m Model) synGet(key rowSource) (*crayondiff.Index, bool) {
	if m.syn == nil {
		return nil, false
	}
	if m.synMeta != nil {
		m.synMeta.mu.Lock()
		defer m.synMeta.mu.Unlock()
	}
	idx, ok := m.syn[key]
	if ok && m.synMeta != nil {
		m.synMeta.clock++
		m.synMeta.used[key] = m.synMeta.clock
	}
	return idx, ok
}

// synPut stores key -> idx in m.syn, evicting least-recently-used entries until
// both entry count and total byte budgets have room.
func (m Model) synPut(key rowSource, idx *crayondiff.Index) {
	if m.syn == nil {
		return
	}
	if m.synMeta != nil {
		m.synMeta.mu.Lock()
		defer m.synMeta.mu.Unlock()
	}
	if _, ok := m.syn[key]; ok {
		delete(m.syn, key)
		if m.synMeta != nil {
			delete(m.synMeta.used, key)
		}
	}
	need := idx.Bytes()
	total := 0
	for _, existing := range m.syn {
		total += existing.Bytes()
	}
	if m.synMeta == nil {
		if len(m.syn) >= maxSyntaxFiles || total+need > maxSyntaxTotal {
			clear(m.syn)
		}
		m.syn[key] = idx
		return
	}
	for len(m.syn) > 0 && (len(m.syn) >= maxSyntaxFiles || total+need > maxSyntaxTotal) {
		var victim rowSource
		var oldest uint64 = math.MaxUint64
		first := true
		for k := range m.syn {
			ts := m.synMeta.used[k]
			if first || ts < oldest {
				victim = k
				oldest = ts
				first = false
			}
		}
		if first {
			break
		}
		total -= m.syn[victim].Bytes()
		delete(m.syn, victim)
		delete(m.synMeta.used, victim)
	}
	m.syn[key] = idx
	m.synMeta.clock++
	m.synMeta.used[key] = m.synMeta.clock
}

// indexFor returns the token index of a row's source, building it on first use.
// Segments larger than hugeFileLines are routed through windowIndexFor instead
// of tokenising millions of rows at once, while small files inside a large
// aggregate commit are still indexed whole.
func (m Model) indexFor(src rowSource) *crayondiff.Index {
	if !m.syntaxOn || src.file == nil || src.to-src.from > hugeFileLines {
		return nil
	}
	if idx, ok := m.synGet(src); ok {
		return idx
	}
	// Large resident sources are built in the background by PrefetchSyntaxCmd,
	// so the first paint stays responsive; small files keep the eager path.
	if src.to-src.from >= asyncSyntaxLines {
		return nil
	}
	// A source with no language, or one whose tokens outgrew the budget, is
	// remembered as nil: a miss here costs a whole-file tokenisation, and one
	// per painted row would freeze the view.
	idx := buildIndex(src)
	m.synPut(src, idx)
	return idx
}

// synCount is how many files hold an index, nil entries included: they cost a
// map slot each and are the ones most likely to be asked for again.
func (m Model) synCount() int {
	if m.synMeta != nil {
		m.synMeta.mu.Lock()
		defer m.synMeta.mu.Unlock()
	}
	return len(m.syn)
}

// maxSyntaxFiles is how many files keep their tokens at once, and
// maxSyntaxBytes how much one index may take before it is dropped. Both are
// deliberately small: a diff cache that can hold 64 MB should not be shadowed
// by its highlighter.
const (
	maxSyntaxFiles = 16
	maxSyntaxBytes = 8 << 20
	maxSyntaxTotal = 32 << 20
)

const (
	maxSyntaxGap          = 4096
	syntaxBudgetCheckRows = 64
)

func syntaxIndexOverBudget(b *crayondiff.Builder, row, maxBytes int) bool {
	return row%syntaxBudgetCheckRows == 0 && b.Bytes() > maxBytes
}

// detectSourceLang picks the syntax table for src from its path first, falling
// back to a shebang check on source line 1 for extensionless scripts.
func detectSourceLang(src rowSource) *crayon.Language {
	if lang := crayon.Detect(src.path, ""); lang != nil {
		return lang
	}
	return crayon.Detect(src.path, firstSourceLine(src))
}

// firstSourceLine returns the text of line 1 of src (without diff sign prefix)
// so shebang scripts like #!/usr/bin/env python3 detect cleanly.
func firstSourceLine(src rowSource) string {
	if src.file == nil {
		return ""
	}
	if len(src.file.Segments) == 0 {
		if src.file.NewFirstLine != "" {
			return src.file.NewFirstLine
		}
		if src.file.OldFirstLine != "" {
			return src.file.OldFirstLine
		}
	}
	if src.file.Paged() {
		if line, ok := src.file.SourceLine(false, 1); ok && line != "" {
			return line
		}
		if line, ok := src.file.SourceLine(true, 1); ok {
			return line
		}
		return ""
	}
	limit := min(src.to, src.file.NLines())
	signCols := src.signColumns()
	unmerged := src.combined()
	oldFirst := ""
	seenHunk := false
	wantOld := !unmerged
	wantNew := true
	for i := src.from; i < limit; i++ {
		l, ok := src.file.LineAt(i)
		if !ok {
			continue
		}
		if l.Kind == diff.HunkHeader {
			if strings.HasPrefix(l.Text, "── ") {
				continue
			}
			if seenHunk {
				break
			}
			seenHunk = true
			if !unmerged {
				if st, ok := hunkStartLine(l.Text, true); ok {
					wantOld = st == 1
				}
			}
			if st, ok := hunkStartLine(l.Text, false); ok {
				wantNew = st == 1
			}
			if !wantOld && !wantNew {
				break
			}
			continue
		}
		if l.Kind == diff.NoNewline || l.Kind == diff.Note {
			continue
		}
		if len(l.Text) < signCols {
			continue
		}
		if l.New == 1 {
			if txt := l.Text[signCols:]; txt != "" {
				return txt
			}
			wantNew = false
		}
		if !unmerged && l.Old == 1 && oldFirst == "" {
			oldFirst = l.Text[signCols:]
			wantOld = false
		}
		if l.Old > 1 {
			wantOld = false
		}
		if l.New > 1 {
			wantNew = false
		}
		if !wantOld && !wantNew {
			break
		}
	}
	return oldFirst
}

// firstHunkStartLines returns the 1-based starting line numbers of the first
// hunk on the old and new sides of src, used to seed mid-file scanner state on
// resident diffs that do not start at line 1.
func firstHunkStartLines(src rowSource) (firstOld, firstNew int) {
	limit := min(src.to, src.file.NLines())
	for i := src.from; i < limit; i++ {
		l, ok := src.file.LineAt(i)
		if !ok {
			continue
		}
		if l.Kind == diff.HunkHeader {
			if strings.HasPrefix(l.Text, "── ") {
				continue
			}
			oldSt, okOld := hunkStartLine(l.Text, true)
			newSt, okNew := hunkStartLine(l.Text, false)
			if okOld || okNew {
				return oldSt, newSt
			}
			continue
		}
		if l.Kind == diff.NoNewline || l.Kind == diff.Note {
			continue
		}
		if firstOld == 0 && l.Old > 0 {
			firstOld = l.Old
		}
		if firstNew == 0 && l.New > 0 {
			firstNew = l.New
		}
		if (firstOld > 0 && firstNew > 0) || i-src.from > 64 {
			break
		}
	}
	return firstOld, firstNew
}

// buildIndex tokenises every row of a diff once, keeping the state of each side
// so a comment or a string opened inside a hunk still colours what follows.
// Across hunk gaps, paged diffs fast-forward through the underlying source to
// preserve exact mid-file state, while resident diffs reset so an unclosed
// construct in an earlier hunk cannot bleed into a later one.
func buildIndex(src rowSource) *crayondiff.Index {
	return buildIndexBudget(src, maxSyntaxBytes)
}

func buildIndexBudget(src rowSource, maxBytes int) *crayondiff.Index {
	lang := detectSourceLang(src)
	if lang == nil {
		return nil
	}
	limit := min(src.to, src.file.NLines())
	nLines := limit - src.from
	b := crayondiff.NewBuilderCap(lang, max(0, nLines))
	b.SetMaxLineBytes(syntaxMaxLine)
	paged := src.file.Paged()
	signCols := src.signColumns()
	unmerged := src.combined()
	var oldFirst, newFirst string
	if len(src.file.Segments) == 0 {
		oldFirst, newFirst = src.file.OldFirstLine, src.file.NewFirstLine
		if paged {
			oldFirst, newFirst = pagedFirstLines(src.file)
		}
	}
	if !paged {
		firstOld, firstNew := firstHunkStartLines(src)
		if unmerged && firstOld == 0 {
			firstOld = firstNew
		}
		if firstOld > 1 || firstNew > 1 {
			b.SeedMidFile(oldFirst, newFirst, firstOld, firstNew)
		}
	}
	lastOld, lastNew := 0, 0
	for i := src.from; i < limit; i++ {
		if syntaxIndexOverBudget(b, i-src.from, maxBytes) {
			return nil
		}
		l, ok := src.file.LineAt(i)
		if !ok {
			continue
		}
		if l.Kind == diff.HunkHeader {
			if !paged && (lastOld > 0 || lastNew > 0) {
				b.Reset()
				lastOld, lastNew = 0, 0
				hOld, _ := hunkStartLine(l.Text, true)
				hNew, _ := hunkStartLine(l.Text, false)
				if unmerged && hOld == 0 {
					hOld = hNew
				}
				if hOld > 1 || hNew > 1 {
					b.SeedMidFile(oldFirst, newFirst, hOld, hNew)
				}
			}
			continue
		}
		if l.Kind != diff.Addition && l.Kind != diff.Deletion && l.Kind != diff.Context {
			continue
		}
		if len(l.Text) < signCols {
			continue
		}
		text := l.Text[signCols:]
		if l.Old == 1 && oldFirst == "" {
			oldFirst = text
		}
		if l.New == 1 && newFirst == "" {
			newFirst = text
		}
		if unmerged {
			switch l.Kind {
			case diff.Addition, diff.Context:
				b.New(text, l.New)
				if l.New > lastNew {
					lastNew = l.New
				}
			case diff.Deletion:
				if lastOld > 0 && l.New > lastOld+1 {
					b.ResetOld()
				}
				b.Old(text, l.New)
				if l.New > lastOld {
					lastOld = l.New
				}
			}
			continue
		}
		switch l.Kind {
		case diff.Addition:
			if l.New > lastNew+1 {
				if paged && l.New-lastNew-1 <= maxSyntaxGap {
					for ln := lastNew + 1; ln < l.New; ln++ {
						if line, ok := src.file.SourceLine(false, ln); ok {
							b.SkipNew(line)
						}
					}
				} else {
					if lastNew > 0 {
						b.ResetNew()
					}
					if paged && l.New > 1 {
						b.SeedMidFile("", newFirst, 0, l.New)
					}
				}
			}
			b.New(text, l.New)
			if l.New > lastNew {
				lastNew = l.New
			}
		case diff.Deletion:
			if l.Old > lastOld+1 {
				if paged && l.Old-lastOld-1 <= maxSyntaxGap {
					for ln := lastOld + 1; ln < l.Old; ln++ {
						if line, ok := src.file.SourceLine(true, ln); ok {
							b.SkipOld(line)
						}
					}
				} else {
					if lastOld > 0 {
						b.ResetOld()
					}
					if paged && l.Old > 1 {
						b.SeedMidFile(oldFirst, "", l.Old, 0)
					}
				}
			}
			b.Old(text, l.Old)
			if l.Old > lastOld {
				lastOld = l.Old
			}
		case diff.Context:
			oldGap := l.Old - lastOld - 1
			newGap := l.New - lastNew - 1
			if oldGap > 0 || newGap > 0 {
				if paged && oldGap <= maxSyntaxGap && newGap <= maxSyntaxGap {
					if oldGap == newGap && oldGap > 0 {
						for ln := lastOld + 1; ln < l.Old; ln++ {
							if line, ok := src.file.SourceLine(true, ln); ok {
								b.SkipContext(line)
							}
						}
					} else {
						for ln := lastOld + 1; ln < l.Old; ln++ {
							if line, ok := src.file.SourceLine(true, ln); ok {
								b.SkipOld(line)
							}
						}
						for ln := lastNew + 1; ln < l.New; ln++ {
							if line, ok := src.file.SourceLine(false, ln); ok {
								b.SkipNew(line)
							}
						}
					}
				} else {
					if oldGap > 0 && lastOld > 0 {
						b.ResetOld()
					}
					if newGap > 0 && lastNew > 0 {
						b.ResetNew()
					}
					if paged {
						seedOld, seedNew := 0, 0
						if oldGap > 0 && l.Old > 1 {
							seedOld = l.Old
						}
						if newGap > 0 && l.New > 1 {
							seedNew = l.New
						}
						if seedOld > 1 || seedNew > 1 {
							b.SeedMidFile(oldFirst, newFirst, seedOld, seedNew)
						}
					}
				}
			}
			b.Context(text, l.Old, l.New)
			if l.Old > lastOld {
				lastOld = l.Old
			}
			if l.New > lastNew {
				lastNew = l.New
			}
		}
	}
	oldCursor, newCursor := b.Cursors()
	if oldCursor.Degraded() || newCursor.Degraded() {
		return nil
	}
	idx := b.Build()
	if idx.Bytes() > maxBytes {
		return nil
	}
	return idx
}

// renderSplitRow renders a pair of lines as two columns.
func (m Model) renderSplitRow(row int) string {
	return m.splitRow(row, m.rowBudget())
}

// splitRow renders one split-mode row into width cells, whatever kind it is: a
// pre-rendered header already fills the width, a full-width row (a hunk header)
// is one line, and everything else is a pair of columns.
func (m Model) splitRow(row, width int) string {
	if width <= 0 {
		return ""
	}
	r := m.rowAt(row)
	switch {
	case r.pre:
		return ansi.Truncate(r.text, width, "")
	case r.fullWidth:
		return m.renderLine(row, r.line, r.flat)
	}
	leftW, rightW := splitColumnWidths(width)
	return m.renderSide(row, r.left, r.leftFlat, r.hasLeft, leftW, true) + " " +
		m.renderSide(row, r.right, r.rightFlat, r.hasRight, rightW, false)
}

func splitColumnWidths(width int) (left, right int) {
	available := max(0, width-1)
	left = available / 2
	return left, available - left
}

// renderSide renders one column of a split row: line number, text, then a
// background wash out to the column edge.
func (m Model) renderSide(row int, l diff.Line, flatIdx int, present bool, colW int, oldSide bool) string {
	if colW <= 0 {
		return ""
	}
	if !present {
		return m.fillSide(colW)
	}

	side := 0
	if !oldSide {
		side = 1
	}
	base, text := m.styledTextSide(row, l, flatIdx, side)

	var gut int
	var num string
	if m.showLineNumbers {
		gut = m.gut.numW + 1
		n := l.New
		if oldSide {
			n = l.Old
		}
		num = fmt.Sprintf("%-*s ", m.gut.numW, lineNum(n))
		if hasBackground(base) {
			num = base.Render(num)
		} else {
			num = base.Foreground(m.styles.DescNormalFg()).Render(num)
		}
	}

	contentW := max(1, colW-gut)
	// Scroll the text inside the column instead of truncating it: long lines
	// stay readable by moving the horizontal offset, and both columns move
	// together so the split stays aligned.
	x := m.vp.XOffset()
	text = ansi.Cut(text, x, x+contentW)
	line := num + text
	if pad := colW - ansi.StringWidth(line); pad > 0 {
		if hasBackground(base) {
			if !m.muted() && (l.Kind == diff.Addition || l.Kind == diff.Deletion) {
				line += m.styles.PadSyntax(syntaxKind(l.Kind), pad)
			} else {
				line += base.Render(strings.Repeat(" ", pad))
			}
		} else {
			line += strings.Repeat(" ", pad)
		}
	}
	return line
}

// fillSide renders the blank half of a split row. A diagonal hatch keeps the
// row reading as one continuous band instead of leaving a hole in the layout,
// while the line-number gutter stays empty like a real missing line.
func (m Model) fillSide(colW int) string {
	if colW <= 0 {
		return ""
	}
	gut := 0
	if m.showLineNumbers {
		gut = m.gut.numW + 1
	}
	contentW := max(0, colW-gut)
	return strings.Repeat(" ", gut) + m.styles.DiffFill().Render(strings.Repeat("╱", contentW))
}

// hasBackground reports whether a style paints a background. lipgloss v2
// signals "none" with NoColor rather than a nil interface, so a nil check
// never fires.
func hasBackground(st lipgloss.Style) bool {
	_, none := st.GetBackground().(lipgloss.NoColor)
	return !none
}

// padLine extends a rendered line to the full content width with its line
// background, so diff washes and hunk header bands span the whole row like
// Zed and drift do. Padding is skipped when soft wrap is on, because
// trailing spaces would wrap onto empty continuation lines.
func (m Model) padLine(out string, base lipgloss.Style, foldW int) string {
	if m.wrapMode() || m.vpWidth() == 0 {
		return out
	}
	if !hasBackground(base) {
		return out
	}
	target := m.rowBudget() - foldW
	if m.showLineNumbers && !m.split {
		target -= m.gut.cells()
	}
	pad := target - lipgloss.Width(out)
	if pad <= 0 {
		return out
	}
	return out + base.Render(strings.Repeat(" ", pad))
}

func posInSpan(s [2]int, pos int) bool {
	return pos >= s[0] && pos < s[1]
}

func (m Model) muted() bool { return m.borderless && !m.gut.focused }

func (m Model) lineStyles(l diff.Line) lipgloss.Style {
	style := diffLineStyle(m.styles, l)
	if m.muted() {
		style = style.Foreground(m.styles.DescNormalFg())
	}
	return style
}

func diffLineStyle(st styles.Styles, l diff.Line) lipgloss.Style {
	switch l.Kind {
	case diff.Addition:
		return st.DiffAdd()
	case diff.Deletion:
		return st.DiffDel()
	case diff.HunkHeader:
		return st.DiffHunk()
	case diff.NoNewline:
		return st.DiffNoNewline()
	case diff.Note:
		_, _, _, body := st.Note(l.NoteTag)
		return body
	default:
		return st.DiffContext()
	}
}

func containsSpan(spans []diff.Span, pos int) bool {
	for _, s := range spans {
		if pos >= s[0] && pos < s[1] {
			return true
		}
	}
	return false
}

func containsMatch(spans []Match, pos int) bool {
	for _, s := range spans {
		if pos >= s.Start && pos < s.End {
			return true
		}
	}
	return false
}

// boundarySet merges the highlight edges into sorted, unique slice points
// inside [lo, hi]. Edges are clamped: a span that came from somewhere other
// than this line (a stale index, an offset bug) must never produce an
// out-of-range slice, only a slightly wrong highlight.
func boundarySet(lo, hi int, words []diff.Span, matches []Match) []int {
	return boundarySetInto(nil, lo, hi, words, matches)
}

// boundarySetInto is boundarySet appending into a caller-provided scratch slice
// (such as a stack-allocated array) to avoid per-row heap allocations.
func boundarySetInto(set []int, lo, hi int, words []diff.Span, matches []Match) []int {
	set = append(set, lo, hi)
	clamp := func(v int) int { return min(max(v, lo), hi) }
	for _, s := range words {
		set = append(set, clamp(s[0]), clamp(s[1]))
	}
	for _, s := range matches {
		set = append(set, clamp(s.Start), clamp(s.End))
	}
	slices.Sort(set)
	return slices.Compact(set)
}

// hasFileHeader reports whether the file header row is part of the layout.
func (m Model) hasFileHeader() bool { return m.file != nil && m.file.Path() != "" }

// updateGutterWidth sizes the number columns from the document's tallest line
// number, so the gutter never overflows into the content.
func (m *Model) updateGutterWidth() {
	lines := m.nlines()
	if m.doc != nil {
		// A virtual document only materialises part of its rows, so the
		// number columns must follow its full length.
		lines = max(lines, m.doc.lineCount())
	}
	digits := len(itoa(max(1, lines)))
	m.gut.numW = max(4, digits)
}

// numCells is the width of one number column, never below four digits.
func (g *gutterState) numCells() int { return max(4, g.numW) }

// cells is the width of the unified number column and its gap.
func (g *gutterState) cells() int { return g.numCells() + 1 }

const wrapContinuationMarker = "↳"

// prefixCells is the viewport gutter's fixed width. A continuation marker is
// aligned inside the source row itself, so numberless wrapping needs no gutter.
func (g *gutterState) prefixCells() int {
	if g.split || !g.show {
		return 0
	}
	return g.cells()
}

// wrapContentWidth matches the viewport's soft-wrap width after its left gutter.
func (m Model) wrapContentWidth() int {
	return max(1, m.vp.Width()-m.gut.prefixCells())
}

func (g *gutterState) logical(display int) int {
	if display < 0 || display >= len(g.visible) {
		return display
	}
	return g.visible[display]
}

// gutterText renders one unified line-number column with the row's background.
func gutterText(g *gutterState, info viewport.GutterContext) string {
	width := g.prefixCells()
	if width == 0 {
		return ""
	}

	row, soft := info.Index, info.Soft
	l, ok := diff.Line{}, false
	if g.lineFor != nil {
		l, ok = g.lineFor(g.logical(row))
	} else if g.file != nil && row >= 0 {
		idx := g.logical(row) - g.header - g.notes
		if idx >= 0 {
			l, ok = g.file.LineAt(idx)
		}
	}
	if !ok {
		return strings.Repeat(" ", width)
	}

	base := diffLineStyle(g.theme, l)
	if l.Kind == diff.Note {
		// The note wash starts after the number column.
		base = g.theme.DiffContext()
	}
	if !g.focused {
		base = base.Foreground(g.theme.DescNormalFg())
	}
	text := strings.Repeat(" ", width)
	if !soft && g.show {
		switch l.Kind {
		case diff.Note:
			// A note is not a line of the file: a number here reads as a
			// duplicate of the line it sits under.
		case diff.HunkHeader:
			text = "  ·  "
			if pad := g.cells() - ansi.StringWidth(text); pad > 0 {
				text += strings.Repeat(" ", pad)
			}
		default:
			n := l.New
			if n <= 0 {
				n = l.Old
			}
			text = fmt.Sprintf("%-*s ", g.numCells(), lineNum(n))
		}
	}
	if hasBackground(base) {
		return base.Render(text)
	}
	return base.Foreground(g.theme.DescNormalFg()).Render(text)
}

// lineNum formats a line number, leaving absent sides (0) blank.
func lineNum(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func itoa(n int) string { return strconv.Itoa(n) }

// findAllFold returns byte offsets of all case-insensitive occurrences of
// sub in s.
func findAllFold(s, sub string) [][2]int {
	var matches [][2]int
	if sub == "" {
		return nil
	}
	from := 0
	for {
		i := indexOfFold(s, sub, from)
		if i < 0 {
			return matches
		}
		matches = append(matches, [2]int{i, i + len(sub)})
		from = i + len(sub)
	}
}

func indexOfFold(s, sub string, from int) int {
	if sub == "" || len(s) < len(sub) {
		return -1
	}
	for i := from; i <= len(s)-len(sub); i++ {
		if asciiEqualFold(s[i:i+len(sub)], sub) {
			return i
		}
	}
	return -1
}

func asciiEqualFold(a, b string) bool {
	for i := 0; i < len(a); i++ {
		if lowerByte(a[i]) != lowerByte(b[i]) {
			return false
		}
	}
	return true
}

func lowerByte(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

// stripANSI removes escape sequences, used to derive plain text for search
// from pre-styled metadata lines.
func stripANSI(s string) string {
	return ansi.Strip(s)
}

// SetSmooth turns animated scrolling on or off at runtime, cancelling any
// animation in flight when it is turned off.
func (m *Model) SetSmooth(smooth bool) {
	m.smooth = smooth
	if !smooth {
		m.cancelAnim()
	}
}

// Smooth reports whether animated scrolling is on.
func (m Model) Smooth() bool { return m.smooth }

// isScrollInput reports whether the message is a discrete scroll step that
// should glide when smooth scrolling is on: a key or a wheel tick.
func isScrollInput(msg tea.Msg) bool {
	switch msg.(type) {
	case tea.KeyPressMsg, tea.MouseWheelMsg:
		return true
	}
	return false
}

// refreshNoteRows wraps the metadata notes to the viewport width, keeping the
// styled rows and their plain text index-aligned with the document rows. A
// note that fits stays a single row, so short headers cost nothing.
func (m *Model) refreshNoteRows() {
	clearBacking(m.noteRows)
	clearBacking(m.notePlain)
	// With soft wrap on the display pass wraps every row itself. Pre-wrapping here
	// too would wrap the same text twice and mangle the line.
	if m.wrap && !m.split {
		m.noteRows = m.noteRows[:0]
		m.notePlain = m.notePlain[:0]
		for _, n := range m.notes {
			m.noteRows = append(m.noteRows, n)
			m.notePlain = append(m.notePlain, stripANSI(n))
		}
		return
	}
	w := max(1, m.vpWidth())
	m.noteRows = m.noteRows[:0]
	m.notePlain = m.notePlain[:0]
	for _, n := range m.notes {
		if ansi.StringWidth(stripANSI(n)) <= w {
			m.noteRows = append(m.noteRows, n)
			m.notePlain = append(m.notePlain, stripANSI(n))
			continue
		}
		for _, line := range strings.Split(ansi.Wrap(n, w, " "), "\n") {
			m.noteRows = append(m.noteRows, line)
			m.notePlain = append(m.notePlain, stripANSI(line))
		}
	}
}
