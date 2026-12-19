package crayon

import (
	"strings"
)

// emitAll is the sentinel maxEmit value that allows spans at any byte offset
// on a line (up to the int32 Span limit).
const emitAll = 1<<31 - 1

//go:noinline
func appendSpanGrow(dst []Span, start, end int, cls Class) []Span {
	return append(dst, Span{int32(start), int32(end), cls})
}

// filterPHPQuerySpans trims PHP island spans to the gotreesitter PHP query's
// classes: punctuation and non-$ operators stay plain, and "$name" variables
// become a "$" operator followed by a plain name (or Builtin for "this").
func filterPHPQuerySpans(dst []Span, prev int, src string) []Span {
	out := dst[:prev]
	inEncapsed := false
	for _, sp := range dst[prev:] {
		if inEncapsed {
			if sp.Class == Operator || sp.Class == Punct {
				out = append(out, Span{sp.Start, sp.End, String})
				if sp.End-sp.Start == 1 && int(sp.Start) < len(src) && src[sp.Start] == '}' {
					inEncapsed = false
				}
				continue
			}
		}
		switch sp.Class {
		case Punct, Operator:
			if sp.End-sp.Start == 1 && int(sp.Start) < len(src) && src[sp.Start] == '$' {
				out = append(out, sp)
				continue
			}
			if sp.Class == Punct && sp.End-sp.Start == 1 && int(sp.Start) < len(src) &&
				src[sp.Start] == '{' && len(out) > prev && out[len(out)-1].Class == String &&
				out[len(out)-1].End == sp.Start {
				inEncapsed = true
				out = append(out, Span{sp.Start, sp.End, String})
			}
		case Constant:
			if sp.End > sp.Start && int(sp.Start) < len(src) && src[sp.Start] == '$' {
				out = append(out, Span{sp.Start, sp.Start + 1, Operator})
				if sp.End-sp.Start == 5 && src[sp.Start:sp.End] == "$this" {
					out = append(out, Span{sp.Start + 1, sp.End, Builtin})
				}
				continue
			}
			out = append(out, sp)
		default:
			out = append(out, sp)
		}
	}
	return out
}

// emitHeexBodyLine matches the HEEx query's treatment of lines carried by an
// EEx directive that looks like an HTML comment or a nested "%>" close.
func emitHeexBodyLine(dst []Span, src string, maxEmit int) []Span {
	start := 0
	for start < len(src) && (src[start] == ' ' || src[start] == '\t') {
		start++
	}
	if start+4 <= len(src) && src[start:start+4] == "<!--" {
		if k := strIndex(src[start+4:], "-->"); k >= 0 {
			end := start + 4 + k
			dst = emitCold(dst, start, start+4, Operator, maxEmit)
			if end > start+4 {
				dst = emitCold(dst, start+4, end, Comment, maxEmit)
			}
			dst = emitCold(dst, end, end+3, Operator, maxEmit)
			return dst
		}
	}
	if k := strIndex(src, "%>"); k >= 0 {
		closeStart := k
		if closeStart > 0 && src[closeStart-1] == ' ' {
			closeStart--
		}
		dst = emitCold(dst, closeStart, k+2, Operator, maxEmit)
	}
	return dst
}

func emitSpan(dst []Span, start, end int, cls Class) []Span {
	n := len(dst)
	if n < cap(dst) {
		dst = dst[:n+1]
		dst[n] = Span{int32(start), int32(end), cls}
		return dst
	}
	return appendSpanGrow(dst, start, end, cls)
}

// appendSpanAt writes a span into out[pos] when spare capacity exists, growing
// out and returning the new capacity slice and position otherwise. Callers
// keep out as dst[:cap(dst)] and pos as the logical end for direct-write loops.
func appendSpanAt(out []Span, pos, start, end int, cls Class) ([]Span, int) {
	if uint(pos) < uint(len(out)) {
		out[pos] = Span{int32(start), int32(end), cls}
		return out, pos + 1
	}
	out = appendSpanGrow(out, start, end, cls)
	return out[:cap(out)], len(out)
}

//go:noinline
func pushSpan(dst []Span, start, end int, cls Class) []Span {
	return append(dst, Span{int32(start), int32(end), cls})
}

//go:noinline
func emitCold(dst []Span, start, end int, cls Class, maxEmit int) []Span {
	if start <= maxEmit && end > start {
		return append(dst, Span{int32(start), int32(end), cls})
	}
	return dst
}

// line tokenizes one line, appending its spans to dst and returning the state
// at the end of the line without allocating when dst has capacity.
func (l *Language) line(dst []Span, src string, st scanState) ([]Span, scanState) {
	if l == nil {
		return dst, 0
	}
	if !l.hasFlag(lfJSX) && !l.hasFlag(lfMarkup) {
		return l.lineJS(dst, src, 0, st, nil, nil, 0, emitAll)
	}
	return l.scanLine(dst, src, st, nil, nil, emitAll)
}

// scanLine is like line, adding the scanner's raw-delimiter table and lazy
// heredoc queue. maxEmit caps emitted spans by start offset (emitAll for
// unlimited spans, -1 when only advancing scanner state).
func (l *Language) scanLine(dst []Span, src string, st scanState, dels *[]string, hds **heredocSet, maxEmit int) ([]Span, scanState) {
	if l == nil {
		return dst, 0
	}
	if l.hasFlag(lfJSX) && st.mode() != modeJS {
		return l.lineJSX(dst, src, st, dels, maxEmit)
	}
	before := uint8(0)
	if hds != nil && *hds != nil {
		before = (*hds).n
	}
	if l.hasFlag(lfMarkup) {
		dst, st, _ = l.lineMarkup(dst, src, st, maxEmit)
		return dst, st
	}
	dst, st = l.lineJS(dst, src, 0, st, dels, hds, 0, maxEmit)
	if hds != nil && *hds != nil && (*hds).n > before {
		st |= stateHeredoc
	}
	return dst, st
}

var (
	shellAnsiCRule = stringRule{Quote: '\'', Escape: '\\', MultiLine: true}
	nimRawRule     = stringRule{Quote: '"', DoubleEscape: true}
	nimRawTriple   = stringRule{Quote: '"', Repeat: true, MultiLine: true}
	nuInterpDQRule = stringRule{Quote: '"', Escape: '\\', Interp: interpNuParen}
	nuInterpSQRule = stringRule{Quote: '\'', Interp: interpNuParen}
)

// asciidocCommentRun returns the slash count when src[from:] (trimmed of
// trailing spaces/tabs/CR) consists solely of 4 or more '/' bytes, or 0.
func asciidocCommentRun(src string, from int) int {
	end := len(src)
	for end > from && (src[end-1] == ' ' || src[end-1] == '\t' || src[end-1] == '\r') {
		end--
	}
	if end-from < 4 {
		return 0
	}
	for k := from; k < end; k++ {
		if src[k] != '/' {
			return 0
		}
	}
	return end - from
}

// lineJS scans a line as JavaScript, TypeScript or any other table, starting at
// byte start. A nonzero start is a resume after a JSX tag opened mid-line, so
// the open-construct switch only runs when the line begins here.
func (l *Language) lineJS(dst []Span, src string, start int, st scanState, dels *[]string, hds **heredocSet, depth, maxEmit int) ([]Span, scanState) {
	return l.lineJSPrepared(l.prepared(), dst, src, start, st, dels, hds, depth, maxEmit)
}

