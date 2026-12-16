package crayon

import (
	"strings"

	"samouly.fun/twig/crayon/internal/slab"
)

// fastScanKind selects a dedicated single-line scanner for high-traffic
// languages. Rare cross-line or complex syntax delegates seamlessly to the
// full lineJS scanner.
const (
	fsNone uint8 = iota
	fsCode
	fsJS
	fsJSON
	fsYAML
	fsTOML
	fsShell
	fsMarkdown
)

// mdPlain marks ASCII bytes that never start a Markdown inline construct
// (everything except `, \, *, _, and \r) so prose runs skip in one tight loop.
var mdPlain = [128]bool{
	0: true, 1: true, 2: true, 3: true, 4: true, 5: true, 6: true, 7: true,
	8: true, '\t': true, 10: true, 11: true, 12: true, 14: true, 15: true,
	16: true, 17: true, 18: true, 19: true, 20: true, 21: true, 22: true, 23: true,
	24: true, 25: true, 26: true, 27: true, 28: true, 29: true, 30: true, 31: true,
	' ': true, '!': true, '"': true, '#': true, '$': true, '%': true, '&': true, '\'': true,
	'(': true, ')': true, '+': true, ',': true, '-': true, '.': true, '/': true,
	'0': true, '1': true, '2': true, '3': true, '4': true, '5': true, '6': true, '7': true,
	'8': true, '9': true, ':': true, ';': true, '<': true, '=': true, '>': true, '?': true,
	'@': true, 'A': true, 'B': true, 'C': true, 'D': true, 'E': true, 'F': true, 'G': true,
	'H': true, 'I': true, 'J': true, 'K': true, 'L': true, 'M': true, 'N': true, 'O': true,
	'P': true, 'Q': true, 'R': true, 'S': true, 'T': true, 'U': true, 'V': true, 'W': true,
	'X': true, 'Y': true, 'Z': true, '[': true, ']': true, '^': true,
	'a': true, 'b': true, 'c': true, 'd': true, 'e': true, 'f': true, 'g': true, 'h': true,
	'i': true, 'j': true, 'k': true, 'l': true, 'm': true, 'n': true, 'o': true, 'p': true,
	'q': true, 'r': true, 's': true, 't': true, 'u': true, 'v': true, 'w': true, 'x': true,
	'y': true, 'z': true, '{': true, '|': true, '}': true, '~': true, 127: true,
}

func (s *Scanner) scanFast(dst []Span, src string, kind uint8) ([]Span, scanState) {
	switch kind {
	case fsCode:
		return lineCodeFast(s.lang, s.p, dst, src, s.st, &s.dels)
	case fsJS:
		return lineJSFast(s.lang, s.p, dst, src, s.st, &s.dels)
	case fsJSON:
		return lineJSONFast(s.lang, s.p, dst, src, s.st, &s.dels)
	case fsYAML:
		return lineYAMLFast(s.lang, s.p, dst, src, s.st, &s.dels)
	case fsTOML:
		return lineTOMLFast(s.lang, s.p, dst, src, s.st, &s.dels)
	case fsShell:
		return lineShellFast(s.lang, s.p, dst, src, s.st, &s.dels, &s.hd)
	case fsMarkdown:
		return lineMarkdownFast(dst, src)
	}
	return s.lang.lineJSPrepared(s.p, dst, src, 0, s.st, &s.dels, &s.hd, 0, slab.TokenMax)
}

// scanFastQuoted scans a single-line quoted string starting at src[i] (where
// src[i] == q) in one pass, splitting backslash escapes, printf verbs, and
// Rust format braces without double-scanning.
//
//go:noinline
func scanFastQuoted(dst []Span, src string, i int, q byte, lits literalFlags, allowPyKey bool) ([]Span, int, bool) {
	n := len(src)
	seg := i
	j := i + 1
	hasPrintf := lits&litPrintf != 0
	hasBrace := lits&litBraceFmt != 0
	for j < n {
		b := src[j]
		if b == q {
			end := j + 1
			if seg < end {
				dst = pushSpan(dst, seg, end, String)
			}
			return dst, end, true
		}
		var el int
		switch {
		case b == '\\':
			if j+1 >= n {
				return dst, n, false
			}
			el = escapeLen(src, j, n, '\\')
		case hasPrintf && b == '%':
			el = scanPrintfVerb(src, j, n, allowPyKey)
		case hasBrace && (b == '{' || b == '}'):
			el = scanRustFmtBrace(src, j, n)
		}
		if el > 0 {
			if seg < j {
				dst = pushSpan(dst, seg, j, String)
			}
			dst = pushSpan(dst, j, j+el, Escape)
			j += el
			seg = j
			continue
		}
		j++
	}
	return dst, n, false
}

// scanFastInterp handles simple single-line Python f"..." / f'...' strings
// (dollar=false) and JS/TS `...` template literals (dollar=true) containing
// plain {ident} or ${ident} interpolations in one pass.
//
//go:noinline
func scanFastInterp(l *Language, p *prepared, dst []Span, src string, start, bodyStart int, q byte, dollar bool) ([]Span, int, bool, bool) {
	n := len(src)
	k := strings.IndexByte(src[bodyStart:], q)
	closed := k >= 0
	if !closed && !dollar {
		return dst, 0, false, false
	}
	bodyEnd := n
	end := n
	if closed {
		bodyEnd = bodyStart + k
		end = bodyEnd + 1
	}
	body := src[bodyStart:bodyEnd]
	if strings.IndexByte(body, '\\') >= 0 || (!dollar && strings.IndexByte(body, '%') >= 0) {
		return dst, 0, false, false
	}
	baseLen := len(dst)
	seg := start
	openLen := 1
	if dollar {
		openLen = 2
	}
	for j := bodyStart; j < bodyEnd; {
		var rel int
		if dollar {
			rel = strings.Index(src[j:bodyEnd], "${")
		} else {
			rel = strings.IndexByte(src[j:bodyEnd], '{')
		}
		if rel < 0 {
			if !dollar && strings.IndexByte(src[j:bodyEnd], '}') >= 0 {
				return dst[:baseLen], 0, false, false
			}
			break
		}
		openAt := j + rel
		if !dollar {
			if strings.IndexByte(src[j:openAt], '}') >= 0 || (openAt+1 < bodyEnd && src[openAt+1] == '{') {
				return dst[:baseLen], 0, false, false
			}
		}
		exprStart := openAt + openLen
		closeRel := strings.IndexByte(src[exprStart:bodyEnd], '}')
		if closeRel < 0 {
			return dst[:baseLen], 0, false, false
		}
		closeAt := exprStart + closeRel
		expr := src[exprStart:closeAt]
		if len(expr) == 0 || !isIdentStart(expr[0]) {
			return dst[:baseLen], 0, false, false
		}
		for m := 1; m < len(expr); m++ {
			if !identContTable[expr[m]] {
				return dst[:baseLen], 0, false, false
			}
		}
		if seg < openAt {
			dst = pushSpan(dst, seg, openAt, String)
		}
		dst = pushSpan(dst, openAt, exprStart, Punct)
		if cls := l.classify(p, src, exprStart, closeAt, exprStart, 0); cls != Plain {
			dst = pushSpan(dst, exprStart, closeAt, cls)
		}
		dst = pushSpan(dst, closeAt, closeAt+1, Punct)
		j = closeAt + 1
		seg = j
	}
	if seg < end {
		dst = pushSpan(dst, seg, end, String)
	}
	return dst, end, closed, true
}

