package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"samouly.fun/twig/internal/config"
	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/git"
	"samouly.fun/twig/internal/ui/components/filelist"
)

// longDiff builds a diff long enough to scroll: every line differs, so the
// whole file is one hunk rather than a few context lines.
func longDiff(marker string) *diff.File {
	var old, cur strings.Builder
	for i := range 200 {
		fmt.Fprintf(&old, "old %d\n", i)
		fmt.Fprintf(&cur, "%s %d\n", marker, i)
	}
	return diff.Generate("a.go", diff.Modified, old.String(), cur.String(),
		diff.GenerateOptions{Context: 3})
}

// TestRefreshKeepsTheReaderInPlace covers what a live refresh must not do: move
// a reader who is halfway down a long diff when following is off. The diff cache
// hands back the same object when the file did not change, so the pane is left
// alone, and a changed diff is redrawn at the same line.
func TestRefreshKeepsTheReaderInPlace(t *testing.T) {
	m := testModel(120, 30)
	m.cfg.Follow = false
	m.files.SetFiles(nil, []git.FileStatus{{Path: "a.go", Letter: "M"}})
	m.files.SelectSide("a.go", false)

	first := longDiff("new")
	m.view.SetFile(first)
	m.lastLoaded.path, m.lastLoaded.staged = "a.go", false
	m.view.JumpToLine(60)
	if got := m.view.Anchor(); got != 60 {
		t.Fatalf("anchor = %d, want 60", got)
	}

	// A refresh that finds the same diff must not touch the pane at all.
	next, _ := m.Update(fileLoadedMsg{file: first, path: "a.go", seq: m.seq})
	if got := next.(model).view.Anchor(); got != 60 {
		t.Fatalf("unchanged refresh moved the reader to %d", got)
	}

	// A diff that did change is redrawn, still where the reader was.
	second := longDiff("brand new")
	next, _ = m.Update(fileLoadedMsg{file: second, path: "a.go", seq: m.seq})
	nm := next.(model)
	if nm.view.File() != second {
		t.Fatal("the new diff was not displayed")
	}
	if got := nm.view.Anchor(); got != 60 {
		t.Fatalf("refresh moved the reader to %d, want 60", got)
	}
}

// TestStatusLoadStartsWatcher covers the wiring: the first status load brings
// a watcher up, and one reported change queues exactly one status run.
func TestStatusLoadStartsWatcher(t *testing.T) {
	m := testModel(120, 30)

	cmd := m.watchCommands(nil, nil)
	if cmd == nil {
		t.Fatal("the first status load should start a watcher")
	}
	started, ok := cmd().(watchStartedMsg)
	if !ok {
		t.Fatalf("watch command produced %T", cmd())
	}
	if started.err != nil {
		t.Skipf("no watcher on this platform: %v", started.err)
	}
	t.Cleanup(func() { _ = started.w.Close() })

	next, _ := m.Update(started)
	watching := next.(model)
	if watching.watcher == nil {
		t.Fatal("watcher not installed")
	}

	next, cmd = watching.Update(watchChangedMsg{})
	if cmd == nil {
		t.Fatal("a change should schedule a status run")
	}
	changed := next.(model)
	if !changed.statusPending {
		t.Fatal("status run not marked in flight")
	}
	if !changed.watchStarting {
		// watchStarting is only set while a creation command is out; it must
		// not have been left set after the watcher arrived.
		return
	}
	t.Fatal("watchStarting was not cleared when the watcher arrived")
}

// TestAllChangesRefreshRestoresTheAnchor covers the virtual document, where a
// refresh rebuilds every block: the reader still has to land on the line they
// were reading rather than on the file the sidebar selects.
func TestAllChangesRefreshRestoresTheAnchor(t *testing.T) {
	m := testModel(120, 30)
	m.files.SetFiles(nil, []git.FileStatus{{Path: "a.go", Letter: "M"}})
	m.files.SelectSide("a.go", false)

	first := longDiff("new")
	m.view.SetDocument(func(int) *diff.File { return first })
	m.view.AppendBlocks([]*diff.File{first})
	m.view.JumpToLine(60)
	if got := m.view.Anchor(); got != 60 {
		t.Fatalf("anchor before refresh = %d, want 60", got)
	}

	m.allChanges = true
	m.allAnchor = m.view.Anchor()
	next, _ := m.startAllChanges()
	nm := next.(model)

	second := longDiff("brand new")
	next, _ = nm.Update(allChunkMsg{
		entries: nm.files.OrderedEntries(),
		files:   []*diff.File{second},
		gen:     nm.allGen,
		done:    true,
	})
	if got := next.(model).view.Anchor(); got != 60 {
		t.Fatalf("anchor after rebuilding the document = %d, want 60", got)
	}
}

