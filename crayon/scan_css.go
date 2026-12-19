package crayon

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
			if k := strIndex(src, "*/"); k >= 0 {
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
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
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
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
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
					return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
				}
				if uint(pos) < uint(len(out)) {
					out[pos] = Span{int32(i), int32(n), Comment}
					return out[:pos+1], 0
				}
				return appendSpanGrow(out, i, n, Comment), 0
			}
			if uint(i+1) < uint(n) && src[i+1] == '*' {
				if p.has(pfDocBlock) && isDocBlock(src[i:], "/*", "*/") {
					return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
				}
				if k := strIndex(src[i+2:], "*/"); k >= 0 {
					end = i + 2 + k + 2
					cls = Comment
					goto emit
				}
				dst = pushSpan(out[:pos], i, n, Comment)
				return dst, stateBlock
			}
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
		case '"', '\'':
			q := c
			j := i + 1
			for uint(j) < uint(n) {
				b := src[j]
				if b == '\\' {
					return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
				}
				if b == q {
					break
				}
				j++
			}
			if uint(j) >= uint(n) {
				return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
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
				out, pos = appendSpanAt(out, pos, i, i+1, Punct)
				i++
				end = e
				cls = String
				goto emit
			}
			e := i + 1
			for uint(e) < uint(n) && (identContTable[src[e]] || src[e] == '-') {
				e++
			}
			if e > i+1 {
				out, pos = appendSpanAt(out, pos, i, i+1, Punct)
				i++
				end = e
				cls = Property
				goto emit
			}
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
		case '-':
			if uint(i+2) < uint(n) && src[i+1] == '-' && isIdentStart(src[i+2]) {
				end = i + 3
				for uint(end) < uint(n) && (identContTable[src[end]] ||
					(src[end] == '-' && uint(end)+1 < uint(n) && identContTable[src[end+1]])) {
					end++
				}
				cls = Constant
				if keyFollowsCSS(src, end) {
					cls = Key
				}
				goto emit
			}
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
		case '@':
			if uint(i+1) < uint(n) && isIdentStart(src[i+1]) {
				end = i + 2
				for uint(end) < uint(n) && (identContTable[src[end]] ||
					(src[end] == '-' && uint(end)+1 < uint(n) && identContTable[src[end+1]])) {
					end++
				}
				cls = Keyword
				goto emit
			}
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
		case '$':
			if e := scanVar(src, i, p.has(pfVars)); e > 0 {
				end = e
				cls = Constant
				if c2, ok := p.lookupWord(src[i:end]); ok {
					cls = c2
				}
				goto emit
			}
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
		case '!':
			if foldAt(src, i+1, "important") && (i+10 == n || !isIdentCont(src[i+10])) {
				end = i + 10
				cls = Keyword
				goto emit
			}
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
		}
		switch disp[c] {
		case dispSpace:
			i++
			continue
		case dispIdent:
			end = i + 1
			if hyphen {
				for uint(end) < uint(n) && (identContTable[src[end]] ||
					(src[end] == '-' && uint(end)+1 < uint(n) && identContTable[src[end+1]])) {
					end++
				}
			} else {
				for uint(end) < uint(n) && identContTable[src[end]] {
					end++
				}
			}
			cls = Plain
			if ln := end - i; ln <= 31 && p.wordLenMask[c&63]&wordLenBit(ln) != 0 {
				if c2, ok := p.lookupWord(src[i:end]); ok {
					cls = c2
				}
			}
			if lits&litCSS != 0 && (cls == Plain || cls == Type ||
				(i > 0 && (src[i-1] == '.' || src[i-1] == ':' || src[i-1] == '['))) {
				switch {
				case i > 0 && src[i-1] == '.':
					cls = Property
				case i > 0 && (src[i-1] == ':' || src[i-1] == '['):
					if src[i-1] == '[' {
						cls = Attribute
					} else if cssPseudoFollow(src, end, n) {
						cls = Attribute
					}
				default:
					e := end - i
					if e >= 2 && e <= 3 && (c == 'a' || c == 'o' || c == 'n') && cssMediaLogical(src, i, end, n) {
						cls = Keyword
					} else if uint(end) < uint(n) {
						nb := src[end]
						if nb == '(' || ((nb == ' ' || nb == '\t') && cssSpacedCall(src, end, n)) {
							if e == 3 && src[i:end] == "url" {
								var emitted bool
								var dst2 []Span
								var nextI int
								dst2, cls, nextI, emitted = scanCSSIdent(out[:pos], src, i, end, cls, emitAll)
								if emitted {
									out = dst2[:cap(dst2)]
									pos = len(dst2)
									i = nextI
									continue
								}
							} else {
								cls = Function
							}
						}
					}
					if cls == Plain && cssAtNamespaceBefore(src, i) {
						cls = Property
					}
				}
			}
			if keySep != 0 && lits&litCSS != 0 && (cls == Plain || cls == Type) {
				k := end
				for uint(k) < uint(n) && (src[k] == ' ' || src[k] == '\t') {
					k++
				}
				if uint(k) < uint(n) && src[k] == ':' && (uint(k)+1 >= uint(n) || src[k+1] != ':') &&
					(uint(k)+2 >= uint(n) || src[k+1] != '/' || src[k+2] != '/') {
					if uint(k)+1 >= uint(n) || isSpaceByte(src[k+1]) || src[k+1] == '\r' {
						cls = Key
					} else {
						for t := k + 1; uint(t) < uint(n); t++ {
							if src[t] == ';' || src[t] == '}' {
								cls = Key
								break
							}
							if src[t] == '{' {
								break
							}
						}
					}
				}
				if cls == Plain && cssSelectorFollow(src, end, n) && cssSelectorName(src, i, end, n) {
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
				numEnd := scanFastNum(src, i, lits&^litCSS, numSuffix)
				unitEnd := cssUnitEnd(src, numEnd)
				out, pos = appendSpanAt(out, pos, i, numEnd, Number)
				if unitEnd > numEnd {
					out, pos = appendSpanAt(out, pos, numEnd, unitEnd, Type)
				}
				i = unitEnd
				continue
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
			numEnd := scanFastNum(src, i, lits&^litCSS, numSuffix)
			unitEnd := cssUnitEnd(src, numEnd)
			out, pos = appendSpanAt(out, pos, i, numEnd, Number)
			if unitEnd > numEnd {
				out, pos = appendSpanAt(out, pos, numEnd, unitEnd, Type)
			}
			i = unitEnd
			continue
		default:
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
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
