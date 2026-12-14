package crayon

import (
	"sync"
	"sync/atomic"

	"samouly.fun/twig/crayon/internal/slab"
)

// Class identifies the lexical role of a token.
// Classes follow semantic roles rather than grammar productions so callers can
// map them directly to a color palette.
type Class uint8

// Token classes. Plain represents unstyled text with no specialized class.
const (
	Plain Class = iota
	// Keyword is a control-flow keyword, declaration keyword, or directive.
	Keyword
	// Type is a type, class, or interface name.
	Type
	// Function is a function or method name at a call or definition site.
	Function
	// String is a quoted or raw literal string.
	String
	// Escape is an escape sequence or format placeholder inside a string.
	Escape
	// Number is a numeric literal.
	Number
	// Constant is a named constant, built-in sentinel, variable sigil, or symbol.
	Constant
	// Boolean is a boolean literal (such as true or false).
	Boolean
	// Key is a mapping key, object property, or attribute name.
	Key
	// Tag is a markup element name or template delimiter tag.
	Tag
	// Comment is an ordinary comment.
	Comment
	// Doc is a documentation comment.
	Doc
	// Operator is an operator token.
	Operator
	// Punct is a bracket, delimiter, or separator.
	Punct
	// ClassCount is the number of defined Class values, useful for sizing
	// palette lookup tables.
	ClassCount
)

// String returns the human-readable name of c, or "Unknown" if out of range.
func (c Class) String() string {
	switch c {
	case Plain:
		return "Plain"
	case Keyword:
		return "Keyword"
	case Type:
		return "Type"
	case Function:
		return "Function"
	case String:
		return "String"
	case Escape:
		return "Escape"
	case Number:
		return "Number"
	case Constant:
		return "Constant"
	case Boolean:
		return "Boolean"
	case Key:
		return "Key"
	case Tag:
		return "Tag"
	case Comment:
		return "Comment"
	case Doc:
		return "Doc"
	case Operator:
		return "Operator"
	case Punct:
		return "Punct"
	default:
		return "Unknown"
	}
}

// A Span is a half-open [Start, End) byte range within a single source line
// paired with a semantic [Class]. Spans emitted for a line are ordered and
// non-overlapping.
type Span struct {
	Start, End int32
	Class      Class
}

// Pack encodes s as a packed 32-bit [Token], returning false if s is empty or
// exceeds the 14-bit offset or length limits (16,383 bytes).
func (s Span) Pack() (Token, bool) {
	if s.Start < 0 || s.Start > slab.TokenMax || s.End <= s.Start || s.End-s.Start > slab.TokenMaxLen {
		return 0, false
	}
	return Token(uint32(s.Start)<<(slab.TokenLenBits+slab.TokenClassBits) |
		uint32(s.End-s.Start)<<slab.TokenClassBits |
		uint32(s.Class)&slab.TokenClassMask), true
}

// A Token encodes a single highlighted byte range within a line as a 32-bit
// packed value:
//
//	bits 18..31: start byte offset (0..16383)
//	bits  4..17: byte length (1..16383)
//	bits  0..3:  Class (4-bit token role)
type Token uint32

// Unpack returns the half-open [start, end) byte offsets and [Class] of t.
func (t Token) Unpack() (start, end int32, class Class) {
	start = int32(t >> (slab.TokenLenBits + slab.TokenClassBits))
	length := int32((t >> slab.TokenClassBits) & slab.TokenMaxLen)
	return start, start + length, Class(t & slab.TokenClassMask)
}

// Start returns the starting byte offset of t.
func (t Token) Start() int32 {
	return int32(t >> (slab.TokenLenBits + slab.TokenClassBits))
}

// End returns the exclusive ending byte offset of t.
func (t Token) End() int32 {
	_, end, _ := t.Unpack()
	return end
}

// Class returns the lexical [Class] of t.
func (t Token) Class() Class {
	return Class(t & slab.TokenClassMask)
}

// Span returns the unpacked [Span] value for t.
func (t Token) Span() Span {
	start, end, class := t.Unpack()
	return Span{Start: start, End: end, Class: class}
}

// interpKind identifies how a string literal embeds expressions or variables.
type interpKind uint8