func (l *Language) lineJSPrepared(p *prepared, dst []Span, src string, start int, st scanState, dels *[]string, hds **heredocSet, depth, maxEmit int) ([]Span, scanState) {
	n := len(src)
	// Query-aligned template bodies and wrapper scanners.
	switch l {
	case scssLang:
		return lineSCSSQuery(dst, src, st, maxEmit)
	case erbBodyLang:
		prev := len(dst)
		// Keep Ruby string/regex state for close-marker scanning but do not open
		// heredocs: the embedded-template query leaves the body plain.
		_, st = rubyLang.lineJSPrepared(rubyLang.prepared(), dst, src, start, st, dels, nil, depth, -1)
		return dst[:prev], st
	case eexBodyLang:
		prev := len(dst)
		_, st = elixirLang.lineJSPrepared(elixirLang.prepared(), dst, src, start, st, dels, hds, depth, -1)
		dst = dst[:prev]
		dst = emitHeexBodyLine(dst, src, maxEmit)
		return dst, st
	case astroFrontLang:
		prev := len(dst)
		_, st = typescriptLang.lineJSPrepared(typescriptLang.prepared(), dst, src, start, st, dels, hds, depth, -1)
		return dst[:prev], st
	case jinjaTagLang:
		dst = emitCold(dst, start, n, Keyword, maxEmit)
		return dst, 0
	case phpQueryLang:
		prev := len(dst)
		dst, st = phpLang.lineJSPrepared(phpLang.prepared(), dst, src, start, st, dels, nil, depth, maxEmit)
		return filterPHPQuerySpans(dst, prev, src), st
	}
	if start == 0 {
		if out, ret, ok := l.lineSpecialLang(dst, src, st, maxEmit); ok {
			return out, ret
		}
	}
	i := start
	resumePos := start

	disp := &p.dispatch
	fastIdent := p.has(pfFastIdent)
	keySep := p.keySep
	lits := p.lits
	jsx := l.hasFlag(lfJSX)
	neutralPunct := p.has(pfNeutralPunct)
	inExpr := jsx && st.mode() == modeExpr
	brace := 0
	if inExpr {
		brace = st.brace()
	}
	// directive records that this line carried a preprocessor directive, so
	// a trailing backslash hands the next line to it too.
	directive := p.has(pfPreproc) && st&statePreproc != 0
	dockerCont := lits&litDocker != 0 && st&statePreproc != 0

	// first is the index of the first non-blank byte, computed lazily when an
	// open multiline comment/string is being resumed so lines that stay inside
	// a comment/string skip the leading-whitespace pass.
	first := -1

	if start == 0 {
		if st != 0 {
			var done bool
			dst, i, first, st, done = l.resumeOpenState(dst, p, src, st, dels, depth, maxEmit)
			if done {
				return dst, st
			}
			resumePos = i
		} else {
			first = 0
			for first < n && isSpaceByte(src[first]) {
				first++
			}
			i = first
		}
	}
	if first < 0 {
		first = 0
		for first < n && isSpaceByte(src[first]) {
			first++
		}
	}
	if l == racketLang && start == 0 && first+5 <= n && src[first] == '#' &&
		foldAt(src, first, "#lang") && (first+5 == n || !isIdentCont(src[first+5])) {
		dst = emitCold(dst, first, first+5, Keyword, maxEmit)
		j := first + 5
		for j < n && isSpaceByte(src[j]) {
			j++
		}
		k := j
		for k < n && !isSpaceByte(src[k]) && src[k] != '\r' && src[k] != ')' && src[k] != ';' {
			k++
		}
		if k > j {
			dst = emitCold(dst, j, k, Builtin, maxEmit)
		}
		i = k
	}

	if p.has(pfHasLineStart) && start == 0 {
		var ret scanState
		var done bool
		dst, i, ret, directive, done = l.scanLineStart(p, dst, src, i, first, st, directive, maxEmit)
		if done {
			return dst, ret
		}
	}

	var ternDepths [8]uint8
	ternTop := 0
	var braceDepth uint8
	afterCase := false
	dockerFrom := false
	dockerChain := uint8(0) // 1: ONBUILD next instruction; 2: HEALTHCHECK CMD/NONE
	hasRaw := p.has(pfHasRaw)
	isShell := l == shellLang
	shellCmd := isShell
	shellWantIn := false
	shellFuncName := false
	shellCond := false

	for i < n {
		c := src[i]
		switch disp[c] {
		case dispSpace:
			i++
			for i < n && (src[i] == ' ' || src[i] == '\t') {
				i++
			}
			continue
		case dispIdent:
			if fastIdent && ((hasRaw && p.rawFirst.has(c)) || (lits&litRust != 0 && c == 'r')) {
				end := i + 1
				for end < n && end-i <= 3 && identContTable[src[end]] {
					end++
				}
				if end-i <= 3 && end < n && (src[end] == '"' || src[end] == '\'' || src[end] == '#') {
					goto dispSpecialEntry
				}
			}
			goto scanIdentFull
		case dispSlash, dispHash, dispQuote:
			goto dispSpecialEntry
		case dispPunct:
			if lits&litYAML != 0 && c == '.' && i+1 < n && (src[i+1] == '/' || src[i+1] == '.') {
				end := scanYAMLScalarTail(src, i+1)
				dst = emitCold(dst, i, end, String, maxEmit)
				i = end
				continue
			}
			if c == '.' && i+1 < n && charClass[src[i+1]]&ccDigit != 0 && dotStartsFloat(src, i) {
				goto handleDigit
			}
			goto handlePunct
		case dispOp:
			if l == turtleLang || l == sparqlLang {
				if c == '<' && i+1 < n {
					k := i + 1
					for k < n && src[k] != '>' && src[k] != '<' && !isSpaceByte(src[k]) && src[k] != '\r' {
						k++
					}
					if k < n && src[k] == '>' {
						if l == turtleLang {
							dst = emitCold(dst, i, i+1, Type, maxEmit)
							dst = emitCold(dst, k, k+1, Type, maxEmit)
						}
						i = k + 1
						continue
					}
				}
				if l == sparqlLang && c == '?' && i+1 < n && isIdentStart(src[i+1]) {
					i = scanIdent(src, i+1, false, 0)
					continue
				}
			}
			goto handleOp
		case dispDigit:
			goto handleDigit
		case dispOther:
			if c == '@' && l == capnpLang && i+1 < n {
				j := i + 1
				if j+1 < n && src[j] == '0' && (src[j+1] == 'x' || src[j+1] == 'X') {
					k := j + 2
					for k < n && (isHex(src[k]) || src[k] == '_') {
						k++
					}
					dst = emitCold(dst, i, k, Directive, maxEmit)
					i = k
					continue
				}
				if isDigit(src[j]) {
					k := j + 1
					for k < n && isDigit(src[k]) {
						k++
					}
					i = k
					continue
				}
				if isIdentStart(src[j]) {
					k := scanIdent(src, j, false, 0)
					dst = emitCold(dst, i, k, Attribute, maxEmit)
					i = k
					continue
				}
			}
			if c == '#' {
				if l == luaLang || l == typstLang {
					dst = emitCold(dst, i, i+1, Operator, maxEmit)
					i++
					continue
				}
				if l == erlangLang {
					dst = emitCold(dst, i, i+1, Operator, maxEmit)
					i++
					if i < n && isIdentStart(src[i]) {
						end := scanIdent(src, i, false, 0)
						dst = emitCold(dst, i, end, Type, maxEmit)
						i = end
					}
					continue
				}
			}
			i++
			continue
		}

	dispSpecialEntry:
		// dispSpecial: handle language-specific comments, strings, raw literals,
		// sigils, JSX, regexes, and heredocs.
		if p.has(pfHasBlock|pfHasBlockAlt|pfLuaBlock) || l == lispLang {
			var next scanState
			var handled, retNow bool
			dst, i, next, handled, retNow = l.scanBlockOpen(p, dst, src, i, c, st, resumePos, jsx, maxEmit)
			if retNow {
				return dst, next
			}
			if handled {
				continue
			}
		}
		if p.docFirst.has(c) && docMarkerAt(src, i, p.l.docCmts()) {
			dst = emitCold(dst, i, n, Doc, maxEmit)
			ret := st & stateJSXMask
			if p.has(pfRegex) || jsx {
				ret |= exprCarry(src[resumePos:i], st)
			}
			return dst, ret
		}
		if p.lcFirst.has(c) && (!p.has(pfCmtFirst) || i == first) {
			attr := p.has(pfAttrs) && c == '#' && i+1 < n && src[i+1] == '['
			cssURL := lits&litCSS != 0 && c == '/' && i > 0 && src[i-1] == ':'
			if !attr && !cssURL && lineCommentAt(p.l.lineCmts(), src, i, p.has(pfHashSpace), p.has(pfVars)) {
				if lits&litGo != 0 && i == first && (strHasPrefix(src[i:], "//go:") || strHasPrefix(src[i:], "//+build")) {
					if i <= maxEmit {
						dirEnd := i
						for dirEnd < n && !isSpaceByte(src[dirEnd]) && src[dirEnd] != '\r' {
							dirEnd++
						}
						dst = pushSpan(dst, i, dirEnd, Directive)
						if dirEnd < n {
							dst = pushSpan(dst, dirEnd, n, Doc)
						}
					}
					return dst, st & stateJSXMask
				}
				dst = emitCold(dst, i, n, Comment, maxEmit)
				ret := st & stateJSXMask
				if p.has(pfRegex) || jsx {
					ret |= exprCarry(src[resumePos:i], st)
				}
				if (directive && lineContinues(src)) || dockerCont {
					ret |= statePreproc
				}
				return dst, ret
			}
		}
		if p.has(pfBlockScalar|pfBackslashCmd|pfBraceStr) || l == markdownLang || lits&(litShell|litDocker|litRust|litMarkdown) != 0 {
			var next scanState
			var handled, retNow bool
			dst, i, next, handled, retNow = l.scanSpecialMisc(p, dst, src, i, c, first, maxEmit)
			if retNow {
				return dst, next
			}
			if handled {
				continue
			}
		}
		if l == turtleLang && c == '@' {
			end := i + 1
			for end < n && isASCIILetter(src[end]) {
				end++
			}
			if equalFoldASCIIWord(src[i+1:end], "prefix") || equalFoldASCIIWord(src[i+1:end], "base") {
				dst = emitCold(dst, i, end, Keyword, maxEmit)
				i = end
				continue
			}
		}
		if p.atPrefix != atNone && c == '@' {
			var next scanState
			var handled, retNow bool
			dst, i, next, handled, retNow = l.scanAtPrefix(p, dst, src, i, st, depth, maxEmit)
			if retNow {
				return dst, next
			}
			if handled {
				continue
			}
		}
		if p.has(pfHasRaw) && p.rawFirst.has(c) {
			var next scanState
			var handled, retNow bool
			dst, i, next, handled, retNow = l.scanRawLit(p, dst, src, i, c, st, dels, depth, maxEmit)
			if retNow {
				return dst, next
			}
			if handled {
				continue
			}
		}
		if l == cueLang && c == '#' && i+1 < n && isIdentStart(src[i+1]) {
			end := scanIdent(src, i+1, false, 0)
			dst = emitCold(dst, i, end, Type, maxEmit)
			i = end
			continue
		}
		if c < 128 && p.quoteRule(c) != 0 {
			if lits&litMarkdown != 0 && c == '`' && (i != first || i+2 >= n || src[i+1] != '`' || src[i+2] != '`') {
				i++
				continue
			}
			if c == '\'' && (lits&litYAML != 0 || l == iniLang) && i > first {
				prev := src[i-1]
				if !isSpaceByte(prev) && prev != ':' && prev != '=' && prev != '[' && prev != ',' && prev != '{' && prev != '-' {
					i++
					continue
				}
			}
			r := p.quoteRule(c)
			rule := &p.l.stringRules()[r-1]
			open, triple := 1, false
			if rule.Repeat && i+2 < n && src[i+1] == rule.Quote && src[i+2] == rule.Quote {
				open, triple = 3, true
			}
			if rule.Pair && (i+1 >= n || src[i+1] != rule.Quote) {
				open = 0
			} else if rule.Pair {
				open = 2
			}
			if open == 0 {
				i++
				continue
			}
			noEsc := triple && lits&litRawTriple != 0
			scanRule := rule
			if noEsc {
				scanRule = &stringRule{Quote: rule.Quote, MultiLine: true, Repeat: true, Interp: rule.Interp}
			}
			end, closed, special := scanString(src, i+open, scanRule, triple, rule.Interp, lits, p.has(pfLcSlash), p.has(pfHasCBlock))
			if isDocStringOpen(l, src, i, first, triple) {
				if i <= maxEmit && end > i {
					dst = pushSpan(dst, i, end, Doc)
				}
				if !closed {
					return dst, stringState(int(r)-1, triple) | stateDoc | (st & stateJSXMask)
				}
				i = end
				continue
			}
			inTern := ternTop > 0 && ternDepths[ternTop-1] == braceDepth
			if keySep != 0 && closed && !triple && !inTern && !afterCase && i <= maxEmit && keyFollowsSep(src, end, keySep, lits) {
				kcls := Key
				if l == json5Lang {
					kcls = Constant
				}
				dst = pushSpan(dst, i, end, kcls)
				i = end
				continue
			}
			fb := st & stateJSXMask
			if rule.MultiLine || triple || rule.Pair || stringContinues(src, rule.Escape) {
				fb = stringState(int(r)-1, triple) | (st & stateJSXMask)
			}
			var nextSt scanState
			var done bool
			dst, nextSt, done = l.emitScannedString(dst, src, i, i+open, end, scanRule, triple, rule.Interp, noEsc, depth, maxEmit, closed, special, stringState(int(r)-1, triple)|(st&stateJSXMask), fb)
			if done {
				return dst, nextSt
			}
			i = end
			continue
		}
		if p.has(pfAtoms) && c == ':' && i+1 < n && isIdentStart(src[i+1]) {
			end := scanIdent(src, i+1, p.has(pfHyphen), lits)
			cls := Constant
			if l == rubyLang || l == elixirLang {
				cls = String
			}
			if l == rubyLang && end < n && (src[end] == '?' || src[end] == '!') &&
				(end+1 >= n || !identContTable[src[end+1]]) {
				end++
			}
			dst = emitCold(dst, i, end, cls, maxEmit)
			i = end
			continue
		}
		if l == sqlLang && c == '@' && i+1 < n && (isIdentStart(src[i+1]) || src[i+1] == '@') {
			j := i + 1
			if src[j] == '@' {
				j++
			}
			if j < n && isIdentStart(src[j]) {
				end := scanIdent(src, j, false, 0)
				dst = emitCold(dst, i, end, Constant, maxEmit)
				i = end
				continue
			}
		}
		if l == sqlLang && (c == '`' || c == '[') {
			closeCh := c
			if c == '[' {
				closeCh = ']'
			}
			if c == '`' || (i+1 < n && (isIdentStart(src[i+1]) || src[i+1] == '_')) {
				if k := strIndexByte(src[i+1:], closeCh); k >= 0 {
					end := i + 1 + k + 1
					dst = emitCold(dst, i, end, String, maxEmit)
					i = end
					continue
				}
			}
		}
		if l == verilogLang && c == '$' && i+1 < n && isIdentStart(src[i+1]) {
			end := scanIdent(src, i+1, false, 0)
			dst = emitCold(dst, i, end, Builtin, maxEmit)
			i = end
			continue
		}
		if l == verilogLang && c == '@' {
			dst = emitCold(dst, i, i+1, Operator, maxEmit)
			i++
			continue
		}
		if c == '$' && (p.has(pfVars) || lits&(litShell|litMake) != 0) {
			var next scanState
			var handled, retNow bool
			dst, i, next, handled, retNow = l.scanDollarSpecial(p, dst, src, i, depth, maxEmit)
			if retNow {
				return dst, next
			}
			if handled {
				continue
			}
		}
		if p.has(pfHasLitCheck) {
			var matched bool
			dst, i, matched = l.scanLitCheck(dst, src, i, c, first, lits, maxEmit)
			if matched {
				continue
			}
		}
		if lits&litCSS != 0 && c == '-' && i+1 < n &&
			(isDigit(src[i+1]) || (src[i+1] == '.' && i+2 < n && isDigit(src[i+2]) && dotStartsFloat(src, i+1))) {
			numEnd := scanNumber(src, i+1, lits&^litCSS, p.has(pfNumSuffix))
			unitEnd := cssUnitEnd(src, numEnd)
			dst = emitCold(dst, i, numEnd, Number, maxEmit)
			if unitEnd > numEnd {
				dst = emitCold(dst, numEnd, unitEnd, Type, maxEmit)
			}
			i = unitEnd
			continue
		}
		if isDigit(c) || (c == '.' && i+1 < n && isDigit(src[i+1]) && dotStartsFloat(src, i)) {
			goto handleDigit
		}
		if isIdentStart(c) {
			goto scanIdentFull
		}
		if jsx && c == '<' && jsxAllowed(src, i, st) {
			if !inExpr {
				var ok bool
				dst, i, st, ok = l.openTag(dst, src, i, st, maxEmit)
				if ok {
					switch st.mode() {
					case modeTag:
						return l.lineTag(dst, src, i, st, dels, maxEmit)
					case modeChildren:
						return l.lineChildren(dst, src, i, st, dels, maxEmit)
					}
					continue
				}
			} else if i+1 < n && src[i+1] != '/' {
				if st.depth() >= 15 || st.jsxStackFull() || brace >= 15 {
					return dst, st
				}
				pushed := st.pushJSXFrame(st.depth(), brace, st.exprInTag()) &^ stateReturn
				var next scanState
				var ok bool
				dst, i, next, ok = l.openTag(dst, src, i, pushed, maxEmit)
				if ok {
					st = next
					switch st.mode() {
					case modeTag:
						return l.lineTag(dst, src, i, st, dels, maxEmit)
					case modeChildren:
						return l.lineChildren(dst, src, i, st, dels, maxEmit)
					}
					inExpr = st.mode() == modeExpr
					brace = st.brace()
					continue
				}
			}
		}
		if inExpr && (c == '{' || c == '}') {
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			i++
			if c == '{' {
				brace = min(brace+1, 15)
				braceDepth++
				st = st.withBrace(brace)
				continue
			}
			if brace >= 15 {
				return dst, st
			}
			if braceDepth > 0 {
				braceDepth--
			}
			if brace > 0 {
				brace--
				st = st.withBrace(brace)
				continue
			}
			back := modeChildren
			if st.exprInTag() {
				back = modeTag
			}
			st = st.withMode(back).withBrace(0) &^ stateReturn
			return l.continueAt(dst, src, i, st, dels, maxEmit)
		}
		if p.has(pfRegex) && c == '/' && i+1 < n && src[i+1] != '=' && src[i+1] != '/' && (exprOKAt(src, i, st) || (l == awkLang && i == first)) {
			if end, ok := scanRegex(src, i+1); ok {
				dst = emitCold(dst, i, end, Regex, maxEmit)
				i = end
				continue
			}
		}
		if p.hd != hdNone && c == '<' {
			word, fl, opEnd, strStart, strEnd, ok := parseHeredoc(p.hd, src, i)
			if ok && hds != nil {
				if *hds == nil {
					*hds = new(heredocSet)
				}
				if slot := (*hds).open(word, fl); slot >= 0 {
					if i <= maxEmit {
						if l == phpLang {
							// PHP's <<<IDENT opener is part of the string literal.
							dst = pushSpan(dst, i, strEnd, String)
						} else {
							opCls := Operator
							if l == rubyLang && opEnd >= i+3 && (src[i+2] == '~' || src[i+2] == '-') {
								opCls = String
							}
							dst = pushSpan(dst, i, opEnd, opCls)
							dst = pushSpan(dst, strStart, strEnd, String)
						}
					}
					i = strEnd
					continue
				}
			}
		}
		if isOp(c) {
			goto handleOp
		}
		if isPunct(c) {
			goto handlePunct
		}
		i++
		continue

	handlePunct:
		if isShell {
			if c == '[' && i+1 < n && src[i+1] == '[' {
				dst = emitCold(dst, i, i+2, Keyword, maxEmit)
				i += 2
				shellCond = true
				shellCmd = false
				continue
			}
			if c == ']' && shellCond && i+1 < n && src[i+1] == ']' {
				dst = emitCold(dst, i, i+2, Keyword, maxEmit)
				i += 2
				shellCond = false
				shellCmd = false
				continue
			}
		}
		if l == asmLang && c == '.' && i+1 < n && isIdentStart(src[i+1]) {
			end := scanIdent(src, i+1, false, 0)
			cls := Function
			if end < n && src[end] == ':' {
				cls = Label
			}
			dst = emitCold(dst, i, end, cls, maxEmit)
			i = end
			continue
		}
		if l == forthLang {
			if c == ';' {
				dst = emitCold(dst, i, i+1, Keyword, maxEmit)
				i++
				continue
			}
			if c == '.' {
				dst = emitCold(dst, i, i+1, Function, maxEmit)
				i++
				continue
			}
		}
		if l == iniLang && c == '[' && i == first {
			if closeAt := strIndexByte(src[i+1:], ']'); closeAt > 0 {
				closePos := i + 1 + closeAt
				rest := closePos + 1
				for rest < n && (isSpaceByte(src[rest]) || src[rest] == '\r') {
					rest++
				}
				if rest == n || src[rest] == ';' || src[rest] == '#' {
					dst = emitCold(dst, i, i+1, Punct, maxEmit)
					s0, s1 := i+1, closePos
					for s0 < s1 && isSpaceByte(src[s0]) {
						s0++
					}
					for s1 > s0 && isSpaceByte(src[s1-1]) {
						s1--
					}
					dst = emitCold(dst, s0, s1, Type, maxEmit)
					dst = emitCold(dst, closePos, closePos+1, Punct, maxEmit)
					i = closePos + 1
					continue
				}
			}
		}
		if l == ocamlLang && c == '{' && i+1 < n && src[i+1] == '|' {
			if k := strIndex(src[i+2:], "|}"); k >= 0 {
				end := i + 2 + k + 2
				dst = emitCold(dst, i, end, String, maxEmit)
				i = end
				continue
			}
		}
		switch c {
		case '{':
			braceDepth++
			afterCase = false
		case '}':
			if braceDepth > 0 {
				braceDepth--
			}
			afterCase = false
		case ';':
			if keySep != 0 {
				afterCase = false
				for ternTop > 0 && ternDepths[ternTop-1] >= braceDepth {
					ternTop--
				}
			}
		}
		if isShell {
			switch c {
			case ';', '&', '|':
				shellCmd = true
				shellWantIn = false
				shellCond = false
			case '{':
				shellCmd = true
			case ')', '}':
				shellCmd = false
			}
		}
		if !neutralPunct && l != markdownLang && l != rstLang && l != asciidocLang {
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
		}
		i++
		continue

	handleOp:
		if isShell && !shellCond && (c == '<' || c == '>') && i+1 < n && src[i+1] == '(' {
			dst = emitCold(dst, i, i+2, Punct, maxEmit)
			i += 2
			shellCmd = true
			continue
		}
		if isShell && shellCond && c == '-' && i+1 < n && isASCIILetter(src[i+1]) {
			end := i + 2
			for end < n && identContTable[src[end]] {
				end++
			}
			dst = emitCold(dst, i, end, Operator, maxEmit)
			i = end
			continue
		}
		if l == forthLang && c == ':' {
			dst = emitCold(dst, i, i+1, Keyword, maxEmit)
			i++
			continue
		}
		if l == mermaidLang && c == ':' {
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			i++
			continue
		}
		if l == textprotoLang && c == ':' {
			i++
			continue
		}
		if l == markdownLang || l == rstLang || l == asciidocLang {
			if l == rstLang && i == first && (c == '=' || c == '-' || c == '~' || c == '^' || c == '+') && isRSTAdornment(src, i) {
				end := n
				for end > i && (isSpaceByte(src[end-1]) || src[end-1] == '\r') {
					end--
				}
				dst = emitCold(dst, i, end, Heading, maxEmit)
				return dst, 0
			}
			if l == markdownLang && i == first && (c == '>' || ((c == '-' || c == '+' || c == '*') && i+1 < n && isSpaceByte(src[i+1]))) {
				dst = emitCold(dst, i, i+1, Operator, maxEmit)
			}
			i++
			continue
		}
		{
			end := i + 1
			if lits&litJS != 0 && (c == '?' || c == ':') {
				if c == '?' && end < n && src[end] == '?' {
					end++
					if end < n && src[end] == '=' {
						end++
					}
				} else if c == ':' && end < n && (src[end] == ':' || src[end] == '=') {
					end++
				}
			} else {
				if end < n && src[end] == c && (c == '<' || c == '>' || c == ':') {
					end++
				}
				for end < n {
					nb := src[end]
					if disp[nb] == dispOp {
						if lits&litJS != 0 && (nb == '?' || nb == ':') {
							break
						}
						end++
						continue
					}
					if nb == '/' && !p.has(pfRegex) &&
						(end+1 >= n || (src[end+1] != '/' && src[end+1] != '*' && (!p.has(pfHasBlockAlt) || p.l.blockAltPair()[0][0] != '/' || src[end+1] != p.l.blockAltPair()[0][1]))) {
						end++
						continue
					}
					break
				}
			}
			if keySep == ':' {
				if end == i+1 && c == '?' && (end >= n || (src[end] != '.' && src[end] != ']' && src[end] != ',')) {
					if ternTop < len(ternDepths) {
						ternDepths[ternTop] = braceDepth
						ternTop++
					}
				} else if end == i+1 && c == ':' {
					if ternTop > 0 && ternDepths[ternTop-1] == braceDepth {
						ternTop--
					}
					afterCase = false
				}
			}
			if !neutralPunct {
				dst = emitCold(dst, i, end, Operator, maxEmit)
			}
			if isShell && !shellCond && (c == '|' || c == '&') {
				shellCmd = true
				shellWantIn = false
			}
			i = end
			continue
		}

	handleDigit:
		{
			if lits&litCSS != 0 {
				numEnd := scanNumber(src, i, lits&^litCSS, p.has(pfNumSuffix))
				unitEnd := cssUnitEnd(src, numEnd)
				dst = emitCold(dst, i, numEnd, Number, maxEmit)
				if unitEnd > numEnd {
					dst = emitCold(dst, numEnd, unitEnd, Type, maxEmit)
				}
				i = unitEnd
				continue
			}
			end := scanNumber(src, i, lits, p.has(pfNumSuffix))
			if l != markdownLang && l != rstLang && l != asciidocLang {
				dst = emitCold(dst, i, end, Number, maxEmit)
			}
			i = end
			continue
		}

	scanIdentFull:
		end := scanIdent(src, i, p.has(pfHyphen), lits)
		if l == watLang && end < n && src[end] == '.' {
			for end < n && src[end] == '.' && end+1 < n && (isIdentStart(src[end+1]) || isDigit(src[end+1])) {
				end = scanIdent(src, end+1, p.has(pfHyphen), lits)
			}
			dst = emitCold(dst, i, end, Builtin, maxEmit)
			i = end
			continue
		}
		if isShell {
			w := src[i:end]
			if end < n && src[end] == '=' && (end+1 >= n || src[end+1] != '=') &&
				(i <= first || isSpaceByte(src[i-1]) || src[i-1] == ';' || src[i-1] == '&' || src[i-1] == '|' || src[i-1] == '(' || src[i-1] == '{') {
				dst = emitCold(dst, i, end, Key, maxEmit)
				shellCmd = false
				i = end
				continue
			}
			if shellFuncName {
				shellFuncName = false
				shellCmd = false
				dst = emitCold(dst, i, end, Function, maxEmit)
				i = end
				continue
			}
			if shellCond {
				i = end
				continue
			}
			if shellCmd {
				cls := Plain
				if c2, ok := p.lookupWord(w); ok && c2 != ctxSentinel {
					cls = c2
				} else if end < n && src[end] == '(' {
					cls = Function
				}
				switch w {
				case "if", "then", "do", "else", "elif", "while", "until", "time":
					shellCmd = true
				case "for", "select", "case":
					shellWantIn = true
					shellCmd = false
				case "function":
					shellFuncName = true
					shellCmd = false
				case "in":
					shellCmd = false
					if shellWantIn {
						shellWantIn = false
					}
				default:
					shellCmd = false
				}
				if cls != Plain {
					dst = emitCold(dst, i, end, cls, maxEmit)
				}
				i = end
				continue
			}
			if shellWantIn && w == "in" {
				shellWantIn = false
				dst = emitCold(dst, i, end, Keyword, maxEmit)
				i = end
				continue
			}
			i = end
			continue
		}
		if (l == turtleLang || l == sparqlLang) && end < n && src[end] == ':' && (end+1 >= n || src[end+1] != ':') {
			dst = emitCold(dst, i, end+1, Type, maxEmit)
			i = end + 1
			continue
		}
		if l == promqlLang {
			for end < n && src[end] == ':' && end+1 < n && isIdentStart(src[end+1]) {
				end = scanIdent(src, end+1, false, 0)
			}
		}
		if i > maxEmit {
			i = end
			continue
		}
		if lits&litRust != 0 && end < n && src[end] == '!' && (end+1 >= n || src[end+1] != '=') {
			end++
			dst = pushSpan(dst, i, end, Macro)
			i = end
			continue
		}
		if l == juliaLang && end+1 < n && src[end] == '!' && src[end+1] == '(' {
			dst = pushSpan(dst, i, end+1, Function)
			i = end + 1
			continue
		}
		if l == rubyLang && end < n && (src[end] == '?' || src[end] == '!') &&
			(end+1 >= n || (!identContTable[src[end+1]] && src[end+1] != '=')) {
			end++
		}
		class := l.classify(p, src, i, end, first, braceDepth, false)
		if l == asmLang && end < n && src[end] == ':' {
			class = Label
		}
		if p.has(pfIsLisp) && class == Plain && i > 0 && src[i-1] == '(' && (i < 2 || src[i-2] != '(') {
			class = Function
		} else if p.has(pfIsPerl) && class == Plain && ((end < n && src[end] == '(') || perlFollowsSub(src, i)) {
			class = Function
		}
		if lits&litGo != 0 && class == Type && i == first && i > 0 && c >= 'A' && c <= 'Z' && end < n && (src[end] == ' ' || src[end] == '\t') {
			k := end + 1
			for k < n && (src[k] == ' ' || src[k] == '\t') {
				k++
			}
			if k < n && src[k] != '(' {
				kc := src[k]
				if kc == '*' || kc == '[' || (kc >= 'A' && kc <= 'Z') || (kc >= 'a' && kc <= 'z' && isGoFieldTypeStart(src, k)) {
					class = Property
				}
			}
		}
		if lits&litCSS != 0 && (class == Plain || class == Type ||
			(i > 0 && (src[i-1] == '.' || src[i-1] == ':' || src[i-1] == '['))) {
			var nextI int
			var emitted bool
			dst, class, nextI, emitted = scanCSSIdent(dst, src, i, end, class, maxEmit)
			if emitted {
				i = nextI
				continue
			}
		}
		if lits&litJS != 0 && class == Plain && end < n {
			nb := src[end]
			if nb == '=' || nb == '`' || nb == ' ' || nb == '\t' {
				j := end
				for j < n && (src[j] == ' ' || src[j] == '\t') {
					j++
				}
				if j < n && (src[j] == '=' || src[j] == '`') && jsFuncDecl(src, end) {
					class = Function
				} else if i == first && i > 0 && c >= 'a' && c <= 'z' && j < n && src[j] == '=' && (j+1 >= n || (src[j+1] != '=' && src[j+1] != '>')) {
					class = Property
				}
			}
		}
		if lits&litDocker != 0 && class == Keyword {
			class = classifyDockerKeyword(src[i:end], i == first && !dockerCont, &dockerFrom, &dockerChain)
		}
		inTern := ternTop > 0 && ternDepths[ternTop-1] == braceDepth
		if keySep != 0 && !inTern && !afterCase {
			switch {
			case lits&litMake != 0 && (class == Plain || class == Type):
				if keyFollowsMakeTarget(src, end) {
					class = Function
				}
			case lits&litCSS != 0 && (class == Plain || class == Type):
				if keyFollowsCSS(src, end) {
					class = Key
				} else if class == Plain && cssSelectorFollow(src, end, n) && cssSelectorName(src, i, end, n) {
					class = Tag
				}
			case lits&litYAML != 0 && (class == Plain || class == Type || class == Constant || class == Boolean):
				if keyFollowsYAML(src, end) {
					class = Key
				} else if end < n && yamlScalarCont(src, end) {
					end = scanYAMLScalarTail(src, end)
					class = String
				}
			case lits&litJS != 0 && (class == Plain || class == Type || (class == Keyword && (src[i:end] != "default" || !isSwitchDefault(src, i, end, first, braceDepth)))):
				if keyFollowsSep(src, end, keySep, lits) {
					class = Key
				}
			case class == Plain || (class == Type && keySep == ':'):
				if keyFollows(src, end, keySep) {
					class = Key
				}
			}
		} else if lits&litShell != 0 && class == Plain && end < n && src[end] == '=' && (end+1 >= n || src[end+1] != '=') &&
			(i == first || isSpaceByte(src[i-1]) || src[i-1] == ';' || src[i-1] == '&' || src[i-1] == '|') {
			class = Key
		}
		if l == json5Lang && class == Key {
			class = Constant
		}
		if l == elixirLang && class == Key {
			class = String
		}
		if l == textprotoLang && class == Key {
			class = Attribute
		}
		if keySep == ':' && class == Keyword && src[i:end] == "case" {
			afterCase = true
		}
		if class != Plain {
			dst = pushSpan(dst, i, end, class)
		} else if lits&litYAML != 0 && end > i {
			dst = pushSpan(dst, i, end, String)
		}
		i = end
	}

	end := scanState(0)
	if jsx {
		end |= st & stateJSXMask
		if inExpr {
			end = end.withMode(modeExpr).withBrace(brace)
		}
	}
	if p.has(pfRegex) || jsx {
		// A regex literal ends an expression rather than starting one, so the
		// trailing byte decides: after "/.../g" the bit lands false, after "="
		// at end of line it stays true for a regex on the next line, and blank
		// or comment-only lines carry the prior stateExpr bit forward.
		end |= exprCarry(src[resumePos:], st)
	}
	if (directive || (lits&litDocker != 0 && first < n)) && lineContinues(src) {
		// A directive or Dockerfile instruction ending in "\\" keeps the next
		// line in continuation mode.
		end |= statePreproc
	}
	return dst, end
}