// scanFastNum handles decimal, hex, binary, octal, float, and underscore
// numeric literals inline. Complex edge cases delegate to scanNumber.
func scanFastNum(src string, i int, lits literalFlags, numSuffix bool) int {
	n := len(src)
	end := i + 1
	if src[i] == '0' && end < n {
		switch src[end] {
		case 'x', 'X':
			end++
			for end < n && (charClass[src[end]]&ccHex != 0 || src[end] == '_') {
				end++
			}
			if end < n && (src[end] == '.' || src[end] == 'p' || src[end] == 'P' || (numSuffix && identContTable[src[end]])) {
				return scanNumber(src, i, lits, numSuffix)
			}
			return end
		case 'b', 'B':
			end++
			for end < n && (src[end] == '0' || src[end] == '1' || src[end] == '_') {
				end++
			}
			if end < n && numSuffix && identContTable[src[end]] {
				return scanNumber(src, i, lits, numSuffix)
			}
			return end
		case 'o', 'O':
			end++
			for end < n && ((src[end] >= '0' && src[end] <= '7') || src[end] == '_') {
				end++
			}
			if end < n && numSuffix && identContTable[src[end]] {
				return scanNumber(src, i, lits, numSuffix)
			}
			return end
		}
	}
	for end < n && (isDigit(src[end]) || src[end] == '_') {
		end++
	}
	if end < n && src[end] == '.' && end+1 < n && isDigit(src[end+1]) {
		end += 2
		for end < n && (isDigit(src[end]) || src[end] == '_') {
			end++
		}
	}
	if end < n && (src[end] == 'e' || src[end] == 'E') {
		k := end + 1
		if k < n && (src[k] == '+' || src[k] == '-') {
			k++
		}
		if k < n && isDigit(src[k]) {
			end = k + 1
			for end < n && (isDigit(src[end]) || src[end] == '_') {
				end++
			}
		}
	}
	if end < n && ((numSuffix && identContTable[src[end]]) || src[end] == '\'') {
		return scanNumber(src, i, lits, numSuffix)
	}
	return end
}

