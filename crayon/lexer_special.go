package crayon

//go:noinline
func (l *Language) emitScannedString(
	dst []Span, src string, tokStart, bodyStart, end int, rule *stringRule,
	triple bool, ik interpKind, noEsc bool, depth, maxEmit int,
	closed, special bool, openState, unclosedState scanState,
) ([]Span, scanState, bool) {
	allowOpen := !closed && ik != interpNone && (rule.MultiLine || triple || rule.Repeat || rule.Escape == 0)
	var openInterp bool
	var openDepth int
	if tokStart <= maxEmit {
		if !special && closed {
			if end > tokStart {
				dst = pushSpan(dst, tokStart, end, String)
			}
		} else {
			bodyEnd := end
			if closed {
				bodyEnd = stringBodyEnd(src, bodyStart, end, rule, triple)
			}
			dst, openInterp, openDepth = appendStringState(dst, l, src, tokStart, bodyStart, bodyEnd, end, rule, ik, noEsc, 1, depth, allowOpen)
		}
	} else if allowOpen {
		prev := len(dst)
		dst, openInterp, openDepth = appendStringState(dst, l, src, tokStart, bodyStart, end, end, rule, ik, noEsc, 1, depth, true)
		dst = dst[:prev]
	}
	if openInterp {
		return dst, openState.withInterpBrace(openDepth), true
	}
	if !closed {
		return dst, unclosedState, true
	}
	return dst, 0, false
}

//go:noinline
func (l *Language) scanAndEmitString(
	dst []Span, p *prepared, src string, tokStart, bodyStart int, rule *stringRule,
	triple bool, ik interpKind, noEsc bool, depth, maxEmit int,
	openState, unclosedState scanState,
) ([]Span, int, scanState, bool) {
	end, closed, special := scanString(src, bodyStart, rule, triple, ik, p.lits, p.has(pfLcSlash), p.has(pfHasCBlock))
	var nextSt scanState
	var done bool
	dst, nextSt, done = l.emitScannedString(dst, src, tokStart, bodyStart, end, rule, triple, ik, noEsc, depth, maxEmit, closed, special, openState, unclosedState)
	return dst, end, nextSt, done
}

//go:noinline
func (l *Language) emitRawInterp(
	dst []Span, src string, tokStart, bodyStart, end int,
	kind rawKind, count, bc, depth, maxEmit int,
	closed bool, openState scanState,
) ([]Span, scanState, bool) {
	var openInterp bool
	var openDepth int
	if tokStart <= maxEmit {
		bodyEnd := end
		if closed {
			bodyEnd = rawBodyEnd(end, kind, count)
		}
		dst, openInterp, openDepth = appendStringState(dst, l, src, tokStart, bodyStart, bodyEnd, end, &emptyStringRule, interpBrace, true, bc, depth, !closed)
	} else if !closed {
		prev := len(dst)
		dst, openInterp, openDepth = appendStringState(dst, l, src, tokStart, bodyStart, end, end, &emptyStringRule, interpBrace, true, bc, depth, true)
		dst = dst[:prev]
	}
	if openInterp {
		return dst, openState.withInterpBrace(openDepth), true
	}
	if !closed {
		return dst, openState, true
	}
	return dst, 0, false
}