// scanLineStart handles constructs that only occur at the first non-blank byte
// of a line (headings, Zig \\, C/C++ #preproc, YAML ---/..., TOML [section],
// unified diffs, AsciiDoc //// blocks, Ruby =begin, Perl POD).
//
//go:noinline
func (l *Language) scanLineStart(p *prepared, dst []Span, src string, i, first int, st scanState, directive bool, maxEmit int) ([]Span, int, scanState, bool, bool) {
	n := len(src)
	lits := p.lits
	if lits&litDiff != 0 {
		dst, st = lineDiff(dst, src, st, maxEmit)
		return dst, n, st, directive, true
	}
	if l == csvLang {
		return lineCSV(dst, src, maxEmit), n, 0, directive, true
	}
	if l == gitignoreLang {
		return lineGitignore(dst, src, maxEmit), n, 0, directive, true
	}
	if l == propertiesLang {
		return lineProperties(dst, src, maxEmit), n, 0, directive, true
	}
	if l == httpLang || l == hurlLang {
		if dst2, handled := lineHTTPOrHurl(l, dst, src, first, maxEmit); handled {
			return dst2, n, 0, directive, true
		}
	}
	if i != first || i >= n {
		return dst, i, 0, directive, false
	}
	c := src[i]
	if p.heading != 0 && c == p.heading {
		mEnd := i
		for mEnd < n && src[mEnd] == p.heading {
			mEnd++
		}
		dst = emitCold(dst, i, mEnd, Punct, maxEmit)
		tStart := mEnd
		for tStart < n && isSpaceByte(src[tStart]) {
			tStart++
		}
		if tStart < n {
			dst = emitCold(dst, tStart, n, Heading, maxEmit)
		}
		return dst, n, 0, directive, true
	}
	if l.hasFlag(lfLineStrBackslash) && c == '\\' && i+1 < n && src[i+1] == '\\' {
		return emitCold(dst, i, n, String, maxEmit), n, 0, directive, true
	}
	if lits&litAsciiDoc != 0 && c == '/' {
		if run := asciidocCommentRun(src, i); run >= 4 {
			return emitCold(dst, i, n, Comment, maxEmit), n, stateBlock | stateRaw | scanState(min(run, 15))<<21, directive, true
		}
	}
	if p.has(pfPreproc) && !directive && c == '#' {
		dst, i = preprocDirective(dst, src, i, preprocClass(l), i <= maxEmit)
		return dst, i, 0, true, false
	}
	if lits&litYAML != 0 && i+3 <= n &&
		((c == '-' && src[i:i+3] == "---") || (c == '.' && src[i:i+3] == "...")) &&
		(i+3 == n || isSpaceByte(src[i+3]) || src[i+3] == '\r') {
		dst = emitCold(dst, i, i+3, Punct, maxEmit)
		return dst, i + 3, 0, directive, false
	}
	if lits&litTOML != 0 && c == '[' {
		var out *[]Span
		if i <= maxEmit {
			out = &dst
		}
		if end, ok := scanTOMLSection(out, src, i); ok {
			return dst, end, 0, directive, false
		}
	}
	if i == 0 && c == '=' {
		if (l == rubyLang && startsLineWord(src, "=begin")) ||
			(l == perlLang && isPerlPODOpen(src)) {
			return emitCold(dst, 0, n, Doc, maxEmit), n, stateBlock | stateDoc, directive, true
		}
	}
	return dst, i, 0, directive, false
}

