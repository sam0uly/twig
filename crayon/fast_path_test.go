package crayon

import (
	"os"
	"strings"
	"testing"
)

// TestFenceTagFastMatchesTable verifies that the compiled fenceTag switch
// produces the exact same language mapping as the sorted table for every tag,
// including case-folded tags and unknown input.
func TestFenceTagFastMatchesTable(t *testing.T) {
	for _, e := range fenceTagTab {
		tag := fenceTagBlob[e.off() : e.off()+uint16(e.n())]
		want := lookupSortedDetect(fenceTagBlob, fenceTagTab[:], tag)
		if got := fenceTag(tag); got != want {
			t.Fatalf("fenceTag(%q) = %v, want %v", tag, name(got), name(want))
		}
		up := strings.ToUpper(tag)
		if got := fenceTag(up); got != want {
			t.Fatalf("fenceTag(%q) = %v, want %v", up, name(got), name(want))
		}
	}
	for _, tag := range []string{"", "not-a-language", "go2", "C++", "TSX", "😀"} {
		want := lookupSortedDetect(fenceTagBlob, fenceTagTab[:], tag)
		if got := fenceTag(tag); got != want {
			t.Fatalf("fenceTag(%q) = %v, want %v", tag, name(got), name(want))
		}
	}
}

// TestMarkdownFenceFastOpenClose verifies the direct Markdown fence fast path
// matches the embed scanner for open/close lines, including tsx mapping.
func TestMarkdownFenceFastOpenClose(t *testing.T) {
	s := NewScanner(markdownLang)
	open := s.ScanLine(nil, "```tsx")
	if got := tokens("```tsx", open); !equalTokens(got, []tok{{Punct, "```"}, {String, "tsx"}}) {
		t.Fatalf("open fence tokens = %v", got)
	}
	if s.in.depth != 1 || s.in.frames[0].lang != typescriptJSX || !s.seenHost {
		t.Fatalf("open fence state = depth %d lang %v seen %v", s.in.depth, name(s.in.frames[0].lang), s.seenHost)
	}
	body := s.ScanLine(nil, "const x = <div/>")
	if !hasTok(tokens("const x = <div/>", body), tok{Keyword, "const"}) {
		t.Fatalf("tsx body tokens = %v", tokens("const x = <div/>", body))
	}
	closer := s.ScanLine(nil, "```  ")
	if got := tokens("```  ", closer); !equalTokens(got, []tok{{Punct, "```"}}) {
		t.Fatalf("close fence tokens = %v", got)
	}
	if s.in.depth != 0 || s.st != 0 {
		t.Fatalf("close fence state = depth %d st %d", s.in.depth, s.st)
	}
}

// TestFastPathMatchesGeneric checks that the dedicated fast scanners produce
// the same spans and state as the generic scanner on representative files and
// edge-case lines.
func TestFastPathMatchesGeneric(t *testing.T) {
	cases := []struct {
		lang *Language
		file string
		src  []string
	}{
		{rLang, "testdata/sample.r", nil},
		{thriftLang, "testdata/sample.thrift", nil},
		{llvmLang, "testdata/sample.ll", nil},
		{haskellLang, "testdata/sample.hs", nil},
		{elmLang, "testdata/sample.elm", nil},
		{purescriptLang, "testdata/sample.purs", nil},
		{verilogLang, "testdata/sample.sv", nil},
		{dLang, "testdata/sample.d", nil},
		{nimLang, "testdata/sample.nim", nil},
		{fsharpLang, "testdata/sample.fs", nil},
		{elixirLang, "testdata/sample.ex", nil},
		{gdscriptLang, "testdata/sample.gd", nil},
		{cssLang, "testdata/sample.css", nil},
		{markdownLang, "testdata/sample.md", nil},
		{cLang, "testdata/sample.c", nil},
		{cppLang, "testdata/sample.cpp", nil},
		{javaLang, "testdata/sample.java", nil},
		{pythonLang, "testdata/sample.py", nil},
		{rustLang, "testdata/sample.rs", nil},
		{dartLang, "testdata/sample.dart", nil},
		{mojoLang, "testdata/sample.mojo", nil},
		{prologLang, "", []string{"% comment", "foo(X, Y) :- bar(X). /* block */", "member(X, [X|_])."}},
		{matlabLang, "", []string{"% comment", "function y = f(x)", "x = 'it''s'; % tail"}},
		{jqLang, "", []string{"def f: select(.ok == true); # note", `"quoted"`}},
		{promqlLang, "", []string{"sum by (job) (rate(http_total[5m]))", "# comment"}},
		{adaLang, "", []string{"PROCEDURE P IS -- comment", "X := 10; -- note", "begin null; end;"}},
	}
	for _, tc := range cases {
		lines := tc.src
		if tc.file != "" {
			data, err := os.ReadFile(tc.file)
			if err != nil {
				t.Fatal(err)
			}
			lines = splitLines(string(data))
		}
		checkFastPathParity(t, tc.lang, tc.file, lines)
	}
}

