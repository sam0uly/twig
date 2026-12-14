package crayon

import "strings"

// JSX mode machine carried in scanState alongside regular JS/TS scanning.
// A '<' opens a JSX element or fragment when an expression may start at that
// position, the next byte begins a tag name or '/' or '>', and it does not
// open a TypeScript generic type parameter list. Requiring an expression-start
// context rather than a closing '>' on the same line handles multi-line tag
// attribute lists accurately.

// jsxAllowed reports whether src[i] is a "<" that opens a JSX tag.
func jsxAllowed(src string, i int, st scanState) bool {
	if i+1 >= len(src) {
		return false
	}
	if !exprOKAt(src, i, st) {
		return false
	}
	c := src[i+1]
	switch {
	case c == '>', c == '/': // a fragment, or a closing tag
		return true
	case isIdentStart(c):
		return !isGenericOpen(src, i)
	}
	return false
}

var (
	jsxDoubleRule = stringRule{Quote: '"', MultiLine: true}
	jsxSingleRule = stringRule{Quote: '\'', MultiLine: true}
)

// isGenericOpen reports whether "<" opens a TypeScript type parameter list
// rather than a JSX tag: "<T," (trailing comma), "<T extends", "<T = Default>",
// or TS 5.0 "<const T>".
func isGenericOpen(src string, i int) bool {
	j := i + 1
	if j >= len(src) || !isIdentStart(src[j]) {
		return false
	}
	wStart := j
	for j < len(src) && isIdentCont(src[j]) {
		j++
	}
	word := src[wStart:j]
	for j < len(src) && isSpaceByte(src[j]) {
		j++
	}
	if j >= len(src) {
		return false
	}
	if word == "const" && isIdentStart(src[j]) {
		// TS 5.0 const type parameter: <const T>(x: T) => x
		return true
	}
	if src[j] == ',' || src[j] == '=' {
		return true
	}
	if src[j] == '>' {
		// Generic function type / arrow function in TSX:
		// `type Identity = <T>(x: T) => T;` or `const f = <T>(x: T): T => x`,
		// including multiline parameter lists `type F = <T>(\n  x: T) => T`.
		k := j + 1
		for k < len(src) && isSpaceByte(src[k]) {
			k++
		}
		if k < len(src) && src[k] == '(' {
			if closeParen := scanInterpClose(src, k+1, len(src), '(', ')', true, true); closeParen >= 0 {
				after := closeParen + 1
				for after < len(src) && isSpaceByte(src[after]) {
					after++
				}
				if after < len(src) && (src[after] == ':' || (after+1 < len(src) && src[after] == '=' && src[after+1] == '>')) {
					return true
				}
			} else {
				// Multiline parameter list (`<T>(\n  x: T) => T`): distinguish from
				// JSX prose like `<p>(see` by requiring either a TS type/interface
				// declaration on this line or only whitespace/comments after `(`.
				first := 0
				for first < len(src) && isSpaceByte(src[first]) {
					first++
				}
				if lineStartsWithTypeDecl(src, first) {
					return true
				}
				rest := k + 1
				for rest < len(src) && (isSpaceByte(src[rest]) || src[rest] == '\r') {
					rest++
				}
				if rest == len(src) || (rest+1 < len(src) && src[rest] == '/' && (src[rest+1] == '/' || src[rest+1] == '*')) {
					return true
				}
			}
		}
		return false
	}
	const ext = "extends"
	if j+len(ext) <= len(src) && src[j:j+len(ext)] == ext {
		after := j + len(ext)
		return after >= len(src) || !isIdentCont(src[after])
	}
	return false
}

// exprOKAt reports whether an expression may start at i, which is what makes a
// "<" there a tag (or "/" a regex) rather than a binary operator. It reads the
// token before the position, skipping inline /* ... */ comments, and falls back
// to the bit saved at the end of the previous line.
func exprOKAt(src string, i int, st scanState) bool {
	if ok, decided := exprOKScan(src, i-1, true); decided {
		return ok
	}
	return st&stateExpr != 0
}

// exprOKAfter reports whether the next line may start with an expression,
// returning (ok, decided). When decided is false (blank or comment-only line),
// callers preserve the previous line's stateExpr bit.
func exprOKAfter(src string) (ok, decided bool) {
	return exprOKScan(src, len(src)-1, false)
}

