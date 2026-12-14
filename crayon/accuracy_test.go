package crayon

import (
	"strings"
	"testing"

	"samouly.fun/twig/crayon/internal/slab"
)

// TestJSXNestedAndInExpr verifies nested JSX elements, JSX inside {expressions},
// JSX inside tag attribute expressions, return <div />, TS generic JSX tags,
// and multiline comments/template literals inside JSX expressions.
func TestJSXNestedAndInExpr(t *testing.T) {
	t.Run("nested elements preserve parent children mode", func(t *testing.T) {
		got := jsxLines(t, []string{
			"return (",
			"  <div>",
			"    <span>hi</span>",
			"    const notKeyword",
			"  </div>",
			");",
		})
		// Line 4 is plain JSX text inside <div>, NOT JavaScript: "const" must
		// not be highlighted as a Keyword after </span> closes.
		if len(got[3]) != 0 {
			t.Fatalf("text after inner closing tag = %v, want plain JSX text", got[3])
		}
		if !equalTokens(got[4], []tok{{Tag, "div"}}) {
			t.Fatalf("outer closing tag = %v", got[4])
		}
	})

	t.Run("self-closing inner element keeps parent children mode", func(t *testing.T) {
		got := jsxLines(t, []string{
			"const el = <div><img />return plain</div>;",
		})
		want := []tok{{Keyword, "const"}, {Operator, "="}, {Tag, "div"}, {Tag, "img"}, {Tag, "div"}, {Punct, ";"}}
		if !equalTokens(got[0], want) {
			t.Fatalf("tokens = %v, want %v", got[0], want)
		}
	})

	t.Run("jsx nested inside expression and attribute", func(t *testing.T) {
		got := jsxLines(t, []string{
			`const el = <div>{items.map(x => <li key={x}>{ok && <b>{x}</b>}</li>)}</div>;`,
		})
		want := []tok{
			{Keyword, "const"},
			{Operator, "="},
			{Tag, "div"},
			{Punct, "{"},
			{Punct, "."},
			{Function, "map"},
			{Punct, "("},
			{Operator, "=>"},
			{Tag, "li"},
			{Key, "key"},
			{Operator, "="},
			{Punct, "{"},
			{Punct, "}"},
			{Punct, "{"},
			{Operator, "&&"},
			{Tag, "b"},
			{Punct, "{"},
			{Punct, "}"},
			{Tag, "b"},
			{Punct, "}"},
			{Tag, "li"},
			{Punct, ")"},
			{Punct, "}"},
			{Tag, "div"},
			{Punct, ";"},
		}
		if !equalTokens(got[0], want) {
			t.Fatalf("tokens = %v, want %v", got[0], want)
		}
	})

	t.Run("jsx inside attribute expression", func(t *testing.T) {
		got := jsxLines(t, []string{
			`const m = <Modal footer={<Button label="ok" />} />;`,
		})
		want := []tok{
			{Keyword, "const"},
			{Operator, "="},
			{Tag, "Modal"},
			{Key, "footer"},
			{Operator, "="},
			{Punct, "{"},
			{Tag, "Button"},
			{Key, "label"},
			{Operator, "="},
			{String, `"ok"`},
			{Punct, "}"},
			{Punct, ";"},
		}
		if !equalTokens(got[0], want) {
			t.Fatalf("tokens = %v, want %v", got[0], want)
		}
	})

	t.Run("multiline comment inside jsx expression preserves jsx state", func(t *testing.T) {
		got := jsxLines(t, []string{
			"return (",
			"  <div>{",
			"    /* open",
			"       close */",
			"    count",
			"  }const stillText</div>",
			");",
		})
		if !equalTokens(got[2], []tok{{Comment, "/* open"}}) {
			t.Fatalf("line 3 = %v", got[2])
		}
		if !equalTokens(got[3], []tok{{Comment, "       close */"}}) {
			t.Fatalf("line 4 = %v", got[3])
		}
		if !equalTokens(got[5], []tok{{Punct, "}"}, {Tag, "div"}}) {
			t.Fatalf("line 6 = %v, want plain JSX text after }", got[5])
		}
	})

	t.Run("return keyword opens jsx and regex", func(t *testing.T) {
		got := jsxLines(t, []string{
			"return <div />;",
		})
		want := []tok{{Keyword, "return"}, {Tag, "div"}, {Punct, ";"}}
		if !equalTokens(got[0], want) {
			t.Fatalf("tokens = %v, want %v", got[0], want)
		}
		reGot, _ := javascriptLang.line(nil, "return /foo/g;", 0)
		if words := tokens("return /foo/g;", reGot); !equalTokens(words, []tok{
			{Keyword, "return"}, {String, "/foo/g"}, {Punct, ";"},
		}) {
			t.Fatalf("regex after return = %v", words)
		}
	})

	t.Run("generic jsx component", func(t *testing.T) {
		got := jsxLines(t, []string{
			`const x = <List<Item> count={1} />;`,
		})
		want := []tok{
			{Keyword, "const"},
			{Operator, "="},
			{Tag, "List"},
			{Operator, "<"},
			{Type, "Item"},
			{Operator, ">"},
			{Key, "count"},
			{Operator, "="},
			{Punct, "{"},
			{Number, "1"},
			{Punct, "}"},
			{Punct, ";"},
		}
		if !equalTokens(got[0], want) {
			t.Fatalf("tokens = %v, want %v", got[0], want)
		}
	})
}

// TestClassifyHeuristics checks shouted constants, non-ASCII identifiers,
// dot-aware Go/TS types vs field accesses, and ternary/case key suppression.
func TestClassifyHeuristics(t *testing.T) {
	cases := []struct {
		name string
		lang *Language
		src  string
		want []tok
	}{
		{
			name: "underscores and non-ascii lowercase are not constants",
			lang: goLang,
			src:  "__ := _1 + über + привет + MAX_LEN",
			want: []tok{
				{Operator, ":="},
				{Operator, "+"},
				{Operator, "+"},
				{Operator, "+"},
				{Constant, "MAX_LEN"},
			},
		},
		{
			name: "go exported fields are plain not types",
			lang: goLang,
			src:  "if m.Width > f.Additions { return m.Source }",
			want: []tok{
				{Keyword, "if"},
				{Punct, "."},
				{Operator, ">"},
				{Punct, "."},
				{Punct, "{"},
				{Keyword, "return"},
				{Punct, "."},
				{Punct, "}"},
			},
		},
		{
			name: "go package-qualified types stay types",
			lang: goLang,
			src:  "func h(w http.ResponseWriter, r *http.Request) []diff.Line { return diff.File{} }",
			want: []tok{
				{Keyword, "func"},
				{Function, "h"},
				{Punct, "("},
				{Punct, "."},
				{Type, "ResponseWriter"},
				{Punct, ","},
				{Operator, "*"},
				{Punct, "."},
				{Type, "Request"},
				{Punct, ")"},
				{Punct, "["},
				{Punct, "]"},
				{Punct, "."},
				{Type, "Line"},
				{Punct, "{"},
				{Keyword, "return"},
				{Punct, "."},
				{Type, "File"},
				{Punct, "{"},
				{Punct, "}"},
				{Punct, "}"},
			},
		},
		{
			name: "chained call field access is plain",
			lang: goLang,
			src:  "x := foo().Bar",
			want: []tok{
				{Operator, ":="},
				{Function, "foo"},
				{Punct, "("},
				{Punct, ")"},
				{Punct, "."},
			},
		},
		{
			name: "js ternary and case labels are not keys",
			lang: typescriptLang,
			src:  "const x = ok ? foo : bar; case Foo: const o = { k: 1 };",
			want: []tok{
				{Keyword, "const"},
				{Operator, "="},
				{Operator, "?"},
				{Operator, ":"},
				{Punct, ";"},
				{Keyword, "case"},
				{Type, "Foo"},
				{Operator, ":"},
				{Keyword, "const"},
				{Operator, "="},
				{Punct, "{"},
				{Key, "k"},
				{Operator, ":"},
				{Number, "1"},
				{Punct, "}"},
				{Punct, ";"},
			},
		},
		{
			name: "ts optional chaining and nullish do not poison keys",
			lang: typescriptLang,
			src:  "const x = a?.b ?? { k: 1 };",
			want: []tok{
				{Keyword, "const"},
				{Operator, "="},
				{Operator, "?"},
				{Punct, "."},
				{Operator, "??"},
				{Punct, "{"},
				{Key, "k"},
				{Operator, ":"},
				{Number, "1"},
				{Punct, "}"},
				{Punct, ";"},
			},
		},
		{
			name: "python hash comment without leading space",
			lang: pythonLang,
			src:  "x = 1#comment",
			want: []tok{
				{Operator, "="},
				{Number, "1"},
				{Comment, "#comment"},
			},
		},
		{
			name: "shell single quote is strictly raw",
			lang: shellLang,
			src:  `echo 'C:\path\' && echo ok`,
			want: []tok{
				{Function, "echo"},
				{String, `'C:\path\'`},
				{Operator, "&&"},
				{Function, "echo"},
			},
		},
		{
			name: "shell hash after word stays word, after semicolon is comment",
			lang: shellLang,
			src:  `echo a#b;#note`,
			want: []tok{
				{Function, "echo"},
				{Punct, ";"},
				{Comment, "#note"},
			},
		},
		{
			name: "numeric suffixes and strict binary octal",
			lang: rustLang,
			src:  "let a = 100u64 + 3.14f32 + 0b1010 + 0o755;",
			want: []tok{
				{Keyword, "let"},
				{Operator, "="},
				{Number, "100u64"},
				{Operator, "+"},
				{Number, "3.14f32"},
				{Operator, "+"},
				{Number, "0b1010"},
				{Operator, "+"},
				{Number, "0o755"},
				{Punct, ";"},
			},
		},
		{
			name: "c and cpp booleans are Boolean class",
			lang: cppLang,
			src:  "bool ok = true && false;",
			want: []tok{
				{Type, "bool"},
				{Operator, "="},
				{Boolean, "true"},
				{Operator, "&&"},
				{Boolean, "false"},
				{Punct, ";"},
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, _ := c.lang.line(nil, c.src, 0)
			if words := tokens(c.src, got); !equalTokens(words, c.want) {
				t.Fatalf("tokens = %v, want %v", words, c.want)
			}
		})
	}
}

// TestInterpolationsAndRawFormats checks string interpolation, Python raw/f
// strings, C# 4-quote raw strings, D /+ +/, Lua --[==[, LaTeX \commands,
// Objective-C @directives, decorators, Svelte blocks, inline <?php ?>, YAML
// block scalars, Dockerfile, and Makefile.
func TestInterpolationsAndRawFormats(t *testing.T) {
	cases := []struct {
		name string
		lang *Language
		src  string
		want []tok
	}{
		{
			name: "python raw string keeps backslash literal",
			lang: pythonLang,
			src:  `p = r"\n\d+"`,
			want: []tok{{Operator, "="}, {String, `r"\n\d+"`}},
		},
		{
			name: "python f-string with format spec and escaped braces",
			lang: pythonLang,
			src:  `s = f"hi {x + 1:.2f} {{ok}}"`,
			want: []tok{
				{Operator, "="},
				{String, `f"hi `},
				{Punct, "{"},
				{Operator, "+"},
				{Number, "1"},
				{Escape, ":.2f"},
				{Punct, "}"},
				{String, " "},
				{Escape, "{{"},
				{String, "ok"},
				{Escape, "}}"},
				{String, `"`},
			},
		},
		{
			name: "python decorator",
			lang: pythonLang,
			src:  "@dataclass",
			want: []tok{{Tag, "@dataclass"}},
		},
		{
			name: "ruby interpolation",
			lang: rubyLang,
			src:  `s = "hi #{count + 1}"`,
			want: []tok{
				{Operator, "="},
				{String, `"hi `},
				{Punct, "#{"},
				{Operator, "+"},
				{Number, "1"},
				{Punct, "}"},
				{String, `"`},
			},
		},
		{
			name: "swift interpolation",
			lang: swiftLang,
			src:  `let s = "n=\(count + 1)"`,
			want: []tok{
				{Keyword, "let"},
				{Operator, "="},
				{String, `"n=`},
				{Punct, `\(`},
				{Operator, "+"},
				{Number, "1"},
				{Punct, ")"},
				{String, `"`},
			},
		},
		{
			name: "shell braced variable and command sub in double quotes",
			lang: shellLang,
			src:  `echo "${HOME} $(date)"`,
			want: []tok{
				{Function, "echo"},
				{String, `"`},
				{Punct, "${"},
				{Constant, "HOME"},
				{Punct, "}"},
				{String, " "},
				{Punct, "$("},
				{Punct, ")"},
				{String, `"`},
			},
		},
		{
			name: "csharp 4-quote raw string containing triple quotes",
			lang: csharpLang,
			src:  `var s = """"a """ b"""";`,
			want: []tok{
				{Keyword, "var"},
				{Operator, "="},
				{String, `""""a """ b""""`},
				{Punct, ";"},
			},
		},
		{
			name: "d nested slash-plus comment",
			lang: dLang,
			src:  "int x = /+ outer /+ inner +/ still +/ 1;",
			want: []tok{
				{Type, "int"},
				{Operator, "="},
				{Comment, "/+ outer /+ inner +/ still +/"},
				{Number, "1"},
				{Punct, ";"},
			},
		},
		{
			name: "lua levelled block comment",
			lang: luaLang,
			src:  "local x = --[==[ a ]] b ]==] 1",
			want: []tok{
				{Keyword, "local"},
				{Operator, "="},
				{Comment, "--[==[ a ]] b ]==]"},
				{Number, "1"},
			},
		},
		{
			name: "latex commands and percent comment",
			lang: latexLang,
			src:  `\section{Intro} \% % note`,
			want: []tok{
				{Function, `\section`},
				{Punct, "{"},
				{Punct, "}"},
				{Escape, `\%`},
				{Comment, "% note"},
			},
		},
		{
			name: "objc at-directive and nsstring",
			lang: objcLang,
			src:  `@interface Foo : NSObject; NSString *s = @"hi";`,
			want: []tok{
				{Keyword, "@interface"},
				{Type, "Foo"},
				{Operator, ":"},
				{Type, "NSObject"},
				{Punct, ";"},
				{Type, "NSString"},
				{Operator, "*"},
				{Operator, "="},
				{String, `@"hi"`},
				{Punct, ";"},
			},
		},
		{
			name: "svelte control blocks",
			lang: svelteLang,
			src:  `{#if count > 0}<p>{@html raw}</p>{/if}`,
			want: []tok{
				{Punct, "{"},
				{Keyword, "#if"},
				{Operator, ">"},
				{Number, "0"},
				{Punct, "}"},
				{Tag, "p"},
				{Punct, "{"},
				{Keyword, "@html"},
				{Punct, "}"},
				{Tag, "p"},
				{Punct, "{"},
				{Keyword, "/if"},
				{Punct, "}"},
			},
		},
		{
			name: "dockerfile keywords and vars",
			lang: dockerfileLang,
			src:  `FROM golang:1.27 AS builder`,
			want: []tok{
				{Keyword, "FROM"},
				{Operator, ":"},
				{Number, "1.27"},
				{Keyword, "AS"},
			},
		},
		{
			name: "makefile target key and var",
			lang: makefileLang,
			src:  `build: $(SRC)`,
			want: []tok{
				{Function, "build"},
				{Operator, ":"},
				{Punct, "$("},
				{Constant, "SRC"},
				{Punct, ")"},
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, _ := c.lang.line(nil, c.src, 0)
			if words := tokens(c.src, got); !equalTokens(words, c.want) {
				t.Fatalf("tokens = %v, want %v", words, c.want)
			}
		})
	}
}

