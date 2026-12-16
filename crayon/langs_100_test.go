package crayon

import (
	"strings"
	"sync"
	"testing"
)

// TestHundredLanguageRegistry verifies exact table count, zero extension or
// filename collisions across all 100 registered languages, and zero duplicate,
// overlapping, or unmatchable words across all 100 tables plus internal
// template-expression tables.
func TestHundredLanguageRegistry(t *testing.T) {
	if got := len(Languages()); got != 100 {
		t.Fatalf("len(Languages()) = %d, want 100", got)
	}

	seenExt := make(map[string]string, 256)
	seenFile := make(map[string]string, 64)
	for _, l := range languages {
		if l == nil || l.name == "" {
			t.Fatalf("invalid language entry: %#v", l)
		}
		for _, ext := range l.Extensions() {
			lo := strings.ToLower(ext)
			if !strings.HasPrefix(lo, ".") || len(lo) < 2 {
				t.Errorf("%s: malformed extension %q", l.name, ext)
			}
			if prev, dup := seenExt[lo]; dup {
				t.Errorf("extension collision %q between %s and %s", lo, prev, l.name)
			}
			seenExt[lo] = l.name
		}
		for _, file := range l.Filenames() {
			lo := strings.ToLower(file)
			if prev, dup := seenFile[lo]; dup {
				t.Errorf("filename collision %q between %s and %s", lo, prev, l.name)
			}
			seenFile[lo] = l.name
		}
	}

	allTables := append([]*Language(nil), languages...)
	allTables = append(allTables, jinjaExprLang, handlebarsExprLang, liquidExprLang)

	for _, l := range allTables {
		seenWords := make(map[string]Class, 128)
		lists := []struct {
			cls   Class
			words string
		}{
			{Keyword, l.wordSection(0)},
			{Type, l.wordSection(1)},
			{Constant, l.wordSection(2)},
			{Boolean, l.wordSection(3)},
		}
		for _, list := range lists {
			for _, w := range strings.Fields(list.words) {
				key := w
				if l.hasFlag(lfNoCase) {
					key = strings.ToLower(w)
				}
				if prev, dup := seenWords[key]; dup {
					t.Errorf("%s: duplicate/overlapping word %q (%v vs %v)", l.name, w, prev, list.cls)
				}
				seenWords[key] = list.cls

				// Verify the language's own scanner actually emits the expected
				// class for this word (catches missing hyphen or litWordSuffix).
				if l.hasFlag(lfMarkup) || l.literals&litDiff != 0 || l == dockerfileLang {
					continue
				}
				// PowerShell $true/$false/$null start with '$'; check directly.
				got, _ := l.line(nil, w, 0)
				if !hasTok(tokens(w, got), tok{list.cls, w}) {
					// Words that double as lineCmt (e.g. REM) are checked separately.
					t.Errorf("%s: word %q did not scan as %v; got %v", l.name, w, list.cls, tokens(w, got))
				}
			}
		}
	}
}

