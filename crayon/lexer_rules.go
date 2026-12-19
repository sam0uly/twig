package crayon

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

const (
	tclBlockCmds       = " if elseif else while for foreach switch proc namespace catch return expr uplevel upvar eval lmap "
	declKeywords       = " class data newtype namespace struct record enum trait type interface union "
	dotTypeKeywords    = " type extends implements new as is chan interface of "
	switchDefaultStmts = " break return throw continue const let var if for while switch try case "
	erlangAttrs        = " module behaviour behavior export export_type import define record spec type opaque callback include include_lib compile vsn ifdef ifndef else endif undef "
	psOperators        = " eq ne gt ge lt le ieq ine igt ige ilt ile ceq cne cgt cge clt cle like notlike match notmatch contains notcontains in notin replace split join and or xor not band bor bxor bnot is isnot as shl shr f "
	latexDefinerCmds   = " newcommand renewcommand providecommand newenvironment renewenvironment " +
		"NewDocumentCommand RenewDocumentCommand NewDocumentEnvironment DeclareDocumentCommand NewCommand " +
		"def gdef edef xdef newtheorem DeclareMathOperator newif "
	latexCmdsBlob = " " +
		"DeclareDocumentCommand DeclareMathOperator Delta Gamma Im Lambda Leftarrow " +
		"Leftrightarrow NewCommand NewDocumentCommand NewDocumentEnvironment Omega Phi Pi " +
		"Psi Re RenewDocumentCommand RequirePackage Rightarrow Sigma Theta Upsilon " +
		"Vert Xi aleph alpha angle approx ast backmatter backslash beta " +
		"bigcap bigcup bullet cdots cdot chi circ cong coprod cos " +
		"ddots def delta det div documentclass documentstyle edef ell " +
		"else emptyset epsilon equiv eta exists exp fi forall " +
		"frontmatter gamma gcd gdef geq ge gg global hbar " +
		"ifcase iiint iint implies inf infty input int in iota " +
		"kappa lambda langle lceil ldots leftarrow leftrightarrow leq le " +
		"let lfloor lim ll ln log long mainmatter mapsto " +
		"max mid min mp mu nabla newcommand newenvironment newif " +
		"newtheorem nexists ni nmid notin nu neq ne odot " +
		"oint omega omicron ominus oplus or oslash otimes outer " +
		"parallel partial perp phi pi pm prec prime prod " +
		"propto providecommand psi qquad quad rangle rceil renewcommand " +
		"renewenvironment rfloor rho rightarrow rbrace lbrace simeq sin sigma " +
		"star subset subseteq succ sum sup supset supseteq tan " +
		"tau theta times to usepackage upsilon varepsilon varkappa varphi " +
		"varpi varrho varsigma vartheta vdots vert varnothing xdef xi zeta "
)

// wordInList reports whether word appears as a space-delimited entry in list
// (which must begin and end with ' '). Zero-allocation and out-of-line to keep
// word-set checks tiny in compiled code.
//
//go:noinline
func wordInList(list, word string) bool {
	if len(word) == 0 || strIndexByte(word, ' ') >= 0 {
		return false
	}
	for off := 1; off < len(list); {
		k := strIndex(list[off:], word)
		if k < 0 {
			return false
		}
		pos := off + k
		if list[pos-1] == ' ' && list[pos+len(word)] == ' ' {
			return true
		}
		off = pos + 1
	}
	return false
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
	return k > 0 && prefix[k-1] == '\\' && wordInList(latexDefinerCmds, prefix[k:end])
}

func latexKeywordCmd(name string) bool {
	if len(name) >= 2 && name[0] == 'i' && name[1] == 'f' {
		return true
	}
	return wordInList(latexCmdsBlob, name)
}

// elixirDocAttrBefore reports whether the triple-quoted string at src[i] is
// the value of an Elixir documentation attribute such as @moduledoc, @doc,
// @typedoc, or @shortdoc.
func elixirDocAttrBefore(src string, i int) bool {
	k := i
	for k > 0 && (src[k-1] == ' ' || src[k-1] == '\t') {
		k--
	}
	end := k
	for k > 0 && identContTable[src[k-1]] {
		k--
	}
	if k == end || k == 0 || src[k-1] != '@' {
		return false
	}
	switch src[k:end] {
	case "doc", "moduledoc", "typedoc", "shortdoc":
		return true
	}
	return false
}

// isDocStringOpen reports whether the triple-quoted string beginning at src[i]
// is a documentation string rather than a normal string literal.
func isDocStringOpen(l *Language, src string, i, first int, triple bool) bool {
	if !triple {
		return false
	}
	switch l {
	case elixirLang:
		return elixirDocAttrBefore(src, i)
	case graphqlLang:
		// GraphQL block strings ("""...""") are descriptions when they open a
		// definition at the start of a line; argument block strings are values.
		return i == first
	}
	return false
}

