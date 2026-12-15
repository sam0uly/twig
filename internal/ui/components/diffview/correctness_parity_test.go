package diffview

import (
	"reflect"
	"testing"

	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/ui/styles"
)

func replacementRunFixture(dels, adds int) *diff.File {
	f := &diff.File{OldPath: "run.go", NewPath: "run.go", Kind: diff.Modified, Additions: adds, Deletions: dels}
	f.Lines = append(f.Lines, diff.Line{Kind: diff.HunkHeader, Text: "@@ replacement run @@"})
	for i := range dels {
		f.Lines = append(f.Lines, diff.Line{Kind: diff.Deletion, Old: i + 1, Text: "-old"})
	}
	for i := range adds {
		text := "+new"
		if i == adds-1 {
			text = "+MAGIC"
		}
		f.Lines = append(f.Lines, diff.Line{Kind: diff.Addition, New: i + 1, Text: text})
	}
	f.Lines = append(f.Lines, diff.Line{Kind: diff.Context, Old: dels + 1, New: adds + 1, Text: " tail"})
	return f
}

func assertRowParity(t *testing.T, got, want Model, everyRow bool) {
	t.Helper()
	if got.nrows() != want.nrows() || got.nlines() != want.nlines() {
		t.Fatalf("layout = %d rows/%d lines, want %d rows/%d lines", got.nrows(), got.nlines(), want.nrows(), want.nlines())
	}
	rows := []int{0, 1, got.nrows() - 1}
	if everyRow {
		rows = make([]int, got.nrows())
		for i := range rows {
			rows[i] = i
		}
	}
	for _, row := range rows {
		if row < 0 || row >= got.nrows() {
			continue
		}
		if a, b := got.rowAt(row), want.rowAt(row); !reflect.DeepEqual(a, b) {
			t.Fatalf("row %d = %#v, want %#v", row, a, b)
		}
	}
}

func assertSplitIndexParity(t *testing.T, got, want Model) {
	t.Helper()
	for line := 0; line < want.nlines(); line++ {
		a, b := got.rowForLine(line), want.rowForLine(line)
		if a != b {
			t.Fatalf("line %d maps to row %d, want %d", line, a, b)
		}
		wantLine := b
		r := want.rowAt(b)
		switch {
		case r.fullWidth:
			wantLine = r.flat
		case r.hasLeft:
			wantLine = r.leftFlat
		case r.hasRight:
			wantLine = r.rightFlat
		}
		if gotLine := got.doc.lineAtRow(got.logicalAt(a)); gotLine != wantLine {
			t.Fatalf("line %d row %d reverse-maps to %d, want document line %d (mode %d, offset %d, pre %d, total %d, logical %d, sources %v)", line, a, gotLine, wantLine, got.doc.mode, got.doc.rowOffset(), len(got.doc.pre), got.doc.count(), got.logicalAt(a), got.doc.blocks[0].rowSources)
		}
	}
}

func TestOversizedReplacementRunsMatchFlatEverywhere(t *testing.T) {
	for _, sizes := range [][2]int{{3000, 1500}, {9, 2}, {2, 9}} {
		f := replacementRunFixture(sizes[0], sizes[1])
		t.Run("SetLines", func(t *testing.T) {
			flat := newFlatView(f, 100, 20)
			flat.SetSplit(true)
			virtual := newVirtualView(f, 100, 20)
			virtual.SetSplit(true)
			assertRowParity(t, virtual, flat, true)
			assertSplitIndexParity(t, virtual, flat)
		})
		t.Run("huge document", func(t *testing.T) {
			aggregate := diff.Aggregate([]*diff.File{f})
			flat := newFlatView(aggregate, 100, 20)
			flat.SetSplit(true)
			virtual := New(false, styles.New())
			virtual.SetSize(100, 20)
			virtual.SetSplit(true)
			virtual.SetDocument(func(int) *diff.File { return f })
			virtual.AppendBlocks([]*diff.File{f})
			assertRowParity(t, virtual, flat, true)
			assertSplitIndexParity(t, virtual, flat)
		})
	}
}