// exprOKScan scans backward from pos skipping whitespace and inline /* ... */
// block comments, reporting whether an expression may immediately follow.
// decided is false when only whitespace/comments preceded pos.
func exprOKScan(src string, pos int, allowLT bool) (ok, decided bool) {
	for j := pos; j >= 0; j-- {
		c := src[j]
		if isSpaceByte(c) || c == '\r' {
			continue
		}
		// Skip inline block comments like `return /* note */ <div />`.
		if c == '/' && j > 0 && src[j-1] == '*' {
			if open := strings.LastIndex(src[:j-1], "/*"); open >= 0 {
				j = open
				continue
			}
			return false, true
		}
		if (c == '+' || c == '-') && j > 0 && src[j-1] == c {
			// Postfix ++ / -- (e.g. `a++ / 2 + b / 3`) ends an expression.
			return false, true
		}
		switch c {
		case '=', '(', ',', ':', '?', '&', '|', '!', ';', '{', '}', '[', '+', '-', '*', '%', '>', '~':
			return true, true
		case '<':
			return allowLT, true
		}
		if isIdentCont(c) {
			k := j
			for k > 0 && isIdentCont(src[k-1]) {
				k--
			}
			// A keyword accessed as a property (`router.delete<User>()`,
			// `mod.default<T>()`, `obj.delete / 2`) is an identifier, not an
			// expression-introducing keyword.
			prev := k - 1
			for prev >= 0 && isSpaceByte(src[prev]) {
				prev--
			}
			if prev >= 0 && src[prev] == '.' {
				return false, true
			}
			return isExprKeyword(src[k : j+1]), true
		}
		return false, true
	}
	return false, false
}

// isExprKeyword reports whether word is a keyword that introduces an expression
// (so a following "<" opens JSX and a following "/" opens a regex literal).
func isExprKeyword(word string) bool {
	switch word {
	case "return", "yield", "await", "throw", "case", "default", "else",
		"do", "typeof", "void", "delete", "in", "of", "instanceof", "new":
		return true
	}
	return false
}

// lineJSX scans a line that starts inside a tag or between elements.
func (l *Language) lineJSX(dst []Span, src string, st scanState, dels *[]string, maxEmit int) ([]Span, scanState) {
	switch st.mode() {
	case modeExpr:
		// An expression is JavaScript: hand it to the ordinary scanner, which
		// returns to JSX when the brace that opened it closes.
		return l.lineJS(dst, src, 0, st, dels, nil, 0, maxEmit)
	case modeTag:
		return l.lineTag(dst, src, 0, st, dels, maxEmit)
	default:
		return l.lineChildren(dst, src, 0, st, dels, maxEmit)
	}
}

// lineTag scans the attributes of an open tag from i, and finishes the tag.
func (l *Language) lineTag(dst []Span, src string, i int, st scanState, dels *[]string, maxEmit int) ([]Span, scanState) {
	n := len(src)
	if i == 0 && st.inBlock() {
		class := Comment
		if st.doc() {
			class = Doc
		}
		if k := strings.Index(src, "*/"); k >= 0 {
			end := k + 2
			if 0 <= maxEmit {
				dst = append(dst, Span{0, int32(end), class})
			}
			i = end
			st &^= stateOpenMask
		} else {
			if n > 0 && 0 <= maxEmit {
				dst = append(dst, Span{0, int32(n), class})
			}
			return dst, st
		}
	} else if i == 0 && st.inString() {
		rule := &jsxDoubleRule
		if st.rule() == 2 {
			rule = &jsxSingleRule
		}
		end, closed, _ := scanString(src, 0, rule, false, interpNone, 0, false, false)
		if 0 <= maxEmit {
			bodyEnd := end
			if closed {
				bodyEnd = stringBodyEnd(src, 0, end, rule, false)
			}
			dst = appendString(dst, l, src, 0, 0, bodyEnd, end, rule, interpNone, true, 0)
		}
		if !closed {
			return dst, st
		}
		i = end
		st &^= stateOpenMask
	}
	// Resume multiline TypeScript generic arguments on a JSX component tag
	// (e.g. `<Table<\n  UserRow\n> data={rows} />`), tracked in st.brace() while
	// in modeTag.
	if gDepth := st.brace(); gDepth > 0 {
		closeAt, newDepth := scanJSXGenericCont(src, i, gDepth)
		if closeAt < 0 {
			if i < n && i <= maxEmit {
				dst = appendChildDepth(dst, typescriptLang, src, i, n, 1)
			}
			return dst, st.withBrace(newDepth)
		}
		if closeAt > i && i <= maxEmit {
			dst = appendChildDepth(dst, typescriptLang, src, i, closeAt, 1)
		}
		if closeAt <= maxEmit {
			dst = append(dst, Span{int32(closeAt), int32(closeAt + 1), Operator})
		}
		i = closeAt + 1
		st = st.withBrace(0)
	}
	for i < n {
		c := src[i]
		switch {
		case isSpaceByte(c) || c == '\r':
			i++
		case c == '/' && i+1 < n && src[i+1] == '/':
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(n), Comment})
			}
			return dst, st
		case c == '/' && i+1 < n && src[i+1] == '*':
			class, doc := Comment, false
			if isDocBlock(src[i:], "/*", "*/") {
				class, doc = Doc, true
			}
			if k := strings.Index(src[i+2:], "*/"); k >= 0 {
				end := i + 2 + k + 2
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(end), class})
				}
				i = end
				continue
			}
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(n), class})
			}
			return dst, blockState(doc, 1) | (st & stateJSXMask)
		case c == '>':
			if st.closing() {
				return l.continueAt(dst, src, i+1, popElement(st), dels, maxEmit)
			}
			return l.continueAt(dst, src, i+1, finishTag(st), dels, maxEmit)
		case c == '/' && i+1 < n && src[i+1] == '>':
			return l.continueAt(dst, src, i+2, popElement(st), dels, maxEmit)
		case c == '{':
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(i + 1), Punct})
			}
			next := st.withMode(modeExpr).withBrace(0) | stateReturn
			return l.lineJS(dst, src, i+1, next, dels, nil, 0, maxEmit)
		case c == '"' || c == '\'':
			// Per the JSX spec, backslashes are literal inside JSX attribute
			// string literals (no escape sequences).
			rule := &jsxDoubleRule
			ruleIdx := 0
			if c == '\'' {
				rule = &jsxSingleRule
				ruleIdx = 1
			}
			end, closed, _ := scanString(src, i+1, rule, false, interpNone, 0, false, false)
			if i <= maxEmit {
				bodyEnd := end
				if closed {
					bodyEnd = stringBodyEnd(src, i+1, end, rule, false)
				}
				dst = appendString(dst, l, src, i, i+1, bodyEnd, end, rule, interpNone, true, 0)
			}
			if !closed {
				return dst, stringState(ruleIdx, false) | (st & stateJSXMask)
			}
			i = end
		case c == '=':
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(i + 1), Operator})
			}
			i++
		case isIdentStart(c):
			end := scanIdent(src, i, true, 0)
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(end), Key})
			}
			i = end
		default:
			i++
		}
	}
	return dst, st
}

