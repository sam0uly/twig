package crayon

import (
	"strings"
	"testing"
)

func scanLinesIndex(t *testing.T, lang *Language, lines []string) ([][]tok, *IndexBuilder) {
	t.Helper()
	b := NewIndexBuilderCap(lang, len(lines))
	for i, ln := range lines {
		b.Add(ln, i+1)
	}
	idx := b.Build()
	out := make([][]tok, len(lines))
	for i, ln := range lines {
		out[i] = spansOf(idx.Line(i+1), ln)
	}
	return out, b
}

func assertCleanState(t *testing.T, label string, b *IndexBuilder) {
	t.Helper()
	if b.s.st&stateOpenMask != 0 || b.s.in.active() || b.s.hd.hasActive() {
		t.Fatalf("%s left unclosed state at EOF: state=%#x embed=%v hd=%v", label, uint64(b.s.st), b.s.in.active(), b.s.hd.hasActive())
	}
}

func TestEdgeDetectAndDisambiguation(t *testing.T) {
	for _, tc := range []struct {
		path, first string
		want        *Language
	}{
		{"dockerfile.go", "", goLang},
		{"src/dockerfile.go", "", goLang},
		{"makefile.py", "", pythonLang},
		{".env.json", "", jsonLang},
		{"config/.env.yaml", "", yamlLang},
		{".env.toml", "", tomlLang},
		{"Dockerfile.prod", "", dockerfileLang},
		{"deploy/Containerfile.dev", "", dockerfileLang},
		{"Makefile.ci", "", makefileLang},
		{".env.production", "", shellLang},
		{"script", "#!/usr/bin/env -u FOO python3", pythonLang},
		{"script", "#!/usr/bin/env -C /tmp ruby", rubyLang},
		{"script", "#!/usr/bin/env -P /usr/local/bin node", javascriptLang},
		{"script", "#!/usr/bin/env --unset PYTHONPATH python3", pythonLang},
		{"script", "#!/usr/bin/env --chdir /app perl", perlLang},
		{"script", "#!/usr/bin/env php", phpPageLang},
		{"script", "#!/usr/bin/env -S -u FOO BAR=1 python3", pythonLang},
		{"script", "#!/usr/bin/env -u FOO unknown-bin", nil},
		{"Widget.h", "@interface Foo : NSObject", objcLang},
		{"Widget.h", "#import <Foundation/Foundation.h>", objcLang},
		{"api.h", "namespace foo {", cppLang},
		{"api.h", "template <typename T>", cppLang},
		{"pure.h", "#include <stdio.h>", cLang},
		{"plot.m", "% matlab comment", matlabLang},
		{"plot.m", "function y = f(x)", matlabLang},
		{"App.m", "", objcLang},
		{"site.pp", "# puppet manifest", puppetLang},
		{"demo.pp", "program Demo;", pascalLang},
		{"demo.pp", "", pascalLang},
		{"README_NOEXT", `<?xml version="1.0"?>`, xmlLang},
		{"README_NOEXT", `<?php`, phpPageLang},
		{"README_NOEXT", `<!DOCTYPE html>`, htmlLang},
		{"README_NOEXT", `diff --git a/a b/a`, diffLang},
		{"README_NOEXT", `// vim: set ft=rust:`, rustLang},
		{"README_NOEXT", `# -*- mode: python -*-`, pythonLang},
		{"README_NOEXT", `/* -*- c++ -*- */`, cppLang},
	} {
		if got := Detect(tc.path, tc.first); got != tc.want {
			t.Errorf("Detect(%q, %q) = %s, want %s", tc.path, tc.first, name(got), name(tc.want))
		}
	}

	for _, tc := range []struct {
		path, head string
		want       *Language
	}{
		{"Widget.h", "/* Copyright (c) 2026\n * All rights reserved.\n */\n#pragma once\n@interface Foo : NSObject\n@end\n", objcLang},
		{"Widget.h", "#pragma once\n#import <Foundation/Foundation.h>\n", objcLang},
		{"api.h", "/* Copyright */\n#pragma once\nnamespace foo {\nint x();\n}\n", cppLang},
		{"api.h", "// header\n#pragma once\ntemplate <typename T>\nstruct Box { T v; };\n", cppLang},
		{"api.h", "#pragma once\n#include <stdint.h>\nstd::vector<int> items();\n", cppLang},
		{"math.h", "/* copyright mentioning class and namespace inside comment */\n#include <stdio.h>\nint add(int a, int b);\n", cLang},
		{"unknown", "1\n2\n3\n4\n5\n6\n7\n// vim: set ft=go:\n", goLang},
		{"unknown", "1\n2\n3\n4\n5\n6\n# -*- mode: ruby -*-", rubyLang},
	} {
		if got := DetectContent(tc.path, tc.head); got != tc.want {
			t.Errorf("DetectContent(%q) = %s, want %s", tc.path, name(got), name(tc.want))
		}
	}
}