func TestSplitDeepSearchUsesExactLineMapping(t *testing.T) {
	f := replacementRunFixture(3000, 1500)
	m := New(false, styles.New())
	m.SetSize(100, 5)
	m.SetSplit(true)
	m.SetDocument(func(int) *diff.File { return f })
	m.AppendBlocks([]*diff.File{f})
	_, cmd := m.Search("MAGIC")
	if cmd == nil {
		t.Fatal("deep split search returned no command")
	}
	msg := cmd().(SearchResultsMsg)
	if !m.ApplySearchResults(msg) {
		t.Fatal("fresh split search results were rejected")
	}
	mt := m.matches[m.matchIdx]
	row := m.rowAt(m.rowForLine(mt.Line))
	if row.right.Text != "+MAGIC" {
		t.Fatalf("match revealed %#v instead of the addition containing MAGIC", row)
	}
}

func assertLayoutMatchesFresh(t *testing.T, got, fresh Model) {
	t.Helper()
	if got.nrows() != fresh.nrows() || got.nlines() != fresh.nlines() || got.PreRows() != fresh.PreRows() {
		t.Fatalf("layout = rows %d lines %d pre %d, fresh = rows %d lines %d pre %d", got.nrows(), got.nlines(), got.PreRows(), fresh.nrows(), fresh.nlines(), fresh.PreRows())
	}
	if !reflect.DeepEqual(got.rows, fresh.rows) {
		t.Fatal("rebuilt flat rows differ from a fresh layout")
	}
	if !reflect.DeepEqual(got.plain, fresh.plain) {
		t.Fatal("rebuilt searchable rows differ from a fresh layout")
	}
	if got.doc != nil {
		for i := range got.doc.blocks {
			a, b := got.doc.blocks[i].lineStart, fresh.doc.blocks[i].lineStart
			if a != b {
				t.Fatalf("block %d starts at line %d, fresh line %d", i, a, b)
			}
		}
	}
}

func TestMetadataChangesRelayoutFlatAndVirtual(t *testing.T) {
	notes := []string{"first metadata line that must wrap", "second metadata line that must also wrap", "third metadata line"}
	f := replacementRunFixture(3, 2)
	for _, virtual := range []bool{false, true} {
		t.Run(map[bool]string{false: "flat", true: "virtual"}[virtual], func(t *testing.T) {
			m := New(false, styles.New())
			m.SetSize(15, 10)
			m.SetNotes(notes)
			if virtual {
				m.SetLines(f)
			} else {
				m.SetFile(f)
			}
			m.SetSize(100, 10)
			fresh := New(false, styles.New())
			fresh.SetSize(100, 10)
			fresh.SetNotes(notes)
			if virtual {
				fresh.SetLines(f)
			} else {
				fresh.SetFile(f)
			}
			assertLayoutMatchesFresh(t, m, fresh)

			m.SetWrap(true)
			fresh.SetWrap(true)
			assertLayoutMatchesFresh(t, m, fresh)
		})
	}
}

func TestDataBeforeFirstSizeRelayoutsPreRows(t *testing.T) {
	notes := []string{"metadata one that wraps", "metadata two that also wraps", "metadata three"}
	f := replacementRunFixture(3, 2)
	m := New(false, styles.New())
	m.SetWrap(true)
	m.SetNotes(notes)
	m.SetLines(f)
	m.SetSize(100, 20)
	fresh := New(false, styles.New())
	fresh.SetSize(100, 20)
	fresh.SetWrap(true)
	fresh.SetNotes(notes)
	fresh.SetLines(f)
	assertLayoutMatchesFresh(t, m, fresh)
}

func TestSetStylesRefreshesStoredFlatHeader(t *testing.T) {
	f := replacementRunFixture(1, 1)
	m := New(false, styles.New())
	m.SetFile(f)
	header := len(m.noteRows)
	if header >= len(m.rows) || !m.rows[header].pre {
		t.Fatal("fixture has no file header")
	}
	m.rows[header].text = "stale"
	m.SetStyles(styles.New())
	if got, want := m.rows[header].text, m.renderHeader(f); got != want {
		t.Fatalf("stored header = %q, freshly rendered header = %q", got, want)
	}
}