// TestNew31DetectFenceAndShebang checks extensions (lowercase and uppercase),
// markdown fence aliases, and shebang detection across config, template, shader,
// and systems languages.
func TestNew31DetectFenceAndShebang(t *testing.T) {
	extCases := []struct {
		path string
		want *Language
	}{
		{"src/pages/index.astro", astroLang},
		{"src/pages/INDEX.ASTRO", astroLang},
		{"templates/base.jinja", jinjaLang},
		{"templates/base.jinja2", jinjaLang},
		{"templates/base.j2", jinjaLang},
		{"templates/page.njk", jinjaLang},
		{"templates/page.twig", jinjaLang},
		{"templates/PAGE.TWIG", jinjaLang},
		{"views/user.hbs", handlebarsLang},
		{"views/user.handlebars", handlebarsLang},
		{"views/user.mustache", handlebarsLang},
		{"app/views/show.html.erb", erbLang},
		{"views/index.ejs", ejsLang},
		{"sections/hero.liquid", liquidLang},
		{"changes/fix.diff", diffLang},
		{"changes/fix.patch", diffLang},
		{"docs/intro.rst", rstLang},
		{"docs/manual.adoc", asciidocLang},
		{"docs/manual.asciidoc", asciidocLang},
		{"paper/main.typ", typstLang},
		{"docs/arch.mmd", mermaidLang},
		{"docs/arch.mermaid", mermaidLang},
		{"src/app.gleam", gleamLang},
		{"src/main.odin", odinLang},
		{"kernels/matmul.mojo", mojoLang},
		{"kernels/matmul.🔥", mojoLang},
		{"scripts/game.luau", luauLang},
		{"scenes/player.gd", gdscriptLang},
		{"shaders/pbr.glsl", glslLang},
		{"shaders/pbr.vert", glslLang},
		{"shaders/pbr.frag", glslLang},
		{"shaders/pbr.geom", glslLang},
		{"shaders/pbr.tesc", glslLang},
		{"shaders/pbr.tese", glslLang},
		{"shaders/pbr.comp", glslLang},
		{"shaders/pbr.wgsl", wgslLang},
		{"shaders/pbr.hlsl", hlslLang},
		{"shaders/common.hlsli", hlslLang},
		{"shaders/post.fx", hlslLang},
		{"shaders/post.fxh", hlslLang},
		{"prisma/schema.prisma", prismaLang},
		{"deploy/service.cue", cueLang},
		{"policy/authz.rego", regoLang},
		{"k8s/app.jsonnet", jsonnetLang},
		{"k8s/util.libsonnet", jsonnetLang},
		{"config/zellij.kdl", kdlLang},
		{"scripts/build.nu", nushellLang},
		{"idl/users.thrift", thriftLang},
		{"rtl/counter.vhd", vhdlLang},
		{"rtl/counter.vhdl", vhdlLang},
		{"wasm/add.wat", watLang},
		{"wasm/add.wast", watLang},
		{"ir/module.ll", llvmLang},
		{"src/hello.pas", pascalLang},
		{"src/unit.pp", pascalLang},
		{"src/app.dpr", pascalLang},
		{"src/app.lpr", pascalLang},
		{"src/Module.vb", vbLang},
		{"scripts/run.vbs", vbLang},
		{"macros/sheet.bas", vbLang},
	}
	for _, tc := range extCases {
		if got := Detect(tc.path, ""); got != tc.want {
			t.Errorf("Detect(%q) = %v, want %v", tc.path, name(got), name(tc.want))
		}
	}

	fenceCases := []struct {
		tag  string
		want *Language
	}{
		{"astro", astroLang},
		{"jinja", jinjaLang},
		{"jinja2", jinjaLang},
		{"j2", jinjaLang},
		{"njk", jinjaLang},
		{"nunjucks", jinjaLang},
		{"twig", jinjaLang},
		{"handlebars", handlebarsLang},
		{"hbs", handlebarsLang},
		{"mustache", handlebarsLang},
		{"erb", erbLang},
		{"ejs", ejsLang},
		{"liquid", liquidLang},
		{"diff", diffLang},
		{"patch", diffLang},
		{"rst", rstLang},
		{"restructuredtext", rstLang},
		{"asciidoc", asciidocLang},
		{"adoc", asciidocLang},
		{"typst", typstLang},
		{"typ", typstLang},
		{"mermaid", mermaidLang},
		{"mmd", mermaidLang},
		{"gleam", gleamLang},
		{"odin", odinLang},
		{"mojo", mojoLang},
		{"luau", luauLang},
		{"gdscript", gdscriptLang},
		{"gd", gdscriptLang},
		{"glsl", glslLang},
		{"vert", glslLang},
		{"frag", glslLang},
		{"geom", glslLang},
		{"comp", glslLang},
		{"wgsl", wgslLang},
		{"hlsl", hlslLang},
		{"fx", hlslLang},
		{"prisma", prismaLang},
		{"cue", cueLang},
		{"rego", regoLang},
		{"jsonnet", jsonnetLang},
		{"libsonnet", jsonnetLang},
		{"kdl", kdlLang},
		{"nushell", nushellLang},
		{"nu", nushellLang},
		{"thrift", thriftLang},
		{"vhdl", vhdlLang},
		{"vhd", vhdlLang},
		{"wat", watLang},
		{"wast", watLang},
		{"wasm", watLang},
		{"llvm", llvmLang},
		{"ll", llvmLang},
		{"pascal", pascalLang},
		{"pas", pascalLang},
		{"delphi", pascalLang},
		{"vb", vbLang},
		{"vbnet", vbLang},
		{"vb.net", vbLang},
		{"vba", vbLang},
		{"vbs", vbLang},
		{"visualbasic", vbLang},
	}
	for _, tc := range fenceCases {
		if got := fenceTag(tc.tag); got != tc.want {
			t.Errorf("fenceTag(%q) = %v, want %v", tc.tag, name(got), name(tc.want))
		}
	}

	shebangCases := []struct {
		first string
		want  *Language
	}{
		{"#!/usr/bin/env mojo", mojoLang},
		{"#!/usr/bin/env luau", luauLang},
		{"#!/usr/bin/env nu", nushellLang},
		{"#!/usr/bin/nushell", nushellLang},
	}
	for _, tc := range shebangCases {
		if got := Detect("script", tc.first); got != tc.want {
			t.Errorf("Detect(shebang %q) = %v, want %v", tc.first, name(got), name(tc.want))
		}
	}
}