// TestPollInterval covers how often the backstop runs: often when polling is
// the only signal, rarely when events arrive, and never faster than a status
// run is cheap.
func TestPollInterval(t *testing.T) {
	tests := []struct {
		name    string
		watched bool
		cost    time.Duration
		want    time.Duration
	}{
		{"cheap and watched", true, 45 * time.Millisecond, pollFloorWatched},
		{"cheap and alone", false, 45 * time.Millisecond, pollFloorAlone},
		{"slow and watched", true, 2 * time.Second, 40 * time.Second},
		{"slow and alone", false, 2 * time.Second, 40 * time.Second},
		{"capped", true, 10 * time.Second, pollCeiling},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pollInterval(tt.watched, tt.cost); got != tt.want {
				t.Fatalf("pollInterval(%t, %v) = %v, want %v", tt.watched, tt.cost, got, tt.want)
			}
		})
	}
}

func TestAllChangesSidesAreGenerationScoped(t *testing.T) {
	const paths = 4096
	m := testModel(120, 24)
	m.cfg.SideLabels = config.SideLabelsText
	staged := make([]git.FileStatus, paths)
	unstaged := make([]git.FileStatus, paths)
	for i := range paths {
		path := fmt.Sprintf("f%d.go", i)
		staged[i] = git.FileStatus{Path: path, Letter: "M"}
		unstaged[i] = git.FileStatus{Path: path, Letter: "M"}
	}
	m.files.SetFiles(staged, unstaged)
	m.allChanges = true
	next, _ := m.startAllChanges()
	m = next.(model)
	if len(m.allSides) != len(m.allEntries) || len(m.allSides) != 2*paths {
		t.Fatalf("precomputed %d sides for %d entries", len(m.allSides), len(m.allEntries))
	}
	for i, side := range m.allSides {
		entry := m.allEntries[i]
		if side.Staged != entry.Staged || side.Tag != sideTag(config.SideLabelsText, entry.Staged) {
			t.Fatalf("side %d = %+v for %+v", i, side, entry)
		}
	}

	from := allChunkSize + 1
	next, _ = m.update(allChunkMsg{
		entries: m.allEntries,
		files:   []*diff.File{refreshSideDiff(m.allEntries[from])},
		from:    from,
		gen:     m.allGen,
	})
	m = next.(model)
	assertCurrentAllChunkSide(t, m, m.allEntries[from])

	staleFrom := allChunkSize + 2
	stale := allChunkMsg{
		entries: m.allEntries,
		files:   []*diff.File{refreshSideDiff(m.allEntries[staleFrom])},
		sides:   m.allSides[staleFrom : staleFrom+1],
		from:    staleFrom,
		gen:     m.allGen,
	}
	generation := m.allGen
	m.cfg.SideLabels = config.SideLabelsGlyph
	next, _ = m.startAllChanges()
	m = next.(model)
	if m.allGen != generation+1 {
		t.Fatalf("generation = %d, want %d", m.allGen, generation+1)
	}
	next, _ = m.update(stale)
	m = next.(model)
	if m.view.HasBand(0) {
		t.Fatal("a stale generation appended a block")
	}
	adds, dels := m.view.DocCounts()
	if adds != 0 || dels != 0 {
		t.Fatalf("stale generation changed counts to +%d -%d", adds, dels)
	}

	from = allChunkSize + 3
	next, _ = m.update(allChunkMsg{
		entries: m.allEntries,
		files:   []*diff.File{refreshSideDiff(m.allEntries[from])},
		from:    from,
		gen:     m.allGen,
	})
	m = next.(model)
	assertCurrentAllChunkSide(t, m, m.allEntries[from])
}

