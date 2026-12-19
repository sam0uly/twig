package crayon

import "testing"

// TestSemanticElixirDocstrings verifies @moduledoc/@doc triple-quoted strings
// become Doc while ordinary triple-quoted strings stay String.
func TestSemanticElixirDocstrings(t *testing.T) {
	lines := []string{
		`@moduledoc """`,
		`  A documented module.`,
		`"""`,
		`@doc """`,
		`  Adds one.`,
		`"""`,
		`@typedoc """T"""`,
		`@shortdoc """S"""`,
		`s = """not docs"""`,
	}
	idx := indexLines(t, elixirLang, lines)
	for _, n := range []int{1, 2, 3, 4, 5, 6} {
		got := spansOf(idx.Line(n), lines[n-1])
		if !hasTok(got, tok{Doc, `"""`}) && n%3 == 1 {
			t.Fatalf("docstring opener line %d missing Doc: %v", n, got)
		}
		if n%3 == 2 && (len(got) != 1 || got[0].class != Doc) {
			t.Fatalf("docstring body line %d = %v, want Doc", n, got)
		}
		for _, sp := range got {
			if sp.class == String {
				t.Fatalf("docstring line %d emitted String: %v", n, got)
			}
		}
	}
	if got := spansOf(idx.Line(7), lines[6]); !hasTok(got, tok{Doc, `"""T"""`}) {
		t.Fatalf("@typedoc = %v", got)
	}
	if got := spansOf(idx.Line(8), lines[7]); !hasTok(got, tok{Doc, `"""S"""`}) {
		t.Fatalf("@shortdoc = %v", got)
	}
	if got := spansOf(idx.Line(9), lines[8]); !hasTok(got, tok{String, `"""not docs"""`}) || hasTok(got, tok{Doc, `"""not docs"""`}) {
		t.Fatalf("normal triple string = %v", got)
	}
}

// TestSemanticGraphQL verifies descriptions, field definitions with args,
// enum values, directive locations, fragments, and directive attributes.
func TestSemanticGraphQL(t *testing.T) {
	lines := []string{
		`"""A cached key.`,
		`Newest first."""`,
		`type Query {`,
		`  entries(limit: Int = 16): [Entry!]!`,
		`}`,
		`enum State { READY Expired ready }`,
		`enum Color {`,
		`  Red`,
		`  blue`,
		`}`,
		`directive @auth(role: String) on FIELD_DEFINITION | OBJECT`,
		`fragment EntryFields on Entry {`,
		`  key`,
		`  ...EntryFields`,
		`}`,
	}
	idx := indexLines(t, graphqlLang, lines)
	if got := spansOf(idx.Line(1), lines[0]); !hasTok(got, tok{Doc, `"""A cached key.`}) {
		t.Fatalf("description opener = %v", got)
	}
	if got := spansOf(idx.Line(2), lines[1]); !hasTok(got, tok{Doc, `Newest first."""`}) {
		t.Fatalf("description body = %v", got)
	}
	if got := spansOf(idx.Line(4), lines[3]); !hasTok(got, tok{Property, "entries"}) ||
		!hasTok(got, tok{Property, "limit"}) || hasTok(got, tok{Function, "entries"}) {
		t.Fatalf("field definition with args = %v", got)
	}
	if got := spansOf(idx.Line(6), lines[5]); !hasTok(got, tok{Constant, "READY"}) ||
		!hasTok(got, tok{Constant, "Expired"}) || !hasTok(got, tok{Constant, "ready"}) {
		t.Fatalf("same-line enum values = %v", got)
	}
	if got := spansOf(idx.Line(8), lines[7]); !hasTok(got, tok{Constant, "Red"}) {
		t.Fatalf("multiline enum value = %v", got)
	}
	if got := spansOf(idx.Line(9), lines[8]); !hasTok(got, tok{Property, "blue"}) {
		t.Fatalf("multiline lowercase enum value = %v", got)
	}
	if got := spansOf(idx.Line(11), lines[10]); !hasTok(got, tok{Attribute, "@auth"}) ||
		!hasTok(got, tok{Type, "FIELD_DEFINITION"}) || !hasTok(got, tok{Type, "OBJECT"}) {
		t.Fatalf("directive definition = %v", got)
	}
	if got := spansOf(idx.Line(12), lines[11]); !hasTok(got, tok{Function, "EntryFields"}) ||
		!hasTok(got, tok{Keyword, "on"}) || !hasTok(got, tok{Type, "Entry"}) {
		t.Fatalf("fragment definition = %v", got)
	}
	if got := spansOf(idx.Line(13), lines[12]); !hasTok(got, tok{Property, "key"}) {
		t.Fatalf("selection field = %v", got)
	}
	if got := spansOf(idx.Line(14), lines[13]); !hasTok(got, tok{Function, "EntryFields"}) {
		t.Fatalf("fragment spread = %v", got)
	}
}

