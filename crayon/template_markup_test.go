package crayon

import "testing"

// TestPHPContextualRules checks case-insensitive keywords, static access and
// return types, function imports, relative namespace names, exit/die, and
// yield from.
func TestPHPContextualRules(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want []tok
	}{
		{
			name: "case-insensitive keyword",
			src:  `WHILE ($b) {}`,
			want: []tok{{Keyword, "WHILE"}},
		},
		{
			name: "static access builtins",
			src:  `self::foo(); static::bar(); parent::baz();`,
			want: []tok{
				{Builtin, "self"},
				{Function, "foo"},
				{Builtin, "static"},
				{Function, "bar"},
				{Builtin, "parent"},
				{Function, "baz"},
			},
		},
		{
			name: "static constructor and return type",
			src:  `new static();`,
			want: []tok{{Keyword, "new"}, {Type, "static"}},
		},
		{
			name: "static return type",
			src:  `private function baz(): static {}`,
			want: []tok{{Function, "baz"}, {Type, "static"}},
		},
		{
			name: "qualified new class",
			src:  `new \Foo\Bar();`,
			want: []tok{{Keyword, "new"}, {Type, "Foo"}, {Type, "Bar"}},
		},
		{
			name: "relative namespace",
			src:  `namespace\Bar::foo();`,
			want: []tok{{Type, "namespace"}, {Type, "Bar"}, {Function, "foo"}},
		},
		{
			name: "use function import",
			src:  `use function foo as fooo;`,
			want: []tok{{Keyword, "use"}, {Keyword, "function"}, {Function, "foo"}, {Keyword, "as"}, {Function, "fooo"}},
		},
		{
			name: "exit statement vs call",
			src:  `exit; exit(); die(1);`,
			want: []tok{
				{Keyword, "exit"},
				{Punct, ";"},
				{Function, "exit"},
				{Punct, "("},
				{Punct, ")"},
				{Punct, ";"},
				{Function, "die"},
				{Punct, "("},
				{Number, "1"},
				{Punct, ")"},
				{Punct, ";"},
			},
		},
		{
			name: "yield from",
			src:  `yield from $a;`,
			want: []tok{{Keyword, "yield"}, {Keyword, "from"}, {Constant, "$a"}},
		},
		{
			name: "true false case-insensitive",
			src:  `echo TRUE, False;`,
			want: []tok{{Keyword, "echo"}, {Boolean, "TRUE"}, {Boolean, "False"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := lineToks(phpLang, tc.src)
			for _, w := range tc.want {
				if !hasTok(got, w) {
					t.Fatalf("missing %v in %v", w, got)
				}
			}
		})
	}
}

// TestHEExMarkup checks EEx delimiter and comment classes, component and slot
// tags, module paths, colon attributes, and attribute expressions.
func TestHEExMarkup(t *testing.T) {
	t.Run("delimiters and comment", func(t *testing.T) {
		line := `<%=user.name%><%# note %><%end%>`
		idx := indexLines(t, eexLang, []string{line})
		got := spansOf(idx.Line(1), line)
		if !hasTok(got, tok{Punct, "<%="}) || !hasTok(got, tok{Punct, "%>"}) ||
			!hasTok(got, tok{Punct, "<%#"}) || !hasTok(got, tok{Punct, "<%"}) {
			t.Fatalf("delimiters = %v", got)
		}
		if !hasTok(got, tok{Comment, " note "}) {
			t.Fatalf("comment = %v", got)
		}
	})

	t.Run("components slots and module path", func(t *testing.T) {
		line := `<.button class={@cls}><:header>{@title}</:header></.button>`
		got := lineToks(eexLang, line)
		for _, w := range []tok{
			{Punct, "<."},
			{Function, "button"},
			{Attribute, "class"},
			{Punct, "<:"},
			{Tag, "header"},
			{Punct, "</:"},
			{Tag, "header"},
			{Punct, "</."},
			{Function, "button"},
		} {
			if !hasTok(got, w) {
				t.Fatalf("missing %v in %v", w, got)
			}
		}
		got = lineToks(eexLang, `<MyApp.Components.modal key={ @value } />`)
		for _, w := range []tok{
			{Punct, "<"},
			{Type, "MyApp"},
			{Type, "Components"},
			{Function, "modal"},
			{Attribute, "key"},
		} {
			if !hasTok(got, w) {
				t.Fatalf("module path missing %v in %v", w, got)
			}
		}
		got = lineToks(eexLang, `<.func :let={item <- @items}>`)
		if !hasTok(got, tok{Function, "func"}) || !hasTok(got, tok{Keyword, ":let"}) ||
			hasTok(got, tok{Attribute, "@items"}) {
			t.Fatalf("colon attribute = %v", got)
		}
	})

	t.Run("special attr prefixes stay attributes", func(t *testing.T) {
		got := lineToks(htmlLang, `<div :class="a" .foo="b" @click="c" #bar="d">`)
		for _, w := range []tok{
			{Attribute, ":class"}, {Attribute, ".foo"}, {Attribute, "@click"}, {Attribute, "#bar"},
		} {
			if !hasTok(got, w) {
				t.Fatalf("missing %v in %v", w, got)
			}
		}
	})
}