//go:noinline
func (l *Language) scanBlockOpen(p *prepared, dst []Span, src string, i int, c byte, st scanState, resumePos int, jsx bool, maxEmit int) ([]Span, int, scanState, bool, bool) {
	n := len(src)
	if p.has(pfLuaBlock) && c == '-' && i+3 < n && src[i+1] == '-' && src[i+2] == '[' {
		if eq, body, ok := luaLevelOpen(src, i+2); ok && eq > 0 {
			end, closed := scanRaw(src, body, rawLua, eq, "", 0)
			dst = emitCold(dst, i, end, Comment, maxEmit)
			if !closed {
				return dst, n, luaBlockState(eq) | (st & stateJSXMask), true, true
			}
			return dst, end, 0, true, false
		}
	}
	if l == lispLang && c == '#' && i+1 < n {
		k := i + 1
		for k < n && isDigit(src[k]) {
			k++
		}
		if k+1 < n && src[k] == '\\' {
			w := decodeRuneWidth(src[k+1:])
			end := k + 1 + w
			if isASCIILetter(src[k+1]) {
				for end < n && (isIdentCont(src[end]) || src[end] == '-' || src[end] == '\\') {
					if src[end] == '\\' && end+1 < n {
						rw := decodeRuneWidth(src[end+1:])
						end += 1 + rw
						continue
					}
					end++
				}
			}
			return emitCold(dst, i, end, String, maxEmit), end, 0, true, false
		}
	}
	if p.has(pfHasBlock) {
		bp := p.l.blockPair()
		if c == bp[0][0] && strHasPrefix(src[i:], bp[0]) {
			open := i + len(bp[0])
			class, doc := Comment, false
			if p.has(pfDocBlock) && isDocBlock(src[i:], bp[0], bp[1]) {
				class, doc = Doc, true
			}
			if p.has(pfNest) {
				end, d := scanBlockNested(src, open, bp[0], bp[1], 1)
				dst = emitCold(dst, i, end, class, maxEmit)
				if d != 0 {
					ret := blockState(doc, d) | (st & stateJSXMask)
					if p.has(pfRegex) || jsx {
						ret |= exprCarry(src[resumePos:i], st)
					}
					return dst, n, ret, true, true
				}
				return dst, end, 0, true, false
			}
			if k := strIndex(src[open:], bp[1]); k >= 0 {
				end := open + k + len(bp[1])
				if i <= maxEmit {
					dst = appendDocLine(dst, src, i, end, class, p.docTag, maxEmit)
				}
				return dst, end, 0, true, false
			}
			if i <= maxEmit {
				dst = appendDocLine(dst, src, i, n, class, p.docTag, maxEmit)
			}
			end := stateBlock | (st & stateJSXMask)
			if p.has(pfRegex) || jsx {
				end |= exprCarry(src[resumePos:i], st)
			}
			if doc {
				end |= stateDoc
			}
			return dst, n, end, true, true
		}
	}
	if p.has(pfHasBlockAlt) {
		bap := p.l.blockAltPair()
		if c == bap[0][0] && strHasPrefix(src[i:], bap[0]) {
			open := i + len(bap[0])
			if p.has(pfNestAlt) {
				end, d := scanBlockNested(src, open, bap[0], bap[1], 1)
				dst = emitCold(dst, i, end, Comment, maxEmit)
				if d != 0 {
					return dst, n, blockAltState(d) | (st & stateJSXMask), true, true
				}
				return dst, end, 0, true, false
			}
			if k := strIndex(src[open:], bap[1]); k >= 0 {
				end := open + k + len(bap[1])
				return emitCold(dst, i, end, Comment, maxEmit), end, 0, true, false
			}
			return emitCold(dst, i, n, Comment, maxEmit), n, blockAltState(1) | (st & stateJSXMask), true, true
		}
	}
	return dst, i, 0, false, false
}

//go:noinline
func (l *Language) scanSpecialMisc(p *prepared, dst []Span, src string, i int, c byte, first, maxEmit int) ([]Span, int, scanState, bool, bool) {
	n := len(src)
	lits := p.lits
	if p.has(pfBlockScalar) && (c == '|' || c == '>') && afterYAMLValueStart(src, i) {
		if opEnd, cmtStart, ok := yamlBlockScalarHeader(src, i); ok {
			if i <= maxEmit {
				dst = pushSpan(dst, i, i+1, Operator)
				for k := i + 1; k < opEnd; k++ {
					if k > maxEmit {
						break
					}
					cls := Operator
					if src[k] >= '0' && src[k] <= '9' {
						cls = Number
					}
					dst = pushSpan(dst, k, k+1, cls)
				}
				if cmtStart >= 0 && cmtStart <= maxEmit {
					dst = pushSpan(dst, cmtStart, n, Comment)
				}
			}
			return dst, n, blockScalarState(yamlBlockMinIndent(src, first, i)), true, true
		}
	}
	if l == markdownLang && c == '\\' && i+1 < n && isASCIIPunct(src[i+1]) {
		return emitCold(dst, i, i+2, Escape, maxEmit), i + 2, 0, true, false
	}
	if lits&(litShell|litDocker) != 0 && c == '\\' && i+1 < n {
		next := src[i+1]
		if next != '\r' && next != '\n' {
			w := decodeRuneWidth(src[i+1:])
			if next == '\'' || next == '"' || next == '\\' || next == '$' || next == '`' || next == ' ' {
				dst = emitCold(dst, i, i+1+w, Escape, maxEmit)
			}
			return dst, i + 1 + w, 0, true, false
		}
	}
	if p.has(pfBackslashCmd) && c == '\\' && i+1 < n {
		if isASCIILetter(src[i+1]) {
			end := i + 2
			for end < n && isASCIILetter(src[end]) {
				end++
			}
			cls := Function
			if latexKeywordCmd(src[i+1:end]) && !latexDefinerRole(src[:i]) {
				cls = Keyword
			}
			return emitCold(dst, i, end, cls, maxEmit), end, 0, true, false
		}
		w := decodeRuneWidth(src[i+1:])
		return emitCold(dst, i, i+1+w, Escape, maxEmit), i + 1 + w, 0, true, false
	}
	if lits&litRust != 0 && c == 'r' && i+2 < n && src[i+1] == '#' && isIdentStart(src[i+2]) {
		end := scanIdent(src, i+2, false, 0)
		if end < n && src[end] == '(' {
			dst = emitCold(dst, i, end, Function, maxEmit)
		}
		return dst, end, 0, true, false
	}
	if lits&litMarkdown != 0 && c == '`' {
		if end := scanMarkdownCode(src, i); end > 0 {
			return emitCold(dst, i, end, String, maxEmit), end, 0, true, false
		}
	}
	if p.has(pfBraceStr) {
		if c == '{' && (i == 0 || src[i-1] != '$') && !tclBlockBrace(src, i) {
			end := scanTclBrace(src, i)
			return emitCold(dst, i, end, String, maxEmit), end, 0, true, false
		}
		if c == '\\' && i+1 < n && src[i+1] != '\n' && src[i+1] != '\r' {
			return emitCold(dst, i, i+2, Escape, maxEmit), i + 2, 0, true, false
		}
	}
	return dst, i, 0, false, false
}

//go:noinline
func (l *Language) scanDollarSpecial(p *prepared, dst []Span, src string, i, depth, maxEmit int) ([]Span, int, scanState, bool, bool) {
	n := len(src)
	lits := p.lits
	if l == nushellLang && i+1 < n && (src[i+1] == '"' || src[i+1] == '\'') {
		rule := &nuInterpDQRule
		if src[i+1] == '\'' {
			rule = &nuInterpSQRule
		}
		end, closed, special := scanString(src, i+2, rule, false, interpNuParen, lits, false, false)
		var nextSt scanState
		var done bool
		dst, nextSt, done = l.emitScannedString(dst, src, i, i+2, end, rule, false, interpNuParen, false, depth, maxEmit, closed, special, 0, 0)
		if done {
			return dst, end, nextSt, true, true
		}
		return dst, end, 0, true, false
	}
	if lits&litShell != 0 && i+2 < n && src[i+1] == '(' && src[i+2] == '(' {
		if end := scanShellArithClose(src, i+3); end > 0 {
			if i <= maxEmit {
				dst = pushSpan(dst, i, i+3, Punct)
				dst = appendShellArith(dst, src, i+3, end-2, maxEmit)
				dst = pushSpan(dst, end-2, end, Punct)
			}
			return dst, end, 0, true, false
		}
	}
	if lits&litShell != 0 && i+1 < n && src[i+1] == '(' {
		if close := scanInterpClose(src, i+2, n, '(', ')', false, false); close >= 0 {
			if i <= maxEmit {
				dst = pushSpan(dst, i, i+2, Punct)
				dst = appendChildDepth(dst, shellLang, src, i+2, close, depth+1)
				dst = pushSpan(dst, close, close+1, Punct)
			}
			return dst, close + 1, 0, true, false
		}
	}
	if lits&litShell != 0 && i+1 < n && src[i+1] == '\'' {
		end, closed, special := scanString(src, i+2, &shellAnsiCRule, false, interpNone, lits, false, false)
		var nextSt scanState
		var done bool
		dst, nextSt, done = l.emitScannedString(dst, src, i, i+2, end, &shellAnsiCRule, false, interpNone, false, depth, maxEmit, closed, special, rawStringState(rawShellAnsiC, 0, 0), rawStringState(rawShellAnsiC, 0, 0))
		if done {
			return dst, n, nextSt, true, true
		}
		return dst, end, 0, true, false
	}
	if lits&litMake != 0 && i+1 < n {
		nextC := src[i+1]
		if nextC == '(' || nextC == '{' {
			closeCh := byte(')')
			if nextC == '{' {
				closeCh = '}'
			}
			if closeAt := scanInterpClose(src, i+2, n, nextC, closeCh, false, false); closeAt >= 0 {
				if i <= maxEmit {
					dst = pushSpan(dst, i, i+2, Punct)
					if i+2 < closeAt {
						dst = pushSpan(dst, i+2, closeAt, Constant)
					}
					dst = pushSpan(dst, closeAt, closeAt+1, Punct)
				}
				return dst, closeAt + 1, 0, true, false
			}
		}
		if nextC == '$' {
			return emitCold(dst, i, i+2, Escape, maxEmit), i + 2, 0, true, false
		}
		switch nextC {
		case '<', '^', '+', '@', '*', '?', '%':
			return emitCold(dst, i, i+2, Constant, maxEmit), i + 2, 0, true, false
		}
	}
	if lits&litShell != 0 && i+1 < n && src[i+1] == '{' {
		if closeAt := scanInterpClose(src, i+2, n, '{', '}', false, false); closeAt >= 0 {
			if i <= maxEmit {
				dst = appendShellBrace(dst, l, src, i, closeAt, depth)
			}
			return dst, closeAt + 1, 0, true, false
		}
	}
	if p.has(pfVars) {
		if end := scanVar(src, i, p.has(pfHyphen)); end > 0 {
			if l == puppetLang {
				dst = emitCold(dst, i, i+1, Operator, maxEmit)
				return dst, end, 0, true, false
			}
			if l == tclLang {
				return dst, end, 0, true, false
			}
			if l == phpLang && end-i == 5 && src[i:end] == "$this" {
				if i <= maxEmit {
					dst = pushSpan(dst, i, i+1, Operator)
					dst = pushSpan(dst, i+1, end, Builtin)
				}
				return dst, end, 0, true, false
			}
			if i <= maxEmit {
				cls := Constant
				if c2, ok := p.lookupWord(src[i:end]); ok {
					cls = c2
				} else if l == phpLang && phpPropertyDecl(src, i) {
					cls = Property
				}
				dst = pushSpan(dst, i, end, cls)
			}
			return dst, end, 0, true, false
		}
	}
	return dst, i, 0, false, false
}

//go:noinline
func scanCSSIdent(dst []Span, src string, i, end int, class Class, maxEmit int) ([]Span, Class, int, bool) {
	n := len(src)
	if i > 0 {
		switch src[i-1] {
		case '[':
			return dst, Attribute, end, false
		case '.':
			return dst, Property, end, false
		case ':':
			if cssPseudoFollow(src, end, n) {
				return dst, Attribute, end, false
			}
			return dst, class, end, false
		}
	}
	if e := end - i; e >= 2 && e <= 3 && (src[i] == 'a' || src[i] == 'o' || src[i] == 'n') && cssMediaLogical(src, i, end, n) {
		return dst, Keyword, end, false
	}
	if end < n {
		nb := src[end]
		if nb == '(' || ((nb == ' ' || nb == '\t') && cssSpacedCall(src, end, n)) {
			if src[i:end] == "url" {
				if parenAt, bodyStart, closeAt, ok := cssURLBody(src, end, n); ok {
					dst = pushSpan(dst, i, end, Function)
					dst = emitCold(dst, parenAt, parenAt+1, Punct, maxEmit)
					if bodyStart < closeAt {
						dst = emitCold(dst, bodyStart, closeAt, String, maxEmit)
					}
					dst = emitCold(dst, closeAt, closeAt+1, Punct, maxEmit)
					return dst, class, closeAt + 1, true
				}
			}
			return dst, Function, end, false
		}
	}
	if cssAtNamespaceBefore(src, i) {
		return dst, Property, end, false
	}
	return dst, class, end, false
}

//go:noinline
func classifyDockerKeyword(w string, atLineStart bool, dockerFrom *bool, dockerChain *uint8) Class {
	switch {
	case atLineStart:
		switch {
		case strings.EqualFold(w, "from"):
			*dockerFrom = true
		case strings.EqualFold(w, "onbuild"):
			*dockerChain = 1
		case strings.EqualFold(w, "healthcheck"):
			*dockerChain = 2
		}
		return Keyword
	case *dockerChain == 1:
		*dockerChain = 0
		if strings.EqualFold(w, "from") {
			*dockerFrom = true
		}
		return Keyword
	case *dockerChain == 2 && (strings.EqualFold(w, "cmd") || strings.EqualFold(w, "none")):
		*dockerChain = 0
		return Keyword
	case *dockerFrom && strings.EqualFold(w, "as"):
		return Keyword
	default:
		return Plain
	}
}

// exprCarry returns the stateExpr bit to carry into the next line after
// scanning fragment, preserving st's prior bit when fragment is blank or
// comment-only.
//
//go:noinline
func exprCarry(fragment string, st scanState) scanState {
	ok, decided := exprOKAfter(fragment)
	if !decided {
		return st & stateExpr
	}
	if ok {
		return stateExpr
	}
	return 0
}

// dotStartsFloat reports whether '.' at src[i] (already known to precede a
// digit) opens a fractional literal like ".5" rather than a range ("0..10",
// "..10") or tuple/semver segment ("pair.0", "0.8.0").
//
//go:noinline
func dotStartsFloat(src string, i int) bool {
	if i == 0 {
		return true
	}
	prev := src[i-1]
	return prev != '.' && !isIdentCont(prev) && prev != ')' && prev != ']' && prev != '}'
}

// startsLineWord reports whether src begins at column 0 with word followed by
// EOL or whitespace (used for Ruby =begin/=end and Perl =cut).
//
//go:noinline
func startsLineWord(src, word string) bool {
	if !strHasPrefix(src, word) {
		return false
	}
	if len(src) == len(word) {
		return true
	}
	c := src[len(word)]
	return c == ' ' || c == '\t' || c == '\r'
}

// isPerlPODOpen reports whether src opens a Perl POD documentation section at
// column 0 (=pod, =head1..=head4, =over, =item, =back, =begin, =for, =encoding).
func isPerlPODOpen(src string) bool {
	for _, kw := range []string{"=pod", "=head1", "=head2", "=head3", "=head4", "=over", "=item", "=back", "=begin", "=for", "=encoding"} {
		if startsLineWord(src, kw) {
			return true
		}
	}
	return false
}

// lineDiff scans one line of a unified, combined, or git diff/patch file,
// carrying an in-hunk bit (stateExpr) so deleted "--" lines inside a hunk
// highlight as deletions while file headers outside a hunk highlight as
// keywords.
var diffHdrPrefixes = [...]string{
	"diff ", "deleted file mode ", "dissimilarity index ",
	"index ", "Index: ", "new file mode ", "new mode ", "old mode ",
	"rename from ", "rename to ", "copy from ", "copy to ",
	"similarity index ", "Binary files ", "====", "*** ",
}