func checkFastPathParity(t *testing.T, lang *Language, label string, lines []string) {
	t.Helper()
	oldFS := lang.fastScan
	oldP := lang.p.Load()
	defer func() {
		lang.fastScan = oldFS
		lang.p.Store(oldP)
	}()

	lang.fastScan = fsNone
	lang.p.Store(nil)
	cold := NewScanner(lang)
	type snap struct {
		spans  []Span
		st     scanState
		deg    bool
		seen   bool
		depth  uint8
		f0, f1 embedFrame
	}
	generic := make([]snap, len(lines))
	for i, line := range lines {
		sp := cold.ScanLine(nil, line)
		generic[i] = snap{
			append([]Span(nil), sp...), cold.st, cold.degraded, cold.seenHost,
			cold.in.depth, cold.in.frames[0], cold.in.frames[1],
		}
	}

	lang.fastScan = oldFS
	lang.p.Store(nil)
	hot := NewScanner(lang)
	for i, line := range lines {
		got := hot.ScanLine(nil, line)
		want := generic[i]
		if len(got) != len(want.spans) {
			t.Fatalf("%s %s line %d: spans = %v, want %v", lang.name, label, i+1, got, want.spans)
		}
		for k := range got {
			if got[k] != want.spans[k] {
				t.Fatalf("%s %s line %d: span %d = %v, want %v", lang.name, label, i+1, k, got[k], want.spans[k])
			}
		}
		if hot.st != want.st || hot.degraded != want.deg || hot.seenHost != want.seen ||
			hot.in.depth != want.depth || !embedFrameEqual(&hot.in.frames[0], &want.f0) ||
			!embedFrameEqual(&hot.in.frames[1], &want.f1) {
			t.Fatalf("%s %s line %d: state differs (st %d/%d depth %d/%d)", lang.name, label, i+1,
				hot.st, want.st, hot.in.depth, want.depth)
		}
	}
}

// TestFastPathZeroAllocs verifies the new CSS, HTML, Markdown fence, and
// newly fast code paths keep Scanner.ScanLine allocation-free.
func TestFastPathZeroAllocs(t *testing.T) {
	cases := []struct {
		name  string
		lang  *Language
		lines []string
	}{
		{"css", cssLang, []string{"  --fg: #f7f6fb;", "  color: var(--fg);"}},
		{"html", htmlLang, []string{`<div class="wrap" id="main">`, `<p>a "quoted" word</p>`}},
		{"markdown fence", markdownLang, []string{"```go", "func f() {}", "```", "prose *em*"}},
		{"ada", adaLang, []string{"PROCEDURE P IS -- comment"}},
		{"fsharp", fsharpLang, []string{"let x = 1 // c"}},
		{"promql", promqlLang, []string{"sum by (job) (rate(http_total[5m]))"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := NewScanner(tc.lang)
			buf := make([]Span, 0, 64)
			for _, line := range tc.lines {
				buf = s.ScanLine(buf[:0], line)
			}
			if n := testing.AllocsPerRun(50, func() {
				for _, line := range tc.lines {
					buf = s.ScanLine(buf[:0], line)
				}
			}); n != 0 {
				t.Fatalf("%v allocs, want 0", n)
			}
		})
	}
}
