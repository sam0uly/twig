# crayon

**crayon** is a zero-dependency, line-incremental syntax tokenization library in pure Go across 100 languages, designed for both single-document tools (CLI printers, pagers, editors, static site generators) and two-sided diff viewers.

- **Zero external dependencies:** Imports only the Go standard library (`slices`, `strings`, `sync`, `sync/atomic`, `unicode/utf8`, `io`, `strconv`, `image/color`), ready to be extracted into a standalone Go module later.
- **Pay only for what you import:** The core tokenizer (`crayon`), two-sided diff indexer (`crayon/diff`), color palettes (`crayon/theme`), ANSI terminal renderer (`crayon/format/ansi`), and HTML renderer (`crayon/format/html`) are cleanly separated subpackages. Callers that only tokenize or render ANSI never pull in diff indexing or HTML escaping.
- **Line-incremental with resumable checkpoints:** Carries compact line-boundary state across block comments, multiline strings, raw strings (Rust, Swift, C#, Lua, C++, Python, PostgreSQL `$tag$`), heredocs, JSX trees, string interpolations, and up to two levels of embedded languages (HTML `<script>`/`<style>`, Vue/Svelte/Astro, ERB/EJS/Jinja/Liquid/HEEx/PHP, Markdown/Typst fenced code blocks).
- **Zero-alloc hot path & compact storage:** Reusing the span slice in `Scanner.ScanLine` allocates zero bytes per line, and `Index` / `diff.Index` pack tokens into 32-bit `Token` words stored in geometric slabs with two-level sparse line directories.

---

## Packages

| Import Path | Purpose |
| --- | --- |
| `samouly.fun/twig/crayon` | Core line scanner (`Scanner`), single-doc index (`Index`, `IndexBuilder`), `Tokenize`, `IndexDocument`, `Cursor`, `Language`, detection (`Detect`, `DetectContent`, `Lookup`, `Languages`) |
| `samouly.fun/twig/crayon/diff` | Two-sided diff indexing (`Builder`, `Index`) with shared unchanged context storage until sides diverge |
| `samouly.fun/twig/crayon/theme` | Immutable sRGB palettes & semantic styles (`Theme`, `Style`, `Color`, `CharmTonePanther`, `CharmToneTigraBlanca`, `GitHubDark`, `GitHubLight`, `CatppuccinMocha`, `CatppuccinLatte`, `GruvboxDark`, `GruvboxLight`, `RosePine`, `RosePineDawn`, `TokyoNight`, `OneDark`, `Dracula`, `Nord`, `Monokai`) |
| `samouly.fun/twig/crayon/format/ansi` | ANSI terminal SGR renderer (`TrueColor`, `ANSI256`, `ANSI16`, `NoColor`), line numbers, optional background fill |
| `samouly.fun/twig/crayon/format/html` | XSS-escaped HTML renderer with inline CSS styles or semantic CSS classes (`Formatter.CSS`), optional `<pre><code>` wrapper and line numbers |

---

## Quick Start

### 1. One-shot single document (`Tokenize` & `IndexDocument`)

```go
import "samouly.fun/twig/crayon"

lang := crayon.Detect("main.go", "")
src := "package main\nfunc main() {}\n"

for i, spans := range crayon.Tokenize(lang, src) {
	for _, sp := range spans {
		fmt.Printf("line %d [%d:%d] %s\n", i+1, sp.Start, sp.End, sp.Class)
	}
}

// Or pack tokens into a random-access index keyed by 1-based line number:
idx := crayon.IndexDocument(lang, src)
for _, tok := range idx.Line(2) {
	start, end, class := tok.Unpack()
	_, _, _ = start, end, class
}
```

### 2. Streaming & checkpoints (`Scanner`, `IndexBuilder`, `Cursor`)

```go
import "samouly.fun/twig/crayon"

lang := crayon.Lookup("go")
s := crayon.NewScanner(lang)
s.SetMaxLineBytes(2048) // cap emission on minified lines while tracking multiline state

var buf []crayon.Span
for _, line := range lines {
	buf = s.ScanLine(buf[:0], line)
}

// Snapshot an immutable checkpoint at any line boundary, and resume later:
cp := s.Cursor()
if !cp.Degraded() {
	resumed := crayon.NewScanner(cp.Language())
	resumed.SetCursor(cp)
	buf = resumed.ScanLine(buf[:0], nextLine)
}
```

### 3. Two-sided diff indexing (`crayon/diff`)

```go
import (
	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/diff"
)

lang := crayon.Lookup("go")
b := diff.NewBuilder(lang)
b.Context("package demo", 1, 1)
b.Old("/* old opens block comment", 2)
b.New("x := 1", 2)
b.Context("return x", 3, 3)

idx := b.Build()
oldTokens := idx.Old(3) // []crayon.Token — highlighted as Comment
newTokens := idx.New(3) // []crayon.Token — highlighted as Keyword + Plain
```

Diff viewers can bridge hunk gaps without keeping tokens via `SkipOld`, `SkipNew`, and `SkipContext`, isolate gaps with `Reset` / `ResetOld` / `ResetNew`, seed mid-file assumptions with `SeedMidFile`, and enforce memory caps during construction with `b.Bytes()`.

### 4. Rendering ANSI or HTML (`theme`, `format/ansi`, `format/html`)

```go
import (
	"os"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/format/ansi"
	"samouly.fun/twig/crayon/format/html"
	"samouly.fun/twig/crayon/theme"
)

lang := crayon.Detect("main.go", "")
src := "package main\nfunc main() {}\n"

// Terminal truecolor output with line numbers:
af := ansi.New(ansi.Options{
	Theme:       theme.CatppuccinMocha,
	Profile:     ansi.TrueColor,
	LineNumbers: true,
})
_ = af.Format(os.Stdout, lang, src)

// Standalone HTML with semantic CSS classes:
hf := html.New(html.Options{
	Theme:       theme.GitHubDark,
	WithClasses: true,
	Standalone:  true,
	LineNumbers: true,
})
css := html.CSS(theme.GitHubDark, "")
snippet := hf.FormatString(lang, src)
_, _ = css, snippet
```

---

## Language Discovery

```go
lang := crayon.Detect("Dockerfile.prod", "")               // filename, extension, or shebang on line 1
lang  = crayon.DetectContent("Widget.h", "@interface Foo") // inspects leading lines (shebang, .h C/C++/ObjC, modeline)
lang  = crayon.Lookup("ts")                                // lookup by canonical name, alias, extension, or filename
all  := crayon.Languages()                                 // all 100 built-in *Language values sorted by Name()
```

`*Language` is opaque and immutable; `Name()`, `Extensions()`, `Filenames()`, and `String()` are safe to call on `nil`.

---

## Token Model & Limits

- **`Class`:** `Plain`, `Keyword`, `Type`, `Function`, `String`, `Escape`, `Number`, `Constant`, `Boolean`, `Key`, `Tag`, `Comment`, `Doc`, `Operator`, `Punct` (`ClassCount` gives the enum size for sizing palette arrays).
- **`Span`:** `{ Start, End int32; Class Class }` — half-open byte offsets into the scanned line (`Span.Pack()` encodes into a `Token`).
- **`Token`:** 32-bit packed representation storing 14 bits for `Start`, 14 bits for length, and 4 bits for `Class` (`Unpack()`, `Start()`, `End()`, `Class()`, `Span()`).
  - `Span` APIs (`ScanLine`, `Tokenize`) emit spans across the full line. Packed `Token`/`Index` storage covers start offsets up to `16,383` bytes and lengths up to `8,192` bytes per token; spans starting past `16,383` are omitted from a packed `Index`.
  - Calling `SetMaxLineBytes(n)` suppresses emission for lines longer than `n` bytes while still updating multiline comment/string state.
- **Checkpoints (`Cursor`):** The zero `Cursor{}` represents start-of-file state. `Cursor.Equal(other)` rejects cross-language cursors and cursors whose `Degraded()` flag is set.

---

## Supported Languages (100 Tables)

- **Systems & compiled:** C, C++, Objective-C, CUDA, Rust, Go, Zig, D, Nim, Crystal, Odin, Mojo, Gleam, Fortran, Pascal, Assembly, LLVM IR, WebAssembly Text (`wat`)
- **Application & scripting:** Python, JavaScript, TypeScript, TSX, Java, C#, Kotlin, Swift, Scala, Dart, Groovy, Ruby, PHP (`php` code & HTML-embedded `php`), Lua, Luau, GDScript, Perl, Raku, R, Julia, PowerShell, Nushell, Shell (`sh`/`bash`/`zsh`/`fish`), Awk, Tcl, Vim script, Batch
- **Functional:** Haskell, Elm, OCaml, F#, Elixir, Erlang, Clojure, Common Lisp, PureScript
- **Web, markup & templates:** HTML, CSS/SCSS/Sass/Less, XML, Vue, Svelte, Astro, EEx/HEEx, ERB, EJS, Jinja2/Twig/Nunjucks, Handlebars/Mustache, Liquid, Markdown, reStructuredText, AsciiDoc, Typst, LaTeX, Mermaid
- **Data, schema & config:** SQL, JSON/JSONC/JSON5, YAML, TOML, INI, KDL, CUE, Rego, Jsonnet, Prisma, Thrift, GraphQL, Protocol Buffers, HCL/Terraform, Nix, Nginx, Dockerfile, Makefile, CMake, Diff/Patch
- **Hardware, shaders & smart contracts:** GLSL, WGSL, HLSL, Verilog, VHDL, Solidity, Visual Basic