// TestSingleLinePHPEmbed verifies that a single-line <?php ... ?> island
// highlights its PHP interior instead of falling back to HTML.
func TestSingleLinePHPEmbed(t *testing.T) {
	lines := []string{`<p><?php echo $name; ?></p>`}
	idx := indexLines(t, Detect("page.php", ""), lines)
	want := []tok{
		{Tag, "p"},
		{Tag, "<?php"},
		{Keyword, "echo"},
		{Constant, "$name"},
		{Punct, ";"},
		{Tag, "?>"},
		{Tag, "p"},
	}
	if got := spansOf(idx.Line(1), lines[0]); !equalTokens(got, want) {
		t.Fatalf("single-line php = %v, want %v", got, want)
	}
}

// TestYAMLBlockScalar verifies | / >- indented block scalars stay String across
// indented and blank lines and close cleanly upon dedent.
func TestYAMLBlockScalar(t *testing.T) {
	lines := []string{
		"steps:",
		"  - run: |-",
		"      echo hi",
		"",
		"      # inside scalar",
		"  next: true",
	}
	var st scanState
	var buf []Span
	var got [][]tok
	for _, l := range lines {
		buf, st = yamlLang.line(buf[:0], l, st)
		got = append(got, tokens(l, buf))
	}
	if st != 0 {
		t.Fatalf("state still open after dedent: %d", st)
	}
	if !equalTokens(got[1], []tok{{Operator, "-"}, {Key, "run"}, {Operator, ":"}, {Keyword, "|"}, {Keyword, "-"}}) {
		t.Fatalf("header = %v", got[1])
	}
	if !equalTokens(got[2], []tok{{String, "echo hi"}}) {
		t.Fatalf("body 1 = %v", got[2])
	}
	if !equalTokens(got[4], []tok{{String, "# inside scalar"}}) {
		t.Fatalf("body 2 = %v", got[4])
	}
	if !equalTokens(got[5], []tok{{Key, "next"}, {Operator, ":"}, {Boolean, "true"}}) {
		t.Fatalf("after dedent = %v", got[5])
	}
}

// TestNoAllocsUpgraded checks that dot-aware types, interpolations, and JSX
// allocate zero bytes per line after table initialization.
func TestNoAllocsUpgraded(t *testing.T) {
	cases := []struct {
		name string
		lang *Language
		src  string
	}{
		{"go dot-types", goLang, "func h(w http.ResponseWriter, r *http.Request) { _ = m.Width }"},
		{"js template interp", javascriptLang, "const msg = `count=${items.length + 1}`;"},
		{"python f-string", pythonLang, `s = f"hi {x + 1:.2f} {{ok}}"`},
		{"tsx nested jsx", typescriptJSX, `const el = <div>{items.map(x => <li key={x}>{x}</li>)}</div>;`},
		{"rust macros lifetimes", rustLang, `#[derive(Debug)] fn f<'a>(s: &'a str) { println!("{s}"); }`},
		{"css modern", cssLang, `@media (min-width: 768px) { color: #ff00aa; gap: var(--gap); }`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			buf := make([]Span, 0, 64)
			// Warm up sync.Once table prep before measuring allocations.
			buf, _ = c.lang.line(buf[:0], c.src, 0)
			if n := testing.AllocsPerRun(100, func() {
				var s scanState
				buf, s = c.lang.line(buf[:0], c.src, 0)
				_ = s
			}); n != 0 {
				t.Fatalf("%v allocs/line, want 0", n)
			}
		})
	}
}