// ctxClass resolves a contextual keyword candidate against p.l.contextual using
// the surrounding token positions.
func ctxClass(p *prepared, src string, start, end, first int) (Class, bool) {
	word := src[start:end]
	rules := p.l.ctxRules()
	for k := range rules {
		r := &rules[k]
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
//
//go:noinline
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
//
//go:noinline
func prevSigIs(src string, start int, mark string) bool {
	k := start
	for k > 0 && isSpaceByte(src[k-1]) {
		k--
	}
	return k >= len(mark) && src[k-len(mark):k] == mark
}

// javaImportPkgPrefix reports whether src[start:] sits before the first ';' of
// an import or package statement that begins at first.
func javaImportPkgPrefix(src string, first, start int) bool {
	if first < 0 || first >= len(src) || start < first {
		return false
	}
	rest := src[first:]
	if !hasWordAt(rest, 0, "import") && !hasWordAt(rest, 0, "package") {
		return false
	}
	for k := first; k < start && k < len(src); k++ {
		if src[k] == ';' {
			return false
		}
	}
	return true
}

// javaTypeChain reports whether the identifier ending at start is the tail of a
// dotted Java type reference following new, import, package, extends,
// implements, or instanceof.
//
//go:noinline
func javaTypeChain(src string, start int) bool {
	if start == 0 {
		return false
	}
	if c := src[start-1]; c != '.' && c != ' ' && c != '\t' {
		return false
	}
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
	switch src[w-1] {
	case 'w':
		return w >= 3 && src[w-3:w] == "new" && (w == 3 || !identContTable[src[w-4]])
	case 's':
		if w >= 7 && src[w-7:w] == "extends" && (w == 7 || !identContTable[src[w-8]]) {
			return true
		}
		return w >= 10 && src[w-10:w] == "implements" && (w == 10 || !identContTable[src[w-11]])
	case 'f':
		return w >= 10 && src[w-10:w] == "instanceof" && (w == 10 || !identContTable[src[w-11]])
	}
	return false
}

// hasWordAt reports whether word appears at src[i:] on an identifier boundary.
//
//go:noinline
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
//
//go:noinline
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
	k := -1
	if src[j] == '(' {
		depth := 0
		for p := j; p < n; p++ {
			switch src[p] {
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 {
					k = p + 1
					goto checkArrow
				}
			}
		}
		return false
	} else if isIdentStart(src[j]) {
		k = j
		for k < n && isIdentCont(src[k]) {
			k++
		}
	}
	if k < 0 {
		return false
	}
checkArrow:
	for k < n && isSpaceByte(src[k]) {
		k++
	}
	return k+1 < n && src[k] == '=' && src[k+1] == '>'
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

// cssPseudoFollow reports whether src[:end] names a pseudo-class or
// pseudo-element after ':', including functional pseudos such as :not(...) and
// :nth-child(...).
func cssPseudoFollow(src string, end, n int) bool {
	return cssSelectorFollow(src, end, n) || cssSpacedCall(src, end, n)
}

// cssAtNamespaceBefore reports whether the token at i follows an @namespace
// at-rule, whose namespace name is a property-like identifier in the CSS
// grammar.
func cssAtNamespaceBefore(src string, i int) bool {
	k := i
	for k > 0 && isSpaceByte(src[k-1]) {
		k--
	}
	const at = "@namespace"
	if k >= len(at) && foldAt(src, k-len(at), at) {
		b := k - len(at)
		return b == 0 || (src[b-1] != '@' && !identContTable[src[b-1]])
	}
	return false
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
		case c == '.' || c == '#':
			// Class and id selectors are named by the following identifier.
		case c == '/' && k > 1 && src[k-2] == '*':
		default:
			return false
		}
	}
	return cssSelectorFollow(src, end, n)
}

// scssAtKeyword reports whether the SCSS at-keyword name is captured as a
// keyword by the gotreesitter SCSS highlight query.
func scssAtKeyword(w string) bool {
	switch w {
	case "at-root", "debug", "error", "extend", "forward", "mixin", "use", "warn",
		"function", "return", "include", "while", "each", "for":
		return true
	}
	return false
}