// TestQueryAlignedTemplates covers the template, markup, and stylesheet
// classes matched to the bundled highlight queries.
func TestQueryAlignedTemplates(t *testing.T) {
	t.Run("html raw script, quotes, and entities", func(t *testing.T) {
		lines := []string{
			`<script data-re="foo\">const x = 1;</script>`,
			`<div a=/>`,
			`<div>Tom &amp; Jerry</div>`,
			`<![CDATA[`,
			`<script>not real js`,
			`<!-- plain inside raw script -->`,
			`]]>`,
			`</script>`,
		}
		idx := indexLines(t, htmlLang, lines)
		if got := spansOf(idx.Line(1), lines[0]); !hasTok(got, tok{Tag, "script"}) || !hasTok(got, tok{String, `foo\`}) || !hasTok(got, tok{Keyword, "const"}) || !hasTok(got, tok{Number, "1"}) {
			t.Fatalf("script raw = %v", got)
		}
		if got := spansOf(idx.Line(2), lines[1]); !hasTok(got, tok{String, "/"}) {
			t.Fatalf("empty attr value = %v", got)
		}
		if got := spansOf(idx.Line(3), lines[2]); hasTok(got, tok{Escape, "&amp;"}) {
			t.Fatalf("entity should stay plain: %v", got)
		}
		if got := spansOf(idx.Line(4), lines[3]); len(got) == 0 {
			t.Fatalf("cdata marker = %v, want tokens", got)
		}
		if got := spansOf(idx.Line(5), lines[4]); !hasTok(got, tok{String, lines[4]}) {
			t.Fatalf("cdata raw line = %v", got)
		}
		if got := spansOf(idx.Line(6), lines[5]); len(got) == 0 {
			t.Fatalf("script comment = %v, want tokens", got)
		}
		if got := spansOf(idx.Line(8), lines[7]); !hasTok(got, tok{Tag, "script"}) {
			t.Fatalf("closing script = %v", got)
		}
	})

	t.Run("erb and jinja query classes", func(t *testing.T) {
		idx := indexLines(t, erbLang, []string{
			`<%# note %>`,
			`<div class="<%= @cls -%>">`,
		})
		if got := spansOf(idx.Line(1), `<%# note %>`); !hasTok(got, tok{Keyword, "<%#"}) || !hasTok(got, tok{Comment, " note "}) || !hasTok(got, tok{Keyword, "%>"}) {
			t.Fatalf("erb comment = %v", got)
		}
		if got := spansOf(idx.Line(2), `<div class="<%= @cls -%>">`); !hasTok(got, tok{Keyword, "<%="}) || !hasTok(got, tok{Keyword, "-%>"}) || hasTok(got, tok{Tag, "div"}) || hasTok(got, tok{Property, "@cls"}) {
			t.Fatalf("erb tag = %v", got)
		}
		idx = indexLines(t, jinjaLang, []string{
			`{#- comment -#}`,
			`{%- for item in items -%}`,
			`<p>{{ item.name }}</p>`,
		})
		if got := spansOf(idx.Line(1), `{#- comment -#}`); len(got) != 0 {
			t.Fatalf("jinja comment = %v, want plain", got)
		}
		if got := spansOf(idx.Line(2), `{%- for item in items -%}`); !hasTok(got, tok{Keyword, "{%-"}) || !hasTok(got, tok{Keyword, "-%}"}) {
			t.Fatalf("jinja tag = %v", got)
		}
		if got := spansOf(idx.Line(3), `<p>{{ item.name }}</p>`); len(got) != 0 {
			t.Fatalf("jinja html = %v, want plain", got)
		}
	})

	t.Run("heex comments, attrs, and expressions", func(t *testing.T) {
		lines := []string{
			`<!-- note -->`,
			`<a rel="x" class={@cls}>hi</a>`,
		}
		idx := indexLines(t, eexLang, lines)
		if got := spansOf(idx.Line(1), lines[0]); !hasTok(got, tok{Operator, "<!--"}) || !hasTok(got, tok{Comment, " note "}) || !hasTok(got, tok{Operator, "-->"}) {
			t.Fatalf("heex comment = %v", got)
		}
		if got := spansOf(idx.Line(2), lines[1]); !hasTok(got, tok{String, `"x"`}) || hasTok(got, tok{Attribute, "@cls"}) {
			t.Fatalf("heex attrs = %v", got)
		}
	})

	t.Run("astro plain frontmatter and expression", func(t *testing.T) {
		lines := []string{`---`, `const x: number = 1;`, `---`, `<p>{title.toUpperCase()}</p>`}
		idx := indexLines(t, astroLang, lines)
		if got := spansOf(idx.Line(2), lines[1]); len(got) != 0 {
			t.Fatalf("astro frontmatter = %v, want plain", got)
		}
		if got := spansOf(idx.Line(4), lines[3]); !hasTok(got, tok{Punct, "{"}) || !hasTok(got, tok{Punct, "}"}) || hasTok(got, tok{Function, "toUpperCase"}) {
			t.Fatalf("astro expr = %v", got)
		}
	})

	t.Run("scss query classes", func(t *testing.T) {
		got := lineToks(scssLang, `@media (min-width: 10PX) { a:hover { background: url(https://x); color:/*c*/--accent !important; } }`)
		for _, w := range []tok{{Function, "url"}, {String, "https://x"}, {String, "--accent"}} {
			if !hasTok(got, w) {
				t.Fatalf("scss missing %v in %v", w, got)
			}
		}
		for _, w := range []tok{{Keyword, "@media"}, {Attribute, "background"}, {Keyword, "!important"}, {Comment, "/*c*/"}} {
			if hasTok(got, w) {
				t.Fatalf("scss unexpectedly had %v in %v", w, got)
			}
		}
		if got := lineToks(scssLang, `// note`); !hasTok(got, tok{Comment, "// note"}) {
			t.Fatalf("scss comment = %v", got)
		}
		if got := lineToks(scssLang, `@use "base";`); !hasTok(got, tok{Keyword, "@use"}) {
			t.Fatalf("scss at-rule = %v", got)
		}
	})

	t.Run("php page query classes", func(t *testing.T) {
		lines := []string{`<div>hi</div>`, `<?php $msg = foo(1); ?>`}
		idx := indexLines(t, phpPageLang, lines)
		if got := spansOf(idx.Line(1), lines[0]); len(got) != 0 {
			t.Fatalf("php page html = %v, want plain", got)
		}
		got := spansOf(idx.Line(2), lines[1])
		for _, w := range []tok{{Tag, "<?php"}, {Operator, "$"}, {Function, "foo"}, {Number, "1"}, {Tag, "?>"}} {
			if !hasTok(got, w) {
				t.Fatalf("php page missing %v in %v", w, got)
			}
		}
		for _, w := range []tok{{Punct, "("}, {Punct, ")"}, {Operator, "="}, {Number, "$msg"}} {
			if hasTok(got, w) {
				t.Fatalf("php page unexpectedly had %v in %v", w, got)
			}
		}
	})
}