// TestDeepAuditFixes verifies markup, embedding, escape, interpolation,
// type-hint, and keyword edge cases across multiple languages.
func TestDeepAuditFixes(t *testing.T) {
	t.Run("html bare less-than, doctype, and cdata", func(t *testing.T) {
		got, st := htmlLang.line(nil, `<!DOCTYPE html><p>if a < b</p>`, 0)
		if st != 0 {
			t.Fatalf("state = %d, want 0", st)
		}
		want := []tok{
			{Keyword, "<!DOCTYPE"},
			{Key, "html"},
			{Tag, "p"},
			{Operator, "<"},
			{Tag, "p"},
		}
		if words := tokens(`<!DOCTYPE html><p>if a < b</p>`, got); !equalTokens(words, want) {
			t.Fatalf("tokens = %v, want %v", words, want)
		}
		// Multiline CDATA stays String across lines and closes cleanly on ]]>.
		cdataLines := []string{"<![CDATA[hello", "<notATag>]]><p>ok</p>"}
		var cst scanState
		var cbuf []Span
		cbuf, cst = xmlLang.line(cbuf[:0], cdataLines[0], cst)
		if !equalTokens(tokens(cdataLines[0], cbuf), []tok{{Keyword, "<![CDATA["}, {String, "hello"}}) {
			t.Fatalf("cdata open = %v", tokens(cdataLines[0], cbuf))
		}
		cbuf, cst = xmlLang.line(cbuf[:0], cdataLines[1], cst)
		if cst != 0 {
			t.Fatalf("cdata state after close = %d", cst)
		}
		if !equalTokens(tokens(cdataLines[1], cbuf), []tok{{String, "<notATag>"}, {Punct, "]]>"}, {Tag, "p"}, {Tag, "p"}}) {
			t.Fatalf("cdata close = %v", tokens(cdataLines[1], cbuf))
		}
	})

	t.Run("shell nested command sub quotes and apostrophe in brace expansion", func(t *testing.T) {
		src1 := `echo "$(echo "nested")"`
		got1, _ := shellLang.line(nil, src1, 0)
		want1 := []tok{
			{Function, "echo"},
			{String, `"`},
			{Punct, "$("},
			{Function, "echo"},
			{String, `"nested"`},
			{Punct, ")"},
			{String, `"`},
		}
		if words := tokens(src1, got1); !equalTokens(words, want1) {
			t.Fatalf("nested cmdsub = %v, want %v", words, want1)
		}
		src2 := `echo "${VAR:-don't}"`
		got2, _ := shellLang.line(nil, src2, 0)
		want2 := []tok{
			{String, `"`},
			{Punct, "${"},
			{Constant, "VAR"},
			{Operator, ":-"},
			{String, `'t`},
			{Punct, "}"},
			{String, `"`},
		}
		// Even with an unmatched apostrophe inside ${...}, the brace closes and
		// VAR is still highlighted as Constant rather than swallowing the line.
		words2 := tokens(src2, got2)
		if len(words2) < 5 || words2[2] != (tok{Punct, "${"}) || words2[3] != (tok{Constant, "VAR"}) || words2[len(words2)-2] != (tok{Punct, "}"}) {
			t.Fatalf("apostrophe in brace expansion = %v (example %v)", words2, want2)
		}
	})

	t.Run("csharp verbatim nested quotes and multi-dollar raw interpolation", func(t *testing.T) {
		src1 := `var s = $@"hi {ok ? "yes" : "no"}";`
		got1, _ := csharpLang.line(nil, src1, 0)
		want1 := []tok{
			{Keyword, "var"},
			{Operator, "="},
			{String, `$@"hi `},
			{Punct, "{"},
			{Operator, "?"},
			{String, `"yes"`},
			{Operator, ":"},
			{String, `"no"`},
			{Punct, "}"},
			{String, `"`},
			{Punct, ";"},
		}
		if words := tokens(src1, got1); !equalTokens(words, want1) {
			t.Fatalf("csharp verbatim = %v, want %v", words, want1)
		}

		src2 := `var j = $$"""{"a": {{x + 1}}}""";`
		got2, _ := csharpLang.line(nil, src2, 0)
		want2 := []tok{
			{Keyword, "var"},
			{Operator, "="},
			{String, `$$"""{"a": `},
			{Punct, "{{"},
			{Operator, "+"},
			{Number, "1"},
			{Punct, "}}"},
			{String, `}"""`},
			{Punct, ";"},
		}
		if words := tokens(src2, got2); !equalTokens(words, want2) {
			t.Fatalf("csharp multi-dollar raw = %v, want %v", words, want2)
		}
	})

	t.Run("line comment preserves stateExpr for next-line regex and jsx", func(t *testing.T) {
		lines := []string{
			"const re = // trailing note",
			"  // full comment line",
			"  /foo/g;",
		}
		var st scanState
		var buf []Span
		for _, l := range lines[:2] {
			buf, st = javascriptLang.line(buf[:0], l, st)
		}
		buf, _ = javascriptLang.line(buf[:0], lines[2], st)
		if words := tokens(lines[2], buf); !equalTokens(words, []tok{{String, "/foo/g"}, {Punct, ";"}}) {
			t.Fatalf("regex after comments = %v", words)
		}
	})

	t.Run("jsx tag comments, multiline string attr, and arrow generic", func(t *testing.T) {
		lines := []string{
			`const el = <List<() => void>`,
			`  // comment inside tag`,
			`  /* block note */`,
			`  title="first`,
			`second"`,
			`  onClick={fn}`,
			`/>;`,
		}
		got := jsxLines(t, lines)
		if !equalTokens(got[0], []tok{
			{Keyword, "const"},
			{Operator, "="},
			{Tag, "List"},
			{Operator, "<"},
			{Punct, "("},
			{Punct, ")"},
			{Operator, "=>"},
			{Type, "void"},
			{Operator, ">"},
		}) {
			t.Fatalf("line 1 = %v", got[0])
		}
		if !equalTokens(got[1], []tok{{Comment, "// comment inside tag"}}) {
			t.Fatalf("line 2 = %v", got[1])
		}
		if !equalTokens(got[2], []tok{{Comment, "/* block note */"}}) {
			t.Fatalf("line 3 = %v", got[2])
		}
		if !equalTokens(got[3], []tok{{Key, "title"}, {Operator, "="}, {String, `"first`}}) {
			t.Fatalf("line 4 = %v", got[3])
		}
		if !equalTokens(got[4], []tok{{String, `second"`}}) {
			t.Fatalf("line 5 = %v", got[4])
		}
		if !equalTokens(got[5], []tok{{Key, "onClick"}, {Operator, "="}, {Punct, "{"}, {Punct, "}"}}) {
			t.Fatalf("line 6 = %v", got[5])
		}
	})

	t.Run("multiple inline embeds, short php echo, commented script, and quoted gt", func(t *testing.T) {
		lines := []string{
			`<p><?php echo $a; ?> <?= $b ?></p>`,
			`<!-- <script> -->`,
			`const notJS = 1`,
			`<script title="a>b">const x = 1</script><style>.a { color: #fff; }</style>`,
			`<script data-x="a/>b">`,
			`const y = 2`,
			`</script>`,
			`<script type="application/json">{"k": true}</script>`,
		}
		phpIdx := indexLines(t, Detect("page.php", ""), []string{lines[0]})
		phpWant := []tok{
			{Tag, "p"},
			{Tag, "<?php"},
			{Keyword, "echo"},
			{Constant, "$a"},
			{Punct, ";"},
			{Tag, "?>"},
			{Tag, "<?="},
			{Constant, "$b"},
			{Tag, "?>"},
			{Tag, "p"},
		}
		if got := spansOf(phpIdx.Line(1), lines[0]); !equalTokens(got, phpWant) {
			t.Fatalf("multi php = %v, want %v", got, phpWant)
		}

		htmlIdx := indexLines(t, Detect("page.html", ""), lines[1:])
		if got := spansOf(htmlIdx.Line(2), lines[2]); hasKeyword(got) {
			t.Fatalf("commented script leaked JS: %v", got)
		}
		if got := spansOf(htmlIdx.Line(3), lines[3]); !hasKeyword(got) {
			t.Fatalf("quoted > broke inline script/style: %v", got)
		}
		if got := spansOf(htmlIdx.Line(5), lines[5]); !hasKeyword(got) {
			t.Fatalf("quoted /> falsely marked script self-closing: %v", got)
		}
		if got := spansOf(htmlIdx.Line(7), lines[7]); !equalTokens(got, []tok{
			{Tag, "script"},
			{Key, "type"},
			{Operator, "="},
			{String, `"application/json"`},
			{Punct, "{"},
			{Key, `"k"`},
			{Operator, ":"},
			{Boolean, "true"},
			{Punct, "}"},
			{Tag, "script"},
		}) {
			t.Fatalf("json script = %v", got)
		}
	})

	t.Run("heredoc spaced opener, crlf closer, and markdown fence heredoc", func(t *testing.T) {
		got := heredocLines(t, shellLang, []string{
			"cat << EOF",
			"hi $USER",
			"EOF\r",
			"echo ok",
		})
		if !equalTokens(got[0], []tok{{Operator, "<<"}, {String, "EOF"}}) {
			t.Fatalf("spaced heredoc opener = %v", got[0])
		}
		if !equalTokens(got[1], []tok{{String, "hi "}, {Constant, "$USER"}}) {
			t.Fatalf("spaced heredoc body = %v", got[1])
		}
		if !equalTokens(got[2], []tok{{String, "EOF\r"}}) {
			t.Fatalf("crlf closer = %v", got[2])
		}
		if !equalTokens(got[3], []tok{{Function, "echo"}}) {
			t.Fatalf("line after crlf closer should be normal shell, got %v", got[3])
		}

		// Heredoc inside a Markdown bash code fence.
		md := []string{
			"```bash",
			"cat <<'EOF'",
			"if then fi",
			"EOF",
			"if true; then echo ok; fi",
			"```",
		}
		idx := indexLines(t, Detect("doc.md", ""), md)
		if line3 := spansOf(idx.Line(3), md[2]); !equalTokens(line3, []tok{{String, "if then fi"}}) {
			t.Fatalf("heredoc inside md fence = %v", line3)
		}
		if line5 := spansOf(idx.Line(5), md[4]); !hasKeyword(line5) {
			t.Fatalf("shell after heredoc in md fence = %v", line5)
		}
	})

	t.Run("markdown snake_case and bullets are not strings, emphasis works", func(t *testing.T) {
		src := "* list item with snake_case_var and 2 * 3 and **bold** and _em_"
		got, _ := markdownLang.line(nil, src, 0)
		want := []tok{
			{Operator, "*"},
			{Number, "2"},
			{Operator, "*"},
			{Number, "3"},
			{String, "**bold**"},
			{String, "_em_"},
		}
		if words := tokens(src, got); !equalTokens(words, want) {
			t.Fatalf("markdown = %v, want %v", words, want)
		}
	})

	t.Run("clojure lisp crystal powershell cmake keywords", func(t *testing.T) {
		gotClj, _ := clojureLang.line(nil, `(if-let [x 1] (set! a 2))`, 0)
		if words := tokens(`(if-let [x 1] (set! a 2))`, gotClj); !equalTokens(words, []tok{
			{Punct, "("},
			{Keyword, "if-let"},
			{Punct, "["},
			{Number, "1"},
			{Punct, "]"},
			{Punct, "("},
			{Keyword, "set!"},
			{Number, "2"},
			{Punct, ")"},
			{Punct, ")"},
		}) {
			t.Fatalf("clojure = %v", words)
		}
		gotLisp, _ := lispLang.line(nil, `(let* ((x 1)) (return-from f x))`, 0)
		if words := tokens(`(let* ((x 1)) (return-from f x))`, gotLisp); !equalTokens(words, []tok{
			{Punct, "("},
			{Keyword, "let*"},
			{Punct, "("},
			{Punct, "("},
			{Number, "1"},
			{Punct, ")"},
			{Punct, ")"},
			{Punct, "("},
			{Keyword, "return-from"},
			{Punct, ")"},
			{Punct, ")"},
		}) {
			t.Fatalf("lisp = %v", words)
		}
		gotCr, _ := crystalLang.line(nil, `x.as?(Int32)`, 0)
		if words := tokens(`x.as?(Int32)`, gotCr); !equalTokens(words, []tok{
			{Punct, "."}, {Keyword, "as?"}, {Punct, "("}, {Type, "Int32"}, {Punct, ")"},
		}) {
			t.Fatalf("crystal = %v", words)
		}
		gotPS, _ := powershellLang.line(nil, `$ok = $true; $no = $false; $x = $null`, 0)
		if words := tokens(`$ok = $true; $no = $false; $x = $null`, gotPS); !equalTokens(words, []tok{
			{Constant, "$ok"},
			{Operator, "="},
			{Boolean, "$true"},
			{Punct, ";"},
			{Constant, "$no"},
			{Operator, "="},
			{Boolean, "$false"},
			{Punct, ";"},
			{Constant, "$x"},
			{Operator, "="},
			{Constant, "$null"},
		}) {
			t.Fatalf("powershell = %v", words)
		}
		if Detect("CMakeLists.txt", "") != cmakeLang {
			t.Fatalf("CMakeLists.txt detected as %v, want cmake", Detect("CMakeLists.txt", ""))
		}
	})

	t.Run("ternary object literal keys and go dot-type contexts", func(t *testing.T) {
		src := `const x = ok ? { foo: 1 } : { bar: 2 };`
		got, _ := typescriptLang.line(nil, src, 0)
		want := []tok{
			{Keyword, "const"},
			{Operator, "="},
			{Operator, "?"},
			{Punct, "{"},
			{Key, "foo"},
			{Operator, ":"},
			{Number, "1"},
			{Punct, "}"},
			{Operator, ":"},
			{Punct, "{"},
			{Key, "bar"},
			{Operator, ":"},
			{Number, "2"},
			{Punct, "}"},
			{Punct, ";"},
		}
		if words := tokens(src, got); !equalTokens(words, want) {
			t.Fatalf("ternary obj = %v, want %v", words, want)
		}

		goSrc := `type A = diff.File; func f(xs ...diff.Line, c chan<- diff.File) (diff.File, error) { _ = x.(diff.File) }`
		goGot, _ := goLang.line(nil, goSrc, 0)
		typeCount := 0
		for _, tk := range tokens(goSrc, goGot) {
			if tk.class == Type && (tk.text == "File" || tk.text == "Line") {
				typeCount++
			}
		}
		if typeCount != 5 {
			t.Fatalf("expected 5 Go dot-qualified types, got %d in %v", typeCount, tokens(goSrc, goGot))
		}
	})

	t.Run("full escape sequences, cpp digit separators, rust macros/attrs/c-strings, css, svelte, dotted decorators", func(t *testing.T) {
		escSrc := `s := "\x1b\u00a0\U0001F600\u{1F600}\033"`
		escGot, _ := goLang.line(nil, escSrc, 0)
		wantEsc := []tok{
			{Operator, ":="},
			{String, `"`},
			{Escape, `\x1b`},
			{Escape, `\u00a0`},
			{Escape, `\U0001F600`},
			{Escape, `\u{1F600}`},
			{Escape, `\033`},
			{String, `"`},
		}
		if words := tokens(escSrc, escGot); !equalTokens(words, wantEsc) {
			t.Fatalf("escapes = %v, want %v", words, wantEsc)
		}

		cppSrc := `int n = 1'000'000 + 0xDEAD'BEEF;`
		cppGot, _ := cppLang.line(nil, cppSrc, 0)
		if words := tokens(cppSrc, cppGot); !equalTokens(words, []tok{
			{Type, "int"}, {Operator, "="}, {Number, "1'000'000"}, {Operator, "+"}, {Number, "0xDEAD'BEEF"}, {Punct, ";"},
		}) {
			t.Fatalf("cpp digit sep = %v", words)
		}

		rsSrc := `#[derive(Debug)] fn f<'a>() { println!(b"a\n", c"hi", 'x'); }`
		rsGot, _ := rustLang.line(nil, rsSrc, 0)
		wantRs := []tok{
			{Tag, "#"},
			{Punct, "["},
			{Tag, "derive"},
			{Punct, "("},
			{Type, "Debug"},
			{Punct, ")"},
			{Punct, "]"},
			{Keyword, "fn"},
			{Function, "f"},
			{Operator, "<"},
			{Tag, "'a"},
			{Operator, ">"},
			{Punct, "("},
			{Punct, ")"},
			{Punct, "{"},
			{Function, "println!"},
			{Punct, "("},
			{String, `b"a`},
			{Escape, `\n`},
			{String, `"`},
			{Punct, ","},
			{String, `c"hi"`},
			{Punct, ","},
			{String, `'x'`},
			{Punct, ")"},
			{Punct, ";"},
			{Punct, "}"},
		}
		if words := tokens(rsSrc, rsGot); !equalTokens(words, wantRs) {
			t.Fatalf("rust = %v, want %v", words, wantRs)
		}

		cssSrc := `@media (min-width: 768px) { a:hover { color: #ff00aa; gap: 1.5rem; } }`
		cssGot, _ := cssLang.line(nil, cssSrc, 0)
		wantCSS := []tok{
			{Keyword, "@media"},
			{Punct, "("},
			{Key, "min-width"},
			{Operator, ":"},
			{Number, "768px"},
			{Punct, ")"},
			{Punct, "{"},
			{Tag, "a"},
			{Operator, ":"},
			{Tag, "hover"},
			{Punct, "{"},
			{Key, "color"},
			{Operator, ":"},
			{Constant, "#ff00aa"},
			{Punct, ";"},
			{Key, "gap"},
			{Operator, ":"},
			{Number, "1.5rem"},
			{Punct, ";"},
			{Punct, "}"},
			{Punct, "}"},
		}
		if words := tokens(cssSrc, cssGot); !equalTokens(words, wantCSS) {
			t.Fatalf("css = %v, want %v", words, wantCSS)
		}

		svSrc := `<button disabled={loading}>{count + 1}</button>`
		svGot, _ := svelteLang.line(nil, svSrc, 0)
		wantSv := []tok{
			{Tag, "button"},
			{Key, "disabled"},
			{Operator, "="},
			{Punct, "{"},
			{Punct, "}"},
			{Punct, "{"},
			{Operator, "+"},
			{Number, "1"},
			{Punct, "}"},
			{Tag, "button"},
		}
		if words := tokens(svSrc, svGot); !equalTokens(words, wantSv) {
			t.Fatalf("svelte = %v, want %v", words, wantSv)
		}

		pySrc := `@pytest.mark.parametrize("x", [1])`
		pyGot, _ := pythonLang.line(nil, pySrc, 0)
		if words := tokens(pySrc, pyGot); len(words) == 0 || words[0] != (tok{Tag, "@pytest.mark.parametrize"}) {
			t.Fatalf("dotted decorator = %v", words)
		}
	})

	t.Run("multiline string interpolation", func(t *testing.T) {
		lines := []string{
			"const s = `hi ${",
			"  items.map(x => x + 1)",
			"} end`;",
		}
		var st scanState
		var buf []Span
		var got [][]tok
		for _, l := range lines {
			buf, st = javascriptLang.line(buf[:0], l, st)
			got = append(got, tokens(l, buf))
		}
		if st&stateOpenMask != 0 {
			t.Fatalf("open string/interp state left after multiline interp: %d", st)
		}
		if !equalTokens(got[0], []tok{{Keyword, "const"}, {Operator, "="}, {String, "`hi "}, {Punct, "${"}}) {
			t.Fatalf("line 1 = %v", got[0])
		}
		if !equalTokens(got[1], []tok{{Punct, "."}, {Function, "map"}, {Punct, "("}, {Operator, "=>"}, {Operator, "+"}, {Number, "1"}, {Punct, ")"}}) {
			t.Fatalf("line 2 = %v", got[1])
		}
		if !equalTokens(got[2], []tok{{Punct, "}"}, {String, " end`"}, {Punct, ";"}}) {
			t.Fatalf("line 3 = %v", got[2])
		}
	})
}