// TestSemanticNushell verifies shebang directives, def names, and interpolated
// $"..." / $'...' strings.
func TestSemanticNushell(t *testing.T) {
	got := lineToks(nushellLang, `#!/usr/bin/env nu`)
	if !equalTokens(got, []tok{{Directive, "#!/usr/bin/env nu"}}) {
		t.Fatalf("shebang = %v", got)
	}
	got = lineToks(nushellLang, `export def greet [name: string]`)
	if !hasTok(got, tok{Function, "greet"}) {
		t.Fatalf("def name = %v", got)
	}
	got = lineToks(nushellLang, `$"($cfg.prefix-text) ($name)"`)
	for _, w := range []tok{
		{String, `$"`},
		{Punct, "("},
		{Constant, "$cfg"},
		{Punct, "."},
		{Property, "prefix-text"},
		{Punct, ")"},
		{Punct, "("},
		{Constant, "$name"},
		{Punct, ")"},
		{String, `"`},
	} {
		if !hasTok(got, w) {
			t.Fatalf("double interpolation missing %v in %v", w, got)
		}
	}
	got = lineToks(nushellLang, `$'($x)'`)
	for _, w := range []tok{{String, `$'`}, {Punct, "("}, {Constant, "$x"}, {Punct, ")"}, {String, `'`}} {
		if !hasTok(got, w) {
			t.Fatalf("single interpolation missing %v in %v", w, got)
		}
	}
}

// TestSemanticTypst verifies markup/code separation, headings, units, and raw
// fenced blocks.
func TestSemanticTypst(t *testing.T) {
	got := lineToks(typstLang, "Inline `code` and *bold* text.")
	if hasTok(got, tok{Keyword, "and"}) || hasTok(got, tok{Type, "Inline"}) {
		t.Fatalf("typst prose tokenized as code: %v", got)
	}
	if !hasTok(got, tok{String, "`code`"}) || !hasTok(got, tok{String, "*bold*"}) {
		t.Fatalf("typst inline markup = %v", got)
	}
	got = lineToks(typstLang, `= Typst Paper`)
	if !equalTokens(got, []tok{{Heading, "= Typst Paper"}}) {
		t.Fatalf("typst heading = %v", got)
	}
	got = lineToks(typstLang, `#set text(size: 11pt, hyphenate: true)`)
	for _, w := range []tok{{Keyword, "set"}, {Function, "text"}, {Property, "size"}, {Number, "11pt"}, {Property, "hyphenate"}, {Boolean, "true"}} {
		if !hasTok(got, w) {
			t.Fatalf("typst code missing %v in %v", w, got)
		}
	}
	lines := []string{`#let f(x) = {`, `  if x == none {`, `    return auto`, `  }`, `}`, "```rust", `fn main() {}`, "```"}
	idx := indexLines(t, typstLang, lines)
	for _, n := range []int{2, 3, 4} {
		got = spansOf(idx.Line(n), lines[n-1])
		if n == 2 && !hasTok(got, tok{Keyword, "if"}) {
			t.Fatalf("type code line 2 missing if: %v", got)
		}
		if n == 3 && !hasTok(got, tok{Keyword, "return"}) {
			t.Fatalf("type code line 3 missing return: %v", got)
		}
	}
	if got = spansOf(idx.Line(7), lines[6]); !equalTokens(got, []tok{{String, "fn main() {}"}}) || hasTok(got, tok{Keyword, "fn"}) {
		t.Fatalf("typst fence body = %v", got)
	}
	if got = spansOf(idx.Line(8), lines[7]); !equalTokens(got, []tok{{String, "```"}}) {
		t.Fatalf("typst fence closer = %v", got)
	}
}