// lineCodeFast is a minimal, register-resident single-line scanner for Go,
// Rust, Python, C, C++, and other non-JS/non-JSX languages using a single
// inline append tail to stay both fast and compact.
func lineCodeFast(l *Language, p *prepared, dst []Span, src string, st scanState, dels *[]string) ([]Span, scanState) {
	n := len(src)
	i := 0
	if st != 0 {
		if st.inBlock() && p.has(pfHasCBlock) {
			if p.has(pfNest) && strings.Index(src, "/*") >= 0 {
				return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, slab.TokenMax)
			}
			cls := Comment
			if st.doc() {
				if p.docTag != Plain && strings.IndexByte(src, '@') >= 0 {
					return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, slab.TokenMax)
				}
				cls = Doc
			}
			if k := strings.Index(src, "*/"); k >= 0 {
				if p.has(pfNest) && st.cDepth() > 1 {
					return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, slab.TokenMax)
				}
				dst = pushSpan(dst, 0, k+2, cls)
				i = k + 2
				st = 0
			} else {
				if n > 0 {
					dst = pushSpan(dst, 0, n, cls)
				}
				return dst, st
			}
		} else if st.inString() && !st.raw() && !st.isInterp() {
			rules := l.stringRules()
			if idx := st.rule() - 1; idx >= 0 && idx < len(rules) {
				rule := &rules[idx]
				if st.triple() && rule.Quote == '"' && strings.IndexByte(src, '\\') < 0 && (p.lits&litPrintf == 0 || strings.IndexByte(src, '%') < 0) {
					if k := strings.Index(src, `"""`); k >= 0 {
						dst = pushSpan(dst, 0, k+3, String)
						i = k + 3
						st = 0
					} else {
						if n > 0 {
							dst = pushSpan(dst, 0, n, String)
						}
						return dst, st
					}
				} else if !st.triple() && rule.Escape == 0 && rule.Interp == interpNone && rule.Quote == '`' {
					if k := strings.IndexByte(src, '`'); k >= 0 {
						dst = pushSpan(dst, 0, k+1, String)
						i = k + 1
						st = 0
					} else {
						if n > 0 {
							dst = pushSpan(dst, 0, n, String)
						}
						return dst, st
					}
				} else {
					return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, slab.TokenMax)
				}
			} else {
				return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, slab.TokenMax)
			}
		} else {
			return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, slab.TokenMax)
		}
	}

	first := 0
	for first < n && (src[first] == ' ' || src[first] == '\t') {
		first++
	}
	if i == 0 {
		if first >= n || src[first] == '\r' {
			return dst, 0
		}
		if p.has(pfPreproc) && src[first] == '#' {
			return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, slab.TokenMax)
		}
		i = first
	}

	baseLen := len(dst)
	disp := &p.dispatch
	tab := p.wordTab
	wmask := p.wordMask
	wbase := p.wordBase
	lits := p.lits
	numSuffix := p.has(pfNumSuffix)
	hasRaw := p.has(pfHasRaw)
	plainHooks := p.has(pfPlainHooks)
	maybeTypeDecl := false

	var end int
	var cls Class
	for i < n {
		c := src[i]
		dc := uint8(dispIdent)
		if c < 128 {
			dc = disp[c]
		}
		switch dc {
		case dispSpace:
			i++
			for i < n && (src[i] == ' ' || src[i] == '\t') {
				i++
			}
			continue
		case dispIdent:
			end = i + 1
			for end < n && identContTable[src[end]] {
				end++
			}
			ln := end - i
			if ln <= 3 && end < n {
				nb := src[end]
				if (nb == '"' || nb == '\'' || nb == '#') &&
					((hasRaw && p.rawFirst.has(c)) || (lits&litRust != 0 && c == 'r' && nb == '#')) {
					if p.has(pfRawPython) && ln == 1 && (c == 'f' || c == 'F') && (nb == '"' || nb == '\'') &&
						!(end+2 < n && src[end+1] == nb && src[end+2] == nb) {
						if dst2, end2, _, ok := scanFastInterp(l, p, dst, src, i, end+1, nb, false); ok {
							dst = dst2
							maybeTypeDecl = false
							i = end2
							continue
						}
					}
					return l.lineJSPrepared(p, dst[:baseLen], src, 0, st, dels, nil, 0, slab.TokenMax)
				}
			}
			prevDecl := maybeTypeDecl
			maybeTypeDecl = false

			if lits&litRust != 0 && end < n && src[end] == '!' && (end+1 >= n || src[end+1] != '=') {
				end++
				cls = Function
				goto emit
			}

			if ln <= 31 && p.wordLenMask[c&31]&(uint32(1)<<uint(ln)) != 0 {
				w := src[i:end]
				h := wordHash(w)
				tagLen := (h>>wsTagShift)<<wsTagShift | uint32(ln)<<wsLenShift
				e := tab[h&wmask]
				if e != 0 {
					if e&wsTagLenM == tagLen && e&0x1f != uint32(ctxSentinel) {
						off := (e >> wsOffShift) & wsOffMask
						if wbase[off:off+uint32(ln)] == w {
							maybeTypeDecl = e&wsTypeDecl != 0
							cls = Class(e & 0x1f)
							goto emit
						}
					}
					if c2, isDecl, hit := p.lookupWordProbe(w, h); hit && c2 != ctxSentinel {
						maybeTypeDecl = isDecl
						cls = c2
						goto emit
					}
				}
			}

			if !prevDecl && !plainHooks {
				if end < n && src[end] == '(' {
					if c >= 'A' && c <= 'Z' && prevWordIs(src, i, "new") {
						cls = Type
					} else {
						cls = Function
					}
					goto emit
				}
				if c >= 'a' && c <= 'z' && (lits&litRust == 0 || ((i == 0 || src[i-1] != '.') && (end >= n || src[end] != ':'))) {
					if end == n {
						i = end
						continue
					}
					nb := src[end]
					if nb != '<' && nb != '[' && nb != ' ' && nb != '\t' {
						i = end
						continue
					}
					if (nb == ' ' || nb == '\t') && (end+1 < n && src[end+1] != '(' && src[end+1] != ' ' && src[end+1] != '\t') {
						i = end
						continue
					}
				} else if c >= 'A' && c <= 'Z' && ln >= 2 && src[i+1] >= 'a' && src[i+1] <= 'z' && (i == 0 || src[i-1] != '.') {
					if end == n || (src[end] != '<' && src[end] != '[' && src[end] != ' ' && src[end] != '\t') {
						cls = Type
						goto emit
					}
				}
			}

			if cls = l.classify(p, src, i, end, first, 0); cls != Plain {
				goto emit
			}
			i = end
			continue

		case dispPunct:
			maybeTypeDecl = false
			if c == '.' && i+1 < n && charClass[src[i+1]]&ccDigit != 0 && dotStartsFloat(src, i) {
				end = scanNumber(src, i, lits, numSuffix)
				cls = Number
				goto emit
			}
			end = i + 1
			cls = Punct
			goto emit

		case dispOp:
			maybeTypeDecl = false
			end = i + 1
			for end < n {
				nb := src[end]
				if nb < 128 && disp[nb] == dispOp {
					end++
					continue
				}
				if nb == '/' && (end+1 >= n || (src[end+1] != '/' && src[end+1] != '*')) {
					end++
					continue
				}
				break
			}
			cls = Operator
			goto emit

		case dispDigit:
			maybeTypeDecl = false
			end = scanFastNum(src, i, lits, numSuffix)
			cls = Number
			goto emit

		case dispSlash:
			if i+1 < n && src[i+1] == '/' {
				if p.docFirst.has('/') && i+2 < n && (src[i+2] == '/' || (lits&litRust != 0 && src[i+2] == '!')) {
					cls = Doc
					if i+3 < n && src[i+2] == '/' && src[i+3] == '/' {
						cls = Comment
					}
					return append(dst, Span{int32(i), int32(n), cls}), 0
				}
				if lits&litGo != 0 && i == first && i+2 < n && (src[i+2] == 'g' || src[i+2] == '+') {
					return l.lineJSPrepared(p, dst[:baseLen], src, 0, st, dels, nil, 0, slab.TokenMax)
				}
				return append(dst, Span{int32(i), int32(n), Comment}), 0
			}
			if i+1 < n && src[i+1] == '*' {
				if (p.has(pfDocBlock) && isDocBlock(src[i:], "/*", "*/")) || (p.has(pfNest) && strings.Index(src[i+2:], "/*") >= 0) {
					return l.lineJSPrepared(p, dst[:baseLen], src, 0, st, dels, nil, 0, slab.TokenMax)
				}
				if k := strings.Index(src[i+2:], "*/"); k >= 0 {
					maybeTypeDecl = false
					end = i + 2 + k + 2
					cls = Comment
					goto emit
				}
				dst = pushSpan(dst, i, n, Comment)
				if p.has(pfNest) {
					return dst, blockState(false, 1)
				}
				return dst, stateBlock
			}
			maybeTypeDecl = false
			end = i + 1
			for end < n && src[end] < 128 && disp[src[end]] == dispOp {
				end++
			}
			cls = Operator
			goto emit

		case dispHash:
			if p.docFirst.has('#') && i+1 < n && src[i+1] == '#' {
				return l.lineJSPrepared(p, dst[:baseLen], src, 0, st, dels, nil, 0, slab.TokenMax)
			}
			return append(dst, Span{int32(i), int32(n), Comment}), 0

		case dispQuote:
			maybeTypeDecl = false
			if i+2 < n && src[i+1] == '"' && src[i+2] == '"' {
				if p.has(pfRawPython) && strings.IndexByte(src[i+3:], '\\') < 0 && (lits&litPrintf == 0 || strings.IndexByte(src[i+3:], '%') < 0) {
					if k := strings.Index(src[i+3:], `"""`); k >= 0 {
						end = i + 3 + k + 3
						cls = String
						goto emit
					}
					return pushSpan(dst, i, n, String), stringState(int(p.quoteDbl)-1, true)
				}
				return l.lineJSPrepared(p, dst[:baseLen], src, 0, st, dels, nil, 0, slab.TokenMax)
			}
			if k := strings.IndexByte(src[i+1:], '"'); k >= 0 {
				body := src[i+1 : i+1+k]
				if strings.IndexByte(body, '\\') < 0 &&
					(lits&litPrintf == 0 || strings.IndexByte(body, '%') < 0) &&
					(lits&litBraceFmt == 0 || (strings.IndexByte(body, '{') < 0 && strings.IndexByte(body, '}') < 0)) {
					end = i + k + 2
					cls = String
					goto emit
				}
				var closed bool
				dst, end, closed = scanFastQuoted(dst, src, i, '"', lits, p.has(pfRawPython))
				if closed {
					i = end
					continue
				}
			}
			return l.lineJSPrepared(p, dst[:baseLen], src, 0, st, dels, nil, 0, slab.TokenMax)

		case dispOther:
			maybeTypeDecl = false
			i++
			continue

		default:
			maybeTypeDecl = false
			if c == '`' && p.quoteTick != 0 {
				rule := &l.stringRules()[p.quoteTick-1]
				if rule.Escape == 0 && rule.MultiLine && !rule.Repeat && rule.Interp == interpNone {
					if k := strings.IndexByte(src[i+1:], '`'); k >= 0 {
						end = i + k + 2
						cls = String
						goto emit
					}
					return pushSpan(dst, i, n, String), stringState(int(p.quoteTick)-1, false)
				}
			}
			if c == '\'' {
				if lits&litRust != 0 {
					if i+1 < n && isIdentStart(src[i+1]) {
						end = i + 2
						for end < n && identContTable[src[end]] {
							end++
						}
						if end >= n || src[end] != '\'' {
							cls = Tag
							goto emit
						}
					}
					if end = scanChar(src, i); end > 0 {
						cls = String
						goto emit
					}
					return l.lineJSPrepared(p, dst[:baseLen], src, 0, st, dels, nil, 0, slab.TokenMax)
				}
				if p.quoteSgl != 0 && !(i+2 < n && src[i+1] == '\'' && src[i+2] == '\'') {
					if k := strings.IndexByte(src[i+1:], '\''); k >= 0 {
						body := src[i+1 : i+1+k]
						if strings.IndexByte(body, '\\') < 0 && (lits&litPrintf == 0 || strings.IndexByte(body, '%') < 0) {
							end = i + k + 2
							cls = String
							goto emit
						}
						var closed bool
						dst, end, closed = scanFastQuoted(dst, src, i, '\'', lits, p.has(pfRawPython))
						if closed {
							i = end
							continue
						}
					}
				}
			}
			return l.lineJSPrepared(p, dst[:baseLen], src, 0, st, dels, nil, 0, slab.TokenMax)
		}
	emit:
		dst = append(dst, Span{int32(i), int32(end), cls})
		i = end
	}
	return dst, 0
}

