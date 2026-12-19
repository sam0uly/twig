package crayon

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzLine feeds one line to every language table three times in a row so
// cross-line scanner state is exercised and verifies the span invariants:
// ordered, non-overlapping, within bounds, valid class, and rune-aligned.
func FuzzLine(f *testing.F) {
	f.Add("(</")
	f.Add("</")
	f.Add("<")
	f.Add("<>")
	f.Add("</div>")
	f.Add(`<div class="x" data-y={1}>`)
	f.Add("const x = a < b ? c : d")
	f.Add("func (t *Type) M() error {")
	f.Add("/* an open comment")
	f.Add("/* a comment */")
	f.Add(`"an unterminated string`)
	f.Add("#![a raw attribute]")
	f.Add(`r#"raw body"#`)
	f.Add("<<EOF")
	f.Add("<<-'EOF'")
	f.Add("=> { [a, b]: c }")
	f.Add("1_000.5e-3")
	f.Add("\t// indented comment")
	f.Add("x$y#z")
	f.Add(strings.Repeat("/*", 8) + "*/")
	f.Add("r" + strings.Repeat("#", 16) + `"body"` + strings.Repeat("#", 16))
	f.Add("const view = <A>{<B>{<C>{<D />}}}")
	f.Add("const s = `${" + strings.Repeat("{", 32))
	f.Add("")

	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 4096 {
			t.Skip()
		}
		valid := utf8.ValidString(src)
		for _, lang := range languages {
			var st scanState
			buf := make([]Span, 0, 64)
			for range 3 {
				buf, st = lang.line(buf[:0], src, st)
				checkSpans(t, src, buf, valid)
			}
		}
	})
}

var fuzzBuilderPaths = []string{
	"f.md",
	"f.html",
	"f.vue",
	"f.svelte",
	"f.astro",
	"f.jinja2",
	"f.hbs",
	"f.erb",
	"f.ejs",
	"f.liquid",
	"f.heex",
	"f.typ",
	"f.diff",
	"f.php",
	"f.sh",
	"f.rb",
	"f.rs",
	"f.cs",
	"f.cpp",
	"f.tsx",
	"f.js",
	"f.lua",
	"f.swift",
	"CMakeLists.txt",
}

// FuzzIndexBuilder feeds source lines through IndexBuilder for every embed-capable
// language and checks checkpoint parity with Cursor/SetCursor alongside token
// packing invariants.
func FuzzIndexBuilder(f *testing.F) {
	for _, seed := range []string{
		"(</",
		`<script src="app.js"></script>`,
		"<script>\nvar x = 1;",
		"<SCRIPT>",
		"<scripting>",
		"```go\nfunc main() {}",
		"```html\n<script>\nalert(1)",
		"<<EOT\nbody line with no terminator",
		"<?php",
		"<?php\necho 1;",
		"/*",
		"/* an open comment",
		strings.Repeat("/*", 8) + "*/",
		"r" + strings.Repeat("#", 16) + `"body"` + strings.Repeat("#", 16),
		"const view = <A>{<B>{<C>{<D />}}}",
		"const s = `${" + strings.Repeat("{", 32),
		"foo \\",
		strings.Repeat("a", 5000),
		"<style>",
		"<!--\nstill open",
		`r#"raw body`,
		`R"x(body`,
		`@"verbatim`,
		"{{",
		"---\nconst x = 1;\n---\n<Card a={x} />",
		"{#- c -#}\n{%- for x in xs -%}\n{{ x -}}\n{% endfor %}",
		"{{!-- }} --}}\n{{~#if x~}}\n{{{y}}}\n{{~/if~}}",
		"<%# c %>\n<%- if ok -%>\n<%= x %>\n<% end %>",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 8192 {
			t.Skip()
		}
		lines := strings.Split(src, "\n")
		if len(lines) > 32 {
			lines = lines[:32]
		}
		for i, line := range lines {
			if len(line) > 4096 {
				lines[i] = line[:4096]
			}
		}
		for _, path := range fuzzBuilderPaths {
			lang := Detect(path, "")
			if lang == nil {
				t.Fatalf("Detect(%q) returned nil", path)
			}
			b := NewIndexBuilder(lang)
			resumed := NewIndexBuilder(lang)
			for i, line := range lines {
				saved := b.Cursor()
				resumed.SetCursor(saved)
				requireCursorMatch(t, "fuzz immediate restore", resumed.Cursor(), saved)

				lineNumber := i + 1
				if (uint32(i)^uint32(len(line)))&3 == 0 {
					b.Skip(line)
					resumed.Skip(line)
					if b.Build().Line(lineNumber) != nil {
						t.Fatalf("%s line %d: Skip stored tokens", lang.name, lineNumber)
					}
				} else {
					b.Add(line, lineNumber)
					resumed.Add(line, lineNumber)
					coldTokens := b.Build().Line(lineNumber)
					resumedTokens := resumed.Build().Line(lineNumber)
					checkTokens(t, lang, "doc", lineNumber, line, coldTokens)
					checkTokens(t, lang, "doc", lineNumber, line, resumedTokens)
					if !slices.Equal(coldTokens, resumedTokens) {
						t.Fatalf("%s line %d: resumed tokens %v, cold tokens %v", lang.name, lineNumber, resumedTokens, coldTokens)
					}
				}
				requireCursorMatch(t, "fuzz replayed cursor", resumed.Cursor(), b.Cursor())
			}
		}
	})
}