//go:noinline
func lineDiff(dst []Span, src string, st scanState, maxEmit int) ([]Span, scanState) {
	n := len(src)
	if n == 0 {
		return dst, st
	}
	clean := src
	if clean[n-1] == '\r' {
		clean = clean[:n-1]
	}
	if len(clean) == 0 {
		return dst, st
	}
	inHunk := st&stateExpr != 0
	switch clean[0] {
	case '@':
		if strHasPrefix(clean, "@@ ") || strHasPrefix(clean, "@@@ ") {
			openLen := 3
			closeMark := " @@"
			if clean[2] == '@' {
				openLen = 4
				closeMark = " @@@"
			}
			if end := strIndex(clean[openLen:], closeMark); end >= 0 {
				hdrEnd := openLen + end + len(closeMark)
				dst = emitCold(dst, 0, hdrEnd, Attribute, maxEmit)
				rest := hdrEnd
				for rest < len(clean) && isSpaceByte(clean[rest]) {
					rest++
				}
				dst = emitCold(dst, rest, n, Attribute, maxEmit)
				return dst, stateExpr
			}
			return emitCold(dst, 0, n, Attribute, maxEmit), stateExpr
		}
	case '+', '-':
		mark := "+++"
		cls := String
		side := "+++ b/"
		altSide := "+++ /dev/null"
		if clean[0] == '-' {
			mark = "---"
			cls = Operator
			side = "--- a/"
			altSide = "--- /dev/null"
		}
		isHdr := len(clean) >= 3 && clean[:3] == mark && (len(clean) == 3 || clean[3] == ' ' || clean[3] == '\t')
		if isHdr && (!inHunk || strHasPrefix(clean, side) || strHasPrefix(clean, altSide) || strIndexByte(clean, '\t') >= 0) {
			if len(clean) > 4 {
				pStart := 3
				for pStart < len(clean) && isSpaceByte(clean[pStart]) {
					pStart++
				}
				dst = emitCold(dst, pStart, n, String, maxEmit)
				return dst, 0
			}
			return emitCold(dst, 0, n, Keyword, maxEmit), 0
		}
		return emitCold(dst, 0, n, cls, maxEmit), st
	case '!':
		if len(clean) == 1 || clean[1] == ' ' {
			return emitCold(dst, 0, n, Function, maxEmit), st
		}
	case '\\':
		if strHasPrefix(clean, `\ `) {
			return emitCold(dst, 0, n, Comment, maxEmit), st
		}
	case 'G':
		if clean == "GIT binary patch" {
			return emitCold(dst, 0, n, Keyword, maxEmit), 0
		}
	case 'i':
		if strHasPrefix(clean, "index ") {
			j := 6
			for j < len(clean) && isSpaceByte(clean[j]) {
				j++
			}
			h1 := j
			for j < len(clean) && isHex(clean[j]) {
				j++
			}
			if j > h1 && j+2 <= len(clean) && clean[j] == '.' && clean[j+1] == '.' {
				dst = emitCold(dst, 0, 5, Keyword, maxEmit)
				dst = emitCold(dst, h1, j, Constant, maxEmit)
				dst = emitCold(dst, j, j+2, Punct, maxEmit)
				j += 2
				h2 := j
				for j < len(clean) && isHex(clean[j]) {
					j++
				}
				dst = emitCold(dst, h2, j, Constant, maxEmit)
				for j < len(clean) && isSpaceByte(clean[j]) {
					j++
				}
				m0 := j
				for j < len(clean) && isDigit(clean[j]) {
					j++
				}
				dst = emitCold(dst, m0, j, Number, maxEmit)
				return dst, 0
			}
			return emitCold(dst, 0, n, Keyword, maxEmit), 0
		}
	case 'd':
		if strHasPrefix(clean, "diff ") {
			dst = emitCold(dst, 0, 4, Function, maxEmit)
			j := 4
			for j < len(clean) {
				for j < len(clean) && isSpaceByte(clean[j]) {
					j++
				}
				if j >= len(clean) {
					break
				}
				if clean[j] == '-' {
					for j < len(clean) && !isSpaceByte(clean[j]) {
						j++
					}
					continue
				}
				dst = emitCold(dst, j, n, String, maxEmit)
				break
			}
			return dst, 0
		}
	default:
		for _, pfx := range diffHdrPrefixes {
			if strHasPrefix(clean, pfx) {
				return emitCold(dst, 0, n, Keyword, maxEmit), 0
			}
		}
	}
	return dst, st
}

// lineCSV tokenizes comma-separated values: quoted strings, numeric cells,
// unquoted string cells, and comma delimiters.
func lineCSV(dst []Span, src string, maxEmit int) []Span {
	n := len(src)
	i := 0
	for i < n {
		c := src[i]
		if c == '\r' {
			break
		}
		if c == ',' {
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			i++
			continue
		}
		if c == '"' {
			seg := i
			j := i + 1
			for j < n {
				if src[j] == '"' {
					if j+1 < n && src[j+1] == '"' {
						dst = emitCold(dst, seg, j, String, maxEmit)
						dst = emitCold(dst, j, j+2, Escape, maxEmit)
						j += 2
						seg = j
						continue
					}
					j++
					break
				}
				j++
			}
			dst = emitCold(dst, seg, j, String, maxEmit)
			i = j
			continue
		}
		j := i
		for j < n && src[j] != ',' && src[j] != '\r' {
			j++
		}
		a, b := i, j
		for a < b && isSpaceByte(src[a]) {
			a++
		}
		for b > a && isSpaceByte(src[b-1]) {
			b--
		}
		if a < b {
			cls := String
			k := a
			if src[k] == '-' || src[k] == '+' {
				k++
			}
			if k < b && isDigit(src[k]) {
				numEnd := scanFastNum(src, k, 0, false)
				if numEnd == b {
					cls = Number
				}
			}
			dst = emitCold(dst, a, b, cls, maxEmit)
		}
		i = j
	}
	return dst
}

// lineGitignore tokenizes .gitignore / .dockerignore / .gitattributes lines.
func lineGitignore(dst []Span, src string, maxEmit int) []Span {
	n := len(src)
	end := n
	if end > 0 && src[end-1] == '\r' {
		end--
	}
	i := 0
	for i < end && isSpaceByte(src[i]) {
		i++
	}
	if i >= end {
		return dst
	}
	if src[i] == '#' {
		return emitCold(dst, i, n, Comment, maxEmit)
	}
	for i < end {
		c := src[i]
		switch c {
		case '/':
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			i++
		case '!':
			dst = emitCold(dst, i, i+1, Operator, maxEmit)
			i++
		case '*', '?':
			dst = emitCold(dst, i, i+1, Escape, maxEmit)
			i++
		default:
			j := i + 1
			for j < end && src[j] != '/' && src[j] != '*' && src[j] != '?' {
				j++
			}
			dst = emitCold(dst, i, j, String, maxEmit)
			i = j
		}
	}
	return dst
}

// lineProperties tokenizes Java/INI .properties key = value lines, including
// dotted keys and unquoted string values.
func lineProperties(dst []Span, src string, maxEmit int) []Span {
	n := len(src)
	end := n
	if end > 0 && src[end-1] == '\r' {
		end--
	}
	i := 0
	for i < end && isSpaceByte(src[i]) {
		i++
	}
	if i >= end {
		return dst
	}
	if src[i] == '#' || src[i] == '!' {
		return emitCold(dst, i, n, Comment, maxEmit)
	}
	sep := i
	for sep < end && src[sep] != '=' && src[sep] != ':' {
		sep++
	}
	if sep >= end {
		return emitCold(dst, i, end, Key, maxEmit)
	}
	kEnd := sep
	for kEnd > i && isSpaceByte(src[kEnd-1]) {
		kEnd--
	}
	for k := i; k < kEnd; {
		if src[k] == '.' {
			dst = emitCold(dst, k, k+1, Punct, maxEmit)
			k++
			continue
		}
		s0 := k
		for k < kEnd && src[k] != '.' {
			k++
		}
		dst = emitCold(dst, s0, k, Key, maxEmit)
	}
	dst = emitCold(dst, sep, sep+1, Operator, maxEmit)
	vStart := sep + 1
	for vStart < end && isSpaceByte(src[vStart]) {
		vStart++
	}
	if vStart < end {
		dst = emitCold(dst, vStart, end, String, maxEmit)
	}
	return dst
}

// lineHTTPOrHurl handles HTTP request lines (METHOD URL HTTP/ver), HTTP
// header lines, and Hurl section headers like [Asserts].
func lineHTTPOrHurl(l *Language, dst []Span, src string, first, maxEmit int) ([]Span, bool) {
	n := len(src)
	end := n
	if end > 0 && src[end-1] == '\r' {
		end--
	}
	if first >= end {
		return dst, false
	}
	if src[first] == '[' && l == hurlLang {
		if closeAt := strIndexByte(src[first+1:end], ']'); closeAt >= 0 {
			dst = emitCold(dst, first, first+1+closeAt+1, Key, maxEmit)
			return dst, true
		}
	}
	// Request line: METHOD http(s)://... [HTTP/1.1]
	if isASCIILetter(src[first]) {
		mEnd := first
		for mEnd < end && src[mEnd] >= 'A' && src[mEnd] <= 'Z' {
			mEnd++
		}
		if mEnd > first && mEnd < end && isSpaceByte(src[mEnd]) {
			w := src[first:mEnd]
			if isHTTPMethod(w) {
				uStart := mEnd
				for uStart < end && isSpaceByte(src[uStart]) {
					uStart++
				}
				uEnd := uStart
				for uEnd < end && !isSpaceByte(src[uEnd]) {
					uEnd++
				}
				mCls := Function
				if l == hurlLang {
					mCls = Type
				}
				dst = emitCold(dst, first, mEnd, mCls, maxEmit)
				if uStart < uEnd {
					dst = emitCold(dst, uStart, uEnd, String, maxEmit)
				}
				vStart := uEnd
				for vStart < end && isSpaceByte(src[vStart]) {
					vStart++
				}
				if vStart < end {
					dst = emitCold(dst, vStart, end, Constant, maxEmit)
				}
				return dst, true
			}
			if l == hurlLang && w == "HTTP" {
				dst = emitCold(dst, first, mEnd, String, maxEmit)
				vStart := mEnd
				for vStart < end && isSpaceByte(src[vStart]) {
					vStart++
				}
				if vStart < end && isDigit(src[vStart]) {
					vEnd := vStart
					for vEnd < end && isDigit(src[vEnd]) {
						vEnd++
					}
					dst = emitCold(dst, vStart, vEnd, Number, maxEmit)
				}
				return dst, true
			}
		}
	}
	// HTTP header line: Name: Value
	if l == httpLang && isASCIILetter(src[first]) {
		cAt := first
		for cAt < end && (isIdentCont(src[cAt]) || src[cAt] == '-') {
			cAt++
		}
		if cAt < end && src[cAt] == ':' {
			dst = emitCold(dst, first, cAt, Constant, maxEmit)
			dst = emitCold(dst, cAt, cAt+1, Punct, maxEmit)
			return dst, true
		}
	}
	return dst, false
}

// classify names an identifier.
//
//go:noinline
func (l *Language) classify(p *prepared, src string, start, end, first int, braceDepth uint8, lookedUp bool) Class {
	word := src[start:end]
	if l == phpLang {
		if cls, ok := classifyPHPWord(src, start, end); ok {
			return cls
		}
	}
	if p.lits&litJava != 0 && javaImportPkgPrefix(src, first, start) {
		if class, ok := p.lookupWord(word); ok && class == Keyword {
			return class
		}
		return Plain
	}
	if !lookedUp {
		switch p.lookupPre {
		case prePsLookup:
			if cls := classifyPowerShellPre(src, start, end); cls != Plain {
				return cls
			}
		case preGNLookup:
			if gnCallable(word) {
				j := end
				for j < len(src) && (src[j] == ' ' || src[j] == '\t') {
					j++
				}
				if j < len(src) && src[j] == '(' {
					return Function
				}
			}
		}
		if p.has(pfPlainHooks) {
			if p.has(pfCtxRule) {
				if class, ok := p.lookupWordCtx(word); ok {
					if class == ctxSentinel {
						if cls, matched := ctxClass(p, src, start, end, first); matched {
							return cls
						}
					} else {
						return class
					}
				}
			} else if class, ok := p.lookupWord(word); ok {
				return class
			}
		} else if p.has(pfCtxRule) {
			if class, ok := p.lookupWordCtx(word); ok {
				if class == ctxSentinel {
					if cls, matched := ctxClass(p, src, start, end, first); matched {
						return cls
					}
				} else {
					return class
				}
			}
		} else if class, ok := p.lookupWord(word); ok {
			if p.has(pfIsLisp) && class == Builtin {
				// Core Lisp/Clojure procedures are Builtin only in call-head position;
				// parameters and data names that share a procedure spelling stay Plain.
				if start > 0 && src[start-1] == '(' && (start < 2 || src[start-2] != '(') {
					return Builtin
				}
			} else {
				return class
			}
		}
	}
	if p.lits&litJava != 0 {
		if javaTypeChain(src, start) {
			return Type
		}
		if start > 0 && isSpaceByte(src[start-1]) && prevWordIs(src, start, "new") {
			return Type
		}
	}
	if p.has(pfCWideStr) && len(word) > 2 && word[len(word)-2] == '_' && word[len(word)-1] == 't' {
		return Type
	}
	if l == haskellLang && haskellFuncHead(src, start, end, first) {
		return Function
	}
	if l == objcLang {
		if objcPropertyDeclName(src, start, end) {
			return Property
		}
		if end < len(src) && src[end] == ':' && (end+1 >= len(src) || src[end+1] != ':') &&
			!prevWordIs(src, start, "case") && !prevWordIs(src, start, "default") &&
			!prevWordIs(src, start, "goto") {
			return Function
		}
		if start > 0 && src[start-1] == '(' && isObjCMemoryAttr(word) {
			return Keyword
		}
	}
	switch p.lookupPost {
	case postForth:
		return classifyForth(word)
	case postErlang:
		return classifyErlang(src, start, end, first)
	case postPromQL:
		return classifyPromQL(src, start, end)
	}
	if !p.has(pfHints) {
		if p.fbHook == fbNone && (start == 0 || (src[start-1] != '.' && (start < 2 || src[start-1] != '>' || src[start-2] != '-'))) {
			return Plain
		}
		return classifyLangFallback(p, l, src, start, end, first)
	}
	// Declaration keywords, unlike capitalization, identify a type name even
	// when it is lowercase, a single letter, or followed by constructor parens.
	if start > 0 && isSpaceByte(src[start-1]) && precededByTypeDecl(l, p, src, start) {
		return Type
	}
	switch p.preHook {
	case preHookNone:
		if word[0] >= 'A' && word[0] <= 'Z' {
			if cls := classifyLangPreCall(p, l, src, start, end, first); cls != Plain {
				return cls
			}
		}
	case preCField:
		if word[0] >= 'A' && word[0] <= 'Z' {
			if cls := classifyLangPreCall(p, l, src, start, end, first); cls != Plain {
				return cls
			}
		} else if cFieldDeclName(src, start, end) {
			return Property
		}
	default:
		if cls := classifyLangPreCall(p, l, src, start, end, first); cls != Plain {
			return cls
		}
	}
	// In Lisp / Clojure S-expressions, parenthesized arguments like
	// `(add x (mul y z))` are never C-style calls on `x`.
	if !p.has(pfIsLisp) && end < len(src) {
		// Fast check on src[end]: skip the call-lookahead loop for the common
		// trailing delimiters ('.', ',', ')', ';', '=', '{', '}', etc.).
		isCall := false
		switch next := src[end]; next {
		case '(':
			isCall = true
		case ' ', '\t':
			if !p.has(pfNoSpaceCall) && (!p.has(pfPreproc) || !prevWordIs(src, start, "define")) {
				for i := end + 1; i < len(src); i++ {
					if src[i] == ' ' || src[i] == '\t' {
						continue
					}
					isCall = src[i] == '('
					break
				}
			}
		case '?':
			if p.lits&litJS != 0 && end+2 < len(src) && src[end+1] == '.' && src[end+2] == '(' {
				isCall = true
			}
		case ':':
			if p.lits&litRust != 0 && end+2 < len(src) && src[end+1] == ':' && src[end+2] == '<' {
				if after := skipGenericArgs(src, end+2); after > 0 {
					for after < len(src) && isSpaceByte(src[after]) {
						after++
					}
					if after < len(src) && src[after] == '(' {
						isCall = true
					}
				}
			}
		case '<':
			if after := skipGenericArgs(src, end); after > 0 {
				for after < len(src) && isSpaceByte(src[after]) {
					after++
				}
				if after < len(src) && src[after] == '(' {
					isCall = true
				}
			}
		case '[':
			if end+1 < len(src) && (isIdentStart(src[end+1]) || src[end+1] == '*' || src[end+1] == '[') {
				if after := skipGenericArgs(src, end); after > 0 {
					for after < len(src) && isSpaceByte(src[after]) {
						after++
					}
					if after < len(src) && src[after] == '(' {
						isCall = true
					}
				}
			}
		}
		if isCall {
			return Function
		}
	}
	// Single-letter C++ template parameters: a type parameter in type position
	// stays Type (T), while a non-type value parameter used in an expression
	// (such as "% N") is a Constant.
	if (l == cppLang || l == cudaLang) && end-start == 1 && word[0] >= 'A' && word[0] <= 'Z' {
		if cppSingleTypePosition(src, start, end) {
			return Type
		}
		return Constant
	}
	// C# generic type parameters (single capital like T, or T-prefixed like TKey/T1).
	if p.has(pfCsGenerics) && word[0] >= 'A' && word[0] <= 'Z' {
		if end-start == 1 || (word[0] == 'T' && ((word[1] >= 'A' && word[1] <= 'Z') || (word[1] >= '0' && word[1] <= '9'))) {
			return Type
		}
	}
	// Lowercase identifiers cannot be shouted constants or capitalized types.
	if end-start < 2 || (word[0] >= 'a' && word[0] <= 'z') {
		if p.fbHook == fbNone && (start == 0 || (src[start-1] != '.' && (start < 2 || src[start-1] != '>' || src[start-2] != '-'))) {
			return Plain
		}
		return classifyLangFallback(p, l, src, start, end, first)
	}
	// Fast path for PascalCase types (e.g. ResponseWriter, Request): an ASCII
	// capital followed by an ASCII lowercase letter cannot be a shouted constant.
	if word[0] >= 'A' && word[0] <= 'Z' && word[1] >= 'a' && word[1] <= 'z' {
		if start > 0 && src[start-1] == '.' && p.lits&litJava == 0 && !isDotType(l, p, src, start, end, first, braceDepth) {
			return classifyPostDot(p, l, src, start, end)
		}
		return Type
	}
	// A constant is shouted: at least one ASCII uppercase letter, no lowercase
	// or non-ASCII bytes (so "__", "_1" and non-ASCII lowercase names stay Plain).
	shouted := true
	hasUpper := false
	for i := 0; i < len(word); i++ {
		c := word[i]
		if c >= 'A' && c <= 'Z' {
			hasUpper = true
		} else if (c >= 'a' && c <= 'z') || c >= 0x80 {
			shouted = false
			break
		}
	}
	if shouted && hasUpper {
		if word[0] == '_' && (l == cLang || l == cppLang || l == objcLang || l == cudaLang || l == glslLang || l == hlslLang) {
			return Plain
		}
		return Constant
	}
	// A type starts with a capital. After a dot (e.g. m.Width vs http.Request),
	// treat it as a type only when the surrounding syntax indicates a type or
	// composite literal, not an exported field access. Java dotted member
	// chains ending in a capitalized class name (java.util.List) are types.
	if word[0] >= 'A' && word[0] <= 'Z' {
		if start > 0 && src[start-1] == '.' && p.lits&litJava == 0 && !isDotType(l, p, src, start, end, first, braceDepth) {
			return classifyPostDot(p, l, src, start, end)
		}
		return Type
	}
	if p.fbHook == fbNone && (start == 0 || (src[start-1] != '.' && (start < 2 || src[start-1] != '>' || src[start-2] != '-'))) {
		return Plain
	}
	return classifyLangFallback(p, l, src, start, end, first)
}