const (
	interpNone interpKind = iota
	// interpDollarBrace scans ${expr} (JS/TS template literals, Nix strings, HCL, CMake).
	interpDollarBrace
	// interpDollarVar scans ${expr} and $var (PHP, Perl, Kotlin, Dart, Groovy).
	interpDollarVar
	// interpShell scans ${expr}, $(cmd), and $var (Shell, Dockerfile, PowerShell).
	interpShell
	// interpHashBrace scans #{expr} (Ruby, Crystal, Elixir).
	interpHashBrace
	// interpBrace scans {expr} with {{ and }} escapes (Python f-strings,
	// C# interpolated strings).
	interpBrace
	// interpBackslash scans \(expr) (Swift strings, CUE strings).
	interpBackslash
	// interpBraceLuau scans {expr} in Luau backtick strings (no {{ / }} doubling
	// and no ':' format specifiers, so `{player:GetName()}` and `{{a = 1}}` work).
	interpBraceLuau
)

// atKind identifies how a language interprets the '@' prefix.
type atKind uint8

const (
	atNone atKind = iota
	// atObjC highlights Objective-C @interface/@property directives and @"..."
	// NSString literals.
	atObjC
	// atDecorator highlights @decorator and @Annotation names.
	atDecorator
)

// stringRule describes one string delimiter of a language.
type stringRule struct {
	// Quote is the delimiter byte.
	Quote byte
	// Escape is the escape byte, or zero for a raw string.
	Escape byte
	// MultiLine lets the string run past the end of the line.
	MultiLine bool
	// Repeat makes three Quote bytes in a row open a multi-line string, as in
	// Python docstrings.
	Repeat bool
	// Pair makes two Quote bytes in a row the delimiter, as in Nix indented
	// strings. The same pair introduces escapes so scanString keeps ''' and
	// ''${ inside the string body.
	Pair bool
	// DoubleEscape treats a doubled quote ('' or "") inside the string as an
	// escaped quote rather than closing the literal (SQL, Fortran, YAML/PowerShell
	// single-quoted strings).
	DoubleEscape bool
	// Interp selects expression or variable interpolation inside strings opened
	// by this rule.
	Interp interpKind
}

// literalFlags enables language-specific literal and syntax rules beyond C-style
// defaults. Checking this single bitmask avoids branching for languages that do
// not use them.
type literalFlags uint32

// Literal rule bits. Each rule runs only for languages that set its flag.
const (
	// litChar reads ' + one rune or one escape + ' as a character literal
	// (Haskell, Rust, F#, Elm, Julia).
	litChar literalFlags = 1 << iota
	// litBase reads hash-prefixed radix literals such as Erlang 16#FF and 2#1010.
	litBase
	// litDollar reads Erlang character literals such as $a and $\n.
	litDollar
	// litSized reads Verilog sized and unbased literals (8'hFF, 4'b1010, 'bz).
	litSized
	// litDigitQuote absorbs C++14 single-quote digit separators (1'000'000).
	litDigitQuote
	// litRust enables Rust macros (println!), turbofish calls, raw identifiers
	// (r#type), lifetimes ('a, 'static), attributes (#[derive(...)]), and
	// byte/C strings (b"...", c"...", b'x').
	litRust
	// litCSS enables CSS at-rules (@media), hex colors (#ff00aa), custom
	// properties (--accent), units (12px, 2rem), !important, and pseudo-class
	// key guards.
	litCSS
	// litMarkdown enables Markdown emphasis (*italic*, **bold**, _italic_,
	// __bold__) and multi-backtick inline code spans.
	litMarkdown
	// litWordSuffix allows trailing '!', '?', or '*' on identifiers (Clojure
	// set!, Lisp let*, Crystal as?).
	litWordSuffix
	// litPrintf highlights printf-style format verbs (%s, %+v, %02x, %w, %%)
	// as Escape inside quoted strings.
	litPrintf
	// litBraceFmt highlights Rust format!/println! placeholders ({}, {:?},
	// {:#?}, {name:.2}) as Escape inside quoted strings.
	litBraceFmt
	// litYAML enables YAML anchors (&a), aliases (*a), tags (!tag, !!str),
	// document markers (---, ...), and strict mapping-key colon rules.
	litYAML
	// litTOML enables TOML [section] and [[array.table]] headers.
	litTOML
	// litShell enables shell ANSI-C $'...' strings, unquoted ${VAR}/$((...)),
	// and FOO=bar assignment keys.
	litShell
	// litMake enables Makefile automatic variables ($<, $^, $+, $@, $*) and
	// $(VAR)/${VAR} references.
	litMake
	// litDocker restricts Dockerfile instruction keywords to the start of a
	// line (and AS after FROM) so shell commands after RUN keep their tokens.
	litDocker
	// litGo enables Go compiler directives (//go:build, //go:embed, //go:generate)
	// and Go-specific type-position rules in isDotType.
	litGo
	// litJS enables JS/TS optional property keys (foo?: T), optional calls
	// (fn?.()), keyword-named object literal keys, and #private fields.
	litJS
	// litRuby enables Ruby @ivar and @@cvar instance/class variables.
	litRuby
	// litPHP enables PHP {$obj->prop} curly variable interpolation in strings.
	litPHP
	// litRawTriple treats triple-quoted strings ("""...""") as raw with no
	// backslash escapes (Kotlin, Scala, Nim, F#).
	litRawTriple
	// litHCL enables HCL double-dollar interpolation escaping ($${) inside
	// double-quoted strings and unquoted heredocs.
	litHCL
	// litDiff routes lines through the unified diff/patch scanner.
	litDiff
	// litAsciiDoc handles AsciiDoc delimited comment blocks (lines of 4+ '/'
	// characters closed by a line with the same slash count).
	litAsciiDoc
	// litJava enables Java positional type-chain, constructor, and method-reference
	// classification rules.
	litJava
)

