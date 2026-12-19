package crayon

import "testing"

func lineToks(lang *Language, src string) []tok {
	sp, _ := lang.line(nil, src, 0)
	return tokens(src, sp)
}

func TestAccuracyOptStructural(t *testing.T) {
	t.Run("embed delimiter classes", func(t *testing.T) {
		idx := indexLines(t, ejsLang, []string{`<%= 1 %>`})
		if got := spansOf(idx.Line(1), `<%= 1 %>`); !equalTokens(got, []tok{
			{Keyword, "<%="}, {Number, "1"}, {Keyword, "%>"},
		}) {
			t.Fatalf("ejs = %v", got)
		}
		idx = indexLines(t, erbLang, []string{`<%`, `x = 1`, `%>`})
		if got := spansOf(idx.Line(1), `<%`); !hasTok(got, tok{Keyword, "<%"}) {
			t.Fatalf("erb open = %v", got)
		}
		if got := spansOf(idx.Line(3), `%>`); !hasTok(got, tok{Keyword, "%>"}) {
			t.Fatalf("erb close = %v", got)
		}
		idx = indexLines(t, jinjaLang, []string{`{#- note`, `-#}`, `{{ x }}`})
		if got := spansOf(idx.Line(2), `-#}`); !hasTok(got, tok{Keyword, "-#}"}) {
			t.Fatalf("jinja close = %v", got)
		}
		if got := spansOf(idx.Line(3), `{{ x }}`); !hasTok(got, tok{Keyword, "{{"}) || !hasTok(got, tok{Keyword, "}}"}) {
			t.Fatalf("jinja expr = %v", got)
		}
		idx = indexLines(t, liquidLang, []string{`{% assign x = 1 %}`})
		if got := spansOf(idx.Line(1), `{% assign x = 1 %}`); !hasTok(got, tok{Operator, "{%"}) || !hasTok(got, tok{Punct, "%}"}) {
			t.Fatalf("liquid = %v", got)
		}
	})

	t.Run("gitconfig extension detection", func(t *testing.T) {
		for _, p := range []string{"config.gitconfig", "repo.gitmodules", ".gitconfig", ".gitmodules"} {
			if got := Detect(p, ""); got != gitconfigLang {
				t.Errorf("Detect(%q) = %v, want gitconfig", p, name(got))
			}
		}
	})

	t.Run("dot m and pp content disambiguation", func(t *testing.T) {
		cases := []struct {
			path, head string
			want       *Language
		}{
			{"a.m", "\xef\xbb\xbf\n// copyright\n#import <Foundation/Foundation.h>\n", objcLang},
			{"a.m", "/* copyright */\n@interface Foo : NSObject\n@end\n", objcLang},
			{"a.m", "\n% matlab comment\nx = zeros(3);\n", matlabLang},
			{"a.m", "/* comment */\nfunction y = f(x)\n", matlabLang},
			{"a.pp", "# puppet manifest\n$port = 80\n", puppetLang},
			{"a.pp", "/* comment */\nclass web {\n}\n", puppetLang},
			{"a.pp", "\xef\xbb\xbf\n{$mode objfpc}\nprogram Demo;\n", pascalLang},
			{"a.pp", "(* comment *)\nuses SysUtils;\n", pascalLang},
			{"a.pp", "interface\nimplementation\n", pascalLang},
		}
		for _, c := range cases {
			if got := DetectContent(c.path, c.head); got != c.want {
				t.Errorf("DetectContent(%q) = %v, want %v", c.path, name(got), name(c.want))
			}
		}
	})
}

