package crayon_test

import (
	"slices"
	"strings"
	"testing"

	"samouly.fun/twig/crayon"
)

type spanTok struct {
	class crayon.Class
	text  string
}

func renderSpans(line string, spans []crayon.Span) []spanTok {
	out := make([]spanTok, len(spans))
	for i, s := range spans {
		out[i] = spanTok{class: s.Class, text: line[s.Start:s.End]}
	}
	return out
}

func renderIndexTokens(line string, toks []crayon.Token) []spanTok {
	out := make([]spanTok, len(toks))
	for i, tok := range toks {
		start, end, class := tok.Unpack()
		out[i] = spanTok{class: class, text: line[start:end]}
	}
	return out
}

func hasSpanTok(got []spanTok, want spanTok) bool {
	return slices.Contains(got, want)
}

func TestLanguageRegistryAndDetection(t *testing.T) {
	langs := crayon.Languages()
	if len(langs) != 150 {
		t.Fatalf("len(Languages()) = %d, want 150", len(langs))
	}
	prev := ""
	for _, l := range langs {
		if l == nil || l.Name() == "" {
			t.Fatalf("unexpected invalid language entry: %v", l)
		}
		if l.String() != l.Name() {
			t.Fatalf("Language.String() = %q, want %q", l.String(), l.Name())
		}
		if l.Name() < prev {
			t.Fatalf("Languages() not sorted at %q after %q", l.Name(), prev)
		}
		prev = l.Name()
	}

	// Mutating returned slices must not mutate registry state.
	goLang := crayon.Lookup("go")
	if goLang == nil {
		t.Fatal("Lookup(\"go\") returned nil")
	}
	exts := goLang.Extensions()
	if !slices.Contains(exts, ".go") {
		t.Fatalf("go Extensions() = %v, want .go", exts)
	}
	exts[0] = ".broken"
	if slices.Contains(goLang.Extensions(), ".broken") {
		t.Fatal("mutating Extensions() affected subsequent call")
	}

	makeLang := crayon.Lookup("makefile")
	if makeLang == nil {
		t.Fatal("Lookup(\"makefile\") returned nil")
	}
	files := makeLang.Filenames()
	if !slices.Contains(files, "Makefile") {
		t.Fatalf("makefile Filenames() = %v, want Makefile", files)
	}
	files[0] = "Mutated"
	if slices.Contains(makeLang.Filenames(), "Mutated") {
		t.Fatal("mutating Filenames() affected subsequent call")
	}

	// Nil receiver safety.
	var nilLang *crayon.Language
	if nilLang.Name() != "" || nilLang.String() != "" || nilLang.Extensions() != nil || nilLang.Filenames() != nil {
		t.Fatal("nil *Language methods did not return zero values")
	}

	if got := crayon.Detect("script", "#!/usr/bin/env python3"); got != crayon.Lookup("python") {
		t.Fatalf("Detect shebang = %v, want python", got)
	}
	if got := crayon.DetectContent("Widget.h", "/* header */\n@interface Foo : NSObject\n@end\n"); got != crayon.Lookup("objective-c") {
		t.Fatalf("DetectContent Objective-C header = %v, want objective-c", got)
	}
	if got := crayon.Lookup("ts"); got != crayon.Lookup("typescript") {
		t.Fatalf("Lookup alias ts = %v, want typescript", got)
	}
}