// TestSemanticPHP verifies property access, $this, property declarations, and
// whole-comment PHPDoc blocks.
func TestSemanticPHP(t *testing.T) {
	got := lineToks(phpLang, `$obj->prop ?->other`)
	for _, w := range []tok{{Property, "prop"}, {Property, "other"}} {
		if !hasTok(got, w) {
			t.Fatalf("php property access missing %v in %v", w, got)
		}
	}
	got = lineToks(phpLang, `$this->slots`)
	if !hasTok(got, tok{Operator, "$"}) || !hasTok(got, tok{Builtin, "this"}) || !hasTok(got, tok{Property, "slots"}) {
		t.Fatalf("php $this = %v", got)
	}
	got = lineToks(phpLang, `"hi $this $name"`)
	if !hasTok(got, tok{Operator, "$"}) || !hasTok(got, tok{Builtin, "this"}) || !hasTok(got, tok{Constant, "$name"}) {
		t.Fatalf("php string $this = %v", got)
	}
	got = lineToks(phpLang, `public function __construct(private readonly int $capacity = 16)`)
	if !hasTok(got, tok{Property, "$capacity"}) {
		t.Fatalf("php promoted property = %v", got)
	}
	got = lineToks(phpLang, `private array $slots = [];`)
	if !hasTok(got, tok{Property, "$slots"}) {
		t.Fatalf("php property declaration = %v", got)
	}
	got = lineToks(phpLang, `public function push(string $key): void`)
	if hasTok(got, tok{Property, "$key"}) || !hasTok(got, tok{Constant, "$key"}) {
		t.Fatalf("php parameter = %v", got)
	}
	lines := []string{`/**`, ` * @param int $x`, ` */`}
	idx := indexLines(t, phpLang, lines)
	for n, line := range lines {
		got = spansOf(idx.Line(n+1), line)
		if len(got) != 1 || got[0].class != Comment {
			t.Fatalf("phpdoc line %d = %v, want one Comment", n+1, got)
		}
	}
	got = lineToks(phpLang, `/** @throws Foo */`)
	if !equalTokens(got, []tok{{Comment, "/** @throws Foo */"}}) {
		t.Fatalf("phpdoc = %v", got)
	}
}

// TestSemanticPowerShell verifies booleans/constants, variables, type
// literals, parameters, and cmdlets.
func TestSemanticPowerShell(t *testing.T) {
	got := lineToks(powershellLang, `$true $false $null $name`)
	for _, w := range []tok{{Boolean, "$true"}, {Boolean, "$false"}, {Constant, "$null"}, {Constant, "$name"}} {
		if !hasTok(got, w) {
			t.Fatalf("powershell variable missing %v in %v", w, got)
		}
	}
	got = lineToks(powershellLang, `[CmdletBinding()] [System.Collections.Generic.List[string]] [psobject]`)
	if !hasTok(got, tok{Type, "CmdletBinding"}) || hasTok(got, tok{Function, "CmdletBinding"}) ||
		!hasTok(got, tok{Type, "System"}) || !hasTok(got, tok{Type, "List"}) ||
		!hasTok(got, tok{Type, "string"}) || !hasTok(got, tok{Type, "psobject"}) {
		t.Fatalf("powershell type literals = %v", got)
	}
	got = lineToks(powershellLang, `Get-ChildItem -Path . -Filter *.go | ForEach-Object`)
	if !hasTok(got, tok{Function, "Get-ChildItem"}) || !hasTok(got, tok{Property, "Path"}) ||
		!hasTok(got, tok{Property, "Filter"}) || !hasTok(got, tok{Function, "ForEach-Object"}) {
		t.Fatalf("powershell cmdlets/params = %v", got)
	}
	if hasTok(got, tok{Keyword, "Filter"}) || hasTok(got, tok{Type, "Path"}) {
		t.Fatalf("powershell params misclassified: %v", got)
	}
	got = lineToks(powershellLang, `if ($a -ge $b) { $this.Count }`)
	if !hasTok(got, tok{Operator, "ge"}) || !hasTok(got, tok{Property, "Count"}) {
		t.Fatalf("powershell operator/property = %v", got)
	}
}