// TestNew31ZeroAlloc verifies that Detect and line allocate 0 bytes on the hot
// path across template, markup, config, shader, and systems languages (including
// multi-byte .🔥).
func TestNew31ZeroAlloc(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping alloc count in short mode")
	}
	new31 := []struct {
		path string
		lang *Language
		line string
	}{
		{"a.astro", astroLang, `<Card title={title}>hello</Card>`},
		{"a.jinja2", jinjaLang, `<div class="x">hello</div>`},
		{"a.hbs", handlebarsLang, `<div class="x">hello</div>`},
		{"a.erb", erbLang, `<div class="x">hello</div>`},
		{"a.ejs", ejsLang, `<div class="x">hello</div>`},
		{"a.liquid", liquidLang, `<div class="x">hello</div>`},
		{"a.diff", diffLang, `@@ -1,2 +1,3 @@ func main()`},
		{"a.rst", rstLang, "Use :ref:`intro` and ``code`` and **bold**"},
		{"a.adoc", asciidocLang, `== Section with *bold* and _italic_`},
		{"a.typ", typstLang, `#let greet(name) = "hi" // note`},
		{"a.mmd", mermaidLang, `flowchart LR`},
		{"a.gleam", gleamLang, `pub fn double(n: Int) -> Result(Int, String)`},
		{"a.odin", odinLang, `add :: proc(a, b: i32) -> bool { return true }`},
		{"a.🔥", mojoLang, `fn scale(borrowed v: Float32) raises -> Float32:`},
		{"a.luau", luauLang, "local msg = `hi {name}`"},
		{"a.gd", gdscriptLang, `@export var speed: float = 200.0`},
		{"a.glsl", glslLang, `uniform mat4 uModelView; gl_Position = vec4(1.0f);`},
		{"a.wgsl", wgslLang, `@vertex fn vs_main(@location(0) p: vec3f) -> vec4f`},
		{"a.hlsl", hlslLang, `Texture2D albedoMap : register(t0);`},
		{"a.prisma", prismaLang, `model User { id Int @id @@index([id]) }`},
		{"a.cue", cueLang, `image: "repo/\(name):latest"`},
		{"a.rego", regoLang, `default allow := false`},
		{"a.jsonnet", jsonnetLang, `local x = if true then std.toString(1) else null;`},
		{"a.kdl", kdlLang, `server host="127.0.0.1" tls=true fallback=null`},
		{"a.nu", nushellLang, `export def greet [name: string]: nothing -> string`},
		{"a.thrift", thriftLang, `1: required i64 id, 2: optional string email`},
		{"a.vhd", vhdlLang, `IF clk'event AND clk = '1' THEN done <= TRUE; END IF;`},
		{"a.wat", watLang, `(func $add (param $a i32) (i32.const 42))`},
		{"a.ll", llvmLang, `define dso_local i32 @add(i32 nsw %a, i32 nsw %b)`},
		{"a.pas", pascalLang, `IF Ready THEN Msg := 'It''s ok';`},
		{"a.vb", vbLang, `If name Is Nothing Then Return "say ""hi"""`},
	}

	buf := make([]Span, 0, 64)
	for _, tc := range new31 {
		// Warm lazy prepared cache once before measuring hot-path allocs.
		buf, _ = tc.lang.line(buf[:0], tc.line, 0)

		if a := testing.AllocsPerRun(50, func() {
			if Detect(tc.path, "") != tc.lang {
				t.Fatalf("unexpected detect for %s", tc.path)
			}
		}); a != 0 {
			t.Errorf("Detect(%q) allocs = %.1f, want 0", tc.path, a)
		}
		if a := testing.AllocsPerRun(50, func() {
			buf, _ = tc.lang.line(buf[:0], tc.line, 0)
		}); a != 0 {
			t.Errorf("%s.Line allocs = %.1f, want 0", tc.lang.name, a)
		}
	}
}