// precededByTypeDecl reports whether the token immediately preceding start is a
// type-declaration keyword (class, struct, record, enum, trait, interface,
// type, union), so declarations like `class name():`, `struct point;`, or
// `type result = ...` classify the declared name as Type.
//
//go:noinline
func precededByTypeDecl(l *Language, p *prepared, src string, start int) bool {
	k := start
	for k > 0 && isSpaceByte(src[k-1]) {
		k--
	}
	if k == start || k == 0 || !identContTable[src[k-1]] {
		return false
	}
	wEnd := k
	for k > 0 && identContTable[src[k-1]] {
		k--
	}
	wLen := wEnd - k
	if wLen < 4 || wLen > 9 {
		return false
	}
	decl := src[k:wEnd]
	var buf [9]byte
	key := decl
	if p.has(pfNoCase) {
		for i := range wLen {
			buf[i] = lowerASCII(decl[i])
		}
		key = string(buf[:wLen])
	}
	if !isDeclKeyword(key) && (l != haskellLang || decl != "default") {
		return false
	}
	objcDirective := k > 0 && src[k-1] == '@' && l == objcLang
	// A member name or escaped/raw identifier can end in a keyword's spelling,
	// but is not a standalone declaration keyword. Objective-C @class and
	// @interface, plus Java @interface, are declaration forms whose sigil is
	// part of the keyword itself.
	before := k
	for before > 0 && isSpaceByte(src[before-1]) {
		before--
	}
	if before > 0 && src[before-1] == '.' ||
		before > 1 && src[before-1] == ':' && src[before-2] == ':' {
		return false
	}
	if k > 0 {
		switch src[k-1] {
		case '#':
			return false
		case '@':
			if !objcDirective && (l != javaLang || !matchesDeclKeyword(p, decl, "interface")) {
				return false
			}
		}
	}
	// Python's `type` is a soft declaration keyword listed as a built-in
	// type. Every other prefix must actually be a keyword in this language,
	// not an ordinary command name such as Ruby's `type result`.
	if decl == "type" && l == pythonLang {
		return true
	}
	// Objective-C directives are recognized by the @-prefixed scanner rather
	// than the bare-word table.
	if class, ok := p.lookupWord(decl); (!ok || class != Keyword) && !objcDirective {
		return false
	}
	return true
}

func isDotTypeKeyword(word string) bool {
	switch word {
	case "type", "extends", "implements", "new", "as", "is", "chan", "interface", "of":
		return true
	}
	return false
}

func isSwitchDefaultStmt(word string) bool {
	switch word {
	case "break", "return", "throw", "continue", "const", "let", "var", "if",
		"for", "while", "switch", "try", "case":
		return true
	}
	return false
}

func isHTTPMethod(word string) bool {
	switch word {
	case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "TRACE", "CONNECT":
		return true
	}
	return false
}

func isDeclKeyword(word string) bool {
	switch word {
	case "class", "data", "newtype", "namespace", "struct", "record", "enum",
		"trait", "type", "interface", "union":
		return true
	}
	return false
}

// matchesDeclKeyword compares a declaration keyword using the language's case
// sensitivity without allocating a folded copy.
func matchesDeclKeyword(p *prepared, word, want string) bool {
	if p.has(pfNoCase) {
		return foldAt(word, 0, want)
	}
	return word == want
}

// skipGenericArgs steps over a single-line balanced <...> or [...] generic
// parameter list starting at src[open] (capped at 96 bytes), returning the
// byte offset just past the closing delimiter or 0 if not balanced or if it
// contains expression-only binary operators (protecting "a < b && c > (d)").
// Inside <...>, Rust '+' trait bounds (FnOnce() + Send) and balanced TypeScript
// object constraints ({ id: number }) are allowed.
//
//go:noinline
func skipGenericArgs(src string, open int) int {
	openCh := src[open]
	closeCh := byte('>')
	if openCh == '[' {
		closeCh = ']'
	}
	depth := 0
	braces := 0
	limit := min(len(src), open+96)
	for k := open; k < limit; k++ {
		c := src[k]
		if openCh == '<' && c == '=' && k+1 < limit && src[k+1] == '>' {
			// Skip function-type arrow "=>" inside generic args.
			k++
			continue
		}
		switch c {
		case openCh:
			depth++
		case closeCh:
			depth--
			if depth == 0 {
				if braces != 0 {
					return 0
				}
				return k + 1
			}
		case '{':
			if openCh != '<' {
				return 0
			}
			braces++
		case '}':
			if braces == 0 {
				return 0
			}
			braces--
		case ';':
			if braces == 0 {
				return 0
			}
		case '\n', '\r':
			return 0
		case '+':
			if openCh != '<' {
				return 0
			}
		case '|', '&', '=':
			if k+1 < limit && src[k+1] == c {
				return 0
			}
		case '!':
			if k+1 < limit && src[k+1] == '=' {
				return 0
			}
		case '/':
			return 0
		}
	}
	return 0
}

// isDotType reports whether a capitalized identifier after '.' (such as
// http.ResponseWriter or pkg.Type{}) appears in type or composite-literal
// position rather than a field access (such as m.Width or f.Count).
//
//go:noinline
func isDotType(l *Language, p *prepared, src string, start, end, first int, braceDepth uint8) bool {
	chain := start
	for chain > 0 && src[chain-1] == '.' {
		// Variadic parameter "...pkg.Type" is always a type.
		if chain >= 3 && src[chain-2] == '.' && src[chain-3] == '.' {
			return true
		}
		k := chain - 1
		for k > 0 && identContTable[src[k-1]] {
			k--
		}
		if k == chain-1 {
			// Nothing immediately before '.' (e.g. "foo().Bar") is a field.
			return false
		}
		chain = k
	}
	// Followed by '{' (composite literal pkg.Type{}) or '<' (generic React.FC<Props>).
	// Requiring no space keeps "if m.Flag {" and "m.Count < 1" from looking like types.
	if end < len(src) && (src[end] == '{' || src[end] == '<') {
		return true
	}
	// Immediately preceded (no space) by pointer/slice/map type syntax, but NOT
	// multiplication (`r.Width*r.Height`, `2*m.Width`, `fn()*m.Width`).
	if chain > 0 && (src[chain-1] == ']' ||
		(src[chain-1] == '*' && (chain < 2 || (!isIdentCont(src[chain-2]) && src[chain-2] != ')')))) {
		return true
	}
	// Standalone indented Go embedded type inside a struct or interface
	// (e.g. "\tsync.Mutex" or "\thttp.Handler // comment" or with struct tag).
	if l.literals&litGo != 0 && chain == first && first > 0 {
		k := end
		for k < len(src) && isSpaceByte(src[k]) {
			k++
		}
		if k == len(src) || src[k] == '\r' || src[k] == '`' ||
			(k+1 < len(src) && src[k] == '/' && (src[k+1] == '/' || src[k+1] == '*')) {
			return true
		}
	}
	prevEnd := chain
	for prevEnd > 0 && isSpaceByte(src[prevEnd-1]) {
		prevEnd--
	}
	if prevEnd == 0 {
		return false
	}
	prevCh := src[prevEnd-1]
	switch prevCh {
	case ')':
		// Only Go places a return type directly after ")": `func f() http.Handler`.
		return l.literals&litGo != 0
	case ':':
		if l.literals&litGo == 0 && l != javascriptLang {
			if l.keySep == ':' {
				// Inside a TS object literal `{ field: m.Width }` at braceDepth > 0,
				// ':' introduces a value unless the line declares a TS type/interface.
				if l.literals&litJS != 0 && braceDepth > 0 {
					return lineStartsWithTypeDecl(src, first)
				}
				return true
			}
			// Colon type annotations in Python, Mojo, GDScript, Swift, Kotlin,
			// Scala, Rust, Gleam, Odin, WGSL, and Luau
			// (e.g. `def f(x: typing.Optional):`, `let u: Foundation.URL`).
			if (l == pythonLang || l == mojoLang || l == gdscriptLang || l == swiftLang || l == kotlinLang ||
				l == scalaLang || l == rustLang || l == gleamLang || l == odinLang || l == wgslLang || l == luauLang) &&
				((l != pythonLang && l != mojoLang && l != gdscriptLang) || braceDepth == 0) {
				return true
			}
		}
		return false
	case '(':
		// Go type assertion: x.(io.Reader).
		if prevEnd >= 2 && src[prevEnd-2] == '.' {
			return true
		}
		return inTypeList(src, prevEnd-1, false)
	case ',', '[':
		// Multi-return tuple (pkg.Type, error) / (int, pkg.Type), func(pkg.T),
		// map[pkg.K]V, generic type argument list Foo[pkg.A, pkg.B], or
		// PowerShell type brackets [System.Collections.Generic.List[string]].
		return inTypeList(src, prevEnd-1, l == powershellLang)
	case '-':
		// Go directional channel: chan<- io.Reader.
		if prevEnd >= 2 && src[prevEnd-2] == '<' {
			k := prevEnd - 2
			for k > 0 && isSpaceByte(src[k-1]) {
				k--
			}
			if k >= 4 && src[k-4:k] == "chan" && (k == 4 || !isIdentCont(src[k-5])) {
				return true
			}
		}
		return false
	case '=':
		// Type alias: type Alias = io.Reader, type Alias[T any] = pkg.Type,
		// or TS type Alias<T> = React.ReactNode.
		if prevEnd < 2 || (src[prevEnd-2] != '=' && src[prevEnd-2] != ':' && src[prevEnd-2] != '!' && src[prevEnd-2] != '<' && src[prevEnd-2] != '>') {
			k := prevEnd - 1
			for k > 0 && isSpaceByte(src[k-1]) {
				k--
			}
			// Skip optional generic parameter list [T any] or <T>.
			if k > 0 && (src[k-1] == ']' || src[k-1] == '>') {
				closeCh := src[k-1]
				openCh := byte('[')
				if closeCh == '>' {
					openCh = '<'
				}
				depth := 1
				k--
				for k > 0 && depth > 0 {
					k--
					switch src[k] {
					case closeCh:
						depth++
					case openCh:
						depth--
					}
				}
			}
			for k > 0 && isIdentCont(src[k-1]) {
				k--
			}
			for k > 0 && isSpaceByte(src[k-1]) {
				k--
			}
			if k >= 4 && src[k-4:k] == "type" && (k == 4 || !isIdentCont(src[k-5])) {
				return true
			}
		}
		return false
	}
	if identContTable[prevCh] && prevEnd < chain {
		prevStart := prevEnd
		for prevStart > 0 && identContTable[src[prevStart-1]] {
			prevStart--
		}
		prevWord := src[prevStart:prevEnd]
		if len(prevWord) <= 31 && p.wordLenMask[prevWord[0]&63]&wordLenBit(len(prevWord)) != 0 {
			if cls, ok := p.lookupWord(prevWord); ok && cls == Keyword {
				return isDotTypeKeyword(prevWord)
			}
		}
		// A non-keyword identifier followed by whitespace before pkg.Type
		// is a Go/C-family parameter, field or var declaration (e.g.
		// "w http.ResponseWriter"), not a space-delimited call like Ruby "puts user.Name".
		return l.literals&litGo != 0 || l == cLang || l == cppLang || l == javaLang ||
			l == csharpLang || l == dartLang || l == objcLang || l == cudaLang ||
			l == glslLang || l == hlslLang
	}
	return false
}

// lineStartsWithTypeDecl reports whether the line's first keyword (after optional
// `export` / `declare`) is `type` or `interface`.
//
//go:noinline
func lineStartsWithTypeDecl(src string, first int) bool {
	k := first
	n := len(src)
	for range 3 {
		for k < n && isSpaceByte(src[k]) {
			k++
		}
		if k >= n || !isIdentStart(src[k]) {
			return false
		}
		wEnd := scanIdent(src, k, false, 0)
		switch src[k:wEnd] {
		case "type", "interface":
			return true
		case "export", "declare":
			k = wEnd
			continue
		default:
			return false
		}
	}
	return false
}

