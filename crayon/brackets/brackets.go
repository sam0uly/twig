// Package brackets adds lexer-aware bracket matching, depth, rainbow levels,
// and unmatched-bracket diagnostics on top of crayon tokens.
//
// Brackets inside strings, comments, regexes, and escapes are ignored. Brackets
// in Plain bytes are still considered, so languages whose tokenizer omits
// punctuation from spans (for example JSON) still get bracket matching.
package brackets

import "samouly.fun/twig/crayon"

// Kind identifies a bracket family.
type Kind uint8

const (
	Paren Kind = iota
	Square
	Curly
)

// Open returns the opening byte for k, or 0 for an unknown kind.
func (k Kind) Open() byte {
	switch k {
	case Paren:
		return '('
	case Square:
		return '['
	case Curly:
		return '{'
	}
	return 0
}

// Close returns the closing byte for k, or 0 for an unknown kind.
func (k Kind) Close() byte {
	switch k {
	case Paren:
		return ')'
	case Square:
		return ']'
	case Curly:
		return '}'
	}
	return 0
}

// KindOf reports whether b is a bracket byte and which family it belongs to.
// opening reports whether b is an opener rather than a closer.
func KindOf(b byte) (kind Kind, opening, ok bool) {
	switch b {
	case '(':
		return Paren, true, true
	case ')':
		return Paren, false, true
	case '[':
		return Square, true, true
	case ']':
		return Square, false, true
	case '{':
		return Curly, true, true
	case '}':
		return Curly, false, true
	}
	return 0, false, false
}

// Pos is a 0-based line and column plus 0-based byte offset in the source.
type Pos struct {
	Line, Col, Offset int
}

// Pair is one matched opening/closing bracket pair.
type Pair struct {
	Kind    Kind
	Open    Pos
	Close   Pos
	Depth   int
	Rainbow int
}

// Diagnostic describes an unmatched or mismatched bracket.
type Diagnostic struct {
	Pos     Pos
	Kind    Kind
	Closing bool
	Message string
}

// Result is the analysis of one document.
type Result struct {
	Pairs       []Pair
	Depth       int
	MaxDepth    int
	Diagnostics []Diagnostic
}

type openBracket struct {
	kind    Kind
	pos     Pos
	byteOff int
	depth   int
}

func ignoredClass(c crayon.Class) bool {
	switch c {
	case crayon.String, crayon.Comment, crayon.Doc, crayon.Regex, crayon.Escape:
		return true
	}
	return false
}

// Analyze scans src with lang and matches (), [], and {} outside strings,
// comments, regexes, and escapes. It returns matched pairs in closing order,
// final and maximum nesting depth, and unmatched/mismatched diagnostics.
func Analyze(lang *crayon.Language, src string) Result {
	var res Result
	if lang == nil || src == "" {
		return res
	}
	lines := tokenLines(src)
	tokens := crayon.Tokenize(lang, src)
	var stack []openBracket
	offset := 0
	for li, line := range lines {
		spans := tokens[li]
		si := 0
		for col := 0; col < len(line); col++ {
			for si < len(spans) && int(spans[si].End) <= col {
				si++
			}
			cls := crayon.Plain
			if si < len(spans) && int(spans[si].Start) <= col {
				cls = spans[si].Class
			}
			if ignoredClass(cls) {
				continue
			}
			kind, opening, ok := KindOf(line[col])
			if !ok {
				continue
			}
			pos := Pos{Line: li, Col: col, Offset: offset + col}
			if opening {
				depth := len(stack) + 1
				if depth > res.MaxDepth {
					res.MaxDepth = depth
				}
				stack = append(stack, openBracket{kind: kind, pos: pos, byteOff: offset + col, depth: depth})
				continue
			}
			if len(stack) == 0 {
				res.Diagnostics = append(res.Diagnostics, Diagnostic{
					Pos: pos, Kind: kind, Closing: true, Message: "unmatched closing bracket",
				})
				continue
			}
			top := stack[len(stack)-1]
			if top.kind != kind {
				// Look for the matching opener deeper in the stack. If found,
				// the openers above it are unmatched; otherwise this closer is.
				match := -1
				for i := len(stack) - 1; i >= 0; i-- {
					if stack[i].kind == kind {
						match = i
						break
					}
				}
				if match < 0 {
					res.Diagnostics = append(res.Diagnostics, Diagnostic{
						Pos: pos, Kind: kind, Closing: true, Message: "unmatched closing bracket",
					})
					continue
				}
				for i := len(stack) - 1; i > match; i-- {
					un := stack[i]
					res.Diagnostics = append(res.Diagnostics, Diagnostic{
						Pos: un.pos, Kind: un.kind, Closing: false, Message: "unmatched opening bracket",
					})
				}
				top = stack[match]
				stack = stack[:match]
			} else {
				stack = stack[:len(stack)-1]
			}
			depth := top.depth
			if depth < 1 {
				depth = 1
			}
			res.Pairs = append(res.Pairs, Pair{
				Kind:    top.kind,
				Open:    top.pos,
				Close:   pos,
				Depth:   depth,
				Rainbow: (depth - 1) % 6,
			})
		}
		offset += len(line) + 1
	}
	for _, un := range stack {
		res.Diagnostics = append(res.Diagnostics, Diagnostic{
			Pos: un.pos, Kind: un.kind, Closing: false, Message: "unmatched opening bracket",
		})
	}
	res.Depth = len(stack)
	return res
}

func tokenLines(src string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(src); i++ {
		if src[i] == '\n' {
			line := src[start:i]
			if len(line) > 0 && line[len(line)-1] == '\r' {
				line = line[:len(line)-1]
			}
			lines = append(lines, line)
			start = i + 1
		}
	}
	if start < len(src) {
		line := src[start:]
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		lines = append(lines, line)
	} else if len(src) > 0 && src[len(src)-1] == '\n' && len(lines) == 0 {
		lines = append(lines, "")
	}
	return lines
}