// continueAt scans the rest of a line from i in whatever mode the state is in.
func (l *Language) continueAt(dst []Span, src string, i int, st scanState, dels *[]string, maxEmit int) ([]Span, scanState) {
	switch st.mode() {
	case modeTag:
		return l.lineTag(dst, src, i, st, dels, maxEmit)
	case modeChildren:
		return l.lineChildren(dst, src, i, st, dels, maxEmit)
	default:
		return l.lineJS(dst, src, i, st, dels, nil, 0, maxEmit)
	}
}

// finishTag applies the ">" of an opening tag and descends into its children.
func finishTag(st scanState) scanState {
	return st.withMode(modeChildren) &^ stateReturn
}

// popElement closes the innermost element, returning to an enclosing JSX
// {expression} when the popped element was opened inside one.
func popElement(st scanState) scanState {
	if st.depth() >= 15 {
		return st
	}
	d := max(st.depth()-1, 0)
	st = st.withDepth(d).withBrace(0) &^ stateReturn
	if topDepth, topBrace, topRet, ok := st.peekJSXFrame(); ok && d == topDepth {
		st = st.popJSXFrame().withMode(modeExpr).withBrace(topBrace)
		if topRet {
			st |= stateReturn
		}
		return st
	}
	if d == 0 {
		return st.withMode(modeJS)
	}
	return st.withMode(modeChildren)
}

// lineChildren scans between elements from i: text, expressions and tags.
func (l *Language) lineChildren(dst []Span, src string, i int, st scanState, dels *[]string, maxEmit int) ([]Span, scanState) {
	n := len(src)
	for i < n {
		switch src[i] {
		case '{':
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(i + 1), Punct})
			}
			next := st.withMode(modeExpr).withBrace(0) &^ stateReturn
			return l.lineJS(dst, src, i+1, next, dels, nil, 0, maxEmit)
		case '<':
			var ok bool
			var next scanState
			dst, i, next, ok = l.openTag(dst, src, i, st, maxEmit)
			if !ok {
				i++
				continue
			}
			st = next
			switch st.mode() {
			case modeTag:
				return l.lineTag(dst, src, i, st, dels, maxEmit)
			case modeChildren:
				continue
			default:
				return l.lineJS(dst, src, i, st, dels, nil, 0, maxEmit)
			}
		case '&':
			if el := htmlEntityLen(src, i, n); el > 0 {
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(i + el), Escape})
				}
				i += el
				continue
			}
			i++
		default:
			i++
		}
	}
	return dst, st
}