// TestSemanticProto verifies syntax, package, field types, and RPC keywords.
func TestSemanticProto(t *testing.T) {
	got := lineToks(protoLang, `syntax = "proto3";`)
	if !hasTok(got, tok{Keyword, "syntax"}) {
		t.Fatalf("proto syntax = %v", got)
	}
	got = lineToks(protoLang, `package twig.v1;`)
	if !hasTok(got, tok{Keyword, "package"}) || !hasTok(got, tok{Type, "twig"}) || !hasTok(got, tok{Type, "v1"}) {
		t.Fatalf("proto package = %v", got)
	}
	got = lineToks(protoLang, `  string key = 1;`)
	if !hasTok(got, tok{Type, "string"}) || !hasTok(got, tok{Number, "1"}) {
		t.Fatalf("proto field = %v", got)
	}
	got = lineToks(protoLang, `  rpc Watch(ListRequest) returns (stream Entry);`)
	if !hasTok(got, tok{Keyword, "rpc"}) || !hasTok(got, tok{Keyword, "returns"}) {
		t.Fatalf("proto rpc = %v", got)
	}
}

// TestSemanticShaders verifies GLSL built-ins, HLSL semantics, CUDA built-ins,
// dot properties, preprocessor directives, and same-line cbuffer fields.
func TestSemanticShaders(t *testing.T) {
	got := lineToks(glslLang, `#version 450 core`)
	if !hasTok(got, tok{Keyword, "version"}) {
		t.Fatalf("glsl directive = %v", got)
	}
	got = lineToks(glslLang, `void main() { gl_Position = vec4(gl_FragColor.xyz, gl_GlobalInvocationID.x); }`)
	for _, w := range []tok{{Builtin, "gl_Position"}, {Builtin, "gl_FragColor"}, {Builtin, "gl_GlobalInvocationID"}, {Property, "xyz"}, {Property, "x"}} {
		if !hasTok(got, w) {
			t.Fatalf("glsl missing %v in %v", w, got)
		}
	}
	got = lineToks(hlslLang, `float4 PSMain(float2 uv : TEXCOORD0) : SV_Target { return tex.Sample(uv); }`)
	if !hasTok(got, tok{Builtin, "SV_Target"}) || !hasTok(got, tok{Function, "Sample"}) {
		t.Fatalf("hlsl semantics = %v", got)
	}
	got = lineToks(hlslLang, `cbuffer CB : register(b0) { float4x4 mvp; };`)
	if !hasTok(got, tok{Type, "cbuffer"}) || !hasTok(got, tok{Function, "register"}) ||
		!hasTok(got, tok{Type, "float4x4"}) || !hasTok(got, tok{Property, "mvp"}) {
		t.Fatalf("hlsl cbuffer = %v", got)
	}
	got = lineToks(cudaLang, `int i = blockIdx.x * blockDim.x + threadIdx.x + gridDim.x + warpSize;`)
	for _, w := range []tok{{Type, "int"}, {Property, "x"}} {
		if !hasTok(got, w) {
			t.Fatalf("cuda missing %v in %v", w, got)
		}
	}
	for _, name := range []string{"blockIdx", "blockDim", "threadIdx", "gridDim", "warpSize"} {
		if hasTok(got, tok{Builtin, name}) || hasTok(got, tok{Keyword, name}) {
			t.Fatalf("cuda launch variable %s should stay plain: %v", name, got)
		}
	}
}

// TestSemanticCFields verifies same-line struct/class field declarations and
// preprocessor directives.
func TestSemanticCFields(t *testing.T) {
	got := lineToks(cLang, `typedef struct { unsigned head; int slots[4]; } ring_t;`)
	if !hasTok(got, tok{Property, "head"}) || !hasTok(got, tok{Property, "slots"}) {
		t.Fatalf("c struct fields = %v", got)
	}
	got = lineToks(cppLang, `class Vec { int x; double y; };`)
	if !hasTok(got, tok{Property, "x"}) || !hasTok(got, tok{Property, "y"}) {
		t.Fatalf("cpp class fields = %v", got)
	}
	got = lineToks(cppLang, `int main() { int local = 1; return local; }`)
	if hasTok(got, tok{Property, "local"}) {
		t.Fatalf("cpp local misclassified as property: %v", got)
	}
	got = lineToks(cppLang, `#include <vector>`)
	if !hasTok(got, tok{Keyword, "include"}) {
		t.Fatalf("cpp directive = %v", got)
	}
	got = lineToks(cppLang, `p->field = obj.value;`)
	if !hasTok(got, tok{Property, "field"}) || !hasTok(got, tok{Property, "value"}) {
		t.Fatalf("cpp dot/arrow property = %v", got)
	}
}

