package diff_test

import (
	"slices"
	"strings"
	"testing"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/diff"
)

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

// FuzzBuilder feeds source lines to a diff.Builder across embed-capable
// languages, mixing Context lines with Old/New pairs and one-sided edits while
// checking Cursor resume parity and packed Token invariants.
func FuzzBuilder(f *testing.F) {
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
			lang := crayon.Detect(path, "")
			if lang == nil {
				t.Fatalf("Detect(%q) returned nil", path)
			}
			b := diff.NewBuilder(lang)
			if b == nil {
				t.Fatalf("NewBuilder(%q) returned nil", lang.Name())
			}
			if b.Build() == nil {
				t.Fatalf("Builder.Build() for %q returned nil", lang.Name())
			}
			oldLine, newLine := 1, 1
			for i, line := range lines {
				mode := fuzzMode(src, i)
				savedOld, savedNew := b.Cursors()
				resumed := diff.NewBuilder(lang)
				resumed.SetCursors(savedOld, savedNew)
				restoredOld, restoredNew := resumed.Cursors()
				requireCursorMatch(t, "fuzz immediate old restore", restoredOld, savedOld)
				requireCursorMatch(t, "fuzz immediate new restore", restoredNew, savedNew)

				applyFuzzBuilderLine(b, mode, line, oldLine, newLine)
				applyFuzzBuilderLine(resumed, mode, line, oldLine, newLine)
				switch mode {
				case 0, 1:
					checkFuzzBuilderLine(t, lang, b, resumed, "old", oldLine, line)
					checkFuzzBuilderLine(t, lang, b, resumed, "new", newLine, line)
					oldLine++
					newLine++
				case 2:
					checkFuzzBuilderLine(t, lang, b, resumed, "new", newLine, line)
					newLine++
				default:
					checkFuzzBuilderLine(t, lang, b, resumed, "old", oldLine, line)
					oldLine++
				}

				currentOld, currentNew := b.Cursors()
				resumedOld, resumedNew := resumed.Cursors()
				requireCursorMatch(t, "fuzz replayed old cursor", resumedOld, currentOld)
				requireCursorMatch(t, "fuzz replayed new cursor", resumedNew, currentNew)
			}
		}
	})
}

func fuzzMode(src string, i int) int {
	h := uint32(2166136261)
	for k := 0; k < len(src) && k < 64; k++ {
		h = (h ^ uint32(src[k])) * 16777619
	}
	h = (h ^ uint32(i)*2654435761) * 16777619
	return int(h>>24) & 3
}

func applyFuzzBuilderLine(b *diff.Builder, mode int, line string, oldLine, newLine int) {
	switch mode {
	case 0:
		b.Context(line, oldLine, newLine)
	case 1:
		b.Old(line, oldLine)
		b.New(line, newLine)
	case 2:
		b.New(line, newLine)
	default:
		b.Old(line, oldLine)
	}
}

func checkFuzzBuilderLine(t *testing.T, lang *crayon.Language, cold, resumed *diff.Builder, side string, lineNumber int, src string) {
	t.Helper()
	var coldTokens, resumedTokens []crayon.Token
	if side == "old" {
		coldTokens = cold.Build().Old(lineNumber)
		resumedTokens = resumed.Build().Old(lineNumber)
	} else {
		coldTokens = cold.Build().New(lineNumber)
		resumedTokens = resumed.Build().New(lineNumber)
	}
	checkTokens(t, lang, side, lineNumber, src, coldTokens)
	checkTokens(t, lang, side, lineNumber, src, resumedTokens)
	if !slices.Equal(coldTokens, resumedTokens) {
		t.Fatalf("%s %s line %d: resumed tokens %v, cold tokens %v in %q", lang.Name(), side, lineNumber, resumedTokens, coldTokens, src)
	}
}

func checkTokens(t *testing.T, lang *crayon.Language, side string, line int, src string, toks []crayon.Token) {
	t.Helper()
	n := int32(len(src))
	var prevStart, prevEnd int32
	for i, w := range toks {
		start, end, class := w.Unpack()
		s2, e2, c2 := w.Unpack()
		if start != s2 || end != e2 || class != c2 {
			t.Fatalf("%s %s line %d: token %d unpacked as (%d,%d,%d) then (%d,%d,%d) in %q",
				lang.Name(), side, line, i, start, end, class, s2, e2, c2, src)
		}
		if start < 0 || end < start || end > n {
			t.Fatalf("%s %s line %d: token %d span (%d,%d) outside line of %d bytes in %q",
				lang.Name(), side, line, i, start, end, n, src)
		}
		if class >= crayon.ClassCount {
			t.Fatalf("%s %s line %d: token %d span (%d,%d) has class %d >= %d in %q",
				lang.Name(), side, line, i, start, end, class, crayon.ClassCount, src)
		}
		if i > 0 && start < prevStart {
			t.Fatalf("%s %s line %d: token %d span (%d,%d) starts before previous start %d in %q",
				lang.Name(), side, line, i, start, end, prevStart, src)
		}
		if i > 0 && start < prevEnd {
			t.Fatalf("%s %s line %d: token %d span (%d,%d) overlaps previous span ending at %d in %q",
				lang.Name(), side, line, i, start, end, prevEnd, src)
		}
		prevStart, prevEnd = start, end
	}
}