func TestTokenize(t *testing.T) {
	if got := crayon.Tokenize(nil, "package main\n"); got != nil {
		t.Fatalf("Tokenize(nil, ...) = %v, want nil", got)
	}
	goLang := crayon.Lookup("go")
	if got := crayon.Tokenize(goLang, ""); got != nil {
		t.Fatalf("Tokenize(go, \"\") = %v, want nil", got)
	}

	// Trailing newline vs trailing blank line, plus CRLF stripping.
	if got := crayon.Tokenize(goLang, "x := 1\r\ny := 2\r\n"); len(got) != 2 {
		t.Fatalf("Tokenize CRLF with single trailing newline = %d lines, want 2", len(got))
	}
	if got := crayon.Tokenize(goLang, "a\nb\n\n"); len(got) != 3 {
		t.Fatalf("Tokenize with trailing blank line = %d lines, want 3", len(got))
	} else if got[2] != nil {
		t.Fatalf("trailing blank line spans = %v, want nil", got[2])
	}

	// Go snippet.
	goSrc := "package main\nfunc add(a int) int { return a + 1 }\n"
	goSpans := crayon.Tokenize(goLang, goSrc)
	if len(goSpans) != 2 {
		t.Fatalf("Go Tokenize lines = %d, want 2", len(goSpans))
	}
	if got := renderSpans("package main", goSpans[0]); !hasSpanTok(got, spanTok{crayon.Keyword, "package"}) {
		t.Fatalf("Go line 1 spans = %v, want keyword package", got)
	}
	if got := renderSpans("func add(a int) int { return a + 1 }", goSpans[1]); !hasSpanTok(got, spanTok{crayon.Number, "1"}) {
		t.Fatalf("Go line 2 spans = %v, want number 1", got)
	}

	// HTML with embedded <script> and <style>.
	htmlLines := []string{
		`<script>`,
		`const x = 42;`,
		`</script>`,
		`<style>`,
		`body { color: #fff; }`,
		`</style>`,
	}
	htmlSpans := crayon.Tokenize(crayon.Lookup("html"), strings.Join(htmlLines, "\n")+"\n")
	if len(htmlSpans) != len(htmlLines) {
		t.Fatalf("HTML Tokenize lines = %d, want %d", len(htmlSpans), len(htmlLines))
	}
	if got := renderSpans(htmlLines[1], htmlSpans[1]); !hasSpanTok(got, spanTok{crayon.Keyword, "const"}) || !hasSpanTok(got, spanTok{crayon.Number, "42"}) {
		t.Fatalf("HTML embedded script spans = %v", got)
	}
	if got := renderSpans(htmlLines[4], htmlSpans[4]); !hasSpanTok(got, spanTok{crayon.Key, "color"}) || !hasSpanTok(got, spanTok{crayon.Punct, "#"}) || !hasSpanTok(got, spanTok{crayon.String, "fff"}) {
		t.Fatalf("HTML embedded style spans = %v", got)
	}

	// Markdown fenced code block.
	mdLines := []string{"```go", "return true", "```"}
	mdSpans := crayon.Tokenize(crayon.Lookup("markdown"), strings.Join(mdLines, "\n"))
	if got := renderSpans(mdLines[1], mdSpans[1]); !hasSpanTok(got, spanTok{crayon.Keyword, "return"}) || !hasSpanTok(got, spanTok{crayon.Boolean, "true"}) {
		t.Fatalf("Markdown fenced Go spans = %v", got)
	}

	// Shell heredoc.
	shLines := []string{"cat <<'EOF'", "if true then", "EOF", "if [ -n \"$HOME\" ]; then exit 0; fi"}
	shSpans := crayon.Tokenize(crayon.Lookup("shell"), strings.Join(shLines, "\n"))
	if got := renderSpans(shLines[1], shSpans[1]); len(got) != 1 || got[0] != (spanTok{crayon.String, "if true then"}) {
		t.Fatalf("Shell quoted heredoc body = %v, want single String span", got)
	}
	if got := renderSpans(shLines[3], shSpans[3]); !hasSpanTok(got, spanTok{crayon.Keyword, "if"}) {
		t.Fatalf("Shell post-heredoc line = %v", got)
	}
}

