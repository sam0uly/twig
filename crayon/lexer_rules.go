package crayon

import "strings"

// scanTclBrace returns the offset just past the closing '}' of a Tcl braced
// word starting at src[i], tracking nested braces and backslash-escaped chars.
func scanTclBrace(src string, i int) int {
	depth := 0
	n := len(src)
	for j := i; j < n; j++ {
		switch src[j] {
		case '\\':
			if j+1 < n {
				j++
			}
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return j + 1
			}
		}
	}
	return n
}

// tclBlockBrace reports whether '{' at src[i] belongs to a Tcl control or
// procedure command rather than a braced string literal.
func tclBlockBrace(src string, i int) bool {
	k := i
	for k > 0 && isSpaceByte(src[k-1]) {
		k--
	}
	end := k
	for k > 0 && (isIdentCont(src[k-1]) || src[k-1] == '-') {
		k--
	}
	if isTclBlockCmd(src[k:end]) {
		return true
	}
	// Walk back to the start of the current statement (line start, ';', or '[')
	// so multi-brace forms like `proc greet {name} {` and `if {$x} { puts hi }`
	// treat both parameter/condition and body braces as code delimiters.
	s := i
	depth := 0
	for s > 0 {
		ch := src[s-1]
		if ch == '}' {
			depth++
		} else if ch == '{' && depth > 0 {
			depth--
		} else if depth == 0 && (ch == ';' || ch == '[' || ch == '\n') {
			break
		}
		s--
	}
	for s < i && isSpaceByte(src[s]) {
		s++
	}
	cmdEnd := s
	for cmdEnd < i && (isIdentCont(src[cmdEnd]) || src[cmdEnd] == '-') {
		cmdEnd++
	}
	return isTclBlockCmd(src[s:cmdEnd])
}

func isTclBlockCmd(word string) bool {
	switch word {
	case "if", "elseif", "else", "while", "for", "foreach", "switch", "proc",
		"namespace", "catch", "return", "expr", "uplevel", "upvar", "eval", "lmap":
		return true
	}
	return false
}

// latexDefinerRole reports whether prefix ends at the name slot immediately
// following a LaTeX macro-definition command (such as `\newcommand{\foo}` or
// `\def\foo`), without matching later tokens inside the definition body.
func latexDefinerRole(prefix string) bool {
	k := len(prefix)
	for k > 0 && isSpaceByte(prefix[k-1]) {
		k--
	}
	if k > 0 && prefix[k-1] == '{' {
		k--
		for k > 0 && isSpaceByte(prefix[k-1]) {
			k--
		}
	}
	if k > 0 && prefix[k-1] == '*' {
		k--
		for k > 0 && isSpaceByte(prefix[k-1]) {
			k--
		}
	}
	end := k
	for k > 0 && isASCIILetter(prefix[k-1]) {
		k--
	}
	if k == 0 || prefix[k-1] != '\\' {
		return false
	}
	switch prefix[k:end] {
	case "newcommand", "renewcommand", "providecommand",
		"newenvironment", "renewenvironment",
		"NewDocumentCommand", "RenewDocumentCommand",
		"NewDocumentEnvironment", "DeclareDocumentCommand", "NewCommand",
		"def", "gdef", "edef", "xdef",
		"newtheorem", "DeclareMathOperator", "newif":
		return true
	}
	return false
}