// inTypeList reports whether position pos sits inside a Go return type tuple
// `func(...) (T1, T2)`, a Go function type `func(T1, T2)`, a type assertion
// `x.(T)`, a map key `map[T]V`, or a capitalized generic list `Set[T1, T2]`.
//
//go:noinline
func inTypeList(src string, pos int, bareBracket bool) bool {
	depth := 0
	for k := pos; k >= 0; k-- {
		switch src[k] {
		case ')', ']':
			depth++
		case '(':
			if depth > 0 {
				depth--
				continue
			}
			if k > 0 && src[k-1] == '.' {
				return true
			}
			j := k
			for j > 0 && isSpaceByte(src[j-1]) {
				j--
			}
			// Return list right after a `func(...)` parameter list ") (T1, T2)",
			// avoiding false positives on curried calls `fn(a)(x.Field)`.
			if j > 0 && src[j-1] == ')' {
				return hasWordBefore(src[:j], "func")
			}
			// Go function type `func(http.ResponseWriter, *http.Request)`.
			if j >= 4 && src[j-4:j] == "func" && (j == 4 || !isIdentCont(src[j-5])) {
				return true
			}
			return false
		case '[':
			if depth > 0 {
				depth--
				continue
			}
			if bareBracket {
				return true
			}
			j := k
			for j > 0 && isSpaceByte(src[j-1]) {
				j--
			}
			if j == 0 || !isIdentCont(src[j-1]) {
				return false
			}
			s := j
			for s > 0 && isIdentCont(src[s-1]) {
				s--
			}
			// Go map key type `map[pkg.Key]V`.
			if src[s:j] == "map" {
				return true
			}
			// Capitalized generic type argument Set[pkg.Type], excluding dotted
			// field subscripts such as m.Items[cfg.Index].
			if s > 0 && src[s-1] == '.' {
				return false
			}
			return src[s] >= 'A' && src[s] <= 'Z'
		}
	}
	return false
}

// hasWordBefore reports whether word appears as a standalone identifier in s.
func hasWordBefore(s, word string) bool {
	idx := strIndex(s, word)
	for idx >= 0 {
		beforeOK := idx == 0 || !isIdentCont(s[idx-1])
		after := idx + len(word)
		afterOK := after == len(s) || !isIdentCont(s[after])
		if beforeOK && afterOK {
			return true
		}
		next := strIndex(s[after:], word)
		if next < 0 {
			return false
		}
		idx = after + next
	}
	return false
}

// keyFollows reports whether the next non-space byte is sep and does not open a
// doubled separator or URL scheme ("://"), so "a::b" and "https://x" stay plain.
//
//go:noinline
func keyFollows(src string, from int, sep byte) bool {
	n := len(src)
	for i := from; i < n; i++ {
		if src[i] == ' ' || src[i] == '\t' {
			continue
		}
		if src[i] != sep {
			return false
		}
		if i+1 < n && src[i+1] == sep {
			return false
		}
		if sep == ':' && i+2 < n && src[i+1] == '/' && src[i+2] == '/' {
			return false
		}
		return true
	}
	return false
}

// keyFollowsSep extends keyFollows for YAML (requiring space/EOL after ':')
// and JS/TS optional properties (`name?: string`).
//
//go:noinline
func keyFollowsSep(src string, from int, sep byte, lits literalFlags) bool {
	if lits&litYAML != 0 && sep == ':' {
		return keyFollowsYAML(src, from)
	}
	n := len(src)
	for i := from; i < n; i++ {
		if src[i] == ' ' || src[i] == '\t' {
			continue
		}
		if src[i] == sep {
			if i+1 < n && src[i+1] == sep {
				return false
			}
			if sep == ':' && i+2 < n && src[i+1] == '/' && src[i+2] == '/' {
				return false
			}
			return true
		}
		if lits&litJS != 0 && sep == ':' && src[i] == '?' && i+1 < n && src[i+1] == ':' {
			return true
		}
		return false
	}
	return false
}

// keyFollowsYAML reports whether ':' follows from and is terminated by
// whitespace, CR, or EOL (the YAML mapping-key rule, keeping https://... and
// 12:30:00 from turning into keys).
//
//go:noinline
func keyFollowsYAML(src string, from int) bool {
	n := len(src)
	for i := from; i < n; i++ {
		switch src[i] {
		case ' ', '\t':
			continue
		case ':':
			return i+1 >= n || isSpaceByte(src[i+1]) || src[i+1] == '\r'
		case '\r', ',', ']', '}', '[', '{', '#', '=', '&', '*', '!':
			return false
		}
	}
	return false
}

// yamlScalarCont reports whether src[i] continues an unquoted YAML plain scalar
// value (which may contain spaces) without entering a flow delimiter, comment,
// or mapping ': ' separator.
func yamlScalarCont(src string, i int) bool {
	c := src[i]
	if c == '\r' || c == ',' || c == ']' || c == '}' || c == '#' {
		return false
	}
	if c == ':' {
		return i+1 < len(src) && !isSpaceByte(src[i+1]) && src[i+1] != '\r'
	}
	if isSpaceByte(c) {
		j := i
		for j < len(src) && isSpaceByte(src[j]) {
			j++
		}
		if j >= len(src) || src[j] == '\r' || src[j] == '#' ||
			src[j] == ',' || src[j] == ']' || src[j] == '}' || src[j] == '[' || src[j] == '{' {
			return false
		}
		if src[j] == ':' && (j+1 >= len(src) || isSpaceByte(src[j+1]) || src[j+1] == '\r') {
			return false
		}
		return true
	}
	return true
}

//go:noinline
func scanYAMLScalarTail(src string, i int) int {
	n := len(src)
	for i < n && yamlScalarCont(src, i) {
		i++
	}
	return i
}

// isRSTAdornment reports whether src[i:] (ignoring trailing spaces/CR) is a
// reStructuredText heading underline of 3+ repeated adornment characters.
//
//go:noinline
func isRSTAdornment(src string, i int) bool {
	end := len(src)
	for end > i && (isSpaceByte(src[end-1]) || src[end-1] == '\r') {
		end--
	}
	if end-i < 3 {
		return false
	}
	c := src[i]
	for k := i + 1; k < end; k++ {
		if src[k] != c {
			return false
		}
	}
	return true
}

// isSwitchDefault reports whether a JS/TS "default" keyword followed by ':' is
// a switch default label rather than an object property key (`{ default: 1 }`).
//
//go:noinline
func isSwitchDefault(src string, start, end, first int, braceDepth uint8) bool {
	n := len(src)
	k := end
	for k < n && isSpaceByte(src[k]) {
		k++
	}
	if k >= n || src[k] != ':' {
		return true
	}
	// Check preceding context on the same line: `{ default: ... }` (without
	// `switch` before `{`) and `{ a: 1, default: ... }` are object keys, while
	// `case 1: x(); default: y();` and `switch (x) { default: ... }` are labels.
	if start > first {
		p := start - 1
		for p >= first && isSpaceByte(src[p]) {
			p--
		}
		if p >= first {
			switch src[p] {
			case ',':
				return false
			case '{':
				return hasWordBefore(src[:p], "switch")
			case ';':
				return true
			}
		}
	}
	k++
	for k < n && isSpaceByte(src[k]) {
		k++
	}
	if k >= n || src[k] == '\r' {
		return true
	}
	if src[k] == '/' && k+1 < n && (src[k+1] == '/' || src[k+1] == '*') {
		return true
	}
	if src[k] == '{' {
		// `{ default: { a: 1 } }` or `default: { a: 1 },` is an object property;
		// `default: {` or `default: { break; }` is a switch case block.
		if braceDepth > 0 && !hasWordBefore(src[:start], "switch") {
			return false
		}
		if close := scanInterpClose(src, k+1, n, '{', '}', true, true); close >= 0 {
			after := close + 1
			for after < n && isSpaceByte(src[after]) {
				after++
			}
			if after < n && (src[after] == ',' || src[after] == '}') {
				return false
			}
			if strIndexByte(src[k+1:close], ':') >= 0 && strIndexByte(src[k+1:close], ';') < 0 {
				return false
			}
		}
		return true
	}
	if isIdentStart(src[k]) {
		wEnd := scanIdent(src, k, false, 0)
		if isSwitchDefaultStmt(src[k:wEnd]) {
			return true
		}
		// Standalone `default: foo();` or `default: x = 1;` at line start.
		if start == first {
			tail := n
			for tail > wEnd && (isSpaceByte(src[tail-1]) || src[tail-1] == '\r') {
				tail--
			}
			if tail > wEnd && src[tail-1] == ';' {
				if strIndexByte(src[wEnd:tail], '(') >= 0 || strIndexByte(src[wEnd:tail], '=') >= 0 {
					return true
				}
			}
		}
	}
	return false
}

// keyFollowsCSS reports whether the identifier ending at from is a CSS property
// name rather than a selector before a pseudo-class (such as "a:hover {" or
// "li:first-child,"). A property has whitespace or EOL after ':' or terminates
// with ';' or '}' before any selector '{'.
//
//go:noinline
func keyFollowsCSS(src string, from int) bool {
	n := len(src)
	i := from
	for i < n && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	if i >= n || src[i] != ':' || (i+1 < n && src[i+1] == ':') {
		return false
	}
	// Reject URL schemes inside unquoted url(https://...) values.
	if i+2 < n && src[i+1] == '/' && src[i+2] == '/' {
		return false
	}
	if i+1 == n || isSpaceByte(src[i+1]) || src[i+1] == '\r' {
		return true
	}
	for k := i + 1; k < n; k++ {
		if src[k] == ';' || src[k] == '}' {
			return true
		}
		if src[k] == '{' {
			return false
		}
	}
	return false
}

// scanHexColor scans a CSS #RGB, #RGBA, #RRGGBB or #RRGGBBAA color literal at
// src[i], returning its end offset or 0 when it is a selector ID like #header.
func scanHexColor(src string, i int) int {
	n := len(src)
	k := i + 1
	for k < n && isHex(src[k]) {
		k++
	}
	d := k - (i + 1)
	if (d == 3 || d == 4 || d == 6 || d == 8) && (k == n || !isIdentCont(src[k]) && src[k] != '-') {
		return k
	}
	return 0
}

// scanMarkdownCode scans a single-line CommonMark inline code span starting at
// src[i] (`code`, “a ` b“, ```code```), returning its end offset or 0 if
// unclosed on this line.
//
//go:noinline
func scanMarkdownCode(src string, i int) int {
	n := len(src)
	run := 0
	for i+run < n && src[i+run] == '`' {
		run++
	}
	for k := i + run; k < n; {
		if src[k] != '`' {
			k++
			continue
		}
		m := 0
		for k+m < n && src[k+m] == '`' {
			m++
		}
		if m == run {
			return k + m
		}
		k += m
	}
	return 0
}

// scanMarkdownEmph scans a single-line *italic*, **bold**, ***bold italic***,
// _italic_, __bold__, or ___bold italic___ span starting at src[i] without
// breaking snake_case identifiers, bullet lists ("* item"), inline code spans
// (`a*b`), or multiplication ("2 * 3" / "a*b*c").
//
//go:noinline
func scanMarkdownEmph(src string, i int) int {
	n := len(src)
	c := src[i]
	if i > 0 && isIdentCont(src[i-1]) {
		return 0
	}
	run := 1
	for run < 3 && i+run < n && src[i+run] == c {
		run++
	}
	body := i + run
	if body >= n || isSpaceByte(src[body]) || src[body] == c {
		return 0
	}
	for k := body; k+run <= n; k++ {
		if src[k] == '`' {
			if end := scanMarkdownCode(src, k); end > 0 {
				k = end - 1
				continue
			}
		}
		if src[k] != c {
			continue
		}
		m := 1
		for k+m < n && src[k+m] == c {
			m++
		}
		if m < run {
			k += m - 1
			continue
		}
		if k == body || isSpaceByte(src[k-1]) {
			k += m - 1
			continue
		}
		end := k + run
		if c == '_' && end < n && isIdentCont(src[end]) {
			k += m - 1
			continue
		}
		return end
	}
	return 0
}

// isDocBlock reports whether a block comment documents its subject: a doubled
// star or bang after "/*", or "|" after "{-" (Haskell/Elm), and not the empty
// comment itself.
func isDocBlock(src, open, close string) bool {
	if len(src) <= len(open) {
		return false
	}
	c := src[len(open)]
	switch {
	case c == '*' || c == '!':
	case c == '|' && open == "{-":
	default:
		return false
	}
	return !strHasPrefix(src[len(open):], close)
}

// docMarkerAt reports whether one of the doc-comment markers starts at i,
// rejecting decorative "////" banners so they stay ordinary Comment spans.
func docMarkerAt(src string, i int, markers [2]string) bool {
	for _, m := range markers {
		if m == "" {
			continue
		}
		if len(src)-i >= len(m) && src[i:i+len(m)] == m {
			if m == "///" && i+3 < len(src) && src[i+3] == '/' {
				continue
			}
			return true
		}
	}
	return false
}

// yamlBlockMinIndent computes the minimum body indentation for a YAML block
// scalar whose '|' / '>' indicator sits at i on a line whose first non-space
// byte is at first. Handles sequence-item mappings ("- key: |") and explicit
// indentation indicators ("|2", ">-4").
func yamlBlockMinIndent(src string, first, i int) int {
	base := first
	if first < i && src[first] == '-' {
		k := first + 1
		for k < i && isSpaceByte(src[k]) {
			k++
		}
		if k < i && src[k] != '|' && src[k] != '>' {
			base = k
		}
	}
	step := 1
	for k := i + 1; k < len(src) && k <= i+2; k++ {
		if src[k] >= '1' && src[k] <= '9' {
			step = int(src[k] - '0')
			break
		}
	}
	return min(base+step, 63)
}

// scanTOMLSection highlights a TOML [section] or [[array.of.tables]] header at
// src[i], returning the end offset past the closing bracket(s) when valid.
//
//go:noinline
func scanTOMLSection(dst *[]Span, src string, i int) (int, bool) {
	n := len(src)
	dbl := i+1 < n && src[i+1] == '['
	openEnd := i + 1
	if dbl {
		openEnd++
	}
	closeAt := -1
	for k := openEnd; k < n; k++ {
		c := src[k]
		if c == '"' || c == '\'' {
			esc := byte(0)
			if c == '"' {
				esc = '\\'
			}
			if end := findQuoteClose(src, k+1, n, c, esc); end >= 0 {
				k = end
				continue
			}
			return 0, false
		}
		if c == ',' || c == '#' {
			return 0, false
		}
		if c == ']' {
			if dbl {
				if k+1 < n && src[k+1] == ']' {
					closeAt = k
					break
				}
				return 0, false
			}
			closeAt = k
			break
		}
	}
	if closeAt <= openEnd {
		return 0, false
	}
	closeEnd := closeAt + 1
	if dbl {
		closeEnd++
	}
	// Only trailing whitespace or a '#' comment may follow a section header.
	for t := closeEnd; t < n; t++ {
		if isSpaceByte(src[t]) || src[t] == '\r' {
			continue
		}
		if src[t] == '#' {
			break
		}
		return 0, false
	}
	if dst == nil {
		return closeEnd, true
	}
	*dst = pushSpan(*dst, i, openEnd, Punct)
	// Paint dotted key segments as Key and separator dots as Punct.
	for k := openEnd; k < closeAt; {
		c := src[k]
		if isSpaceByte(c) {
			k++
			continue
		}
		if c == '.' {
			*dst = pushSpan(*dst, k, k+1, Punct)
			k++
			continue
		}
		if c == '"' || c == '\'' {
			esc := byte(0)
			if c == '"' {
				esc = '\\'
			}
			end := findQuoteClose(src, k+1, closeAt, c, esc)
			if end >= 0 {
				*dst = pushSpan(*dst, k, end+1, Key)
				k = end + 1
				continue
			}
		}
		start := k
		for k < closeAt && src[k] != '.' && !isSpaceByte(src[k]) {
			k++
		}
		*dst = pushSpan(*dst, start, k, Key)
	}
	*dst = pushSpan(*dst, closeAt, closeEnd, Punct)
	return closeEnd, true
}