// lineSCSSQuery scans one SCSS line with the classes used by the gotreesitter
// SCSS query: // comments, keyword at-rules, function names, url()/plain
// values, and >=/<= operators; selectors, properties, variables, colors,
// numbers, block comments, and most punctuation stay plain.
func lineSCSSQuery(dst []Span, src string, st scanState, maxEmit int) ([]Span, scanState) {
	n := len(src)
	i := 0
	if st.inBlock() {
		if k := strIndex(src, "*/"); k >= 0 {
			i = k + 2
			st = 0
		} else {
			return dst, st
		}
	}
	for uint(i) < uint(n) {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if c == '/' && i+1 < n && src[i+1] == '/' {
			return emitCold(dst, i, n, Comment, maxEmit), 0
		}
		if c == '/' && i+1 < n && src[i+1] == '*' {
			if k := strIndex(src[i+2:], "*/"); k >= 0 {
				i = i + 2 + k + 2
				continue
			}
			return dst, stateBlock
		}
		if c == '"' || c == '\'' {
			j := i + 1
			for uint(j) < uint(n) {
				if src[j] == '\\' && j+1 < n {
					j += 2
					continue
				}
				if src[j] == c {
					j++
					break
				}
				j++
			}
			dst = emitCold(dst, i, j, String, maxEmit)
			i = j
			continue
		}
		if c == '$' {
			if e := scanVar(src, i, true); e > 0 {
				i = e
				continue
			}
			i++
			continue
		}
		if c == '#' {
			if e := scanHexColor(src, i); e > 0 {
				i = e
				continue
			}
			i++
			for uint(i) < uint(n) && (identContTable[src[i]] || src[i] == '-') {
				i++
			}
			continue
		}
		if c == '@' && uint(i)+1 < uint(n) && isIdentStart(src[i+1]) {
			end := i + 2
			for uint(end) < uint(n) && (identContTable[src[end]] || src[end] == '-') {
				end++
			}
			if scssAtKeyword(src[i+1 : end]) {
				dst = emitCold(dst, i, end, Keyword, maxEmit)
			}
			i = end
			continue
		}
		if c == '!' {
			i++
			for uint(i) < uint(n) && identContTable[src[i]] {
				i++
			}
			continue
		}
		if isDigit(c) || (c == '.' && uint(i)+1 < uint(n) && isDigit(src[i+1]) && dotStartsFloat(src, i)) {
			end := scanFastNum(src, i, 0, false)
			for uint(end) < uint(n) && identContTable[src[end]] {
				end++
			}
			i = end
			continue
		}
		if isIdentStart(c) || c == '-' {
			if c == '-' && (uint(i)+1 >= uint(n) || (!isIdentStart(src[i+1]) && src[i+1] != '-')) {
				i++
				continue
			}
			start := i
			end := i + 1
			if c == '-' {
				end = i + 2
			}
			for uint(end) < uint(n) && (identContTable[src[end]] ||
				(src[end] == '-' && uint(end)+1 < uint(n) && (identContTable[src[end+1]] || src[end+1] == '-'))) {
				end++
			}
			w := src[start:end]
			selectorPunct := start > 0 && (src[start-1] == '.' || src[start-1] == ':' ||
				src[start-1] == '#' || src[start-1] == '[')
			if uint(end) < uint(n) && src[end] == '(' && !selectorPunct {
				if w == "url" {
					dst = emitCold(dst, start, end, Function, maxEmit)
					j := end + 1
					for uint(j) < uint(n) && isSpaceByte(src[j]) {
						j++
					}
					bodyStart := j
					for uint(j) < uint(n) && src[j] != ')' {
						j++
					}
					bodyEnd := j
					for bodyEnd > bodyStart && isSpaceByte(src[bodyEnd-1]) {
						bodyEnd--
					}
					if bodyStart < bodyEnd {
						dst = emitCold(dst, bodyStart, bodyEnd, String, maxEmit)
					}
					i = j
					continue
				}
				dst = emitCold(dst, start, end, Function, maxEmit)
				i = end
				continue
			}
			switch w {
			case "from", "through", "in", "and", "or", "not":
				dst = emitCold(dst, start, end, Keyword, maxEmit)
			default:
				if len(w) > 2 && w[0] == '-' && w[1] == '-' {
					dst = emitCold(dst, start, end, String, maxEmit)
				}
			}
			i = end
			continue
		}
		if c == '[' || c == ']' {
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			i++
			continue
		}
		if (c == '>' || c == '<') && i+1 < n && src[i+1] == '=' {
			dst = emitCold(dst, i, i+2, Operator, maxEmit)
			i += 2
			continue
		}
		i++
	}
	return dst, 0
}

// inParenScope reports whether the nearest unmatched '(' or '{' before i on
// the current line is '('. Used to distinguish TS parameter annotations
// `fn(x: T)` and Rust fn params `fn f(x: T)` from object/struct keys `{ x: T }`.
//
//go:noinline
func inParenScope(src string, i int) bool {
	pDepth, bDepth := 0, 0
	for k := i - 1; k >= 0; k-- {
		switch src[k] {
		case ')':
			pDepth++
		case '(':
			if pDepth > 0 {
				pDepth--
			} else if bDepth == 0 {
				return true
			}
		case '}':
			bDepth++
		case '{':
			if bDepth > 0 {
				bDepth--
			} else if pDepth == 0 {
				return false
			}
		}
	}
	return false
}

// isDotPropLang reports whether an identifier immediately after '.' (not a call
// and not a type) represents a member property in l.
func isDotPropLang(l *Language) bool {
	return l.literals&litJS != 0 || l == rustLang || l == luaLang || l == luauLang ||
		l == swiftLang || l == juliaLang || l == ocamlLang || l == mojoLang ||
		l == scalaLang || l == solidityLang || l == hclLang || l == powershellLang ||
		l == nushellLang || l == zigLang || l == cLang || l == cppLang || l == objcLang ||
		l == cudaLang || l == glslLang || l == hlslLang || l == javaLang ||
		l == jinjaExprLang || l == liquidExprLang || l == handlebarsExprLang
}

// haskellFuncHead reports whether src[start:end] is a line-leading Haskell
// function name in a type signature (`foo ::`) or an equation with arguments
// (`foo x =`).
func haskellFuncHead(src string, start, end, first int) bool {
	if start != first || start >= end {
		return false
	}
	if src[start] < 'a' || src[start] > 'z' {
		return false
	}
	j := end
	for j < len(src) && isSpaceByte(src[j]) {
		j++
	}
	if j >= len(src) {
		return false
	}
	if j+1 < len(src) && src[j] == ':' && src[j+1] == ':' {
		return true
	}
	switch src[j] {
	case '=', '|', '.', ':':
		return false
	}
	c := src[j]
	return isIdentStart(c) || c == '(' || c == '['
}