// latexKeywordCmd reports whether name (without its leading '\') is a LaTeX
// preamble, macro-definer, conditional, or math-symbol control sequence.
func latexKeywordCmd(name string) bool {
	switch name {
	case "documentclass", "documentstyle", "usepackage", "RequirePackage", "input",
		"frontmatter", "mainmatter", "backmatter",
		"else", "or", "fi", "ifcase",
		"def", "gdef", "edef", "xdef", "let", "global", "long", "outer",
		"newcommand", "renewcommand", "providecommand", "newenvironment", "renewenvironment",
		"NewDocumentCommand", "RenewDocumentCommand", "NewDocumentEnvironment",
		"DeclareDocumentCommand", "NewCommand", "newtheorem", "DeclareMathOperator", "newif":
		return true
	}
	if len(name) >= 2 && name[0] == 'i' && name[1] == 'f' {
		return true
	}
	switch name {
	case "alpha", "beta", "gamma", "delta", "epsilon", "varepsilon", "zeta", "eta",
		"theta", "vartheta", "iota", "kappa", "varkappa", "lambda", "mu", "nu", "xi",
		"omicron", "pi", "varpi", "rho", "varrho", "sigma", "varsigma", "tau",
		"upsilon", "phi", "varphi", "chi", "psi", "omega",
		"Gamma", "Delta", "Theta", "Lambda", "Xi", "Pi", "Sigma", "Upsilon", "Phi",
		"Psi", "Omega",
		"cdot", "cdots", "ldots", "vdots", "ddots", "times", "div", "pm", "mp", "ast",
		"star", "circ", "bullet", "oplus", "ominus", "otimes", "oslash", "odot",
		"bigcirc", "leq", "le", "geq", "ge", "neq", "ne", "equiv", "approx", "simeq",
		"cong", "propto", "ll", "gg", "prec", "succ", "subset", "supset", "subseteq",
		"supseteq", "in", "ni", "notin", "forall", "exists", "nexists", "emptyset",
		"varnothing", "sum", "prod", "coprod", "int", "iint", "iiint", "oint",
		"bigcup", "bigcap", "rightarrow", "leftarrow", "Rightarrow", "Leftarrow",
		"leftrightarrow", "Leftrightarrow", "to", "mapsto", "implies", "infty",
		"partial", "nabla", "hbar", "ell", "Re", "Im", "aleph", "prime", "angle",
		"perp", "parallel", "mid", "nmid", "langle", "rangle", "lfloor", "rfloor",
		"lceil", "rceil", "lbrace", "rbrace", "vert", "Vert", "backslash",
		"sin", "cos", "tan", "log", "ln", "exp", "lim", "max", "min", "sup", "inf",
		"det", "gcd", "quad", "qquad":
		return true
	}
	return false
}

// ctxClass resolves a contextual keyword candidate against p.ctxTab using the
// surrounding token positions.
func ctxClass(p *prepared, src string, start, end, first int) (Class, bool) {
	word := src[start:end]
	for k := range p.ctxTab {
		r := &p.ctxTab[k]
		if r.word != word {
			continue
		}
		if r.follow != 0 && !ctxFollowOK(src, end, r.follow) {
			continue
		}
		if r.pos != 0 && ctxPrevPos(src, start, first)&r.pos == 0 {
			continue
		}
		return r.class, true
	}
	return Plain, false
}

// ctxFollowOK reports whether the token following src[:end] matches follow.
func ctxFollowOK(src string, end int, follow ctxPos) bool {
	n := len(src)
	j := end
	spaced := false
	for j < n && isSpaceByte(src[j]) {
		j++
		spaced = true
	}
	if j >= n {
		return false
	}
	if src[j] == '(' {
		if spaced {
			return follow&ctxFollowParens != 0
		}
		return follow&ctxFollowParen != 0
	}
	return follow&ctxFollowIdent != 0 && isIdentStart(src[j])
}

// ctxPrevPos classifies the significant token immediately preceding start.
func ctxPrevPos(src string, start, first int) ctxPos {
	k := start
	for k > 0 && isSpaceByte(src[k-1]) {
		k--
	}
	if k == 0 || k == first {
		return ctxDeclStart
	}
	switch c := src[k-1]; {
	case c == '}':
		return ctxDeclStart | ctxAfterClose
	case c == ')' || c == ']':
		return ctxAfterClose
	case c == '(' || c == ',':
		return ctxAfterOpen
	case c == ';':
		return ctxDeclStart
	case c == '.':
		return ctxAfterDot
	case c == '=':
		return ctxAfterEq
	case c == '>':
		return ctxAfterArrow
	case c == '*':
		return ctxAfterStar
	case identContTable[c]:
		return ctxAfterIdent
	}
	return 0
}

// prevWordIs reports whether the significant token before start is word on a boundary.
func prevWordIs(src string, start int, word string) bool {
	k := start
	for k > 0 && isSpaceByte(src[k-1]) {
		k--
	}
	if k < len(word) || src[k-len(word):k] != word {
		return false
	}
	b := k - len(word)
	return b == 0 || !identContTable[src[b-1]]
}