//go:noinline
func (l *Language) resumeOpenState(dst []Span, p *prepared, src string, st scanState, dels *[]string, depth, maxEmit int) ([]Span, int, int, scanState, bool) {
	n := len(src)
	i := 0
	first := -1
	lits := p.lits

	// Resume a YAML indented block scalar before anything else.
	if st.inBlockScalar() {
		first = 0
		for first < n && isSpaceByte(src[first]) {
			first++
		}
		if first == n || src[first] == '\r' {
			return dst, 0, first, st, true
		}
		if first >= st.indent() {
			return emitCold(dst, first, n, String, maxEmit), n, first, st, true
		}
		st &^= stateBlockScalar | stateIndent
	}

	// Resume an unclosed multiline string interpolation (${ ... }, #{ ... },
	// { ... }, \( ... )) before resuming the surrounding string literal.
	if st.inString() && st.inInterp() {
		ik, openCh, closeCh, bc := openInterpConfig(st, p.l.stringRules())
		closeAt, closeEnd, newDepth := scanMultilineInterpClose(src, 0, st.interpBrace(), openCh, closeCh, bc, p.has(pfLcSlash), p.has(pfLcHash), p.has(pfHasCBlock), p.has(pfHashSpace))
		if closeAt < 0 {
			if 0 <= maxEmit {
				dst = appendChildDepth(dst, l, src, 0, n, depth+1)
			}
			return dst, n, first, st.withInterpBrace(newDepth), true
		}
		if 0 <= maxEmit {
			if closeAt > 0 {
				exprEnd := closeAt
				if ik == interpBrace {
					exprEnd = splitFormatSpec(src, 0, closeAt, p.has(pfRawPython))
				}
				dst = appendChildDepth(dst, l, src, 0, exprEnd, depth+1)
				if exprEnd < closeAt {
					dst = pushSpan(dst, exprEnd, closeAt, Escape)
				}
			}
			dst = emitCold(dst, closeAt, closeEnd, Punct, maxEmit)
		}
		i = closeEnd
		st &^= stateInInterp | stateInterpBrace
	}

	switch {
	case st.inBlock(), st.inBlockAlt() && p.has(pfHasBlockAlt):
		alt := !st.inBlock()
		class := Comment
		if !alt && st.doc() {
			class = Doc
		}
		if !alt && st.raw() {
			if lits&litAsciiDoc != 0 {
				dst = emitCold(dst, 0, n, Comment, maxEmit)
				f := 0
				for f < n && isSpaceByte(src[f]) {
					f++
				}
				if run := asciidocCommentRun(src, f); run >= 4 && min(run, 15) == st.run() {
					return dst, n, f, 0, true
				}
				return dst, n, f, st, true
			}
			end, closed := scanRaw(src, 0, rawLua, st.run(), "", 0)
			dst = emitCold(dst, 0, end, Comment, maxEmit)
			if !closed {
				return dst, n, first, st, true
			}
			i = end
			st &^= stateOpenMask
		} else if !alt && !p.has(pfHasBlock) {
			dst = emitCold(dst, 0, n, class, maxEmit)
			if (l == rubyLang && startsLineWord(src, "=end")) ||
				(l == perlLang && (startsLineWord(src, "=cut") || startsLineWord(src, "=end"))) {
				return dst, n, first, 0, true
			}
			return dst, n, first, st, true
		} else {
			bp, nest := p.l.blockPair(), p.has(pfNest)
			if alt {
				bp, nest = p.l.blockAltPair(), p.has(pfNestAlt)
			}
			if nest {
				end, d := scanBlockNested(src, 0, bp[0], bp[1], st.cDepth())
				dst = emitCold(dst, 0, end, class, maxEmit)
				if d != 0 {
					var ret scanState
					if alt {
						ret = blockAltState(d) | (st & stateJSXMask)
					} else {
						ret = blockState(st.doc(), d) | (st & (stateJSXMask | stateExpr))
					}
					return dst, n, first, ret, true
				}
				i = end
				st &^= stateOpenMask
			} else if k := strIndex(src, bp[1]); k >= 0 {
				end := k + len(bp[1])
				dst = appendDocLine(dst, src, 0, end, class, p.docTag, maxEmit)
				i = end
				st &^= stateOpenMask
			} else {
				dst = appendDocLine(dst, src, 0, n, class, p.docTag, maxEmit)
				return dst, n, first, st, true
			}
		}
	case st.inString():
		rules := p.l.stringRules()
		var scanRule *stringRule
		var triple, noEsc bool
		ik := interpNone
		fb := st
		if st.raw() {
			kind := rawKind(st.rule())
			switch kind {
			case rawPython:
				qIdx := st.run() & 1
				if qIdx < len(rules) {
					scanRule = &rules[qIdx]
					triple, noEsc = st.run()&2 != 0, true
					if st.isInterp() {
						ik = interpBrace
					}
				}
			case rawNim:
				end, closed, _ := scanString(src, i, &nimRawTriple, true, interpNone, 0, false, false)
				dst = emitCold(dst, i, end, String, maxEmit)
				if !closed {
					return dst, end, first, st, true
				}
				i = end
			case rawShellAnsiC:
				scanRule = &shellAnsiCRule
			default:
				bc := 1
				if kind == rawCSharpRaw && st.isInterp() {
					bc = st.interpDollars()
				}
				interpBraces := 0
				if (kind == rawCSharpVerbatim || kind == rawCSharpRaw) && st.isInterp() {
					interpBraces = bc
				}
				end, closed := scanRaw(src, i, kind, st.run(), resDelim(dels, st.delim()), interpBraces)
				if interpBraces > 0 {
					var nextSt scanState
					var done bool
					dst, nextSt, done = l.emitRawInterp(dst, src, i, i, end, kind, st.run(), bc, depth, maxEmit, closed, st)
					if done {
						return dst, end, first, nextSt, true
					}
				} else {
					dst = emitCold(dst, i, end, String, maxEmit)
					if !closed {
						return dst, end, first, st, true
					}
				}
				i = end
			}
		} else if idx := st.rule() - 1; idx >= 0 && idx < len(rules) {
			rule := &rules[idx]
			ik = rule.Interp
			if st.isInterp() {
				ik = interpBrace
			}
			triple = st.triple()
			noEsc = triple && lits&litRawTriple != 0
			scanRule = rule
			if noEsc {
				scanRule = &stringRule{Quote: rule.Quote, MultiLine: true, Repeat: true, Interp: rule.Interp}
			}
			if !rule.MultiLine && !triple && !rule.Pair && !stringContinues(src, rule.Escape) {
				fb = st & stateJSXMask
			}
		}
		if scanRule != nil {
			if st.doc() {
				end, closed, _ := scanString(src, i, scanRule, triple, ik, lits, p.has(pfLcSlash), p.has(pfHasCBlock))
				if i <= maxEmit && end > i {
					dst = pushSpan(dst, i, end, Doc)
				}
				if !closed {
					return dst, end, first, st, true
				}
				i = end
			} else {
				var end int
				var nextSt scanState
				var done bool
				dst, end, nextSt, done = l.scanAndEmitString(dst, p, src, i, i, scanRule, triple, ik, noEsc, depth, maxEmit, st, fb)
				if done {
					return dst, end, first, nextSt, true
				}
				i = end
			}
		}
		st &^= stateOpenMask
	default:
		first = 0
		for first < n && isSpaceByte(src[first]) {
			first++
		}
		i = first
	}
	return dst, i, first, st, false
}

