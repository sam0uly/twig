package ui

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"samouly.fun/twig/internal/config"
	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/git"
	"samouly.fun/twig/internal/notes"
)

// wrapStreamScenario is one run of the real all-changes streaming path with
// soft wrap on: files arrive as allChunkMsg chunks while the full TUI renders
// between them, the way the spinner and the terminal repaint it.
type wrapStreamScenario struct {
	files  int // changed files in the listing
	lines  int // diff lines per file
	cols   int // columns of each line, well past the viewport width
	chunk  int // files per allChunkMsg
	views  int // full TUI renders between two chunks
	follow bool
	notes  bool // a file-level note on every eighth file
	nowrap bool // disable soft wrap, for the without-wrap baseline
}

func (s wrapStreamScenario) name() string {
	return fmt.Sprintf("%dfiles_%dlines_%dcols_%dchunk_%dviews", s.files, s.lines, s.cols, s.chunk, s.views)
}

func wrapStreamText(lines, cols int) string {
	var b strings.Builder
	pad := strings.Repeat("x", cols-24)
	b.Grow(lines * (cols + 1))
	for i := range lines {
		fmt.Fprintf(&b, "func fn%05d() { %s }\n", i, pad)
	}
	return b.String()
}

// runWrapStream drives the model the way the real TUI does: each chunk's diffs
// are built when the chunk is produced and released once it is appended, so
// only the document's own growth is measured. It reports the wall time, the
// cost of each chunk, and the worst cost of one full render.
func runWrapStream(s wrapStreamScenario) (elapsed time.Duration, chunkCosts []time.Duration, maxView time.Duration, loads int, rows int) {
	text := wrapStreamText(s.lines, s.cols)
	gen := func(i int) *diff.File {
		return diff.Generate(fmt.Sprintf("dir/file%05d.go", i), diff.Added, "", text, diff.GenerateOptions{Context: 3})
	}
	status := make([]git.FileStatus, s.files)
	for i := range status {
		status[i] = git.FileStatus{Path: fmt.Sprintf("dir/file%05d.go", i), Letter: "M"}
	}

	cfg := config.Default()
	cfg.Watch = false
	cfg.Follow = s.follow
	m := newModel(Options{
		Config:         cfg,
		Source:         git.Source{Kind: git.SourceWorktree},
		ShowAllChanges: true,
	}, "main", "twig")
	m.width, m.height = 160, 48
	m.setSize()

	next, _ := m.Update(statusLoadedMsg{fingerprint: "initial", unstaged: status})
	m = next.(model)

	if s.notes {
		store := notes.Store{NextID: 1}
		for i := range s.files {
			if i%8 == 0 {
				store.Notes = append(store.Notes, notes.Note{
					ID:   fmt.Sprintf("n%d", i),
					Kind: notes.File,
					Path: fmt.Sprintf("dir/file%05d.go", i),
					Body: "checked with the team: this one is fine",
				})
			}
		}
		m.noteStore = store
	}

	// Wrap on, through the real key, as the user toggles it.
	if !s.nowrap {
		next, _ = m.Update(tea.KeyPressMsg{Code: 'w'})
		m = next.(model)
		if !m.cfg.Wrap {
			panic("wrap did not turn on")
		}
	}

	// The loader regenerates a block's diff on demand, the way a cache miss
	// re-diffs it, so only the TUI's own work is measured.
	m.view.SetDocument(func(i int) *diff.File {
		loads++
		if i < 0 || i >= s.files {
			return nil
		}
		return gen(i)
	})
	// The real loader threads one entries slice through every message.
	entries := m.files.OrderedEntries()

	start := time.Now()
	for from := 0; from < s.files; from += s.chunk {
		end := min(from+s.chunk, s.files)
		files := make([]*diff.File, end-from)
		for i := range files {
			files[i] = gen(from + i)
		}
		t := time.Now()
		next, _ = m.Update(allChunkMsg{
			entries: entries,
			files:   files,
			from:    from,
			gen:     m.allGen,
			done:    end >= s.files,
		})
		m = next.(model)
		chunkCosts = append(chunkCosts, time.Since(t))
		for v := 0; v < s.views; v++ {
			t = time.Now()
			_ = m.render()
			if d := time.Since(t); d > maxView {
				maxView = d
			}
		}
	}
	elapsed = time.Since(start)
	rows = m.view.Rows()
	return
}

