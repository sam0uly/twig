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
		for _, ext := range l.exts {
			lo := strings.ToLower(ext)
			if !strings.HasPrefix(lo, ".") || len(lo) < 2 {
				t.Errorf("%s: malformed extension %q", l.name, ext)
			}
			if prev, dup := seenExt[lo]; dup {
				t.Errorf("extension collision %q between %s and %s", lo, prev, l.name)
			}
			seenExt[lo] = l.name
		}
		for _, file := range l.files {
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
			{Keyword, l.keywords},
			{Type, l.types},
			{Constant, l.consts},
			{Boolean, l.bools},
		}
		for _, list := range lists {
			for _, w := range strings.Fields(list.words) {
				key := w
				if l.noCase {
					key = strings.ToLower(w)
				}
				if prev, dup := seenWords[key]; dup {
					t.Errorf("%s: duplicate/overlapping word %q (%v vs %v)", l.name, w, prev, list.cls)
				}
				seenWords[key] = list.cls

				// Verify the language's own scanner actually emits the expected
				// class for this word (catches missing hyphen or litWordSuffix).
				if l.markup || l.literals&litDiff != 0 || l == dockerfileLang {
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
// escapes, interpolations, embeds, and clean EOF state across template, markup,
// config, shader, and systems languages.
func TestAll31NewLanguages(t *testing.T) {
	scanAll := func(t *testing.T, lang *Language, lines []string) [][]tok {
		t.Helper()
		b := NewIndexBuilderCap(lang, len(lines))
		for i, ln := range lines {
			b.Add(ln, i+1)
		}
		if b.s.st&stateOpenMask != 0 || b.s.in.active() || b.s.hd.hasActive() {
			t.Fatalf("%s left unclosed state at EOF: state=%#x embed=%v hd=%v", lang.name, uint64(b.s.st), b.s.in.active(), b.s.hd.hasActive())
		}
		idx := b.Build()
		out := make([][]tok, len(lines))
		for i, ln := range lines {
			out[i] = spansOf(idx.Line(i+1), ln)
		}
		return out
	}

	t.Run("astro frontmatter, template expr, script and style", func(t *testing.T) {
		got := scanAll(t, astroLang, []string{
			"---",
			"interface Props { title: string }",
			"const hr = `",
			"---",
			"`;",
			"---",
			`<Card title={title}>{items.map(x => x)}</Card>`,
			`<script>const n: number = 1;</script>`,
		})
		if !equalTokens(got[0], []tok{{Punct, "---"}}) {
			t.Fatalf("frontmatter opener = %v", got[0])
		}
		if !hasTok(got[1], tok{Keyword, "interface"}) || !hasTok(got[1], tok{Type, "string"}) {
			t.Fatalf("frontmatter TS = %v", got[1])
		}
		if !equalTokens(got[3], []tok{{String, "---"}}) {
			t.Fatalf("--- inside TS template literal prematurely closed frontmatter: %v", got[3])
		}
		if !equalTokens(got[5], []tok{{Punct, "---"}}) {
			t.Fatalf("frontmatter closer = %v", got[5])
		}
		if !hasTok(got[6], tok{Tag, "Card"}) || !hasTok(got[6], tok{Key, "title"}) || !hasTok(got[6], tok{Function, "map"}) {
			t.Fatalf("astro template = %v", got[6])
		}
		if !hasTok(got[7], tok{Type, "number"}) || !hasTok(got[7], tok{Number, "1"}) {
			t.Fatalf("astro inline script = %v", got[7])
		}
	})

	t.Run("jinja comments, control tags, expressions, trim, attributes", func(t *testing.T) {
		got := scanAll(t, jinjaLang, []string{
			`{#- multi`,
			`line comment -#}`,
			`{%- for x in items if x is not none -%}`,
			`<a href="{{ url }}">{{ x | upper }}</a>`,
			`<!-- {{ ignored }} -->`,
			`{% endfor %}`,
		})
		if !hasTok(got[0], tok{Tag, "{#-"}) || !hasTok(got[0], tok{Comment, " multi"}) {
			t.Fatalf("jinja comment start = %v", got[0])
		}
		if !hasTok(got[1], tok{Comment, "line comment "}) || !hasTok(got[1], tok{Tag, "-#}"}) {
			t.Fatalf("jinja comment end = %v", got[1])
		}
		if !hasTok(got[2], tok{Tag, "{%-"}) || !hasTok(got[2], tok{Keyword, "for"}) || !hasTok(got[2], tok{Constant, "none"}) || !hasTok(got[2], tok{Tag, "-%}"}) {
			t.Fatalf("jinja for = %v", got[2])
		}
		if !hasTok(got[3], tok{Tag, "a"}) || !hasTok(got[3], tok{Key, "href"}) || !hasTok(got[3], tok{Tag, "{{"}) || !hasTok(got[3], tok{Tag, "}}"}) {
			t.Fatalf("jinja attr+expr = %v", got[3])
		}
		if !equalTokens(got[4], []tok{{Comment, `<!-- {{ ignored }} -->`}}) {
			t.Fatalf("jinja HTML comment = %v", got[4])
		}
		if !hasTok(got[5], tok{Keyword, "endfor"}) {
			t.Fatalf("jinja endfor = %v", got[5])
		}
	})

	t.Run("handlebars comments, triple-stache, trim, helpers", func(t *testing.T) {
		got := scanAll(t, handlebarsLang, []string{
			`{{!-- comment with }} inside --}}`,
			`{{! short }}`,
			`{{~#each items as |item|~}}`,
			`<li data-i="{{@index}}">{{{this.html}}}</li>`,
			`{{~/each~}}`,
		})
		if !equalTokens(got[0], []tok{{Tag, "{{!--"}, {Comment, " comment with }} inside "}, {Tag, "--}}"}}) {
			t.Fatalf("hbs block comment = %v", got[0])
		}
		if !equalTokens(got[1], []tok{{Tag, "{{!"}, {Comment, " short "}, {Tag, "}}"}}) {
			t.Fatalf("hbs short comment = %v", got[1])
		}
		if !hasTok(got[2], tok{Tag, "{{~"}) || !hasTok(got[2], tok{Keyword, "each"}) || !hasTok(got[2], tok{Keyword, "as"}) || !hasTok(got[2], tok{Tag, "~}}"}) {
			t.Fatalf("hbs each = %v", got[2])
		}
		if !hasTok(got[3], tok{Tag, "@index"}) || !hasTok(got[3], tok{Tag, "{{{"}) || !hasTok(got[3], tok{Constant, "this"}) || !hasTok(got[3], tok{Tag, "}}}"}) {
			t.Fatalf("hbs triple-stache = %v", got[3])
		}
	})

	t.Run("erb ruby embeds, comments, trim, strings containing %>", func(t *testing.T) {
		got := scanAll(t, erbLang, []string{
			`<%# ruby template comment %>`,
			`<p data-x="<%= @user.name -%>">`,
			`<% if ready == true %>`,
			`  <%= "literal %>" %>`,
			`<% end %>`,
			`</p>`,
		})
		if !equalTokens(got[0], []tok{{Tag, "<%#"}, {Comment, " ruby template comment "}, {Tag, "%>"}}) {
			t.Fatalf("erb comment = %v", got[0])
		}
		if !hasTok(got[1], tok{Tag, "<%="}) || !hasTok(got[1], tok{Constant, "@user"}) || !hasTok(got[1], tok{Tag, "-%>"}) {
			t.Fatalf("erb attr = %v", got[1])
		}
		if !hasTok(got[2], tok{Keyword, "if"}) || !hasTok(got[2], tok{Boolean, "true"}) {
			t.Fatalf("erb if = %v", got[2])
		}
		if !hasTok(got[3], tok{String, `"literal %>"`}) || !hasTok(got[3], tok{Tag, "%>"}) {
			t.Fatalf("erb string with close marker = %v", got[3])
		}
	})

	t.Run("ejs javascript embeds, comments, slurp tags, inline // comment", func(t *testing.T) {
		got := scanAll(t, ejsLang, []string{
			`<%# ejs comment %>`,
			`<%_ const ok = true; _%>`,
			`<%- item.html -%>`,
			`<% // don't break %>`,
			`<div><%= ` + "`%>`" + ` %></div>`,
		})
		if !hasTok(got[0], tok{Comment, " ejs comment "}) {
			t.Fatalf("ejs comment = %v", got[0])
		}
		if !hasTok(got[1], tok{Tag, "<%_"}) || !hasTok(got[1], tok{Keyword, "const"}) || !hasTok(got[1], tok{Boolean, "true"}) || !hasTok(got[1], tok{Tag, "_%>"}) {
			t.Fatalf("ejs slurp = %v", got[1])
		}
		if !hasTok(got[2], tok{Tag, "<%-"}) || !hasTok(got[2], tok{Tag, "-%>"}) {
			t.Fatalf("ejs trim = %v", got[2])
		}
		if !hasTok(got[3], tok{Comment, "// don't break "}) || !hasTok(got[3], tok{Tag, "%>"}) {
			t.Fatalf("ejs line comment = %v", got[3])
		}
		if !hasTok(got[4], tok{String, "`%>`"}) || !hasTok(got[4], tok{Tag, "div"}) {
			t.Fatalf("ejs template literal with close marker = %v", got[4])
		}
	})

	t.Run("liquid tags, filters, trim, nil and bools", func(t *testing.T) {
		got := scanAll(t, liquidLang, []string{
			`{%- assign ok = true -%}`,
			`{% if item == nil %}`,
			`  <span>{{- item.title -}}</span>`,
			`{% endif %}`,
		})
		if !hasTok(got[0], tok{Tag, "{%-"}) || !hasTok(got[0], tok{Keyword, "assign"}) || !hasTok(got[0], tok{Boolean, "true"}) || !hasTok(got[0], tok{Tag, "-%}"}) {
			t.Fatalf("liquid assign = %v", got[0])
		}
		if !hasTok(got[1], tok{Keyword, "if"}) || !hasTok(got[1], tok{Constant, "nil"}) {
			t.Fatalf("liquid if = %v", got[1])
		}
		if !hasTok(got[2], tok{Tag, "{{-"}) || !hasTok(got[2], tok{Tag, "-}}"}) {
			t.Fatalf("liquid output = %v", got[2])
		}
	})

	t.Run("diff unified headers, hunks, adds, dels, context", func(t *testing.T) {
		got := scanAll(t, diffLang, []string{
			`diff --git a/x.go b/x.go`,
			`index 111..222 100644`,
			`--- a/x.go`,
			`+++ b/x.go`,
			`@@ -1,2 +1,2 @@ func main()`,
			` context`,
			`-removed`,
			`+added`,
			`\ No newline at end of file`,
		})
		if !equalTokens(got[0], []tok{{Keyword, "diff --git a/x.go b/x.go"}}) {
			t.Fatalf("diff header = %v", got[0])
		}
		if !equalTokens(got[2], []tok{{Keyword, "--- a/x.go"}}) || !equalTokens(got[3], []tok{{Keyword, "+++ b/x.go"}}) {
			t.Fatalf("diff ---/+++ = %v / %v", got[2], got[3])
		}
		if !equalTokens(got[4], []tok{{Tag, "@@ -1,2 +1,2 @@"}, {Comment, "func main()"}}) {
			t.Fatalf("diff hunk = %v", got[4])
		}
		if len(got[5]) != 0 {
			t.Fatalf("diff context should be plain, got %v", got[5])
		}
		if !equalTokens(got[6], []tok{{Operator, "-removed"}}) || !equalTokens(got[7], []tok{{String, "+added"}}) {
			t.Fatalf("diff -/+ = %v / %v", got[6], got[7])
		}
		if !equalTokens(got[8], []tok{{Comment, `\ No newline at end of file`}}) {
			t.Fatalf("diff no-newline = %v", got[8])
		}
	})

	t.Run("rst comments, roles, inline code, emphasis", func(t *testing.T) {
		got := scanAll(t, rstLang, []string{
			`.. note::`,
			"Use :ref:`intro` and ``code`` and **bold** with snake_case_ok",
		})
		if !equalTokens(got[0], []tok{{Comment, ".. note::"}}) {
			t.Fatalf("rst directive/comment = %v", got[0])
		}
		if !hasTok(got[1], tok{Constant, ":ref"}) || !hasTok(got[1], tok{String, "``code``"}) || !hasTok(got[1], tok{String, "**bold**"}) {
			t.Fatalf("rst body = %v", got[1])
		}
	})

	t.Run("asciidoc headings, line comments, //// block comments, emphasis", func(t *testing.T) {
		got := scanAll(t, asciidocLang, []string{
			`= Document Title`,
			`////`,
			`hidden *block*`,
			`////`,
			`== Section`,
			`// trailing note`,
			`Run ` + "`twig`" + ` for *bold*`,
		})
		if !equalTokens(got[0], []tok{{Keyword, "= Document Title"}}) {
			t.Fatalf("adoc heading = %v", got[0])
		}
		if !equalTokens(got[2], []tok{{Comment, "hidden *block*"}}) {
			t.Fatalf("adoc block comment = %v", got[2])
		}
		if !equalTokens(got[4], []tok{{Keyword, "== Section"}}) {
			t.Fatalf("adoc h2 = %v", got[4])
		}
		if !hasTok(got[6], tok{String, "`twig`"}) || !hasTok(got[6], tok{String, "*bold*"}) {
			t.Fatalf("adoc inline = %v", got[6])
		}
	})

	t.Run("typst headings, nested comments, keywords, fenced rust block", func(t *testing.T) {
		got := scanAll(t, typstLang, []string{
			`= Heading`,
			`/* outer /* inner */ end */`,
			`#let x = if ok { auto } else { none }`,
			"```rust",
			`fn main() {}`,
			"```",
		})
		if !equalTokens(got[0], []tok{{Keyword, "= Heading"}}) {
			t.Fatalf("typst heading = %v", got[0])
		}
		if !equalTokens(got[1], []tok{{Comment, "/* outer /* inner */ end */"}}) {
			t.Fatalf("typst nested comment = %v", got[1])
		}
		if !hasTok(got[2], tok{Keyword, "let"}) || !hasTok(got[2], tok{Constant, "auto"}) || !hasTok(got[2], tok{Constant, "none"}) {
			t.Fatalf("typst code = %v", got[2])
		}
		if !hasTok(got[4], tok{Keyword, "fn"}) || !hasTok(got[4], tok{Function, "main"}) {
			t.Fatalf("typst fenced rust = %v", got[4])
		}
	})

	t.Run("mermaid comments, diagram keywords, directions, strings", func(t *testing.T) {
		got := scanAll(t, mermaidLang, []string{
			`%% diagram comment`,
			`stateDiagram-v2`,
			`flowchart LR`,
			`  subgraph Core`,
			`    A["Box"] --> B`,
			`  end`,
		})
		if !equalTokens(got[0], []tok{{Comment, "%% diagram comment"}}) {
			t.Fatalf("mermaid comment = %v", got[0])
		}
		if !hasTok(got[1], tok{Keyword, "stateDiagram-v2"}) {
			t.Fatalf("mermaid hyphenated keyword = %v", got[1])
		}
		if !hasTok(got[2], tok{Keyword, "flowchart"}) || !hasTok(got[2], tok{Constant, "LR"}) {
			t.Fatalf("mermaid flowchart = %v", got[2])
		}
		if !hasTok(got[4], tok{String, `"Box"`}) {
			t.Fatalf("mermaid string = %v", got[4])
		}
	})

	t.Run("gleam doc comments, decorators, multiline strings, constructors", func(t *testing.T) {
		got := scanAll(t, gleamLang, []string{
			`//// module doc`,
			`/// fn doc`,
			`@deprecated("old")`,
			`pub fn ok() -> Result(Int, String) { Ok(1) }`,
			`let s = "line1`,
			`line2"`,
		})
		if !equalTokens(got[0], []tok{{Doc, "//// module doc"}}) || !equalTokens(got[1], []tok{{Doc, "/// fn doc"}}) {
			t.Fatalf("gleam docs = %v / %v", got[0], got[1])
		}
		if !hasTok(got[2], tok{Tag, "@deprecated"}) {
			t.Fatalf("gleam decorator = %v", got[2])
		}
		if !hasTok(got[3], tok{Keyword, "pub"}) || !hasTok(got[3], tok{Type, "Result"}) || !hasTok(got[3], tok{Constant, "Ok"}) {
			t.Fatalf("gleam fn = %v", got[3])
		}
		if !equalTokens(got[5], []tok{{String, `line2"`}}) {
			t.Fatalf("gleam multiline string = %v", got[5])
		}
	})

	t.Run("odin nested comments, raw backtick strings, proc and types", func(t *testing.T) {
		got := scanAll(t, odinLang, []string{
			`/* a /* b */ c */`,
			`@require_results`,
			`add :: proc(x: i32) -> (i32, bool) {`,
			"  s := `multi",
			"line`",
			`  return x, true`,
			`}`,
		})
		if !equalTokens(got[0], []tok{{Comment, "/* a /* b */ c */"}}) {
			t.Fatalf("odin nested = %v", got[0])
		}
		if !hasTok(got[1], tok{Tag, "@require_results"}) {
			t.Fatalf("odin attr = %v", got[1])
		}
		if !hasTok(got[2], tok{Keyword, "proc"}) || !hasTok(got[2], tok{Type, "i32"}) || !hasTok(got[2], tok{Type, "bool"}) {
			t.Fatalf("odin proc = %v", got[2])
		}
		if !equalTokens(got[4], []tok{{String, "line`"}}) {
			t.Fatalf("odin raw string = %v", got[4])
		}
	})

	t.Run("mojo struct, fn, f-string, printf, decorator", func(t *testing.T) {
		got := scanAll(t, mojoLang, []string{
			`@value`,
			`struct Vec2:`,
			`  fn norm(borrowed self) raises -> Float32:`,
			`    var s = f"x={self.x:.2f} %d"`,
			`    return 1.0f`,
		})
		if !hasTok(got[0], tok{Tag, "@value"}) {
			t.Fatalf("mojo decorator = %v", got[0])
		}
		if !hasTok(got[1], tok{Keyword, "struct"}) || !hasTok(got[1], tok{Type, "Vec2"}) {
			t.Fatalf("mojo struct = %v", got[1])
		}
		if !hasTok(got[2], tok{Keyword, "fn"}) || !hasTok(got[2], tok{Keyword, "borrowed"}) || !hasTok(got[2], tok{Keyword, "raises"}) || !hasTok(got[2], tok{Type, "Float32"}) {
			t.Fatalf("mojo fn = %v", got[2])
		}
		if !hasTok(got[3], tok{Escape, ":.2f"}) || !hasTok(got[3], tok{Escape, "%d"}) {
			t.Fatalf("mojo f-string = %v", got[3])
		}
	})

	t.Run("luau typed exports, long bracket raw strings, backtick interpolation", func(t *testing.T) {
		got := scanAll(t, luauLang, []string{
			`export type User = { name: string, ok: boolean }`,
			`local raw = [=[raw]=]`,
			"local s = `hi {user.name}!`",
		})
		if !hasTok(got[0], tok{Keyword, "export"}) || !hasTok(got[0], tok{Keyword, "type"}) || !hasTok(got[0], tok{Type, "boolean"}) {
			t.Fatalf("luau type = %v", got[0])
		}
		if !hasTok(got[1], tok{String, "[=[raw]=]"}) {
			t.Fatalf("luau long string = %v", got[1])
		}
		if !hasTok(got[2], tok{String, "`hi "}) || !hasTok(got[2], tok{Punct, "{"}) || !hasTok(got[2], tok{Punct, "}"}) {
			t.Fatalf("luau interp = %v", got[2])
		}
	})

	t.Run("gdscript doc comments, decorators, triple strings, types", func(t *testing.T) {
		got := scanAll(t, gdscriptLang, []string{
			`## Doc comment`,
			`@export var pos: Vector2 = Vector2.ZERO`,
			`func run() -> void:`,
			`  var s = """a`,
			`b"""`,
		})
		if !equalTokens(got[0], []tok{{Doc, "## Doc comment"}}) {
			t.Fatalf("gdscript doc = %v", got[0])
		}
		if !hasTok(got[1], tok{Tag, "@export"}) || !hasTok(got[1], tok{Keyword, "var"}) || !hasTok(got[1], tok{Type, "Vector2"}) {
			t.Fatalf("gdscript export = %v", got[1])
		}
		if !equalTokens(got[4], []tok{{String, `b"""`}}) {
			t.Fatalf("gdscript triple string = %v", got[4])
		}
	})

	t.Run("glsl preprocessor, uniforms, vectors, built-ins, float suffixes", func(t *testing.T) {
		got := scanAll(t, glslLang, []string{
			`#version 450 core`,
			`uniform mat4 uMVP;`,
			`void main() { gl_Position = uMVP * vec4(1.0f); }`,
		})
		if !hasTok(got[0], tok{Keyword, "#"}) || !hasTok(got[0], tok{Keyword, "version"}) {
			t.Fatalf("glsl preproc = %v", got[0])
		}
		if !hasTok(got[1], tok{Keyword, "uniform"}) || !hasTok(got[1], tok{Type, "mat4"}) {
			t.Fatalf("glsl uniform = %v", got[1])
		}
		if !hasTok(got[2], tok{Constant, "gl_Position"}) || !hasTok(got[2], tok{Number, "1.0f"}) {
			t.Fatalf("glsl main = %v", got[2])
		}
	})

	t.Run("wgsl nested comments, attributes, vectors", func(t *testing.T) {
		got := scanAll(t, wgslLang, []string{
			`/* a /* b */ c */`,
			`@group(0) @binding(1) var<uniform> u: mat4x4f;`,
			`@fragment fn fs_main() -> @location(0) vec4f { return vec4f(1.0f); }`,
		})
		if !equalTokens(got[0], []tok{{Comment, "/* a /* b */ c */"}}) {
			t.Fatalf("wgsl nested = %v", got[0])
		}
		if !hasTok(got[1], tok{Tag, "@group"}) || !hasTok(got[1], tok{Tag, "@binding"}) || !hasTok(got[1], tok{Type, "mat4x4f"}) {
			t.Fatalf("wgsl binding = %v", got[1])
		}
		if !hasTok(got[2], tok{Tag, "@fragment"}) || !hasTok(got[2], tok{Function, "fs_main"}) || !hasTok(got[2], tok{Type, "vec4f"}) {
			t.Fatalf("wgsl fn = %v", got[2])
		}
	})

	t.Run("hlsl preproc, cbuffer, Texture2D, float4", func(t *testing.T) {
		got := scanAll(t, hlslLang, []string{
			`#include "common.hlsli"`,
			`cbuffer CB : register(b0) { float4x4 mvp; };`,
			`Texture2D tex : register(t0);`,
		})
		if !hasTok(got[0], tok{Keyword, "include"}) || !hasTok(got[0], tok{String, `"common.hlsli"`}) {
			t.Fatalf("hlsl include = %v", got[0])
		}
		if !hasTok(got[1], tok{Keyword, "cbuffer"}) || !hasTok(got[1], tok{Keyword, "register"}) || !hasTok(got[1], tok{Type, "float4x4"}) {
			t.Fatalf("hlsl cbuffer = %v", got[1])
		}
		if !hasTok(got[2], tok{Type, "Texture2D"}) {
			t.Fatalf("hlsl Texture2D = %v", got[2])
		}
	})

	t.Run("prisma doc comments, model, @id, @@index, key=val", func(t *testing.T) {
		got := scanAll(t, prismaLang, []string{
			`/// Schema doc`,
			`datasource db { provider = "postgresql" }`,
			`model User { id Int @id @@index([id]) }`,
		})
		if !equalTokens(got[0], []tok{{Doc, "/// Schema doc"}}) {
			t.Fatalf("prisma doc = %v", got[0])
		}
		if !hasTok(got[1], tok{Keyword, "datasource"}) || !hasTok(got[1], tok{Key, "provider"}) {
			t.Fatalf("prisma datasource = %v", got[1])
		}
		if !hasTok(got[2], tok{Keyword, "model"}) || !hasTok(got[2], tok{Type, "Int"}) || !hasTok(got[2], tok{Tag, "@id"}) || !hasTok(got[2], tok{Tag, "@@index"}) {
			t.Fatalf("prisma model = %v", got[2])
		}
	})

	t.Run("cue package, keys, types, backslash interpolation", func(t *testing.T) {
		got := scanAll(t, cueLang, []string{
			`package deploy`,
			`name: string`,
			`img: "repo/\(name):v1"`,
		})
		if !hasTok(got[0], tok{Keyword, "package"}) {
			t.Fatalf("cue package = %v", got[0])
		}
		if !hasTok(got[1], tok{Key, "name"}) || !hasTok(got[1], tok{Type, "string"}) {
			t.Fatalf("cue field = %v", got[1])
		}
		if !hasTok(got[2], tok{Key, "img"}) || !hasTok(got[2], tok{Punct, `\(`}) || !hasTok(got[2], tok{Punct, `)`}) {
			t.Fatalf("cue interp = %v", got[2])
		}
	})

	t.Run("rego package, rules, raw backtick strings", func(t *testing.T) {
		got := scanAll(t, regoLang, []string{
			`# policy`,
			`package authz`,
			`default allow := false`,
			`allow if { some x in input; not x.blocked }`,
			"raw := `a",
			"b`",
		})
		if !hasTok(got[1], tok{Keyword, "package"}) || !hasTok(got[2], tok{Keyword, "default"}) || !hasTok(got[2], tok{Boolean, "false"}) {
			t.Fatalf("rego header = %v / %v", got[1], got[2])
		}
		if !hasTok(got[3], tok{Keyword, "if"}) || !hasTok(got[3], tok{Keyword, "some"}) || !hasTok(got[3], tok{Keyword, "not"}) {
			t.Fatalf("rego rule = %v", got[3])
		}
		if !equalTokens(got[5], []tok{{String, "b`"}}) {
			t.Fatalf("rego raw = %v", got[5])
		}
	})

	t.Run("jsonnet local, std, verbatim string, comments", func(t *testing.T) {
		got := scanAll(t, jsonnetLang, []string{
			`# hash comment`,
			`/* block */`,
			`local x = if true then std.extVar('k') else null;`,
			`{ raw: @"a ""b""" }`,
		})
		if !equalTokens(got[0], []tok{{Comment, "# hash comment"}}) || !equalTokens(got[1], []tok{{Comment, "/* block */"}}) {
			t.Fatalf("jsonnet comments = %v / %v", got[0], got[1])
		}
		if !hasTok(got[2], tok{Keyword, "local"}) || !hasTok(got[2], tok{Constant, "std"}) || !hasTok(got[2], tok{Constant, "null"}) {
			t.Fatalf("jsonnet expr = %v", got[2])
		}
		if !hasTok(got[3], tok{Key, "raw"}) || !hasTok(got[3], tok{String, `@"a ""b"""`}) {
			t.Fatalf("jsonnet verbatim = %v", got[3])
		}
	})

	t.Run("kdl nested comments, hyphenated props, raw and triple strings", func(t *testing.T) {
		got := scanAll(t, kdlLang, []string{
			`/* outer /* inner */ end */`,
			`node max-conns=128 tls=true fallback=null`,
			`raw r#"C:\path"#`,
			`text """`,
			`hello`,
			`"""`,
		})
		if !equalTokens(got[0], []tok{{Comment, "/* outer /* inner */ end */"}}) {
			t.Fatalf("kdl nested = %v", got[0])
		}
		if !hasTok(got[1], tok{Key, "max-conns"}) || !hasTok(got[1], tok{Boolean, "true"}) || !hasTok(got[1], tok{Constant, "null"}) {
			t.Fatalf("kdl props = %v", got[1])
		}
		if !hasTok(got[2], tok{String, `r#"C:\path"#`}) {
			t.Fatalf("kdl raw = %v", got[2])
		}
		if !equalTokens(got[4], []tok{{String, "hello"}}) {
			t.Fatalf("kdl triple = %v", got[4])
		}
	})

	t.Run("nushell def, hyphenated types/keys, vars, hashSpace", func(t *testing.T) {
		got := scanAll(t, nushellLang, []string{
			`export def run [p: cell-path]: nothing -> record {`,
			`  let x = { foo-bar: $p, tag: a#b } # trailing`,
			`}`,
		})
		if !hasTok(got[0], tok{Keyword, "export"}) || !hasTok(got[0], tok{Keyword, "def"}) || !hasTok(got[0], tok{Type, "cell-path"}) || !hasTok(got[0], tok{Type, "record"}) {
			t.Fatalf("nushell def = %v", got[0])
		}
		if !hasTok(got[1], tok{Key, "foo-bar"}) || !hasTok(got[1], tok{Constant, "$p"}) || !hasTok(got[1], tok{Comment, "# trailing"}) {
			t.Fatalf("nushell body = %v", got[1])
		}
	})

	t.Run("thrift doc block, struct, service, types", func(t *testing.T) {
		got := scanAll(t, thriftLang, []string{
			`/** User service */`,
			`struct User { 1: required i64 id, 2: optional string name }`,
			`service API { oneway void ping() }`,
		})
		if !equalTokens(got[0], []tok{{Doc, "/** User service */"}}) {
			t.Fatalf("thrift doc = %v", got[0])
		}
		if !hasTok(got[1], tok{Keyword, "struct"}) || !hasTok(got[1], tok{Keyword, "required"}) || !hasTok(got[1], tok{Type, "i64"}) {
			t.Fatalf("thrift struct = %v", got[1])
		}
		if !hasTok(got[2], tok{Keyword, "service"}) || !hasTok(got[2], tok{Keyword, "oneway"}) || !hasTok(got[2], tok{Type, "void"}) {
			t.Fatalf("thrift service = %v", got[2])
		}
	})

	t.Run("vhdl nocase, bit literals, attributes, doubled quotes, block comments", func(t *testing.T) {
		got := scanAll(t, vhdlLang, []string{
			`-- line comment`,
			`/* block comment */`,
			`ENTITY Counter IS`,
			`  IF clk'event AND clk = '1' THEN`,
			`    msg := "say ""ok""";`,
			`  END IF;`,
		})
		if !equalTokens(got[0], []tok{{Comment, "-- line comment"}}) || !equalTokens(got[1], []tok{{Comment, "/* block comment */"}}) {
			t.Fatalf("vhdl comments = %v / %v", got[0], got[1])
		}
		if !hasTok(got[2], tok{Keyword, "ENTITY"}) || !hasTok(got[2], tok{Keyword, "IS"}) {
			t.Fatalf("vhdl entity = %v", got[2])
		}
		if !hasTok(got[3], tok{Keyword, "IF"}) || !hasTok(got[3], tok{Keyword, "AND"}) || !hasTok(got[3], tok{String, "'1'"}) || !hasTok(got[3], tok{Keyword, "THEN"}) {
			t.Fatalf("vhdl clk'event + bit lit = %v", got[3])
		}
		if !hasTok(got[4], tok{Escape, `""`}) {
			t.Fatalf("vhdl doubled quote = %v", got[4])
		}
	})

	t.Run("wat nested block comments, $vars, s-expr instructions", func(t *testing.T) {
		got := scanAll(t, watLang, []string{
			`;; line comment`,
			`(; outer (; inner ;) end ;)`,
			`(module (func $add (param $x i32) (local.get $x) (i32.const 7)))`,
		})
		if !equalTokens(got[0], []tok{{Comment, ";; line comment"}}) || !equalTokens(got[1], []tok{{Comment, "(; outer (; inner ;) end ;)"}}) {
			t.Fatalf("wat comments = %v / %v", got[0], got[1])
		}
		if !hasTok(got[2], tok{Keyword, "module"}) || !hasTok(got[2], tok{Constant, "$add"}) || !hasTok(got[2], tok{Type, "i32"}) || !hasTok(got[2], tok{Number, "7"}) {
			t.Fatalf("wat body = %v", got[2])
		}
	})

	t.Run("llvm ir comments, globals, types, instructions, constants", func(t *testing.T) {
		got := scanAll(t, llvmLang, []string{
			`; ir comment`,
			`define dso_local i32 @main(ptr %p) nounwind {`,
			`  ret i32 zeroinitializer`,
			`}`,
		})
		if !equalTokens(got[0], []tok{{Comment, "; ir comment"}}) {
			t.Fatalf("llvm comment = %v", got[0])
		}
		if !hasTok(got[1], tok{Keyword, "define"}) || !hasTok(got[1], tok{Type, "i32"}) || !hasTok(got[1], tok{Tag, "@main"}) || !hasTok(got[1], tok{Type, "ptr"}) {
			t.Fatalf("llvm define = %v", got[1])
		}
		if !hasTok(got[2], tok{Keyword, "ret"}) || !hasTok(got[2], tok{Constant, "zeroinitializer"}) {
			t.Fatalf("llvm ret = %v", got[2])
		}
	})

	t.Run("pascal nocase, three comment forms, doubled single quotes", func(t *testing.T) {
		got := scanAll(t, pascalLang, []string{
			`// line comment`,
			`{ brace`,
			`  comment }`,
			`(* paren-star *)`,
			`PROGRAM Demo; VAR s: STRING; BEGIN s := 'it''s'; END.`,
		})
		if !equalTokens(got[1], []tok{{Comment, "{ brace"}}) || !equalTokens(got[2], []tok{{Comment, "  comment }"}}) {
			t.Fatalf("pascal brace block = %v / %v", got[1], got[2])
		}
		if !equalTokens(got[3], []tok{{Comment, "(* paren-star *)"}}) {
			t.Fatalf("pascal alt block = %v", got[3])
		}
		if !hasTok(got[4], tok{Keyword, "PROGRAM"}) || !hasTok(got[4], tok{Type, "STRING"}) || !hasTok(got[4], tok{Escape, "''"}) {
			t.Fatalf("pascal code = %v", got[4])
		}
	})

	t.Run("vb nocase, apostrophe + REM comments without breaking remove, doubled quotes", func(t *testing.T) {
		got := scanAll(t, vbLang, []string{
			`' quote comment`,
			`REM legacy comment`,
			`Dim remove As Integer = 1`,
			`If x Is Nothing Then Return "a""b"`,
		})
		if !equalTokens(got[0], []tok{{Comment, "' quote comment"}}) || !equalTokens(got[1], []tok{{Comment, "REM legacy comment"}}) {
			t.Fatalf("vb comments = %v / %v", got[0], got[1])
		}
		if !hasTok(got[2], tok{Keyword, "Dim"}) || !hasTok(got[2], tok{Type, "Integer"}) || !hasTok(got[2], tok{Number, "1"}) {
			t.Fatalf("vb identifier starting with rem broke: %v", got[2])
		}
		if !hasTok(got[3], tok{Keyword, "If"}) || !hasTok(got[3], tok{Constant, "Nothing"}) || !hasTok(got[3], tok{Escape, `""`}) {
			t.Fatalf("vb body = %v", got[3])
		}
	})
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