//go:noinline
func (l *Language) scanAtPrefix(p *prepared, dst []Span, src string, i int, st scanState, depth, maxEmit int) ([]Span, int, scanState, bool, bool) {
	n := len(src)
	switch p.atPrefix {
	case atObjC:
		if i+1 < n && src[i+1] == '"' {
			if r := p.quoteRule('"'); r != 0 {
				rule := &p.l.stringRules()[r-1]
				fb := st & stateJSXMask
				if rule.MultiLine || stringContinues(src, rule.Escape) {
					fb = stringState(int(r)-1, false)
				}
				dst, end, nextSt, done := l.scanAndEmitString(dst, p, src, i, i+2, rule, false, interpNone, false, depth, maxEmit, fb, fb)
				if done {
					return dst, i, nextSt, true, true
				}
				return dst, end, 0, true, false
			}
		}
		if i+1 < n && isIdentStart(src[i+1]) {
			end := scanIdent(src, i+1, false, 0)
			if i <= maxEmit {
				class := Keyword
				if c2, ok := p.lookupWord(src[i+1 : end]); ok {
					class = c2
				}
				dst = pushSpan(dst, i, end, class)
			}
			return dst, end, 0, true, false
		}
	case atDecorator:
		start := i
		if start+1 < n && src[start+1] == '@' {
			start++
		}
		if i == 0 || (!isIdentCont(src[i-1]) && src[i-1] != ')' && src[i-1] != ']' && src[i-1] != '@') {
			idStart := start + 1
			if l == llvmLang && idStart < n && src[idStart] == '.' {
				idStart++
			}
			if idStart < n && isIdentStart(src[idStart]) {
				end := scanIdent(src, idStart, false, 0)
				for end+1 < n && src[end] == '.' && (isIdentStart(src[end+1]) || (l == llvmLang && isDigit(src[end+1]))) {
					end = scanIdent(src, end+1, false, 0)
				}
				cls := Attribute
				if l == lessLang && isCSSAtRule(src[idStart:end]) {
					cls = Keyword
				}
				return emitCold(dst, i, end, cls, maxEmit), end, 0, true, false
			}
			if l == odinLang && start == i && i+1 < n && src[i+1] == '(' {
				return emitCold(dst, i, i+1, Attribute, maxEmit), i + 1, 0, true, false
			}
		}
	}
	return dst, i, 0, false, false
}

