package crayon

// Typst markup/code scanner.
//
// Typst lines are normally markup: only #-introduced expressions and the
// braces/parens that continue a code block are code, prose words are not
// keywords, headings are Heading spans, and fenced blocks are raw markup
// (String), never executed as Rust or another embedded language.
//
// Typst state uses the JSX-unused mode fields while typstLang is active:
// stateExpr marks a continuing code expression, stateDepth holds its delimiter
// depth, stateReturn marks an open fenced raw block, and stateRun holds the
// fence backtick count. Block comments use stateBlock/stateCDepth, and strings
// use stateRule/stateTriple.
const typstFenceMaxRun = 15

func typstFenceOpen(st scanState) bool { return st&stateReturn != 0 }

func typstFenceRun(st scanState) int { return st.run() }

func typstFenceState(run int) scanState {
	return stateReturn | scanState(min(max(run, 1), typstFenceMaxRun))<<21
}

func typstCodeDepth(st scanState) int { return st.depth() }

func typstPreserveMask() scanState {
	return stateExpr | stateDepth | stateReturn | stateRun
}

func typstWithCode(base scanState, depth int, active bool) scanState {
	base &^= stateExpr | stateDepth
	if depth > 0 {
		return base | stateExpr | scanState(min(depth, 14))<<11
	}
	if active {
		return base | stateExpr
	}
	return base
}

func typstUnit(unit string) bool {
	switch unit {
	case "pt", "mm", "cm", "in", "em", "ex", "fr", "deg", "rad", "turn":
		return true
	}
	return false
}

func scanTypstNumber(src string, i int) int {
	j := scanNumber(src, i, 0, false)
	n := len(src)
	if j < n {
		if src[j] == '%' {
			return j + 1
		}
		k := j
		for k < n && isASCIILetter(src[k]) {
			k++
		}
		if k > j && typstUnit(src[j:k]) {
			return k
		}
	}
	return j
}

func typstStmtStart(src string, i int) bool {
	if i >= len(src) || !isIdentStart(src[i]) {
		return false
	}
	end := scanIdent(src, i, false, 0)
	switch src[i:end] {
	case "let", "set", "show", "import", "include", "if", "for", "while", "context":
		return true
	}
	return false
}

// typstScanCode scans Typst code from start. It returns the next byte to scan
// as markup when a non-statement expression ends, the updated delimiter depth,
// and an open state with stop=true when a multiline comment/string remains open.
func typstScanCode(l *Language, p *prepared, dst []Span, src string, start, depth int, stmt bool, first int, st scanState, maxEmit int) ([]Span, int, int, scanState, bool) {
	n := len(src)
	i := start
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			if depth == 0 && !stmt {
				k := i
				for k < n && (src[k] == ' ' || src[k] == '\t' || src[k] == '\r') {
					k++
				}
				if k >= n {
					return dst, k, depth, 0, false
				}
				if hasWordAt(src, k, "else") || src[k] == '.' || src[k] == '(' {
					i = k
					continue
				}
				return dst, k, depth, 0, false
			}
			i++
			continue
		}
		if c == '/' && i+1 < n && src[i+1] == '/' {
			dst = emitCold(dst, i, n, Comment, maxEmit)
			return dst, n, depth, 0, false
		}
		if c == '/' && i+1 < n && src[i+1] == '*' {
			end, d := scanBlockNested(src, i+2, "/*", "*/", 1)
			dst = emitCold(dst, i, end, Comment, maxEmit)
			if d != 0 {
				nst := typstWithCode(st&typstPreserveMask(), depth, true)
				nst |= blockState(false, d)
				return dst, n, depth, nst, true
			}
			i = end
			continue
		}
		if c == '"' {
			rules := l.stringRules()
			if len(rules) > 0 {
				rule := &rules[0]
				end, closed, _ := scanString(src, i+1, rule, false, rule.Interp, p.lits, p.has(pfLcSlash), p.has(pfHasCBlock))
				if closed {
					dst = appendString(dst, l, src, i, i+1, end-1, end, rule, rule.Interp, false)
					i = end
					continue
				}
				dst = appendString(dst, l, src, i, i+1, end, end, rule, rule.Interp, false)
				nst := typstWithCode(st&typstPreserveMask(), depth, true)
				nst |= stringState(0, false)
				return dst, n, depth, nst, true
			}
		}
		if isDigit(c) || (c == '.' && i+1 < n && isDigit(src[i+1]) && dotStartsFloat(src, i)) {
			end := scanTypstNumber(src, i)
			dst = emitCold(dst, i, end, Number, maxEmit)
			i = end
			continue
		}
		if c == '#' {
			dst = emitCold(dst, i, i+1, Operator, maxEmit)
			i++
			continue
		}
		if isIdentStart(c) {
			end := scanIdent(src, i, false, 0)
			cls := l.classify(p, src, i, end, first, 0, false)
			if cls != Plain {
				dst = emitCold(dst, i, end, cls, maxEmit)
			}
			i = end
			continue
		}
		if c == '(' || c == '[' || c == '{' {
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			if depth < 14 {
				depth++
			}
			i++
			continue
		}
		if c == ')' || c == ']' || c == '}' {
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			if depth > 0 {
				depth--
			}
			i++
			continue
		}
		if isOp(c) {
			end := i + 1
			for end < n && isOp(src[end]) {
				end++
			}
			dst = emitCold(dst, i, end, Operator, maxEmit)
			i = end
			continue
		}
		if isPunct(c) {
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			i++
			continue
		}
		i++
	}
	return dst, i, depth, 0, false
}