func TestMetadataRelayoutRejectsInflightSearch(t *testing.T) {
	f := replacementRunFixture(1, 1)
	m := New(false, styles.New())
	m.SetSize(15, 8)
	m.SetNotes([]string{"metadata that wraps"})
	m.SetFile(f)
	_, cmd := m.Search("MAGIC")
	seq := m.searchSeq
	m.SetSize(100, 8)
	if cmd != nil {
		if m.ApplySearchResults(cmd().(SearchResultsMsg)) {
			t.Fatal("results from the old document-line coordinates were accepted")
		}
	}
	if m.searchSeq == seq {
		t.Fatal("coordinate-changing metadata left the search sequence unchanged")
	}
	if len(m.matches) != 1 || m.matches[0].Line != 4 {
		t.Fatalf("active search was not rebuilt at the new document line: %+v", m.matches)
	}
}

func TestFollowUsesRetainedPathsAndBulkReplacementBoundsFiles(t *testing.T) {
	files := make([]*diff.File, 3*docWindow)
	for i := range files {
		files[i] = docTestFile(pathForParity(i), 8, "OLD")
	}
	loads := 0
	m := New(false, styles.New())
	m.SetSize(80, 10)
	m.SetSelectable(true)
	m.SetDocument(func(i int) *diff.File {
		loads++
		return files[i]
	})
	m.AppendBlocks(files)
	for _, index := range []int{len(files) - 1, 0} {
		line := changeLines(files[index])[0]
		if !m.FollowEditIn(files[index].Path(), line) {
			t.Fatalf("could not follow into block %d", index)
		}
		if !paints(&m, m.CursorRow(), line) {
			t.Fatalf("follow into block %d landed on the wrong row", index)
		}
	}

	updates := make([]BlockUpdate, len(files))
	for i := range files {
		files[i] = docTestFile(pathForParity(i), 8, "NEW")
		updates[i] = BlockUpdate{Index: i, File: files[i]}
	}
	if !m.ReplaceBlocks(updates) {
		t.Fatal("bulk replacement was rejected")
	}
	resident := 0
	for i := range files {
		if m.doc.fileAt(i) != nil {
			resident++
		}
	}
	if resident > docWindow {
		t.Fatalf("bulk replacement retained %d files, window is %d", resident, docWindow)
	}
	line := changeLines(files[0])[0]
	row, ok := m.rowOfChange(files[0].Path(), line)
	if !ok {
		t.Fatal("replacement could not reload an off-window file")
	}
	if !paints(&m, row, line) {
		t.Fatal("reloaded replacement does not match the requested line")
	}
	if loads == 0 {
		t.Fatal("off-window follow and replacement never exercised the loader")
	}
}

func pathForParity(i int) string {
	return "file" + string(rune('a'+i)) + ".txt"
}

func TestFoldedAppendExtendsVisibilityWithoutWholeRebuild(t *testing.T) {
	file := func(lines int) *diff.File {
		f := &diff.File{OldPath: "stream.go", NewPath: "stream.go", Kind: diff.Modified}
		f.Lines = append(f.Lines, diff.Line{Kind: diff.HunkHeader, Text: "@@ append"})
		for i := range lines {
			f.Lines = append(f.Lines, diff.Line{Kind: diff.Addition, New: i + 1, Text: "+line"})
		}
		return f
	}
	m := New(false, styles.New())
	m.SetWrap(true)
	m.SetSize(60, 10)
	m.SetSelectable(true)
	m.SetFile(file(30))
	if !m.CursorTo(1) {
		t.Fatal("could not select the folded hunk")
	}
	m.ToggleFold()
	if m.nrows() != 2 {
		t.Fatalf("folded document shows %d rows, want header and hunk", m.nrows())
	}
	visible := &m.visibleRows[0]
	prefix := &m.wrapPrefix[0]
	before := m.foldLaid
	m.ExtendFile(file(60))
	if got := &m.visibleRows[0]; got != visible {
		t.Fatal("append rebuilt the whole folded visibility slice")
	}
	if got := &m.wrapPrefix[0]; got != prefix {
		t.Fatal("append rebuilt folded display metadata")
	}
	if m.foldLaid <= before {
		t.Fatal("append did not extend folded logical indexing")
	}
	m.ToggleFold()
	if got, want := m.nrows(), len(file(60).Lines)+1; got != want {
		t.Fatalf("opening the fold shows %d rows, want %d", got, want)
	}
}