//go:noinline
func (l *Language) scanRawLit(p *prepared, dst []Span, src string, i int, c byte, st scanState, dels *[]string, depth, maxEmit int) ([]Span, int, scanState, bool, bool) {
	n := len(src)
	lits := p.lits
	rules := p.l.stringRules()
	var sBody int
	var sRule *stringRule
	var sTriple, sNoEsc bool
	sIK := interpNone
	var sOpen, sUnclosed scanState

	// Rust byte and C-string literals (b"...", c"...", b'x') keep escapes.
	if lits&litRust != 0 && (c == 'b' || c == 'c') && i+1 < n {
		if src[i+1] == '"' && len(rules) > 0 {
			sBody, sRule = i+2, &rules[0]
			sOpen = stringState(0, false) | (st & stateJSXMask)
			sUnclosed = sOpen
			goto emitStr
		}
		if c == 'b' && src[i+1] == '\'' {
			if end := scanChar(src, i+1); end > 0 {
				return emitCold(dst, i, end, String, maxEmit), end, 0, true, false
			}
		}
	}
	// C / C++ / CUDA wide and UTF non-raw string & character literals.
	if p.has(pfCWideStr) && (c == 'L' || c == 'u' || c == 'U') && (i == 0 || !isIdentCont(src[i-1])) {
		qPos := i + 1
		if c == 'u' && qPos < n && src[qPos] == '8' {
			qPos++
		}
		if qPos < n && (src[qPos] == '"' || src[qPos] == '\'') {
			if r := p.quoteRule(src[qPos]); r != 0 {
				sBody, sRule = qPos+1, &rules[r-1]
				sOpen = st & stateJSXMask
				if sRule.MultiLine || stringContinues(src, sRule.Escape) {
					sOpen = stringState(int(r)-1, false)
				}
				sUnclosed = sOpen
				goto emitStr
			}
		}
	}
	// Python prefix strings: r"...", f"...", b"...", u"...", rf"...", rb"...".
	if p.has(pfRawPython) {
		if qIdx, body, triple, isRaw, isF, ok := pythonStrOpen(src, i); ok && qIdx < len(rules) {
			sBody, sRule, sTriple, sNoEsc = body, &rules[qIdx], triple, isRaw
			if isF {
				sIK = interpBrace
			}
			sOpen = stringState(qIdx, triple)
			if isRaw {
				flags := qIdx
				if triple {
					flags |= 2
				}
				sOpen = rawStringState(rawPython, flags, 0)
			}
			if isF {
				sOpen |= stateInterp
			}
			sOpen |= st & stateJSXMask
			sUnclosed = st & stateJSXMask
			if triple || sRule.MultiLine || (!isRaw && stringContinues(src, sRule.Escape)) {
				sUnclosed = sOpen
			}
			goto emitStr
		}
	}
	// C# interpolated strings ($"...", $@"...", $"""...""").
	if p.has(pfInterp) && (c == '$' || c == '@') {
		if body, verbatim, rawQuotes, dollars, ok := interpOpen(src, i); ok {
			if rawQuotes >= 3 || verbatim {
				kind := rawCSharpVerbatim
				if rawQuotes >= 3 {
					kind = rawCSharpRaw
				}
				end, closed := scanRaw(src, body, kind, rawQuotes, "", dollars)
				next := rawStringState(kind, rawQuotes, 0) | stateInterp | (st & stateJSXMask)
				if kind == rawCSharpRaw {
					next = next.withInterpDollars(dollars)
				}
				var done bool
				dst, next, done = l.emitRawInterp(dst, src, i, body, end, kind, rawQuotes, dollars, depth, maxEmit, closed, next)
				if done {
					return dst, i, next, true, true
				}
				return dst, end, 0, true, false
			}
			if r := p.quoteRule('"'); r != 0 {
				sBody, sRule, sIK = body, &rules[r-1], interpBrace
				sOpen = stringState(int(r)-1, false) | stateInterp | (st & stateJSXMask)
				sUnclosed = st & stateJSXMask
				if sRule.MultiLine || stringContinues(src, sRule.Escape) {
					sUnclosed = sOpen
				}
				goto emitStr
			}
		}
	}
	if kind, count, body, delim, ok := rawOpen(src, i, c, p.rawMask); ok {
		if kind == rawNim {
			rule := &nimRawRule
			if count == 3 {
				rule = &nimRawTriple
			}
			end, closed, _ := scanString(src, body, rule, count == 3, interpNone, 0, false, false)
			dst = emitCold(dst, i, end, String, maxEmit)
			if !closed && count == 3 {
				return dst, i, rawStringState(rawNim, 3, 0) | (st & stateJSXMask), true, true
			}
			return dst, end, 0, true, false
		}
		end, closed := scanRaw(src, body, kind, count, delim, 0)
		dst = emitCold(dst, i, end, String, maxEmit)
		if !closed {
			di := 0
			if (kind == rawCpp || kind == rawSQLDollar) && delim != "" {
				di = addDelim(dels, delim)
			}
			return dst, i, rawStringState(kind, count, di) | (st & stateJSXMask), true, true
		}
		return dst, end, 0, true, false
	}
	return dst, i, 0, false, false

emitStr:
	dst, end, nextSt, done := l.scanAndEmitString(dst, p, src, i, sBody, sRule, sTriple, sIK, sNoEsc, depth, maxEmit, sOpen, sUnclosed)
	if done {
		return dst, i, nextSt, true, true
	}
	return dst, end, 0, true, false
}

