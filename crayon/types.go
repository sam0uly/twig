package crayon

import (
	"strings"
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
	// Directive is a preprocessor or compiler directive (#include, //go:build).
	Directive
	// Attribute is an annotation, attribute, or decorator (@decorator, #[derive]).
	Attribute
	// Builtin is a built-in variable or function name (self, this, len, print).
	Builtin
	// Heading is a markup section or document heading.
	Heading
	// Macro is a macro invocation or definition (println!, #define macro).
	Macro
	// Label is a loop label, lifetime ('a), or jump target.
	Label
	// Regex is a regular expression literal (/pattern/flags).
	Regex
	// Property is an object member or field name.
	Property
	// ClassCount is the number of defined Class values, useful for sizing
	// palette lookup tables.
	ClassCount
)

// Fallback returns the base [Class] (in Plain..Punct) that c degrades to for
// minimal palettes that only define the original 15 classes.
func (c Class) Fallback() Class {
	switch c {
	case Directive:
		return Keyword
	case Attribute, Label:
		return Tag
	case Builtin, Macro:
		return Function
	case Heading:
		return Keyword
	case Regex:
		return String
	case Property:
		return Key
	default:
		if c >= ClassCount {
			return Plain
		}
		return c
	}
}

var classNames = [ClassCount]string{
	Plain:     "Plain",
	Keyword:   "Keyword",
	Type:      "Type",
	Function:  "Function",
	String:    "String",
	Escape:    "Escape",
	Number:    "Number",
	Constant:  "Constant",
	Boolean:   "Boolean",
	Key:       "Key",
	Tag:       "Tag",
	Comment:   "Comment",
	Doc:       "Doc",
	Operator:  "Operator",
	Punct:     "Punct",
	Directive: "Directive",
	Attribute: "Attribute",
	Builtin:   "Builtin",
	Heading:   "Heading",
	Macro:     "Macro",
	Label:     "Label",
	Regex:     "Regex",
	Property:  "Property",
}

// String returns the human-readable name of c, or "Unknown" if out of range.
func (c Class) String() string {
	if int(c) < len(classNames) {
		return classNames[c]
	}
	return "Unknown"
}

// A Span is a half-open [Start, End) byte range within a single source line
// paired with a semantic [Class]. Spans emitted for a line are ordered and
// non-overlapping.
type Span struct {
	Start, End int32
	Class      Class
}

// Pack encodes s as a packed 32-bit [Token], returning false if s is empty or
// exceeds the start offset (16,383) or length (8,192) limits.
func (s Span) Pack() (Token, bool) {
	n := s.End - s.Start
	if s.Start < 0 || s.Start > slab.TokenMax || n <= 0 || n > slab.TokenMaxLen {
		return 0, false
	}
	return Token(uint32(s.Start)<<(slab.TokenLenBits+slab.TokenClassBits) |
		uint32(n-1)<<slab.TokenClassBits |
		uint32(s.Class)&slab.TokenClassMask), true
}

// A Token encodes a single highlighted byte range within a line as a 32-bit
// packed value:
//
//	bits 18..31: start byte offset (0..16383)
//	bits  5..17: byte length - 1 (1..8192 bytes)
//	bits  0..4:  Class (5-bit token role)
type Token uint32

// Unpack returns the half-open [start, end) byte offsets and [Class] of t.
func (t Token) Unpack() (start, end int32, class Class) {
	start = int32(t >> (slab.TokenLenBits + slab.TokenClassBits))
	length := int32((t>>slab.TokenClassBits)&(slab.TokenMaxLen-1)) + 1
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
	// interpNuParen scans (expr) in Nushell interpolated $"..." and $'...'
	// strings, keeping parentheses as delimiters and variables as variables.
	interpNuParen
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

type attrLang struct {
	attr string
	lang *Language
}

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
	ByAttr []attrLang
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
	// OpenClass and CloseClass set the token classes for inline Open and Close
	// delimiters. Zero (Plain) selects the default Tag class.
	OpenClass, CloseClass Class
}

// langFlags packs per-language boolean options into a single uint32.
type langFlags uint32

const (
	lfDocBlock langFlags = 1 << iota
	lfMarkup
	lfAtoms
	lfJSX
	lfVars
	lfHyphen
	lfAttrs
	lfHashSpace
	lfBraceStr
	lfCommentFirst
	lfHints
	lfNest
	lfNoCase
	lfRegex
	lfPreproc
	lfMustache
	lfVue
	lfSvelte
	lfInterp
	lfBlockScalar
	lfBackslashCmd
	lfNumSuffix
	lfLineStrBackslash
)

// A Language is an opaque, immutable lexical definition for a source language.
// Instances are obtained from [Detect], [DetectContent], [Lookup], or
// [Languages], and are safe for concurrent use across goroutines.
type Language struct {
	name     string
	extFiles string // ".ext1 .ext2" or ".ext1 .ext2|File1 File2"
	words    string // "kw|ty|co|bo|bi" (trailing empty sections omitted)
	base     *Language
	p        atomic.Pointer[prepared]
	literals literalFlags
	flags    langFlags
	rawMask  uint16
	lineCmt  uint8
	docCmt   uint8
	block    uint8
	blockAlt uint8
	strRule  uint8
	embed    uint8
	ctxRule  uint8
	fastScan uint8
	keySep   byte
	heading  byte
	heredoc  heredocKind
	atPrefix atKind
}

// Name returns the canonical name of l (such as "go" or "typescript"), or ""
// if l is nil.
func (l *Language) Name() string {
	if l == nil {
		return ""
	}
	return l.name
}

func splitSpace(s string) []string {
	if s == "" {
		return nil
	}
	n := 1
	for i := range len(s) {
		if s[i] == ' ' {
			n++
		}
	}
	out := make([]string, 0, n)
	start := 0
	for i := range len(s) {
		if s[i] == ' ' {
			if i > start {
				out = append(out, s[start:i])
			}
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Extensions returns a fresh copy of the file extensions registered for l
// (including the leading dot, such as ".go"), or nil if l is nil or has none.
func (l *Language) Extensions() []string {
	if l == nil || l.extFiles == "" {
		return nil
	}
	part := l.extFiles
	if bar := strings.IndexByte(part, '|'); bar >= 0 {
		part = part[:bar]
	}
	return splitSpace(part)
}

// Filenames returns a fresh copy of the exact filenames associated with l
// (such as "Makefile" or "Dockerfile"), or nil if l is nil or has none.
func (l *Language) Filenames() []string {
	if l == nil || l.extFiles == "" {
		return nil
	}
	bar := strings.IndexByte(l.extFiles, '|')
	if bar < 0 {
		return nil
	}
	return splitSpace(l.extFiles[bar+1:])
}

// wordSection returns one of the five '|'-delimited word lists on l (0=keywords,
// 1=types, 2=consts, 3=bools, 4=builtins) without including l.base.
func (l *Language) wordSection(idx int) string {
	s := l.words
	for range idx {
		bar := strings.IndexByte(s, '|')
		if bar < 0 {
			return ""
		}
		s = s[bar+1:]
	}
	if bar := strings.IndexByte(s, '|'); bar >= 0 {
		return s[:bar]
	}
	return s
}

// String returns l.Name(), implementing [fmt.Stringer].
func (l *Language) String() string {
	return l.Name()
}
