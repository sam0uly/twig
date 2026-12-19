package crayon

import "testing"

// TestPHPNoKeySep checks that PHP assignments ("foo = 1") do not treat "="
// as a key separator, while "$foo" remains a variable.
func TestPHPNoKeySep(t *testing.T) {
	got, _ := phpLang.line(nil, "foo = 1", 0)
	if words := tokens("foo = 1", got); !equalTokens(words, []tok{
		{Operator, "="},
		{Number, "1"},
	}) {
		t.Fatalf("tokens = %v", words)
	}
	got, _ = phpLang.line(nil, "$foo = 1", 0)
	if words := tokens("$foo = 1", got); !equalTokens(words, []tok{
		{Constant, "$foo"},
		{Operator, "="},
		{Number, "1"},
	}) {
		t.Fatalf("variable tokens = %v", words)
	}
}

// TestOCamlNoLineComment checks that "//" in OCaml scans as two operators
// rather than a line comment, while (* *) block comments still close.
func TestOCamlNoLineComment(t *testing.T) {
	got, _ := ocamlLang.line(nil, "// note here", 0)
	if words := tokens("// note here", got); !equalTokens(words, []tok{
		{Operator, "//"},
	}) {
		t.Fatalf("slash tokens = %v", words)
	}
	got, _ = ocamlLang.line(nil, "(* a comment *)", 0)
	if words := tokens("(* a comment *)", got); !equalTokens(words, []tok{
		{Comment, "(* a comment *)"},
	}) {
		t.Fatalf("block tokens = %v", words)
	}
}

// TestTripleQuoted checks multiline """ blocks across Java, Kotlin, Swift,
// Python, Starlark, Julia, Mojo, and Scala.
func TestTripleQuoted(t *testing.T) {
	cases := []struct {
		name string
		lang *Language
	}{
		{"java", javaLang},
		{"kotlin", kotlinLang},
		{"swift", swiftLang},
		{"python", pythonLang},
		{"scala", scalaLang},
		{"julia", juliaLang},
		{"elixir", elixirLang},
		{"groovy", groovyLang},
		{"dart", dartLang},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, st := c.lang.line(nil, `s = """`, 0)
			if words := tokens(`s = """`, got); !equalTokens(words, []tok{
				{Operator, "="},
				{String, `"""`},
			}) {
				t.Fatalf("opener tokens = %v", words)
			}
			if st != stringState(0, true) {
				t.Fatalf("opener state = %d, want triple", st)
			}
			got, st = c.lang.line(nil, `hello " world`, st)
			if words := tokens(`hello " world`, got); !equalTokens(words, []tok{
				{String, `hello " world`},
			}) {
				t.Fatalf("middle tokens = %v", words)
			}
			if st != stringState(0, true) {
				t.Fatalf("middle state = %d, want triple", st)
			}
			got, st = c.lang.line(nil, `"""`, st)
			if words := tokens(`"""`, got); !equalTokens(words, []tok{
				{String, `"""`},
			}) {
				t.Fatalf("closer tokens = %v", words)
			}
			if st != 0 {
				t.Fatalf("closer state = %d, want 0", st)
			}
		})
	}
}

// TestGroovyTripleSingle pins Repeat on Groovy's single-quote rule.
func TestGroovyTripleSingle(t *testing.T) {
	got, _ := groovyLang.line(nil, "def s = '''abc'''", 0)
	if words := tokens("def s = '''abc'''", got); !equalTokens(words, []tok{
		{Keyword, "def"},
		{Operator, "="},
		{String, "'''abc'''"},
	}) {
		t.Fatalf("tokens = %v", words)
	}
}

