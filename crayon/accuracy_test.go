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
			{Keyword, "return"}, {Regex, "/foo/g"}, {Punct, ";"},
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
			want: []tok{{Attribute, "@dataclass"}},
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
				{Punct, "<"},
				{Tag, "p"},
				{Punct, ">"},
				{Punct, "{"},
				{Keyword, "@html"},
				{Punct, "}"},
				{Punct, "</"},
				{Tag, "p"},
				{Punct, ">"},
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
		{Punct, "<"},
		{Tag, "p"},
		{Punct, ">"},
		{Tag, "<?php"},
		{Keyword, "echo"},
		{Constant, "$name"},
		{Punct, ";"},
		{Tag, "?>"},
		{Punct, "</"},
		{Tag, "p"},
		{Punct, ">"},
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

// TestAuditRegressions verifies consolidated single-line, multi-line,
// detection, and bounds edge cases across languages.
func TestAuditRegressions(t *testing.T) {
	t.Run("single-line spans", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			lang *Language
			src  string
			want []tok
		}{
			{"html doctype bare lt", htmlLang, `<!DOCTYPE html><p>if a < b</p>`, []tok{{Constant, "<!DOCTYPE html"}, {Punct, ">"}, {Punct, "<"}, {Tag, "p"}, {Punct, ">"}, {Operator, "<"}, {Punct, "</"}, {Tag, "p"}, {Punct, ">"}}},
			{"html unquoted attr quote", htmlLang, `<img title=foo"/>`, []tok{{Punct, "<"}, {Tag, "img"}, {Attribute, "title"}, {Operator, "="}, {String, `foo"`}, {Punct, "/>"}}},
			{"html unquoted onclick", htmlLang, `<div onclick=tap>Hi</div>`, []tok{{Punct, "<"}, {Tag, "div"}, {Attribute, "onclick"}, {Operator, "="}, {String, "tap"}, {Punct, ">"}, {Punct, "</"}, {Tag, "div"}, {Punct, ">"}}},
			{"shell nested cmdsub", shellLang, `echo "$(echo "nested")"`, []tok{{Function, "echo"}, {String, `"`}, {Punct, "$("}, {Function, "echo"}, {String, `"nested"`}, {Punct, ")"}, {String, `"`}}},
			{"csharp verbatim", csharpLang, `var s = $@"hi {ok ? "yes" : "no"}";`, []tok{{Keyword, "var"}, {Operator, "="}, {String, `$@"hi `}, {Punct, "{"}, {Operator, "?"}, {String, `"yes"`}, {Operator, ":"}, {String, `"no"`}, {Punct, "}"}, {String, `"`}, {Punct, ";"}}},
			{"csharp multi-dollar", csharpLang, `var j = $$"""{"a": {{x + 1}}}""";`, []tok{{Keyword, "var"}, {Operator, "="}, {String, `$$"""{"a": `}, {Punct, "{{"}, {Operator, "+"}, {Number, "1"}, {Punct, "}}"}, {String, `}"""`}, {Punct, ";"}}},
			{"svelte expr attr", svelteLang, `<button disabled={loading}>{count + 1}</button>`, []tok{{Punct, "<"}, {Tag, "button"}, {Attribute, "disabled"}, {Operator, "="}, {Punct, "{"}, {Punct, "}"}, {Punct, ">"}, {Punct, "{"}, {Operator, "+"}, {Number, "1"}, {Punct, "}"}, {Punct, "</"}, {Tag, "button"}, {Punct, ">"}}},
			{"go build directive", goLang, `//go:build linux`, []tok{{Directive, "//go:build"}, {Doc, " linux"}}},
			{"go dot5 float", goLang, `x := .5`, []tok{{Operator, ":="}, {Number, ".5"}}},
			{"css media hover var", cssLang, `@media (min-width: 768px) { a:hover { color: #ff00aa; gap: var(--gap); } }`, []tok{{Keyword, "@media"}, {Punct, "("}, {Key, "min-width"}, {Operator, ":"}, {Number, "768"}, {Type, "px"}, {Punct, ")"}, {Punct, "{"}, {Tag, "a"}, {Operator, ":"}, {Attribute, "hover"}, {Punct, "{"}, {Key, "color"}, {Operator, ":"}, {Punct, "#"}, {String, "ff00aa"}, {Punct, ";"}, {Key, "gap"}, {Operator, ":"}, {Function, "var"}, {Punct, "("}, {Constant, "--gap"}, {Punct, ")"}, {Punct, ";"}, {Punct, "}"}, {Punct, "}"}}},
			{"cpp digit sep", cppLang, `int n = 1'000'000 + 0xDEAD'BEEF;`, []tok{{Type, "int"}, {Operator, "="}, {Number, "1'000'000"}, {Operator, "+"}, {Number, "0xDEAD'BEEF"}, {Punct, ";"}}},
			{"cpp LR raw", cppLang, `auto s = LR"d(a)b)d";`, []tok{{Keyword, "auto"}, {Operator, "="}, {String, `LR"d(a)b)d"`}, {Punct, ";"}}},
			{"kotlin raw triple", kotlinLang, `val s = """C:\"""`, []tok{{Keyword, "val"}, {Operator, "="}, {String, `"""C:\"""`}}},
			{"ruby ivars", rubyLang, `@x = @@count`, []tok{{Property, "@x"}, {Operator, "="}, {Property, "@@count"}}},
			{"ruby =~ regex", rubyLang, `s =~ /foo/`, []tok{{Operator, "=~"}, {Regex, "/foo/"}}},
			{"nix escape", nixLang, "''line1''\\nline2''", []tok{{String, "''line1"}, {Escape, `''\n`}, {String, "line2''"}}},
			{"powershell escape", powershellLang, "\"`0123`u{1F600}\"", []tok{{String, `"`}, {Escape, "`0"}, {String, "123"}, {Escape, "`u{1F600}"}, {String, `"`}}},
			{"php curly interp", phpLang, `"hi {$obj->prop}"`, []tok{{String, `"hi `}, {Punct, "{"}, {Constant, "$obj"}, {Operator, "->"}, {Property, "prop"}, {Punct, "}"}, {String, `"`}}},
			{"vue nested mustache", vueLang, `<p>{{ { a: "}}" } }}</p>`, []tok{{Punct, "<"}, {Tag, "p"}, {Punct, ">"}, {Punct, "{{"}, {Punct, "{"}, {Key, "a"}, {Operator, ":"}, {String, `"}}"`}, {Punct, "}"}, {Punct, "}}"}, {Punct, "</"}, {Tag, "p"}, {Punct, ">"}}},
			{"c error msg", cLang, `#error don't compile`, []tok{{Keyword, "#"}, {Keyword, "error"}, {String, "don't compile"}}},
			{"d non-nested /* */", dLang, `/* /* */ int x;`, []tok{{Comment, "/* /* */"}, {Type, "int"}, {Punct, ";"}}},
		} {
			sp, st := tc.lang.line(nil, tc.src, 0)
			if st&(stateOpenMask|stateJSXMask) != 0 {
				t.Errorf("%s left open state %#x", tc.name, uint64(st))
			}
			if got := tokens(tc.src, sp); !equalTokens(got, tc.want) {
				t.Errorf("%s = %v, want %v", tc.name, got, tc.want)
			}
		}

		// Spot token assertions where checking every punct token is noise.
		for _, tc := range []struct {
			name string
			lang *Language
			src  string
			has  []tok
			not  []tok
		}{
			{"shell brace & flag", shellLang, `echo "${#arr[@]}" --flag=1`, []tok{{Function, "echo"}, {Operator, "#"}, {Constant, "arr"}}, []tok{{Key, "flag"}}},
			{"ts ternary & private", typescriptLang, `this.#run?.(); const x = ok ? { default: 1 } : { b: 2 };`, []tok{{Function, "#run"}, {Key, "default"}, {Key, "b"}}, nil},
			{"go dot-types & printf", goLang, `fmt.Sprintf("%+v %% https://a.com/a%2fb", x); _ = r.Width*r.Height`, []tok{{Escape, "%+v"}, {Escape, "%%"}}, []tok{{Escape, "%2f"}, {Type, "Height"}}},
			{"rust raw ident & format", rustLang, `let r#type = self.collect::<Vec<_>>(); format!("{0:08x} {{esc}}", 1)`, []tok{{Builtin, "self"}, {Function, "collect"}, {Macro, "format!"}, {Escape, "{0:08x}"}}, []tok{{Keyword, "type"}}},
			{"rust range & float", rustLang, `for i in 0..10 { let x = pair.0.1; }`, []tok{{Number, "10"}}, []tok{{Number, ".10"}, {Number, ".0"}}},
			{"tsx generic & jsx", typescriptJSX, `const f = <const T = string>(x: T) => x; router.delete<User>(id)`, nil, []tok{{Tag, "T"}, {Tag, "User"}}},
			{"js postfix div & regex", javascriptLang, `const v = a++ / 2; const r = /foo/g; cond?!a:b`, []tok{{Regex, "/foo/g"}}, []tok{{Key, "a"}}},
			{"css url & scss var", cssLang, `$primary-color: #3498db; background: url(https://example.com/a.png);`, []tok{{Constant, "$primary-color"}}, []tok{{Key, "https"}}},
			{"yaml url & apostrophe", yamlLang, `name: Don't run; url: https://example.com/?a=1&b=2`, nil, []tok{{Tag, "&b"}}},
			{"sql dollar quote", sqlLang, `CREATE FUNCTION f() RETURNS varchar AS $body$ SELECT NULL; $body$`, []tok{{Type, "varchar"}, {String, "$body$ SELECT NULL; $body$"}}, nil},
			{"asm awk objc batch vim", asmLang, `MOV RAX, RBX`, []tok{{Function, "MOV"}, {Builtin, "RAX"}}, nil},
			{"awk regex", awkLang, `/foo"bar/ { print $1 }`, []tok{{Regex, `/foo"bar/`}}, nil},
			{"objc true", objcLang, `BOOL ok = true;`, []tok{{Boolean, "true"}}, nil},
			{"batch rem", batchLang, `REM a comment`, []tok{{Comment, "REM a comment"}}, nil},
			{"vim single quote", vimLang, `let a = 'it''s' | let b = '\'`, []tok{{Escape, `''`}}, nil},
			{"crystal atom & op", crystalLang, `x*=2; y = :ok; @v = x*(a+b)`, []tok{{Constant, ":ok"}, {Constant, "@v"}}, []tok{{Function, "x*"}}},
			{"dockerfile onbuild", dockerfileLang, `ONBUILD RUN echo hi`, []tok{{Keyword, "RUN"}}, nil},
			{"heex tags & assigns", eexLang, `<.button class={@cls}>{@title}</.button>`, []tok{{Tag, ".button"}, {Attribute, "@cls"}, {Attribute, "@title"}}, nil},
		} {
			sp, _ := tc.lang.line(nil, tc.src, 0)
			got := tokens(tc.src, sp)
			for _, w := range tc.has {
				if !hasTok(got, w) {
					t.Errorf("%s missing %v in %v", tc.name, w, got)
				}
			}
			for _, b := range tc.not {
				if hasTok(got, b) {
					t.Errorf("%s unexpectedly had %v in %v", tc.name, b, got)
				}
			}
		}
	})

	t.Run("multi-line & embeds", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			lang  *Language
			lines []string
			line  int
			want  []tok
		}{
			{"xml cdata", xmlLang, []string{"<![CDATA[hello", "<notATag>]]><p>ok</p>"}, 1, []tok{{Punct, "]]>"}, {Tag, "p"}}},
			{"js regex after comments", javascriptLang, []string{"const re = // note", "  // full line", "  /foo/g;"}, 2, []tok{{Regex, "/foo/g"}}},
			{"js multiline interp", javascriptLang, []string{"const s = `hi ${", "  items.map(x => x + 1)", "} end`;"}, 1, []tok{{Function, "map"}, {Number, "1"}}},
			{"jsx multiline tag comments", typescriptJSX, []string{`const el = <List<() => void>`, `  // note`, `  title="first`, `second"`, `/>;`}, 4, []tok{{Punct, ";"}}},
			{"html attr > & data-type", htmlLang, []string{`<script data-type="application/json">`, `const x = "</scripting>";`, `</script>`, `<![CDATA[`, `<script>fake`, `]]>`}, 1, []tok{{Keyword, "const"}}},
			{"vue multiline setup ts", vueLang, []string{`<script`, `  setup`, `  lang="ts"`, `>`, `interface User { id: number }`, `</script>`}, 4, []tok{{Keyword, "interface"}, {Type, "number"}}},
			{"md 6-backtick fence", markdownLang, []string{"Start with ``` mid-line.", "# Heading", "``````python", "def f(): return 1", "```", "``````"}, 3, []tok{{Keyword, "def"}, {Number, "1"}}},
			{"md heredoc in bash fence", markdownLang, []string{"```bash", "cat <<'EOF'", "if then fi", "EOF", "if true; then echo ok; fi", "```"}, 4, []tok{{Keyword, "if"}}},
			{"shell dotted heredoc", shellLang, []string{"heredoc=<<__HERE.DOC-TAG__", "  body", "__HERE.DOC-TAG__", "if true; then echo ok; fi"}, 3, []tok{{Keyword, "if"}}},
			{"shell multiline ansi-c", shellLang, []string{"s=$'line 1", `it\'s inside`, "line 3'", "if true; then echo ok; fi"}, 1, []tok{{Escape, `\'`}}},
			{"php trailing heredoc", phpPageLang, []string{`<?php $s = <<<end`, `hi $x`, `end . "!"; ?>`, `<p>after</p>`}, 3, []tok{{Tag, "p"}}},
			{"php conflict marker", phpLang, []string{"<?php", "<<<<<<< HEAD", "return 1;"}, 2, []tok{{Keyword, "return"}}},
			{"ruby =begin & perl pod", rubyLang, []string{"=begin", "doc text", "=end", "def f; end"}, 1, []tok{{Doc, "doc text"}}},
			{"perl pod", perlLang, []string{"=head1 NAME", "pod body", "=cut", "sub f {}"}, 3, []tok{{Keyword, "sub"}}},
			{"hcl heredoc", hclLang, []string{"s = <<EOF", "lit $${x} and ${var.x}", "EOF"}, 1, []tok{{Escape, "$${"}, {Punct, "${"}}},
			{"yaml seq scalar", yamlLang, []string{"- key: |", "    line1", "\r", "  other: 2"}, 3, []tok{{Key, "other"}, {Number, "2"}}},
			{"swift raw triple", swiftLang, []string{`let s = #"""`, `inner "quote"`, `"""#`}, 2, []tok{{String, `"""#`}}},
			{"c line-continued string", cLang, []string{`const char *s = "line 1 \`, `line 2"`}, 1, []tok{{String, `line 2"`}}},
			{"php comment ?> & eex triple", eexLang, []string{`<%=user.name%><%end%>`, `<%# a`, `b %>`, `<%= """`, `x %>`, `""" %>`}, 4, []tok{{String, `x %>`}}},
		} {
			idx := indexLines(t, tc.lang, tc.lines)
			got := spansOf(idx.Line(tc.line+1), tc.lines[tc.line])
			for _, w := range tc.want {
				if !hasTok(got, w) {
					t.Errorf("%s line %d missing %v in %v", tc.name, tc.line+1, w, got)
				}
			}
		}

		// Detect & shebang hardening.
		for _, dc := range []struct {
			path, first string
			want        *Language
		}{
			{"DOCKERFILE", "", dockerfileLang},
			{`src\Dockerfile`, "", dockerfileLang},
			{"MAKEFILE", "", makefileLang},
			{"cmakelists.txt", "", cmakeLang},
			{".gitconfig", "", gitconfigLang},
			{"Justfile", "", justLang},
			{"Jenkinsfile", "", groovyLang},
			{"Podfile", "", rubyLang},
			{"script", "#!python3", pythonLang},
			{"script", "#!/usr/bin/env -S PYTHONPATH=src ruby", rubyLang},
			{"script", "#!/usr/bin/custom-tool --shell=/bin/bash", nil},
		} {
			if got := Detect(dc.path, dc.first); got != dc.want {
				t.Errorf("Detect(%q, %q) = %v, want %v", dc.path, dc.first, name(got), name(dc.want))
			}
		}

		// Windowed 1M line base anchoring & span clamping.
		b := NewIndexBuilderCap(goLang, 64)
		for ln := 1_000_000; ln < 1_000_064; ln++ {
			b.Add(`func f() { _ = "ok" }`, ln)
		}
		idx := b.Build()
		if idx.Bytes() > 16<<10 || idx.Line(999_999) != nil || !hasTok(spansOf(idx.Line(1_000_000), `func f() { _ = "ok" }`), tok{Keyword, "func"}) {
			t.Fatalf("1M windowed base anchoring failed: bytes=%d", idx.Bytes())
		}

		longComment := "// " + strings.Repeat("a", 20000)
		cb := NewIndexBuilder(goLang)
		cb.Add(longComment, 1)
		toks := cb.Build().Line(1)
		if len(toks) != 2 {
			t.Fatalf("clamped tokens = %d, want 2", len(toks))
		}
		if s, e, cls := toks[0].Unpack(); s != 0 || e != slab.TokenMaxLen || cls != Comment {
			t.Fatalf("clamped[0] = (%d,%d,%v), want (0,%d,Comment)", s, e, cls, slab.TokenMaxLen)
		}
		if s, e, cls := toks[1].Unpack(); s != slab.TokenMaxLen || e != slab.TokenMax || cls != Comment {
			t.Fatalf("clamped[1] = (%d,%d,%v), want (%d,%d,Comment)", s, e, cls, slab.TokenMaxLen, slab.TokenMax)
		}

		// Huge minified line keeps open block comment state and emits spans
		// past slab.TokenMax (only packed Index tokens are capped).
		longMin := strings.Repeat("a + ", 5000) + "/* open"
		sp, st := goLang.line(nil, longMin, 0)
		if !st.inBlock() {
			t.Fatalf("expected open block comment state past slab.TokenMax")
		}
		sawPast := false
		for _, s := range sp {
			if s.Start > slab.TokenMax {
				sawPast = true
			}
		}
		if !sawPast {
			t.Fatalf("expected spans past slab.TokenMax on %d-byte line", len(longMin))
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
				{Attribute, "@interface"},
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

func TestJSONNeutralPunctuation(t *testing.T) {
	// JSON/JSON5 keep keys, strings, numbers, booleans, and comments colored
	// while delimiters/operators stay Plain, matching the reference query.
	cases := []struct {
		name string
		lang *Language
		src  string
		want []tok
	}{
		{"json", jsonLang, `{"a": [1, -2, true, null], "b": "x"} // tail`, []tok{
			{Key, `"a"`},
			{Number, "1"},
			{Number, "2"},
			{Boolean, "true"},
			{Constant, "null"},
			{Key, `"b"`},
			{String, `"x"`},
			{Comment, "// tail"},
		}},
		{"json5", json5Lang, `{ key: 'val', n: -Infinity, ok: true } // c`, []tok{
			{Constant, "key"}, {String, "'val'"}, {Constant, "Infinity"}, {Boolean, "true"}, {Comment, "// c"},
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for _, generic := range []bool{false, true} {
				oldFS := tc.lang.fastScan
				if generic {
					tc.lang.fastScan = fsNone
				}
				s := NewScanner(tc.lang)
				sp := s.ScanLine(nil, tc.src)
				tc.lang.fastScan = oldFS
				got := tokens(tc.src, sp)
				for _, w := range tc.want {
					if !hasTok(got, w) {
						t.Fatalf("generic=%v missing %v in %v", generic, w, got)
					}
				}
				for _, s := range sp {
					if s.Class == Punct || s.Class == Operator {
						t.Fatalf("generic=%v emitted %v for %q", generic, s, tc.src[s.Start:s.End])
					}
				}
			}
		})
	}
}

// TestCFamilyPreprocessorAndBuiltins verifies C-family preprocessor keywords,
// C compiler builtins stay Plain, and HTML doctype spans stay one Constant.
func TestCFamilyPreprocessorAndBuiltins(t *testing.T) {
	for _, tc := range []struct {
		name string
		lang *Language
		src  string
	}{
		{"c", cLang, `#include <stdio.h>`},
		{"cpp", cppLang, `#include <vector>`},
		{"objc", objcLang, `#import <Foundation/Foundation.h>`},
		{"cuda", cudaLang, `#include <cuda_runtime.h>`},
		{"glsl", glslLang, `#version 450 core`},
		{"hlsl", hlslLang, `#include "common.hlsli"`},
	} {
		got := lineToks(tc.lang, tc.src)
		if !hasTok(got, tok{Keyword, "#"}) || !hasTok(got, tok{Keyword, tc.src[1:strings.IndexByte(tc.src, ' ')]}) {
			t.Errorf("%s preprocessor = %v", tc.name, got)
		}
		if hasTok(got, tok{Directive, "#"}) {
			t.Errorf("%s preprocessor still Directive: %v", tc.name, got)
		}
	}

	got := lineToks(cLang, `unsigned head = __atomic_load_n(&r->head, __ATOMIC_RELAXED);`)
	if !hasTok(got, tok{Function, "__atomic_load_n"}) {
		t.Errorf("C atomic call = %v", got)
	}
	if hasTok(got, tok{Constant, "__ATOMIC_RELAXED"}) || hasTok(got, tok{Number, "__ATOMIC_RELAXED"}) {
		t.Errorf("C compiler builtin overcolored = %v", got)
	}
	got = lineToks(cppLang, `auto x = __ATOMIC_RELEASE;`)
	if hasTok(got, tok{Constant, "__ATOMIC_RELEASE"}) {
		t.Errorf("C++ compiler builtin overcolored = %v", got)
	}

	doctype := `<!DOCTYPE HTML PUBLIC "-//W3C//DTD HTML 4.01//EN" "http://www.w3.org/TR/html4/strict.dtd">`
	got = lineToks(htmlLang, doctype)
	if !equalTokens(got[:len(got)-1], []tok{{Constant, doctype[:len(doctype)-1]}}) || got[len(got)-1] != (tok{Punct, ">"}) {
		t.Errorf("long doctype = %v", got)
	}
}

// TestJavaAndObjCAccuracyRules verifies Java import/package identifiers stay
// Plain while declarations and method calls keep their roles, and Objective-C
// property declaration names are Properties.
func TestJavaAndObjCAccuracyRules(t *testing.T) {
	got := lineToks(javaLang, `import java.util.Optional;`)
	if hasTok(got, tok{Type, "Optional"}) {
		t.Errorf("java import Optional overcolored: %v", got)
	}
	got = lineToks(javaLang, `public Optional<String> get(String key) { return slots.stream().filter(key::equals).findFirst(); }`)
	for _, w := range []tok{{Type, "Optional"}, {Type, "String"}, {Function, "get"}, {Function, "stream"}, {Function, "filter"}, {Function, "findFirst"}} {
		if !hasTok(got, w) {
			t.Errorf("java declaration missing %v in %v", w, got)
		}
	}
	if hasTok(got, tok{Function, "equals"}) {
		t.Errorf("java method reference overcolored: %v", got)
	}

	got = lineToks(objcLang, `@property (copy) NSString *name;`)
	if !hasTok(got, tok{Property, "name"}) || !hasTok(got, tok{Type, "NSString"}) {
		t.Errorf("objc property declaration = %v", got)
	}
}