func refreshSideDiff(entry filelist.Entry) *diff.File {
	return diff.Generate(entry.Status.Path, diff.Modified, "old\n", "new\n", diff.GenerateOptions{})
}

func assertCurrentAllChunkSide(t *testing.T, m model, entry filelist.Entry) {
	t.Helper()
	if !m.view.HasBand(0) {
		t.Fatal("the current generation did not append its block")
	}
	m.view.SetSelectable(true)
	m.view.CursorToBand(0)
	staged, ok := m.view.CursorStaged()
	if !ok || staged != entry.Staged {
		t.Fatalf("block staged = %t, %t for %+v", staged, ok, entry)
	}
	m.view.JumpToLine(0)
	tag := sideTag(m.cfg.SideLabels, entry.Staged)
	if got := ansi.Strip(m.view.View()); !strings.Contains(got, entry.Status.Path) || !strings.Contains(got, tag) {
		t.Fatalf("current block lacks path or tag %q:\n%s", tag, got)
	}
	adds, dels := m.view.DocCounts()
	if adds != 1 || dels != 1 {
		t.Fatalf("current block counts = +%d -%d, want +1 -1", adds, dels)
	}
}

func TestFinalAllChunkSynchronizesNonWrapContent(t *testing.T) {
	testTerminalAllChunkSynchronizesContent(t, false, false)
}

func TestFinalAllChunkSynchronizesWrappedContent(t *testing.T) {
	testTerminalAllChunkSynchronizesContent(t, true, false)
}

func TestFailedAllChunkAfterPartialSynchronizesWrappedContent(t *testing.T) {
	testTerminalAllChunkSynchronizesContent(t, true, true)
}

func testTerminalAllChunkSynchronizesContent(t *testing.T, wrap, terminalError bool) {
	t.Helper()
	m := testModel(120, 24)
	m.cfg.Wrap = wrap
	m.view.SetWrap(wrap)
	m.allChanges = true
	m.files.SetFiles(nil, []git.FileStatus{
		{Path: "a.go", Letter: "M"},
		{Path: "b.go", Letter: "M"},
		{Path: "c.go", Letter: "M"},
	})
	next, _ := m.startAllChanges()
	m = next.(model)

	for i, path := range []string{"a.go", "b.go"} {
		next, _ = m.update(allChunkMsg{
			entries: m.allEntries,
			files:   []*diff.File{refreshChunkDiff(path)},
			sides:   m.allSides[i : i+1],
			from:    i,
			gen:     m.allGen,
		})
		m = next.(model)
	}
	partialRows := m.view.Rows()
	m.view.SetScroll(partialRows)
	if !wrap {
		if offset := m.view.YOffset(); offset >= partialRows-m.height {
			t.Fatalf("partial content synchronized eagerly to offset %d for %d rows", offset, partialRows)
		}
	}

	terminal := allChunkMsg{
		entries: m.allEntries,
		files:   []*diff.File{refreshChunkDiff("c.go")},
		sides:   m.allSides[2:3],
		from:    2,
		gen:     m.allGen,
		done:    true,
	}
	if terminalError {
		terminal.files = nil
		terminal.sides = nil
		terminal.err = errors.New("read stopped")
	}
	next, _ = m.update(terminal)
	m = next.(model)
	if m.allLoading {
		t.Fatal("the terminal chunk left the document loading")
	}
	if terminalError && m.message != "read stopped" {
		t.Fatalf("failure message = %q", m.message)
	}
	rows := m.view.Rows()
	m.view.SetScroll(rows)
	if offset := m.view.YOffset(); offset < rows-m.height {
		t.Fatalf("terminal content reached offset %d for %d rows, want at least %d", offset, rows, rows-m.height)
	}
}

func refreshChunkDiff(path string) *diff.File {
	var before, after strings.Builder
	for i := range 200 {
		fmt.Fprintf(&before, "old %d\n", i)
		fmt.Fprintf(&after, "new %d\n", i)
	}
	return diff.Generate(path, diff.Modified, before.String(), after.String(), diff.GenerateOptions{Context: 3})
}