// cppSingleTypePosition reports whether a single-letter C++ or CUDA template
// identifier sits in a type position (typename T, const T&, optional<T>,
// T value) rather than an expression like "% N]".
func cppSingleTypePosition(src string, start, end int) bool {
	if prevWordIs(src, start, "typename") || prevWordIs(src, start, "class") ||
		prevWordIs(src, start, "const") {
		return true
	}
	j := end
	for j < len(src) && (src[j] == ' ' || src[j] == '\t') {
		j++
	}
	if j < len(src) && (isIdentStart(src[j]) || src[j] == '{') {
		return true
	}
	k := start
	for k > 0 && isSpaceByte(src[k-1]) {
		k--
	}
	if k == 0 {
		return true
	}
	switch src[k-1] {
	case '<', ',', '(', '&', '*':
		return true
	}
	return false
}

// objcPropertyDeclName reports whether src[start:end] is the property name in
// an Objective-C @property declaration on the current line.
func objcPropertyDeclName(src string, start, end int) bool {
	j := end
	for j < len(src) && (src[j] == ' ' || src[j] == '\t') {
		j++
	}
	if j >= len(src) || src[j] != ';' {
		return false
	}
	prefix := src[:start]
	idx := strIndex(prefix, "@property")
	for idx >= 0 {
		after := idx + len("@property")
		if after <= len(prefix) && (after == len(prefix) || !identContTable[prefix[after]]) {
			return strIndexByte(prefix[idx:], ';') < 0
		}
		next := strIndex(prefix[after:], "@property")
		if next < 0 {
			return false
		}
		idx = after + next
	}
	return false
}

// isObjCMemoryAttr reports whether w is an Objective-C property memory or
// ownership attribute inside @property(...).
func isObjCMemoryAttr(w string) bool {
	switch w {
	case "copy", "assign", "retain", "strong", "weak", "unsafe_unretained",
		"nonatomic", "atomic", "readonly", "readwrite", "getter", "setter",
		"class", "nullable", "nonnull", "null_resettable", "null_unspecified":
		return true
	}
	return false
}

// isCSSAtRule reports whether w names a CSS/Less at-rule that stays a Keyword
// rather than a Less @variable.
func isCSSAtRule(w string) bool {
	switch w {
	case "charset", "import", "namespace", "media", "supports", "document",
		"page", "font-face", "keyframes", "viewport", "counter-style",
		"font-feature-values", "swash", "ornaments", "annotation", "stylistic",
		"styleset", "character-variant", "property", "layer", "container",
		"scope", "starting-style", "view-transition":
		return true
	}
	return false
}

// classifyPostDot classifies an identifier that follows '.' (or '->' in C/C++)
// when normal keyword/type/call rules left it Plain.
//
//go:noinline
func classifyPostDot(p *prepared, l *Language, src string, start, end int) Class {
	if start >= 2 && src[start-1] == '>' && src[start-2] == '-' {
		switch l {
		case cLang, cppLang, objcLang, cudaLang, phpLang:
			return Property
		}
		return Plain
	}
	if start > 0 && src[start-1] == '.' && (start < 2 || (src[start-2] != '.' && src[start-2] != '?')) {
		if l == javaLang {
			if hasWordBefore(src[:start], "import") || hasWordBefore(src[:start], "package") {
				return Plain
			}
			switch src[start:end] {
			case "var", "record", "sealed", "permits", "yield":
				return Plain
			}
			return Property
		}
		if l == rubyLang {
			if src[start] >= 'a' && src[start] <= 'z' && (end >= len(src) || src[end] != '=') {
				return Function
			}
			return Plain
		}
		if l == scalaLang && (hasWordBefore(src[:start], "package") || hasWordBefore(src[:start], "import")) {
			return Plain
		}
		if l == ocamlLang {
			// Module.func (capitalized qualifier) vs record.field (lowercase qualifier).
			k := start - 1
			for k > 0 && identContTable[src[k-1]] {
				k--
			}
			if k < start-1 && src[k] >= 'A' && src[k] <= 'Z' {
				return Function
			}
			return Property
		}
		if p.has(pfDotProp) {
			return Property
		}
	}
	return Plain
}

// graphqlBareLineIdent reports whether src[start:end] is a lone identifier
// occupying the first non-blank position of a GraphQL line (ignoring trailing
// whitespace, a comment, or a directive such as @deprecated).
func graphqlBareLineIdent(src string, start, end, first int) bool {
	if start != first {
		return false
	}
	n := len(src)
	j := end
	for j < n && isSpaceByte(src[j]) {
		j++
	}
	if j >= n || src[j] == '\r' || src[j] == '#' || src[j] == '@' {
		return true
	}
	return false
}

// graphqlFieldDefWithArgs reports whether the GraphQL identifier ending at end
// is a field definition with arguments followed by a return type colon.
func graphqlFieldDefWithArgs(src string, end int) bool {
	n := len(src)
	j := end
	if j >= n || src[j] != '(' {
		return false
	}
	depth := 0
	for ; j < n; j++ {
		switch src[j] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				j++
				for j < n && isSpaceByte(src[j]) {
					j++
				}
				return j < n && src[j] == ':'
			}
		}
	}
	return false
}

// graphqlDirectiveLocation reports whether the GraphQL identifier starts a
// directive location list (after "on" or "|" in a directive definition).
func graphqlDirectiveLocation(src string, start int) bool {
	if prevWordIs(src, start, "on") {
		return true
	}
	k := start
	for k > 0 && isSpaceByte(src[k-1]) {
		k--
	}
	if k > 0 && src[k-1] == '|' {
		return hasWordBefore(src[:k], "directive")
	}
	return false
}