// TestAll31NewLanguages exercises multi-line constructs, comments, strings,
// escapes, interpolations, embeds, and clean EOF state across all 31 newer
// languages.
func TestAll31NewLanguages(t *testing.T) {
	type lineCheck struct {
		line  int
		exact bool
		toks  []tok
	}
	cases := []struct {
		name   string
		lang   *Language
		lines  []string
		checks []lineCheck
	}{
		{
			name:  "astro",
			lang:  astroLang,
			lines: []string{"---", "interface Props { title: string }", "const hr = `", "---", "`;", "---", `<Card title={title}>{items.map(x => x)}</Card>`, `<script>const n: number = 1;</script>`},
			checks: []lineCheck{
				{0, true, []tok{{Punct, "---"}}},
				{1, false, []tok{{Keyword, "interface"}, {Type, "string"}}},
				{3, true, []tok{{String, "---"}}},
				{5, true, []tok{{Punct, "---"}}},
				{6, false, []tok{{Tag, "Card"}, {Key, "title"}, {Function, "map"}}},
				{7, false, []tok{{Type, "number"}, {Number, "1"}}},
			},
		},
		{
			name:  "jinja",
			lang:  jinjaLang,
			lines: []string{`{#- multi`, `line comment -#}`, `{%- for x in items if x is not none -%}`, `<a href="{{ url }}">{{ x | upper }}</a>`, `<!-- {{ ignored }} -->`, `{% endfor %}`},
			checks: []lineCheck{
				{0, false, []tok{{Tag, "{#-"}, {Comment, " multi"}}},
				{1, false, []tok{{Comment, "line comment "}, {Tag, "-#}"}}},
				{2, false, []tok{{Tag, "{%-"}, {Keyword, "for"}, {Constant, "none"}, {Tag, "-%}"}}},
				{3, false, []tok{{Tag, "a"}, {Key, "href"}, {Tag, "{{"}, {Tag, "}}"}}},
				{4, true, []tok{{Comment, `<!-- {{ ignored }} -->`}}},
				{5, false, []tok{{Keyword, "endfor"}}},
			},
		},
		{
			name:  "handlebars",
			lang:  handlebarsLang,
			lines: []string{`{{!-- comment with }} inside --}}`, `{{! short }}`, `{{~#each items as |item|~}}`, `<li data-i="{{@index}}">{{{this.html}}}</li>`, `{{~/each~}}`},
			checks: []lineCheck{
				{0, true, []tok{{Tag, "{{!--"}, {Comment, " comment with }} inside "}, {Tag, "--}}"}}},
				{1, true, []tok{{Tag, "{{!"}, {Comment, " short "}, {Tag, "}}"}}},
				{2, false, []tok{{Tag, "{{~"}, {Keyword, "each"}, {Keyword, "as"}, {Tag, "~}}"}}},
				{3, false, []tok{{Tag, "@index"}, {Tag, "{{{"}, {Constant, "this"}, {Tag, "}}}"}}},
			},
		},
		{
			name:  "erb",
			lang:  erbLang,
			lines: []string{`<%# ruby template comment %>`, `<p data-x="<%= @user.name -%>">`, `<% if ready == true %>`, `  <%= "literal %>" %>`, `<% end %>`, `</p>`},
			checks: []lineCheck{
				{0, true, []tok{{Tag, "<%#"}, {Comment, " ruby template comment "}, {Tag, "%>"}}},
				{1, false, []tok{{Tag, "<%="}, {Constant, "@user"}, {Tag, "-%>"}}},
				{2, false, []tok{{Keyword, "if"}, {Boolean, "true"}}},
				{3, false, []tok{{String, `"literal %>"`}, {Tag, "%>"}}},
			},
		},
		{
			name:  "ejs",
			lang:  ejsLang,
			lines: []string{`<%# ejs comment %>`, `<%_ const ok = true; _%>`, `<%- item.html -%>`, `<% // don't break %>`, `<div><%= ` + "`%>`" + ` %></div>`},
			checks: []lineCheck{
				{0, false, []tok{{Comment, " ejs comment "}}},
				{1, false, []tok{{Tag, "<%_"}, {Keyword, "const"}, {Boolean, "true"}, {Tag, "_%>"}}},
				{2, false, []tok{{Tag, "<%-"}, {Tag, "-%>"}}},
				{3, false, []tok{{Comment, "// don't break "}, {Tag, "%>"}}},
				{4, false, []tok{{String, "`%>`"}, {Tag, "div"}}},
			},
		},
		{
			name:  "liquid",
			lang:  liquidLang,
			lines: []string{`{%- assign ok = true -%}`, `{% if item == nil %}`, `  <span>{{- item.title -}}</span>`, `{% endif %}`},
			checks: []lineCheck{
				{0, false, []tok{{Tag, "{%-"}, {Keyword, "assign"}, {Boolean, "true"}, {Tag, "-%}"}}},
				{1, false, []tok{{Keyword, "if"}, {Constant, "nil"}}},
				{2, false, []tok{{Tag, "{{-"}, {Tag, "-}}"}}},
			},
		},
		{
			name:  "diff",
			lang:  diffLang,
			lines: []string{`diff --git a/x.go b/x.go`, `index 111..222 100644`, `--- a/x.go`, `+++ b/x.go`, `@@ -1,2 +1,2 @@ func main()`, ` context`, `-removed`, `+added`, `\ No newline at end of file`},
			checks: []lineCheck{
				{0, true, []tok{{Keyword, "diff --git a/x.go b/x.go"}}},
				{2, true, []tok{{Keyword, "--- a/x.go"}}},
				{3, true, []tok{{Keyword, "+++ b/x.go"}}},
				{4, true, []tok{{Tag, "@@ -1,2 +1,2 @@"}, {Comment, "func main()"}}},
				{5, true, nil},
				{6, true, []tok{{Operator, "-removed"}}},
				{7, true, []tok{{String, "+added"}}},
				{8, true, []tok{{Comment, `\ No newline at end of file`}}},
			},
		},
		{
			name:  "rst",
			lang:  rstLang,
			lines: []string{`.. note::`, "Use :ref:`intro` and ``code`` and **bold** with snake_case_ok"},
			checks: []lineCheck{
				{0, true, []tok{{Comment, ".. note::"}}},
				{1, false, []tok{{Constant, ":ref"}, {String, "``code``"}, {String, "**bold**"}}},
			},
		},
		{
			name:  "asciidoc",
			lang:  asciidocLang,
			lines: []string{`= Document Title`, `////`, `hidden *block*`, `////`, `== Section`, `// trailing note`, "Run `twig` for *bold*"},
			checks: []lineCheck{
				{0, true, []tok{{Keyword, "= Document Title"}}},
				{2, true, []tok{{Comment, "hidden *block*"}}},
				{4, true, []tok{{Keyword, "== Section"}}},
				{6, false, []tok{{String, "`twig`"}, {String, "*bold*"}}},
			},
		},
		{
			name:  "typst",
			lang:  typstLang,
			lines: []string{`= Heading`, `/* outer /* inner */ end */`, `#let x = if ok { auto } else { none }`, "```rust", `fn main() {}`, "```"},
			checks: []lineCheck{
				{0, true, []tok{{Keyword, "= Heading"}}},
				{1, true, []tok{{Comment, "/* outer /* inner */ end */"}}},
				{2, false, []tok{{Keyword, "let"}, {Constant, "auto"}, {Constant, "none"}}},
				{4, false, []tok{{Keyword, "fn"}, {Function, "main"}}},
			},
		},
		{
			name:  "mermaid",
			lang:  mermaidLang,
			lines: []string{`%% diagram comment`, `stateDiagram-v2`, `flowchart LR`, `  subgraph Core`, `    A["Box"] --> B`, `  end`},
			checks: []lineCheck{
				{0, true, []tok{{Comment, "%% diagram comment"}}},
				{1, false, []tok{{Keyword, "stateDiagram-v2"}}},
				{2, false, []tok{{Keyword, "flowchart"}, {Constant, "LR"}}},
				{4, false, []tok{{String, `"Box"`}}},
			},
		},
		{
			name:  "gleam",
			lang:  gleamLang,
			lines: []string{`//// module doc`, `/// fn doc`, `@deprecated("old")`, `pub fn ok() -> Result(Int, String) { Ok(1) }`, `let s = "line1`, `line2"`},
			checks: []lineCheck{
				{0, true, []tok{{Doc, "//// module doc"}}},
				{1, true, []tok{{Doc, "/// fn doc"}}},
				{2, false, []tok{{Tag, "@deprecated"}}},
				{3, false, []tok{{Keyword, "pub"}, {Type, "Result"}, {Constant, "Ok"}}},
				{5, true, []tok{{String, `line2"`}}},
			},
		},
		{
			name:  "odin",
			lang:  odinLang,
			lines: []string{`/* a /* b */ c */`, `@require_results`, `add :: proc(x: i32) -> (i32, bool) {`, "  s := `multi", "line`", `  return x, true`, `}`},
			checks: []lineCheck{
				{0, true, []tok{{Comment, "/* a /* b */ c */"}}},
				{1, false, []tok{{Tag, "@require_results"}}},
				{2, false, []tok{{Keyword, "proc"}, {Type, "i32"}, {Type, "bool"}}},
				{4, true, []tok{{String, "line`"}}},
			},
		},
		{
			name:  "mojo",
			lang:  mojoLang,
			lines: []string{`@value`, `struct Vec2:`, `  fn norm(borrowed self) raises -> Float32:`, `    var s = f"x={self.x:.2f} %d"`, `    return 1.0f`},
			checks: []lineCheck{
				{0, false, []tok{{Tag, "@value"}}},
				{1, false, []tok{{Keyword, "struct"}, {Type, "Vec2"}}},
				{2, false, []tok{{Keyword, "fn"}, {Keyword, "borrowed"}, {Keyword, "raises"}, {Type, "Float32"}}},
				{3, false, []tok{{Escape, ":.2f"}, {Escape, "%d"}}},
			},
		},
		{
			name:  "luau",
			lang:  luauLang,
			lines: []string{`export type User = { name: string, ok: boolean }`, `local raw = [=[raw]=]`, "local s = `hi {user.name}!`"},
			checks: []lineCheck{
				{0, false, []tok{{Keyword, "export"}, {Keyword, "type"}, {Type, "boolean"}}},
				{1, false, []tok{{String, "[=[raw]=]"}}},
				{2, false, []tok{{String, "`hi "}, {Punct, "{"}, {Punct, "}"}}},
			},
		},
		{
			name:  "gdscript",
			lang:  gdscriptLang,
			lines: []string{`## Doc comment`, `@export var pos: Vector2 = Vector2.ZERO`, `func run() -> void:`, `  var s = """a`, `b"""`},
			checks: []lineCheck{
				{0, true, []tok{{Doc, "## Doc comment"}}},
				{1, false, []tok{{Tag, "@export"}, {Keyword, "var"}, {Type, "Vector2"}}},
				{4, true, []tok{{String, `b"""`}}},
			},
		},
		{
			name:  "glsl",
			lang:  glslLang,
			lines: []string{`#version 450 core`, `uniform mat4 uMVP;`, `void main() { gl_Position = uMVP * vec4(1.0f); }`},
			checks: []lineCheck{
				{0, false, []tok{{Keyword, "#"}, {Keyword, "version"}}},
				{1, false, []tok{{Keyword, "uniform"}, {Type, "mat4"}}},
				{2, false, []tok{{Constant, "gl_Position"}, {Number, "1.0f"}}},
			},
		},
		{
			name:  "wgsl",
			lang:  wgslLang,
			lines: []string{`/* a /* b */ c */`, `@group(0) @binding(1) var<uniform> u: mat4x4f;`, `@fragment fn fs_main() -> @location(0) vec4f { return vec4f(1.0f); }`},
			checks: []lineCheck{
				{0, true, []tok{{Comment, "/* a /* b */ c */"}}},
				{1, false, []tok{{Tag, "@group"}, {Tag, "@binding"}, {Type, "mat4x4f"}}},
				{2, false, []tok{{Tag, "@fragment"}, {Function, "fs_main"}, {Type, "vec4f"}}},
			},
		},
		{
			name:  "hlsl",
			lang:  hlslLang,
			lines: []string{`#include "common.hlsli"`, `cbuffer CB : register(b0) { float4x4 mvp; };`, `Texture2D tex : register(t0);`},
			checks: []lineCheck{
				{0, false, []tok{{Keyword, "include"}, {String, `"common.hlsli"`}}},
				{1, false, []tok{{Keyword, "cbuffer"}, {Keyword, "register"}, {Type, "float4x4"}}},
				{2, false, []tok{{Type, "Texture2D"}}},
			},
		},
		{
			name:  "prisma",
			lang:  prismaLang,
			lines: []string{`/// Schema doc`, `datasource db { provider = "postgresql" }`, `model User { id Int @id @@index([id]) }`},
			checks: []lineCheck{
				{0, true, []tok{{Doc, "/// Schema doc"}}},
				{1, false, []tok{{Keyword, "datasource"}, {Key, "provider"}}},
				{2, false, []tok{{Keyword, "model"}, {Type, "Int"}, {Tag, "@id"}, {Tag, "@@index"}}},
			},
		},
		{
			name:  "cue",
			lang:  cueLang,
			lines: []string{`package deploy`, `name: string`, `img: "repo/\(name):v1"`},
			checks: []lineCheck{
				{0, false, []tok{{Keyword, "package"}}},
				{1, false, []tok{{Key, "name"}, {Type, "string"}}},
				{2, false, []tok{{Key, "img"}, {Punct, `\(`}, {Punct, `)`}}},
			},
		},
		{
			name:  "rego",
			lang:  regoLang,
			lines: []string{`# policy`, `package authz`, `default allow := false`, `allow if { some x in input; not x.blocked }`, "raw := `a", "b`"},
			checks: []lineCheck{
				{1, false, []tok{{Keyword, "package"}}},
				{2, false, []tok{{Keyword, "default"}, {Boolean, "false"}}},
				{3, false, []tok{{Keyword, "if"}, {Keyword, "some"}, {Keyword, "not"}}},
				{5, true, []tok{{String, "b`"}}},
			},
		},
		{
			name:  "jsonnet",
			lang:  jsonnetLang,
			lines: []string{`# hash comment`, `/* block */`, `local x = if true then std.extVar('k') else null;`, `{ raw: @"a ""b""" }`},
			checks: []lineCheck{
				{0, true, []tok{{Comment, "# hash comment"}}},
				{1, true, []tok{{Comment, "/* block */"}}},
				{2, false, []tok{{Keyword, "local"}, {Constant, "std"}, {Constant, "null"}}},
				{3, false, []tok{{Key, "raw"}, {String, `@"a ""b"""`}}},
			},
		},
		{
			name:  "kdl",
			lang:  kdlLang,
			lines: []string{`/* outer /* inner */ end */`, `node max-conns=128 tls=true fallback=null`, `raw r#"C:\path"#`, `text """`, `hello`, `"""`},
			checks: []lineCheck{
				{0, true, []tok{{Comment, "/* outer /* inner */ end */"}}},
				{1, false, []tok{{Key, "max-conns"}, {Boolean, "true"}, {Constant, "null"}}},
				{2, false, []tok{{String, `r#"C:\path"#`}}},
				{4, true, []tok{{String, "hello"}}},
			},
		},
		{
			name:  "nushell",
			lang:  nushellLang,
			lines: []string{`export def run [p: cell-path]: nothing -> record {`, `  let x = { foo-bar: $p, tag: a#b } # trailing`, `}`},
			checks: []lineCheck{
				{0, false, []tok{{Keyword, "export"}, {Keyword, "def"}, {Type, "cell-path"}, {Type, "record"}}},
				{1, false, []tok{{Key, "foo-bar"}, {Constant, "$p"}, {Comment, "# trailing"}}},
			},
		},
		{
			name:  "thrift",
			lang:  thriftLang,
			lines: []string{`/** User service */`, `struct User { 1: required i64 id, 2: optional string name }`, `service API { oneway void ping() }`},
			checks: []lineCheck{
				{0, true, []tok{{Doc, "/** User service */"}}},
				{1, false, []tok{{Keyword, "struct"}, {Keyword, "required"}, {Type, "i64"}}},
				{2, false, []tok{{Keyword, "service"}, {Keyword, "oneway"}, {Type, "void"}}},
			},
		},
		{
			name:  "vhdl",
			lang:  vhdlLang,
			lines: []string{`-- line comment`, `/* block comment */`, `ENTITY Counter IS`, `  IF clk'event AND clk = '1' THEN`, `    msg := "say ""ok""";`, `  END IF;`},
			checks: []lineCheck{
				{0, true, []tok{{Comment, "-- line comment"}}},
				{1, true, []tok{{Comment, "/* block comment */"}}},
				{2, false, []tok{{Keyword, "ENTITY"}, {Keyword, "IS"}}},
				{3, false, []tok{{Keyword, "IF"}, {Keyword, "AND"}, {String, "'1'"}, {Keyword, "THEN"}}},
				{4, false, []tok{{Escape, `""`}}},
			},
		},
		{
			name:  "wat",
			lang:  watLang,
			lines: []string{`;; line comment`, `(; outer (; inner ;) end ;)`, `(module (func $add (param $x i32) (local.get $x) (i32.const 7)))`},
			checks: []lineCheck{
				{0, true, []tok{{Comment, ";; line comment"}}},
				{1, true, []tok{{Comment, "(; outer (; inner ;) end ;)"}}},
				{2, false, []tok{{Keyword, "module"}, {Constant, "$add"}, {Type, "i32"}, {Number, "7"}}},
			},
		},
		{
			name:  "llvm",
			lang:  llvmLang,
			lines: []string{`; ir comment`, `define dso_local i32 @main(ptr %p) nounwind {`, `  ret i32 zeroinitializer`, `}`},
			checks: []lineCheck{
				{0, true, []tok{{Comment, "; ir comment"}}},
				{1, false, []tok{{Keyword, "define"}, {Type, "i32"}, {Tag, "@main"}, {Type, "ptr"}}},
				{2, false, []tok{{Keyword, "ret"}, {Constant, "zeroinitializer"}}},
			},
		},
		{
			name:  "pascal",
			lang:  pascalLang,
			lines: []string{`// line comment`, `{ brace`, `  comment }`, `(* paren-star *)`, `PROGRAM Demo; VAR s: STRING; BEGIN s := 'it''s'; END.`},
			checks: []lineCheck{
				{1, true, []tok{{Comment, "{ brace"}}},
				{2, true, []tok{{Comment, "  comment }"}}},
				{3, true, []tok{{Comment, "(* paren-star *)"}}},
				{4, false, []tok{{Keyword, "PROGRAM"}, {Type, "STRING"}, {Escape, "''"}}},
			},
		},
		{
			name:  "vb",
			lang:  vbLang,
			lines: []string{`' quote comment`, `REM legacy comment`, `Dim remove As Integer = 1`, `If x Is Nothing Then Return "a""b"`},
			checks: []lineCheck{
				{0, true, []tok{{Comment, "' quote comment"}}},
				{1, true, []tok{{Comment, "REM legacy comment"}}},
				{2, false, []tok{{Keyword, "Dim"}, {Type, "Integer"}, {Number, "1"}}},
				{3, false, []tok{{Keyword, "If"}, {Constant, "Nothing"}, {Escape, `""`}}},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := NewIndexBuilderCap(tc.lang, len(tc.lines))
			for i, ln := range tc.lines {
				b.Add(ln, i+1)
			}
			if b.s.st&stateOpenMask != 0 || b.s.in.active() || b.s.hd.hasActive() {
				t.Fatalf("%s left unclosed state at EOF: state=%#x embed=%v hd=%v", tc.lang.name, uint64(b.s.st), b.s.in.active(), b.s.hd.hasActive())
			}
			idx := b.Build()
			for _, chk := range tc.checks {
				got := spansOf(idx.Line(chk.line+1), tc.lines[chk.line])
				if chk.exact {
					if !equalTokens(got, chk.toks) {
						t.Fatalf("line %d = %v, want %v", chk.line, got, chk.toks)
					}
					continue
				}
				for _, want := range chk.toks {
					if !hasTok(got, want) {
						t.Fatalf("line %d missing %v in %v", chk.line, want, got)
					}
				}
			}
		})
	}
}

// TestLazyPreparedConcurrency exercises concurrent first-use initialization of
// Language's lazy atomic.Pointer[prepared] across all 100 tables under -race.
func TestLazyPreparedConcurrency(t *testing.T) {
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var buf []Span
			for _, l := range languages {
				buf, _ = l.line(buf[:0], `if true { return "ok" + 42 }`, 0)
			}
		}()
	}
	wg.Wait()
}