func TestScannerAPI(t *testing.T) {
	if crayon.NewScanner(nil) != nil {
		t.Fatal("NewScanner(nil) returned non-nil")
	}
	// Nil safety across all methods.
	var nilScan *crayon.Scanner
	if nilScan.Language() != nil {
		t.Fatal("nil Scanner.Language() != nil")
	}
	if got := nilScan.ScanLine([]crayon.Span{{Start: 0, End: 1, Class: crayon.Keyword}}, "x"); len(got) != 1 {
		t.Fatalf("nil Scanner.ScanLine modified slice: %v", got)
	}
	nilScan.SetMaxLineBytes(10)
	nilScan.SkipLine("x")
	nilScan.SetCursor(crayon.Cursor{})
	nilScan.SeedMidFile("<?php", 2)
	nilScan.Reset()
	if cur := nilScan.Cursor(); cur.Language() != nil || cur.Degraded() {
		t.Fatalf("nil Scanner.Cursor() unexpected: %v", cur)
	}

	// Zero-alloc hot path with reused dst[:0] and preservation of non-empty dst.
	goLang := crayon.Lookup("go")
	s := crayon.NewScanner(goLang)
	if s.Language() != goLang {
		t.Fatalf("Scanner.Language() = %v, want go", s.Language())
	}
	line := "func handler(w int) int { return w + 1 }"
	buf := make([]crayon.Span, 0, 32)
	buf = s.ScanLine(buf[:0], line) // warm lazy language prep
	if allocs := testing.AllocsPerRun(50, func() {
		buf = s.ScanLine(buf[:0], line)
	}); allocs != 0 {
		t.Fatalf("Scanner.ScanLine allocs = %.1f, want 0", allocs)
	}

	prefix := crayon.Span{Start: 99, End: 100, Class: crayon.Doc}
	joined := append([]crayon.Span(nil), prefix)
	joined = s.ScanLine(joined, "var x = 1")
	if len(joined) < 2 || joined[0] != prefix {
		t.Fatalf("ScanLine did not preserve dst[:origLen]: %v", joined)
	}

	// MaxLineBytes suppresses emission while still tracking multiline state.
	s.Reset()
	s.SetMaxLineBytes(16)
	longOpen := "x := 1 /* " + strings.Repeat("a", 64)
	if got := s.ScanLine(nil, longOpen); len(got) != 0 {
		t.Fatalf("long line emitted spans despite MaxLineBytes: %v", got)
	}
	if got := renderSpans("*/ y := 2", s.ScanLine(nil, "*/ y := 2")); !hasSpanTok(got, spanTok{crayon.Comment, "*/"}) || !hasSpanTok(got, spanTok{crayon.Number, "2"}) {
		t.Fatalf("post-MaxLineBytes multiline comment state lost: %v", got)
	}
	s.SetMaxLineBytes(0)

	// Cursor parity across mid-comment, mid-embed, and mid-heredoc boundaries.
	checkCursorParity := func(name string, lang *crayon.Language, lines []string, split int) {
		t.Helper()
		full := crayon.NewScanner(lang)
		want := make([][]crayon.Span, len(lines))
		for i, ln := range lines {
			want[i] = slices.Clone(full.ScanLine(nil, ln))
		}

		firstHalf := crayon.NewScanner(lang)
		for i := range split {
			firstHalf.SkipLine(lines[i])
		}
		cur := firstHalf.Cursor()
		if cur.Language() != lang || cur.Degraded() {
			t.Fatalf("%s: unexpected cursor metadata: lang=%v degraded=%v", name, cur.Language(), cur.Degraded())
		}

		resumed := crayon.NewScanner(lang)
		resumed.SetCursor(cur)
		if !resumed.Cursor().Equal(cur) {
			t.Fatalf("%s: SetCursor did not restore equal cursor", name)
		}
		for i := split; i < len(lines); i++ {
			got := resumed.ScanLine(nil, lines[i])
			if !slices.Equal(got, want[i]) {
				t.Fatalf("%s line %d mismatch:\n got  %v\n want %v", name, i+1, got, want[i])
			}
		}
	}

	checkCursorParity("comment", goLang, []string{"/* open", "inside", "close */ z := 3"}, 1)
	checkCursorParity("embed", crayon.Lookup("html"), []string{"<script>", "const msg = `hi", "there`", "</script>", "<p>ok</p>"}, 2)
	checkCursorParity("heredoc", crayon.Lookup("shell"), []string{"cat <<EOF", "body line", "EOF", "echo done"}, 1)

	// SeedMidFile for mid-file PHP tags inside HTML-embedded PHP pages.
	phpPage := crayon.Detect("index.php", "")
	if phpPage == nil {
		t.Fatal("Detect(\"index.php\", \"\") returned nil")
	}
	phpScan := crayon.NewScanner(phpPage)
	phpScan.SeedMidFile("<?php", 10)
	if got := renderSpans("echo $x;", phpScan.ScanLine(nil, "echo $x;")); !hasSpanTok(got, spanTok{crayon.Keyword, "echo"}) {
		t.Fatalf("SeedMidFile PHP failed to enter PHP mode: %v", got)
	}
}

