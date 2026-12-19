package semantic

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"samouly.fun/twig/crayon"
)

// TokenType is an LSP semantic token type name.
type TokenType string

// Standard LSP semantic token types. The values match the names used in an LSP
// semantic tokens legend.
const (
	TokenTypeKeyword   TokenType = "keyword"
	TokenTypeType      TokenType = "type"
	TokenTypeFunction  TokenType = "function"
	TokenTypeVariable  TokenType = "variable"
	TokenTypeString    TokenType = "string"
	TokenTypeNumber    TokenType = "number"
	TokenTypeComment   TokenType = "comment"
	TokenTypeOperator  TokenType = "operator"
	TokenTypeNamespace TokenType = "namespace"
	TokenTypeParameter TokenType = "parameter"
	TokenTypeProperty  TokenType = "property"
	TokenTypeMacro     TokenType = "macro"
	TokenTypeModifier  TokenType = "modifier"
	TokenTypeDecorator TokenType = "decorator"
	TokenTypeLabel     TokenType = "label"
	TokenTypeRegexp    TokenType = "regexp"
)

// Short aliases for the standard LSP semantic token types.
const (
	Keyword   = TokenTypeKeyword
	Type      = TokenTypeType
	Function  = TokenTypeFunction
	Variable  = TokenTypeVariable
	String    = TokenTypeString
	Number    = TokenTypeNumber
	Comment   = TokenTypeComment
	Operator  = TokenTypeOperator
	Namespace = TokenTypeNamespace
	Parameter = TokenTypeParameter
	Property  = TokenTypeProperty
	Macro     = TokenTypeMacro
	Modifier  = TokenTypeModifier
	Decorator = TokenTypeDecorator
	Label     = TokenTypeLabel
	Regexp    = TokenTypeRegexp
)

// TokenModifier is an LSP semantic token modifier name.
type TokenModifier string

// Standard LSP semantic token modifiers used by the default legend.
const (
	ModDeclaration    TokenModifier = "declaration"
	ModDefinition     TokenModifier = "definition"
	ModReadonly       TokenModifier = "readonly"
	ModStatic         TokenModifier = "static"
	ModDeprecated     TokenModifier = "deprecated"
	ModAbstract       TokenModifier = "abstract"
	ModAsync          TokenModifier = "async"
	ModModification   TokenModifier = "modification"
	ModDocumentation  TokenModifier = "documentation"
	ModDefaultLibrary TokenModifier = "defaultLibrary"
)

// Legend is an LSP semantic tokens legend: ordered token types and modifiers
// whose slice indexes become the token type index and modifier bit positions in
// encoded tokens.
type Legend struct {
	TokenTypes     []string
	TokenModifiers []string
}

// DefaultLegend returns a fresh legend containing the standard LSP semantic
// token types and modifiers supported by this package.
func DefaultLegend() Legend {
	return Legend{
		TokenTypes: []string{
			string(TokenTypeKeyword),
			string(TokenTypeType),
			string(TokenTypeFunction),
			string(TokenTypeVariable),
			string(TokenTypeString),
			string(TokenTypeNumber),
			string(TokenTypeComment),
			string(TokenTypeOperator),
			string(TokenTypeNamespace),
			string(TokenTypeParameter),
			string(TokenTypeProperty),
			string(TokenTypeMacro),
			string(TokenTypeModifier),
			string(TokenTypeDecorator),
			string(TokenTypeLabel),
			string(TokenTypeRegexp),
		},
		TokenModifiers: []string{
			string(ModDeclaration),
			string(ModDefinition),
			string(ModReadonly),
			string(ModStatic),
			string(ModDeprecated),
			string(ModAbstract),
			string(ModAsync),
			string(ModModification),
			string(ModDocumentation),
			string(ModDefaultLibrary),
		},
	}
}

// Validate checks that l has at least one token type and contains no empty or
// duplicate names in either list.
func (l Legend) Validate() error {
	if len(l.TokenTypes) == 0 {
		return errors.New("semantic: legend has no token types")
	}
	seen := make(map[string]struct{}, len(l.TokenTypes))
	for i, t := range l.TokenTypes {
		if t == "" {
			return fmt.Errorf("semantic: token type at index %d is empty", i)
		}
		if _, ok := seen[t]; ok {
			return fmt.Errorf("semantic: duplicate token type %q", t)
		}
		seen[t] = struct{}{}
	}
	seenMods := make(map[string]struct{}, len(l.TokenModifiers))
	for i, m := range l.TokenModifiers {
		if m == "" {
			return fmt.Errorf("semantic: token modifier at index %d is empty", i)
		}
		if _, ok := seenMods[m]; ok {
			return fmt.Errorf("semantic: duplicate token modifier %q", m)
		}
		seenMods[m] = struct{}{}
	}
	return nil
}