// ctxPos is a bitmask of surrounding token shapes matched by contextual keyword rules.
type ctxPos uint16

const (
	ctxDeclStart ctxPos = 1 << iota
	ctxAfterClose
	ctxAfterOpen
	ctxAfterIdent
	ctxAfterDot
	ctxAfterEq
	ctxAfterArrow
	ctxAfterStar
	ctxFollowIdent
	ctxFollowParen
	ctxFollowParens
)

// ctxRule classifies a contextual word only when the preceding and following
// token shapes satisfy pos and follow. Zero means no constraint.
type ctxRule struct {
	word   string
	class  Class
	pos    ctxPos
	follow ctxPos
}

// rawKind identifies the terminator rule of a raw string.
type rawKind uint8

// rawKind values. When stateRaw is set, run() holds the '#' count (Rust, Swift),
// '=' count (Lua), quote count (C# raw), or quote/triple flags (Python).
const (
	rawRust rawKind = iota + 1
	rawSwift
	rawSwiftMulti
	rawCSharpVerbatim
	rawCSharpRaw
	rawLua
	rawCpp
	rawPython
	rawSQLDollar
	rawNim
	rawShellAnsiC
	rawSingleVerbatim
)

// embedRule describes an embedded language region hosted inside another
// language (such as HTML <script>, template <?php ... ?>, or Markdown fences).
// Openers match anywhere outside comments and strings (or at line start for
// fenced blocks); closers match either mid-line or at line start depending on
// Fence and LineFence, returning control to the host scanner.
type embedRule struct {
	// Open and Close are literal markers, e.g. "<script" and "</script".
	Open, Close string
	// Lang is the inner language when no attribute says otherwise.
	Lang *Language
	// Attr is an attribute whose value chooses the language, e.g. "lang".
	Attr string
	// ByAttr maps an attribute value to a language.
	ByAttr map[string]*Language
	// Fence marks a markdown fenced code block: a line whose first non-space
	// run of three or more backticks or tildes opens it, and a line with no
	// fewer of the same char, and nothing else, closes it. Open and Close do
	// not apply to a fence.
	Fence bool
	// BacktickOnly restricts Fence embeds to backtick fences so languages where
	// tildes have another meaning (e.g. Typst non-breaking spaces) do not treat
	// tildes as code fences.
	BacktickOnly bool
	// LineFence marks a whole-line frontmatter fence (e.g. Astro's "---" ... "---"):
	// a line whose trimmed content equals Open starts the region and a matching
	// trimmed Close line ends it.
	LineFence bool
}

