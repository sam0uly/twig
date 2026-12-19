package diffview

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/ui/styles"
)

func TestAsyncPrefetchIndexesLargeResidentFile(t *testing.T) {
	var oldB, newB strings.Builder
	for i := range 2200 {
		fmt.Fprintf(&oldB, "var old%d = %d\n", i, i)
		fmt.Fprintf(&newB, "var new%d = %d\n", i, i+1)
	}
	f := diff.Generate("big.go", diff.Modified, oldB.String(), newB.String(), diff.GenerateOptions{Context: 3})
	if f.NLines() <= asyncSyntaxLines {
		t.Fatalf("fixture has %d lines, want > %d", f.NLines(), asyncSyntaxLines)
	}
	m := New(false, styles.New())
	m.SetSize(100, 16)
	m.SetFile(f)
	_ = m.View()
	src := singleSource(f)
	if _, ok := m.syn[src]; ok {
		t.Fatal("large file blocked the first paint by building its index")
	}
	cmd := m.PrefetchSyntaxCmd()
	if cmd == nil {
		t.Fatal("PrefetchSyntaxCmd returned nil for a large uncached source")
	}
	if again := m.PrefetchSyntaxCmd(); again != nil {
		t.Fatal("PrefetchSyntaxCmd launched duplicate work while pending")
	}
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	_ = m.View()
	msg := <-done
	if _, ok := msg.(SyntaxReadyMsg); !ok {
		t.Fatalf("prefetch returned %T, want SyntaxReadyMsg", msg)
	}
	m, _ = m.Update(msg)
	if _, ok := m.synGet(src); !ok {
		t.Fatal("loaded index was not stored")
	}
	if next := m.PrefetchSyntaxCmd(); next != nil {
		t.Fatal("PrefetchSyntaxCmd kept requesting an already-cached source")
	}
	view := m.View()
	delKW := m.styles.Syntax(styles.SyntaxDel, crayon.Keyword).Render("var")
	addKW := m.styles.Syntax(styles.SyntaxAdd, crayon.Keyword).Render("var")
	if !strings.Contains(view, delKW) && !strings.Contains(view, addKW) {
		t.Fatalf("tokens were not highlighted after background indexing:\n%q", view)
	}
}

func TestAsyncPrefetchSkipsSmallFiles(t *testing.T) {
	m := newSized(false, 80)
	if cmd := m.PrefetchSyntaxCmd(); cmd != nil {
		t.Fatal("small file requested background indexing")
	}
	_ = m.View()
	if _, ok := m.syn[singleSource(m.file)]; !ok {
		t.Fatal("small file did not keep eager first-paint indexing")
	}
}