// TestDartFlags covers Dart's nesting block comments and its doc comments.
func TestDartFlags(t *testing.T) {
	got, _ := dartLang.line(nil, "/* outer /* inner */ still */", 0)
	if words := tokens("/* outer /* inner */ still */", got); !equalTokens(words, []tok{
		{Comment, "/* outer /* inner */ still */"},
	}) {
		t.Fatalf("nested tokens = %v", words)
	}
	got, _ = dartLang.line(nil, "/// Adds one.", 0)
	if words := tokens("/// Adds one.", got); !equalTokens(words, []tok{
		{Doc, "/// Adds one."},
	}) {
		t.Fatalf("line doc tokens = %v", words)
	}
	got, _ = dartLang.line(nil, "/** Adds one. */", 0)
	if words := tokens("/** Adds one. */", got); !equalTokens(words, []tok{
		{Doc, "/** Adds one. */"},
	}) {
		t.Fatalf("block doc tokens = %v", words)
	}
}

// TestRegexLanguages pins the plain /re/ form for Ruby and Perl: a regex in
// expression position is a Regex, and division stays an Operator.
func TestRegexLanguages(t *testing.T) {
	got, _ := rubyLang.line(nil, "x = /ab+c/i", 0)
	if words := tokens("x = /ab+c/i", got); !equalTokens(words, []tok{
		{Operator, "="},
		{Regex, "/ab+c/i"},
	}) {
		t.Fatalf("ruby regex tokens = %v", words)
	}
	got, _ = rubyLang.line(nil, "a / b", 0)
	if words := tokens("a / b", got); !equalTokens(words, []tok{
		{Operator, "/"},
	}) {
		t.Fatalf("ruby division tokens = %v", words)
	}
	got, _ = perlLang.line(nil, "$x = /ab+c/i", 0)
	if words := tokens("$x = /ab+c/i", got); !equalTokens(words, []tok{
		{Constant, "$x"},
		{Operator, "="},
		{Regex, "/ab+c/i"},
	}) {
		t.Fatalf("perl regex tokens = %v", words)
	}
}

// TestDocBlockFlags covers the block doc form for the tables that spell it
// /** */ or {-| -}.
func TestDocBlockFlags(t *testing.T) {
	cases := []struct {
		name string
		lang *Language
		src  string
		want []tok
	}{
		{"haskell", haskellLang, "{-| A doc comment. -}", []tok{{Doc, "{-| A doc comment. -}"}}},
		{"scala", scalaLang, "/** Scaladoc. */", []tok{{Doc, "/** Scaladoc. */"}}},
		{"dart", dartLang, "/** A doc block. */", []tok{{Doc, "/** A doc block. */"}}},
		{"csharp", csharpLang, "/// A summary.", []tok{{Doc, "/// A summary."}}},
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

// TestHyphenKeys checks that hyphenated keys in equals-separated config files
// tokenize as a single Key token.
func TestHyphenKeys(t *testing.T) {
	cases := []struct {
		name string
		lang *Language
	}{
		{"toml", tomlLang},
		{"ini", iniLang},
		{"hcl", hclLang},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, _ := c.lang.line(nil, "my-key = 1", 0)
			want := []tok{
				{Key, "my-key"},
				{Operator, "="},
				{Number, "1"},
			}
			if c.lang == iniLang {
				want = []tok{{Key, "my-key"}, {Operator, "="}}
			}
			if words := tokens("my-key = 1", got); !equalTokens(words, want) {
				t.Fatalf("tokens = %v", words)
			}
		})
	}
}

// TestNixNonNestedComment verifies Nix's real block comment rule: Nix /* ... */
// comments do not nest, so the first */ closes the comment and trailing code
// continues normally.
func TestNixNonNestedComment(t *testing.T) {
	got, st := nixLang.line(nil, "/* a /* b */ x = 1;", 0)
	if st != 0 {
		t.Fatalf("state = %d, want 0 (closed)", st)
	}
	if words := tokens("/* a /* b */ x = 1;", got); !equalTokens(words, []tok{
		{Comment, "/* a /* b */"},
		{Operator, "="},
		{Number, "1"},
		{Punct, ";"},
	}) {
		t.Fatalf("tokens = %v", words)
	}
	got, _ = nixLang.line(nil, "/* a */ d", 0)
	if words := tokens("/* a */ d", got); !equalTokens(words, []tok{
		{Comment, "/* a */"},
	}) {
		t.Fatalf("single tokens = %v", words)
	}
}