// TestSemanticML verifies OCaml and PureScript function definitions and
// whitespace application calls.
func TestSemanticML(t *testing.T) {
	got := lineToks(ocamlLang, `let rec fact n =`)
	if !hasTok(got, tok{Function, "fact"}) {
		t.Fatalf("ocaml definition = %v", got)
	}
	got = lineToks(ocamlLang, `let create ?(capacity = 16) () = { capacity; slots = [] }`)
	if !hasTok(got, tok{Function, "create"}) {
		t.Fatalf("ocaml optional definition = %v", got)
	}
	got = lineToks(ocamlLang, `let mask = 0xff`)
	if hasTok(got, tok{Function, "mask"}) {
		t.Fatalf("ocaml value binding = %v", got)
	}
	got = lineToks(ocamlLang, `push cache "one";`)
	if !hasTok(got, tok{Function, "push"}) || hasTok(got, tok{Function, "cache"}) {
		t.Fatalf("ocaml application = %v", got)
	}
	got = lineToks(ocamlLang, `let f = List.filteri (fun i _ -> i < n) xs`)
	if !hasTok(got, tok{Function, "filteri"}) || hasTok(got, tok{Function, "i"}) {
		t.Fatalf("ocaml lambda = %v", got)
	}
	got = lineToks(purescriptLang, `fact n = if n < 2 then 1 else n * fact (n - 1)`)
	if !hasTok(got, tok{Function, "fact"}) || !hasTok(got, tok{Keyword, "if"}) || !hasTok(got, tok{Keyword, "then"}) {
		t.Fatalf("purescript definition = %v", got)
	}
	got = lineToks(purescriptLang, `fact :: Int -> Int`)
	if !hasTok(got, tok{Function, "fact"}) || !hasTok(got, tok{Type, "Int"}) {
		t.Fatalf("purescript signature = %v", got)
	}
	got = lineToks(purescriptLang, `main = log (show (fact 10))`)
	for _, w := range []tok{{Function, "log"}, {Function, "show"}, {Function, "fact"}} {
		if !hasTok(got, w) {
			t.Fatalf("purescript application missing %v in %v", w, got)
		}
	}
}

// TestSemanticNginxMermaid verifies nginx directives/values and mermaid colon
// punctuation.
func TestSemanticNginxMermaid(t *testing.T) {
	got := lineToks(nginxLang, `worker_connections 1024;`)
	if !equalTokens(got, []tok{{Constant, "worker_connections"}, {Number, "1024"}, {Punct, ";"}}) {
		t.Fatalf("nginx worker_connections = %v", got)
	}
	for _, src := range []string{`worker_processes 1;`, `events {`} {
		got = lineToks(nginxLang, src)
		if len(got) == 0 || got[0].class != Constant {
			t.Fatalf("nginx top-level directive %q = %v", src, got)
		}
	}
	got = lineToks(nginxLang, `location / {`)
	if !hasTok(got, tok{Keyword, "location"}) || !hasTok(got, tok{String, "/"}) || !hasTok(got, tok{Punct, "{"}) {
		t.Fatalf("nginx location = %v", got)
	}
	if hasTok(got, tok{Operator, "/"}) {
		t.Fatalf("nginx location path split into operator: %v", got)
	}
	got = lineToks(nginxLang, `root /var/www/html;`)
	if !hasTok(got, tok{Keyword, "root"}) || hasTok(got, tok{String, "/var/www/html"}) {
		t.Fatalf("nginx root path = %v", got)
	}
	got = lineToks(nginxLang, `server_name example.com;`)
	if !hasTok(got, tok{Keyword, "server_name"}) || hasTok(got, tok{String, "example.com"}) {
		t.Fatalf("nginx server_name = %v", got)
	}
	got = lineToks(mermaidLang, `User->>Core: diff`)
	if !hasTok(got, tok{Operator, "->>"}) || !hasTok(got, tok{Punct, ":"}) || hasTok(got, tok{Operator, ":"}) {
		t.Fatalf("mermaid sequence message = %v", got)
	}
	got = lineToks(mermaidLang, `Note over User,Core: fast path`)
	if !hasTok(got, tok{Keyword, "Note"}) || !hasTok(got, tok{Punct, ":"}) {
		t.Fatalf("mermaid note = %v", got)
	}
}