// lineJSFast is a dedicated, register-resident single-line scanner for
// JavaScript, TypeScript, and TSX (when in modeJS), using a single inline
// append tail.
func lineJSFast(l *Language, p *prepared, dst []Span, src string, st scanState, dels *[]string) ([]Span, scanState) {
	n := len(src)
	jsx := l.hasFlag(lfJSX)
	i := 0
	if st != 0 && st != stateExpr {
		if st.inBlock() && st&stateJSXMask == 0 {
			cls := Comment
			if st.doc() {
				if p.docTag != Plain && strings.IndexByte(src, '@') >= 0 {
					return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, slab.TokenMax)
				}
				cls = Doc
			}
			if k := strings.Index(src, "*/"); k >= 0 {
				dst = pushSpan(dst, 0, k+2, cls)
				i = k + 2
				st &^= stateOpenMask
			} else {
				if n > 0 {
					dst = pushSpan(dst, 0, n, cls)
				}
				return dst, st
			}
		} else if st.inString() && st.rule() == int(p.quoteTick) && !st.inInterp() && st&stateJSXMask == 0 {
			if k := strings.IndexByte(src, '`'); k >= 0 {
				body := src[:k]
				if strings.IndexByte(body, '\\') < 0 && strings.Index(body, "${") < 0 {
					dst = pushSpan(dst, 0, k+1, String)
					i = k + 1
					st = 0
				} else {
					return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, slab.TokenMax)
				}
			} else if strings.IndexByte(src, '\\') < 0 && strings.Index(src, "${") < 0 {
				if n > 0 {
					dst = pushSpan(dst, 0, n, String)
				}
				return dst, st
			} else {
				return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, slab.TokenMax)
			}
		} else {
			return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, slab.TokenMax)
		}
	}

	first := 0
	for first < n && (src[first] == ' ' || src[first] == '\t') {
		first++
	}
	if i == 0 {
		if first >= n || src[first] == '\r' {
			return dst, st & stateExpr
		}
		i = first
	}

	baseLen := len(dst)
	disp := &p.dispatch
	tab := p.wordTab
	wmask := p.wordMask
	wbase := p.wordBase

	var braceDepth uint8
	maybeTypeDecl := false
	afterCase := false
	exprKnown := false
	exprVal := scanState(0)
	hasToken := false

	var end int
	var cls Class
	for i < n {
		c := src[i]
		dc := uint8(dispIdent)
		if c < 128 {
			dc = disp[c]
		}
		switch dc {
		case dispSpace:
			i++
			for i < n && (src[i] == ' ' || src[i] == '\t') {
				i++
			}
			continue
		case dispIdent:
			end = i + 1
			for end < n && identContTable[src[end]] {
				end++
			}
			ln := end - i
			prevDecl := maybeTypeDecl
			maybeTypeDecl = false
			hasToken = true
			exprKnown = true
			exprVal = 0

			if ln <= 31 && p.wordLenMask[c&31]&(uint32(1)<<uint(ln)) != 0 {
				w := src[i:end]
				h := wordHash(w)
				tagLen := (h>>wsTagShift)<<wsTagShift | uint32(ln)<<wsLenShift
				e := tab[h&wmask]
				var isDecl, hit bool
				if e != 0 {
					if e&wsTagLenM == tagLen && e&0x1f != uint32(ctxSentinel) {
						off := (e >> wsOffShift) & wsOffMask
						if wbase[off:off+uint32(ln)] == w {
							cls = Class(e & 0x1f)
							isDecl = e&wsTypeDecl != 0
							hit = true
						} else {
							cls, isDecl, hit = p.lookupWordProbe(w, h)
						}
					} else {
						cls, isDecl, hit = p.lookupWordProbe(w, h)
					}
				}
				if hit {
					if cls == ctxSentinel {
						if c2, matched := ctxClass(p, src, i, end, first); matched {
							if c2 == Keyword {
								exprKnown = false
							}
							cls = c2
							goto emit
						}
					} else {
						if cls == Keyword {
							if w == "case" {
								afterCase = true
							} else if !afterCase && end < n && (src[end] == ':' || src[end] == '?' || src[end] == ' ' || src[end] == '\t') {
								if (w != "default" || !isSwitchDefault(src, i, end, first, braceDepth)) && keyFollowsSep(src, end, ':', litJS) {
									cls = Key
								}
							}
							if cls == Keyword {
								exprKnown = false
							}
						}
						maybeTypeDecl = isDecl
						goto emit
					}
				}
			}

			if !prevDecl {
				if end < n && src[end] == '(' {
					if c >= 'A' && c <= 'Z' && prevWordIs(src, i, "new") {
						cls = Type
					} else {
						cls = Function
					}
					goto emit
				}
				if c >= 'a' && c <= 'z' {
					if i > 0 && src[i-1] == '.' && (i < 2 || (src[i-2] != '.' && src[i-2] != '?')) {
						if end == n || (src[end] != '?' && src[end] != '<' && src[end] != '[' && src[end] != '`' && src[end] != '=' && src[end] != ' ' && src[end] != '\t') {
							cls = Property
							goto emit
						}
					} else {
						if end == n {
							i = end
							continue
						}
						nb := src[end]
						if nb == ':' && !afterCase && (end+1 >= n || src[end+1] != ':') {
							cls = Key
							goto emit
						}
						if nb != '<' && nb != '[' && nb != '?' && nb != ':' && nb != '=' && nb != '`' && nb != ' ' && nb != '\t' {
							i = end
							continue
						}
						if (nb == ' ' || nb == '\t') && end+1 < n {
							nb2 := src[end+1]
							if nb2 == '=' {
								k := end + 2
								for k < n && (src[k] == ' ' || src[k] == '\t') {
									k++
								}
								if k >= n || (src[k] != '(' && src[k] != 'a' && src[k] != 'f' && !(isIdentStart(src[k]) && strings.Index(src[k:], "=>") >= 0)) {
									i = end
									continue
								}
							} else if nb2 != '(' && nb2 != ':' && nb2 != '?' && nb2 != '`' && nb2 != ' ' && nb2 != '\t' {
								i = end
								continue
							}
						}
					}
				} else if c >= 'A' && c <= 'Z' && ln >= 2 {
					if src[i+1] >= 'a' && src[i+1] <= 'z' && (i == 0 || src[i-1] != '.') {
						if end == n || (src[end] != '<' && src[end] != '[' && src[end] != '?' && src[end] != ':' && src[end] != '=' && src[end] != '`' && src[end] != ' ' && src[end] != '\t') {
							cls = Type
							goto emit
						}
					} else if src[i+1] >= 'A' && src[i+1] <= 'Z' && (end == n || (src[end] != ':' && src[end] != '?' && src[end] != '=' && src[end] != '`')) {
						shouted := true
						for k := i + 2; k < end; k++ {
							ch := src[k]
							if (ch >= 'a' && ch <= 'z') || ch >= 0x80 {
								shouted = false
								break
							}
						}
						if shouted {
							cls = Constant
							goto emit
						}
					}
				}
			}

			cls = l.classify(p, src, i, end, first, braceDepth)
			if cls == Plain && end < n {
				nb := src[end]
				if nb == '=' || nb == '`' || nb == ' ' || nb == '\t' {
					j := end
					for j < n && (src[j] == ' ' || src[j] == '\t') {
						j++
					}
					if j < n && (src[j] == '=' || src[j] == '`') && jsFuncDecl(src, end) {
						cls = Function
					}
				}
			}
			if !afterCase && (cls == Plain || cls == Type) && end < n && (src[end] == ':' || src[end] == '?' || src[end] == ' ' || src[end] == '\t') && keyFollowsSep(src, end, ':', litJS) {
				cls = Key
			}
			if cls != Plain {
				goto emit
			}
			i = end
			continue

		case dispPunct:
			maybeTypeDecl = false
			hasToken = true
			if c == '.' && i+1 < n && charClass[src[i+1]]&ccDigit != 0 && dotStartsFloat(src, i) {
				end = scanNumber(src, i, litJS, true)
				exprKnown = true
				exprVal = 0
				cls = Number
				goto emit
			}
			switch c {
			case '{':
				braceDepth++
				afterCase = false
				exprKnown = true
				exprVal = stateExpr
			case '}':
				if braceDepth > 0 {
					braceDepth--
				}
				afterCase = false
				exprKnown = false
			case '(', '[', ',', ';':
				if c == ';' {
					afterCase = false
				}
				exprKnown = true
				exprVal = stateExpr
			default:
				exprKnown = true
				exprVal = 0
			}
			end = i + 1
			cls = Punct
			goto emit

		case dispOp:
			maybeTypeDecl = false
			hasToken = true
			if c == '?' && (i+1 >= n || (src[i+1] != '?' && src[i+1] != '.' && src[i+1] != ']' && src[i+1] != ',')) {
				return l.lineJSPrepared(p, dst[:baseLen], src, 0, st, dels, nil, 0, slab.TokenMax)
			}
			end = i + 1
			if c == '?' {
				if end < n && src[end] == '?' {
					end++
					if end < n && src[end] == '=' {
						end++
					}
				}
			} else if c == ':' {
				afterCase = false
				if end < n && (src[end] == ':' || src[end] == '=') {
					end++
				}
			} else {
				for end < n && src[end] < 128 && disp[src[end]] == dispOp && src[end] != '?' && src[end] != ':' {
					end++
				}
			}
			exprKnown = true
			exprVal = stateExpr
			if end-i == 2 && ((src[i] == '+' && src[i+1] == '+') || (src[i] == '-' && src[i+1] == '-')) {
				exprKnown = false
			}
			cls = Operator
			goto emit

		case dispDigit:
			maybeTypeDecl = false
			hasToken = true
			exprKnown = true
			exprVal = 0
			end = scanFastNum(src, i, litJS, true)
			cls = Number
			goto emit

		case dispQuote:
			maybeTypeDecl = false
			hasToken = true
			exprKnown = true
			exprVal = 0
			if k := strings.IndexByte(src[i+1:], '"'); k >= 0 {
				if strings.IndexByte(src[i+1:i+1+k], '\\') < 0 {
					end = i + k + 2
					cls = String
					if !afterCase && end < n && (src[end] == ':' || src[end] == '?' || src[end] == ' ' || src[end] == '\t') && keyFollowsSep(src, end, ':', litJS) {
						cls = Key
					}
					goto emit
				}
				var closed bool
				dst, end, closed = scanFastQuoted(dst, src, i, '"', 0, false)
				if closed {
					i = end
					continue
				}
			}
			return l.lineJSPrepared(p, dst[:baseLen], src, 0, st, dels, nil, 0, slab.TokenMax)

		case dispOther:
			maybeTypeDecl = false
			i++
			continue

		default:
			maybeTypeDecl = false
			if c == '/' {
				if i+1 < n && src[i+1] == '/' {
					dst = pushSpan(dst, i, n, Comment)
					if !hasToken {
						return dst, st & stateExpr
					}
					if exprKnown {
						return dst, exprVal
					}
					return dst, exprCarry(src[:i], st)
				}
				if i+1 < n && src[i+1] == '*' {
					if isDocBlock(src[i:], "/*", "*/") {
						return l.lineJSPrepared(p, dst[:baseLen], src, 0, st, dels, nil, 0, slab.TokenMax)
					}
					if k := strings.Index(src[i+2:], "*/"); k >= 0 {
						end = i + 2 + k + 2
						cls = Comment
						goto emit
					}
					dst = pushSpan(dst, i, n, Comment)
					ret := stateBlock
					if !hasToken {
						ret |= st & stateExpr
					} else if exprKnown {
						ret |= exprVal
					} else {
						ret |= exprCarry(src[:i], st)
					}
					return dst, ret
				}
				if i+1 < n && src[i+1] != '=' && ((exprKnown && exprVal != 0) || (!exprKnown && exprOKAt(src, i, st))) {
					if reEnd, ok := scanRegex(src, i+1); ok {
						hasToken = true
						exprKnown = true
						exprVal = 0
						end = reEnd
						cls = String
						goto emit
					}
				}
				hasToken = true
				exprKnown = true
				exprVal = stateExpr
				end = i + 1
				if end < n && src[end] == '=' {
					end++
				}
				cls = Operator
				goto emit
			}
			if c == '\'' {
				hasToken = true
				exprKnown = true
				exprVal = 0
				if k := strings.IndexByte(src[i+1:], '\''); k >= 0 {
					if strings.IndexByte(src[i+1:i+1+k], '\\') < 0 {
						end = i + k + 2
						cls = String
						if !afterCase && end < n && (src[end] == ':' || src[end] == '?' || src[end] == ' ' || src[end] == '\t') && keyFollowsSep(src, end, ':', litJS) {
							cls = Key
						}
						goto emit
					}
					var closed bool
					dst, end, closed = scanFastQuoted(dst, src, i, '\'', 0, false)
					if closed {
						i = end
						continue
					}
				}
				return l.lineJSPrepared(p, dst[:baseLen], src, 0, st, dels, nil, 0, slab.TokenMax)
			}
			if c == '`' {
				hasToken = true
				exprKnown = true
				exprVal = 0
				if dst2, end2, closed, ok := scanFastInterp(l, p, dst, src, i, i+1, '`', true); ok {
					dst = dst2
					if !closed {
						return dst, stringState(int(p.quoteTick)-1, false)
					}
					i = end2
					continue
				}
				return l.lineJSPrepared(p, dst[:baseLen], src, 0, st, dels, nil, 0, slab.TokenMax)
			}
			if jsx && (c == '{' || c == '}') {
				hasToken = true
				if c == '{' {
					braceDepth++
					afterCase = false
					exprKnown = true
					exprVal = stateExpr
				} else {
					if braceDepth > 0 {
						braceDepth--
					}
					afterCase = false
					exprKnown = false
				}
				end = i + 1
				cls = Punct
				goto emit
			}
			if jsx && c == '<' && (i+1 >= n || (!isIdentStart(src[i+1]) && src[i+1] != '/' && src[i+1] != '>')) {
				hasToken = true
				exprKnown = true
				exprVal = stateExpr
				end = i + 1
				for end < n && (src[end] == '<' || (src[end] < 128 && disp[src[end]] == dispOp && src[end] != '?' && src[end] != ':')) {
					end++
				}
				cls = Operator
				goto emit
			}
			return l.lineJSPrepared(p, dst[:baseLen], src, 0, st, dels, nil, 0, slab.TokenMax)
		}
	emit:
		dst = append(dst, Span{int32(i), int32(end), cls})
		i = end
	}

	if !hasToken {
		return dst, st & stateExpr
	}
	if exprKnown {
		return dst, exprVal
	}
	return dst, exprCarry(src, st)
}