// A Language is an opaque, immutable lexical definition for a source language.
// Instances are obtained from [Detect], [DetectContent], [Lookup], or
// [Languages], and are safe for concurrent use across goroutines.
type Language struct {
	name    string
	exts    []string
	files   []string
	lineCmt []string
	// docCmt holds line comment markers that introduce documentation comments.
	docCmt []string
	block  [2]string
	// docBlock treats a block comment opened with a doubled '*' or '!' as Doc.
	docBlock bool
	// blockAlt is an optional secondary block comment pair (e.g. D /+ +/).
	blockAlt [2]string
	strings  []stringRule
	// keywords, types, consts, bools, and builtins hold space-separated word lists.
	keywords string
	types    string
	consts   string
	bools    string
	builtins string
	// keySep names the separator that turns a preceding identifier into Key
	// (':' for mappings/objects, '=' for TOML/INI keys). Zero disables the rule.
	keySep byte
	// markup enables HTML/XML tag and attribute scanning.
	markup bool
	// heading is the byte opening a line heading at column 0 (e.g. '#' in Markdown).
	heading byte
	// atoms highlights ":name" symbols as Constant (Elixir, Erlang, Ruby, Clojure).
	atoms bool
	// jsx enables JSX tag, child, and {expression} mode tracking.
	jsx bool
	// embed lists nested language regions contained inside this host language.
	embed []embedRule
	// vars highlights "$name" variables as Constant (Shell, PHP, PowerShell).
	vars bool
	// hyphen permits hyphens inside identifiers (YAML keys, CSS properties, HTML attributes).
	hyphen bool
	// attrs prevents "#[" from starting a line comment (e.g. PHP 8 attributes).
	attrs bool
	// hashSpace restricts '#' line comments to line start or after whitespace
	// (plus shell separators when vars is set) so words like "a#b" stay values.
	hashSpace bool
	// braceStr treats balanced {..} words (not preceded by '$') as strings in Tcl.
	braceStr bool
	// commentFirst recognizes lineCmt markers only as the first non-blank token
	// on a line (used by Vim script to distinguish '"' comments from strings).
	commentFirst bool
	// hints enables heuristic classification: ident followed by '(' as Function,
	// and uppercase identifiers as Type.
	hints bool
	// raw lists raw string forms recognized by this language.
	raw []rawKind
	// nest makes block comments nest instead of closing at the first close token.
	nest bool
	// noCase indexes reserved words case-insensitively (SQL, Fortran, VB, Batch).
	noCase bool
	// regex lets '/' open a regex literal when an expression may start.
	regex bool
	// heredoc selects here-document parsing rules, or hdNone.
	heredoc heredocKind
	// preproc treats leading '#' lines as C-family preprocessor directives.
	preproc bool
	// lineStr opens a string to EOL when a line begins with this prefix (Zig "\\").
	lineStr string
	// mustache scans {{ ... }} template regions in markup and attribute values as JS.
	mustache bool
	// vue scans :attr, @attr, #attr, and v- directive values as JS.
	vue bool
	// svelte scans Svelte {expr} interpolations and {#if}/{:else}/{/if} blocks as JS.
	svelte bool
	// literals enables language-specific literal and syntax flags.
	literals literalFlags
	// interp enables C# interpolated string prefixes ($"..." and $@"...").
	interp bool
	// blockScalar enables YAML | and > indented block scalars.
	blockScalar bool
	// backslashCmd highlights LaTeX \command sequences as Keyword.
	backslashCmd bool
	// atPrefix controls '@' handling (Objective-C directives or decorators).
	atPrefix atKind
	// numSuffix absorbs standard numeric type suffixes (u64, f32, ULL, n, i, j).
	numSuffix bool
	// contextual lists soft keywords whose class depends on surrounding tokens.
	contextual []ctxRule

	once sync.Once
	p    atomic.Pointer[prepared]
}

// Name returns the canonical name of l (such as "go" or "typescript"), or ""
// if l is nil.
func (l *Language) Name() string {
	if l == nil {
		return ""
	}
	return l.name
}

// Extensions returns a fresh copy of the file extensions registered for l
// (including the leading dot, such as ".go"), or nil if l is nil or has none.
func (l *Language) Extensions() []string {
	if l == nil || len(l.exts) == 0 {
		return nil
	}
	out := make([]string, len(l.exts))
	copy(out, l.exts)
	return out
}

// Filenames returns a fresh copy of the exact filenames associated with l
// (such as "Makefile" or "Dockerfile"), or nil if l is nil or has none.
func (l *Language) Filenames() []string {
	if l == nil || len(l.files) == 0 {
		return nil
	}
	out := make([]string, len(l.files))
	copy(out, l.files)
	return out
}

// String returns l.Name(), implementing [fmt.Stringer].
func (l *Language) String() string {
	return l.Name()
}
