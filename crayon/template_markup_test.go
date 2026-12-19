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
			{Attribute, "@cls"},
			{Punct, "<:"},
			{Tag, "header"},
			{Attribute, "@title"},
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
			{Attribute, "@value"},
		} {
			if !hasTok(got, w) {
				t.Fatalf("module path missing %v in %v", w, got)
			}
		}
		got = lineToks(eexLang, `<.func :let={item <- @items}>`)
		if !hasTok(got, tok{Function, "func"}) || !hasTok(got, tok{Keyword, ":let"}) ||
			!hasTok(got, tok{Attribute, "@items"}) {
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