func lineTypstSpecial(l *Language, dst []Span, src string, st scanState, maxEmit int) ([]Span, scanState, bool) {
	p := l.prepared()
	n := len(src)
	if typstFenceOpen(st) {
		if n > 0 {
			dst = emitCold(dst, 0, n, String, maxEmit)
		}
		if fenceCloses(src, '`', typstFenceRun(st)) {
			return dst, 0, true
		}
		return dst, st, true
	}
	i := 0
	first := 0
	for first < n && (src[first] == ' ' || src[first] == '\t') {
		first++
	}
	// Resume an open block comment.
	if st.inBlock() {
		end, d := scanBlockNested(src, 0, "/*", "*/", st.cDepth())
		dst = emitCold(dst, 0, end, Comment, maxEmit)
		if d != 0 {
			nst := st & typstPreserveMask()
			nst |= blockState(false, d)
			return dst, nst, true
		}
		st &^= stateBlock | stateCDepth | stateDoc
		i = end
	}
	// Resume an open string.
	if st.inString() && !st.raw() {
		rules := l.stringRules()
		idx := st.rule() - 1
		if idx >= 0 && idx < len(rules) {
			rule := &rules[idx]
			triple := st.triple()
			start := i
			end, closed, special := scanString(src, start, rule, triple, rule.Interp, p.lits, p.has(pfLcSlash), p.has(pfHasCBlock))
			custom := st & typstPreserveMask()
			openSt := stringState(idx, triple) | custom
			var nextSt scanState
			var done bool
			dst, nextSt, done = l.emitScannedString(dst, src, start, start, end, rule, triple, rule.Interp, false, 0, maxEmit, closed, special, openSt, openSt)
			if done {
				return dst, nextSt, true
			}
			st &^= stateRule | stateTriple | stateDoc | stateInterp | stateInterpBrace | stateInInterp | stateRaw
			i = end
		}
	}
	// Continue an open code block/expression.
	if st&stateExpr != 0 {
		depth := typstCodeDepth(st)
		var stop bool
		var ndepth int
		var nst scanState
		dst, i, ndepth, nst, stop = typstScanCode(l, p, dst, src, i, depth, false, first, st, maxEmit)
		if stop {
			return dst, nst, true
		}
		st = typstWithCode(st&typstPreserveMask(), ndepth, false)
		if ndepth > 0 {
			return dst, st, true
		}
	}
	// Markup: fenced raw block opener, heading, comments, inline raw/emphasis,
	// and embedded #code expressions.
	if i <= first {
		if first < n && src[first] == '`' {
			if ch, run, _, ok := fenceOpen(src, true); ok && ch == '`' {
				if n > 0 {
					dst = emitCold(dst, 0, n, String, maxEmit)
				}
				return dst, typstFenceState(run), true
			}
		}
		if first < n && src[first] == '=' && (first+1 >= n || isSpaceByte(src[first+1])) {
			end := n
			for end > first && (src[end-1] == '\r' || src[end-1] == ' ' || src[end-1] == '\t') {
				end--
			}
			dst = emitCold(dst, first, end, Heading, maxEmit)
			return dst, 0, true
		}
	}
	for i < n {
		c := src[i]
		if c == '/' && i+1 < n && src[i+1] == '/' {
			dst = emitCold(dst, i, n, Comment, maxEmit)
			return dst, 0, true
		}
		if c == '/' && i+1 < n && src[i+1] == '*' {
			end, d := scanBlockNested(src, i+2, "/*", "*/", 1)
			dst = emitCold(dst, i, end, Comment, maxEmit)
			if d != 0 {
				nst := typstPreserveMask() & st
				nst |= blockState(false, d)
				return dst, nst, true
			}
			i = end
			continue
		}
		if c == '`' {
			if end := scanMarkdownCode(src, i); end > 0 {
				dst = emitCold(dst, i, end, String, maxEmit)
				i = end
				continue
			}
			i++
			continue
		}
		if c == '*' || c == '_' {
			if end := scanMarkdownEmph(src, i); end > 0 {
				dst = emitCold(dst, i, end, String, maxEmit)
				i = end
				continue
			}
			i++
			continue
		}
		if c == '#' {
			dst = emitCold(dst, i, i+1, Operator, maxEmit)
			i++
			if i >= n {
				return dst, 0, true
			}
			if src[i] == ' ' || src[i] == '\t' {
				continue
			}
			stmt := typstStmtStart(src, i)
			var ndepth int
			var nst scanState
			var stop bool
			dst, i, ndepth, nst, stop = typstScanCode(l, p, dst, src, i, 0, stmt, first, st, maxEmit)
			if stop {
				return dst, nst, true
			}
			if ndepth > 0 {
				return dst, typstWithCode(st&typstPreserveMask(), ndepth, true), true
			}
			if stmt {
				return dst, 0, true
			}
			continue
		}
		i++
	}
	return dst, typstPreserveMask() & st, true
}