// medianChunk is the middle chunk cost of a slice, a stable stand-in for the
// steady-state cost of appending one chunk.
func medianChunk(costs []time.Duration) time.Duration {
	if len(costs) == 0 {
		return 0
	}
	sorted := make([]int64, len(costs))
	for i, c := range costs {
		sorted[i] = int64(c)
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	return time.Duration(sorted[len(sorted)/2])
}

// TestAllWrapStreamStaysIncremental reproduces the reported freeze: wrap on,
// then `a` for all changes. Streaming 2000 files in 84 chunks, with the full
// TUI rendered between chunks, must stay incremental: the cost of appending a
// chunk must not grow with the document, which is what made the real TUI lag
// and stall behind the stream.
func TestAllWrapStreamStaysIncremental(t *testing.T) {
	s := wrapStreamScenario{files: 2000, lines: 100, cols: 260, chunk: 24, views: 2, follow: true, notes: true}
	elapsed, chunks, maxView, loads, rows := runWrapStream(s)
	streaming := chunks[:len(chunks)-1] // the terminal chunk makes the count exact, once
	maxChunk := streaming[0]
	for _, c := range streaming {
		maxChunk = max(maxChunk, c)
	}
	t.Logf("%s notes=%v: total=%v chunks=%d median(first 10)=%v median(last 10)=%v maxChunk=%v maxView=%v loads=%d rows=%d",
		s.name(), s.notes, elapsed, len(chunks),
		medianChunk(streaming[:10]), medianChunk(streaming[len(streaming)-10:]),
		maxChunk, maxView, loads, rows)

	// The quadratic signature: the steady cost of a chunk grows with the
	// document. Appending must stay proportional to the chunk, so the end of
	// the stream may cost only a constant factor over its start.
	first, last := medianChunk(streaming[:10]), medianChunk(streaming[len(streaming)-10:])
	if want := 5*first + 10*time.Millisecond; last > want {
		t.Errorf("median chunk cost grew from %v to %v, want at most %v: appending is no longer incremental", first, last, want)
	}
	// Generous wall-clock bounds: a chunk that restyled the whole document
	// would take seconds here; interactive means well under a second.
	if bound := 750 * time.Millisecond; maxChunk > bound {
		t.Errorf("worst streaming chunk took %v, want at most %v", maxChunk, bound)
	}
	if bound := 300 * time.Millisecond; maxView > bound {
		t.Errorf("worst full render took %v, want at most %v", maxView, bound)
	}
	// Blocks may be re-diffed when wrap measurement needs them back after
	// the window evicted them, but the stream may not re-load blocks it
	// already holds in bulk.
	if bound := 3*len(chunks) + 32; loads > bound {
		t.Errorf("loader ran %d times for %d chunks, want at most %d", loads, len(chunks), bound)
	}
	// The stream must actually have built what was asked for: every file's
	// band, its hunk header and lines, and a note row for each annotated file.
	noteRows := 0
	if s.notes {
		noteRows = (s.files + 7) / 8
	}
	if want := s.files*(2+s.lines) + noteRows; rows != want {
		t.Errorf("document has %d rows, want %d", rows, want)
	}
}

// TestAllWrapStreamBaselineIsFineWithoutWrap guards the reported contrast: the
// same stream without wrap must stay just as incremental.
func TestAllWrapStreamBaselineIsFineWithoutWrap(t *testing.T) {
	s := wrapStreamScenario{files: 2000, lines: 100, cols: 260, chunk: 24, views: 2, follow: true, nowrap: true}
	_, chunks, maxView, _, _ := runWrapStream(s)
	streaming := chunks[:len(chunks)-1]
	maxChunk := streaming[0]
	for _, c := range streaming {
		maxChunk = max(maxChunk, c)
	}
	t.Logf("%s: maxChunk=%v maxView=%v", s.name(), maxChunk, maxView)
	if bound := 750 * time.Millisecond; maxChunk > bound {
		t.Errorf("worst streaming chunk took %v, want at most %v", maxChunk, bound)
	}
}