// graphqlEnumValue reports whether src[start:end] is an enum value in an
// enum body opened on the same line.
func graphqlEnumValue(src string, start int) bool {
	depth := 0
	for k := start; k > 0; k-- {
		switch src[k-1] {
		case '}':
			depth++
		case '{':
			if depth > 0 {
				depth--
				continue
			}
			j := k - 1 // index of '{'
			for j > 0 && isSpaceByte(src[j-1]) {
				j--
			}
			for j > 0 && identContTable[src[j-1]] {
				j--
			}
			for j > 0 && isSpaceByte(src[j-1]) {
				j--
			}
			e := j
			for j > 0 && identContTable[src[j-1]] {
				j--
			}
			return j < e && src[j:e] == "enum"
		}
	}
	return false
}

// classifyGraphQLPre applies GraphQL's positional schema rules before generic
// call and capitalization heuristics.
func classifyGraphQLPre(src string, start, end, first int) Class {
	if prevWordIs(src, start, "fragment") || prevSigIs(src, start, "...") {
		return Function
	}
	if graphqlDirectiveLocation(src, start) {
		return Type
	}
	if graphqlFieldDefWithArgs(src, end) {
		return Property
	}
	if keyFollows(src, end, ':') {
		return Property
	}
	if graphqlEnumValue(src, start) {
		return Constant
	}
	if graphqlBareLineIdent(src, start, end, first) {
		if src[start] >= 'A' && src[start] <= 'Z' {
			return Constant
		}
		return Property
	}
	return Plain
}

// psBracketStartsType reports whether the '[' at k opens a PowerShell type
// literal rather than an index expression.
func psBracketStartsType(src string, k int) bool {
	j := k
	spaced := false
	for j > 0 && isSpaceByte(src[j-1]) {
		j--
		spaced = true
	}
	if j == 0 {
		return true
	}
	c := src[j-1]
	if !identContTable[c] {
		if c == ')' {
			return false
		}
		if c == ']' {
			return spaced
		}
		return true
	}
	e := j
	for j > 0 && identContTable[src[j-1]] {
		j--
	}
	switch src[j:e] {
	case "return", "throw", "in", "param", "if", "elseif", "else", "while", "for",
		"foreach", "do", "switch", "case":
		return true
	}
	return false
}

// inPowerShellTypeLiteral reports whether src[start:] is inside an unmatched
// '[' that opens a PowerShell type literal (including nested generic brackets
// such as [System.Collections.Generic.List[string]]).
func inPowerShellTypeLiteral(src string, start int) bool {
	depth := 0
	for k := start - 1; k >= 0; k-- {
		switch src[k] {
		case ']':
			depth++
		case '[':
			if depth > 0 {
				depth--
				continue
			}
			if psBracketStartsType(src, k) {
				return true
			}
		}
	}
	return false
}

// classifyPowerShellPre handles PowerShell cmdlets, parameters, and bracketed
// type literals before generic reserved-word lookup can misclassify names like
// -Filter as keywords or [CmdletBinding] as a function call.
func classifyPowerShellPre(src string, start, end int) Class {
	word := src[start:end]
	if word == "" {
		return Plain
	}
	if word[0] < 128 && isASCIILetter(word[0]) && hasHyphenByte(word) {
		return Function
	}
	if start > 0 && src[start-1] == '-' {
		if isPSOperator(word) {
			return Operator
		}
		if start == 1 || isSpaceByte(src[start-2]) || src[start-2] == '(' ||
			src[start-2] == '|' || src[start-2] == '{' || src[start-2] == ';' || src[start-2] == ',' {
			return Property
		}
	}
	if inPowerShellTypeLiteral(src, start) {
		return Type
	}
	return Plain
}

// phpPropertyDecl reports whether the PHP variable at dollarStart is declared
// as a class property (public/private/protected/var/readonly), including
// constructor property promotion.
func phpPropertyDecl(src string, dollarStart int) bool {
	k := dollarStart
	for k > 0 {
		c := src[k-1]
		if c == ';' || c == '{' || c == '}' || c == '(' {
			break
		}
		k--
	}
	for k < dollarStart {
		if !identContTable[src[k]] {
			k++
			continue
		}
		start := k
		for k < dollarStart && identContTable[src[k]] {
			k++
		}
		switch src[start:k] {
		case "public", "private", "protected", "var", "readonly":
			return true
		case "function", "fn", "new":
			return false
		}
	}
	return false
}

// classifyPHPWord handles case-insensitive PHP keywords and positional rules
// that the plain word table cannot express: relative namespace names, static
// access/return types, function imports, yield from, and language constructs.
func classifyPHPWord(src string, start, end int) (Class, bool) {
	word := src[start:end]
	switch {
	case equalFoldASCIIWord(word, "namespace"):
		if end < len(src) && src[end] == '\\' {
			return Type, true
		}
	case equalFoldASCIIWord(word, "self"), equalFoldASCIIWord(word, "parent"), equalFoldASCIIWord(word, "static"):
		if phpFollowsDoubleColon(src, end) {
			return Builtin, true
		}
		if equalFoldASCIIWord(word, "static") {
			if prevWordIsFold(src, start, "new") || phpReturnTypePosition(src, start) {
				return Type, true
			}
		}
	case word == "from":
		if prevWordIsFold(src, start, "yield") {
			return Keyword, true
		}
	case equalFoldASCIIWord(word, "exit"), equalFoldASCIIWord(word, "die"):
		if phpNextNonSpace(src, end) == '(' {
			return Function, true
		}
		return Keyword, true
	}
	if phpAfterNew(src, start) {
		return Type, true
	}
	if (src[start] >= 'a' && src[start] <= 'z') || src[start] == '_' {
		if phpInFunctionUse(src, start) {
			return Function, true
		}
	}
	return Plain, false
}