func TestIndexAndIndexBuilderAPI(t *testing.T) {
	if crayon.NewIndexBuilder(nil) != nil || crayon.IndexDocument(nil, "x") != nil {
		t.Fatal("nil language produced non-nil IndexBuilder/Index")
	}
	var nilBuilder *crayon.IndexBuilder
	nilBuilder.Add("x", 1)
	nilBuilder.Skip("x")
	nilBuilder.SetMaxLineBytes(10)
	nilBuilder.SeedMidFile("x", 2)
	nilBuilder.SetCursor(crayon.Cursor{})
	nilBuilder.Reset()
	if nilBuilder.Bytes() != 0 || nilBuilder.Build() != nil || nilBuilder.Cursor().Language() != nil {
		t.Fatal("nil IndexBuilder returned non-zero values")
	}
	var nilIdx *crayon.Index
	if nilIdx.Line(1) != nil || nilIdx.Language() != nil || nilIdx.Bytes() != 0 {
		t.Fatal("nil Index returned non-zero values")
	}

	goLang := crayon.Lookup("go")
	emptyIdx := crayon.IndexDocument(goLang, "")
	if emptyIdx == nil || emptyIdx.Language() != goLang || emptyIdx.Line(1) != nil {
		t.Fatalf("empty IndexDocument returned unexpected index: %v", emptyIdx)
	}

	srcLines := []string{
		"package demo",
		"/* comment start",
		"comment end */",
		"func f() int { return 7 }",
	}
	docIdx := crayon.IndexDocument(goLang, strings.Join(srcLines, "\n")+"\n")
	if docIdx.Language() != goLang || docIdx.Bytes() <= 0 {
		t.Fatalf("IndexDocument metadata invalid: lang=%v bytes=%d", docIdx.Language(), docIdx.Bytes())
	}
	toks4 := docIdx.Line(4)
	if len(toks4) == 0 {
		t.Fatal("expected tokens on line 4")
	}
	firstTok := toks4[0]
	s, e, cls := firstTok.Unpack()
	if firstTok.Start() != s || firstTok.End() != e || firstTok.Class() != cls || firstTok.Span() != (crayon.Span{Start: s, End: e, Class: cls}) {
		t.Fatalf("Token helper methods disagree with Unpack(): tok=%#x (%d,%d,%v)", uint32(firstTok), s, e, cls)
	}

	// Parity with Scanner + IndexBuilder Skip/Add/Cursor/SetCursor/Bytes.
	scanner := crayon.NewScanner(goLang)
	ib := crayon.NewIndexBuilderCap(goLang, len(srcLines))
	for i, ln := range srcLines {
		if i == 0 {
			ib.Skip(ln)
			scanner.SkipLine(ln)
			continue
		}
		if i == 2 {
			cur := ib.Cursor()
			resumed := crayon.NewIndexBuilder(goLang)
			resumed.SetCursor(cur)
			if !resumed.Cursor().Equal(cur) {
				t.Fatal("IndexBuilder Cursor round-trip failed")
			}
			for j := i; j < len(srcLines); j++ {
				resumed.Add(srcLines[j], j+1)
			}
			rIdx := resumed.Build()
			if got := renderIndexTokens(srcLines[3], rIdx.Line(4)); !slices.Equal(got, renderIndexTokens(srcLines[3], docIdx.Line(4))) {
				t.Fatalf("resumed IndexBuilder line 4 = %v, want %v", got, renderIndexTokens(srcLines[3], docIdx.Line(4)))
			}
		}
		ib.Add(ln, i+1)
		wantSpans := scanner.ScanLine(nil, ln)
		gotSpans := make([]crayon.Span, 0, len(ib.Build().Line(i+1)))
		for _, tok := range ib.Build().Line(i + 1) {
			gotSpans = append(gotSpans, tok.Span())
		}
		if !slices.Equal(gotSpans, wantSpans) {
			t.Fatalf("line %d Index vs Scanner mismatch:\n got  %v\n want %v", i+1, gotSpans, wantSpans)
		}
	}
	if ib.Bytes() <= 0 {
		t.Fatalf("IndexBuilder.Bytes() = %d, want > 0", ib.Bytes())
	}
	ib.Reset()
}