// lineNginx scans one nginx configuration line: directives are keywords,
// block punctuation is Punct, and arguments are numbers, booleans, variables,
// or string/path values instead of being split into operators at every '/'.
func lineNginx(l *Language, dst []Span, src string, maxEmit int) []Span {
	n := len(src)
	i := 0
	for i < n && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	if i >= n || src[i] == '\r' {
		return dst
	}
	if src[i] == '#' {
		return emitCold(dst, i, n, Comment, maxEmit)
	}
	directive := true
	directiveName := ""
	p := l.prepared()
	for i < n {
		for i < n && (src[i] == ' ' || src[i] == '\t') {
			i++
		}
		if i >= n || src[i] == '\r' {
			break
		}
		c := src[i]
		if c == '#' {
			dst = emitCold(dst, i, n, Comment, maxEmit)
			break
		}
		if c == '{' || c == '}' || c == ';' {
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			i++
			directive = true
			directiveName = ""
			continue
		}
		if c == '"' || c == '\'' {
			q := c
			start := i
			i++
			for i < n && src[i] != q {
				if src[i] == '\\' && i+1 < n {
					i++
				}
				i++
			}
			if i < n {
				i++
			}
			dst = emitCold(dst, start, i, String, maxEmit)
			directive = false
			continue
		}
		start := i
		for i < n && !isSpaceByte(src[i]) && src[i] != '\r' && src[i] != ';' && src[i] != '{' && src[i] != '}' {
			i++
		}
		if i == start {
			i++
			continue
		}
		tok := src[start:i]
		if directive {
			directiveName = tok
			if cls, ok := p.lookupWord(tok); ok && (cls == Keyword || cls == Constant) {
				dst = emitCold(dst, start, i, cls, maxEmit)
			}
			directive = false
			continue
		}
		switch {
		case nginxNumber(tok):
			dst = emitCold(dst, start, i, Number, maxEmit)
		case tok[0] == '$':
			dst = emitCold(dst, start, i, Constant, maxEmit)
		case equalFoldASCIIWord(tok, "on") || equalFoldASCIIWord(tok, "off"):
			dst = emitCold(dst, start, i, Boolean, maxEmit)
		case directiveName == "location":
			dst = emitCold(dst, start, i, String, maxEmit)
		}
	}
	return dst
}

func nginxNumber(tok string) bool {
	if tok == "" || !isDigit(tok[0]) {
		return false
	}
	for i := 1; i < len(tok); i++ {
		if !isDigit(tok[i]) {
			return false
		}
	}
	return true
}
