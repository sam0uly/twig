package diffview

import (
	"context"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/ui/styles"
)

// blockingScanModel returns a flat model whose background scan blocks in its
// line reader until the scan context is cancelled. The document is large so
// the scan would run for a while if it were not cancelled.
func blockingScanModel(t *testing.T) (Model, <-chan struct{}) {
	t.Helper()
	m := New(false, styles.New())
	m.SetSize(80, 8)
	m.SetFile(diff.Generate("a.txt", diff.Modified, "old\n", "new\n", diff.GenerateOptions{}))
	const scanLines = 16384
	plain := make([]string, scanLines)
	for i := range plain {
		plain[i] = "payload"
	}
	m.plain = plain
	m.folded = nil

	entered := make(chan struct{})
	var once sync.Once
	m.searchRead = func(ctx context.Context, i int) string {
		if i == 0 {
			once.Do(func() { close(entered) })
		}
		// An already-cancelled context returns at once, so only the first
		// call waits for the cancellation.
		<-ctx.Done()
		return "payload"
	}
	return m, entered
}

// runScan runs a background scan command on its own goroutine and returns its
// eventual result.
func runScan(t *testing.T, cmd tea.Cmd) <-chan SearchResultsMsg {
	t.Helper()
	if cmd == nil {
		t.Fatal("phase two should be scheduled")
	}
	res := make(chan SearchResultsMsg, 1)
	go func() {
		msg, _ := cmd().(SearchResultsMsg)
		res <- msg
	}()
	return res
}

func waitEntered(t *testing.T, entered <-chan struct{}) {
	t.Helper()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("scan did not reach the line reader")
	}
}

func waitResult(t *testing.T, res <-chan SearchResultsMsg) SearchResultsMsg {
	t.Helper()
	select {
	case msg := <-res:
		return msg
	case <-time.After(2 * time.Second):
		t.Fatal("cancelled scan did not return promptly")
		return SearchResultsMsg{}
	}
}

// TestSearchCancelStopsBackgroundScan pins the cooperative cancellation: a
// blocking background scan must stop as soon as the search is cleared or
// replaced, and its result must carry no installable matches.
func TestSearchCancelStopsBackgroundScan(t *testing.T) {
	cases := []struct {
		name   string
		cancel func(m *Model)
	}{
		{"clear search", func(m *Model) { m.ClearSearch() }},
		{"search again", func(m *Model) { m.Search("other") }},
		{"empty term", func(m *Model) { m.Search("") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, entered := blockingScanModel(t)
			_, cmd := m.Search("payload")
			res := runScan(t, cmd)

			waitEntered(t, entered)
			select {
			case msg := <-res:
				t.Fatalf("scan finished before cancellation with %d matches", len(msg.Matches))
			case <-time.After(50 * time.Millisecond):
			}

			tc.cancel(&m)

			msg := waitResult(t, res)
			if len(msg.Matches) != 0 {
				t.Fatalf("cancelled scan published %d matches, want none", len(msg.Matches))
			}
			if m.ApplySearchResults(msg) {
				t.Fatal("results of a cancelled scan were applied")
			}
			if got := m.MatchCount(); got > 16 {
				t.Fatalf("matches after cancellation = %d, want the visible window only", got)
			}
		})
	}
}

// TestSearchCancelSharedByValueCopy pins the pointer-owned cancel slot: Bubble
// Tea copies Model by value, so a copy must cancel the scan another copy
// started.
func TestSearchCancelSharedByValueCopy(t *testing.T) {
	m, entered := blockingScanModel(t)
	b := m
	if m.search == nil || b.search == nil || m.search != b.search {
		t.Fatal("copied model must share the search scan slot")
	}

	_, cmd := m.Search("payload")
	res := runScan(t, cmd)
	waitEntered(t, entered)

	b.ClearSearch()

	msg := waitResult(t, res)
	if len(msg.Matches) != 0 {
		t.Fatalf("cancelled scan published %d matches, want none", len(msg.Matches))
	}
	// The scan context is gone: the slot reports no in-flight scan.
	if b.search.current() != nil {
		t.Fatal("cleared model still reports an in-flight scan")
	}
	// searchSeq is a value field, so the copy that cancelled is the one that
	// must drop the result.
	if b.ApplySearchResults(msg) {
		t.Fatal("results of a scan cancelled by a copy were applied")
	}
	if b.MatchCount() != 0 {
		t.Fatalf("matches after clearing = %d, want 0", b.MatchCount())
	}
}

// TestSearchUncancelledInstallsEveryMatch pins the success path: a scan that
// runs to completion installs the full match list, not just the visible
// window's.
func TestSearchUncancelledInstallsEveryMatch(t *testing.T) {
	m := New(false, styles.New())
	m.SetSize(80, 8)
	m.SetFile(diff.Generate("a.txt", diff.Modified, "old\n", "new\n", diff.GenerateOptions{}))
	const docLines = 400
	plain := make([]string, docLines)
	want := 0
	for i := range plain {
		if i%4 == 0 {
			plain[i] = "needle line"
			want++
		} else {
			plain[i] = "plain line"
		}
	}
	m.plain = plain
	m.folded = nil

	windowMatches, cmd := m.Search("needle")
	if windowMatches == 0 {
		t.Fatal("phase one should match inside the visible window")
	}
	if windowMatches >= want {
		t.Fatalf("visible window matched %d of %d, want a partial view", windowMatches, want)
	}
	if cmd == nil {
		t.Fatal("phase two should be scheduled")
	}

	msg, ok := cmd().(SearchResultsMsg)
	if !ok {
		t.Fatalf("background search produced %T, want SearchResultsMsg", cmd())
	}
	if len(msg.Matches) != want {
		t.Fatalf("background scan found %d matches, want %d", len(msg.Matches), want)
	}
	if !m.ApplySearchResults(msg) {
		t.Fatal("fresh results should apply")
	}
	if got := m.MatchCount(); got != want {
		t.Fatalf("matches = %d, want %d", got, want)
	}
}