func TestAccuracyOptConfigLanguages(t *testing.T) {
	t.Run("ninja", func(t *testing.T) {
		got := lineToks(ninjaLang, `rule cc`)
		if !hasTok(got, tok{Keyword, "rule"}) || !hasTok(got, tok{Function, "cc"}) {
			t.Fatalf("rule = %v", got)
		}
		got = lineToks(ninjaLang, `  command = gcc -c $in -o $out`)
		for _, w := range []tok{{Constant, "command"}, {Operator, "="}, {String, "gcc"}, {Operator, "$"}, {Constant, "in"}} {
			if !hasTok(got, w) {
				t.Fatalf("binding missing %v in %v", w, got)
			}
		}
		got = lineToks(ninjaLang, `build foo.o: cc foo.c $flags`)
		for _, w := range []tok{{Keyword, "build"}, {String, "foo.o"}, {Punct, ":"}, {Function, "cc"}, {String, "foo.c"}, {Operator, "$"}, {Constant, "flags"}} {
			if !hasTok(got, w) {
				t.Fatalf("build missing %v in %v", w, got)
			}
		}
	})

	t.Run("textproto", func(t *testing.T) {
		got := lineToks(textprotoLang, `enabled: true # flag`)
		if !hasTok(got, tok{Attribute, "enabled"}) || !hasTok(got, tok{Boolean, "true"}) || !hasTok(got, tok{Comment, "# flag"}) {
			t.Fatalf("textproto = %v", got)
		}
		if hasTok(got, tok{Operator, ":"}) || hasTok(got, tok{Key, "enabled"}) {
			t.Fatalf("colon or key should not be emitted: %v", got)
		}
	})

	t.Run("gomod", func(t *testing.T) {
		got := lineToks(gomodLang, `module example.com/app // mod`)
		if !hasTok(got, tok{Keyword, "module"}) || !hasTok(got, tok{Comment, "// mod"}) || hasTok(got, tok{String, "example.com/app"}) {
			t.Fatalf("module = %v", got)
		}
		got = lineToks(gomodLang, `require example.com/lib v1.2.3 // indirect`)
		if !hasTok(got, tok{Keyword, "require"}) || !hasTok(got, tok{String, "v1.2.3"}) || !hasTok(got, tok{Comment, "// indirect"}) {
			t.Fatalf("require = %v", got)
		}
		got = lineToks(gomodLang, `replace example.com/old => ./new`)
		if !hasTok(got, tok{Keyword, "replace"}) || !hasTok(got, tok{Operator, "=>"}) {
			t.Fatalf("replace = %v", got)
		}
		got = lineToks(gomodLang, `require (`)
		if !equalTokens(got, []tok{{Keyword, "require"}}) {
			t.Fatalf("require paren = %v", got)
		}
		got = lineToks(gomodLang, `go 1.21`)
		if !hasTok(got, tok{Keyword, "go"}) || !hasTok(got, tok{String, "1.21"}) {
			t.Fatalf("go version = %v", got)
		}
		got = lineToks(gomodLang, `retract [v1.0.0, v1.1.0]`)
		if !hasTok(got, tok{Keyword, "retract"}) || !hasTok(got, tok{String, "v1.0.0"}) || !hasTok(got, tok{String, "v1.1.0"}) {
			t.Fatalf("retract versions = %v", got)
		}
	})

	t.Run("sshconfig", func(t *testing.T) {
		got := lineToks(sshconfigLang, `Host prod # main`)
		if !hasTok(got, tok{Type, "Host"}) || !hasTok(got, tok{Tag, "prod"}) || !hasTok(got, tok{Comment, "# main"}) {
			t.Fatalf("host = %v", got)
		}
		got = lineToks(sshconfigLang, `Port 2222`)
		if !hasTok(got, tok{Keyword, "Port"}) || !hasTok(got, tok{Number, "2222"}) {
			t.Fatalf("port = %v", got)
		}
		got = lineToks(sshconfigLang, `ForwardAgent yes`)
		if !hasTok(got, tok{Keyword, "ForwardAgent"}) || !hasTok(got, tok{Boolean, "yes"}) {
			t.Fatalf("bool = %v", got)
		}
		got = lineToks(sshconfigLang, `User alice`)
		if !hasTok(got, tok{Keyword, "User"}) || !hasTok(got, tok{String, "alice"}) {
			t.Fatalf("user = %v", got)
		}
		got = lineToks(sshconfigLang, `ProxyCommand ssh -W %h:%p jump`)
		if !hasTok(got, tok{Keyword, "ProxyCommand"}) || !hasTok(got, tok{String, "ssh -W %h:%p jump"}) {
			t.Fatalf("proxy = %v", got)
		}
		got = lineToks(sshconfigLang, `Match host *.example.com`)
		if !hasTok(got, tok{Type, "Match"}) || !hasTok(got, tok{String, "host *.example.com"}) {
			t.Fatalf("match = %v", got)
		}
	})

	t.Run("caddy", func(t *testing.T) {
		got := lineToks(caddyLang, `example.com {`)
		if !equalTokens(got, []tok{{String, "example.com"}, {Punct, "{"}}) {
			t.Fatalf("site = %v", got)
		}
		got = lineToks(caddyLang, `reverse_proxy localhost:8080`)
		if !equalTokens(got, []tok{{Keyword, "reverse_proxy"}}) {
			t.Fatalf("reverse_proxy args should be plain: %v", got)
		}
	})

	t.Run("ini and editorconfig", func(t *testing.T) {
		got := lineToks(iniLang, `[section]`)
		if !equalTokens(got, []tok{{Punct, "["}, {Type, "section"}, {Punct, "]"}}) {
			t.Fatalf("ini section = %v", got)
		}
		got = lineToks(iniLang, `key = value # c`)
		if !equalTokens(got, []tok{{Key, "key"}, {Operator, "="}, {Comment, "# c"}}) {
			t.Fatalf("ini value plain = %v", got)
		}
		got = lineToks(editorconfigLang, `root = true`)
		if !hasTok(got, tok{Key, "root"}) || hasTok(got, tok{Boolean, "true"}) {
			t.Fatalf("editorconfig = %v", got)
		}
		got = lineToks(propertiesLang, `app.enabled = true`)
		if !hasTok(got, tok{Key, "enabled"}) || !hasTok(got, tok{String, "true"}) {
			t.Fatalf("properties unaffected = %v", got)
		}
	})

	t.Run("json5", func(t *testing.T) {
		got := lineToks(json5Lang, `{ key: 'val', ok: true } // c`)
		if !hasTok(got, tok{Constant, "key"}) || hasTok(got, tok{Key, "key"}) || !hasTok(got, tok{String, "'val'"}) {
			t.Fatalf("json5 = %v", got)
		}
		got = lineToks(json5Lang, `{ "quoted": 1 }`)
		if !hasTok(got, tok{Constant, `"quoted"`}) {
			t.Fatalf("json5 quoted key = %v", got)
		}
	})
}