// ClassMapping describes the LSP semantic token type and modifier names mapped
// from a [crayon.Class].
type ClassMapping struct {
	Type      TokenType
	Modifiers []string
}

// MapClass maps a crayon class to an LSP semantic token type and modifier
// names. It returns false for [crayon.Plain], out-of-range classes, and classes
// omitted from semantic output. Returned modifier slices are fresh copies.
//
// The default mapping is:
//
//	Keyword/Boolean/Heading -> keyword
//	Type/Tag                -> type
//	Function                -> function
//	String/Escape           -> string
//	Number                  -> number
//	Constant/Builtin        -> variable (+ readonly / defaultLibrary)
//	Key/Property            -> property
//	Comment                 -> comment
//	Doc                     -> comment (+ documentation)
//	Operator/Punct          -> operator
//	Directive/Macro         -> macro
//	Attribute               -> decorator
//	Label                   -> label
//	Regex                   -> regexp
func MapClass(c crayon.Class) (ClassMapping, bool) {
	switch c {
	case crayon.Keyword, crayon.Boolean, crayon.Heading:
		return ClassMapping{Type: TokenTypeKeyword}, true
	case crayon.Type, crayon.Tag:
		return ClassMapping{Type: TokenTypeType}, true
	case crayon.Function:
		return ClassMapping{Type: TokenTypeFunction}, true
	case crayon.String, crayon.Escape:
		return ClassMapping{Type: TokenTypeString}, true
	case crayon.Number:
		return ClassMapping{Type: TokenTypeNumber}, true
	case crayon.Constant:
		return ClassMapping{Type: TokenTypeVariable, Modifiers: []string{string(ModReadonly)}}, true
	case crayon.Builtin:
		return ClassMapping{Type: TokenTypeVariable, Modifiers: []string{string(ModDefaultLibrary)}}, true
	case crayon.Key, crayon.Property:
		return ClassMapping{Type: TokenTypeProperty}, true
	case crayon.Comment:
		return ClassMapping{Type: TokenTypeComment}, true
	case crayon.Doc:
		return ClassMapping{Type: TokenTypeComment, Modifiers: []string{string(ModDocumentation)}}, true
	case crayon.Operator, crayon.Punct:
		return ClassMapping{Type: TokenTypeOperator}, true
	case crayon.Directive, crayon.Macro:
		return ClassMapping{Type: TokenTypeMacro}, true
	case crayon.Attribute:
		return ClassMapping{Type: TokenTypeDecorator}, true
	case crayon.Label:
		return ClassMapping{Type: TokenTypeLabel}, true
	case crayon.Regex:
		return ClassMapping{Type: TokenTypeRegexp}, true
	default:
		return ClassMapping{}, false
	}
}

// Encoder incrementally encodes line-local crayon spans into LSP delta-encoded
// semantic tokens. Create an Encoder with [NewEncoder], call [Encoder.AddLine]
// with strictly increasing 0-based line numbers, and read the encoded 5-tuples
// with [Encoder.Tokens]. An Encoder is not safe for concurrent use.
type Encoder struct {
	typeIndex map[TokenType]int
	modIndex  map[string]int
	tokens    []int
	lastLine  int
	prevLine  int
	prevStart int
}

// NewEncoder returns an Encoder configured by legend, or an error if legend is
// invalid.
func NewEncoder(legend Legend) (*Encoder, error) {
	if err := legend.Validate(); err != nil {
		return nil, err
	}
	e := &Encoder{
		typeIndex: make(map[TokenType]int, len(legend.TokenTypes)),
		modIndex:  make(map[string]int, len(legend.TokenModifiers)),
		tokens:    make([]int, 0, 64),
		lastLine:  -1,
	}
	for i, t := range legend.TokenTypes {
		e.typeIndex[TokenType(t)] = i
	}
	for i, m := range legend.TokenModifiers {
		e.modIndex[m] = i
	}
	return e, nil
}

type pendingToken struct {
	start  int
	length int
	typ    int
	mods   int
}