//go:noinline
func (l *Language) scanLitCheck(dst []Span, src string, i int, c byte, first int, lits literalFlags, maxEmit int) ([]Span, int, bool) {
	n := len(src)
	end, cls := 0, Plain
	idStart, idHyphen := -1, false
	switch c {
	case '\'':
		if lits&litChar != 0 {
			if i == 0 || !isIdentCont(src[i-1]) {
				if end = scanChar(src, i); end > 0 {
					cls = String
					break
				}
			}
			if lits&litRust != 0 {
				idStart, cls = i+1, Label
			}
		} else if lits&litSized != 0 {
			if end = scanSized(src, i); end > 0 {
				cls = Number
			}
		}
	case '#':
		if lits&litRust != 0 {
			bang := 0
			if i+2 < n && src[i+1] == '!' && src[i+2] == '[' {
				bang = 1
			} else if i+1 >= n || src[i+1] != '[' {
				break
			}
			brack := i + 1 + bang
			if i <= maxEmit {
				dst = pushSpan(dst, i, brack, Attribute)
				dst = pushSpan(dst, brack, brack+1, Punct)
			}
			j := brack + 1
			for j < n && isSpaceByte(src[j]) {
				j++
			}
			if j < n && isIdentStart(src[j]) {
				attrEnd := scanRustAttrPath(src, j)
				return emitCold(dst, j, attrEnd, Attribute, maxEmit), attrEnd, true
			}
			return dst, brack + 1, true
		} else if lits&litJS != 0 && i+1 < n && isIdentStart(src[i+1]) {
			end, cls = scanIdent(src, i+1, false, 0), Constant
			if (end < n && src[end] == '(') ||
				(end+2 < n && src[end] == '?' && src[end+1] == '.' && src[end+2] == '(') {
				cls = Function
			}
		} else if lits&litCSS != 0 {
			if end = scanHexColor(src, i); end > 0 {
				dst = emitCold(dst, i, i+1, Punct, maxEmit)
				dst = emitCold(dst, i+1, end, String, maxEmit)
				return dst, end, true
			}
			e := i + 1
			for e < n && (identContTable[src[e]] || src[e] == '-') {
				e++
			}
			if e > i+1 {
				dst = emitCold(dst, i, i+1, Punct, maxEmit)
				dst = emitCold(dst, i+1, e, Property, maxEmit)
				return dst, e, true
			}
		}
	case '@':
		if lits&litRuby != 0 && i+1 < n {
			idStart, cls = i+1, Constant
			if l == rubyLang {
				cls = Property
			}
			if src[idStart] == '@' {
				idStart++
			}
		} else if lits&litCSS != 0 {
			idStart, idHyphen, cls = i+1, true, Keyword
		}
	case '?':
		if lits&litRuby != 0 && i+1 < n && !isSpaceByte(src[i+1]) && src[i+1] != '\r' &&
			(i == 0 || (!isIdentCont(src[i-1]) && src[i-1] != ')' && src[i-1] != ']')) {
			if src[i+1] == '\\' && i+2 < n {
				end, cls = i+1+escapeLen(src, i+1, n, '\\'), String
				break
			}
			w := decodeRuneWidth(src[i+1:])
			e := i + 1 + w
			if e == n || !isIdentCont(src[e]) {
				end, cls = e, String
			}
		}
	case '!':
		if lits&litCSS != 0 && foldAt(src, i+1, "important") && (i+10 == n || !isIdentCont(src[i+10])) {
			end, cls = i+10, Keyword
			break
		}
		fallthrough
	case '&', '*':
		if lits&litYAML != 0 && i+1 < n &&
			(i == first || isSpaceByte(src[i-1]) || src[i-1] == ':' || src[i-1] == '[' || src[i-1] == ',' || src[i-1] == '-') {
			j := i + 1
			if c == '!' && src[j] == '!' {
				j++
			}
			if j < n && isIdentStart(src[j]) {
				idStart, idHyphen = j, true
				switch c {
				case '&':
					cls = Tag
				case '*':
					cls = Constant
				default:
					cls = Type
				}
				break
			}
		}
		if c != '*' {
			break
		}
		fallthrough
	case '_':
		if lits&litMarkdown != 0 {
			if end = scanMarkdownEmph(src, i); end > 0 {
				cls = String
			}
		}
	case '-':
		if lits&litCSS != 0 && i+2 < n && src[i+1] == '-' {
			idStart, idHyphen, cls = i+2, true, Constant
		}
	case '%':
		if lits&litRuby != 0 && (i == 0 || !identContTable[src[i-1]]) {
			if e, rcls := scanRubyPercent(src, i); e > 0 {
				end, cls = e, rcls
			}
		}
	case '$':
		if lits&litDollar != 0 {
			if end = scanDollarLit(src, i); end > 0 {
				cls = Number
			}
		}
	}
	if idStart >= 0 && idStart < n && isIdentStart(src[idStart]) {
		end = scanIdent(src, idStart, idHyphen, 0)
		if c == '-' && cls == Constant && keyFollowsCSS(src, end) {
			cls = Key
		}
	}
	if end > 0 {
		return emitCold(dst, i, end, cls, maxEmit), end, true
	}
	return dst, i, false
}