// prevSigIs reports whether the significant token before start ends with mark.
func prevSigIs(src string, start int, mark string) bool {
	k := start
	for k > 0 && isSpaceByte(src[k-1]) {
		k--
	}
	return k >= len(mark) && src[k-len(mark):k] == mark
}

var javaChainHeads = [...]string{"new", "import", "package", "extends", "implements", "instanceof"}

// javaTypeChain reports whether the identifier ending at start is the tail of a
// dotted Java type reference following new, import, package, extends,
// implements, or instanceof.
func javaTypeChain(src string, start int) bool {
	k := start
	for k > 0 {
		for k > 0 && identContTable[src[k-1]] {
			k--
		}
		if k == 0 || src[k-1] != '.' {
			break
		}
		k--
	}
	w := k
	for w > 0 && isSpaceByte(src[w-1]) {
		w--
	}
	if w == 0 {
		return false
	}
	for _, kw := range javaChainHeads {
		b := w - len(kw)
		if b >= 0 && src[b:w] == kw && (b == 0 || !identContTable[src[b-1]]) {
			return true
		}
	}
	return false
}

// hasWordAt reports whether word appears at src[i:] on an identifier boundary.
func hasWordAt(src string, i int, word string) bool {
	n := len(src)
	if i+len(word) > n || src[i:i+len(word)] != word {
		return false
	}
	after := i + len(word)
	return after == n || !isIdentCont(src[after])
}

// jsFuncDecl reports whether the identifier ending at end binds a function or
// arrow expression (`name = function`, `name = async function`, `name = (...) =>`,
// `name = arg =>`) or tags a template literal (`tag`...“).
func jsFuncDecl(src string, end int) bool {
	n := len(src)
	j := end
	for j < n && isSpaceByte(src[j]) {
		j++
	}
	if j < n && src[j] == '`' {
		return true
	}
	if j >= n || src[j] != '=' {
		return false
	}
	j++
	if j < n && (src[j] == '=' || src[j] == '>') {
		return false
	}
	for j < n && isSpaceByte(src[j]) {
		j++
	}
	if j >= n {
		return false
	}
	if hasWordAt(src, j, "function") {
		return true
	}
	if hasWordAt(src, j, "async") {
		k := j + 5
		for k < n && isSpaceByte(src[k]) {
			k++
		}
		return hasWordAt(src, k, "function")
	}
	if src[j] == '(' {
		depth := 0
		for k := j; k < n; k++ {
			switch src[k] {
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 {
					k++
					for k < n && isSpaceByte(src[k]) {
						k++
					}
					return k+1 < n && src[k] == '=' && src[k+1] == '>'
				}
			}
		}
		return false
	}
	if isIdentStart(src[j]) {
		k := j
		for k < n && isIdentCont(src[k]) {
			k++
		}
		for k < n && isSpaceByte(src[k]) {
			k++
		}
		return k+1 < n && src[k] == '=' && src[k+1] == '>'
	}
	return false
}

// keyFollowsMakeTarget reports whether a Makefile identifier ending at from sits
// before a target ':' separator (excluding ':=' assignment).
func keyFollowsMakeTarget(src string, from int) bool {
	n := len(src)
	for i := from; i < n; i++ {
		if isSpaceByte(src[i]) {
			continue
		}
		if src[i] == ':' {
			return i+1 >= n || src[i+1] != '='
		}
		return false
	}
	return false
}

// cssSelectorFollow reports whether selector punctuation follows src[:end].
func cssSelectorFollow(src string, end, n int) bool {
	j := end
	for j < n && isSpaceByte(src[j]) {
		j++
	}
	if j >= n {
		return false
	}
	switch src[j] {
	case '{', ',', '.', '[', '>', '+', '~', '#', ':', '&':
		return true
	}
	return false
}

// cssSpacedCall reports whether whitespace after src[:end] leads to '('.
func cssSpacedCall(src string, end, n int) bool {
	j := end
	for j < n && isSpaceByte(src[j]) {
		j++
	}
	return j < n && src[j] == '('
}

// cssMediaLogical reports whether src[i:end] is "and", "or", or "not" before '('.
func cssMediaLogical(src string, i, end, n int) bool {
	switch src[i:end] {
	case "and", "or", "not":
	default:
		return false
	}
	return cssSpacedCall(src, end, n)
}