// lineJSONFast scans JSON and JSONC lines using SIMD strings.IndexByte and a
// single inline append tail.
func lineJSONFast(l *Language, p *prepared, dst []Span, src string, st scanState, dels *[]string) ([]Span, scanState) {
	if st != 0 {
		return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, slab.TokenMax)
	}
	n := len(src)
	baseLen := len(dst)
	i := 0
	var end int
	var cls Class
	for i < n {
		c := src[i]
		switch c {
		case ' ', '\t', '\r':
			i++
			for i < n && (src[i] == ' ' || src[i] == '\t') {
				i++
			}
			continue
		case '"':
			k := strings.IndexByte(src[i+1:], '"')
			if k < 0 || strings.IndexByte(src[i+1:i+1+k], '\\') >= 0 {
				return l.lineJSPrepared(p, dst[:baseLen], src, 0, 0, dels, nil, 0, slab.TokenMax)
			}
			end = i + k + 2
			j := end
			for j < n && (src[j] == ' ' || src[j] == '\t') {
				j++
			}
			cls = String
			if j < n && src[j] == ':' {
				cls = Key
			}
		case '{', '}', '[', ']', ',':
			end = i + 1
			cls = Punct
		case ':', '-':
			end = i + 1
			cls = Operator
		case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			end = i + 1
			for end < n && (isDigit(src[end]) || src[end] == '.' || src[end] == 'e' || src[end] == 'E' || src[end] == '+' || src[end] == '-') {
				end++
			}
			cls = Number
		case 't':
			if i+4 <= n && src[i:i+4] == "true" && (i+4 == n || !identContTable[src[i+4]]) {
				end = i + 4
				cls = Boolean
				break
			}
			for i < n && identContTable[src[i]] {
				i++
			}
			continue
		case 'f':
			if i+5 <= n && src[i:i+5] == "false" && (i+5 == n || !identContTable[src[i+5]]) {
				end = i + 5
				cls = Boolean
				break
			}
			for i < n && identContTable[src[i]] {
				i++
			}
			continue
		case 'n':
			if i+4 <= n && src[i:i+4] == "null" && (i+4 == n || !identContTable[src[i+4]]) {
				end = i + 4
				cls = Constant
				break
			}
			for i < n && identContTable[src[i]] {
				i++
			}
			continue
		case '/':
			if i+1 < n && src[i+1] == '/' {
				return append(dst, Span{int32(i), int32(n), Comment}), 0
			}
			if i+1 < n && src[i+1] == '*' {
				if k := strings.Index(src[i+2:], "*/"); k >= 0 {
					end = i + 2 + k + 2
					cls = Comment
					break
				}
				return pushSpan(dst, i, n, Comment), stateBlock
			}
			end = i + 1
			cls = Operator
		default:
			if isIdentStart(c) {
				i++
				for i < n && identContTable[src[i]] {
					i++
				}
				continue
			}
			if isOp(c) {
				end = i + 1
				cls = Operator
				break
			}
			if isPunct(c) {
				end = i + 1
				cls = Punct
				break
			}
			i++
			continue
		}
		dst = append(dst, Span{int32(i), int32(end), cls})
		i = end
	}
	return dst, 0
}