// AddLine encodes the spans for one source line. line is a 0-based line number
// and text is the line without its trailing newline or carriage return. Spans
// are line-local byte ranges; out-of-range spans are clipped, overlapping spans
// are trimmed to start at the previous emitted token's end, and non-emitting
// classes are skipped. Calling AddLine with a non-increasing line number or a
// negative line returns an error.
func (e *Encoder) AddLine(line int, text string, spans []crayon.Span) error {
	if e == nil {
		return errors.New("semantic: nil encoder")
	}
	if line < 0 {
		return fmt.Errorf("semantic: negative line number %d", line)
	}
	if line <= e.lastLine {
		return fmt.Errorf("semantic: line %d is not after line %d", line, e.lastLine)
	}
	pending := make([]pendingToken, 0, len(spans))
	if len(spans) > 0 {
		ordered := make([]crayon.Span, len(spans))
		copy(ordered, spans)
		slices.SortStableFunc(ordered, func(a, b crayon.Span) int {
			if c := cmp.Compare(a.Start, b.Start); c != 0 {
				return c
			}
			return cmp.Compare(a.End, b.End)
		})
		lastEnd := 0
		for _, sp := range ordered {
			start, end, ok := normalizeSpan(text, sp)
			if !ok {
				continue
			}
			if start < lastEnd {
				start = lastEnd
				if end <= start {
					continue
				}
			}
			mapping, ok := MapClass(sp.Class)
			if !ok {
				continue
			}
			typeIdx, ok := e.typeIndex[mapping.Type]
			if !ok {
				return fmt.Errorf("semantic: legend missing token type %q for class %s", mapping.Type, sp.Class)
			}
			modMask := 0
			for _, name := range mapping.Modifiers {
				if bit, ok := e.modIndex[name]; ok {
					modMask |= 1 << bit
				}
			}
			length := utf16Len(text[start:end])
			if length == 0 {
				continue
			}
			pending = append(pending, pendingToken{
				start:  utf16Len(text[:start]),
				length: length,
				typ:    typeIdx,
				mods:   modMask,
			})
			lastEnd = end
		}
	}
	for _, pt := range pending {
		deltaLine := line - e.prevLine
		deltaStart := pt.start
		if deltaLine == 0 {
			deltaStart = pt.start - e.prevStart
		}
		e.tokens = append(e.tokens, deltaLine, deltaStart, pt.length, pt.typ, pt.mods)
		e.prevLine = line
		e.prevStart = pt.start
	}
	e.lastLine = line
	return nil
}

// Tokens returns a copy of the encoded 5-tuples: deltaLine, deltaStart, length,
// tokenType index, and tokenModifiers bitmask.
func (e *Encoder) Tokens() []int {
	if e == nil {
		return []int{}
	}
	out := make([]int, len(e.tokens))
	copy(out, e.tokens)
	return out
}

// EncodeLSP tokenizes src with lang and encodes its spans as LSP delta-encoded
// semantic tokens using legend. The returned slice contains groups of five ints
// (deltaLine, deltaStart, length, tokenType, tokenModifiers). When lang is nil
// or src is empty, EncodeLSP returns an empty slice after validating legend.
func EncodeLSP(lang *crayon.Language, src string, legend Legend) ([]int, error) {
	enc, err := NewEncoder(legend)
	if err != nil {
		return nil, err
	}
	if lang == nil || src == "" {
		return []int{}, nil
	}
	scanner := crayon.NewScanner(lang)
	var spans []crayon.Span
	lineNo := 0
	pos := 0
	for pos < len(src) {
		nl := strings.IndexByte(src[pos:], '\n')
		var rawLine string
		if nl >= 0 {
			rawLine = src[pos : pos+nl]
			pos += nl + 1
		} else {
			rawLine = src[pos:]
			pos = len(src)
		}
		line := strings.TrimSuffix(rawLine, "\r")
		spans = scanner.ScanLine(spans[:0], line)
		if err := enc.AddLine(lineNo, line, spans); err != nil {
			return nil, err
		}
		lineNo++
	}
	return enc.Tokens(), nil
}

// normalizeSpan clips sp to text and snaps it inward to UTF-8 rune boundaries.
func normalizeSpan(text string, sp crayon.Span) (int, int, bool) {
	n := len(text)
	start, end := int(sp.Start), int(sp.End)
	if start < 0 {
		start = 0
	}
	if end > n {
		end = n
	}
	if start >= n || end <= 0 || end <= start {
		return 0, 0, false
	}
	for start < end && start < n && !utf8.RuneStart(text[start]) {
		start++
	}
	for end > start && end < n && !utf8.RuneStart(text[end]) {
		end--
	}
	if end <= start {
		return 0, 0, false
	}
	return start, end, true
}

// utf16Len returns the number of UTF-16 code units needed to encode s.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}
