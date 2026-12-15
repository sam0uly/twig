package diffview

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"

	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/ui/styles"
)

// streamWrapFiles builds the files of one streaming chunk: long lines that wrap
// into several display rows at a 120-cell viewport, the shape that multiplies
// the display-row count under soft wrap.
func streamWrapFiles(from, count, lines int) []*diff.File {
	text := ""
	for i := range lines {
		text += fmt.Sprintf("func fn%05d() { %s }\n", i, longPad(240))
	}
	files := make([]*diff.File, count)
	for i := range files {
		files[i] = diff.Generate(fmt.Sprintf("dir/file%05d.go", from+i), diff.Added, "", text, diff.GenerateOptions{Context: 3})
	}
	return files
}

func longPad(n int) string {
	pad := make([]byte, n)
	for i := range pad {
		pad[i] = 'x'
	}
	return string(pad)
}

// TestStreamedWrapSyncsViewportLazily pins the contract that keeps streaming
// cheap under soft wrap: the viewport's line count may trail the document
// while chunks arrive, because handing it the lines costs a walk of every one
// of them, and a per-chunk resync made the all-changes stream quadratic. The
// count must still become exact when the stream ends and when the reader
// scrolls, which is when the lag could be perceived.
func TestStreamedWrapSyncsViewportLazily(t *testing.T) {
	const files, perChunk, lines = 300, 4, 20
	m := New(false, styles.New())
	m.SetWrap(true)
	m.SetSize(120, 40)
	m.SetDocument(func(i int) *diff.File {
		return nil // blocks arrive through AppendBlocks, never the loader
	})

	lagged, resyncs := 0, 0
	var seen int
	for from := range files / perChunk {
		chunk := streamWrapFiles(from*perChunk, perChunk, lines)
		seen += len(chunk)
		m.AppendBlocks(chunk)
		total, want := m.vp.TotalLineCount(), m.scrollRows()
		if total != want {
			lagged++
			if want-total > contentLagTolerance(total) {
				t.Fatalf("chunk %d: viewport count %d trails the document %d by more than the tolerance %d",
					from, total, want, contentLagTolerance(total))
			}
		} else {
			resyncs++
		}
	}
	// Small chunks land faster than the tolerance refills, so most of them
	// must skip the full resync: a stream that resynced per chunk would walk
	// every line of the document once per chunk, which is what stalled the
	// all-changes view under soft wrap.
	if lagged*2 < resyncs {
		t.Fatalf("only %d of %d chunks lagged the resync; streaming is not lazy", lagged, lagged+resyncs)
	}

	// The end of the stream makes the count exact.
	m.SyncContent()
	if got, want := m.vp.TotalLineCount(), m.scrollRows(); got != want {
		t.Fatalf("after SyncContent the viewport count is %d, want the exact %d", got, want)
	}

	// A late chunk rebuilds a lag, and a scroll that reaches the trailing edge
	// clears it again: the scroll range the reader can perceive is never left
	// stale. A move that stays inside the rows the viewport already knows pays
	// no full-document walk, which is what keeps a keystroke cheap on a huge
	// stream.
	m.AppendBlocks(streamWrapFiles(seen, perChunk, lines))
	if m.vp.TotalLineCount() == m.scrollRows() {
		t.Fatal("appending after a sync did not build up a lag")
	}
	m.vp.SetYOffset(m.vp.TotalLineCount() - m.vpHeight() - 1)
	next, _ := m.Update(tea.KeyPressMsg{Code: 'j', Text: "j"})
	m = next
	if got, want := m.vp.TotalLineCount(), m.scrollRows(); got != want {
		t.Fatalf("after a key press at the trailing edge the viewport count is %d, want the exact %d", got, want)
	}

	// The lag never lets the viewport under-report the scroll range it can
	// already show: the model's own scroll math stays exact throughout. A
	// file's rows are its band plus its hunk header and lines.
	if got, want := m.Rows(), (files+perChunk)*(2+lines); got != want {
		t.Fatalf("document has %d rows, want %d", got, want)
	}
}

// TestContentLagToleranceScalesWithDocument pins the shape of the tolerance:
// small documents keep the old fixed step, and the tolerance grows
// proportionally once the document is large, so the total resync work stays a
// constant multiple of the final row count.
func TestContentLagToleranceScalesWithDocument(t *testing.T) {
	if got, want := contentLagTolerance(0), contentSyncStep; got != want {
		t.Fatalf("tolerance at 0 rows = %d, want the fixed step %d", got, want)
	}
	if got, want := contentLagTolerance(contentSyncFactor*contentSyncStep), contentSyncStep; got != want {
		t.Fatalf("tolerance just below the scaling point = %d, want %d", got, want)
	}
	if got, want := contentLagTolerance(16*contentSyncFactor*contentSyncStep), 16*contentSyncStep; got != want {
		t.Fatalf("tolerance of a large document = %d, want a sixteenth of it: %d", got, want)
	}
}
