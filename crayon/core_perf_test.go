package crayon

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func spansFromTokens(toks []Token) []Span {
	if len(toks) == 0 {
		return nil
	}
	out := make([]Span, len(toks))
	for i, tok := range toks {
		out[i] = tok.Span()
	}
	return out
}

func TestEqualStateMatchesCursor(t *testing.T) {
	cases := []struct {
		name  string
		lang  *Language
		lines []string
	}{
		{name: "go", lang: goLang, lines: []string{"var x = 1", "/* open", "still", "*/ done"}},
		{name: "js templates", lang: javascriptLang, lines: []string{"const s = `${a}`", "const t = `open", "still", "close`"}},
		{name: "shell heredoc", lang: shellLang, lines: []string{"cat <<EOF", "body $x", "EOF", "echo ok"}},
		{name: "ruby heredoc", lang: rubyLang, lines: []string{"x = <<~SQL", "  select #{y}", "SQL"}},
		{name: "rust raw", lang: rustLang, lines: []string{`let s = r#"open`, "body", `"#;`}},
		{name: "markdown fence", lang: markdownLang, lines: []string{"# head", "```go", "func f() {}", "```"}},
		{name: "html embed", lang: htmlLang, lines: []string{"<script>", "const s = `hi", "there`", "</script>"}},
		{name: "saturated", lang: rustLang, lines: []string{strings.Repeat("/*", 8) + "*/"}},
	}
	check := func(t *testing.T, context string, a, b *Scanner) {
		t.Helper()
		got := a.EqualState(b)
		want := a.Cursor().Equal(b.Cursor())
		if got != want {
			t.Fatalf("%s: EqualState = %v, Cursor.Equal = %v", context, got, want)
		}
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			states := make([]*Scanner, 0, len(tc.lines)+1)
			for split := 0; split <= len(tc.lines); split++ {
				s := NewScanner(tc.lang)
				for _, line := range tc.lines[:split] {
					s.ScanLine(nil, line)
				}
				states = append(states, s)
			}
			for i, a := range states {
				dup := NewScanner(tc.lang)
				for _, line := range tc.lines[:i] {
					dup.ScanLine(nil, line)
				}
				check(t, "duplicate prefix", a, dup)
				for j, b := range states {
					check(t, fmt.Sprintf("pair %d-%d", i, j), a, b)
				}
			}
		})
	}

	var nilA, nilB *Scanner
	if !nilA.EqualState(nilB) {
		t.Fatal("nil scanners should compare equal")
	}
	if NewScanner(goLang).EqualState(nil) || nilA.EqualState(NewScanner(goLang)) {
		t.Fatal("nil scanner compared equal to non-nil")
	}
	if NewScanner(goLang).EqualState(NewScanner(rustLang)) {
		t.Fatal("different languages compared equal")
	}
}

func TestIndexDocumentStreamingMatchesScanner(t *testing.T) {
	cases := []struct {
		name string
		lang *Language
		src  string
	}{
		{name: "go lf", lang: goLang, src: "package p\n\nfunc f() {\n\treturn 1\n}\n"},
		{name: "go crlf", lang: goLang, src: "package p\r\n\r\nfunc f() {\r\n\treturn 1\r\n}\r\n"},
		{name: "trailing blanks", lang: goLang, src: "package p\n\n\n"},
		{name: "single newline", lang: goLang, src: "\n"},
		{name: "single crlf", lang: goLang, src: "\r\n"},
		{name: "no trailing newline", lang: goLang, src: "package p"},
		{name: "multiline comment", lang: goLang, src: "/* a\nb */\nx := 1\n"},
		{name: "shell heredoc", lang: shellLang, src: "cat <<EOF\r\nbody $x\r\nEOF\r\n"},
		{name: "markdown fence", lang: markdownLang, src: "# h\n```go\nfunc f() {}\n```\n"},
		{name: "empty", lang: goLang, src: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			idx := IndexDocument(tc.lang, tc.src)
			if idx == nil {
				t.Fatal("IndexDocument returned nil")
			}
			lines := splitLines(tc.src)
			s := NewScanner(tc.lang)
			var buf []Span
			for i, line := range lines {
				buf = s.ScanLine(buf[:0], line)
				got := spansFromTokens(idx.Line(i + 1))
				if !slices.Equal(got, buf) {
					t.Fatalf("line %d: got %v, want %v", i+1, got, buf)
				}
			}
		})
	}
}

func TestIndexBuilderAddOutOfRangeAdvancesState(t *testing.T) {
	b := NewIndexBuilder(goLang)
	before := b.Bytes()
	b.Add("/* open", 0)
	b.Add("ignored", -10)
	b.Add("ignored", 1<<28+1)
	if after := b.Bytes(); after != before {
		t.Fatalf("out-of-range Add grew index bytes from %d to %d", before, after)
	}
	b.Add("done */ x := 1", 1)
	idx := b.Build()
	if idx.Line(0) != nil || idx.Line(1<<28+1) != nil {
		t.Fatal("out-of-range line was stored")
	}
	want := NewScanner(goLang)
	for _, line := range []string{"/* open", "ignored", "ignored"} {
		want.ScanLine(nil, line)
	}
	wantSpans := want.ScanLine(nil, "done */ x := 1")
	if got := spansFromTokens(idx.Line(1)); !slices.Equal(got, wantSpans) {
		t.Fatalf("line 1 = %v, want %v", got, wantSpans)
	}
}

func TestSkipLineMatchesScanLineFastPaths(t *testing.T) {
	cases := []struct {
		name  string
		lang  *Language
		lines []string
	}{
		{name: "go", lang: goLang, lines: []string{"package p", "func f() {", "/* open", "inside", "*/ }"}},
		{name: "js", lang: javascriptLang, lines: []string{"const s = `${a}`", "const t = `open", "inside", "close`"}},
		{name: "json", lang: jsonLang, lines: []string{`{"a": 1}`, "[1, 2]"}},
		{name: "yaml", lang: yamlLang, lines: []string{"key: |", "  indented", "  more", "next: 2"}},
		{name: "toml", lang: tomlLang, lines: []string{"[section]", `key = "value"`}},
		{name: "shell", lang: shellLang, lines: []string{"cat <<EOF", "body $x", "EOF", "echo ok"}},
		{name: "markdown", lang: markdownLang, lines: []string{"# heading", "plain `code`", "```go", "func f() {}", "```"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			emit := NewScanner(tc.lang)
			skip := NewScanner(tc.lang)
			for i, line := range tc.lines {
				emit.ScanLine(nil, line)
				skip.SkipLine(line)
				if len(skip.buf) != 0 {
					t.Fatalf("line %d: SkipLine left %d buffered spans", i+1, len(skip.buf))
				}
				got, want := skip.Cursor(), emit.Cursor()
				if got.Degraded() != want.Degraded() || (!want.Degraded() && !got.Equal(want)) {
					t.Fatalf("line %d: SkipLine cursor differs from ScanLine", i+1)
				}
				if skip.EqualState(emit) != got.Equal(want) {
					t.Fatalf("line %d: EqualState disagrees with Cursor.Equal", i+1)
				}
			}
		})
	}
}
