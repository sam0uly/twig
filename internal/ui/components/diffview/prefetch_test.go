package diffview

import (
	"fmt"
	"strings"
	"testing"

	"samouly.fun/crayon"
	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/ui/styles"
)

func TestLargeResidentFileIndexesEagerly(t *testing.T) {
	var oldB, newB strings.Builder
	for i := range 2200 {
		fmt.Fprintf(&oldB, "var old%d = %d\n", i, i)
		fmt.Fprintf(&newB, "var new%d = %d\n", i, i+1)
	}
	f := diff.Generate("big.go", diff.Modified, oldB.String(), newB.String(), diff.GenerateOptions{Context: 3})
	m := New(false, styles.New())
	m.SetSize(100, 16)
	m.SetFile(f)
	view := m.View()
	src := singleSource(f)
	if _, ok := m.synGet(src); !ok {
		t.Fatal("large resident file was not indexed on first paint")
	}
	if cmd := m.PrefetchSyntaxCmd(); cmd != nil {
		t.Fatal("resident file requested background indexing")
	}
	delKW := m.styles.Syntax(styles.SyntaxDel, crayon.Keyword).Render("var")
	addKW := m.styles.Syntax(styles.SyntaxAdd, crayon.Keyword).Render("var")
	if !strings.Contains(view, delKW) && !strings.Contains(view, addKW) {
		t.Fatalf("resident tokens were not highlighted on first paint:\n%q", view)
	}
}

func TestDocumentIndexesLargeFileOnFirstPaint(t *testing.T) {
	var oldB, newB strings.Builder
	for i := range 2200 {
		fmt.Fprintf(&oldB, "var old%d = %d\n", i, i)
		fmt.Fprintf(&newB, "var new%d = %d\n", i, i+1)
	}
	f := diff.Generate("big.go", diff.Modified, oldB.String(), newB.String(), diff.GenerateOptions{Context: 3})
	m := New(false, styles.New())
	m.SetSize(100, 16)
	m.SetDocument(func(int) *diff.File { return f })
	m.AppendBlocks([]*diff.File{f})
	view := m.View()
	src := singleSource(f)
	if _, ok := m.synGet(src); !ok {
		t.Fatal("large document file was not indexed on first paint")
	}
	if cmd := m.PrefetchSyntaxCmd(); cmd != nil {
		t.Fatal("fully indexed document file requested background work")
	}
	delKW := m.styles.Syntax(styles.SyntaxDel, crayon.Keyword).Render("var")
	addKW := m.styles.Syntax(styles.SyntaxAdd, crayon.Keyword).Render("var")
	if !strings.Contains(view, delKW) && !strings.Contains(view, addKW) {
		t.Fatalf("document tokens were not highlighted on first paint:\n%q", view)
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
