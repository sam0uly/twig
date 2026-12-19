package fold

import (
	"reflect"
	"testing"

	"samouly.fun/twig/crayon"
)

func TestAnalyzeBraceFoldsNested(t *testing.T) {
	lang := crayon.Detect("main.go", "")
	src := "func outer() {\n\tif true {\n\t\tx := \"{\"\n\t}\n}\n"
	got := Analyze(lang, src)
	want := []Region{
		{StartLine: 0, EndLine: 4, Kind: RegionBlock},
		{StartLine: 1, EndLine: 3, Kind: RegionBlock},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Analyze = %+v, want %+v", got, want)
	}
}

func TestAnalyzeBlockComments(t *testing.T) {
	lang := crayon.Detect("main.c", "")
	src := "x := 1 /* start\nmiddle\nend */ y := 2\n// one\n// two\n"
	got := Analyze(lang, src)
	want := []Region{{StartLine: 0, EndLine: 2, Kind: RegionComment}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Analyze comments = %+v, want %+v", got, want)
	}
	adjacent := Analyze(lang, "// one\n// two\n")
	if len(adjacent) != 0 {
		t.Fatalf("adjacent line comments folded: %+v", adjacent)
	}
	unclosed := Analyze(lang, "/* start\nbody\n")
	wantUnclosed := []Region{{StartLine: 0, EndLine: 1, Kind: RegionComment}}
	if !reflect.DeepEqual(unclosed, wantUnclosed) {
		t.Fatalf("unclosed comment = %+v, want %+v", unclosed, wantUnclosed)
	}
}

func TestAnalyzeMarkdown(t *testing.T) {
	lang := crayon.Detect("notes.md", "")
	src := "# Title\ntext\n## Sub\n```go\nfunc f() {}\n```\n# Next\nbody\n"
	got := Analyze(lang, src)
	want := []Region{
		{StartLine: 0, EndLine: 5, Kind: RegionSection},
		{StartLine: 2, EndLine: 5, Kind: RegionSection},
		{StartLine: 3, EndLine: 5, Kind: RegionFence},
		{StartLine: 6, EndLine: 7, Kind: RegionSection},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Analyze markdown = %+v, want %+v", got, want)
	}
}

func TestAnalyzeNoPanicNilEmptyAndMalformed(t *testing.T) {
	lang := crayon.Detect("main.go", "")
	if got := Analyze(nil, "func f() {}"); got != nil {
		t.Fatalf("nil lang = %+v", got)
	}
	if got := Analyze(lang, ""); got != nil {
		t.Fatalf("empty src = %+v", got)
	}
	_ = Analyze(lang, "func f() {\n\tif x {\n")
	_ = Analyze(crayon.Detect("notes.md", ""), "```go\nunclosed\n")
}

func TestOutlineGo(t *testing.T) {
	lang := crayon.Detect("main.go", "")
	src := "package main\n\nimport \"fmt\"\n\ntype Greeter struct {\n\tName string\n}\n\nfunc (g *Greeter) Hello() {\n\tif true {\n\t\tfmt.Println(\"hi\")\n\t}\n}\n\nfunc outer() {\n\tfunc inner() {\n\t}\n}\n"
	items := Outline(lang, src)
	type check struct {
		name   string
		kind   ItemKind
		line   int
		depth  int
		parent int
	}
	want := []check{
		{"fmt", ItemImport, 2, 0, -1},
		{"Greeter", ItemType, 4, 0, -1},
		{"Hello", ItemFunction, 8, 0, -1},
		{"outer", ItemFunction, 14, 0, -1},
		{"inner", ItemFunction, 15, 1, 3},
	}
	if len(items) != len(want) {
		t.Fatalf("items = %+v", items)
	}
	for i, w := range want {
		it := items[i]
		if it.Name != w.name || it.Kind != w.kind || it.Line != w.line ||
			it.Depth != w.depth || it.Parent != w.parent {
			t.Fatalf("item %d = %+v, want %+v", i, it, w)
		}
		if it.Col < 0 {
			t.Fatalf("item %d negative col: %+v", i, it)
		}
	}
}

func TestOutlinePythonIndentation(t *testing.T) {
	lang := crayon.Detect("a.py", "")
	src := "import os\n\nclass Foo:\n    def bar(self):\n        pass\n    def baz(self):\n        return 1\n\ndef top():\n    pass\n"
	items := Outline(lang, src)
	want := []Item{
		{Name: "os", Kind: ItemImport, Line: 0, Depth: 0, Parent: -1},
		{Name: "Foo", Kind: ItemClass, Line: 2, Depth: 0, Parent: -1},
		{Name: "bar", Kind: ItemFunction, Line: 3, Depth: 1, Parent: 1},
		{Name: "baz", Kind: ItemFunction, Line: 5, Depth: 1, Parent: 1},
		{Name: "top", Kind: ItemFunction, Line: 8, Depth: 0, Parent: -1},
	}
	if len(items) != len(want) {
		t.Fatalf("items = %+v", items)
	}
	for i := range want {
		it := items[i]
		w := want[i]
		if it.Name != w.Name || it.Kind != w.Kind || it.Line != w.Line ||
			it.Depth != w.Depth || it.Parent != w.Parent {
			t.Fatalf("item %d = %+v, want %+v", i, it, w)
		}
	}
}