// scanRubyPercent scans a Ruby percent literal (%q{}, %Q{}, %w[], %W[], %i(),
// %I(), %r{}, %x(), %s()) starting at '%', returning its end offset and class,
// or 0 when src[i:] is an ordinary modulo operator.
func scanRubyPercent(src string, i int) (int, Class) {
	n := len(src)
	j := i + 1
	if j >= n {
		return 0, Plain
	}
	kind := byte(0)
	if isASCIILetter(src[j]) {
		switch src[j] {
		case 'q', 'Q', 'w', 'W', 'i', 'I', 'r', 's', 'x':
			kind = src[j]
			j++
		default:
			return 0, Plain
		}
	}
	if j >= n || src[j] == ' ' || src[j] == '\t' || src[j] == '\r' || src[j] == '\n' || isDigit(src[j]) {
		return 0, Plain
	}
	open := src[j]
	closeCh := open
	switch open {
	case '(':
		closeCh = ')'
	case '[':
		closeCh = ']'
	case '{':
		closeCh = '}'
	case '<':
		closeCh = '>'
	}
	depth := 0
	for k := j + 1; k < n; k++ {
		c := src[k]
		if c == '\\' && k+1 < n {
			k++
			continue
		}
		if open != closeCh && c == open {
			depth++
			continue
		}
		if c == closeCh {
			if depth == 0 {
				cls := String
				if kind == 'r' {
					cls = Regex
				}
				return k + 1, cls
			}
			depth--
		}
	}
	return 0, Plain
}