// lineYAMLFast scans YAML lines directly using a single inline append tail.
func lineYAMLFast(l *Language, p *prepared, dst []Span, src string, st scanState, dels *[]string) ([]Span, scanState) {
	n := len(src)
	if st != 0 {
		if st.inBlockScalar() {
			first := 0
			for first < n && (src[first] == ' ' || src[first] == '\t') {
				first++
			}
			if first == n || src[first] == '\r' {
				return dst, st
			}
			if first >= st.indent() {
				return pushSpan(dst, first, n, String), st
			}
		} else {
			return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, slab.TokenMax)
		}
	}
	first := 0
	for first < n && (src[first] == ' ' || src[first] == '\t') {
		first++
	}
	if first >= n || src[first] == '\r' {
		return dst, 0
	}
	baseLen := len(dst)
	i := first
	c0 := src[i]
	if c0 == '#' {
		return append(dst, Span{int32(i), int32(n), Comment}), 0
	}
	if i+3 <= n && ((c0 == '-' && src[i:i+3] == "---") || (c0 == '.' && src[i:i+3] == "...")) &&
		(i+3 == n || isSpaceByte(src[i+3]) || src[i+3] == '\r') {
		dst = pushSpan(dst, i, i+3, Punct)
		i += 3
	}
	var end int
	var cls Class
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		switch c {
		case '#':
			if i == first || isSpaceByte(src[i-1]) {
				return append(dst, Span{int32(i), int32(n), Comment}), 0
			}
			i++
			continue
		case '"':
			k := strings.IndexByte(src[i+1:], '"')
			if k < 0 || strings.IndexByte(src[i+1:i+1+k], '\\') >= 0 {
				return l.lineJSPrepared(p, dst[:baseLen], src, 0, 0, dels, nil, 0, slab.TokenMax)
			}
			end = i + k + 2
			cls = String
			if keyFollowsYAML(src, end) {
				cls = Key
			}
		case '\'':
			if i > first {
				prev := src[i-1]
				if !isSpaceByte(prev) && prev != ':' && prev != '=' && prev != '[' && prev != ',' && prev != '{' && prev != '-' {
					i++
					continue
				}
			}
			k := strings.IndexByte(src[i+1:], '\'')
			if k < 0 || (i+k+2 < n && src[i+k+2] == '\'') {
				return l.lineJSPrepared(p, dst[:baseLen], src, 0, 0, dels, nil, 0, slab.TokenMax)
			}
			end = i + k + 2
			cls = String
			if keyFollowsYAML(src, end) {
				cls = Key
			}
		case '|', '>':
			if afterYAMLValueStart(src, i) {
				return l.lineJSPrepared(p, dst[:baseLen], src, 0, 0, dels, nil, 0, slab.TokenMax)
			}
			end = i + 1
			cls = Operator
		case '&', '*':
			if i+1 < n && isIdentStart(src[i+1]) {
				end = i + 2
				for end < n && (identContTable[src[end]] || src[end] == '-') {
					end++
				}
				cls = Tag
				break
			}
			end = i + 1
			cls = Operator
		case '!':
			if i+1 < n && !isSpaceByte(src[i+1]) && src[i+1] != '\r' {
				end = i + 1
				for end < n && !isSpaceByte(src[end]) && src[end] != ',' && src[end] != ']' && src[end] != '}' && src[end] != '\r' {
					end++
				}
				cls = Tag
				break
			}
			end = i + 1
			cls = Operator
		case '{', '}', '[', ']', ',':
			end = i + 1
			cls = Punct
		case ':', '-':
			end = i + 1
			for end < n && isOp(src[end]) && src[end] != '#' && src[end] != '&' && src[end] != '*' && src[end] != '!' && src[end] != '|' && src[end] != '>' {
				end++
			}
			cls = Operator
		case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			end = scanFastNum(src, i, litYAML, false)
			cls = Number
		default:
			if isIdentStart(c) {
				end = i + 1
				for end < n && (identContTable[src[end]] || src[end] == '-') {
					end++
				}
				cls = String
				if end < n && (src[end] == ':' || src[end] == ' ' || src[end] == '\t') && keyFollowsYAML(src, end) {
					cls = Key
				} else if end < n && yamlScalarCont(src, end) {
					end = scanYAMLScalarTail(src, end)
				} else if end-i <= 5 && p.wordLenMask[c&31]&(uint32(1)<<uint(end-i)) != 0 {
					if c2, ok := p.lookupWord(src[i:end]); ok {
						cls = c2
					}
				}
				break
			}
			if c == '.' && i+1 < n && (src[i+1] == '/' || src[i+1] == '.') {
				end = scanYAMLScalarTail(src, i+1)
				cls = String
				break
			}
			if isOp(c) {
				end = i + 1
				cls = Operator
				break
			}
			if isPunct(c) {
				end = i + 1
				cls = Punct
				break
			}
			i++
			continue
		}
		dst = append(dst, Span{int32(i), int32(end), cls})
		i = end
	}
	return dst, 0
}