// TestPHPAttribute keeps php 8's "#[...]" attribute from reading as a '#' line
// comment and painting the whole line.
func TestPHPAttribute(t *testing.T) {
	const src = `#[Route('/x')]`
	got, _ := phpLang.line(nil, src, 0)
	if words := tokens(src, got); !equalTokens(words, []tok{
		{Punct, "["},
		{Function, "Route"},
		{Punct, "("},
		{String, "'/x'"},
		{Punct, ")"},
		{Punct, "]"},
	}) {
		t.Fatalf("attribute tokens = %v", words)
	}
	got, _ = phpLang.line(nil, "# a comment", 0)
	if words := tokens("# a comment", got); !equalTokens(words, []tok{{Comment, "# a comment"}}) {
		t.Fatalf("comment tokens = %v", words)
	}
}

// TestVimCommentAndString pins the split between vim's " comment and its "
// string quote: a quote starts a comment only as the first non-blank byte.
func TestVimCommentAndString(t *testing.T) {
	cases := []struct {
		src  string
		want []tok
	}{
		{`" a comment`, []tok{{Comment, `" a comment`}}},
		{`echo "hi"`, []tok{{Keyword, "echo"}, {String, `"hi"`}}},
		{`let s = 'single'`, []tok{{Keyword, "let"}, {Operator, "="}, {String, "'single'"}}},
	}
	for _, c := range cases {
		t.Run(c.src, func(t *testing.T) {
			got, _ := vimLang.line(nil, c.src, 0)
			if words := tokens(c.src, got); !equalTokens(words, c.want) {
				t.Fatalf("tokens = %v, want %v", words, c.want)
			}
		})
	}
}

// TestSQLKeywordsNoCase checks case-insensitive SQL keywords and doubled
// single-quote escapes inside strings.
func TestSQLKeywordsNoCase(t *testing.T) {
	got, _ := sqlLang.line(nil, "SELECT id FROM users", 0)
	if words := tokens("SELECT id FROM users", got); !equalTokens(words, []tok{
		{Keyword, "SELECT"},
		{Keyword, "FROM"},
	}) {
		t.Fatalf("tokens = %v", words)
	}
	got, _ = sqlLang.line(nil, "select id from users", 0)
	if words := tokens("select id from users", got); !equalTokens(words, []tok{
		{Keyword, "select"},
		{Keyword, "from"},
	}) {
		t.Fatalf("lowercase tokens = %v", words)
	}
	got, _ = sqlLang.line(nil, "SELECT 'it''s' FROM t", 0)
	if words := tokens("SELECT 'it''s' FROM t", got); !equalTokens(words, []tok{
		{Keyword, "SELECT"},
		{String, "'it"},
		{Escape, "''"},
		{String, "s'"},
		{Keyword, "FROM"},
	}) {
		t.Fatalf("quoted tokens = %v", words)
	}
}

// TestPowerShellCmdletHyphen keeps a cmdlet's verb-noun one identifier while a
// parameter's leading hyphen stays an operator.
func TestPowerShellCmdletHyphen(t *testing.T) {
	got, _ := powershellLang.line(nil, "Get-ChildItem", 0)
	if words := tokens("Get-ChildItem", got); !equalTokens(words, []tok{{Function, "Get-ChildItem"}}) {
		t.Fatalf("cmdlet tokens = %v", words)
	}
	got, _ = powershellLang.line(nil, "Get-ChildItem -Path", 0)
	if words := tokens("Get-ChildItem -Path", got); !equalTokens(words, []tok{
		{Function, "Get-ChildItem"},
		{Operator, "-"},
		{Property, "Path"},
	}) {
		t.Fatalf("parameter tokens = %v", words)
	}
	got, _ = powershellLang.line(nil, "FOREACH", 0)
	if words := tokens("FOREACH", got); !equalTokens(words, []tok{{Keyword, "FOREACH"}}) {
		t.Fatalf("shouted keyword tokens = %v", words)
	}
}