// scanRustAttrPath scans a Rust attribute path like "derive" or "serde::rename"
// starting at src[i].
func scanRustAttrPath(src string, i int) int {
	n := len(src)
	end := scanIdent(src, i, false, 0)
	for end+2 < n && src[end] == ':' && src[end+1] == ':' && isIdentStart(src[end+2]) {
		end = scanIdent(src, end+2, false, 0)
	}
	return end
}

// lineCommentAt reports whether a line comment starts at i. When hashSpace is
// set (YAML, Tcl, Shell), '#' opens a comment only at start of line, after
// whitespace, or (for shell) after a command separator so words like "a#b"
// stay values.
func lineCommentAt(markers [2]string, src string, i int, hashSpace, shell bool) bool {
	for _, m := range markers {
		if m == "" || len(src)-i < len(m) {
			continue
		}
		if m == "REM" {
			if !foldAt(src, i, "rem") {
				continue
			}
			if i > 0 {
				prev := src[i-1]
				if !isSpaceByte(prev) && prev != '@' && prev != '&' {
					continue
				}
			}
			if i+3 < len(src) && !isSpaceByte(src[i+3]) && src[i+3] != '\r' {
				continue
			}
			return true
		}
		if src[i:i+len(m)] != m {
			continue
		}
		if m[0] == '#' && hashSpace && i > 0 {
			prev := src[i-1]
			if !isSpaceByte(prev) && (!shell || (prev != ';' && prev != '|' && prev != '&')) {
				continue
			}
		}
		return true
	}
	return false
}

// afterYAMLValueStart reports whether src[i] sits after ':' or a sequence dash
// '-' (skipping any preceding YAML &anchor or !tag/!!tag tokens), which is
// where a YAML | / > block scalar header may begin.
func afterYAMLValueStart(src string, i int) bool {
	j := i - 1
	for {
		for j >= 0 && isSpaceByte(src[j]) {
			j--
		}
		if j < 0 {
			return false
		}
		if src[j] == ':' || src[j] == '-' {
			return true
		}
		end := j
		for j >= 0 && !isSpaceByte(src[j]) {
			j--
		}
		tokStart := j + 1
		if tokStart <= end && (src[tokStart] == '&' || src[tokStart] == '!') {
			continue
		}
		return false
	}
}

// yamlBlockScalarHeader checks whether src[i:] is a YAML block scalar indicator
// (| or >, optional chomp -/+, optional indent digit 1-9, trailing spaces and
// optional # comment). It returns the end of the indicator and the comment start
// (or -1).
func yamlBlockScalarHeader(src string, i int) (opEnd, cmtStart int, ok bool) {
	n := len(src)
	j := i + 1
	for k := 0; k < 2 && j < n; k++ {
		if src[j] == '-' || src[j] == '+' || (src[j] >= '1' && src[j] <= '9') {
			j++
		} else {
			break
		}
	}
	opEnd = j
	for j < n && (src[j] == ' ' || src[j] == '\t' || src[j] == '\r') {
		j++
	}
	if j == n {
		return opEnd, -1, true
	}
	if src[j] == '#' && j > opEnd {
		return opEnd, j, true
	}
	return 0, -1, false
}

// luaLevelOpen checks whether src[i:] opens a Lua long bracket [=[ or [==[...
// and returns the count of '=' signs and the first body offset.
func luaLevelOpen(src string, i int) (eq, body int, ok bool) {
	n := len(src)
	if i >= n || src[i] != '[' {
		return 0, 0, false
	}
	j := i + 1
	for j < n && src[j] == '=' {
		j, eq = j+1, min(eq+1, 15)
	}
	if j < n && src[j] == '[' {
		return eq, j + 1, true
	}
	return 0, 0, false
}

// pythonStrOpen recognizes a Python prefixed string opener at src[i]:
// r/R, f/F, b/B, u/U, rb/br, rf/fr (any case) followed by ' or " (or triple).
func pythonStrOpen(src string, i int) (qIdx, body int, triple, isRaw, isF, ok bool) {
	n := len(src)
	var pLen int
	c0 := lowerASCII(src[i])
	switch c0 {
	case 'r':
		isRaw = true
		pLen = 1
	case 'f':
		isF = true
		pLen = 1
	case 'b', 'u':
		pLen = 1
	default:
		return 0, 0, false, false, false, false
	}
	if i+1 < n {
		c1 := lowerASCII(src[i+1])
		switch {
		case c0 == 'r' && (c1 == 'f' || c1 == 'b' || c1 == 'u'):
			isF = c1 == 'f'
			pLen = 2
		case c0 == 'u' && c1 == 'r':
			isRaw = true
			pLen = 2
		case c0 == 'f' && c1 == 'r':
			isRaw = true
			pLen = 2
		case c0 == 'b' && c1 == 'r':
			isRaw = true
			pLen = 2
		}
	}
	qPos := i + pLen
	if qPos >= n {
		return 0, 0, false, false, false, false
	}
	switch q := src[qPos]; q {
	case '"':
		qIdx = 0
	case '\'':
		qIdx = 1
	default:
		return 0, 0, false, false, false, false
	}
	if qPos+2 < n && src[qPos+1] == src[qPos] && src[qPos+2] == src[qPos] {
		return qIdx, qPos + 3, true, isRaw, isF, true
	}
	return qIdx, qPos + 1, false, isRaw, isF, true
}

// preprocClass returns the class used for preprocessor directive markers and
// names. C-family queries capture preprocessor directives as keywords, while
// other directive languages keep the dedicated Directive class.
func preprocClass(l *Language) Class {
	switch l {
	case cLang, cppLang, objcLang, cudaLang, glslLang, hlslLang:
		return Keyword
	}
	return Directive
}

// preprocDirective highlights a preprocessor directive at src[i], a '#' that is
// the first non-blank byte of the line: '#' and the directive name use cls,
// angle-bracket headers on #include/#import are String, and #error or #warning
// messages stay String so apostrophes do not open character literals.
//
//go:noinline
func preprocDirective(dst []Span, src string, i int, cls Class, emit bool) ([]Span, int) {
	n := len(src)
	if emit {
		dst = pushSpan(dst, i, i+1, cls)
	}
	j := i + 1
	for j < n && isSpaceByte(src[j]) {
		j++
	}
	if j >= n || !isIdentStart(src[j]) {
		// "# 1" is a line marker, not a directive; keep '#' plain and scan as code.
		return dst, i + 1
	}
	name := j
	for j < n && isIdentCont(src[j]) {
		j++
	}
	dir := src[name:j]
	if emit {
		dst = pushSpan(dst, name, j, cls)
	}
	if dir == "error" || dir == "warning" {
		for j < n && isSpaceByte(src[j]) {
			j++
		}
		if emit && j < n {
			dst = pushSpan(dst, j, n, String)
		}
		return dst, n
	}
	if !isInclude(dir) {
		return dst, j
	}
	for j < n && isSpaceByte(src[j]) {
		j++
	}
	if j < n && src[j] == '<' {
		if k := strIndexByte(src[j:], '>'); k >= 0 {
			if emit {
				dst = pushSpan(dst, j, j+k+1, String)
			}
			return dst, j + k + 1
		}
	}
	return dst, j
}

// isInclude reports whether a directive name takes a header operand.
func isInclude(name string) bool {
	return name == "include" || name == "import"
}

// lineContinues reports whether a line ends with a backslash, which is how a
// preprocessor directive says the next line is still its own.
func lineContinues(src string) bool {
	i := len(src)
	for i > 0 && (src[i-1] == ' ' || src[i-1] == '\t' || src[i-1] == '\r') {
		i--
	}
	return i > 0 && src[i-1] == '\\'
}

// stringContinues reports whether a single-line string continues onto the next
// line via an unescaped trailing escape byte (e.g. C/C++/Python/JS `"hello \`).
func stringContinues(src string, esc byte) bool {
	if esc == 0 {
		return false
	}
	i := len(src)
	if i > 0 && src[i-1] == '\r' {
		i--
	}
	run := 0
	for i > 0 && src[i-1] == esc {
		i--
		run++
	}
	return run%2 == 1
}

// scanBlockNested walks a block comment from the first body byte, counting
// open and close delimiters. It reports where the comment ends and, when the
// line ends first, the depth still open (saturating at 7; never negative).
func scanBlockNested(src string, i int, open, close string, depth int) (int, int) {
	n := len(src)
	d := min(max(depth, 1), 7)
	if d >= 7 {
		return n, 7
	}
	for i < n {
		switch {
		case strHasPrefix(src[i:], close):
			d--
			i += len(close)
			if d == 0 {
				return i, 0
			}
		case strHasPrefix(src[i:], open):
			if d+1 >= 7 {
				return n, 7
			}
			d++
			i += len(open)
		default:
			i++
		}
	}
	return n, d
}

// scanRegex scans a regex literal body from the byte after the opening slash,
// honoring backslash escapes and [...] classes. It requires the closing slash
// and its flags on the same line.
//
//go:noinline
func scanRegex(src string, i int) (int, bool) {
	n := len(src)
	inClass := false
	for j := i; j < n; j++ {
		switch src[j] {
		case '\\':
			j++ // skip the escaped byte
		case '[':
			inClass = true
		case ']':
			inClass = false
		case '/':
			if !inClass {
				k := j + 1
				for k < n && isASCIILetter(src[k]) {
					k++
				}
				return k, true
			}
		}
	}
	return 0, false
}

// scanIdent scans an identifier, taking any byte above ASCII as part of it so
// a non-ASCII name is one token without decoding it. With hyphen, a hyphen
// followed by an identifier continuation byte (letter or digit) continues the
// name, keeping "background-color", "--gray-100", "sha-256", and "runs-on" as
// single tokens while "a - b" stays three. With litWordSuffix, a trailing '!',
// '?', or '*' is included (e.g. Clojure set!, Lisp let*, Crystal as?).
//
//go:noinline
func scanIdent(src string, i int, hyphen bool, lits literalFlags) int {
	n := len(src)
	j := i + 1
	for j < n {
		if hyphen && src[j] == '-' && j+1 < n && isIdentCont(src[j+1]) {
			j++
			continue
		}
		if !isIdentCont(src[j]) {
			break
		}
		j++
	}
	if lits&litWordSuffix != 0 && j < n {
		switch src[j] {
		case '!', '?':
			if j+1 >= n || src[j+1] != '=' {
				j++
			}
		case '*':
			// Trailing '*' belongs to Lisp/Clojure identifiers (let*, *ns*),
			// never Crystal multiplication/assignment (`x*=2`, `x**2`, `x*(a+b)`).
			if hyphen && (j+1 >= n || (src[j+1] != '=' && src[j+1] != '*' && src[j+1] != '(')) {
				j++
			}
		}
	}
	return j
}

const (
	ccDigit uint8 = 1 << iota
	ccHex
	ccIdentStart
	ccIdentCont
	ccOp
	ccPunct
	ccLetter
)

// charClass classifies every byte in a single L1-resident 256-byte table,
// turning multi-branch character tests inside the hot scanner loops into one
// table lookup.
var charClass = [256]uint8{
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	0x00, 0x10, 0x00, 0x00, 0x00, 0x10, 0x10, 0x00, 0x20, 0x20, 0x10, 0x10, 0x20, 0x10, 0x20, 0x10,
	0x0b, 0x0b, 0x0b, 0x0b, 0x0b, 0x0b, 0x0b, 0x0b, 0x0b, 0x0b, 0x10, 0x20, 0x10, 0x10, 0x10, 0x10,
	0x00, 0x4e, 0x4e, 0x4e, 0x4e, 0x4e, 0x4e, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c,
	0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x20, 0x00, 0x20, 0x10, 0x0c,
	0x00, 0x4e, 0x4e, 0x4e, 0x4e, 0x4e, 0x4e, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c,
	0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x4c, 0x20, 0x10, 0x20, 0x10, 0x00,
	0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c,
	0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c,
	0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c,
	0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c,
	0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c,
	0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c,
	0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c,
	0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c, 0x0c,
}

// identContTable is a direct boolean mirror of charClass&ccIdentCont for tight
// identifier-scanning loops without an extra bitmask instruction.
var identContTable = [256]bool{
	false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false,
	false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false,
	false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false,
	true, true, true, true, true, true, true, true, true, true, false, false, false, false, false, false,
	false, true, true, true, true, true, true, true, true, true, true, true, true, true, true, true,
	true, true, true, true, true, true, true, true, true, true, true, false, false, false, false, true,
	false, true, true, true, true, true, true, true, true, true, true, true, true, true, true, true,
	true, true, true, true, true, true, true, true, true, true, true, false, false, false, false, false,
	true, true, true, true, true, true, true, true, true, true, true, true, true, true, true, true,
	true, true, true, true, true, true, true, true, true, true, true, true, true, true, true, true,
	true, true, true, true, true, true, true, true, true, true, true, true, true, true, true, true,
	true, true, true, true, true, true, true, true, true, true, true, true, true, true, true, true,
	true, true, true, true, true, true, true, true, true, true, true, true, true, true, true, true,
	true, true, true, true, true, true, true, true, true, true, true, true, true, true, true, true,
	true, true, true, true, true, true, true, true, true, true, true, true, true, true, true, true,
	true, true, true, true, true, true, true, true, true, true, true, true, true, true, true, true,
}

// isDigit reports whether c is a decimal digit.
func isDigit(c byte) bool { return charClass[c]&ccDigit != 0 }

// isHex reports whether c is a hexadecimal digit.
func isHex(c byte) bool { return charClass[c]&ccHex != 0 }

// isSpaceByte reports whether c is a space or a tab.
func isSpaceByte(c byte) bool { return c == ' ' || c == '\t' }

// isIdentStart reports whether c can start an identifier.
func isIdentStart(c byte) bool { return charClass[c]&ccIdentStart != 0 }

// isIdentCont reports whether c can continue an identifier.
func isIdentCont(c byte) bool { return charClass[c]&ccIdentCont != 0 }

// isOp reports whether c is an operator byte. Runs of them are one token, so
// ":=", "==" and "->" each paint as a single span.
func isOp(c byte) bool { return charClass[c]&ccOp != 0 }

// isPunct reports whether c is a delimiter or separator.
func isPunct(c byte) bool { return charClass[c]&ccPunct != 0 }

// isASCIILetter reports whether c is an unaccented letter.
func isASCIILetter(c byte) bool { return charClass[c]&ccLetter != 0 }

// scanShellArithClose finds the matching '))' that closes a shell arithmetic
// expansion whose body starts at from, returning the offset just past '))'.
func scanShellArithClose(src string, from int) int {
	depth := 0
	for k := from; k < len(src); k++ {
		switch src[k] {
		case '(':
			depth++
		case ')':
			if depth == 0 && k+1 < len(src) && src[k+1] == ')' {
				return k + 2
			}
			if depth > 0 {
				depth--
			}
		}
	}
	return 0
}

// appendShellArith tokenizes the simple arithmetic expression inside $((...)).
func appendShellArith(dst []Span, src string, from, to, maxEmit int) []Span {
	for i := from; i < to; {
		c := src[i]
		if isSpaceByte(c) {
			i++
			continue
		}
		if c == '$' {
			if end := scanVar(src, i, false); end > 0 && end <= to {
				dst = emitCold(dst, i, end, Constant, maxEmit)
				i = end
				continue
			}
		}
		if isDigit(c) {
			if end := scanNumber(src, i, 0, false); end > i && end <= to {
				dst = emitCold(dst, i, end, Number, maxEmit)
				i = end
				continue
			}
		}
		if isIdentStart(c) {
			if end := scanIdent(src, i, false, 0); end > i && end <= to {
				dst = emitCold(dst, i, end, Constant, maxEmit)
				i = end
				continue
			}
		}
		if isOp(c) {
			end := i + 1
			for end < to && isOp(src[end]) {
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
	return dst
}