// lineTOMLFast scans TOML lines directly using a single inline append tail.
func lineTOMLFast(l *Language, p *prepared, dst []Span, src string, st scanState, dels *[]string) ([]Span, scanState) {
	if st != 0 {
		return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, slab.TokenMax)
	}
	n := len(src)
	baseLen := len(dst)
	i := 0
	for i < n && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	if i >= n || src[i] == '\r' {
		return dst, 0
	}
	if src[i] == '#' {
		return append(dst, Span{int32(i), int32(n), Comment}), 0
	}
	if src[i] == '[' {
		openEnd := i + 1
		dbl := openEnd < n && src[openEnd] == '['
		if dbl {
			openEnd++
		}
		if closeAt := strings.IndexByte(src[openEnd:], ']'); closeAt >= 0 {
			closeAt += openEnd
			closeEnd := closeAt + 1
			ok := !dbl || (closeEnd < n && src[closeEnd] == ']')
			if dbl && ok {
				closeEnd++
			}
			if ok && strings.IndexByte(src[openEnd:closeAt], '"') < 0 && strings.IndexByte(src[openEnd:closeAt], '\'') < 0 {
				rest := closeEnd
				for rest < n && (src[rest] == ' ' || src[rest] == '\t' || src[rest] == '\r') {
					rest++
				}
				if rest == n || src[rest] == '#' {
					dst = append(dst, Span{int32(i), int32(openEnd), Punct})
					for k := openEnd; k < closeAt; {
						if src[k] == ' ' || src[k] == '\t' {
							k++
							continue
						}
						if src[k] == '.' {
							dst = append(dst, Span{int32(k), int32(k + 1), Punct})
							k++
							continue
						}
						s0 := k
						for k < closeAt && src[k] != '.' && src[k] != ' ' && src[k] != '\t' {
							k++
						}
						dst = append(dst, Span{int32(s0), int32(k), Key})
					}
					dst = append(dst, Span{int32(closeAt), int32(closeEnd), Punct})
					if rest < n {
						dst = append(dst, Span{int32(rest), int32(n), Comment})
					}
					return dst, 0
				}
			}
		}
		if end, ok := scanTOMLSection(&dst, src, i); ok {
			i = end
		}
	}
	var end int
	var cls Class
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		switch c {
		case '#':
			return append(dst, Span{int32(i), int32(n), Comment}), 0
		case '"', '\'':
			if i+2 < n && src[i+1] == c && src[i+2] == c {
				return l.lineJSPrepared(p, dst[:baseLen], src, 0, 0, dels, nil, 0, slab.TokenMax)
			}
			k := strings.IndexByte(src[i+1:], c)
			if k < 0 || (c == '"' && strings.IndexByte(src[i+1:i+1+k], '\\') >= 0) {
				return l.lineJSPrepared(p, dst[:baseLen], src, 0, 0, dels, nil, 0, slab.TokenMax)
			}
			end = i + k + 2
			cls = String
			j := end
			for j < n && (src[j] == ' ' || src[j] == '\t') {
				j++
			}
			if j < n && src[j] == '=' && (j+1 >= n || src[j+1] != '=') {
				cls = Key
			}
		case '{', '}', '[', ']', ',', '.':
			end = i + 1
			cls = Punct
		case '=', '+', '-':
			end = i + 1
			cls = Operator
		case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			end = scanFastNum(src, i, litTOML, false)
			cls = Number
		default:
			if isIdentStart(c) {
				end = i + 1
				for end < n && (identContTable[src[end]] || src[end] == '-') {
					end++
				}
				j := end
				for j < n && (src[j] == ' ' || src[j] == '\t') {
					j++
				}
				if j < n && src[j] == '=' && (j+1 >= n || src[j+1] != '=') {
					cls = Key
					break
				}
				if (c == 't' && end-i == 4 && src[i:end] == "true") || (c == 'f' && end-i == 5 && src[i:end] == "false") {
					cls = Boolean
					break
				}
				i = end
				continue
			}
			if isOp(c) {
				end = i + 1
				cls = Operator
				break
			}
			if isPunct(c) {
				end = i + 1
				cls = Punct
				break
			}
			i++
			continue
		}
		dst = append(dst, Span{int32(i), int32(end), cls})
		i = end
	}
	return dst, 0
}