func TestOutlineTypeScriptAndMarkdown(t *testing.T) {
	ts := crayon.Detect("a.ts", "")
	tsSrc := "export class Foo extends Bar {\n  async method(x: number) {\n  }\n}\ninterface X {}\nfunction f() {}\nimport {a} from 'b'\n"
	items := Outline(ts, tsSrc)
	want := []struct {
		name   string
		kind   ItemKind
		line   int
		depth  int
		parent int
	}{
		{"Foo", ItemClass, 0, 0, -1},
		{"method", ItemFunction, 1, 1, 0},
		{"X", ItemType, 4, 0, -1},
		{"f", ItemFunction, 5, 0, -1},
		{"b", ItemImport, 6, 0, -1},
	}
	if len(items) != len(want) {
		t.Fatalf("ts items = %+v", items)
	}
	for i, w := range want {
		it := items[i]
		if it.Name != w.name || it.Kind != w.kind || it.Line != w.line ||
			it.Depth != w.depth || it.Parent != w.parent {
			t.Fatalf("ts item %d = %+v, want %+v", i, it, w)
		}
	}

	md := crayon.Detect("notes.md", "")
	mdSrc := "# Title\n\ntext\n## Sub\n```go\nfunc f() {}\n```\n\n# Next\nbody\n"
	heads := Outline(md, mdSrc)
	wantHeads := []Item{
		{Name: "Title", Kind: ItemHeading, Line: 0, Depth: 0, Parent: -1},
		{Name: "Sub", Kind: ItemHeading, Line: 3, Depth: 1, Parent: 0},
		{Name: "Next", Kind: ItemHeading, Line: 8, Depth: 0, Parent: -1},
	}
	if len(heads) != len(wantHeads) {
		t.Fatalf("markdown items = %+v", heads)
	}
	for i, w := range wantHeads {
		it := heads[i]
		if it.Name != w.Name || it.Kind != w.Kind || it.Line != w.Line ||
			it.Depth != w.Depth || it.Parent != w.Parent {
			t.Fatalf("markdown item %d = %+v, want %+v", i, it, w)
		}
	}
}

func TestBreadcrumbsAndSticky(t *testing.T) {
	items := []Item{
		{Name: "fmt", Kind: ItemImport, Line: 2, Depth: 0, Parent: -1},
		{Name: "Greeter", Kind: ItemType, Line: 4, Depth: 0, Parent: -1},
		{Name: "Hello", Kind: ItemFunction, Line: 8, Depth: 0, Parent: -1},
		{Name: "outer", Kind: ItemFunction, Line: 14, Depth: 0, Parent: -1},
		{Name: "inner", Kind: ItemFunction, Line: 15, Depth: 1, Parent: 3},
	}
	crumbs := Breadcrumbs(items, 15)
	if names(crumbs) != "outer>inner" {
		t.Fatalf("breadcrumbs(15) = %v", names(crumbs))
	}
	if got := Breadcrumbs(items, 16); names(got) != "outer>inner" {
		t.Fatalf("breadcrumbs(16) = %v", names(got))
	}
	if got := Breadcrumbs(items, 10); names(got) != "Hello" {
		t.Fatalf("breadcrumbs(10) = %v", names(got))
	}
	if got := Breadcrumbs(items, 1); got != nil {
		t.Fatalf("breadcrumbs(1) = %+v", got)
	}

	if got := Sticky(items, 15); names(got) != "outer" {
		t.Fatalf("sticky(15) = %v", names(got))
	}
	if got := Sticky(items, 16); names(got) != "outer>inner" {
		t.Fatalf("sticky(16) = %v", names(got))
	}
	if got := Sticky(items, 0); got != nil {
		t.Fatalf("sticky(0) = %+v", got)
	}
	if got := Breadcrumbs(nil, 10); got != nil {
		t.Fatalf("nil breadcrumbs = %+v", got)
	}
	if got := Sticky(nil, 10); got != nil {
		t.Fatalf("nil sticky = %+v", got)
	}
	// Broken parent links must not panic or loop forever.
	broken := []Item{{Name: "a", Line: 0, Parent: 99}, {Name: "b", Line: 1, Parent: 1}}
	if got := Breadcrumbs(broken, 1); len(got) == 0 {
		t.Fatalf("broken breadcrumbs = %+v", got)
	}
}

func TestOutlineNoPanicAndStrings(t *testing.T) {
	if got := Outline(nil, "func f() {}"); got != nil {
		t.Fatalf("nil lang outline = %+v", got)
	}
	if got := Outline(crayon.Detect("a.go", ""), ""); got != nil {
		t.Fatalf("empty outline = %+v", got)
	}
	_ = Outline(crayon.Detect("a.go", ""), "\xff\x00func (")
	_ = Outline(crayon.Detect("a.py", ""), "class :\n  def (\n")
	_ = Outline(crayon.Detect("a.md", ""), "######\n#\n## \n")
	if RegionBlock.String() != "block" || RegionComment.String() != "comment" ||
		RegionFence.String() != "fence" || RegionSection.String() != "section" {
		t.Fatal("unexpected RegionKind names")
	}
	if ItemFunction.String() != "function" || ItemClass.String() != "class" ||
		ItemType.String() != "type" || ItemHeading.String() != "heading" ||
		ItemImport.String() != "import" {
		t.Fatal("unexpected ItemKind names")
	}
}

func names(items []Item) string {
	out := ""
	for i, it := range items {
		if i > 0 {
			out += ">"
		}
		out += it.Name
	}
	return out
}