func checkTokens(t *testing.T, lang *Language, side string, line int, src string, toks []Token) {
	t.Helper()
	n := int32(len(src))
	var prevStart, prevEnd int32
	for i, w := range toks {
		start, end, class := w.Unpack()
		s2, e2, c2 := w.Unpack()
		if start != s2 || end != e2 || class != c2 {
			t.Fatalf("%s %s line %d: token %d unpacked as (%d,%d,%d) then (%d,%d,%d) in %q",
				lang.name, side, line, i, start, end, class, s2, e2, c2, src)
		}
		if start < 0 || end < start || end > n {
			t.Fatalf("%s %s line %d: token %d span (%d,%d) outside line of %d bytes in %q",
				lang.name, side, line, i, start, end, n, src)
		}
		if class >= ClassCount {
			t.Fatalf("%s %s line %d: token %d span (%d,%d) has class %d >= %d in %q",
				lang.name, side, line, i, start, end, class, ClassCount, src)
		}
		if i > 0 && start < prevStart {
			t.Fatalf("%s %s line %d: token %d span (%d,%d) starts before previous start %d in %q",
				lang.name, side, line, i, start, end, prevStart, src)
		}
		if i > 0 && start < prevEnd {
			t.Fatalf("%s %s line %d: token %d span (%d,%d) overlaps previous span ending at %d in %q",
				lang.name, side, line, i, start, end, prevEnd, src)
		}
		prevStart, prevEnd = start, end
	}
}

func checkSpans(t *testing.T, src string, spans []Span, valid bool) {
	t.Helper()
	n := int32(len(src))
	var end int32
	for _, s := range spans {
		if s.Start < 0 || s.End > n || s.Start >= s.End {
			t.Fatalf("span %v outside line %q", s, src)
		}
		if s.Start < end {
			t.Fatalf("span %v overlaps the previous span in line %q", s, src)
		}
		if s.Class >= ClassCount {
			t.Fatalf("span %v has class %d >= %d in line %q", s, s.Class, ClassCount, src)
		}
		if valid {
			if int(s.Start) < len(src) && !utf8.RuneStart(src[s.Start]) {
				t.Fatalf("span %v starts inside a rune in line %q", s, src)
			}
			if int(s.End) < len(src) && !utf8.RuneStart(src[s.End]) {
				t.Fatalf("span %v ends inside a rune in line %q", s, src)
			}
		}
		end = s.End
	}
}