// phpNextNonSpace returns the next non-blank byte at or after from, or 0.
func phpNextNonSpace(src string, from int) byte {
	for from < len(src) && (src[from] == ' ' || src[from] == '\t') {
		from++
	}
	if from < len(src) {
		return src[from]
	}
	return 0
}

// phpAfterNew reports whether the identifier path ending at start belongs to a
// class name after "new", including qualified paths (new Foo\Bar, new \Bar,
// new namespace\Bar).
func phpAfterNew(src string, start int) bool {
	k := start
	for {
		for k > 0 && (src[k-1] == ' ' || src[k-1] == '\t') {
			k--
		}
		if k > 0 && src[k-1] == '\\' {
			k--
			for k > 0 && identContTable[src[k-1]] {
				k--
			}
			continue
		}
		break
	}
	return prevWordIsFold(src, k, "new")
}

// phpFollowsDoubleColon reports whether only spaces separate end from "::".
func phpFollowsDoubleColon(src string, end int) bool {
	for end < len(src) && (src[end] == ' ' || src[end] == '\t') {
		end++
	}
	return end+1 < len(src) && src[end] == ':' && src[end+1] == ':'
}

// phpReturnTypePosition reports whether start follows a return-type colon
// (not the second colon of "::").
func phpReturnTypePosition(src string, start int) bool {
	k := start
	for k > 0 && (src[k-1] == ' ' || src[k-1] == '\t') {
		k--
	}
	return k > 0 && src[k-1] == ':' && (k < 2 || src[k-2] != ':')
}

// prevWordIsFold is prevWordIs with ASCII case folding (PHP keywords are
// case-insensitive).
func prevWordIsFold(src string, start int, lowerWord string) bool {
	k := start
	for k > 0 && isSpaceByte(src[k-1]) {
		k--
	}
	if k < len(lowerWord) {
		return false
	}
	wordStart := k - len(lowerWord)
	if !equalFoldASCIIWord(src[wordStart:k], lowerWord) {
		return false
	}
	return wordStart == 0 || !identContTable[src[wordStart-1]]
}

// phpInFunctionUse reports whether the lowercase identifier at src[start:end]
// is a function name or alias in a PHP "use function" import, including the
// braced group form "use Foo\{ function foo as fooo }".
func phpInFunctionUse(src string, start int) bool {
	segStart := start
	for segStart > 0 {
		c := src[segStart-1]
		if c == ';' || c == '{' || c == '}' || c == '\n' {
			break
		}
		segStart--
	}
	hasFunc := false
	for k := segStart; k < start; k++ {
		if !identContTable[src[k]] {
			continue
		}
		ws := k
		for k < start && identContTable[src[k]] {
			k++
		}
		if equalFoldASCIIWord(src[ws:k], "function") {
			hasFunc = true
			break
		}
	}
	if !hasFunc {
		return false
	}
	if prevWordIsFold(src, start, "function") || prevWordIsFold(src, start, "as") {
		return true
	}
	return start > 0 && src[start-1] == '\\'
}

// mlFuncDef reports whether the OCaml or PureScript identifier at
// src[start:end] is a function definition name.
func mlFuncDef(l *Language, src string, start, end, first int) bool {
	if l == purescriptLang && start == first {
		// PureScript top-level binding: name args... =
	} else if !prevWordIs(src, start, "let") && !prevWordIs(src, start, "rec") && !prevWordIs(src, start, "and") {
		return false
	}
	n := len(src)
	j := end
	depth := 0
	hasParam := false
	for j < n {
		c := src[j]
		if depth == 0 && c == '=' {
			if j+1 < n && (src[j+1] == '=' || src[j+1] == '>') {
				j++
				continue
			}
			if j > 0 {
				switch src[j-1] {
				case '<', '>', '!', ':', '+', '-', '*', '/', '&', '|', '.':
					j++
					continue
				}
			}
			return hasParam
		}
		switch c {
		case '(', '[', '{':
			depth++
			hasParam = true
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case '"', '\'':
			// Skip quoted parameter defaults when looking for the top-level '='.
			q := c
			j++
			for j < n && src[j] != q {
				if src[j] == '\\' && j+1 < n {
					j++
				}
				j++
			}
			hasParam = true
		default:
			if depth == 0 && !isSpaceByte(c) {
				hasParam = true
			}
		}
		j++
	}
	return false
}