// lineShellFast scans POSIX/Bash shell lines directly using a single inline
// append tail.
func lineShellFast(l *Language, p *prepared, dst []Span, src string, st scanState, dels *[]string, hds **heredocSet) ([]Span, scanState) {
	if st != 0 {
		return l.scanLine(dst, src, st, dels, hds, slab.TokenMax)
	}
	n := len(src)
	first := 0
	for first < n && (src[first] == ' ' || src[first] == '\t') {
		first++
	}
	if first >= n || src[first] == '\r' {
		return dst, 0
	}
	if src[first] == '#' {
		return append(dst, Span{int32(first), int32(n), Comment}), 0
	}
	baseLen := len(dst)
	var retSt scanState
	tab := p.wordTab
	wmask := p.wordMask
	wbase := p.wordBase
	i := first
	var end int
	var cls Class
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		switch c {
		case '#':
			if i == first || isSpaceByte(src[i-1]) || src[i-1] == ';' || src[i-1] == '|' || src[i-1] == '&' {
				return append(dst, Span{int32(i), int32(n), Comment}), retSt
			}
			i++
			continue
		case '\'', '"':
			k := strings.IndexByte(src[i+1:], c)
			if k < 0 || (c == '"' && (strings.IndexByte(src[i+1:i+1+k], '\\') >= 0 || strings.IndexByte(src[i+1:i+1+k], '$') >= 0)) {
				return l.scanLine(dst[:baseLen], src, 0, dels, hds, slab.TokenMax)
			}
			end = i + k + 2
			cls = String
		case '$':
			if i+1 < n {
				nc := src[i+1]
				if nc == '{' || nc == '\'' {
					return l.scanLine(dst[:baseLen], src, 0, dels, hds, slab.TokenMax)
				}
				if end = scanVar(src, i, false); end > 0 {
					cls = Constant
					break
				}
			}
			i++
			continue
		case '<':
			if i+1 < n && src[i+1] == '<' {
				if word, fl, opEnd, strStart, strEnd, ok := parseHeredoc(hdShell, src, i); ok && hds != nil {
					if *hds == nil {
						*hds = new(heredocSet)
					}
					if slot := (*hds).open(word, fl); slot >= 0 {
						dst = pushSpan(dst, i, opEnd, Operator)
						dst = pushSpan(dst, strStart, strEnd, String)
						retSt |= stateHeredoc
						i = strEnd
						continue
					}
				}
			}
			end = i + 1
			for end < n && isOp(src[end]) {
				end++
			}
			cls = Operator
		case '\\':
			if i+1 < n && src[i+1] != '\r' && src[i+1] != '\n' {
				next := src[i+1]
				if next >= 128 {
					return l.scanLine(dst[:baseLen], src, 0, dels, hds, slab.TokenMax)
				}
				if next == '\'' || next == '"' || next == '\\' || next == '$' || next == '`' || next == ' ' {
					end = i + 2
					cls = Escape
					break
				}
				i += 2
				continue
			}
			i++
			continue
		case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			end = scanFastNum(src, i, litShell, false)
			cls = Number
		default:
			if charClass[c]&ccIdentStart != 0 {
				end = i + 1
				for end < n && identContTable[src[end]] {
					end++
				}
				ln := end - i
				cls = Plain
				if ln <= 31 && p.wordLenMask[c&31]&(uint32(1)<<uint(ln)) != 0 {
					w := src[i:end]
					h := wordHash(w)
					tagLen := (h>>wsTagShift)<<wsTagShift | uint32(ln)<<wsLenShift
					e := tab[h&wmask]
					if e != 0 {
						if e&wsTagLenM == tagLen && e&0x1f != uint32(ctxSentinel) {
							off := (e >> wsOffShift) & wsOffMask
							if wbase[off:off+uint32(ln)] == w {
								cls = Class(e & 0x1f)
							} else {
								cls, _, _ = p.lookupWordProbe(w, h)
							}
						} else {
							cls, _, _ = p.lookupWordProbe(w, h)
						}
					}
				}
				if cls == Plain && end < n {
					if src[end] == '=' && (end+1 >= n || src[end+1] != '=') &&
						(i == first || isSpaceByte(src[i-1]) || src[i-1] == ';' || src[i-1] == '&' || src[i-1] == '|') {
						cls = Key
					} else if src[end] == '(' {
						cls = Function
					}
				}
				if cls != Plain {
					break
				}
				i = end
				continue
			}
			if charClass[c]&ccPunct != 0 {
				end = i + 1
				cls = Punct
				break
			}
			if charClass[c]&ccOp != 0 {
				end = i + 1
				for end < n && charClass[src[end]]&ccOp != 0 {
					end++
				}
				cls = Operator
				break
			}
			i++
			continue
		}
		dst = append(dst, Span{int32(i), int32(end), cls})
		i = end
	}
	return dst, retSt
}

// lineMarkdownFast scans non-fenced Markdown lines without entering the embed
// host scanner, using mdPlain and a single inline append tail.
func lineMarkdownFast(dst []Span, src string) ([]Span, scanState) {
	n := len(src)
	first := 0
	for first < n && (src[first] == ' ' || src[first] == '\t') {
		first++
	}
	if first >= n || src[first] == '\r' {
		return dst, 0
	}
	if src[first] == '#' {
		return append(dst, Span{int32(first), int32(n), Keyword}), 0
	}
	i := first
	if c0 := src[i]; c0 == '>' || ((c0 == '-' || c0 == '+' || c0 == '*') && i+1 < n && isSpaceByte(src[i+1])) {
		dst = append(dst, Span{int32(i), int32(i + 1), Operator})
		i++
	}
	var end int
	var cls Class
	for i < n {
		for i < n && src[i] < 128 && mdPlain[src[i]] {
			i++
		}
		if i >= n {
			break
		}
		c := src[i]
		if c >= 128 || c == '\r' {
			i++
			continue
		}
		switch c {
		case '`':
			if end = scanMarkdownCode(src, i); end > 0 {
				cls = String
				break
			}
			i++
			continue
		case '\\':
			if i+1 < n && isASCIIPunct(src[i+1]) {
				end = i + 2
				cls = Escape
				break
			}
			i++
			continue
		case '*', '_':
			if end = scanMarkdownEmph(src, i); end > 0 {
				cls = String
				break
			}
			i++
			continue
		default:
			i++
			continue
		}
		dst = append(dst, Span{int32(i), int32(end), cls})
		i = end
	}
	return dst, 0
}