// openTag handles a "<": a closing tag, a fragment or a new element. ok is false
// when the "<" is just text or a comparison.
func (l *Language) openTag(dst []Span, src string, i int, st scanState, maxEmit int) ([]Span, int, scanState, bool) {
	n := len(src)
	j := i + 1
	if j >= n {
		return dst, i, st, false
	}
	closing := false
	if src[j] == '/' {
		closing = true
		j++
	}
	if j >= n {
		// "</" ended the line: a closing tag split across a line boundary.
		// There is no name and no ">" to read, so treat the "<" as an
		// operator and let the next line pick the tag up fresh instead of
		// indexing past the end.
		return dst, i, st, false
	}
	if src[j] == '>' { // a fragment, <> or </>
		if closing {
			return dst, j + 1, popElement(st), true
		}
		return dst, j + 1, st.withDepth(st.depth() + 1).withMode(modeChildren), true
	}
	if !isIdentStart(src[j]) {
		return dst, i, st, false
	}
	end := scanIdent(src, j, true, 0)
	// A dotted or namespaced name (<Foo.Bar>, <svg:path>) stays one tag token.
	for end+1 < n && (src[end] == '.' || src[end] == ':') && isIdentStart(src[end+1]) {
		end = scanIdent(src, end+1, true, 0)
	}
	if j <= maxEmit {
		dst = append(dst, Span{int32(j), int32(end), Tag})
	}
	// Handle TypeScript generic arguments on a JSX component: <List<Item> ...>
	// as well as multiline generics <Table<\n  UserRow\n> data={rows} />.
	gDepth := 0
	if !closing && end < n && src[end] == '<' {
		if gt := matchJSXGeneric(src, end); gt > 0 {
			if end <= maxEmit {
				dst = append(dst, Span{int32(end), int32(end + 1), Operator})
				dst = appendChildDepth(dst, typescriptLang, src, end+1, gt, 1)
				dst = append(dst, Span{int32(gt), int32(gt + 1), Operator})
			}
			end = gt + 1
		} else if closeAt, openDepth := scanJSXGenericCont(src, end+1, 1); closeAt < 0 && openDepth > 0 {
			if end <= maxEmit {
				dst = append(dst, Span{int32(end), int32(end + 1), Operator})
				if end+1 < n {
					dst = appendChildDepth(dst, typescriptLang, src, end+1, n, 1)
				}
			}
			end = n
			gDepth = openDepth
		}
	}
	next := st
	if closing {
		next |= stateReturn
	} else {
		next = next.withDepth(st.depth()+1) &^ stateReturn
	}
	return dst, end, next.withMode(modeTag).withBrace(gDepth), true
}

// scanJSXGenericCont tracks balanced '<'/'>' angle-bracket depth across lines
// of a multiline TSX JSX generic argument list. Returns (closeAt, 0) when the
// generic closes on src, or (-1, newDepth) when it remains open at EOL.
func scanJSXGenericCont(src string, from, depth int) (int, int) {
	n := len(src)
	if depth >= 15 {
		return -1, 15
	}
	for k := from; k < n; k++ {
		switch src[k] {
		case '"', '\'', '`':
			if end := findQuoteClose(src, k+1, n, src[k], '\\'); end >= 0 {
				k = end
			}
		case '/':
			if k+1 < n && src[k+1] == '/' {
				return -1, depth
			}
			if k+1 < n && src[k+1] == '*' {
				if end := strings.Index(src[k+2:], "*/"); end >= 0 {
					k = k + 2 + end + 1
					continue
				}
				return -1, depth
			}
		case '<':
			if depth+1 >= 15 {
				return -1, 15
			}
			depth++
		case '>':
			if k > from && src[k-1] == '=' {
				continue // arrow function type "() => void"
			}
			depth--
			if depth == 0 {
				return k, 0
			}
		}
	}
	return -1, depth
}

// matchJSXGeneric finds the closing ">" of a single-line generic type argument
// list starting at "<" right after a JSX component tag name, or -1 if it does
// not balance before a statement boundary.
func matchJSXGeneric(src string, open int) int {
	depth := 0
	for k := open; k < len(src); k++ {
		switch src[k] {
		case '"', '\'', '`':
			if end := findQuoteClose(src, k+1, len(src), src[k], '\\'); end >= 0 {
				k = end
			}
		case '<':
			depth++
		case '>':
			if k > open && src[k-1] == '=' {
				continue // arrow function type "() => void"
			}
			depth--
			if depth == 0 {
				after := k + 1
				if after == len(src) || isSpaceByte(src[after]) || src[after] == '>' || src[after] == '/' {
					return k
				}
				return -1
			}
		case ';', '\n', '\r':
			return -1
		}
	}
	return -1
}