// cssURLBody locates the opening paren, trimmed operand start, and closing
// paren of a CSS url(...) call whose identifier ends at end.
func cssURLBody(src string, end, n int) (parenAt, bodyStart, closeAt int, ok bool) {
	j := end
	for j < n && isSpaceByte(src[j]) {
		j++
	}
	if j >= n || src[j] != '(' {
		return 0, 0, 0, false
	}
	parenAt = j
	k := j + 1
	for k < n && isSpaceByte(src[k]) {
		k++
	}
	bodyStart = k
	for k < n && src[k] != ')' {
		k++
	}
	if k >= n {
		return 0, 0, 0, false
	}
	closeAt = k
	for closeAt > bodyStart && (isSpaceByte(src[closeAt-1]) || src[closeAt-1] == '\r') {
		closeAt--
	}
	return parenAt, bodyStart, closeAt, true
}

// cssSelectorName reports whether src[i:end] is a CSS element selector name
// preceded by start-of-line or a selector combinator/delimiter.
func cssSelectorName(src string, i, end, n int) bool {
	k := i
	for k > 0 && isSpaceByte(src[k-1]) {
		k--
	}
	if k > 0 {
		switch c := src[k-1]; {
		case c == ',' || c == '{' || c == '}' || c == '>' || c == '+' || c == '~' || c == '*':
		case c == '/' && k > 1 && src[k-2] == '*':
		default:
			return false
		}
	}
	return cssSelectorFollow(src, end, n)
}

// isASCIIPunct reports whether c is an ASCII punctuation character for Markdown
// backslash-escape recognition.
func isASCIIPunct(c byte) bool {
	return (c >= '!' && c <= '/') || (c >= ':' && c <= '@') || (c >= '[' && c <= '`') || (c >= '{' && c <= '~')
}

// perlFollowsSub reports whether the word immediately preceding src[i:] (ignoring
// spaces and tabs) is "sub" on a word boundary.
func perlFollowsSub(src string, i int) bool {
	k := i
	for k > 0 && isSpaceByte(src[k-1]) {
		k--
	}
	return k >= 3 && src[k-3:k] == "sub" && (k == 3 || !identContTable[src[k-4]])
}

// appendDocLine emits block-comment src[from:to) as class, splitting @word tags
// out of documentation comments when tag is non-zero.
func appendDocLine(dst []Span, src string, from, to int, class, tag Class, maxEmit int) []Span {
	if from >= to || from > maxEmit {
		return dst
	}
	if class == Doc && tag != 0 {
		lim := to
		if tag == Key {
			if lim = from + 48; lim > to {
				lim = to
			}
		}
		if strings.IndexByte(src[from:lim], '@') >= 0 {
			return appendDocTags(dst, src, from, to, Doc, tag, maxEmit)
		}
	}
	return append(dst, Span{int32(from), int32(to), class})
}

// appendDocTags splits src[from:to) into docClass spans and @tag tokens.
func appendDocTags(dst []Span, src string, from, to int, docClass, tagClass Class, maxEmit int) []Span {
	emitFrom := from
	scan := from
	for scan < to {
		rel := strings.IndexByte(src[scan:to], '@')
		if rel < 0 {
			break
		}
		at := scan + rel
		// Only recognize tags after whitespace, '*', or inline '{' so email
		// addresses stay plain doc text.
		if at > from && !isSpaceByte(src[at-1]) && src[at-1] != '*' && src[at-1] != '{' {
			scan = at + 1
			continue
		}
		j := at + 1
		for j < to && isIdentCont(src[j]) {
			j++
		}
		if j <= at+1 {
			scan = at + 1
			continue
		}
		if emitFrom < at && emitFrom <= maxEmit {
			dst = append(dst, Span{int32(emitFrom), int32(at), docClass})
		}
		if at <= maxEmit {
			dst = append(dst, Span{int32(at), int32(j), tagClass})
		}
		emitFrom = j
		scan = j
	}
	if emitFrom < to && emitFrom <= maxEmit {
		dst = append(dst, Span{int32(emitFrom), int32(to), docClass})
	}
	return dst
}