// mlWhitespaceAppHead reports whether the OCaml/PureScript identifier at
// src[start:end] heads a whitespace function application such as `push cache`
// or `fact (n - 1)`, rather than being a plain argument.
func mlWhitespaceAppHead(src string, start, end, first int) bool {
	// The next token must follow whitespace and start an argument expression.
	n := len(src)
	if end >= n || (src[end] != ' ' && src[end] != '\t') {
		return false
	}
	k := end
	for k < n && (src[k] == ' ' || src[k] == '\t') {
		k++
	}
	if k >= n {
		return false
	}
	arg := src[k]
	if !isIdentStart(arg) && !isDigit(arg) && arg != '(' && arg != '[' && arg != '{' &&
		arg != '"' && arg != '\'' && arg != '~' && arg != '?' {
		return false
	}
	// The identifier must be in expression-head position.
	p := start
	for p > 0 && (src[p-1] == ' ' || src[p-1] == '\t') {
		p--
	}
	if p == 0 || p == first {
		return true
	}
	c := src[p-1]
	if identContTable[c] {
		wEnd := p
		for p > 0 && identContTable[src[p-1]] {
			p--
		}
		switch src[p:wEnd] {
		case "then", "else", "in", "do", "begin", "of", "with", "if", "match", "and", "or", "when", "try":
			return true
		default:
			return false
		}
	}
	switch c {
	case ')', ']', '}', '"', '\'', '.', '`':
		return false
	}
	if p >= 2 && src[p-2] == c && !isASCIILetter(c) && !isDigit(c) {
		return false
	}
	return true
}

// protoPackagePath reports whether src[start:] is part of a proto package
// declaration such as `package twig.v1;`.
func protoPackagePath(src string) bool {
	i := 0
	for i < len(src) && isSpaceByte(src[i]) {
		i++
	}
	return hasWordAt(src, i, "package")
}

// cFieldDeclName reports whether src[start:end] is a struct/class/union (or
// HLSL cbuffer) field declaration name on a line that opens that body.
func cFieldDeclName(src string, start, end int) bool {
	if start > 0 {
		if src[start-1] == '.' || (src[start-1] == '>' && start >= 2 && src[start-2] == '-') {
			return false
		}
	}
	n := len(src)
	j := end
	for j < n && isSpaceByte(src[j]) {
		j++
	}
	if j >= n {
		return false
	}
	switch src[j] {
	case ';', '[', '=', ':', ',', '{':
	default:
		return false
	}
	depth := 0
	open := -1
	paren := 0
	for k := start; k > 0; k-- {
		switch src[k-1] {
		case ')':
			paren++
		case '(':
			if paren == 0 {
				return false
			}
			paren--
		case '}':
			depth++
		case '{':
			if depth > 0 {
				depth--
				continue
			}
			open = k - 1
			goto found
		}
		if open >= 0 {
			break
		}
	}
found:
	if open < 0 {
		return false
	}
	seg := open
	for seg > 0 {
		c := src[seg-1]
		if c == '{' || c == '}' || c == ';' {
			break
		}
		seg--
	}
	kind := false
	for k := seg; k < open; {
		if !identContTable[src[k]] {
			k++
			continue
		}
		ws := k
		for k < open && identContTable[src[k]] {
			k++
		}
		switch src[ws:k] {
		case "struct", "class", "union", "cbuffer":
			kind = true
		}
	}
	if !kind {
		return false
	}
	prev := start
	for prev > open && isSpaceByte(src[prev-1]) {
		prev--
	}
	if prev == open {
		return false
	}
	switch src[prev-1] {
	case '{', ';', '}', ':', '=':
		return false
	}
	for _, kw := range []string{"return", "if", "else", "for", "while", "switch", "case", "goto", "new", "delete", "throw", "sizeof", "typedef", "using", "namespace"} {
		if prevWordIs(src, start, kw) {
			return false
		}
	}
	return true
}

// classifyLangPreCall handles positional identifier rules that take precedence
// over generic call detection (such as Erlang -module/-export attributes,
// JS/TS `new Foo()`, and Java constructor declarations).
//
//go:noinline
func classifyLangPreCall(p *prepared, l *Language, src string, start, end, first int) Class {
	word := src[start:end]
	switch p.preHook {
	case preGraphQL:
		if cls := classifyGraphQLPre(src, start, end, first); cls != Plain {
			return cls
		}
	case preHLSLField:
		if len(word) > 3 && word[0] == 'S' && word[1] == 'V' && word[2] == '_' {
			return Builtin
		}
		if cFieldDeclName(src, start, end) {
			return Property
		}
	case preProto:
		if prevWordIs(src, start, "rpc") {
			return Function
		}
	case preNushell:
		if prevWordIs(src, start, "def") || prevWordIs(src, start, "extern") {
			return Function
		}
	case preCField:
		if cFieldDeclName(src, start, end) {
			return Property
		}
	case preOCaml:
		if mlFuncDef(l, src, start, end, first) {
			return Function
		}
		if prevWordIs(src, start, "val") {
			return Function
		}
	case prePureScript:
		if mlFuncDef(l, src, start, end, first) {
			return Function
		}
		if start == first {
			j := end
			for j < len(src) && isSpaceByte(src[j]) {
				j++
			}
			if j+1 < len(src) && src[j] == ':' && src[j+1] == ':' {
				return Function
			}
		}
	case preErlangAttr:
		if start == first+1 && src[first] == '-' && isErlangAttr(word) {
			return Keyword
		}
	case preGN:
		if end < len(src) && src[end] == '(' && gnCallable(word) {
			return Function
		}
	case prePowerShell:
		if isASCIILetter(word[0]) && hasHyphenByte(word) {
			return Function
		}
	case preTcl:
		if prevWordIs(src, start, "proc") {
			return Function
		}
		if (word == "expr" || word == "puts") && tclCommandPosAllowBrace(src, start, first) {
			return Function
		}
	case prePuppet:
		if prevSigIs(src, start, "::") || prevWordIs(src, start, "class") ||
			prevWordIs(src, start, "define") || prevWordIs(src, start, "node") {
			return Type
		}
	}
	if word[0] >= 'A' && word[0] <= 'Z' {
		if prevWordIs(src, start, "new") {
			return Type
		}
		if p.lits&litJava != 0 && end < len(src) && src[end] == '(' &&
			(prevWordIs(src, start, "public") || prevWordIs(src, start, "private") || prevWordIs(src, start, "protected")) {
			return Type
		}
	}
	return Plain
}