func TestEdgeCoreLexerAndTables(t *testing.T) {
	t.Run("scanString continuation and trailing escaped quote", func(t *testing.T) {
		l1, l2 := `s = f"hello \`, `{len(name)} {name}"`
		s1, st1 := pythonLang.line(nil, l1, 0)
		if st1&stateInterp == 0 || !hasTok(tokens(l1, s1), tok{String, `f"hello \`}) {
			t.Fatalf("line 1 = (%#x, %v)", uint64(st1), tokens(l1, s1))
		}
		s2, st2 := pythonLang.line(nil, l2, st1)
		toks2 := tokens(l2, s2)
		if st2 != 0 || !hasTok(toks2, tok{Punct, "{"}) || !hasTok(toks2, tok{Function, "len"}) {
			t.Fatalf("line 2 = (%#x, %v)", uint64(st2), toks2)
		}
		for _, tc := range []struct {
			lang *Language
			src  string
		}{
			{pythonLang, `f"abc\"`},
			{pythonLang, `"abc\"`},
			{goLang, `s := "abc\"`},
		} {
			sp, _ := tc.lang.line(nil, tc.src, 0)
			checkSpans(t, tc.src, sp, true)
			if !hasTok(tokens(tc.src, sp), tok{Escape, `\"`}) {
				t.Errorf("%s(%q) = %v", tc.lang.name, tc.src, tokens(tc.src, sp))
			}
		}
	})

	t.Run("single-line special cases", func(t *testing.T) {
		sp1, _ := csharpLang.line(nil, `$"{global::System.Math.PI}"`, 0)
		t1 := tokens(`$"{global::System.Math.PI}"`, sp1)
		if !hasTok(t1, tok{Operator, "::"}) || !hasTok(t1, tok{Constant, "PI"}) {
			t.Fatalf("c# alias = %v", t1)
		}
		for _, tk := range t1 {
			if tk.class == Escape {
				t.Fatalf("c# :: triggered Escape: %v", t1)
			}
		}
		sp2, _ := csharpLang.line(nil, `$"{global::System.Math.PI:F2}"`, 0)
		if !hasTok(tokens(`$"{global::System.Math.PI:F2}"`, sp2), tok{Escape, ":F2"}) {
			t.Fatalf("c# format spec missing Escape")
		}

		src := `{ok ? <a>1</a> : <b>2</b>}`
		sp, st := astroLang.line(nil, src, 0)
		if st != 0 || !hasTok(tokens(src, sp), tok{Punct, "{"}) || !hasTok(tokens(src, sp), tok{Punct, "}"}) {
			t.Fatalf("astro ternary = (%#x, %v)", uint64(st), tokens(src, sp))
		}
		for _, tc := range []struct {
			lang *Language
			cls  Class
		}{{astroLang, Type}, {svelteLang, Tag}} {
			d := `<Card.Title class="hi">Hello</Card.Title>`
			sp, st := tc.lang.line(nil, d, 0)
			if st != 0 || !hasTok(tokens(d, sp), tok{tc.cls, "Card.Title"}) {
				t.Errorf("%s dotted tag = (%#x, %v)", tc.lang.name, uint64(st), tokens(d, sp))
			}
		}

		// Apostrophe guards & D nested comment.
		spV, _ := vhdlLang.line(nil, `x <= std_logic'('0');`, 0)
		if !hasTok(tokens(`x <= std_logic'('0');`, spV), tok{String, "'0'"}) || hasTok(tokens(`x <= std_logic'('0');`, spV), tok{String, "'('"}) {
			t.Fatalf("vhdl qualified = %v", tokens(`x <= std_logic'('0');`, spV))
		}
		spJ, _ := juliaLang.line(nil, `C = A'B'`, 0)
		for _, tk := range tokens(`C = A'B'`, spJ) {
			if tk.class == String {
				t.Fatalf("julia transpose opened String: %v", tokens(`C = A'B'`, spJ))
			}
		}
		spH, _ := haskellLang.line(nil, `y = f'('a')`, 0)
		if !hasTok(tokens(`y = f'('a')`, spH), tok{String, "'a'"}) {
			t.Fatalf("haskell prime = %v", tokens(`y = f'('a')`, spH))
		}
		spD, stD := dLang.line(nil, `a+/+ nested /+ inner +/ +/ + b`, 0)
		if stD != 0 || !equalTokens(tokens(`a+/+ nested /+ inner +/ +/ + b`, spD), []tok{{Operator, "+"}, {Comment, "/+ nested /+ inner +/ +/"}, {Operator, "+"}}) {
			t.Fatalf("D comment = (%#x, %v)", uint64(stD), tokens(`a+/+ nested /+ inner +/ +/ + b`, spD))
		}

		// Luau interpolation, Odin/LLVM @, switch default, URL keys.
		spL1, _ := luauLang.line(nil, "local s = `hi {player:GetName()}`", 0)
		if !hasTok(tokens("local s = `hi {player:GetName()}`", spL1), tok{Function, "GetName"}) {
			t.Fatalf("luau interp = %v", tokens("local s = `hi {player:GetName()}`", spL1))
		}
		spL2, _ := luauLang.line(nil, "local t = `tbl {{a = 1}}`", 0)
		if !hasTok(tokens("local t = `tbl {{a = 1}}`", spL2), tok{Number, "1"}) {
			t.Fatalf("luau table interp = %v", tokens("local t = `tbl {{a = 1}}`", spL2))
		}
		spO, _ := odinLang.line(nil, `@(private="file")`, 0)
		if !hasTok(tokens(`@(private="file")`, spO), tok{Attribute, "@"}) {
			t.Fatalf("odin attr = %v", tokens(`@(private="file")`, spO))
		}
		spLL, _ := llvmLang.line(nil, `@.str.1 = private unnamed_addr constant [3 x i8] c"hi\00"`, 0)
		if !hasTok(tokens(`@.str.1 = private unnamed_addr constant [3 x i8] c"hi\00"`, spLL), tok{Attribute, "@.str.1"}) {
			t.Fatalf("llvm global = %v", tokens(`@.str.1 = private unnamed_addr constant [3 x i8] c"hi\00"`, spLL))
		}
		for _, lang := range []*Language{nushellLang, cueLang, regoLang, jsonnetLang, makefileLang} {
			sp, _ := lang.line(nil, `https://example.com`, 0)
			if hasTok(tokens(`https://example.com`, sp), tok{Key, "https"}) {
				t.Errorf("%s keyed https in URL", lang.name)
			}
		}
		for _, tc := range []struct {
			src  string
			want Class
		}{
			{`const o = { default: { a: 1 } };`, Key},
			{`default: foo();`, Keyword},
			{`switch (x) { default: { break; } }`, Keyword},
		} {
			for _, lang := range []*Language{javascriptLang, typescriptLang} {
				sp, _ := lang.line(nil, tc.src, 0)
				if !hasTok(tokens(tc.src, sp), tok{tc.want, "default"}) {
					t.Errorf("%s(%q) default != %v", lang.name, tc.src, tc.want)
				}
			}
		}
	})

	t.Run("isDotType and colon annotations", func(t *testing.T) {
		for _, tc := range []struct {
			lang *Language
			src  string
			want string
		}{
			{pythonLang, `def f(x: typing.Optional):`, "Optional"},
			{mojoLang, `fn f(x: pkg.Widget):`, "Widget"},
			{gdscriptLang, `func f(x: pkg.Widget):`, "Widget"},
			{gleamLang, `pub fn f(x: pkg.Widget)`, "Widget"},
			{odinLang, `x: pkg.Widget`, "Widget"},
			{wgslLang, `var x: pkg.Uniforms;`, "Uniforms"},
			{luauLang, `local x: pkg.Widget = nil`, "Widget"},
			{glslLang, `param pkg.Material;`, "Material"},
			{hlslLang, `param pkg.Material;`, "Material"},
		} {
			sp, _ := tc.lang.line(nil, tc.src, 0)
			if !hasTok(tokens(tc.src, sp), tok{Type, tc.want}) {
				t.Errorf("%s(%q) missing Type %q", tc.lang.name, tc.src, tc.want)
			}
		}
		spDict, _ := pythonLang.line(nil, `d = {"w": m.Width}`, 0)
		if hasTok(tokens(`d = {"w": m.Width}`, spDict), tok{Type, "Width"}) {
			t.Fatalf("python dict coloured Width as Type")
		}
	})

	t.Run("multiline constructs across languages", func(t *testing.T) {
		// Python multiline f-string interp with comment before }.
		pyGot, pyB := scanLinesIndex(t, pythonLang, []string{`s = f"""{`, `  x#note}`, `}"""`})
		assertCleanState(t, "python interp", pyB)
		if !hasTok(pyGot[1], tok{Comment, "#note}"}) || !equalTokens(pyGot[2], []tok{{Punct, "}"}, {String, `"""`}}) {
			t.Fatalf("python interp = %v / %v", pyGot[1], pyGot[2])
		}

		// CRLF combined diff with deleted dashes inside hunk.
		diffLines := []string{"diff --git a/q.sql b/q.sql\r", "--- a/q.sql\r", "+++ b/q.sql\r", "@@@ -1,2 -1,2 +1,3 @@@ SELECT 1\r", "--- deleted sql comment\r", "--- a/next.sql\r", "+++ b/next.sql\r"}
		diffGot, _ := scanLinesIndex(t, diffLang, diffLines)
		if !equalTokens(diffGot[4], []tok{{Operator, diffLines[4]}}) || !equalTokens(diffGot[5], []tok{{String, "a/next.sql\r"}}) {
			t.Fatalf("crlf diff = %v / %v", diffGot[4], diffGot[5])
		}

		// TSX multiline generic function type.
		tsxGot, tsxB := scanLinesIndex(t, typescriptJSX, []string{`type F = <T>(`, `  x: T`, `) => T;`})
		assertCleanState(t, "tsx generic", tsxB)
		if hasTok(tsxGot[0], tok{Tag, "T"}) || !hasTok(tsxGot[2], tok{Operator, "=>"}) {
			t.Fatalf("tsx generic = %v", tsxGot)
		}

		// Dockerfile backslash-continued instruction.
		dkGot, dkB := scanLinesIndex(t, dockerfileLang, []string{`RUN apt-get update && \`, `  env FOO=1`, `CMD ["app"]`})
		assertCleanState(t, "dockerfile", dkB)
		if hasTok(dkGot[1], tok{Keyword, "env"}) || !hasTok(dkGot[2], tok{Keyword, "CMD"}) {
			t.Fatalf("dockerfile = %v", dkGot)
		}

		// Jsonnet verbatim, CUE raw, Typst backtick fence, AsciiDoc 8-slash comment.
		jsGot, jsB := scanLinesIndex(t, jsonnetLang, []string{`local a = @'hello ''world''';`, `local b = @'line 1`, `line 2';`})
		assertCleanState(t, "jsonnet", jsB)
		if !hasTok(jsGot[0], tok{String, `@'hello ''world'''`}) || !hasTok(jsGot[2], tok{Punct, ";"}) {
			t.Fatalf("jsonnet = %v", jsGot)
		}

		cueGot, cueB := scanLinesIndex(t, cueLang, []string{`a: #"raw "str""#`, `b: #"""`, `multi "quoted"`, `"""#`})
		assertCleanState(t, "cue", cueB)
		if !hasTok(cueGot[0], tok{String, `#"raw "str""#`}) || !equalTokens(cueGot[3], []tok{{String, `"""#`}}) {
			t.Fatalf("cue = %v", cueGot)
		}

		typGot, typB := scanLinesIndex(t, typstLang, []string{`~~~go`, `#let x = 1`, "```go", `func main() {}`, "```"})
		assertCleanState(t, "typst", typB)
		if !hasTok(typGot[1], tok{Keyword, "let"}) || !hasTok(typGot[3], tok{String, "func main() {}"}) || hasTok(typGot[3], tok{Keyword, "func"}) {
			t.Fatalf("typst = %v", typGot)
		}

		adocGot, adocB := scanLinesIndex(t, asciidocLang, []string{`////////`, `////`, `still inside eight`, `////////`, `//// banner`, `== After Banner`, `See https://example.com////x`})
		assertCleanState(t, "asciidoc", adocB)
		if !equalTokens(adocGot[1], []tok{{Comment, "////"}}) || !equalTokens(adocGot[5], []tok{{Punct, "=="}, {Heading, "After Banner"}}) {
			t.Fatalf("asciidoc = %v", adocGot)
		}

		// PHP heredoc closeEnd trailing operators.
		for _, tc := range []struct {
			closeLine string
			want      tok
		}{
			{`EOT === 'hi';`, tok{String, `'hi'`}},
			{`EOT => 1,`, tok{Number, "1"}},
			{`EOT : 'b';`, tok{String, `'b'`}},
			{`EOT && $b;`, tok{Constant, "$b"}},
		} {
			got, b := scanLinesIndex(t, phpLang, []string{`$x = <<<EOT`, `EOT is inside`, tc.closeLine, `$after = 42;`})
			assertCleanState(t, tc.closeLine, b)
			if !hasTok(got[2], tc.want) || !hasTok(got[3], tok{Number, "42"}) {
				t.Errorf("%q = %v / %v", tc.closeLine, got[2], got[3])
			}
		}

		// eexLang keeps script/style embeds; phpPageLang leaves raw HTML plain.
		gotE, bE := scanLinesIndex(t, eexLang, []string{`<script>`, `const n = 42;`, `</script>`, `<style>`, `.btn { color: #ff00aa; }`, `</style>`})
		assertCleanState(t, eexLang.name, bE)
		if !hasTok(gotE[1], tok{Keyword, "const"}) || !hasTok(gotE[4], tok{Punct, "#"}) || !hasTok(gotE[4], tok{String, "ff00aa"}) {
			t.Errorf("eex script/style = %v / %v", gotE[1], gotE[4])
		}
		gotP, bP := scanLinesIndex(t, phpPageLang, []string{`<script>`, `const n = 42;`, `</script>`, `<style>`, `.btn { color: #ff00aa; }`, `</style>`})
		assertCleanState(t, phpPageLang.name, bP)
		if len(gotP[1]) != 0 || len(gotP[4]) != 0 {
			t.Errorf("php page plain script/style = %v / %v", gotP[1], gotP[4])
		}
	})
}

func TestEdgeEmbedsSparseAndCursor(t *testing.T) {
	t.Run("multiline attrs, inlineCloseTrim, findTagEnd, unquoted attrs, seenHost", func(t *testing.T) {
		got1, b1 := scanLinesIndex(t, htmlLang, []string{`<input`, `  placeholder="<script>">`, `<p>ok</p>`})
		assertCleanState(t, "hidden script attr", b1)
		if !hasTok(got1[2], tok{Tag, "p"}) {
			t.Fatalf("hidden attr = %v", got1[2])
		}

		got2, b2 := scanLinesIndex(t, htmlLang, []string{`<div`, `  title="<!--"><script>`, `const x = 1;`, `</script>`})
		assertCleanState(t, "open after comment attr", b2)
		if len(got2[2]) != 0 {
			t.Fatalf("open after attr = %v, want raw script text", got2[2])
		}

		for _, tc := range []struct {
			lang  *Language
			lines []string
			line  int
			want  tok
		}{
			{phpPageLang, []string{`<?php $s = "hi ${`, `  $a["?>"]`, `}"; ?>`, `<p>done</p>`}, 2, tok{Tag, "?>"}},
			{phpPageLang, []string{`<?php #[Route("?>")] function index() {} ?>`}, 0, tok{Function, "index"}},
			{phpPageLang, []string{`<?php echo "hello {$a["?>"]}"; ?>`}, 0, tok{Operator, "$"}},
			{erbLang, []string{`<%`, `=begin`, `not closing %>`, `=end`, `puts 1 %>`}, 4, tok{Keyword, "%>"}},
			{erbLang, []string{`<%= ?# %><%= ?' %><b>ok</b>`}, 0, tok{Keyword, "%>"}},
			{ejsLang, []string{`<%= /%>/ %><span>ok</span>`}, 0, tok{Tag, "span"}},
			{erbLang, []string{`<%= /%>/ %><span>ok</span>`}, 0, tok{Keyword, "%>"}},
			{ejsLang, []string{`<%= i--%>`}, 0, tok{Operator, "--"}},
			{erbLang, []string{`<%= foo_%>`}, 0, tok{Keyword, "%>"}},
			{ejsLang, []string{`<% if (ok) _%>`}, 0, tok{Keyword, "_%>"}},
			{handlebarsLang, []string{`{{{~ x ~}}}`}, 0, tok{Tag, "~}}}"}},
			{erbLang, []string{`<script <%= nonce %> lang="ts">`, `const n: number = 1;`, `</script>`}, 0, tok{Keyword, "<%="}},
			{ejsLang, []string{`<script <%= nonce %> lang="ts">`, `const n: number = 1;`, `</script>`}, 1, tok{Type, "number"}},
			{htmlLang, []string{`<script lang=ts>`, `type ID = string;`, `</script>`}, 0, tok{Tag, "script"}},
			{htmlLang, []string{`<script type=importmap>`, `{"imports": {"a": "/a.js"}}`, `</script>`}, 0, tok{Tag, "script"}},
			{astroLang, []string{`---`, `const title: string = "hi";`, `---`, `<p>first</p>`, `---`, `<p>after hr</p>`}, 5, tok{Tag, "p"}},
		} {
			got, b := scanLinesIndex(t, tc.lang, tc.lines)
			assertCleanState(t, tc.lang.name, b)
			if !hasTok(got[tc.line], tc.want) {
				t.Errorf("%s missing %v on line %d: %v", tc.lang.name, tc.want, tc.line, got[tc.line])
			}
		}
	})

	t.Run("2-level embeds Case A and Case B", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			lang  *Language
			lines []string
			ln    int
			want  []tok
		}{
			{"md vue", markdownLang, []string{"```vue", `<script lang="ts">`, `const n: number = 7;`, `</script>`, "```"}, 2, []tok{{Keyword, "const"}, {Type, "number"}}},
			{"md html", markdownLang, []string{"```html", `<script>`, `function hi() { return true; }`, `</script>`, "```"}, 1, []tok{{Tag, "script"}}},
			{"md astro", markdownLang, []string{"```astro", `---`, `interface Props { ok: boolean }`, `---`, "```"}, 1, []tok{{Punct, "---"}}},
			{"md erb", markdownLang, []string{"```erb", `<p><%= @user.name %></p>`, "```"}, 1, []tok{{Keyword, "<%="}, {Keyword, "%>"}}},
			{"md unclosed script reset", markdownLang, []string{"```html", `<script>`, `const leaked = 1;`, "```", `# Heading`}, 4, []tok{{Punct, "#"}, {Heading, "Heading"}}},
			{"erb in script/style", erbLang, []string{`<script>`, `const id = <%= @item.id %>;`, `</script>`, `<style>`, `.box { color: <%= @color %>; }`, `</style>`}, 4, []tok{{Keyword, "<%="}}},
			{"jinja in script/style", jinjaLang, []string{`<script>`, `const ok = {{ flag | default(true) }};`, `</script>`, `<style>`, `{% if dark %}.bg { color: #000; }{% endif %}`, `</style>`}, 4, []tok{{Keyword, "{%"}}},
			{"php in script/style", phpPageLang, []string{`<script>`, `const user = <?= $name ?>;`, `</script>`, `<style>`, `.card { width: <?php echo 100; ?>px; }`, `</style>`}, 4, []tok{{Keyword, "echo"}, {Number, "100"}}},
		} {
			got, b := scanLinesIndex(t, tc.lang, tc.lines)
			assertCleanState(t, tc.name, b)
			for _, w := range tc.want {
				if !hasTok(got[tc.ln], w) {
					t.Errorf("%s line %d missing %v: %v", tc.name, tc.ln, w, got[tc.ln])
				}
			}
		}
	})

	t.Run("sparse page table, MaxLineBytes, Skip, SeedMidFile", func(t *testing.T) {
		b := NewIndexBuilder(goLang)
		line10, line200k := "func early() int { return 10 }", "func late() int { return 200000 }"
		b.Add(line10, 10)
		b.Add(line200k, 200000)
		idx := b.Build()
		if idx.Bytes() >= 16*1024 || idx.Line(100000) != nil || !hasTok(spansOf(idx.Line(200000), line200k), tok{Number, "200000"}) {
			t.Fatalf("sparse index Bytes=%d", idx.Bytes())
		}

		lb := NewIndexBuilder(goLang)
		lb.SetMaxLineBytes(2048)
		lb.Add("x := 1; /* "+strings.Repeat("a", 20*1024), 1)
		lb.Add("still in comment */ y := 2", 2)
		lidx := lb.Build()
		if lidx.Line(1) != nil || !equalTokens(spansOf(lidx.Line(2), "still in comment */ y := 2"), []tok{{Comment, "still in comment */"}, {Operator, ":="}, {Number, "2"}}) {
			t.Fatalf("MaxLineBytes failed")
		}

		sb := NewIndexBuilder(goLang)
		sb.Skip("/* shared comment")
		sb.Skip("closes */")
		sb.Add("x := 1", 10)
		if !equalTokens(spansOf(sb.Build().Line(10), "x := 1"), []tok{{Operator, ":="}, {Number, "1"}}) {
			t.Fatalf("Skip resume failed")
		}

		bPHP := NewIndexBuilder(phpPageLang)
		bPHP.SeedMidFile("<?php", 50)
		bPHP.Add(`$x = 1; echo "hi";`, 50)
		if got := spansOf(bPHP.Build().Line(50), `$x = 1; echo "hi";`); !hasTok(got, tok{Keyword, "echo"}) {
			t.Fatalf("SeedMidFile open PHP = %v", got)
		}
		bPHPClosed := NewIndexBuilder(phpPageLang)
		bPHPClosed.SeedMidFile("<?php echo 1; ?>", 50)
		bPHPClosed.Add(`$x = 1; echo "hi";`, 50)
		if got := spansOf(bPHPClosed.Build().Line(50), `$x = 1; echo "hi";`); hasTok(got, tok{Keyword, "echo"}) {
			t.Fatalf("SeedMidFile closed PHP leaked = %v", got)
		}
		bAstro := NewIndexBuilder(astroLang)
		bAstro.SeedMidFile("---", 20)
		bAstro.Add("---", 20)
		bAstro.Add("<p>hi</p>", 21)
		if got := spansOf(bAstro.Build().Line(21), "<p>hi</p>"); !hasTok(got, tok{Tag, "p"}) {
			t.Fatalf("SeedMidFile Astro = %v", got)
		}
	})
}