func TestAccuracyOptLanguageRules(t *testing.T) {
	t.Run("forth", func(t *testing.T) {
		got := lineToks(forthLang, `: square dup * ;`)
		for _, w := range []tok{{Keyword, ":"}, {Function, "square"}, {Operator, "dup"}, {Operator, "*"}, {Keyword, ";"}} {
			if !hasTok(got, w) {
				t.Fatalf("forth missing %v in %v", w, got)
			}
		}
		got = lineToks(forthLang, `( a comment ) foo`)
		if !hasTok(got, tok{Comment, "( a comment )"}) || !hasTok(got, tok{Function, "foo"}) {
			t.Fatalf("forth comment = %v", got)
		}
	})

	t.Run("promql", func(t *testing.T) {
		got := lineToks(promqlLang, `sum by (job) (rate(http_total[5m]))`)
		for _, w := range []tok{{Keyword, "sum"}, {Keyword, "by"}, {Property, "job"}, {Function, "rate"}, {Function, "http_total"}} {
			if !hasTok(got, w) {
				t.Fatalf("promql missing %v in %v", w, got)
			}
		}
		got = lineToks(promqlLang, `http_requests{method="GET", code=~"2.."}`)
		for _, w := range []tok{{Function, "http_requests"}, {Property, "method"}, {Property, "code"}} {
			if !hasTok(got, w) {
				t.Fatalf("promql labels missing %v in %v", w, got)
			}
		}
		got = lineToks(promqlLang, `job:http_requests:rate5m`)
		if !hasTok(got, tok{Function, "job:http_requests:rate5m"}) {
			t.Fatalf("promql recording metric = %v", got)
		}
	})

	t.Run("capnp", func(t *testing.T) {
		got := lineToks(capnpLang, `struct Person { id @0 :UInt32; ref @0xabcdef1234567890; tag @foo; }`)
		for _, w := range []tok{{Keyword, "struct"}, {Type, "UInt32"}, {Property, "id"}, {Property, "ref"}, {Property, "tag"}, {Directive, "@0xabcdef1234567890"}, {Attribute, "@foo"}} {
			if !hasTok(got, w) {
				t.Fatalf("capnp missing %v in %v", w, got)
			}
		}
		if hasTok(got, tok{Number, "0"}) {
			t.Fatalf("capnp @0 version should be plain: %v", got)
		}
	})

	t.Run("turtle and sparql", func(t *testing.T) {
		got := lineToks(turtleLang, `@prefix ex: <http://example.org/#frag> .`)
		if !hasTok(got, tok{Keyword, "@prefix"}) || !hasTok(got, tok{Type, "ex:"}) || !hasTok(got, tok{Type, "<"}) || !hasTok(got, tok{Type, ">"}) {
			t.Fatalf("turtle = %v", got)
		}
		if hasTok(got, tok{Comment, "#frag> ."}) || hasTok(got, tok{Comment, "#frag>. "}) {
			t.Fatalf("turtle IRI opened a comment: %v", got)
		}
		got = lineToks(sparqlLang, `SELECT ?s WHERE { ?s <http://ex.org/#p> true }`)
		if !hasTok(got, tok{Keyword, "SELECT"}) || !hasTok(got, tok{Keyword, "WHERE"}) || !hasTok(got, tok{Boolean, "true"}) {
			t.Fatalf("sparql = %v", got)
		}
		for _, bad := range []tok{{Operator, "?"}, {Operator, "<"}, {Operator, ">"}, {Comment, "#p> true }"}} {
			if hasTok(got, bad) {
				t.Fatalf("sparql should not emit %v: %v", bad, got)
			}
		}
	})

	t.Run("haskell and hurl", func(t *testing.T) {
		got := lineToks(haskellLang, `f x | otherwise = x`)
		if !hasTok(got, tok{Boolean, "otherwise"}) {
			t.Fatalf("haskell otherwise = %v", got)
		}
		got = lineToks(hurlLang, `status == 200`)
		if !hasTok(got, tok{Function, "status"}) {
			t.Fatalf("hurl predicate = %v", got)
		}
		got = lineToks(hurlLang, `POST https://example.com`)
		if !hasTok(got, tok{Type, "POST"}) {
			t.Fatalf("hurl method = %v", got)
		}
	})

	t.Run("gn target functions", func(t *testing.T) {
		got := lineToks(gnLang, `executable("app") { deps = [] }`)
		if !hasTok(got, tok{Function, "executable"}) || !hasTok(got, tok{String, `"app"`}) {
			t.Fatalf("gn target = %v", got)
		}
		got = lineToks(gnLang, `if (true) {}`)
		if !hasTok(got, tok{Keyword, "if"}) {
			t.Fatalf("gn if = %v", got)
		}
	})

	t.Run("assembly", func(t *testing.T) {
		got := lineToks(asmLang, `mov rax, 1`)
		if !hasTok(got, tok{Function, "mov"}) || !hasTok(got, tok{Builtin, "rax"}) || !hasTok(got, tok{Number, "1"}) {
			t.Fatalf("asm = %v", got)
		}
		got = lineToks(asmLang, `.globl main`)
		if !hasTok(got, tok{Function, ".globl"}) {
			t.Fatalf("asm directive = %v", got)
		}
		got = lineToks(asmLang, `main:`)
		if !hasTok(got, tok{Label, "main"}) {
			t.Fatalf("asm label = %v", got)
		}
		got = lineToks(asmLang, `.Lloop:`)
		if !hasTok(got, tok{Label, ".Lloop"}) {
			t.Fatalf("asm local label = %v", got)
		}
	})

	t.Run("racket lang", func(t *testing.T) {
		got := lineToks(racketLang, `#lang racket/base`)
		if !equalTokens(got, []tok{{Keyword, "#lang"}, {Builtin, "racket/base"}}) {
			t.Fatalf("racket = %v", got)
		}
	})

	t.Run("just recipes", func(t *testing.T) {
		got := lineToks(justLang, `build: deps`)
		if !hasTok(got, tok{Function, "build"}) || !hasTok(got, tok{Punct, ":"}) {
			t.Fatalf("just header = %v", got)
		}
		got = lineToks(justLang, "\tgo test ./... -- -run Foo {{name}}")
		if hasTok(got, tok{Operator, "--"}) {
			t.Fatalf("just body suppressed -- failed: %v", got)
		}
		if !hasTok(got, tok{Operator, "{{"}) || !hasTok(got, tok{Operator, "}}"}) {
			t.Fatalf("just interpolation = %v", got)
		}
		got = lineToks(justLang, `export FOO := "bar" # note`)
		if !hasTok(got, tok{Keyword, "export"}) || !hasTok(got, tok{String, `"bar"`}) {
			t.Fatalf("just assignment = %v", got)
		}
	})

	t.Run("puppet", func(t *testing.T) {
		got := lineToks(puppetLang, `class web { $port = 80 } # ok`)
		if !hasTok(got, tok{Keyword, "class"}) || !hasTok(got, tok{Type, "web"}) || !hasTok(got, tok{Operator, "$"}) {
			t.Fatalf("puppet class = %v", got)
		}
		if hasTok(got, tok{Constant, "$port"}) {
			t.Fatalf("puppet $ should split: %v", got)
		}
		got = lineToks(puppetLang, `file { '/tmp/x': ensure => present, mode => '0644' }`)
		for _, w := range []tok{{Type, "file"}, {Property, "ensure"}, {Property, "mode"}} {
			if !hasTok(got, w) {
				t.Fatalf("puppet resource missing %v in %v", w, got)
			}
		}
		got = lineToks(puppetLang, `define foo::bar() {}`)
		if !hasTok(got, tok{Type, "foo"}) || !hasTok(got, tok{Type, "bar"}) {
			t.Fatalf("puppet define = %v", got)
		}
	})

	t.Run("gitcommit", func(t *testing.T) {
		lines := []string{"feat(parser)!: add x", "", "Body text: plain", "# comment"}
		idx := indexLines(t, gitcommitLang, lines)
		if got := spansOf(idx.Line(1), lines[0]); !equalTokens(got, []tok{
			{Keyword, "feat"}, {Punct, "("}, {Type, "parser"}, {Punct, ")"}, {Operator, "!"}, {Punct, ":"}, {Heading, "add x"},
		}) {
			t.Fatalf("gitcommit subject = %v", got)
		}
		if got := spansOf(idx.Line(3), lines[2]); len(got) != 0 {
			t.Fatalf("gitcommit body should be plain: %v", got)
		}
		if got := spansOf(idx.Line(4), lines[3]); !equalTokens(got, []tok{{Comment, "# comment"}}) {
			t.Fatalf("gitcommit comment = %v", got)
		}
	})

	t.Run("erlang", func(t *testing.T) {
		got := lineToks(erlangLang, `X = 1, Y = X.`)
		if hasTok(got, tok{Type, "X"}) || hasTok(got, tok{Type, "Y"}) {
			t.Fatalf("erlang uppercase vars should be plain: %v", got)
		}
		got = lineToks(erlangLang, `_Name = foo.`)
		if !hasTok(got, tok{Comment, "_Name"}) || !hasTok(got, tok{String, "foo"}) {
			t.Fatalf("erlang underscore/atom = %v", got)
		}
		got = lineToks(erlangLang, `_ = ok.`)
		if hasTok(got, tok{String, "_"}) || hasTok(got, tok{Comment, "_"}) {
			t.Fatalf("erlang wildcard should be plain: %v", got)
		}
		got = lineToks(erlangLang, `lists:reverse(List).`)
		if !hasTok(got, tok{Type, "lists"}) || !hasTok(got, tok{Operator, ":"}) || !hasTok(got, tok{Function, "reverse"}) {
			t.Fatalf("erlang remote = %v", got)
		}
		if hasTok(got, tok{Type, "List"}) {
			t.Fatalf("erlang List should be plain: %v", got)
		}
		got = lineToks(erlangLang, `-module(demo).`)
		if !hasTok(got, tok{Keyword, "module"}) || !hasTok(got, tok{Type, "demo"}) {
			t.Fatalf("erlang module attr = %v", got)
		}
		got = lineToks(erlangLang, `#user{name = "x"}`)
		if !hasTok(got, tok{Property, "name"}) {
			t.Fatalf("erlang record field = %v", got)
		}
		got = lineToks(erlangLang, `-record(user, {name = "x", age = 0}).`)
		if !hasTok(got, tok{Keyword, "record"}) || !hasTok(got, tok{Type, "user"}) || !hasTok(got, tok{Property, "name"}) || !hasTok(got, tok{Property, "age"}) {
			t.Fatalf("erlang record def = %v", got)
		}
	})

	t.Run("elixir", func(t *testing.T) {
		got := lineToks(elixirLang, `:ok`)
		if !equalTokens(got, []tok{{String, ":ok"}}) {
			t.Fatalf("elixir atom = %v", got)
		}
		got = lineToks(elixirLang, `%{key: 1, other: :val}`)
		if !hasTok(got, tok{String, "key"}) || !hasTok(got, tok{String, "other"}) || !hasTok(got, tok{String, ":val"}) {
			t.Fatalf("elixir keywords = %v", got)
		}
	})

	t.Run("ruby", func(t *testing.T) {
		got := lineToks(rubyLang, `@ivar = @@cvar`)
		if !hasTok(got, tok{Property, "@ivar"}) || !hasTok(got, tok{Property, "@@cvar"}) {
			t.Fatalf("ruby ivars = %v", got)
		}
		got = lineToks(rubyLang, `require "x"`)
		if !hasTok(got, tok{Function, "require"}) {
			t.Fatalf("ruby require = %v", got)
		}
		got = lineToks(rubyLang, `attr_reader :name`)
		if !hasTok(got, tok{Function, "attr_reader"}) || !hasTok(got, tok{String, ":name"}) {
			t.Fatalf("ruby attr/symbol = %v", got)
		}
	})

	t.Run("tcl", func(t *testing.T) {
		got := lineToks(tclLang, `set x $y`)
		if !hasTok(got, tok{Keyword, "set"}) || hasTok(got, tok{Constant, "$y"}) {
			t.Fatalf("tcl set = %v", got)
		}
		got = lineToks(tclLang, `puts hi`)
		if !hasTok(got, tok{Function, "puts"}) {
			t.Fatalf("tcl puts = %v", got)
		}
		got = lineToks(tclLang, `if {$x} { puts hi }`)
		if !hasTok(got, tok{Function, "puts"}) || hasTok(got, tok{Constant, "$x"}) {
			t.Fatalf("tcl block = %v", got)
		}
		got = lineToks(tclLang, `mycmd arg`)
		if !hasTok(got, tok{Function, "mycmd"}) {
			t.Fatalf("tcl command position = %v", got)
		}
	})

	t.Run("powershell", func(t *testing.T) {
		got := lineToks(powershellLang, `Get-ChildItem -Path .`)
		if !hasTok(got, tok{Function, "Get-ChildItem"}) || !hasTok(got, tok{Property, "Path"}) {
			t.Fatalf("powershell = %v", got)
		}
		got = lineToks(powershellLang, `get-childitem`)
		if !hasTok(got, tok{Function, "get-childitem"}) {
			t.Fatalf("powershell lowercase cmdlet = %v", got)
		}
	})

	t.Run("markup attribute quotes and doctype", func(t *testing.T) {
		got := lineToks(htmlLang, `<div class="x">`)
		if !hasTok(got, tok{Punct, `"`}) || !hasTok(got, tok{String, "x"}) {
			t.Fatalf("html attr = %v", got)
		}
		got = lineToks(htmlLang, `<!DOCTYPE html>`)
		if !hasTok(got, tok{Constant, "<!DOCTYPE html"}) {
			t.Fatalf("doctype = %v", got)
		}
		got = lineToks(xmlLang, `<a x="y">`)
		if !hasTok(got, tok{Key, "x"}) || !hasTok(got, tok{Punct, `"`}) || !hasTok(got, tok{String, "y"}) {
			t.Fatalf("xml attr = %v", got)
		}
	})

	t.Run("zig and c dot property", func(t *testing.T) {
		got := lineToks(zigLang, `const x = obj.field;`)
		if !hasTok(got, tok{Property, "field"}) {
			t.Fatalf("zig dot prop = %v", got)
		}
		got = lineToks(cLang, `int x = s.field;`)
		if !hasTok(got, tok{Property, "field"}) {
			t.Fatalf("c dot prop = %v", got)
		}
	})
}