func isPSOperator(word string) bool {
	switch word {
	case "eq", "ne", "gt", "ge", "lt", "le", "ieq", "ine", "igt", "ige", "ilt", "ile",
		"ceq", "cne", "cgt", "cge", "clt", "cle", "like", "notlike", "match", "notmatch",
		"contains", "notcontains", "in", "notin", "replace", "split", "join", "and", "or",
		"xor", "not", "band", "bor", "bxor", "bnot", "is", "isnot", "as", "shl", "shr", "f":
		return true
	}
	return false
}

func isErlangAttr(word string) bool {
	switch word {
	case "module", "behaviour", "behavior", "export", "export_type", "import", "define",
		"record", "spec", "type", "opaque", "callback", "include", "include_lib", "compile",
		"vsn", "ifdef", "ifndef", "else", "endif", "undef":
		return true
	}
	return false
}

// classifyLangFallback handles language-specific positional rules for otherwise
// Plain identifiers (Erlang arities/module args, Perl autoquoted hash keys and
// modules, PowerShell operators, Ruby def/:: methods, Lua self, CUE package,
// Rust struct fields, GraphQL fields, and member property access).
//
//go:noinline
func classifyLangFallback(p *prepared, l *Language, src string, start, end, first int) Class {
	word := src[start:end]
	n := len(src)
	switch p.fbHook {
	case fbErlang:
		if end+1 < n && src[end] == '/' && isDigit(src[end+1]) {
			return Function
		}
		if start > 1 && src[start-1] == '(' {
			if prevWordIs(src, start-1, "module") || prevWordIs(src, start-1, "behaviour") ||
				prevWordIs(src, start-1, "behavior") || prevWordIs(src, start-1, "record") {
				return Type
			}
		}
	case fbPerl:
		if prevWordIs(src, start, "use") || prevWordIs(src, start, "require") {
			return Type
		}
		j := end
		for j < n && isSpaceByte(src[j]) {
			j++
		}
		if j+1 < n && src[j] == '=' && src[j+1] == '>' {
			return String
		}
		if j < n && src[j] == '}' && prevSigIs(src, start, "{") {
			return String
		}
	case fbPowerShell:
		if start > 0 && src[start-1] == '-' && isPSOperator(word) {
			return Operator
		}
		if start > 0 && src[start-1] == '[' && end < n && src[end] == ']' && word == "void" {
			return Type
		}
		if isASCIILetter(word[0]) && hasHyphenByte(word) {
			return Function
		}
	case fbCapnp:
		if capnpFieldName(src, end) {
			return Property
		}
	case fbPuppet:
		return classifyPuppet(src, start, end)
	case fbTcl:
		if tclCommandPos(src, start, first) {
			return Function
		}
	case fbRuby:
		if prevWordIs(src, start, "def") {
			return Function
		}
		if prevSigIs(src, start, "::") && word[0] >= 'a' && word[0] <= 'z' {
			return Function
		}
	case fbScala:
		if prevWordIs(src, start, "def") {
			return Function
		}
	case fbLua:
		if word == "self" {
			return Builtin
		}
	case fbCue:
		if prevWordIs(src, start, "package") {
			return Type
		}
	case fbGraphQL:
		if keyFollows(src, end, ':') {
			return Property
		}
	case fbProto:
		if protoPackagePath(src) {
			return Type
		}
	case fbOCaml, fbPureScript:
		if mlWhitespaceAppHead(src, start, end, first) {
			return Function
		}
	case fbTypst:
		if keyFollows(src, end, ':') && inParenScope(src, start) {
			return Property
		}
	case fbRust:
		if keyFollows(src, end, ':') && !inParenScope(src, start) &&
			(start == first || prevSigIs(src, start, "{") || prevSigIs(src, start, ",")) {
			return Property
		}
	case fbNone:
		if start == 0 || (src[start-1] != '.' && (start < 2 || src[start-1] != '>' || src[start-2] != '-')) {
			return Plain
		}
	}
	return classifyPostDot(p, l, src, start, end)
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
		if strIndexByte(src[from:lim], '@') >= 0 {
			return appendDocTags(dst, src, from, to, Doc, tag, maxEmit)
		}
	}
	return pushSpan(dst, from, to, class)
}

// appendDocTags splits src[from:to) into docClass spans and @tag tokens.
func appendDocTags(dst []Span, src string, from, to int, docClass, tagClass Class, maxEmit int) []Span {
	emitFrom := from
	scan := from
	for scan < to {
		rel := strIndexByte(src[scan:to], '@')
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
		dst = emitCold(dst, emitFrom, at, docClass, maxEmit)
		dst = emitCold(dst, at, j, tagClass, maxEmit)
		emitFrom = j
		scan = j
	}
	return emitCold(dst, emitFrom, to, docClass, maxEmit)
}