// TestDeepAuditRound2 checks windowed sparse indexing, JSX generics, regex
// disambiguation, shell/template/markup edge cases, and multi-line constructs.
func TestDeepAuditRound2(t *testing.T) {
	t.Run("windowed index base anchoring stays tiny past 1M lines", func(t *testing.T) {
		b := NewIndexBuilderCap(goLang, 64)
		for ln := 1_000_000; ln < 1_000_064; ln++ {
			b.Add(`func f() { _ = "ok" }`, ln)
		}
		idx := b.Build()
		if idx.Bytes() > 16<<10 {
			t.Fatalf("windowed index at line 1,000,000 used %d bytes, want < 16 KiB", idx.Bytes())
		}
		if got := spansOf(idx.Line(1_000_000), `func f() { _ = "ok" }`); len(got) == 0 || got[0] != (tok{Keyword, "func"}) {
			t.Fatalf("line 1,000,000 tokens = %v", got)
		}
		if got := idx.Line(999_999); got != nil {
			t.Fatalf("line before base returned %v, want nil", got)
		}
	})

	t.Run("huge minified line caps tokens without losing end-of-line state", func(t *testing.T) {
		pad := strings.Repeat("a + ", 5000) // > 16383 bytes
		src := pad + "/* open comment"
		spans, st := goLang.line(nil, src, 0)
		if !st.inBlock() {
			t.Fatalf("expected open block comment state past slab.TokenMax, got %d", st)
		}
		for _, s := range spans {
			if s.Start > slab.TokenMax {
				t.Fatalf("emitted unindexed span past slab.TokenMax: %v", s)
			}
		}
	})

	t.Run("heredoc fd, arith parens, hyphenated word, backticks, php trailing, hcl", func(t *testing.T) {
		// Shell FD heredoc + hyphenated word + arithmetic parens before heredoc.
		shLines := []string{
			`if (( n > 0 )); then 0<<END-OF-FILE`,
			`hello $USER`,
			`END-OF-FILE`,
		}
		shGot := heredocLines(t, shellLang, shLines)
		if !equalTokens(shGot[1], []tok{{String, "hello "}, {Constant, "$USER"}}) {
			t.Fatalf("shell arith+fd+hyphen heredoc body = %v", shGot[1])
		}
		if !equalTokens(shGot[2], []tok{{String, "END-OF-FILE"}}) {
			t.Fatalf("shell hyphen heredoc closer = %v", shGot[2])
		}

		// Ruby backtick heredoc.
		rbLines := []string{"out = <<`CMD`", "echo hi", "CMD"}
		rbGot := heredocLines(t, rubyLang, rbLines)
		if !equalTokens(rbGot[1], []tok{{String, "echo hi"}}) || !equalTokens(rbGot[2], []tok{{String, "CMD"}}) {
			t.Fatalf("ruby backtick heredoc = %v", rbGot)
		}

		// PHP 7.3+ trailing expression + lowercase delimiter + closing ?> on closer line.
		phpLines := []string{
			`<?php $s = <<<end`,
			`hi $x`,
			`end . "!"; ?>`,
			`<p>after</p>`,
		}
		idx := indexLines(t, Detect("p.php", ""), phpLines)
		if got := spansOf(idx.Line(3), phpLines[2]); !equalTokens(got, []tok{
			{String, "end"}, {Punct, "."}, {String, `"!"`}, {Punct, ";"}, {Tag, "?>"},
		}) {
			t.Fatalf("php trailing closer = %v", got)
		}
		if got := spansOf(idx.Line(4), phpLines[3]); !equalTokens(got, []tok{{Tag, "p"}, {Tag, "p"}}) {
			t.Fatalf("html after php heredoc closer = %v", got)
		}

		// HCL heredoc $${ escape and literal \$ (not escaped).
		hclLines := []string{
			`s = <<EOF`,
			`lit $${not_interp} and \${var.x}`,
			`EOF`,
		}
		hclGot := heredocLines(t, hclLang, hclLines)
		hasEsc := false
		hasVar := false
		for _, tk := range hclGot[1] {
			if tk == (tok{Escape, "$${"}) {
				hasEsc = true
			}
			if tk == (tok{Punct, "${"}) {
				hasVar = true
			}
		}
		if !hasEsc || !hasVar {
			t.Fatalf("hcl heredoc escapes/interps = %v", hclGot[1])
		}
	})

	t.Run("multiline script tag, inline php in attr, markdown 6-backtick fence", func(t *testing.T) {
		vueLines := []string{
			`<script`,
			`  setup`,
			`  lang="ts"`,
			`>`,
			`interface User { id: number }`,
			`</script>`,
			`<script`,
			`  src="ext.js"`,
			`/>`,
			`<p>ok</p>`,
		}
		idx := indexLines(t, Detect("App.vue", ""), vueLines)
		if got := spansOf(idx.Line(5), vueLines[4]); len(got) == 0 || got[0] != (tok{Keyword, "interface"}) {
			t.Fatalf("multiline <script lang=ts> body = %v", got)
		}
		if got := spansOf(idx.Line(10), vueLines[9]); !equalTokens(got, []tok{{Tag, "p"}, {Tag, "p"}}) {
			t.Fatalf("html after multiline self-closing script = %v", got)
		}

		// Inline <?= ... ?> inside an open HTML attribute string.
		phpAttr := []string{`<a href="<?= $a ?>/<?= $b ?>" class="link">ok</a>`}
		idxPHP := indexLines(t, Detect("x.php", ""), phpAttr)
		gotAttr := spansOf(idxPHP.Line(1), phpAttr[0])
		hasA, hasB, hasClass := false, false, false
		for _, tk := range gotAttr {
			if tk == (tok{Constant, "$a"}) {
				hasA = true
			}
			if tk == (tok{Constant, "$b"}) {
				hasB = true
			}
			if tk == (tok{Key, "class"}) {
				hasClass = true
			}
		}
		if !hasA || !hasB || !hasClass {
			t.Fatalf("inline php inside html attr = %v", gotAttr)
		}

		// Markdown 6-backtick fence + inline triple-backtick code span + {lang} info tag.
		mdLines := []string{
			"``````python",
			"def f(): return 1",
			"```",
			"``````",
			"use ```inline code``` and ***bold italic*** and *a `b*c` d*",
		}
		idxMD := indexLines(t, Detect("README.md", ""), mdLines)
		if got := spansOf(idxMD.Line(2), mdLines[1]); len(got) == 0 || got[0] != (tok{Keyword, "def"}) {
			t.Fatalf("6-backtick fence body = %v", got)
		}
		if got := spansOf(idxMD.Line(5), mdLines[4]); !equalTokens(got, []tok{
			{String, "```inline code```"},
			{String, "***bold italic***"},
			{String, "*a `b*c` d*"},
		}) {
			t.Fatalf("markdown inline code & emphasis = %v", got)
		}

		// </scripting> does not close <script>, and data-type does not match type=.
		htmlLines := []string{
			`<script data-type="application/json">`,
			`const x = "</scripting>";`,
			`</script>`,
		}
		idxH := indexLines(t, Detect("a.html", ""), htmlLines)
		if got := spansOf(idxH.Line(2), htmlLines[1]); len(got) == 0 || got[0] != (tok{Keyword, "const"}) {
			t.Fatalf("script with data-type and </scripting> = %v", got)
		}
	})

	t.Run("html prose apostrophe, multiline attr stateTag, entities", func(t *testing.T) {
		lines := []string{
			`<p>don't stop &amp; &#x20;</p>`,
			`<a class="btn`,
			`primary" href="a&amp;b">go</a>`,
		}
		idx := indexLines(t, Detect("p.html", ""), lines)
		if got := spansOf(idx.Line(1), lines[0]); !equalTokens(got, []tok{
			{Tag, "p"}, {Escape, "&amp;"}, {Escape, "&#x20;"}, {Tag, "p"},
		}) {
			t.Fatalf("html prose apostrophe & entities = %v", got)
		}
		if got := spansOf(idx.Line(3), lines[2]); !equalTokens(got, []tok{
			{String, `primary"`}, {Key, "href"}, {Operator, "="}, {String, `"a`}, {Escape, "&amp;"}, {String, `b"`}, {Tag, "a"},
		}) {
			t.Fatalf("html multiline attr resume = %v", got)
		}
	})

	t.Run("jsx generics, regex after comment/postfix, jsx attr backslash, mustache nested", func(t *testing.T) {
		// TS 5.0 <const T> and default <T = string> are NOT JSX tags.
		got, _ := typescriptJSX.line(nil, `const f = <const T = string>(x: T) => x;`, 0)
		for _, tk := range tokens(`const f = <const T = string>(x: T) => x;`, got) {
			if tk.class == Tag {
				t.Fatalf("<const T = string> misread as JSX Tag: %v", tokens(`const f = <const T = string>(x: T) => x;`, got))
			}
		}
		// router.delete<User>() is a method call, not JSX.
		got, _ = typescriptJSX.line(nil, `router.delete<User>(id)`, 0)
		for _, tk := range tokens(`router.delete<User>(id)`, got) {
			if tk.class == Tag {
				t.Fatalf("router.delete<User>() misread as JSX Tag: %v", tokens(`router.delete<User>(id)`, got))
			}
		}
		// a++ / 2 + b / 3 is division, not a regex!
		got, _ = javascriptLang.line(nil, `const v = a++ / 2 + b / 3;`, 0)
		for _, tk := range tokens(`const v = a++ / 2 + b / 3;`, got) {
			if tk.class == String {
				t.Fatalf("postfix ++ followed by / misread as regex: %v", tokens(`const v = a++ / 2 + b / 3;`, got))
			}
		}
		// Inline block comment before regex + Ruby =~ /re/.
		got, _ = javascriptLang.line(nil, `return /* note */ /abc/g;`, 0)
		hasRe := false
		for _, tk := range tokens(`return /* note */ /abc/g;`, got) {
			if tk == (tok{String, "/abc/g"}) {
				hasRe = true
			}
		}
		if !hasRe {
			t.Fatalf("regex after inline block comment missed: %v", tokens(`return /* note */ /abc/g;`, got))
		}
		got, _ = rubyLang.line(nil, `s =~ /foo/`, 0)
		if !equalTokens(tokens(`s =~ /foo/`, got), []tok{{Operator, "=~"}, {String, "/foo/"}}) {
			t.Fatalf("ruby =~ regex = %v", tokens(`s =~ /foo/`, got))
		}
		// JSX attribute backslash is literal (<div title="C:\">).
		jsxAttrSrc := `return <div title="C:\" data-testid="box">hi</div>`
		got, st := javascriptLang.line(nil, jsxAttrSrc, 0)
		if st&(stateOpenMask|stateJSXMask) != 0 {
			t.Fatalf("jsx backslash attr left open state %d", st)
		}
		hasAttr := false
		for _, tk := range tokens(jsxAttrSrc, got) {
			if tk == (tok{Key, "data-testid"}) {
				hasAttr = true
			}
		}
		if !hasAttr {
			t.Fatalf("jsx backslash attr broke following attr: %v", tokens(jsxAttrSrc, got))
		}
		// Vue mustache with nested object literal & quoted "}}".
		vueLine := `<p>{{ { a: "}}" } }}</p>`
		got, _ = vueLang.line(nil, vueLine, 0)
		if !equalTokens(tokens(vueLine, got), []tok{
			{Tag, "p"}, {Punct, "{{"}, {Punct, "{"}, {Key, "a"}, {Operator, ":"}, {String, `"}}"`}, {Punct, "}"}, {Punct, "}}"}, {Tag, "p"},
		}) {
			t.Fatalf("nested vue mustache = %v", tokens(vueLine, got))
		}
	})

	t.Run("shell brace expansion, ansi-c, nix escape, powershell escape, php curly", func(t *testing.T) {
		// Shell "${#arr[@]}" and "${path##*/}" must not treat # as Comment.
		shSrc := `echo "${#arr[@]}" "${path##*/}" $'a\nb' --flag=1`
		shGot, _ := shellLang.line(nil, shSrc, 0)
		for _, tk := range tokens(shSrc, shGot) {
			if tk.class == Comment {
				t.Fatalf("shell parameter expansion coloured # as Comment: %v", tokens(shSrc, shGot))
			}
			if tk == (tok{Key, "flag"}) {
				t.Fatalf("CLI --flag=1 miscoloured as Key: %v", tokens(shSrc, shGot))
			}
		}
		// Nix ''\n escape.
		nixSrc := "''line1''\\nline2''"
		nixGot, st := nixLang.line(nil, nixSrc, 0)
		if st != 0 || !equalTokens(tokens(nixSrc, nixGot), []tok{
			{String, "''line1"}, {Escape, `''\n`}, {String, "line2''"},
		}) {
			t.Fatalf("nix escape = %v (st=%d)", tokens(nixSrc, nixGot), st)
		}
		// PowerShell backtick `0123 vs `u{1F600}.
		psSrc := "\"`0123`u{1F600}\""
		psGot, _ := powershellLang.line(nil, psSrc, 0)
		if !equalTokens(tokens(psSrc, psGot), []tok{
			{String, `"`}, {Escape, "`0"}, {String, "123"}, {Escape, "`u{1F600}"}, {String, `"`},
		}) {
			t.Fatalf("powershell escapes = %v", tokens(psSrc, psGot))
		}
		// PHP curly interpolation "{$obj->prop}".
		phpSrc := `"hi {$obj->prop}"`
		phpGot, _ := phpLang.line(nil, phpSrc, 0)
		if !equalTokens(tokens(phpSrc, phpGot), []tok{
			{String, `"hi `}, {Punct, "{"}, {Constant, "$obj"}, {Operator, "->"}, {Punct, "}"}, {String, `"`},
		}) {
			t.Fatalf("php curly interp = %v", tokens(phpSrc, phpGot))
		}
	})

	t.Run("printf verbs, rust format placeholders, and zero false positives", func(t *testing.T) {
		goSrc := `fmt.Sprintf("%+v %02d %.2f %w %T 100%% 50% done https://a.com/a%20world/x%2Fy", x)`
		goGot, _ := goLang.line(nil, goSrc, 0)
		var escs []string
		for _, tk := range tokens(goSrc, goGot) {
			if tk.class == Escape {
				escs = append(escs, tk.text)
			}
		}
		wantEscs := []string{"%+v", "%02d", "%.2f", "%w", "%T", "%%"}
		if strings.Join(escs, ",") != strings.Join(wantEscs, ",") {
			t.Fatalf("go printf escapes = %v, want %v", escs, wantEscs)
		}

		// Python mapping printf key %(name)s.
		pySrc := `"hi %(name)s %d"`
		pyGot, _ := pythonLang.line(nil, pySrc, 0)
		if !equalTokens(tokens(pySrc, pyGot), []tok{
			{String, `"hi `}, {Escape, "%(name)s"}, {String, " "}, {Escape, "%d"}, {String, `"`},
		}) {
			t.Fatalf("python printf = %v", tokens(pySrc, pyGot))
		}

		// Rust format! placeholders vs JSON literal inside Rust string.
		rsSrc := `format!("{} {name:?} {0:08x} {{esc}}", "{ \"a\": 1 }")`
		rsGot, _ := rustLang.line(nil, rsSrc, 0)
		var rsEscs []string
		for _, tk := range tokens(rsSrc, rsGot) {
			if tk.class == Escape {
				rsEscs = append(rsEscs, tk.text)
			}
		}
		wantRsEscs := []string{"{}", "{name:?}", "{0:08x}", "{{", "}}", `\"`, `\"`}
		if strings.Join(rsEscs, ",") != strings.Join(wantRsEscs, ",") {
			t.Fatalf("rust format escapes = %v, want %v", rsEscs, wantRsEscs)
		}
	})

	t.Run("go, rust, js/ts, ruby, css, yaml, toml, dockerfile, sql, eex upgrades", func(t *testing.T) {
		// Go compiler directive, embedded type, map[pkg.K], func(pkg.T), struct literal field.
		goDir, _ := goLang.line(nil, `//go:build linux`, 0)
		if !equalTokens(tokens(`//go:build linux`, goDir), []tok{{Keyword, "//go:build"}, {Doc, " linux"}}) {
			t.Fatalf("go:build = %v", tokens(`//go:build linux`, goDir))
		}
		goEmb, _ := goLang.line(nil, "\tsync.Mutex", 0)
		if !equalTokens(tokens("\tsync.Mutex", goEmb), []tok{{Punct, "."}, {Type, "Mutex"}}) {
			t.Fatalf("go embedded type = %v", tokens("\tsync.Mutex", goEmb))
		}
		goMap, _ := goLang.line(nil, `var m map[pkg.Key]func(http.Request)`, 0)
		if got := tokens(`var m map[pkg.Key]func(http.Request)`, goMap); !equalTokens(got, []tok{
			{Keyword, "var"},
			{Keyword, "map"},
			{Punct, "["},
			{Punct, "."},
			{Type, "Key"},
			{Punct, "]"},
			{Keyword, "func"},
			{Punct, "("},
			{Punct, "."},
			{Type, "Request"},
			{Punct, ")"},
		}) {
			t.Fatalf("go map/func type = %v", got)
		}
		goLit, _ := goLang.line(nil, `S{ Field: m.Width }`, 0)
		for _, tk := range tokens(`S{ Field: m.Width }`, goLit) {
			if tk == (tok{Type, "Width"}) {
				t.Fatalf("Go struct literal value m.Width miscoloured as Type: %v", tokens(`S{ Field: m.Width }`, goLit))
			}
		}

		// Rust raw ident, turbofish, multiline string, self keyword.
		rsSrc := `let r#type = self.collect::<Vec<_>>();`
		rsGot, _ := rustLang.line(nil, rsSrc, 0)
		hasSelf, hasCollect := false, false
		for _, tk := range tokens(rsSrc, rsGot) {
			if tk == (tok{Keyword, "type"}) {
				t.Fatalf("r#type coloured as Keyword: %v", tokens(rsSrc, rsGot))
			}
			if tk == (tok{Keyword, "self"}) {
				hasSelf = true
			}
			if tk == (tok{Function, "collect"}) {
				hasCollect = true
			}
		}
		if !hasSelf || !hasCollect {
			t.Fatalf("rust self/turbofish = %v", tokens(rsSrc, rsGot))
		}

		// JS/TS #private, optional call, keyword object keys vs switch default:, optional prop ?:.
		tsSrc := `this.#run?.(); type O = { default: "a", class?: number };`
		tsGot, _ := typescriptLang.line(nil, tsSrc, 0)
		hasPriv, hasDefKey, hasClsKey := false, false, false
		for _, tk := range tokens(tsSrc, tsGot) {
			if tk == (tok{Function, "#run"}) {
				hasPriv = true
			}
			if tk == (tok{Key, "default"}) {
				hasDefKey = true
			}
			if tk == (tok{Key, "class"}) {
				hasClsKey = true
			}
		}
		if !hasPriv || !hasDefKey || !hasClsKey {
			t.Fatalf("ts private/keyword-keys/optional-prop = %v", tokens(tsSrc, tsGot))
		}
		swGot, _ := typescriptLang.line(nil, `default: break;`, 0)
		if got := tokens(`default: break;`, swGot); len(got) == 0 || got[0] != (tok{Keyword, "default"}) {
			t.Fatalf("switch default: = %v", got)
		}

		// Ruby @ivar / @@cvar.
		rbGot, _ := rubyLang.line(nil, `@x = @@count`, 0)
		if !equalTokens(tokens(`@x = @@count`, rbGot), []tok{{Constant, "@x"}, {Operator, "="}, {Constant, "@@count"}}) {
			t.Fatalf("ruby ivars = %v", tokens(`@x = @@count`, rbGot))
		}

		// CSS !important, case-insensitive units, SCSS $var, --gray-100, property: at EOL.
		cssSrc := `color: $fg !IMPORTANT; width: 10PX; gap: var(--gray-100);`
		cssGot, _ := cssLang.line(nil, cssSrc, 0)
		wantCSS := []tok{
			{Key, "color"},
			{Operator, ":"},
			{Constant, "$fg"},
			{Keyword, "!IMPORTANT"},
			{Punct, ";"},
			{Key, "width"},
			{Operator, ":"},
			{Number, "10PX"},
			{Punct, ";"},
			{Key, "gap"},
			{Operator, ":"},
			{Function, "var"},
			{Punct, "("},
			{Constant, "--gray-100"},
			{Punct, ")"},
			{Punct, ";"},
		}
		if !equalTokens(tokens(cssSrc, cssGot), wantCSS) {
			t.Fatalf("css upgrades = %v, want %v", tokens(cssSrc, cssGot), wantCSS)
		}

		// YAML ---, &anchor, *alias, !!str, URL not key, sequence block scalar indent.
		ymlLines := []string{
			`---`,
			`url: https://example.com`,
			`base: &def !!str ok`,
			`ref: *def`,
			`- key: |`,
			`    line1`,
			"\r",
			`  other: 2`,
		}
		var st scanState
		var yGot [][]tok
		for _, l := range ymlLines {
			var sp []Span
			sp, st = yamlLang.line(nil, l, st)
			yGot = append(yGot, tokens(l, sp))
		}
		if !equalTokens(yGot[0], []tok{{Punct, "---"}}) {
			t.Fatalf("yaml --- = %v", yGot[0])
		}
		if !equalTokens(yGot[1], []tok{
			{Key, "url"}, {Operator, ":"}, {String, "https"}, {Operator, "://"}, {String, "example"}, {Punct, "."}, {String, "com"},
		}) {
			t.Fatalf("yaml url = %v", yGot[1])
		}
		if !equalTokens(yGot[2], []tok{{Key, "base"}, {Operator, ":"}, {Tag, "&def"}, {Type, "!!str"}, {String, "ok"}}) {
			t.Fatalf("yaml anchor/tag = %v", yGot[2])
		}
		if !equalTokens(yGot[3], []tok{{Key, "ref"}, {Operator, ":"}, {Constant, "*def"}}) {
			t.Fatalf("yaml alias = %v", yGot[3])
		}
		if !equalTokens(yGot[7], []tok{{Key, "other"}, {Operator, ":"}, {Number, "2"}}) {
			t.Fatalf("yaml seq block scalar exit = %v", yGot[7])
		}

		// TOML section headers & triple-quoted strings.
		tomlGot, _ := tomlLang.line(nil, `[[tool.pytest]]`, 0)
		if !equalTokens(tokens(`[[tool.pytest]]`, tomlGot), []tok{
			{Punct, "[["}, {Key, "tool"}, {Punct, "."}, {Key, "pytest"}, {Punct, "]]"},
		}) {
			t.Fatalf("toml section = %v", tokens(`[[tool.pytest]]`, tomlGot))
		}
		_, tomlSt := tomlLang.line(nil, `s = """open`, 0)
		if !tomlSt.inString() || !tomlSt.triple() {
			t.Fatalf("toml triple quote did not stay open: %d", tomlSt)
		}

		// Dockerfile line-start keywords only + heredoc.
		dkGot, _ := dockerfileLang.line(nil, `RUN git add . && env`, 0)
		if !equalTokens(tokens(`RUN git add . && env`, dkGot), []tok{
			{Keyword, "RUN"}, {Punct, "."}, {Operator, "&&"},
		}) {
			t.Fatalf("dockerfile line-start keywords = %v", tokens(`RUN git add . && env`, dkGot))
		}

		// SQL dollar-quoted strings, types, NULL const, returning keyword.
		sqlSrc := `CREATE FUNCTION f() RETURNS varchar AS $body$ SELECT NULL; $body$`
		sqlGot, _ := sqlLang.line(nil, sqlSrc, 0)
		hasType, hasDollar := false, false
		for _, tk := range tokens(sqlSrc, sqlGot) {
			if tk == (tok{Type, "varchar"}) {
				hasType = true
			}
			if tk == (tok{String, "$body$ SELECT NULL; $body$"}) {
				hasDollar = true
			}
		}
		if !hasType || !hasDollar {
			t.Fatalf("sql types/dollar-quote = %v", tokens(sqlSrc, sqlGot))
		}

		// Swift multiline raw #"""..."""#, C++ LR"()", Nim r"...", Kotlin raw triple, D /* */ vs /+ +/, Julia transpose, F# 'a, EEx/HEEx.
		_, swSt := swiftLang.line(nil, `let s = #"""`, 0)
		_, swSt = swiftLang.line(nil, `inner "quote" stays open`, swSt)
		if !swSt.inString() {
			t.Fatal("swift #\"\"\" closed early on inner quote")
		}
		_, swSt = swiftLang.line(nil, `"""#`, swSt)
		if swSt != 0 {
			t.Fatalf("swift #\"\"\" did not close: %d", swSt)
		}

		cppRaw, _ := cppLang.line(nil, `auto s = LR"d(a)b)d";`, 0)
		if !equalTokens(tokens(`auto s = LR"d(a)b)d";`, cppRaw), []tok{
			{Keyword, "auto"}, {Operator, "="}, {String, `LR"d(a)b)d"`}, {Punct, ";"},
		}) {
			t.Fatalf("cpp LR raw = %v", tokens(`auto s = LR"d(a)b)d";`, cppRaw))
		}

		ktGot, _ := kotlinLang.line(nil, `val s = """C:\"""`, 0)
		if !equalTokens(tokens(`val s = """C:\"""`, ktGot), []tok{
			{Keyword, "val"}, {Operator, "="}, {String, `"""C:\"""`},
		}) {
			t.Fatalf("kotlin raw triple = %v", tokens(`val s = """C:\"""`, ktGot))
		}

		// D: /* */ does NOT nest, /+ +/ DOES nest.
		dGot1, dSt1 := dLang.line(nil, `/* /* */ int x;`, 0)
		if dSt1 != 0 || !equalTokens(tokens(`/* /* */ int x;`, dGot1), []tok{
			{Comment, "/* /* */"}, {Type, "int"}, {Punct, ";"},
		}) {
			t.Fatalf("d /* */ should not nest: %v (st=%d)", tokens(`/* /* */ int x;`, dGot1), dSt1)
		}
		_, dSt2 := dLang.line(nil, `/+ /+ +/`, 0)
		if !dSt2.inBlockAlt() {
			t.Fatalf("d /+ +/ should nest: st=%d", dSt2)
		}

		// Julia transpose A' and F# generic 'a.
		jlGot, _ := juliaLang.line(nil, `y = A' * x`, 0)
		for _, tk := range tokens(`y = A' * x`, jlGot) {
			if tk.class == String {
				t.Fatalf("julia transpose A' opened string: %v", tokens(`y = A' * x`, jlGot))
			}
		}
		fsGot, _ := fsharpLang.line(nil, `let id (x: 'a) = x`, 0)
		for _, tk := range tokens(`let id (x: 'a) = x`, fsGot) {
			if tk.class == String {
				t.Fatalf("fsharp 'a opened string: %v", tokens(`let id (x: 'a) = x`, fsGot))
			}
		}

		// //// banner comment is Comment (not Doc); /*| is Comment; #error msg is String.
		bannerGot, _ := rustLang.line(nil, `//// section`, 0)
		if !equalTokens(tokens(`//// section`, bannerGot), []tok{{Comment, "//// section"}}) {
			t.Fatalf("//// banner = %v", tokens(`//// section`, bannerGot))
		}
		cBarGot, _ := cLang.line(nil, `/*| note */`, 0)
		if !equalTokens(tokens(`/*| note */`, cBarGot), []tok{{Comment, "/*| note */"}}) {
			t.Fatalf("/*| comment = %v", tokens(`/*| note */`, cBarGot))
		}
		errGot, _ := cLang.line(nil, `#error don't compile`, 0)
		if !equalTokens(tokens(`#error don't compile`, errGot), []tok{
			{Keyword, "#"}, {Keyword, "error"}, {String, "don't compile"},
		}) {
			t.Fatalf("#error directive = %v", tokens(`#error don't compile`, errGot))
		}

		// EEx/HEEx template.
		heexLines := []string{`<div class="<%= @cls %>"><%# note %><%= @name %></div>`}
		idxEex := indexLines(t, Detect("page.heex", ""), heexLines)
		gotEex := spansOf(idxEex.Line(1), heexLines[0])
		hasDiv, hasCls, hasCmt, hasName := false, false, false, false
		for _, tk := range gotEex {
			if tk == (tok{Tag, "div"}) {
				hasDiv = true
			}
			if tk == (tok{Tag, "@cls"}) {
				hasCls = true
			}
			if tk.class == Comment && strings.Contains(tk.text, "note") {
				hasCmt = true
			}
			if tk == (tok{Tag, "@name"}) {
				hasName = true
			}
		}
		if !hasDiv || !hasCls || !hasCmt || !hasName {
			t.Fatalf("heex template = %v", gotEex)
		}

		// Expanded Detect & versioned shebangs.
		detectCases := []struct {
			path, first string
			want        *Language
		}{
			{".env.production", "", shellLang},
			{"Makefile.ci", "", makefileLang},
			{"Justfile", "", makefileLang},
			{"Jenkinsfile", "", groovyLang},
			{"Podfile", "", rubyLang},
			{"BUILD.bazel", "", pythonLang},
			{".eslintrc", "", jsonLang},
			{"app.heex", "", eexLang},
			{"script", "#!/usr/bin/env ruby3.2", rubyLang},
			{"script", "#!/usr/bin/env lua5.4", luaLang},
			{"script", "#!/usr/bin/env node20", javascriptLang},
			{"script", "#!/usr/bin/env perl5", perlLang},
		}
		for _, dc := range detectCases {
			if got := Detect(dc.path, dc.first); got != dc.want {
				t.Errorf("Detect(%q, %q) = %v, want %v", dc.path, dc.first, name(got), name(dc.want))
			}
		}
	})
}

