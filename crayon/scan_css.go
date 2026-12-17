package crayon

import (
	"strings"

	"samouly.fun/twig/crayon/internal/slab"
)

// lineCSSFast is a register-resident single-line scanner for CSS. It mirrors
// the generic scanner's CSS rules for comments, strings, numbers, identifiers,
// selectors, custom properties, at-rules, hex colors, and url() calls, falling
// back to the generic scanner for unusual constructs and multiline resume
// states.
func lineCSSFast(l *Language, p *prepared, dst []Span, src string, st scanState, dels *[]string) ([]Span, scanState) {
	n := len(src)
	i := 0
	origBase := dst[:]
	origSt := st
	if st != 0 {
		if st.inBlock() && !st.doc() && !st.raw() && !st.inString() && !st.isInterp() {
			if k := strings.Index(src, "*/"); k >= 0 {
				dst = pushSpan(dst, 0, k+2, Comment)
				i = k + 2
				st = 0
			} else {
				if n > 0 {
					dst = pushSpan(dst, 0, n, Comment)
				}
				return dst, stateBlock
			}
		} else {
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, slab.TokenMax)
		}
	}

	first := 0
	for uint(first) < uint(n) && (src[first] == ' ' || src[first] == '\t') {
		first++
	}
	if i == 0 {
		if uint(first) >= uint(n) || src[first] == '\r' {
			return dst, 0
		}
		i = first
	}

	out := dst[:cap(dst)]
	base := dst[:]
	pos := len(base)
	disp := &p.dispatch
	hyphen := p.has(pfHyphen)
	lits := p.lits
	keySep := p.keySep
	numSuffix := p.has(pfNumSuffix)

	var end int
	var cls Class
	for uint(i) < uint(n) {
		c := src[i]
		if c == '?' {
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, slab.TokenMax)
		}
		switch c {
		case ' ', '\t', '\r':
			i++
			for uint(i) < uint(n) && (src[i] == ' ' || src[i] == '\t' || src[i] == '\r') {
				i++
			}
			continue
		case '/':
			if uint(i+1) < uint(n) && src[i+1] == '/' {
				if i > 0 && src[i-1] == ':' {
					return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, slab.TokenMax)
				}
				if uint(pos) < uint(len(out)) {
					out[pos] = Span{int32(i), int32(n), Comment}
					return out[:pos+1], 0
				}
				return appendSpanGrow(out, i, n, Comment), 0
			}
			if uint(i+1) < uint(n) && src[i+1] == '*' {
				if p.has(pfDocBlock) && isDocBlock(src[i:], "/*", "*/") {
					return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, slab.TokenMax)
				}
				if k := strings.Index(src[i+2:], "*/"); k >= 0 {
					end = i + 2 + k + 2
					cls = Comment
					goto emit
				}
				dst = pushSpan(out[:pos], i, n, Comment)
				return dst, stateBlock
			}
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, slab.TokenMax)
		case '"', '\'':
			q := c
			j := i + 1
			for uint(j) < uint(n) {
				b := src[j]
				if b == '\\' {
					return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, slab.TokenMax)
				}
				if b == q {
					break
				}
				j++
			}
			if uint(j) >= uint(n) {
				return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, slab.TokenMax)
			}
			end = j + 1
			if keySep != 0 && keyFollows(src, end, keySep) {
				cls = Key
			} else {
				cls = String
			}
			goto emit
		case '#':
			if e := scanHexColor(src, i); e > 0 {
				end = e
				cls = Constant
				goto emit
			}
			e := i + 1
			for uint(e) < uint(n) && (identContTable[src[e]] || src[e] == '-') {
				e++
			}
			if e > i+1 {
				end = e
				cls = Key
				goto emit
			}
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, slab.TokenMax)
		case '-':
			if uint(i+2) < uint(n) && src[i+1] == '-' && isIdentStart(src[i+2]) {
				end = scanIdent(src, i+2, true, 0)
				cls = Constant
				if keyFollowsCSS(src, end) {
					cls = Key
				}
				goto emit
			}
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, slab.TokenMax)
		case '@':
			if uint(i+1) < uint(n) && isIdentStart(src[i+1]) {
				end = scanIdent(src, i+1, true, 0)
				cls = Keyword
				goto emit
			}
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, slab.TokenMax)
		case '$':
			if e := scanVar(src, i, p.has(pfVars)); e > 0 {
				end = e
				cls = Constant
				if c2, ok := p.lookupWord(src[i:end]); ok {
					cls = c2
				}
				goto emit
			}
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, slab.TokenMax)
		case '!':
			if foldAt(src, i+1, "important") && (i+10 == n || !isIdentCont(src[i+10])) {
				end = i + 10
				cls = Keyword
				goto emit
			}
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, slab.TokenMax)
		}
		switch disp[c] {
		case dispSpace:
			i++
			continue
		case dispIdent:
			end = scanIdent(src, i, hyphen, lits)
			cls = Plain
			if ln := end - i; ln <= 31 && p.wordLenMask[c&63]&wordLenBit(ln) != 0 {
				if c2, ok := p.lookupWord(src[i:end]); ok {
					cls = c2
				}
			}
			if lits&litCSS != 0 && (cls == Plain || cls == Type) {
				var emitted bool
				var dst2 []Span
				var nextI int
				dst2, cls, nextI, emitted = scanCSSIdent(out[:pos], src, i, end, cls, slab.TokenMax)
				if emitted {
					out = dst2[:cap(dst2)]
					pos = len(dst2)
					i = nextI
					continue
				}
			}
			if keySep != 0 && lits&litCSS != 0 && (cls == Plain || cls == Type) {
				if keyFollowsCSS(src, end) {
					cls = Key
				} else if cls == Plain && cssSelectorFollow(src, end, n) && cssSelectorName(src, i, end, n) {
					cls = Tag
				}
			}
			if cls == Plain {
				i = end
				continue
			}
			goto emit
		case dispPunct:
			if c == '.' && uint(i+1) < uint(n) && charClass[src[i+1]]&ccDigit != 0 && dotStartsFloat(src, i) {
				end = scanNumber(src, i, lits, numSuffix)
				cls = Number
				goto emit
			}
			end = i + 1
			cls = Punct
			goto emit
		case dispOp:
			end = i + 1
			if uint(end) < uint(n) && src[end] == c && (c == '<' || c == '>' || c == ':') {
				end++
			}
			for uint(end) < uint(n) {
				nb := src[end]
				if disp[nb] == dispOp {
					end++
					continue
				}
				if nb == '/' && !p.has(pfRegex) &&
					(end+1 >= n || (src[end+1] != '/' && src[end+1] != '*' && (!p.has(pfHasBlockAlt) || l.blockAltPair()[0][0] != '/' || src[end+1] != l.blockAltPair()[0][1]))) {
					end++
					continue
				}
				break
			}
			cls = Operator
			goto emit
		case dispDigit:
			end = scanNumber(src, i, lits, numSuffix)
			cls = Number
			goto emit
		default:
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, slab.TokenMax)
		}
	emit:
		if uint(pos) < uint(len(out)) {
			out[pos] = Span{int32(i), int32(end), cls}
			pos++
		} else {
			dst = appendSpanGrow(out, i, end, cls)
			out = dst[:cap(dst)]
			pos = len(dst)
		}
		i = end
	}
	return out[:pos], 0
}
