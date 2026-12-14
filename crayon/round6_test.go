package crayon

import (
	"strings"
	"testing"
)

// round6Scan scans lines through a IndexBuilder on the New side and returns each
// line's rendered tokens together with the final IndexBuilder state so callers
// can assert clean EOF state as well as per-line tokens.
func round6Scan(t *testing.T, lang *Language, lines []string) ([][]tok, *IndexBuilder) {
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

func round6AssertCleanEOF(t *testing.T, label string, b *IndexBuilder) {
	t.Helper()
	if b.s.st&stateOpenMask != 0 || b.s.in.active() || b.s.hd.hasActive() {
		t.Fatalf("%s left unclosed state at EOF: state=%#x embedDepth=%d hd=%v",
			label, uint64(b.s.st), b.s.in.depth, b.s.hd.hasActive())
	}
}

func TestRound6DetectLookupAndShebang(t *testing.T) {
	t.Run("extension before prefix priority", func(t *testing.T) {
		cases := []struct {
			path string
			want *Language
		}{
			{"dockerfile.go", goLang},
			{"src/dockerfile.go", goLang},
			{"makefile.py", pythonLang},
			{"scripts/makefile.py", pythonLang},
			{".env.json", jsonLang},
			{"config/.env.yaml", yamlLang},
			{".env.toml", tomlLang},
			{"Dockerfile.prod", dockerfileLang},
			{"deploy/Containerfile.dev", dockerfileLang},
			{"Makefile.ci", makefileLang},
			{".env.production", shellLang},
			{".env.example", shellLang},
		}
		for _, tc := range cases {
			if got := Detect(tc.path, ""); got != tc.want {
				t.Errorf("Detect(%q, \"\") = %s, want %s", tc.path, name(got), name(tc.want))
			}
		}
	})

	t.Run("shebang env value flags", func(t *testing.T) {
		cases := []struct {
			line string
			want *Language
		}{
			{"#!/usr/bin/env -u FOO python3", pythonLang},
			{"#!/usr/bin/env -C /tmp ruby", rubyLang},
			{"#!/usr/bin/env -P /usr/local/bin node", javascriptLang},
			{"#!/usr/bin/env --unset PYTHONPATH python3", pythonLang},
			{"#!/usr/bin/env --chdir /app perl", perlLang},
			{"#!/usr/bin/env php", phpPageLang},
			{"#!/usr/bin/env -S -u FOO BAR=1 python3", pythonLang},
			{"#!/usr/bin/env -u FOO unknown-bin", nil},
		}
		for _, tc := range cases {
			if got := Detect("script", tc.line); got != tc.want {
				t.Errorf("Detect(\"script\", %q) = %s, want %s", tc.line, name(got), name(tc.want))
			}
		}
	})

	t.Run("dot-h disambiguation single and multiline", func(t *testing.T) {
		// Single-line Detect.
		detectCases := []struct {
			path  string
			first string
			want  *Language
		}{
			{"Widget.h", "@interface Foo : NSObject", objcLang},
			{"Widget.h", "#import <Foundation/Foundation.h>", objcLang},
			{"api.h", "namespace foo {", cppLang},
			{"api.h", "template <typename T>", cppLang},
			{"pure.h", "#include <stdio.h>", cLang},
		}
		for _, tc := range detectCases {
			if got := Detect(tc.path, tc.first); got != tc.want {
				t.Errorf("Detect(%q, %q) = %s, want %s", tc.path, tc.first, name(got), name(tc.want))
			}
		}

		// Multi-line DetectContent (after #pragma once / copyright comments).
		contentCases := []struct {
			name string
			path string
			head string
			want *Language
		}{
			{
				name: "objc interface after pragma and copyright",
				path: "Widget.h",
				head: "/* Copyright (c) 2026\n * All rights reserved.\n */\n#pragma once\n@interface Foo : NSObject\n@end\n",
				want: objcLang,
			},
			{
				name: "objc import after pragma",
				path: "Widget.h",
				head: "#pragma once\n#import <Foundation/Foundation.h>\n",
				want: objcLang,
			},
			{
				name: "cpp namespace after pragma and copyright",
				path: "api.h",
				head: "/* Copyright */\n#pragma once\nnamespace foo {\nint x();\n}\n",
				want: cppLang,
			},
			{
				name: "cpp template after comment",
				path: "api.h",
				head: "// header\n#pragma once\ntemplate <typename T>\nstruct Box { T v; };\n",
				want: cppLang,
			},
			{
				name: "cpp std::vector after include",
				path: "api.h",
				head: "#pragma once\n#include <stdint.h>\nstd::vector<int> items();\n",
				want: cppLang,
			},
			{
				name: "pure c header stays c",
				path: "math.h",
				head: "/* copyright mentioning class and namespace inside comment */\n#include <stdio.h>\nint add(int a, int b);\n",
				want: cLang,
			},
		}
		for _, tc := range contentCases {
			if got := DetectContent(tc.path, tc.head); got != tc.want {
				t.Errorf("%s: DetectContent(%q) = %s, want %s", tc.name, tc.path, name(got), name(tc.want))
			}
		}
	})

	t.Run("dot-m and dot-pp disambiguation", func(t *testing.T) {
		cases := []struct {
			path  string
			first string
			want  *Language
		}{
			{"plot.m", "% matlab comment", nil},
			{"plot.m", "function y = f(x)", nil},
			{"App.m", "", objcLang},
			{"App.m", "#import <Foundation/Foundation.h>", objcLang},
			{"site.pp", "# puppet manifest", nil},
			{"demo.pp", "program Demo;", pascalLang},
			{"demo.pp", "", pascalLang},
		}
		for _, tc := range cases {
			if got := Detect(tc.path, tc.first); got != tc.want {
				t.Errorf("Detect(%q, %q) = %s, want %s", tc.path, tc.first, name(got), name(tc.want))
			}
		}
	})

	t.Run("extensionless content and modelines", func(t *testing.T) {
		firstLineCases := []struct {
			first string
			want  *Language
		}{
			{`<?xml version="1.0"?>`, xmlLang},
			{`<?php`, phpPageLang},
			{`<!DOCTYPE html>`, htmlLang},
			{`diff --git a/a b/a`, diffLang},
			{`// vim: set ft=rust:`, rustLang},
			{`# -*- mode: python -*-`, pythonLang},
			{`/* -*- c++ -*- */`, cppLang},
		}
		for _, tc := range firstLineCases {
			if got := Detect("README_NOEXT", tc.first); got != tc.want {
				t.Errorf("Detect(extensionless, %q) = %s, want %s", tc.first, name(got), name(tc.want))
			}
			if got := DetectContent("README_NOEXT", tc.first+"\nbody\n"); got != tc.want {
				t.Errorf("DetectContent(extensionless, %q) = %s, want %s", tc.first, name(got), name(tc.want))
			}
		}

		// Footer modeline on the last line (past the first 5 header lines).
		footerVim := strings.Join([]string{
			"line 1", "line 2", "line 3", "line 4", "line 5",
			"line 6", "line 7", "line 8", "// vim: set ft=go:",
		}, "\n") + "\n"
		if got := DetectContent("unknown", footerVim); got != goLang {
			t.Errorf("DetectContent footer vim modeline = %s, want go", name(got))
		}
		footerEmacs := strings.Join([]string{
			"line 1", "line 2", "line 3", "line 4", "line 5",
			"line 6", "line 7", "# -*- mode: ruby -*-",
		}, "\n")
		if got := DetectContent("unknown", footerEmacs); got != rubyLang {
			t.Errorf("DetectContent footer emacs modeline = %s, want ruby", name(got))
		}
	})

	t.Run("lookup aliases extensions and all canonical names", func(t *testing.T) {
		cases := []struct {
			q    string
			want *Language
		}{
			{"go", goLang},
			{"TypeScript", typescriptLang},
			{"c++", cppLang},
			{"phtml", phpPageLang},
			{"main.rs", rustLang},
			{".py", pythonLang},
			{"  Makefile  ", makefileLang},
			{"", nil},
			{"   ", nil},
			{"not-a-language-xyz", nil},
		}
		for _, tc := range cases {
			if got := Lookup(tc.q); got != tc.want {
				t.Errorf("Lookup(%q) = %s, want %s", tc.q, name(got), name(tc.want))
			}
		}
		for _, l := range languages {
			got := Lookup(l.name)
			if got == nil {
				t.Errorf("Lookup(%q) = nil, want non-nil", l.name)
			} else if got.name != l.name {
				t.Errorf("Lookup(%q).Name = %q, want %q", l.name, got.name, l.name)
			}
		}
	})

	t.Run("zero allocations for Detect DetectContent and Lookup", func(t *testing.T) {
		if testing.Short() {
			t.Skip("skipping alloc checks in short mode")
		}
		// Warm lazy detection tables before measuring.
		_ = Detect("main.go", "")
		_ = Lookup("TypeScript")

		if a := testing.AllocsPerRun(100, func() {
			if Detect("src/dockerfile.go", "") != goLang {
				t.Fatal("wrong lang")
			}
			if Detect("script", "#!/usr/bin/env -u FOO python3") != pythonLang {
				t.Fatal("wrong shebang lang")
			}
			if Detect("Widget.h", "@interface Foo : NSObject") != objcLang {
				t.Fatal("wrong header lang")
			}
		}); a != 0 {
			t.Errorf("Detect allocs = %.1f, want 0", a)
		}

		cppHead := "/* copyright */\n#pragma once\nstd::vector<int> xs;\n"
		footerHead := "1\n2\n3\n4\n5\n6\n// vim: set ft=rust:\n"
		if a := testing.AllocsPerRun(100, func() {
			if DetectContent("api.h", cppHead) != cppLang {
				t.Fatal("wrong DetectContent .h lang")
			}
			if DetectContent("noext", footerHead) != rustLang {
				t.Fatal("wrong DetectContent footer lang")
			}
		}); a != 0 {
			t.Errorf("DetectContent allocs = %.1f, want 0", a)
		}

		if a := testing.AllocsPerRun(100, func() {
			if Lookup("TypeScript") != typescriptLang {
				t.Fatal("wrong Lookup lang")
			}
		}); a != 0 {
			t.Errorf("Lookup(\"TypeScript\") allocs = %.1f, want 0", a)
		}
	})

	t.Run("Class String", func(t *testing.T) {
		want := []struct {
			c Class
			s string
		}{
			{Plain, "Plain"},
			{Keyword, "Keyword"},
			{Type, "Type"},
			{Function, "Function"},
			{String, "String"},
			{Escape, "Escape"},
			{Number, "Number"},
			{Constant, "Constant"},
			{Boolean, "Boolean"},
			{Key, "Key"},
			{Tag, "Tag"},
			{Comment, "Comment"},
			{Doc, "Doc"},
			{Operator, "Operator"},
			{Punct, "Punct"},
			{ClassCount, "Unknown"},
			{Class(255), "Unknown"},
		}
		for _, tc := range want {
			if got := tc.c.String(); got != tc.s {
				t.Errorf("Class(%d).String() = %q, want %q", tc.c, got, tc.s)
			}
		}
	})

	t.Run("nil language Line is safe", func(t *testing.T) {
		var nilLang *Language
		spans, st := nilLang.line(nil, "x := 1", 0)
		if len(spans) != 0 || st != 0 {
			t.Fatalf("nil.Line = (%v, %#x), want (empty, 0)", spans, uint64(st))
		}
		pre := make([]Span, 0, 4)
		spans, st = nilLang.line(pre, "x := 1", stateBlock)
		if len(spans) != 0 || st != 0 {
			t.Fatalf("nil.Line(pre, ..., stateBlock) = (%v, %#x), want (empty, 0)", spans, uint64(st))
		}
	})
}

func TestRound6CoreLexerAndTables(t *testing.T) {
	t.Run("scanString slow-path EOL continuation and trailing escaped quote", func(t *testing.T) {
		// Python f-string continued across lines with trailing backslash preserves stateInterp.
		l1 := `s = f"hello \`
		l2 := `{len(name)} {name}"`
		s1, st1 := pythonLang.line(nil, l1, 0)
		if st1&stateInterp == 0 {
			t.Fatalf("line 1 state = %#x, want stateInterp set", uint64(st1))
		}
		if !hasTok(tokens(l1, s1), tok{String, `f"hello \`}) {
			t.Fatalf("line 1 tokens = %v", tokens(l1, s1))
		}
		s2, st2 := pythonLang.line(nil, l2, st1)
		if st2 != 0 {
			t.Fatalf("line 2 state = %#x, want 0", uint64(st2))
		}
		toks2 := tokens(l2, s2)
		if !hasTok(toks2, tok{Punct, "{"}) || !hasTok(toks2, tok{Function, "len"}) || !hasTok(toks2, tok{Punct, "}"}) {
			t.Fatalf("line 2 continuation failed to interpolate: %v", toks2)
		}
		// Ensure `name` is not swallowed into a String span.
		for _, tk := range toks2 {
			if tk.class == String && strings.Contains(tk.text, "name") {
				t.Fatalf("line 2 swallowed {name} as String: %v", toks2)
			}
		}

		// Trailing \" escape at EOL must produce valid in-bounds spans without panicking or corrupting.
		for _, tc := range []struct {
			lang *Language
			src  string
		}{
			{pythonLang, `f"abc\"`},
			{pythonLang, `"abc\"`},
			{goLang, `s := "abc\"`},
		} {
			spans, _ := tc.lang.line(nil, tc.src, 0)
			checkSpans(t, tc.src, spans, true)
			if !hasTok(tokens(tc.src, spans), tok{Escape, `\"`}) {
				t.Errorf("%s(%q): expected Escape span for trailing \\\", got %v", tc.lang.name, tc.src, tokens(tc.src, spans))
			}
		}
	})

	t.Run("splitFormatSpec C# namespace alias ::", func(t *testing.T) {
		src1 := `$"{global::System.Math.PI}"`
		sp1, _ := csharpLang.line(nil, src1, 0)
		t1 := tokens(src1, sp1)
		if !hasTok(t1, tok{Keyword, "global"}) || !hasTok(t1, tok{Operator, "::"}) || !hasTok(t1, tok{Type, "System"}) || !hasTok(t1, tok{Constant, "PI"}) {
			t.Fatalf("src1 tokens = %v", t1)
		}
		for _, tk := range t1 {
			if tk.class == Escape {
				t.Fatalf("src1 must not treat :: as format-spec Escape: %v", t1)
			}
		}

		src2 := `$"{global::System.Math.PI:F2}"`
		sp2, _ := csharpLang.line(nil, src2, 0)
		t2 := tokens(src2, sp2)
		if !hasTok(t2, tok{Keyword, "global"}) || !hasTok(t2, tok{Operator, "::"}) || !hasTok(t2, tok{Type, "System"}) || !hasTok(t2, tok{Constant, "PI"}) || !hasTok(t2, tok{Escape, ":F2"}) {
			t.Fatalf("src2 tokens = %v", t2)
		}
	})

	t.Run("Astro ternary JSX without false regex and dotted component tags", func(t *testing.T) {
		src := `{ok ? <a>1</a> : <b>2</b>}`
		sp, st := astroLang.line(nil, src, 0)
		if st != 0 {
			t.Fatalf("astro ternary state = %#x, want 0", uint64(st))
		}
		got := tokens(src, sp)
		if !hasTok(got, tok{Tag, "a"}) || !hasTok(got, tok{Tag, "b"}) {
			t.Fatalf("astro ternary missing a/b tags: %v", got)
		}
		for _, tk := range got {
			if tk.class == String {
				t.Fatalf("astro ternary falsely parsed regex String: %v", got)
			}
		}

		dotted := `<Card.Title class="hi">Hello</Card.Title>`
		for _, lang := range []*Language{astroLang, svelteLang} {
			sp, st := lang.line(nil, dotted, 0)
			if st != 0 {
				t.Fatalf("%s dotted tag state = %#x, want 0", lang.name, uint64(st))
			}
			toks := tokens(dotted, sp)
			tagCount := 0
			for _, tk := range toks {
				if tk == (tok{Tag, "Card.Title"}) {
					tagCount++
				}
			}
			if tagCount != 2 {
				t.Errorf("%s dotted tag = %v, want 2 Tag(Card.Title) spans", lang.name, toks)
			}
		}
	})

	t.Run("isDotType braceDepth colon types and shader C-family decls", func(t *testing.T) {
		// Python/Mojo/GDScript: dict literal values stay Plain, colon type annotations become Type.
		for _, tc := range []struct {
			lang     *Language
			dictLine string
			sigLine  string
			typeName string
		}{
			{pythonLang, `d = {"w": m.Width}`, `def f(x: typing.Optional):`, "Optional"},
			{mojoLang, `d = {"w": m.Width}`, `fn f(x: pkg.Widget):`, "Widget"},
			{gdscriptLang, `var d = {"w": m.Width}`, `func f(x: pkg.Widget):`, "Widget"},
		} {
			spDict, _ := tc.lang.line(nil, tc.dictLine, 0)
			if hasTok(tokens(tc.dictLine, spDict), tok{Type, "Width"}) {
				t.Errorf("%s dict literal wrongly coloured Width as Type: %v", tc.lang.name, tokens(tc.dictLine, spDict))
			}
			spSig, _ := tc.lang.line(nil, tc.sigLine, 0)
			if !hasTok(tokens(tc.sigLine, spSig), tok{Type, tc.typeName}) {
				t.Errorf("%s colon annotation did not colour %s as Type: %v", tc.lang.name, tc.typeName, tokens(tc.sigLine, spSig))
			}
		}

		// Gleam, Odin, WGSL, Luau colon types.
		for _, tc := range []struct {
			lang *Language
			src  string
			want string
		}{
			{gleamLang, `pub fn f(x: pkg.Widget)`, "Widget"},
			{odinLang, `x: pkg.Widget`, "Widget"},
			{wgslLang, `var x: pkg.Uniforms;`, "Uniforms"},
			{luauLang, `local x: pkg.Widget = nil`, "Widget"},
		} {
			sp, _ := tc.lang.line(nil, tc.src, 0)
			if !hasTok(tokens(tc.src, sp), tok{Type, tc.want}) {
				t.Errorf("%s(%q) missing Type %q: %v", tc.lang.name, tc.src, tc.want, tokens(tc.src, sp))
			}
		}

		// GLSL / HLSL C-family declarations.
		for _, lang := range []*Language{glslLang, hlslLang} {
			src := `param pkg.Material;`
			sp, _ := lang.line(nil, src, 0)
			if !hasTok(tokens(src, sp), tok{Type, "Material"}) {
				t.Errorf("%s(%q) missing Type Material: %v", lang.name, src, tokens(src, sp))
			}
		}
	})

	t.Run("LitChar postfix apostrophe guard", func(t *testing.T) {
		vhdlSrc := `x <= std_logic'('0');`
		spV, _ := vhdlLang.line(nil, vhdlSrc, 0)
		toksV := tokens(vhdlSrc, spV)
		if !hasTok(toksV, tok{String, "'0'"}) || hasTok(toksV, tok{String, "'('"}) {
			t.Fatalf("VHDL qualified expr = %v", toksV)
		}

		juliaSrc := `C = A'B'`
		spJ, _ := juliaLang.line(nil, juliaSrc, 0)
		for _, tk := range tokens(juliaSrc, spJ) {
			if tk.class == String {
				t.Fatalf("Julia transpose A'B' falsely created String: %v", tokens(juliaSrc, spJ))
			}
		}

		hsSrc := `y = f'('a')`
		spH, _ := haskellLang.line(nil, hsSrc, 0)
		toksH := tokens(hsSrc, spH)
		if !hasTok(toksH, tok{String, "'a'"}) || hasTok(toksH, tok{String, "'('"}) {
			t.Fatalf("Haskell prime ident + char = %v", toksH)
		}
	})

	t.Run("D operator coalescing before nested /+ comment", func(t *testing.T) {
		src := `a+/+ nested /+ inner +/ +/ + b`
		sp, st := dLang.line(nil, src, 0)
		if st != 0 {
			t.Fatalf("D comment state = %#x, want 0", uint64(st))
		}
		toks := tokens(src, sp)
		if !equalTokens(toks, []tok{
			{Operator, "+"},
			{Comment, "/+ nested /+ inner +/ +/"},
			{Operator, "+"},
		}) {
			t.Fatalf("D tokens = %v", toks)
		}
	})

	t.Run("Dockerfile backslash-continued instruction", func(t *testing.T) {
		lines := []string{
			`RUN apt-get update && \`,
			`  env FOO=1`,
			`CMD ["app"]`,
		}
		got, b := round6Scan(t, dockerfileLang, lines)
		round6AssertCleanEOF(t, "dockerfile", b)
		if !hasTok(got[0], tok{Keyword, "RUN"}) {
			t.Fatalf("line 1 = %v", got[0])
		}
		if hasTok(got[1], tok{Keyword, "env"}) {
			t.Fatalf("line 2 wrongly highlighted continued 'env' as Keyword: %v", got[1])
		}
		if !hasTok(got[2], tok{Keyword, "CMD"}) || !hasTok(got[2], tok{String, `"app"`}) {
			t.Fatalf("line 3 = %v", got[2])
		}
	})

	t.Run("Odin @(attr) and LLVM @.str.1", func(t *testing.T) {
		odinSrc := `@(private="file")`
		spO, _ := odinLang.line(nil, odinSrc, 0)
		toksO := tokens(odinSrc, spO)
		if !hasTok(toksO, tok{Tag, "@"}) || !hasTok(toksO, tok{String, `"file"`}) {
			t.Fatalf("Odin attr = %v", toksO)
		}

		llvmSrc := `@.str.1 = private unnamed_addr constant [3 x i8] c"hi\00"`
		spL, _ := llvmLang.line(nil, llvmSrc, 0)
		toksL := tokens(llvmSrc, spL)
		if !hasTok(toksL, tok{Tag, "@.str.1"}) {
			t.Fatalf("LLVM global = %v", toksL)
		}
	})

	t.Run("Jsonnet multiline single-quoted verbatim string", func(t *testing.T) {
		lines := []string{
			`local a = @'hello ''world''';`,
			`local b = @'line 1 ''quoted''`,
			`line 2';`,
		}
		got, b := round6Scan(t, jsonnetLang, lines)
		round6AssertCleanEOF(t, "jsonnet", b)
		if !hasTok(got[0], tok{String, `@'hello ''world'''`}) {
			t.Fatalf("jsonnet single-line verbatim = %v", got[0])
		}
		if !hasTok(got[1], tok{String, `@'line 1 ''quoted''`}) {
			t.Fatalf("jsonnet multiline start = %v", got[1])
		}
		if !hasTok(got[2], tok{String, `line 2'`}) || !hasTok(got[2], tok{Punct, ";"}) {
			t.Fatalf("jsonnet multiline end = %v", got[2])
		}
	})

	t.Run("CUE raw strings", func(t *testing.T) {
		lines := []string{
			`a: #"raw "str""#`,
			`b: #"""`,
			`multi "quoted" line`,
			`"""#`,
		}
		got, b := round6Scan(t, cueLang, lines)
		round6AssertCleanEOF(t, "cue", b)
		if !hasTok(got[0], tok{Key, "a"}) || !hasTok(got[0], tok{String, `#"raw "str""#`}) {
			t.Fatalf("cue single raw = %v", got[0])
		}
		if !hasTok(got[1], tok{String, `#"""`}) || !equalTokens(got[2], []tok{{String, `multi "quoted" line`}}) || !equalTokens(got[3], []tok{{String, `"""#`}}) {
			t.Fatalf("cue multiline raw = %v / %v / %v", got[1], got[2], got[3])
		}
	})

	t.Run("Typst backtick fences only no tilde fences", func(t *testing.T) {
		lines := []string{
			`a~~~b`,
			`~~~go`,
			`#let x = 1`,
			"```go",
			`func main() {}`,
			"```",
		}
		got, b := round6Scan(t, typstLang, lines)
		round6AssertCleanEOF(t, "typst", b)
		// Neither `a~~~b` nor `~~~go` opens a tilde fence, so `#let` stays Typst Keyword.
		if !hasTok(got[2], tok{Keyword, "let"}) {
			t.Fatalf("typst tilde falsely opened fence; line 3 = %v", got[2])
		}
		// ```go DOES open a Go fence.
		if !hasTok(got[4], tok{Keyword, "func"}) || !hasTok(got[4], tok{Function, "main"}) {
			t.Fatalf("typst backtick fence failed to scan Go: %v", got[4])
		}
	})

	t.Run("Handlebars triple-stache whitespace trim", func(t *testing.T) {
		lines := []string{`{{{~ raw ~}}}`}
		got, b := round6Scan(t, handlebarsLang, lines)
		round6AssertCleanEOF(t, "handlebars", b)
		if !equalTokens(got[0], []tok{{Tag, "{{{~"}, {Tag, "~}}}"}}) {
			t.Fatalf("handlebars {{{~ raw ~}}} = %v", got[0])
		}
	})

	t.Run("AsciiDoc delimited block comments", func(t *testing.T) {
		lines := []string{
			`////`,
			`inside four`,
			`////`,
			`== Heading`,
			`////////`,
			`////`,
			`still inside eight`,
			`////////`,
			`//// banner`,
			`== After Banner`,
			`See https://example.com////x`,
		}
		got, b := round6Scan(t, asciidocLang, lines)
		round6AssertCleanEOF(t, "asciidoc", b)
		if !equalTokens(got[1], []tok{{Comment, "inside four"}}) {
			t.Fatalf("4-slash block body = %v", got[1])
		}
		if !equalTokens(got[3], []tok{{Keyword, "== Heading"}}) {
			t.Fatalf("after 4-slash close = %v", got[3])
		}
		if !equalTokens(got[5], []tok{{Comment, "////"}}) || !equalTokens(got[6], []tok{{Comment, "still inside eight"}}) {
			t.Fatalf("8-slash block closed early on inner ////: %v / %v", got[5], got[6])
		}
		if !equalTokens(got[8], []tok{{Comment, "//// banner"}}) {
			t.Fatalf("single-line //// banner = %v", got[8])
		}
		if !equalTokens(got[9], []tok{{Keyword, "== After Banner"}}) {
			t.Fatalf("//// banner wrongly opened block comment: %v", got[9])
		}
		for _, tk := range got[10] {
			if tk.class == Comment {
				t.Fatalf("URL with //// falsely produced Comment: %v", got[10])
			}
		}
	})

	t.Run("Luau backtick string interpolation", func(t *testing.T) {
		src1 := "local s = `hi {player:GetName()}`"
		sp1, _ := luauLang.line(nil, src1, 0)
		toks1 := tokens(src1, sp1)
		if !hasTok(toks1, tok{Function, "GetName"}) {
			t.Fatalf("luau method call inside backtick string = %v", toks1)
		}
		for _, tk := range toks1 {
			if tk.class == Escape {
				t.Fatalf("luau ':' wrongly treated as format-spec Escape: %v", toks1)
			}
		}

		src2 := "local t = `tbl {{a = 1}}`"
		sp2, _ := luauLang.line(nil, src2, 0)
		toks2 := tokens(src2, sp2)
		if !hasTok(toks2, tok{Number, "1"}) {
			t.Fatalf("luau table literal inside backtick string = %v", toks2)
		}
		for _, tk := range toks2 {
			if tk.class == Escape {
				t.Fatalf("luau '{{' wrongly treated as Escape: %v", toks2)
			}
		}
	})

	t.Run("keyFollows rejects URLs", func(t *testing.T) {
		urlLine := `https://example.com`
		for _, lang := range []*Language{nushellLang, cueLang, regoLang, jsonnetLang, makefileLang} {
			sp, _ := lang.line(nil, urlLine, 0)
			if hasTok(tokens(urlLine, sp), tok{Key, "https"}) {
				t.Errorf("%s wrongly coloured 'https' in URL as Key: %v", lang.name, tokens(urlLine, sp))
			}
		}
	})

	t.Run("isSwitchDefault", func(t *testing.T) {
		cases := []struct {
			src  string
			want Class
		}{
			{`const o = { default: { a: 1 } };`, Key},
			{`default: foo();`, Keyword},
			{`switch (x) { default: { break; } }`, Keyword},
		}
		for _, tc := range cases {
			for _, lang := range []*Language{javascriptLang, typescriptLang} {
				sp, _ := lang.line(nil, tc.src, 0)
				if !hasTok(tokens(tc.src, sp), tok{tc.want, "default"}) {
					t.Errorf("%s(%q): want default as %v, got %v", lang.name, tc.src, tc.want, tokens(tc.src, sp))
				}
			}
		}
	})

	t.Run("scanMultilineInterpClose without space before hash", func(t *testing.T) {
		lines := []string{
			`s = f"""{`,
			`  x#note}`,
			`}"""`,
		}
		var st scanState
		var all [][]tok
		for _, ln := range lines {
			var sp []Span
			sp, st = pythonLang.line(nil, ln, st)
			all = append(all, tokens(ln, sp))
		}
		if st != 0 {
			t.Fatalf("multiline Python f-string state at EOF = %#x, want 0", uint64(st))
		}
		if !hasTok(all[1], tok{Comment, "#note}"}) {
			t.Fatalf("line 2 comment = %v", all[1])
		}
		if !equalTokens(all[2], []tok{{Punct, "}"}, {String, `"""`}}) {
			t.Fatalf("line 3 close = %v", all[2])
		}
	})

	t.Run("lineDiff CRLF combined hunks and deleted dashes inside hunk", func(t *testing.T) {
		lines := []string{
			"diff --git a/q.sql b/q.sql\r",
			"--- a/q.sql\r",
			"+++ b/q.sql\r",
			"@@@ -1,2 -1,2 +1,3 @@@ SELECT 1\r",
			"--- deleted sql comment\r",
			"--- a/next.sql\r",
			"+++ b/next.sql\r",
		}
		got, _ := round6Scan(t, diffLang, lines)
		if !hasTok(got[0], tok{Keyword, lines[0]}) {
			t.Fatalf("CRLF diff header = %v", got[0])
		}
		if !hasTok(got[1], tok{Keyword, lines[1]}) || !hasTok(got[2], tok{Keyword, lines[2]}) {
			t.Fatalf("CRLF ---/+++ headers = %v / %v", got[1], got[2])
		}
		if !hasTok(got[3], tok{Tag, "@@@ -1,2 -1,2 +1,3 @@@"}) || !hasTok(got[3], tok{Comment, "SELECT 1\r"}) {
			t.Fatalf("combined hunk header = %v", got[3])
		}
		if !equalTokens(got[4], []tok{{Operator, lines[4]}}) {
			t.Fatalf("deleted sql comment inside hunk = %v, want Operator", got[4])
		}
		if !equalTokens(got[5], []tok{{Keyword, lines[5]}}) || !equalTokens(got[6], []tok{{Keyword, lines[6]}}) {
			t.Fatalf("next file header = %v / %v, want Keyword", got[5], got[6])
		}
	})

	t.Run("TSX isGenericOpen multiline generic function type", func(t *testing.T) {
		lines := []string{
			`type F = <T>(`,
			`  x: T`,
			`) => T;`,
		}
		var st scanState
		var all [][]tok
		for i, ln := range lines {
			var sp []Span
			sp, st = typescriptJSX.line(nil, ln, st)
			all = append(all, tokens(ln, sp))
			if i == 0 && st.mode() != modeJS {
				t.Fatalf("line 1 opened JSX mode %d for generic function type", st.mode())
			}
		}
		if st.mode() != modeJS {
			t.Fatalf("EOF mode = %d, want modeJS", st.mode())
		}
		if hasTok(all[0], tok{Tag, "T"}) {
			t.Fatalf("line 1 falsely tagged <T> as JSX Tag: %v", all[0])
		}
		if !hasTok(all[1], tok{Key, "x"}) || !hasTok(all[1], tok{Operator, ":"}) || !hasTok(all[2], tok{Operator, "=>"}) {
			t.Fatalf("TSX multiline generic body = %v / %v", all[1], all[2])
		}
	})

	t.Run("PHP heredocSlot closeEnd trailing operators", func(t *testing.T) {
		suffixes := []struct {
			closeLine string
			wantTok   tok
		}{
			{`EOT === 'hi';`, tok{String, `'hi'`}},
			{`EOT => 1,`, tok{Number, "1"}},
			{`EOT : 'b';`, tok{String, `'b'`}},
			{`EOT && $b;`, tok{Constant, "$b"}},
		}
		for _, tc := range suffixes {
			lines := []string{
				`$x = <<<EOT`,
				`EOT is still inside the body`,
				tc.closeLine,
				`$after = 42;`,
			}
			got, b := round6Scan(t, phpLang, lines)
			round6AssertCleanEOF(t, "php heredoc "+tc.closeLine, b)
			if !equalTokens(got[1], []tok{{String, lines[1]}}) {
				t.Errorf("%q: body line closed early: %v", tc.closeLine, got[1])
			}
			if !hasTok(got[2], tok{String, "EOT"}) || !hasTok(got[2], tc.wantTok) {
				t.Errorf("%q: close line tokens = %v, want EOT + %v", tc.closeLine, got[2], tc.wantTok)
			}
			if !hasTok(got[3], tok{Constant, "$after"}) || !hasTok(got[3], tok{Number, "42"}) {
				t.Errorf("%q: post-heredoc line = %v", tc.closeLine, got[3])
			}
		}
	})

	t.Run("phpPageLang and eexLang script and style embeds", func(t *testing.T) {
		lines := []string{
			`<script>`,
			`const n = 42;`,
			`</script>`,
			`<style>`,
			`.btn { color: #ff00aa; }`,
			`</style>`,
		}
		for _, lang := range []*Language{phpPageLang, eexLang} {
			got, b := round6Scan(t, lang, lines)
			round6AssertCleanEOF(t, lang.name, b)
			if !hasTok(got[1], tok{Keyword, "const"}) || !hasTok(got[1], tok{Number, "42"}) {
				t.Errorf("%s <script> body = %v", lang.name, got[1])
			}
			if !hasTok(got[4], tok{Key, "color"}) || !hasTok(got[4], tok{Constant, "#ff00aa"}) {
				t.Errorf("%s <style> body = %v", lang.name, got[4])
			}
		}
	})
}

func TestRound6EmbedsTwoLevelAndCursor(t *testing.T) {
	t.Run("multiline tag inHostHidden", func(t *testing.T) {
		// <script> inside a multiline attribute must NOT open JavaScript.
		linesHidden := []string{
			`<input`,
			`  placeholder="<script>">`,
			`<p>ok</p>`,
		}
		got, b := round6Scan(t, htmlLang, linesHidden)
		round6AssertCleanEOF(t, "html hidden attr", b)
		if !hasTok(got[2], tok{Tag, "p"}) {
			t.Fatalf("attribute <script> falsely opened JS: line 3 = %v", got[2])
		}

		// <!-- inside a multiline attribute is NOT an HTML comment, so following <script> DOES open JS.
		linesOpen := []string{
			`<div`,
			`  title="<!--"><script>`,
			`const x = 1;`,
			`</script>`,
		}
		got2, b2 := round6Scan(t, htmlLang, linesOpen)
		round6AssertCleanEOF(t, "html attr with comment marker", b2)
		if !hasTok(got2[2], tok{Keyword, "const"}) || !hasTok(got2[2], tok{Number, "1"}) {
			t.Fatalf("<script> after title=\"<!--\" did not open JS: %v", got2[2])
		}
	})

	t.Run("findEmbedClose edge cases", func(t *testing.T) {
		// PHP multiline interp (both string-level and open ${ ... } across lines) inside <?php ... ?>.
		phpMulti := []string{
			`<?php $s = "hi ${`,
			`  $a["?>"]`,
			`}"; ?>`,
			`<p>done</p>`,
		}
		got, b := round6Scan(t, phpPageLang, phpMulti)
		round6AssertCleanEOF(t, "php multiline interp", b)
		if hasTok(got[1], tok{Tag, "?>"}) {
			t.Fatalf("PHP multiline interp closed early on ?>: %v", got[1])
		}
		if !hasTok(got[2], tok{Tag, "?>"}) || !hasTok(got[3], tok{Tag, "p"}) {
			t.Fatalf("PHP multiline interp close/after = %v / %v", got[2], got[3])
		}

		// PHP 8 attribute #[Route("?>")] does not close early.
		phpAttr := []string{`<?php #[Route("?>")] function index() {} ?>`}
		got, b = round6Scan(t, phpPageLang, phpAttr)
		round6AssertCleanEOF(t, "php8 attr", b)
		if !hasTok(got[0], tok{Keyword, "function"}) || !hasTok(got[0], tok{Function, "index"}) {
			t.Fatalf("PHP 8 #[Route(\"?>\")] closed early: %v", got[0])
		}

		// PHP curly var with inner ?> string: "hello {$a["?>"]}".
		phpCurly := []string{`<?php echo "hello {$a["?>"]}"; ?>`}
		got, b = round6Scan(t, phpPageLang, phpCurly)
		round6AssertCleanEOF(t, "php curly interp", b)
		if !hasTok(got[0], tok{Keyword, "echo"}) || !hasTok(got[0], tok{Constant, "$a"}) || !hasTok(got[0], tok{Punct, ";"}) {
			t.Fatalf("PHP curly interp with ?> = %v", got[0])
		}

		// Ruby =begin..=end containing %> inside <% ... %>.
		erbDoc := []string{
			`<%`,
			`=begin`,
			`not closing %> here`,
			`=end`,
			`puts 1 %>`,
		}
		got, b = round6Scan(t, erbLang, erbDoc)
		round6AssertCleanEOF(t, "erb =begin", b)
		if hasTok(got[2], tok{Tag, "%>"}) {
			t.Fatalf("Ruby =begin block closed early on %%>: %v", got[2])
		}
		if !hasTok(got[4], tok{Number, "1"}) || !hasTok(got[4], tok{Tag, "%>"}) {
			t.Fatalf("ERB after =end = %v", got[4])
		}

		// Ruby character literals ?# and ?' inside <%= %>.
		erbChar := []string{`<%= ?# %><%= ?' %><b>ok</b>`}
		got, b = round6Scan(t, erbLang, erbChar)
		round6AssertCleanEOF(t, "erb ?# and ?'", b)
		if !hasTok(got[0], tok{Tag, "b"}) {
			t.Fatalf("ERB ?# / ?' broke closing %%>: %v", got[0])
		}

		// JS and Ruby regex /%>/ inside <%= %>.
		for _, tc := range []struct {
			lang *Language
			line string
		}{
			{ejsLang, `<%= /%>/ %><span>ok</span>`},
			{erbLang, `<%= /%>/ %><span>ok</span>`},
		} {
			got, b := round6Scan(t, tc.lang, []string{tc.line})
			round6AssertCleanEOF(t, tc.lang.name+" regex", b)
			if !hasTok(got[0], tok{String, "/%>/"}) || !hasTok(got[0], tok{Tag, "span"}) {
				t.Errorf("%s regex /%%>/ = %v", tc.lang.name, got[0])
			}
		}
	})

	t.Run("inlineCloseTrim", func(t *testing.T) {
		got, b := round6Scan(t, ejsLang, []string{`<%= i--%>`})
		round6AssertCleanEOF(t, "ejs decrement", b)
		if !hasTok(got[0], tok{Operator, "--"}) || !hasTok(got[0], tok{Tag, "%>"}) || hasTok(got[0], tok{Tag, "-%>"}) {
			t.Fatalf("EJS <%%= i--%%> = %v", got[0])
		}

		got, b = round6Scan(t, erbLang, []string{`<%= foo_%>`})
		round6AssertCleanEOF(t, "erb trailing underscore", b)
		if hasTok(got[0], tok{Tag, "_%>"}) || !hasTok(got[0], tok{Tag, "%>"}) {
			t.Fatalf("ERB <%%= foo_%%> = %v", got[0])
		}

		got, b = round6Scan(t, ejsLang, []string{`<% if (ok) _%>`})
		round6AssertCleanEOF(t, "ejs slurp close", b)
		if !hasTok(got[0], tok{Keyword, "if"}) || !hasTok(got[0], tok{Tag, "_%>"}) {
			t.Fatalf("EJS <%% if (ok) _%%> = %v", got[0])
		}

		got, b = round6Scan(t, handlebarsLang, []string{`{{{~ x ~}}}`})
		round6AssertCleanEOF(t, "hbs triple trim", b)
		if !hasTok(got[0], tok{Tag, "{{{~"}) || !hasTok(got[0], tok{Tag, "~}}}"}) {
			t.Fatalf("Handlebars {{{~ x ~}}} = %v", got[0])
		}
	})

	t.Run("findTagEnd steps over inline template tag in script attributes", func(t *testing.T) {
		lines := []string{
			`<script <%= nonce %> lang="ts">`,
			`const n: number = 1;`,
			`</script>`,
		}
		for _, lang := range []*Language{erbLang, ejsLang} {
			got, b := round6Scan(t, lang, lines)
			round6AssertCleanEOF(t, lang.name+" findTagEnd", b)
			if !hasTok(got[1], tok{Keyword, "const"}) || !hasTok(got[1], tok{Type, "number"}) {
				t.Errorf("%s <script <%%= nonce %%> lang=\"ts\"> body = %v", lang.name, got[1])
			}
		}
	})

	t.Run("attrValue unquoted HTML5 attributes", func(t *testing.T) {
		tsLines := []string{
			`<script lang=ts>`,
			`type ID = string;`,
			`</script>`,
		}
		got, b := round6Scan(t, htmlLang, tsLines)
		round6AssertCleanEOF(t, "html lang=ts", b)
		if !hasTok(got[1], tok{Keyword, "type"}) || !hasTok(got[1], tok{Type, "string"}) {
			t.Fatalf("<script lang=ts> body = %v", got[1])
		}

		jsonLines := []string{
			`<script type=importmap>`,
			`{"imports": {"a": "/a.js"}}`,
			`</script>`,
		}
		got, b = round6Scan(t, htmlLang, jsonLines)
		round6AssertCleanEOF(t, "html type=importmap", b)
		if !hasTok(got[1], tok{Key, `"imports"`}) || !hasTok(got[1], tok{String, `"/a.js"`}) {
			t.Fatalf("<script type=importmap> body = %v", got[1])
		}
	})

	t.Run("Astro LineFence seenHost prevents reopening frontmatter", func(t *testing.T) {
		lines := []string{
			`---`,
			`const title: string = "hi";`,
			`---`,
			`<p>first</p>`,
			`---`,
			`<p>after hr</p>`,
		}
		got, b := round6Scan(t, astroLang, lines)
		round6AssertCleanEOF(t, "astro seenHost", b)
		if !hasTok(got[1], tok{Keyword, "const"}) || !hasTok(got[1], tok{Type, "string"}) {
			t.Fatalf("frontmatter line = %v", got[1])
		}
		if !hasTok(got[5], tok{Tag, "p"}) {
			t.Fatalf("second --- in body wrongly reopened frontmatter: line 6 = %v", got[5])
		}
	})

	t.Run("2-level embeds Case A markdown fences with inner embeds", func(t *testing.T) {
		cases := []struct {
			name    string
			lines   []string
			checkLn int // 0-based
			want    []tok
		}{
			{
				name: "markdown vue fence with script and style",
				lines: []string{
					"```vue",
					`<script lang="ts">`,
					`const n: number = 7;`,
					`</script>`,
					`<style>.a { color: #112233; }</style>`,
					"```",
				},
				checkLn: 2,
				want:    []tok{{Keyword, "const"}, {Type, "number"}, {Number, "7"}},
			},
			{
				name: "markdown html fence with script",
				lines: []string{
					"```html",
					`<script>`,
					`function hi() { return true; }`,
					`</script>`,
					"```",
				},
				checkLn: 2,
				want:    []tok{{Keyword, "function"}, {Function, "hi"}, {Keyword, "return"}, {Boolean, "true"}},
			},
			{
				name: "markdown astro fence with frontmatter",
				lines: []string{
					"```astro",
					`---`,
					`interface Props { ok: boolean }`,
					`---`,
					`<Card />`,
					"```",
				},
				checkLn: 2,
				want:    []tok{{Keyword, "interface"}, {Type, "boolean"}},
			},
			{
				name: "markdown erb fence with ruby embed",
				lines: []string{
					"```erb",
					`<p><%= @user.name %></p>`,
					"```",
				},
				checkLn: 1,
				want:    []tok{{Tag, "p"}, {Tag, "<%="}, {Constant, "@user"}, {Tag, "%>"}},
			},
		}
		for _, tc := range cases {
			got, b := round6Scan(t, markdownLang, tc.lines)
			round6AssertCleanEOF(t, tc.name, b)
			for _, w := range tc.want {
				if !hasTok(got[tc.checkLn], w) {
					t.Errorf("%s line %d missing %v: got %v", tc.name, tc.checkLn+1, w, got[tc.checkLn])
				}
			}
		}

		// Closing ``` must reset even an unclosed inner <script> embed.
		unclosed := []string{
			"```html",
			`<script>`,
			`const leaked = 1;`,
			"```",
			`# Heading After Fence`,
		}
		got, b := round6Scan(t, markdownLang, unclosed)
		round6AssertCleanEOF(t, "markdown fence reset", b)
		if !hasTok(got[2], tok{Keyword, "const"}) {
			t.Fatalf("inner script line = %v", got[2])
		}
		if !equalTokens(got[4], []tok{{Keyword, "# Heading After Fence"}}) {
			t.Fatalf("closing ``` did not reset unclosed <script>: line 5 = %v", got[4])
		}
	})

	t.Run("2-level embeds Case B template inline tags inside script and style", func(t *testing.T) {
		// ERB, Jinja, PHP inline tags inside <script> and <style>.
		for _, tc := range []struct {
			name   string
			lang   *Language
			lines  []string
			jsLn   int
			jsWant []tok
			cssLn  int
			cssWnt []tok
		}{
			{
				name: "erb script and style",
				lang: erbLang,
				lines: []string{
					`<script>`,
					`const id = <%= @item.id %>;`,
					`</script>`,
					`<style>`,
					`.box { color: <%= @color %>; }`,
					`</style>`,
				},
				jsLn:   1,
				jsWant: []tok{{Keyword, "const"}, {Tag, "<%="}, {Constant, "@item"}, {Tag, "%>"}},
				cssLn:  4,
				cssWnt: []tok{{Key, "color"}, {Tag, "<%="}, {Constant, "@color"}, {Tag, "%>"}},
			},
			{
				name: "jinja script and style",
				lang: jinjaLang,
				lines: []string{
					`<script>`,
					`const ok = {{ flag | default(true) }};`,
					`</script>`,
					`<style>`,
					`{% if dark %}.bg { color: #000; }{% endif %}`,
					`</style>`,
				},
				jsLn:   1,
				jsWant: []tok{{Keyword, "const"}, {Tag, "{{"}, {Boolean, "true"}, {Tag, "}}"}},
				cssLn:  4,
				cssWnt: []tok{{Tag, "{%"}, {Keyword, "if"}, {Key, "color"}, {Constant, "#000"}, {Keyword, "endif"}},
			},
			{
				name: "php script and style",
				lang: phpPageLang,
				lines: []string{
					`<script>`,
					`const user = <?= $name ?>;`,
					`</script>`,
					`<style>`,
					`.card { width: <?php echo 100; ?>px; }`,
					`</style>`,
				},
				jsLn:   1,
				jsWant: []tok{{Keyword, "const"}, {Tag, "<?="}, {Constant, "$name"}, {Tag, "?>"}},
				cssLn:  4,
				cssWnt: []tok{{Key, "width"}, {Tag, "<?php"}, {Keyword, "echo"}, {Number, "100"}, {Tag, "?>"}},
			},
		} {
			got, b := round6Scan(t, tc.lang, tc.lines)
			round6AssertCleanEOF(t, tc.name, b)
			for _, w := range tc.jsWant {
				if !hasTok(got[tc.jsLn], w) {
					t.Errorf("%s script line missing %v: got %v", tc.name, w, got[tc.jsLn])
				}
			}
			for _, w := range tc.cssWnt {
				if !hasTok(got[tc.cssLn], w) {
					t.Errorf("%s style line missing %v: got %v", tc.name, w, got[tc.cssLn])
				}
			}
		}
	})

	t.Run("2-level sparse page table memory for distant hunks", func(t *testing.T) {
		b := NewIndexBuilder(goLang)
		line10 := "func early() int { return 10 }"
		line200k := "func late() int { return 200000 }"
		b.Add(line10, 10)
		b.Add(line200k, 200000)
		idx := b.Build()

		if got := idx.Bytes(); got >= 16*1024 {
			t.Fatalf("sparse index Bytes() = %d, want < %d", got, 16*1024)
		}
		if got := spansOf(idx.Line(10), line10); !hasTok(got, tok{Keyword, "func"}) || !hasTok(got, tok{Number, "10"}) {
			t.Fatalf("line 10 = %v", got)
		}
		if got := spansOf(idx.Line(200000), line200k); !hasTok(got, tok{Keyword, "func"}) || !hasTok(got, tok{Number, "200000"}) {
			t.Fatalf("line 200000 = %v", got)
		}
		if idx.Line(100000) != nil || idx.Line(11) != nil {
			t.Fatal("unrecorded lines in sparse gap must return nil")
		}
	})

	t.Run("Cursor checkpoints across comments raw strings heredocs and 2-level embeds", func(t *testing.T) {
		checkResume := func(t *testing.T, label string, lang *Language, lines []string, splitAt int) {
			t.Helper()
			// Continuous scan.
			full := NewIndexBuilderCap(lang, len(lines))
			for i, ln := range lines {
				full.Add(ln, i+1)
			}
			fullIdx := full.Build()

			// Prefix scan up to splitAt, snapshot cursors, resume in a fresh IndexBuilder.
			part1 := NewIndexBuilder(lang)
			for i := 0; i < splitAt; i++ {
				part1.Add(lines[i], i+1)
			}
			cur := part1.Cursor()
			if cur.Equal(Cursor{}) {
				t.Fatalf("%s: expected non-zero cursor mid-construct at split line %d", label, splitAt)
			}

			part2 := NewIndexBuilder(lang)
			part2.SetCursor(cur)
			if !part2.Cursor().Equal(cur) {
				t.Fatalf("%s: restored cursor does not equal saved cursor", label)
			}
			for i := splitAt; i < len(lines); i++ {
				part2.Add(lines[i], i+1)
			}
			part2Idx := part2.Build()

			for i := splitAt; i < len(lines); i++ {
				want := spansOf(fullIdx.Line(i+1), lines[i])
				got := spansOf(part2Idx.Line(i+1), lines[i])
				if !equalTokens(got, want) {
					t.Fatalf("%s line %d mismatch after Cursor resume:\n got  %v\n want %v", label, i+1, got, want)
				}
			}
		}

		// 1. Multiline block comment.
		checkResume(t, "multiline comment", goLang, []string{
			"/* start comment",
			"middle line",
			"end */ x := 1",
		}, 1)

		// 2. C++ raw string delimiter R"TAG(...)TAG".
		checkResume(t, "cpp raw delim", cppLang, []string{
			`const char* s = R"TAG(line 1`,
			`not closed )OTHER" here`,
			`closed )TAG";`,
			`int after = 9;`,
		}, 1)

		// 3. Shell heredoc.
		checkResume(t, "shell heredoc", shellLang, []string{
			`cat <<EOF`,
			`hello $USER`,
			`EOF`,
			`echo done`,
		}, 1)
	})

	t.Run("SetMaxLineBytes and zero-emit Skip methods", func(t *testing.T) {
		// 20 KiB line opening a block comment under SetMaxLineBytes(2048).
		longLine := "x := 1; /* " + strings.Repeat("a", 20*1024)
		nextLine := "still in comment */ y := 2"

		b := NewIndexBuilder(goLang)
		b.SetMaxLineBytes(2048)
		b.Add(longLine, 1)
		if len(b.buf) != 0 {
			t.Fatalf("oversized line left len(b.buf) = %d, want 0", len(b.buf))
		}
		b.Add(nextLine, 2)
		idx := b.Build()
		if idx.Line(1) != nil {
			t.Fatalf("oversized line 1 stored %d tokens, want nil", len(idx.Line(1)))
		}
		got2 := spansOf(idx.Line(2), nextLine)
		if !equalTokens(got2, []tok{
			{Comment, "still in comment */"},
			{Operator, ":="},
			{Number, "2"},
		}) {
			t.Fatalf("line 2 after oversized opener = %v", got2)
		}

		// Zero-emit Skip advances state while leaving len(b.s.buf) == 0.
		sb := NewIndexBuilder(goLang)
		sb.Skip("/* shared comment")
		if len(sb.s.buf) != 0 {
			t.Fatalf("Skip left len(sb.s.buf) = %d, want 0", len(sb.s.buf))
		}
		sb.Skip("still open")
		sb.Skip("closes on later */")
		probe := "x := 1"
		sb.Add(probe, 10)
		sidx := sb.Build()
		if got := spansOf(sidx.Line(10), probe); !equalTokens(got, []tok{{Operator, ":="}, {Number, "1"}}) {
			t.Fatalf("after closed Skip = %v, want code tokens", got)
		}
	})

	t.Run("SeedMidFile for PHP and Astro", func(t *testing.T) {
		// .php starting at line 50 with firstLine = "<?php" highlights PHP code.
		bPHP := NewIndexBuilder(phpPageLang)
		bPHP.SeedMidFile("<?php", 50)
		phpLine := `$x = 1; echo "hi";`
		bPHP.Add(phpLine, 50)
		idxPHP := bPHP.Build()
		if got := spansOf(idxPHP.Line(50), phpLine); !hasTok(got, tok{Constant, "$x"}) || !hasTok(got, tok{Keyword, "echo"}) || !hasTok(got, tok{String, `"hi"`}) {
			t.Fatalf("SeedMidFile PHP open side = %v", got)
		}

		bPHPClosed := NewIndexBuilder(phpPageLang)
		bPHPClosed.SeedMidFile("<?php echo 1; ?>", 50)
		bPHPClosed.Add(phpLine, 50)
		idxPHPClosed := bPHPClosed.Build()
		if got := spansOf(idxPHPClosed.Line(50), phpLine); hasTok(got, tok{Keyword, "echo"}) {
			t.Fatalf("SeedMidFile closed PHP on line 1 wrongly entered PHP mode: %v", got)
		}

		// .astro starting at line 20 with `---` must NOT open frontmatter.
		bAstro := NewIndexBuilder(astroLang)
		bAstro.SeedMidFile("---", 20)
		bAstro.Add("---", 20)
		bAstro.Add("<p>hi</p>", 21)
		idxAstro := bAstro.Build()
		if got := spansOf(idxAstro.Line(21), "<p>hi</p>"); !hasTok(got, tok{Tag, "p"}) {
			t.Fatalf("SeedMidFile Astro --- wrongly opened frontmatter: line 21 = %v", got)
		}
	})
}