// TestDeepAuditRound3 checks operator coalescing, embeds, Markdown inline
// code spans, shell escapes, TSX generics, ranges, quotes, heredocs,
// detection edge cases, and IndexBuilder span clamping.
func TestDeepAuditRound3(t *testing.T) {
	t.Run("non-greedy operator coalescing across HTML, comments, JSX, regex, heredoc, atoms, CSS, ternary", func(t *testing.T) {
		// HTML closing tags & comments after punctuation, and `<div a=/>` closing tag state.
		for _, tc := range []struct {
			src     string
			wantTag string
		}{
			{"<p>Hello!</p>", "p"},
			{"<label>Name:</label>", "label"},
			{"<span>Sure?</span>", "span"},
			{"<td>50%</td>", "td"},
		} {
			sp, st := htmlLang.line(nil, tc.src, 0)
			if st != 0 {
				t.Fatalf("html %q left state %d", tc.src, st)
			}
			got := tokens(tc.src, sp)
			tagCount := 0
			for _, tk := range got {
				if tk == (tok{Tag, tc.wantTag}) {
					tagCount++
				}
			}
			if tagCount != 2 {
				t.Fatalf("html %q tokens = %v, want 2 %q Tag spans", tc.src, got, tc.wantTag)
			}
		}
		sp, st := htmlLang.line(nil, "<div>a+<!-- c --></div>", 0)
		if st != 0 || !hasTok(tokens("<div>a+<!-- c --></div>", sp), tok{Comment, "<!-- c -->"}) {
			t.Fatalf("html a+<!-- c --> = %v (st=%d)", tokens("<div>a+<!-- c --></div>", sp), st)
		}
		if _, st := htmlLang.line(nil, "<div a=/>", 0); st != 0 {
			t.Fatalf("html <div a=/> left tag state open: %d", st)
		}

		// Comments glued to operators.
		sp, _ = goLang.line(nil, "a=/* c */1", 0)
		if !hasTok(tokens("a=/* c */1", sp), tok{Comment, "/* c */"}) {
			t.Fatalf("go a=/* c */1 = %v", tokens("a=/* c */1", sp))
		}
		sp, _ = goLang.line(nil, "x+// c", 0)
		if !hasTok(tokens("x+// c", sp), tok{Comment, "// c"}) {
			t.Fatalf("go x+// c = %v", tokens("x+// c", sp))
		}
		sp, _ = cssLang.line(nil, "color:/*c*/red;", 0)
		if !hasTok(tokens("color:/*c*/red;", sp), tok{Comment, "/*c*/"}) {
			t.Fatalf("css color:/*c*/red; = %v", tokens("color:/*c*/red;", sp))
		}
		sp, _ = sqlLang.line(nil, "x=1+--c", 0)
		if !hasTok(tokens("x=1+--c", sp), tok{Comment, "--c"}) {
			t.Fatalf("sql x=1+--c = %v", tokens("x=1+--c", sp))
		}

		// Compact JSX, regex, Ruby atoms, CSS vars, JS ternary.
		sp, st = typescriptJSX.line(nil, "items.map(x=><Item/>)", 0)
		if st.mode() != modeJS || !hasTok(tokens("items.map(x=><Item/>)", sp), tok{Tag, "Item"}) {
			t.Fatalf("jsx map = %v (mode=%d)", tokens("items.map(x=><Item/>)", sp), st.mode())
		}
		sp, st = typescriptJSX.line(nil, "cond&&<div>don't</div>", 0)
		if st.mode() != modeJS || !hasTok(tokens("cond&&<div>don't</div>", sp), tok{Tag, "div"}) {
			t.Fatalf("jsx && = %v (mode=%d)", tokens("cond&&<div>don't</div>", sp), st.mode())
		}
		sp, _ = javascriptLang.line(nil, "const re=/foo/g;", 0)
		if !hasTok(tokens("const re=/foo/g;", sp), tok{String, "/foo/g"}) {
			t.Fatalf("js =/foo/g = %v", tokens("const re=/foo/g;", sp))
		}
		sp, _ = javascriptLang.line(nil, "!/^foo/.test(s)", 0)
		if !hasTok(tokens("!/^foo/.test(s)", sp), tok{String, "/^foo/"}) {
			t.Fatalf("js !/^foo/ = %v", tokens("!/^foo/.test(s)", sp))
		}
		sp, _ = rubyLang.line(nil, "x==:ok", 0)
		if !hasTok(tokens("x==:ok", sp), tok{Constant, ":ok"}) {
			t.Fatalf("ruby x==:ok = %v", tokens("x==:ok", sp))
		}
		sp, _ = cssLang.line(nil, "color:--accent;", 0)
		if !hasTok(tokens("color:--accent;", sp), tok{Constant, "--accent"}) {
			t.Fatalf("css color:--accent = %v", tokens("color:--accent;", sp))
		}
		sp, _ = javascriptLang.line(nil, "cond?!a:b", 0)
		if hasTok(tokens("cond?!a:b", sp), tok{Key, "a"}) {
			t.Fatalf("js cond?!a:b misclassified a as Key: %v", tokens("cond?!a:b", sp))
		}
		sp, _ = javascriptLang.line(nil, "cond ? a :-b; const o = { k: 1 };", 0)
		if !hasTok(tokens("cond ? a :-b; const o = { k: 1 };", sp), tok{Key, "k"}) {
			t.Fatalf("js cond ? a :-b broke later object key: %v", tokens("cond ? a :-b; const o = { k: 1 };", sp))
		}
		sp, _ = markdownLang.line(nil, "foo-**bar**", 0)
		if !hasTok(tokens("foo-**bar**", sp), tok{String, "**bar**"}) {
			t.Fatalf("md foo-**bar** = %v", tokens("foo-**bar**", sp))
		}
	})

	t.Run("markdown mid-line triple backticks do not corrupt subsequent fences", func(t *testing.T) {
		lines := []string{
			"Start a fence with ``` followed by a tag.",
			"",
			"# Heading",
			"",
			"```go",
			"func main() {}",
			"```",
		}
		b := NewIndexBuilder(markdownLang)
		for i, ln := range lines {
			b.Add(ln, i+1)
		}
		idx := b.Build()
		if got := spansOf(idx.Line(3), lines[2]); !hasTok(got, tok{Keyword, "# Heading"}) {
			t.Fatalf("heading corrupted after mid-line ```: %v", got)
		}
		if got := spansOf(idx.Line(6), lines[5]); !hasTok(got, tok{Keyword, "func"}) {
			t.Fatalf("go fence corrupted after mid-line ```: %v", got)
		}
	})

	t.Run("shell bare escaped quotes and multiline ANSI-C $'...' strings", func(t *testing.T) {
		lines := []string{
			`echo don\'t panic`,
			`tr -d \'\" < file`,
			`if [ "$ok" = "true" ]; then echo ok; fi`,
		}
		b := NewIndexBuilder(shellLang)
		for i, ln := range lines {
			b.Add(ln, i+1)
		}
		idx := b.Build()
		if got := spansOf(idx.Line(3), lines[2]); !hasTok(got, tok{Keyword, "if"}) || !hasTok(got, tok{Keyword, "fi"}) {
			t.Fatalf("shell escaped quotes corrupted following line: %v", got)
		}

		ansiLines := []string{
			"s=$'line 1",
			`it\'s still inside`,
			"line 3'",
			"if true; then echo after; fi",
		}
		b = NewIndexBuilder(shellLang)
		for i, ln := range ansiLines {
			b.Add(ln, i+1)
		}
		idx = b.Build()
		if got := spansOf(idx.Line(2), ansiLines[1]); !hasTok(got, tok{Escape, `\'`}) {
			t.Fatalf("multiline $'...' lost escape on line 2: %v", got)
		}
		if got := spansOf(idx.Line(4), ansiLines[3]); !hasTok(got, tok{Keyword, "if"}) {
			t.Fatalf("multiline $'...' corrupted line after close: %v", got)
		}
	})

	t.Run("TSX generic function types, multiline JSX generics, stateExpr carry, JSX entities", func(t *testing.T) {
		// Generic function type in TSX must not open JSX mode.
		tsxLines := []string{
			"type Identity = <T>(x: T) => T;",
			"export function App() {",
			"  return <div />;",
			"}",
		}
		b := NewIndexBuilder(typescriptJSX)
		for i, ln := range tsxLines {
			b.Add(ln, i+1)
		}
		idx := b.Build()
		if got := spansOf(idx.Line(1), tsxLines[0]); hasTok(got, tok{Tag, "T"}) {
			t.Fatalf("TSX generic function type misread as JSX Tag: %v", got)
		}
		if got := spansOf(idx.Line(2), tsxLines[1]); !hasTok(got, tok{Keyword, "export"}) {
			t.Fatalf("TSX line after generic function type corrupted: %v", got)
		}
		// Genuine JSX `<p>(note)</p>` must still open JSX.
		sp, st := typescriptJSX.line(nil, "return <p>(note)</p>", 0)
		if st.mode() != modeJS || !hasTok(tokens("return <p>(note)</p>", sp), tok{Tag, "p"}) {
			t.Fatalf("JSX <p>(note)</p> broken: %v", tokens("return <p>(note)</p>", sp))
		}

		// Multiline JSX component generics must exit JSX cleanly.
		genLines := []string{
			"return (",
			"  <Table<",
			"    UserRow",
			"  > data={rows} />",
			");",
			"const after = 1;",
		}
		b = NewIndexBuilder(typescriptJSX)
		for i, ln := range genLines {
			b.Add(ln, i+1)
		}
		idx = b.Build()
		if got := spansOf(idx.Line(3), genLines[2]); !hasTok(got, tok{Type, "UserRow"}) {
			t.Fatalf("multiline JSX generic arg = %v", got)
		}
		if got := spansOf(idx.Line(4), genLines[3]); !hasTok(got, tok{Key, "data"}) {
			t.Fatalf("multiline JSX generic attrs = %v", got)
		}
		if got := spansOf(idx.Line(6), genLines[5]); !hasTok(got, tok{Keyword, "const"}) {
			t.Fatalf("multiline JSX generic corrupted line 6: %v", got)
		}

		// Blank lines and block comments preserve stateExpr for JSX & regexes.
		exprLines := []string{
			"return (",
			"  /* main view */",
			"",
			"  /*",
			"   * multiline",
			"   */",
			"  <div className=\"app\">Tom &amp; Jerry</div>",
			");",
		}
		b = NewIndexBuilder(typescriptJSX)
		for i, ln := range exprLines {
			b.Add(ln, i+1)
		}
		idx = b.Build()
		gotDiv := spansOf(idx.Line(7), exprLines[6])
		if !hasTok(gotDiv, tok{Tag, "div"}) || !hasTok(gotDiv, tok{Escape, "&amp;"}) {
			t.Fatalf("JSX after blank/comment lines = %v", gotDiv)
		}
		reLines := []string{"const re =", "", "  /foo/g;"}
		b = NewIndexBuilder(javascriptLang)
		for i, ln := range reLines {
			b.Add(ln, i+1)
		}
		if got := spansOf(b.Build().Line(3), reLines[2]); !hasTok(got, tok{String, "/foo/g"}) {
			t.Fatalf("regex after blank line = %v", got)
		}
	})

	t.Run("ranges, tuple indexing, quotes, interp comments, triple-quote endings, HCL, heredocs", func(t *testing.T) {
		sp, _ := rustLang.line(nil, "for i in 0..10 { let x = pair.0.1; }", 0)
		got := tokens("for i in 0..10 { let x = pair.0.1; }", sp)
		if hasTok(got, tok{Number, ".10"}) || hasTok(got, tok{Number, ".0"}) || !hasTok(got, tok{Number, "10"}) {
			t.Fatalf("rust range/tuple = %v", got)
		}
		sp, _ = goLang.line(nil, "x := .5", 0)
		if !hasTok(tokens("x := .5", sp), tok{Number, ".5"}) {
			t.Fatalf("go .5 float = %v", tokens("x := .5", sp))
		}

		// Nested JS template literal with escaped backtick.
		tpl := "const s = `a ${`b \\` } c`} d`;"
		sp, st := javascriptLang.line(nil, tpl, 0)
		if st&^stateExpr != 0 || !hasTok(tokens(tpl, sp), tok{Escape, "\\`"}) {
			t.Fatalf("nested template literal = %v (st=%d)", tokens(tpl, sp), st)
		}
		// Inline comment containing '}' inside JS template interpolation.
		tplCmt := "const s = `hello ${ /* } */ user.name }`;"
		sp, st = javascriptLang.line(nil, tplCmt, 0)
		if st&^stateExpr != 0 || !hasTok(tokens(tplCmt, sp), tok{Comment, "/* } */"}) {
			t.Fatalf("interp comment = %v (st=%d)", tokens(tplCmt, sp), st)
		}
		// Triple-quoted string ending with literal quote.
		py := `foo("""He said "hi"""", bar)`
		sp, st = pythonLang.line(nil, py, 0)
		if st != 0 || !hasTok(tokens(py, sp), tok{String, `"""He said "hi""""`}) {
			t.Fatalf("python 4-quote triple end = %v (st=%d)", tokens(py, sp), st)
		}
		// HCL escaped $${ in double-quoted strings.
		hcl := `cmd = "echo $${HOME}"`
		sp, _ = hclLang.line(nil, hcl, 0)
		if !hasTok(tokens(hcl, sp), tok{Escape, `$${`}) {
			t.Fatalf("hcl string $${ = %v", tokens(hcl, sp))
		}
		// PHP heredoc must not close on "    SQL query failed".
		phpLines := []string{
			"$msg = <<<SQL",
			"    SQL query failed",
			"    SELECT 1",
			"SQL;",
			"return $msg;",
		}
		b := NewIndexBuilder(phpLang)
		for i, ln := range phpLines {
			b.Add(ln, i+1)
		}
		idx := b.Build()
		if got := spansOf(idx.Line(2), phpLines[1]); !equalTokens(got, []tok{{String, phpLines[1]}}) {
			t.Fatalf("php heredoc closed early on body line: %v", got)
		}
		if got := spansOf(idx.Line(5), phpLines[4]); !hasTok(got, tok{Keyword, "return"}) {
			t.Fatalf("php line after heredoc = %v", got)
		}
		// Ruby items[0]<<"hello" must not open heredoc.
		rbLines := []string{`items[0]<<"hello"`, `def ok; end`}
		b = NewIndexBuilder(rubyLang)
		for i, ln := range rbLines {
			b.Add(ln, i+1)
		}
		if got := spansOf(b.Build().Line(2), rbLines[1]); !hasTok(got, tok{Keyword, "def"}) {
			t.Fatalf("ruby append falsely opened heredoc: %v", got)
		}
	})

	t.Run("embeds: space-less openers, PHP/EEx comments, attr strings, HTML backslashes, CDATA, HEEx", func(t *testing.T) {
		// PHP space-less <?=foo()?> and PHP // don't ?> comment termination.
		b := NewIndexBuilder(phpPageLang)
		b.Add(`<?=foo()?>`, 1)
		b.Add(`<?php // don't break ?><div>hi</div>`, 2)
		b.Add(`<?php # it's ok ?><span>ok</span>`, 3)
		idx := b.Build()
		if got := spansOf(idx.Line(1), `<?=foo()?>`); !hasTok(got, tok{Function, "foo"}) {
			t.Fatalf("php <?=foo()?> = %v", got)
		}
		if got := spansOf(idx.Line(2), `<?php // don't break ?><div>hi</div>`); !hasTok(got, tok{Tag, "div"}) {
			t.Fatalf("php // don't ?> trapped HTML: %v", got)
		}
		if got := spansOf(idx.Line(3), `<?php # it's ok ?><span>ok</span>`); !hasTok(got, tok{Tag, "span"}) {
			t.Fatalf("php # it's ?> trapped HTML: %v", got)
		}

		// EEx space-less <%=user.name%>, <%end%>, multiline <%# comment %>, multiline """ string, HEEx components.
		eexLines := []string{
			`<%=user.name%><%end%>`,
			`<%# don't`,
			`break %>`,
			`<%= """`,
			`hello %> world`,
			`""" %>`,
			`<.button class={@cls}><:header>{@title}</:header></.button>`,
		}
		b = NewIndexBuilder(eexLang)
		for i, ln := range eexLines {
			b.Add(ln, i+1)
		}
		idx = b.Build()
		if got := spansOf(idx.Line(1), eexLines[0]); !hasTok(got, tok{Tag, "<%="}) || !hasTok(got, tok{Keyword, "end"}) {
			t.Fatalf("eex space-less = %v", got)
		}
		if got := spansOf(idx.Line(3), eexLines[2]); !hasTok(got, tok{Comment, "break "}) {
			t.Fatalf("eex multiline comment line 2 = %v", got)
		}
		if got := spansOf(idx.Line(5), eexLines[4]); !equalTokens(got, []tok{{String, eexLines[4]}}) {
			t.Fatalf("eex multiline triple string closed early on %%>: %v", got)
		}
		gotHeex := spansOf(idx.Line(7), eexLines[6])
		if !hasTok(gotHeex, tok{Tag, ".button"}) || !hasTok(gotHeex, tok{Tag, ":header"}) || !hasTok(gotHeex, tok{Tag, "@title"}) {
			t.Fatalf("heex components/slots/assigns = %v", gotHeex)
		}

		// HTML attribute containing "<script>", backslash before quote, CDATA, and multiline attr string.
		htmlLines := []string{
			`<input placeholder="<script>">`,
			`<script data-re="foo\">const x = 1;</script>`,
			`<![CDATA[`,
			`<script>not real js`,
			`]]>`,
			`<script`,
			`  data-msg="line 1`,
			`  line 2 > still attr"`,
			`  lang="ts"`,
			`>`,
			`const n: number = 1;`,
			`</script>`,
			`<div>clean</div>`,
		}
		b = NewIndexBuilder(htmlLang)
		for i, ln := range htmlLines {
			b.Add(ln, i+1)
		}
		idx = b.Build()
		if got := spansOf(idx.Line(2), htmlLines[1]); !hasTok(got, tok{Keyword, "const"}) {
			t.Fatalf("html <script data-re=\"foo\\\"> = %v", got)
		}
		if got := spansOf(idx.Line(4), htmlLines[3]); !equalTokens(got, []tok{{String, htmlLines[3]}}) {
			t.Fatalf("CDATA <script> falsely entered JS: %v", got)
		}
		if got := spansOf(idx.Line(11), htmlLines[10]); !hasTok(got, tok{Type, "number"}) {
			t.Fatalf("multiline script attr string failed to pick TS: %v", got)
		}
		if got := spansOf(idx.Line(13), htmlLines[12]); !hasTok(got, tok{Tag, "div"}) {
			t.Fatalf("trailing <div> after embeds corrupted: %v", got)
		}
	})

	t.Run("language table fixes, classify, isDotType, Detect, and shebang hardening", func(t *testing.T) {
		// Raw triple-quoted strings in Scala, Nim, F# and Elm multiline """.
		for _, tc := range []struct {
			name string
			lang *Language
		}{
			{"scala", scalaLang},
			{"nim", nimLang},
			{"fsharp", fsharpLang},
		} {
			_, st := tc.lang.line(nil, `val s = """C:\dir\"""`, 0)
			if st != 0 {
				t.Fatalf("%s raw triple string stayed open: %d", tc.name, st)
			}
		}
		if _, st := elmLang.line(nil, `s = """`, 0); !st.inString() || !st.triple() {
			t.Fatalf("elm multiline triple string failed to open: %d", st)
		}
		// Vim single-quoted '' escape & literal backslash.
		if sp, _ := vimLang.line(nil, `let a = 'it''s' | let b = '\'`, 0); !hasTok(tokens(`let a = 'it''s' | let b = '\'`, sp), tok{Escape, `''`}) {
			t.Fatalf("vim single quotes = %v", tokens(`let a = 'it''s' | let b = '\'`, sp))
		}
		// Nginx strings & $vars.
		sp, _ := nginxLang.line(nil, `add_header X-Foo "a # b" $host;`, 0)
		gotNg := tokens(`add_header X-Foo "a # b" $host;`, sp)
		if !hasTok(gotNg, tok{String, `"a # b"`}) || !hasTok(gotNg, tok{Constant, "$host"}) {
			t.Fatalf("nginx = %v", gotNg)
		}
		// CSS unquoted url(https://...) and SCSS $primary-color.
		sp, _ = cssLang.line(nil, `background: url(https://example.com/a.png);`, 0)
		gotCSS := tokens(`background: url(https://example.com/a.png);`, sp)
		if hasTok(gotCSS, tok{Key, "https"}) || hasTok(gotCSS, tok{Comment, "//example.com/a.png);"}) {
			t.Fatalf("css url(https://...) corrupted: %v", gotCSS)
		}
		sp, _ = cssLang.line(nil, `$primary-color: #3498db;`, 0)
		if !hasTok(tokens(`$primary-color: #3498db;`, sp), tok{Constant, "$primary-color"}) {
			t.Fatalf("scss hyphen var = %v", tokens(`$primary-color: #3498db;`, sp))
		}
		// ASM case-insensitive, AWK regex, ObjC true/false, Batch REM, Crystal operators & atoms, C/C++ L"".
		sp, _ = asmLang.line(nil, `MOV RAX, RBX`, 0)
		if !hasTok(tokens(`MOV RAX, RBX`, sp), tok{Keyword, "MOV"}) || !hasTok(tokens(`MOV RAX, RBX`, sp), tok{Type, "RAX"}) {
			t.Fatalf("asm uppercase = %v", tokens(`MOV RAX, RBX`, sp))
		}
		sp, _ = awkLang.line(nil, `/foo"bar/ { print $1 }`, 0)
		if !hasTok(tokens(`/foo"bar/ { print $1 }`, sp), tok{String, `/foo"bar/`}) {
			t.Fatalf("awk regex = %v", tokens(`/foo"bar/ { print $1 }`, sp))
		}
		sp, _ = objcLang.line(nil, `BOOL ok = true;`, 0)
		if !hasTok(tokens(`BOOL ok = true;`, sp), tok{Boolean, "true"}) {
			t.Fatalf("objc true = %v", tokens(`BOOL ok = true;`, sp))
		}
		sp, _ = batchLang.line(nil, `REM a comment`, 0)
		if !hasTok(tokens(`REM a comment`, sp), tok{Comment, "REM a comment"}) {
			t.Fatalf("batch REM = %v", tokens(`REM a comment`, sp))
		}
		sp, _ = crystalLang.line(nil, `x*=2; y = :ok; @v = x*(a+b)`, 0)
		gotCr := tokens(`x*=2; y = :ok; @v = x*(a+b)`, sp)
		if hasTok(gotCr, tok{Function, "x*"}) || !hasTok(gotCr, tok{Constant, ":ok"}) || !hasTok(gotCr, tok{Constant, "@v"}) {
			t.Fatalf("crystal = %v", gotCr)
		}
		sp, _ = cppLang.line(nil, `auto s = u8"hi"; auto w = L"wide";`, 0)
		gotCpp := tokens(`auto s = u8"hi"; auto w = L"wide";`, sp)
		if !hasTok(gotCpp, tok{String, `u8"hi"`}) || !hasTok(gotCpp, tok{String, `L"wide"`}) {
			t.Fatalf("cpp wide strings = %v", gotCpp)
		}
		// Dockerfile ONBUILD / HEALTHCHECK chaining.
		sp, _ = dockerfileLang.line(nil, `ONBUILD RUN echo hi`, 0)
		if !hasTok(tokens(`ONBUILD RUN echo hi`, sp), tok{Keyword, "RUN"}) {
			t.Fatalf("dockerfile ONBUILD RUN = %v", tokens(`ONBUILD RUN echo hi`, sp))
		}
		sp, _ = dockerfileLang.line(nil, `HEALTHCHECK --interval=5s CMD curl localhost`, 0)
		if !hasTok(tokens(`HEALTHCHECK --interval=5s CMD curl localhost`, sp), tok{Keyword, "CMD"}) {
			t.Fatalf("dockerfile HEALTHCHECK CMD = %v", tokens(`HEALTHCHECK --interval=5s CMD curl localhost`, sp))
		}

		// Rust '+' trait bounds & TS '{...}' constraints in skipGenericArgs.
		sp, _ = rustLang.line(nil, `pub fn spawn<F: FnOnce() + Send>(f: F)`, 0)
		if !hasTok(tokens(`pub fn spawn<F: FnOnce() + Send>(f: F)`, sp), tok{Function, "spawn"}) {
			t.Fatalf("rust trait bound fn = %v", tokens(`pub fn spawn<F: FnOnce() + Send>(f: F)`, sp))
		}
		sp, _ = typescriptLang.line(nil, `function pick<T extends { id: number }>(x: T)`, 0)
		if !hasTok(tokens(`function pick<T extends { id: number }>(x: T)`, sp), tok{Function, "pick"}) {
			t.Fatalf("ts object constraint fn = %v", tokens(`function pick<T extends { id: number }>(x: T)`, sp))
		}

		// YAML apostrophe, URL '&', anchor before '|'.
		sp, _ = yamlLang.line(nil, `name: Don't run`, 0)
		if hasTok(tokens(`name: Don't run`, sp), tok{String, `'t run`}) {
			t.Fatalf("yaml apostrophe opened string: %v", tokens(`name: Don't run`, sp))
		}
		sp, _ = yamlLang.line(nil, `url: https://api.example.com/?q=go&limit=10`, 0)
		if hasTok(tokens(`url: https://api.example.com/?q=go&limit=10`, sp), tok{Tag, "&limit"}) {
			t.Fatalf("yaml URL & misread as anchor: %v", tokens(`url: https://api.example.com/?q=go&limit=10`, sp))
		}
		b := NewIndexBuilder(yamlLang)
		b.Add(`script: &my_script |`, 1)
		b.Add(`  echo hi`, 2)
		if got := spansOf(b.Build().Line(2), `  echo hi`); !equalTokens(got, []tok{{String, "echo hi"}}) {
			t.Fatalf("yaml &anchor | block scalar = %v", got)
		}

		// classify & isDotType & TS optional tuple & lowercase URL %2f.
		sp, _ = pythonLang.line(nil, `class User(BaseModel):`, 0)
		if !hasTok(tokens(`class User(BaseModel):`, sp), tok{Type, "User"}) {
			t.Fatalf("python class decl = %v", tokens(`class User(BaseModel):`, sp))
		}
		sp, _ = rustLang.line(nil, `struct Point(i32);`, 0)
		if !hasTok(tokens(`struct Point(i32);`, sp), tok{Type, "Point"}) {
			t.Fatalf("rust tuple struct = %v", tokens(`struct Point(i32);`, sp))
		}
		sp, _ = lispLang.line(nil, `(add x (mul y z))`, 0)
		if hasTok(tokens(`(add x (mul y z))`, sp), tok{Function, "x"}) {
			t.Fatalf("lisp argument misread as Function: %v", tokens(`(add x (mul y z))`, sp))
		}
		sp, _ = goLang.line(nil, `area := r.Width*r.Height; _ = m.Items[cfg.Index]; fn(a)(x.Field)`, 0)
		gotGo := tokens(`area := r.Width*r.Height; _ = m.Items[cfg.Index]; fn(a)(x.Field)`, sp)
		if hasTok(gotGo, tok{Type, "Height"}) || hasTok(gotGo, tok{Type, "Index"}) || hasTok(gotGo, tok{Type, "Field"}) {
			t.Fatalf("go field accesses misread as Type: %v", gotGo)
		}
		sp, _ = rubyLang.line(nil, `puts user.Name`, 0)
		if hasTok(tokens(`puts user.Name`, sp), tok{Type, "Name"}) {
			t.Fatalf("ruby puts user.Name misread as Type: %v", tokens(`puts user.Name`, sp))
		}
		sp, _ = typescriptLang.line(nil, `type Alias<T> = React.ReactNode;`, 0)
		if !hasTok(tokens(`type Alias<T> = React.ReactNode;`, sp), tok{Type, "ReactNode"}) {
			t.Fatalf("ts type alias generic = %v", tokens(`type Alias<T> = React.ReactNode;`, sp))
		}
		sp, _ = typescriptLang.line(nil, `type Props = { n: React.ReactNode };`, 0)
		if !hasTok(tokens(`type Props = { n: React.ReactNode };`, sp), tok{Type, "ReactNode"}) {
			t.Fatalf("ts inline type props = %v", tokens(`type Props = { n: React.ReactNode };`, sp))
		}
		sp, _ = pythonLang.line(nil, `def f(x: typing.Optional):`, 0)
		if !hasTok(tokens(`def f(x: typing.Optional):`, sp), tok{Type, "Optional"}) {
			t.Fatalf("python type annotation = %v", tokens(`def f(x: typing.Optional):`, sp))
		}
		sp, _ = typescriptLang.line(nil, `type T = { a: [string?]; b: number };`, 0)
		if !hasTok(tokens(`type T = { a: [string?]; b: number };`, sp), tok{Key, "b"}) {
			t.Fatalf("ts optional tuple broke later key: %v", tokens(`type T = { a: [string?]; b: number };`, sp))
		}
		sp, _ = goLang.line(nil, `u := "https://example.com/a%2fb%3dc"`, 0)
		if hasTok(tokens(`u := "https://example.com/a%2fb%3dc"`, sp), tok{Escape, "%2f"}) {
			t.Fatalf("go lowercase URL %%2f misread as printf: %v", tokens(`u := "https://example.com/a%2fb%3dc"`, sp))
		}

		// Detect case-insensitive filenames, Windows separators, new files/exts, and hardened shebang.
		for _, dc := range []struct {
			path, first string
			want        *Language
		}{
			{"DOCKERFILE", "", dockerfileLang},
			{"dockerfile.dev", "", dockerfileLang},
			{"MAKEFILE", "", makefileLang},
			{"cmakelists.txt", "", cmakeLang},
			{`src\Dockerfile`, "", dockerfileLang},
			{".gitconfig", "", iniLang},
			{".editorconfig", "", iniLang},
			{"doc.mdx", "", markdownLang},
			{"cfg.json5", "", jsonLang},
			{"tasks.just", "", makefileLang},
			{".envrc", "", shellLang},
			{"script", "#!python3", pythonLang},
			{"script", "#!/usr/bin/env -S PYTHONPATH=src ruby", rubyLang},
			{"script", "#!/usr/bin/env -S PATH=/bin/sh python3", pythonLang},
			{"script", "#!/usr/bin/custom-tool --shell=/bin/bash", nil},
		} {
			if got := Detect(dc.path, dc.first); got != dc.want {
				t.Errorf("Detect(%q, %q) = %v, want %v", dc.path, dc.first, name(got), name(dc.want))
			}
		}

		// IndexBuilder clamps >16,383-byte spans cleanly.
		longComment := "// " + strings.Repeat("a", 20000)
		b = NewIndexBuilder(goLang)
		b.Add(longComment, 1)
		if toks := b.Build().Line(1); len(toks) != 1 {
			t.Fatalf("20k-byte comment produced %d tokens, want 1 clamped token", len(toks))
		} else {
			start, end, cls := toks[0].Unpack()
			if start != 0 || end != slab.TokenMaxLen || cls != Comment {
				t.Fatalf("clamped token = (%d,%d,%v), want (0,%d,Comment)", start, end, cls, slab.TokenMaxLen)
			}
		}
	})

	t.Run("upstream Sublime & Tree-sitter audit fixes", func(t *testing.T) {
		// Unclosed single-line strings never bleed across lines unless line-continued with \.
		_, st := goLang.line(nil, `s := "unclosed`, 0)
		if st.inString() {
			t.Fatalf("go single-line unclosed string bled into state %d", st)
		}
		_, st = cLang.line(nil, `const char *s = "line 1 \`, 0)
		if !st.inString() {
			t.Fatal("c line-continued string did not carry state")
		}
		_, st = cLang.line(nil, `line 2"`, st)
		if st.inString() {
			t.Fatalf("c line-continued string did not close: %d", st)
		}
		_, st = cLang.line(nil, `const char *s = "escaped trailing \\`, 0)
		if st.inString() {
			t.Fatalf("even trailing backslashes falsely continued single-line string: %d", st)
		}

		// PHP git conflict markers <<<<<<< HEAD never open a heredoc.
		b := NewIndexBuilder(phpLang)
		b.Add("<?php", 1)
		b.Add("<<<<<<< HEAD", 2)
		b.Add("return 1;", 3)
		if got := spansOf(b.Build().Line(3), "return 1;"); !hasTok(got, tok{Keyword, "return"}) {
			t.Fatalf("php after git conflict marker = %v", got)
		}

		// Shell heredoc delimiters with dots (__HERE.DOC-TAG__) close cleanly.
		b = NewIndexBuilder(shellLang)
		b.Add("heredoc=<<__HERE.DOC-TAG__", 1)
		b.Add("  body", 2)
		b.Add("__HERE.DOC-TAG__", 3)
		b.Add("if true; then echo ok; fi", 4)
		if got := spansOf(b.Build().Line(4), "if true; then echo ok; fi"); !hasTok(got, tok{Keyword, "if"}) {
			t.Fatalf("shell after dotted heredoc = %v", got)
		}

		// Perl space before unquoted identifier (`<< _EOD_`) is bitshift, not heredoc.
		b = NewIndexBuilder(perlLang)
		b.Add("$var = << _EOD_;", 1)
		b.Add("return 1;", 2)
		if got := spansOf(b.Build().Line(2), "return 1;"); !hasTok(got, tok{Keyword, "return"}) {
			t.Fatalf("perl after `<< _EOD_` = %v", got)
		}

		// Ruby array append (`bar <<string`, `foo? <<"string"`) and char literals (`?\"`).
		b = NewIndexBuilder(rubyLang)
		b.Add(`bar <<string`, 1)
		b.Add(`foo? <<"string"`, 2)
		b.Add(`x = ?\" + ?\' + ?*`, 3)
		b.Add(`return 42`, 4)
		if got := spansOf(b.Build().Line(4), `return 42`); !hasTok(got, tok{Keyword, "return"}) || !hasTok(got, tok{Number, "42"}) {
			t.Fatalf("ruby after append + char literals = %v", got)
		}

		// Ruby =begin..=end and Perl POD =head1..=cut / =begin..=end.
		b = NewIndexBuilder(rubyLang)
		b.Add("=begin", 1)
		b.Add("doc text", 2)
		b.Add("=end", 3)
		b.Add("def f; end", 4)
		if got := spansOf(b.Build().Line(2), "doc text"); !equalTokens(got, []tok{{Doc, "doc text"}}) {
			t.Fatalf("ruby =begin body = %v", got)
		}
		if got := spansOf(b.Build().Line(4), "def f; end"); !hasTok(got, tok{Keyword, "def"}) {
			t.Fatalf("ruby after =end = %v", got)
		}
		b = NewIndexBuilder(perlLang)
		b.Add("=head1 NAME", 1)
		b.Add("pod body", 2)
		b.Add("=cut", 3)
		b.Add("sub f {}", 4)
		if got := spansOf(b.Build().Line(2), "pod body"); !equalTokens(got, []tok{{Doc, "pod body"}}) {
			t.Fatalf("perl POD body = %v", got)
		}
		if got := spansOf(b.Build().Line(4), "sub f {}"); !hasTok(got, tok{Keyword, "sub"}) {
			t.Fatalf("perl after =cut = %v", got)
		}

		// Common Lisp nested #| ... |# comments and #\" character literals.
		b = NewIndexBuilder(lispLang)
		b.Add("#| outer #| inner |# still |#", 1)
		b.Add(`(list #\" #\( #\Space 42)`, 2)
		if got := spansOf(b.Build().Line(1), "#| outer #| inner |# still |#"); !equalTokens(got, []tok{{Comment, "#| outer #| inner |# still |#"}}) {
			t.Fatalf("lisp nested block comment = %v", got)
		}
		if got := spansOf(b.Build().Line(2), `(list #\" #\( #\Space 42)`); !hasTok(got, tok{Number, "42"}) {
			t.Fatalf("lisp char literals = %v", got)
		}

		// HTML unquoted attribute values (including embedded quotes before />).
		sp, st := htmlLang.line(nil, `<img title=foo"/>`, 0)
		if st != 0 || !hasTok(tokens(`<img title=foo"/>`, sp), tok{String, `foo"`}) {
			t.Fatalf("html unquoted attr with quote = %v (st=%d)", tokens(`<img title=foo"/>`, sp), st)
		}
		sp, st = htmlLang.line(nil, `<div onclick=tap>Hi</div>`, 0)
		if st != 0 || !hasTok(tokens(`<div onclick=tap>Hi</div>`, sp), tok{String, "tap"}) {
			t.Fatalf("html unquoted onclick=tap = %v (st=%d)", tokens(`<div onclick=tap>Hi</div>`, sp), st)
		}
	})
}

func hasTok(got []tok, want tok) bool {
	for _, tk := range got {
		if tk == want {
			return true
		}
	}
	return false
}

func TestTypeDeclarationNames(t *testing.T) {
	tests := []struct {
		name string
		lang *Language
		src  string
		want []tok
	}{
		{
			name: "go unexported type",
			lang: goLang,
			src:  "type result struct { value int }",
			want: []tok{
				{Keyword, "type"},
				{Type, "result"},
				{Keyword, "struct"},
				{Punct, "{"},
				{Type, "int"},
				{Punct, "}"},
			},
		},
		{
			name: "go single letter type",
			lang: goLang,
			src:  "type T = result",
			want: []tok{
				{Keyword, "type"},
				{Type, "T"},
				{Operator, "="},
			},
		},
		{
			name: "go short lowercase type survives fast path",
			lang: goLang,
			src:  "type row struct{}",
			want: []tok{
				{Keyword, "type"},
				{Type, "row"},
				{Keyword, "struct"},
				{Punct, "{"},
				{Punct, "}"},
			},
		},
		{
			name: "typescript lowercase type",
			lang: typescriptLang,
			src:  "type result = string",
			want: []tok{
				{Keyword, "type"},
				{Type, "result"},
				{Operator, "="},
				{Type, "string"},
			},
		},
		{
			name: "python lowercase class with empty bases",
			lang: pythonLang,
			src:  "class name(): pass",
			want: []tok{
				{Keyword, "class"},
				{Type, "name"},
				{Punct, "("},
				{Punct, ")"},
				{Operator, ":"},
				{Keyword, "pass"},
			},
		},
		{
			name: "rust lowercase struct",
			lang: rustLang,
			src:  "struct point;",
			want: []tok{
				{Keyword, "struct"},
				{Type, "point"},
				{Punct, ";"},
			},
		},
		{
			name: "scala lowercase class with constructor",
			lang: scalaLang,
			src:  "class c()",
			want: []tok{
				{Keyword, "class"},
				{Type, "c"},
				{Punct, "("},
				{Punct, ")"},
			},
		},
		{
			name: "ordinary call is not a declaration",
			lang: goLang,
			src:  "result()",
			want: []tok{
				{Function, "result"},
				{Punct, "("},
				{Punct, ")"},
			},
		},
		{
			name: "ruby command arguments are not type declarations",
			lang: rubyLang,
			src:  "type result; record other",
			want: []tok{{Punct, ";"}},
		},
		{
			name: "csharp escaped class identifier is not a declaration",
			lang: csharpLang,
			src:  "@class result = default;",
			want: []tok{
				{Keyword, "class"},
				{Operator, "="},
				{Keyword, "default"},
				{Punct, ";"},
			},
		},
		{
			name: "ruby member class argument is not a declaration",
			lang: rubyLang,
			src:  "object.class result",
			want: []tok{
				{Punct, "."},
				{Keyword, "class"},
			},
		},
		{
			name: "ruby member class argument call stays a call",
			lang: rubyLang,
			src:  "object.class result()",
			want: []tok{
				{Punct, "."},
				{Keyword, "class"},
				{Function, "result"},
				{Punct, "("},
				{Punct, ")"},
			},
		},
		{
			name: "ruby spaced member class argument call stays a call",
			lang: rubyLang,
			src:  "object. class result()",
			want: []tok{
				{Punct, "."},
				{Keyword, "class"},
				{Function, "result"},
				{Punct, "("},
				{Punct, ")"},
			},
		},
		{
			name: "crystal member class argument call stays a call",
			lang: crystalLang,
			src:  "object.class result()",
			want: []tok{
				{Punct, "."},
				{Keyword, "class"},
				{Function, "result"},
				{Punct, "("},
				{Punct, ")"},
			},
		},
		{
			name: "rust raw type identifier is not a declaration",
			lang: rustLang,
			src:  "r#type result",
			want: nil,
		},
		{
			name: "powershell uppercase class declaration",
			lang: powershellLang,
			src:  "CLASS result {}",
			want: []tok{
				{Keyword, "CLASS"},
				{Type, "result"},
				{Punct, "{"},
				{Punct, "}"},
			},
		},
		{
			name: "pascal uppercase type declaration",
			lang: pascalLang,
			src:  "TYPE result = record",
			want: []tok{
				{Keyword, "TYPE"},
				{Type, "result"},
				{Operator, "="},
				{Keyword, "record"},
			},
		},
		{
			name: "vb mixed case class declaration",
			lang: vbLang,
			src:  "Class result",
			want: []tok{
				{Keyword, "Class"},
				{Type, "result"},
			},
		},
		{
			name: "case sensitive keyword remains exact",
			lang: typescriptLang,
			src:  "Type result = string",
			want: []tok{
				{Type, "Type"},
				{Operator, "="},
				{Type, "string"},
			},
		},
		{
			name: "java annotation interface declaration remains a type",
			lang: javaLang,
			src:  "@interface result {}",
			want: []tok{
				{Tag, "@interface"},
				{Type, "result"},
				{Punct, "{"},
				{Punct, "}"},
			},
		},
		{
			name: "objc forward class declaration remains a type",
			lang: objcLang,
			src:  "@class result;",
			want: []tok{
				{Keyword, "@class"},
				{Type, "result"},
				{Punct, ";"},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spans, _ := test.lang.line(nil, test.src, 0)
			if got := tokens(test.src, spans); !equalTokens(got, test.want) {
				t.Fatalf("tokens = %v, want %v", got, test.want)
			}
		})
	}
}
