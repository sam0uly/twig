package crayon

// lineMarkup scans a line of a markup language: HTML, XML, a Vue, Svelte, or
// Astro component, or a template page. It is kept out of lineJS so non-markup
// languages pay nothing for tags, CDATA, mustaches, or template expressions.
func (l *Language) lineMarkup(dst []Span, src string, st scanState, maxEmit int) ([]Span, scanState, bool) {
	p := l.prepared()
	n := len(src)
	i := 0

	hf := p.flags
	blockOpen, blockClose, hasBlock := p.blockOpen, p.blockClose, hf&pfHasBlock != 0
	rules := l.stringRules()
	hyphen := hf&pfHyphen != 0
	mustache, vue := hf&pfMustache != 0, hf&pfVue != 0
	braceExpr := hf&(pfSvelte|pfHeex|pfAstro) != 0
	heex := hf&pfHeex != 0
	embedTag := l.embed == embHtml
	embedded := false
	plainHost := l == phpPageLang || l == erbLang || l == jinjaLang
	if plainHost {
		maxEmit = -1
	}
	rawTags := l == htmlLang || l == astroLang
	var openRawTag byte

	// Resume whatever the previous line left open.
	switch {
	case st.inBlock():
		var closed bool
		dst, i, closed = scanBlockComment(dst, src, 0, 0, blockClose, Comment, maxEmit)
		if !closed {
			return dst, st, false
		}
		st = 0
	case st.raw():
		if rawTags {
			// Resume raw script/style text (no embedded highlighting).
			closeName := "script"
			if st.doc() {
				closeName = "style"
			}
			closeTag := "</" + closeName
			if k := foldIndexAfter(src, 0, closeTag, true); k >= 0 {
				dst = emitCold(dst, k, k+2, Punct, maxEmit)
				nameEnd := k + 2 + len(closeName)
				if nameEnd <= n {
					dst = emitCold(dst, k+2, nameEnd, Tag, maxEmit)
					if gt := strIndexByte(src[nameEnd:], '>'); gt >= 0 {
						dst = emitCold(dst, nameEnd+gt, nameEnd+gt+1, Punct, maxEmit)
						i = nameEnd + gt + 1
					} else {
						i = nameEnd
					}
				} else {
					i = n
				}
				st = 0
			} else {
				return dst, st, false
			}
		} else {
			// Resume an open <![CDATA[ ... ]]> section.
			var closed bool
			dst, i, closed = scanCDATA(dst, src, 0, maxEmit)
			if !closed {
				return dst, st, false
			}
			st = 0
		}
	case st.inString():
		if idx := st.rule() - 1; idx >= 0 && idx < len(rules) {
			var closed bool
			dst, i, closed = scanEmitString(dst, l, src, 0, 0, &rules[idx], st.triple(), false, maxEmit)
			if !closed {
				return dst, st, false
			}
		}
		st &^= stateOpenMask
	}

	out := dst[:cap(dst)]
	pos := len(dst)
	inTag := st.inTag()
	attrVue := false

	for uint(i) < uint(n) {
		c := src[i]

		if c == ' ' || c == '\t' || c == '\r' {
			i++
			for uint(i) < uint(n) && (src[i] == ' ' || src[i] == '\t' || src[i] == '\r') {
				i++
			}
			continue
		}
		if hasBlock && c == blockOpen[0] &&
			(uint(i)+uint(len(blockOpen)) <= uint(n)) && strHasPrefix(src[i:], blockOpen) {
			if k := strIndex(src[i+len(blockOpen):], blockClose); k >= 0 {
				end := i + len(blockOpen) + k + len(blockClose)
				if i <= maxEmit {
					if heex && blockOpen == "<!--" {
						out, pos = appendSpanAt(out, pos, i, i+len(blockOpen), Operator)
						bodyEnd := end - len(blockClose)
						if bodyEnd > i+len(blockOpen) {
							out, pos = appendSpanAt(out, pos, i+len(blockOpen), bodyEnd, Comment)
						}
						out, pos = appendSpanAt(out, pos, bodyEnd, end, Operator)
					} else {
						out, pos = appendSpanAt(out, pos, i, end, Comment)
					}
				}
				i = end
				continue
			}
			if i <= maxEmit && i < n {
				if heex && blockOpen == "<!--" && i+len(blockOpen) < n {
					out, pos = appendSpanAt(out, pos, i, i+len(blockOpen), Operator)
					out, pos = appendSpanAt(out, pos, i+len(blockOpen), n, Comment)
				} else {
					out, pos = appendSpanAt(out, pos, i, n, Comment)
				}
			}
			return out[:pos], stateBlock, embedded
		}
		if c == '<' {
			// CDATA block: <![CDATA[ ... ]]>; DOCTYPE/PI start with <!/<? too.
			if rawTags && uint(i)+9 <= uint(n) && src[i:i+9] == "<![CDATA[" {
				i++
				continue
			}
			if uint(i)+1 < uint(n) && src[i+1] == '!' && uint(i)+9 <= uint(n) && src[i:i+9] == "<![CDATA[" {
				openEnd := i + 9
				if i <= maxEmit {
					out, pos = appendSpanAt(out, pos, i, openEnd, Keyword)
				}
				if k := strIndex(src[openEnd:], "]]>"); k >= 0 {
					end := openEnd + k
					if openEnd <= maxEmit {
						if end > openEnd {
							out, pos = appendSpanAt(out, pos, openEnd, end, String)
						}
						out, pos = appendSpanAt(out, pos, end, end+3, Punct)
					}
					i = end + 3
					continue
				}
				if openEnd <= maxEmit && openEnd < n {
					out, pos = appendSpanAt(out, pos, openEnd, n, String)
				}
				return out[:pos], stateRaw, embedded
			}
			if uint(i)+1 < uint(n) && src[i+1] == '!' && uint(i)+9 <= uint(n) &&
				foldAt(src, i+2, "doctype") && (uint(i)+9 == uint(n) || !identContTable[src[i+9]]) {
				if k := strIndexByte(src[i+2:], '>'); k >= 0 {
					gt := i + 2 + k
					if i <= maxEmit {
						if heex {
							out, pos = appendSpanAt(out, pos, i, i+2, Operator)
							if gt > i+2 {
								out, pos = appendSpanAt(out, pos, i+2, gt, Constant)
							}
						} else {
							out, pos = appendSpanAt(out, pos, i, gt, Constant)
						}
						out, pos = appendSpanAt(out, pos, gt, gt+1, Punct)
					}
					i = gt + 1
					continue
				}
				if i <= maxEmit && n > i {
					out, pos = appendSpanAt(out, pos, i, n, Constant)
				}
				i = n
				continue
			}
			start, end, cls := i, i+1, Operator
			enteredTag := false
			openRawTag = 0
			if uint(i)+1 < uint(n) && (src[i+1] == '!' || src[i+1] == '?') && uint(i)+2 < uint(n) && isIdentStart(src[i+2]) {
				if src[i+1] == '?' {
					if i <= maxEmit {
						out, pos = appendSpanAt(out, pos, i, i+2, Punct)
					}
					start = i + 2
					end = scanIdent(src, start, hyphen, 0)
					cls = Keyword
					enteredTag = true
				} else {
					end = scanIdent(src, i+2, hyphen, 0)
					cls = Constant
					enteredTag = true
				}
			} else if uint(i)+1 < uint(n) {
				j := i + 1
				closing := src[j] == '/'
				if closing {
					j++
				}
				tagStart := j
				if heex && uint(j)+1 < uint(n) && (src[j] == '.' || src[j] == ':') && isIdentStart(src[j+1]) {
					// HEEx components (<.button>) and slots (<:header>): the
					// leading punctuation is a delimiter, the component member
					// is a function, and a slot name is a tag.
					if i <= maxEmit {
						out, pos = appendSpanAt(out, pos, i, j+1, Punct)
					}
					nameStart := j + 1
					end = scanTagName(src, nameStart, hyphen, true)
					if nameStart <= maxEmit && end > nameStart {
						nameCls := Function
						if src[j] == ':' {
							nameCls = Tag
						}
						out, pos = appendSpanAt(out, pos, nameStart, end, nameCls)
					}
					start = end
					enteredTag = true
				} else if heex && uint(j) < uint(n) && isIdentStart(src[j]) {
					// HEEx module paths (<MyApp.Components.modal>): module
					// segments are types and the final lowercase member is a
					// function; plain lowercase tags stay Tag.
					if i <= maxEmit {
						out, pos = appendSpanAt(out, pos, i, j, Punct)
					}
					out, pos, end = emitHeexTagName(out, pos, src, j, hyphen, maxEmit)
					start = end
					enteredTag = true
				} else if uint(j) < uint(n) && isIdentStart(src[j]) {
					if embedTag && !closing && j == tagStart && (foldAt(src, j, "script") || foldAt(src, j, "style")) {
						embedded = true
					}
					if rawTags && !closing && j == tagStart {
						if foldAt(src, j, "script") && (j+6 == n || !identContTable[src[j+6]]) {
							openRawTag = 's'
						} else if foldAt(src, j, "style") && (j+5 == n || !identContTable[src[j+5]]) {
							openRawTag = 'y'
						}
					}
					if i <= maxEmit {
						out, pos = appendSpanAt(out, pos, i, tagStart, Punct)
					}
					start = tagStart
					end = scanTagName(src, j, hyphen, p.has(pfAstro) || p.has(pfSvelte) || l == xmlLang)
					cls = Tag
					if l == astroLang && src[j] >= 'A' && src[j] <= 'Z' {
						cls = Type
					}
					enteredTag = true
				}
			}
			if start <= maxEmit && end > start {
				out, pos = appendSpanAt(out, pos, start, end, cls)
			}
			i = end
			if enteredTag {
				inTag = true
				attrVue = false
			}
			continue
		}
		if inTag && c == '/' && uint(i)+1 < uint(n) && src[i+1] == '>' {
			if i <= maxEmit {
				out, pos = appendSpanAt(out, pos, i, i+2, Punct)
			}
			inTag = false
			attrVue = false
			openRawTag = 0
			i += 2
			continue
		}
		if inTag && c == '>' {
			if i <= maxEmit {
				out, pos = appendSpanAt(out, pos, i, i+1, Punct)
			}
			inTag = false
			attrVue = false
			i++
			if openRawTag != 0 {
				closeName := "script"
				styleRaw := false
				if openRawTag == 'y' {
					closeName = "style"
					styleRaw = true
				}
				openRawTag = 0
				closeTag := "</" + closeName
				if k := foldIndexAfter(src, i, closeTag, true); k >= 0 {
					if k <= maxEmit {
						out, pos = appendSpanAt(out, pos, k, k+2, Punct)
						nameEnd := k + 2 + len(closeName)
						if nameEnd <= n {
							out, pos = appendSpanAt(out, pos, k+2, nameEnd, Tag)
							if gt := strIndexByte(src[nameEnd:], '>'); gt >= 0 {
								out, pos = appendSpanAt(out, pos, nameEnd+gt, nameEnd+gt+1, Punct)
								i = nameEnd + gt + 1
							} else {
								i = nameEnd
							}
						} else {
							i = n
						}
					} else {
						i = n
					}
					continue
				}
				rawSt := stateRaw
				if styleRaw {
					rawSt |= stateDoc
				}
				return out[:pos], rawSt, embedded
			}
			continue
		}
		if inTag && c == '?' && uint(i)+1 < uint(n) && src[i+1] == '>' {
			if i <= maxEmit {
				out, pos = appendSpanAt(out, pos, i, i+2, Punct)
			}
			inTag = false
			attrVue = false
			i += 2
			continue
		}
		if mustache && !inTag && c == '{' && uint(i)+1 < uint(n) && src[i+1] == '{' {
			if close := mustacheClose(src, i+2, n); close >= 0 {
				d2 := emitDelimChild(out[:pos], javascriptLang, src, i, close, 2, Punct, maxEmit)
				out = d2[:cap(d2)]
				pos = len(d2)
				i = close + 2
				continue
			}
			// No closer on this line: leave the rest to the host.
		}
		// Svelte template blocks ({#if cond}, {:else if}, {/if}, {@html x})
		// and single-brace expressions ({count + 1}, disabled={loading}); HEEx / Astro {expr}.
		if braceExpr && c == '{' {
			if nextDst, nextI, ok := scanMarkupBrace(out[:pos], p, src, i, inTag, maxEmit); ok {
				out = nextDst[:cap(nextDst)]
				pos = len(nextDst)
				i = nextI
				continue
			}
		}
		if inTag && c < 128 {
			if r := p.quoteRule(c); r != 0 {
				rule := &rules[r-1]
				if rule.Quote == c && rule.Escape == 0 && !rule.Pair && !rule.Repeat &&
					!rule.DoubleEscape && rule.Interp == interpNone && (!vue || !attrVue) {
					if k := strIndexByte(src[i+1:], c); k >= 0 {
						end := i + 1 + k + 1
						bodyStart, bodyEnd := i+1, end-1
						if !mustache || !strContains(src[bodyStart:bodyEnd], "{{") {
							if i <= maxEmit {
								if heex {
									out, pos = appendSpanAt(out, pos, i, end, String)
								} else if l == htmlLang || l == astroLang {
									if bodyEnd > bodyStart {
										out, pos = appendSpanAt(out, pos, bodyStart, bodyEnd, String)
									}
								} else {
									out, pos = appendSpanAt(out, pos, i, bodyStart, Punct)
									if bodyEnd > bodyStart {
										out, pos = appendSpanAt(out, pos, bodyStart, bodyEnd, String)
									}
									out, pos = appendSpanAt(out, pos, bodyEnd, end, Punct)
								}
							}
							i = end
							continue
						}
					}
				}
				var closed bool
				d2 := []Span(nil)
				d2, i, closed, attrVue = l.scanMarkupAttrString(out[:pos], src, i, rule, vue, attrVue, mustache, maxEmit)
				out = d2[:cap(d2)]
				pos = len(d2)
				if !closed {
					return out[:pos], stringState(int(r)-1, false) | stateTag, embedded
				}
				continue
			}
		}
		if !inTag {
			if c == '&' && l != htmlLang && l != astroLang {
				if el := htmlEntityLen(src, i, n); el > 0 {
					if i <= maxEmit {
						out, pos = appendSpanAt(out, pos, i, i+el, Escape)
					}
					i += el
					continue
				}
			}
			i++
			for uint(i) < uint(n) {
				b := src[i]
				if b == '<' || b == '&' || (b == '{' && (mustache || braceExpr)) ||
					(hasBlock && b == blockOpen[0] && blockOpen[0] != '<') {
					break
				}
				i++
			}
			continue
		}
		cls := Plain
		end := i + 1
		switch {
		case inTag && (c == ':' || c == '@' || c == '.' || c == '#') && uint(i)+1 < uint(n) && isIdentStart(src[i+1]):
			end = i + 1
			for uint(end) < uint(n) && identContTable[src[end]] {
				end++
			}
			for uint(end)+1 < uint(n) && src[end] == '.' && isIdentStart(src[end+1]) {
				end++
				for uint(end) < uint(n) && identContTable[src[end]] {
					end++
				}
			}
			if vue {
				attrVue = vueAttrName(src, i, end)
			}
			cls = Key
			if l != xmlLang {
				cls = Attribute
			}
			if heex && c == ':' {
				cls = Keyword
			}
		case isIdentStart(c):
			end = i + 1
			for uint(end) < uint(n) && (identContTable[src[end]] ||
				(hyphen && src[end] == '-' && uint(end)+1 < uint(n) && identContTable[src[end+1]])) {
				end++
			}
			if vue {
				// A dot keeps a directive's value flag across its
				// modifiers: @click.prevent="go" is still an expression.
				if i == 0 || src[i-1] != '.' {
					attrVue = vueAttrName(src, i, end)
				}
			}
			cls = Key
			if l != xmlLang {
				cls = Attribute
			}
		case isDigit(c) || (c == '.' && uint(i)+1 < uint(n) && isDigit(src[i+1]) && dotStartsFloat(src, i)):
			end = scanFastNum(src, i, 0, false)
			cls = Number
		case c == '=':
			if i <= maxEmit {
				out, pos = appendSpanAt(out, pos, i, i+1, Operator)
			}
			i++
			for uint(i) < uint(n) && (src[i] == ' ' || src[i] == '\t') {
				i++
			}
			end = i
			// Unquoted HTML attribute value (e.g. onclick=tap, title=foo"/>).
			if uint(i) < uint(n) && (src[i] >= 128 || p.quoteRule(src[i]) == 0) && src[i] != '>' && src[i] != '<' &&
				(!braceExpr || src[i] != '{') && (!isTagClose2(src, i) || src[i] == '/') && src[i] != '\r' {
				for uint(end) < uint(n) && !isSpaceByte(src[end]) && src[end] != '\r' && src[end] != '>' && src[end] != '<' {
					if end > i && isTagClose2(src, end) {
						break
					}
					end++
				}
				cls = String
			}
		case isOp(c):
			for uint(end) < uint(n) && isOp(src[end]) && src[end] != '<' && src[end] != '>' {
				if isTagClose2(src, end) {
					break
				}
				end++
			}
			cls = Operator
		case isPunct(c):
			cls = Punct
		}
		if cls != Plain && i <= maxEmit && end > i {
			out, pos = appendSpanAt(out, pos, i, end, cls)
		}
		i = end
	}

	end := scanState(0)
	if inTag {
		end |= stateTag
	}
	return out[:pos], end, embedded
}

// isTagClose2 reports whether src[i:i+2] is "/>" or "?>".
func isTagClose2(src string, i int) bool {
	return i+1 < len(src) && src[i+1] == '>' && (src[i] == '/' || src[i] == '?')
}

// scanBlockComment scans a block comment body from searchFrom looking for
// closeTok, emitting [start, end) or [start, len(src)) as class.
//
//go:noinline
func scanBlockComment(dst []Span, src string, start, searchFrom int, closeTok string, class Class, maxEmit int) ([]Span, int, bool) {
	if k := strIndex(src[searchFrom:], closeTok); k >= 0 {
		end := searchFrom + k + len(closeTok)
		return emitCold(dst, start, end, class, maxEmit), end, true
	}
	return emitCold(dst, start, len(src), class, maxEmit), len(src), false
}

// scanCDATA scans the body of a <![CDATA[ ... ]]> section starting at from.
//
//go:noinline
func scanCDATA(dst []Span, src string, from, maxEmit int) ([]Span, int, bool) {
	if k := strIndex(src[from:], "]]>"); k >= 0 {
		end := from + k
		dst = emitCold(dst, from, end, String, maxEmit)
		dst = emitCold(dst, end, end+3, Punct, maxEmit)
		return dst, end + 3, true
	}
	return emitCold(dst, from, len(src), String, maxEmit), len(src), false
}

// emitScannedString emits a previously scanned string span [start, end).
//
//go:noinline
func emitScannedString(dst []Span, l *Language, src string, start, bodyStart, end int, closed bool, rule *stringRule, triple, raw bool, maxEmit int) []Span {
	if start <= maxEmit {
		bodyEnd := end
		if closed {
			bodyEnd = stringBodyEnd(src, bodyStart, end, rule, triple)
		}
		dst = appendString(dst, l, src, start, bodyStart, bodyEnd, end, rule, rule.Interp, raw)
	}
	return dst
}

// scanEmitString scans and emits a string span starting at start with body at bodyStart.
//
//go:noinline
func scanEmitString(dst []Span, l *Language, src string, start, bodyStart int, rule *stringRule, triple, raw bool, maxEmit int) ([]Span, int, bool) {
	end, closed, _ := scanString(src, bodyStart, rule, triple, rule.Interp, 0, false, false)
	dst = emitScannedString(dst, l, src, start, bodyStart, end, closed, rule, triple, raw, maxEmit)
	return dst, end, closed
}

// emitDelimChild emits opening delimiter [open, open+delimLen), inner child
// spans [open+delimLen, close), and closing delimiter [close, close+delimLen).
//
//go:noinline
func emitDelimChild(dst []Span, inner *Language, src string, open, close, delimLen int, delim Class, maxEmit int) []Span {
	if open <= maxEmit {
		dst = pushSpan(dst, open, open+delimLen, delim)
		dst = appendChildDepth(dst, inner, src, open+delimLen, close, 1)
		dst = emitCold(dst, close, close+delimLen, delim, maxEmit)
	}
	return dst
}

// scanTagName scans a tag name starting at j, including ':' namespaces and
// optionally '.' component paths (e.g. <Foo.Bar>, <svg:path>).
//
//go:noinline
func scanTagName(src string, j int, hyphen, allowDot bool) int {
	n := len(src)
	end := scanIdent(src, j, hyphen, 0)
	for end+1 < n && (src[end] == ':' || (allowDot && src[end] == '.')) && isIdentStart(src[end+1]) {
		end = scanIdent(src, end+1, hyphen, 0)
	}
	return end
}

// emitHeexTagName emits an HEEx tag name starting at start, splitting dotted
// module paths into Type segments and a trailing lowercase Function component
// member. Dot separators are Punct; namespaced names keep one Tag span. It
// returns the updated output slice, position, and end offset.
//
//go:noinline
func emitHeexTagName(out []Span, pos int, src string, start int, hyphen bool, maxEmit int) ([]Span, int, int) {
	n := len(src)
	segStart := start
	hadDot := false
	for segStart < n {
		segEnd := scanIdent(src, segStart, hyphen, 0)
		if segEnd == segStart {
			break
		}
		if segEnd < n && src[segEnd] == ':' && !hadDot {
			end := scanTagName(src, start, hyphen, true)
			if start <= maxEmit && end > start {
				out, pos = appendSpanAt(out, pos, start, end, Tag)
			}
			return out, pos, end
		}
		hasDot := segEnd+1 < n && src[segEnd] == '.' && isIdentStart(src[segEnd+1])
		var cls Class
		switch {
		case hasDot:
			cls = Type
			if src[segStart] >= 'a' && src[segStart] <= 'z' {
				cls = Function
			}
		case src[segStart] >= 'A' && src[segStart] <= 'Z':
			cls = Type
		case hadDot:
			cls = Function
		default:
			cls = Tag
		}
		if segStart <= maxEmit && segEnd > segStart {
			out, pos = appendSpanAt(out, pos, segStart, segEnd, cls)
		}
		if hasDot {
			if segEnd <= maxEmit {
				out, pos = appendSpanAt(out, pos, segEnd, segEnd+1, Punct)
			}
			hadDot = true
			segStart = segEnd + 1
			continue
		}
		return out, pos, segEnd
	}
	return out, pos, start
}

// scanMarkupBrace scans Svelte blocks ({#if}, {:else}, {/if}, {@html}) and
// single-brace expressions ({expr}) for Svelte, HEEx, and Astro.
//
//go:noinline
func scanMarkupBrace(dst []Span, p *prepared, src string, i int, inTag bool, maxEmit int) ([]Span, int, bool) {
	n := len(src)
	svelte, heex, astro := p.has(pfSvelte), p.has(pfHeex), p.has(pfAstro)
	close := scanInterpClose(src, i+1, n, '{', '}', svelte || astro, svelte || astro)
	if close < 0 {
		return dst, i, false
	}
	if !inTag && svelte && i+1 < n {
		switch src[i+1] {
		case '#', ':', '/', '@':
			if i <= maxEmit {
				dst = pushSpan(dst, i, i+1, Punct)
				kwEnd := i + 2
				for kwEnd < close && isASCIILetter(src[kwEnd]) {
					kwEnd++
				}
				if kwEnd > i+2 {
					dst = pushSpan(dst, i+1, kwEnd, Keyword)
				} else {
					kwEnd = i + 1
				}
				if kwEnd < close {
					dst = appendChildDepth(dst, javascriptLang, src, kwEnd, close, 1)
				}
				dst = emitCold(dst, close, close+1, Punct, maxEmit)
			}
			return dst, close + 1, true
		}
	}
	if astro || heex {
		// The Astro and HEEx highlight queries capture only the interpolation
		// delimiters; the expression/assign body stays plain.
		dst = emitCold(dst, i, i+1, Punct, maxEmit)
		dst = emitCold(dst, close, close+1, Punct, maxEmit)
		return dst, close + 1, true
	}
	return emitDelimChild(dst, javascriptLang, src, i, close, 1, Punct, maxEmit), close + 1, true
}

// scanMarkupAttrString scans a quoted attribute value inside a markup tag,
// handling Vue expression attributes, embedded {{ mustaches }}, and normal
// (possibly multiline) attribute strings.
//
//go:noinline
func (l *Language) scanMarkupAttrString(dst []Span, src string, i int, rule *stringRule, vue, attrVue, mustache bool, maxEmit int) ([]Span, int, bool, bool) {
	c := src[i]
	end, closed, _ := scanString(src, i+1, rule, false, rule.Interp, 0, false, false)
	closedHere := closed && end > i+1 && src[end-1] == c
	if vue && attrVue && closedHere {
		// A Vue attribute value is an expression: <div :class="a ? 'b' : 'c'">.
		dst = emitDelimChild(dst, javascriptLang, src, i, end-1, 1, Punct, maxEmit)
		return dst, end, true, false
	}
	if mustache && closedHere && strContains(src[i+1:end-1], "{{") {
		// A mustache inside an attribute value: <a title="{{ msg }}">.
		if i <= maxEmit {
			dst = pushSpan(dst, i, i+1, String)
			dst = appendMustaches(dst, src, i+1, end-1)
			dst = emitCold(dst, end-1, end, String, maxEmit)
		}
		return dst, end, true, attrVue
	}
	if closedHere {
		// Attribute quotes are punctuation delimiters; the body is String.
		dst = emitCold(dst, i, i+1, Punct, maxEmit)
		if end-1 > i+1 {
			dst = emitCold(dst, i+1, end-1, String, maxEmit)
		}
		dst = emitCold(dst, end-1, end, Punct, maxEmit)
		return dst, end, true, attrVue
	}
	dst = emitScannedString(dst, l, src, i, i+1, end, closed, rule, false, false, maxEmit)
	return dst, end, closed, attrVue
}

// appendMustaches appends src[from:to], a string interior that may contain
// {{ ... }} expressions: the text stays String, the delimiters are Punct and
// the expression is scanned as JavaScript.
func appendMustaches(dst []Span, src string, from, to int) []Span {
	seg := from
	for j := from; j+1 < to; {
		if src[j] == '{' && src[j+1] == '{' {
			if close := mustacheClose(src, j+2, to); close >= 0 {
				if seg < j {
					dst = pushSpan(dst, seg, j, String)
				}
				dst = emitDelimChild(dst, javascriptLang, src, j, close, 2, Punct, close)
				j = close + 2
				seg = j
				continue
			}
		}
		j++
	}
	if seg < to {
		dst = pushSpan(dst, seg, to, String)
	}
	return dst
}

// skipJSComment checks for a JS // or /* ... */ comment at src[j] within limit.
// Returns (endIndex, false) if a closed block comment was skipped (j should be
// set to endIndex before the loop increments), (j, false) if src[j] does not
// start a comment, or (0, true) if a line comment or unclosed block comment
// runs to limit.
//
//go:noinline
func skipJSComment(src string, j, limit int) (int, bool) {
	if j+1 < limit {
		if src[j+1] == '/' {
			return 0, true
		}
		if src[j+1] == '*' {
			if end := strIndex(src[j+2:limit], "*/"); end >= 0 {
				return j + 2 + end + 1, false
			}
			return 0, true
		}
	}
	return j, false
}

// mustacheClose reports the index of the }} that closes src[from:limit), or -1,
// skipping balanced inner { ... } objects, quoted strings, and JS comments so
// {{ { a: 1 } }}, {{ "}}" }}, and {{ /* }} */ x }} close at the outer }}.
func mustacheClose(src string, from, limit int) int {
	depth := 0
	for j := from; j < limit; j++ {
		c := src[j]
		if c == '"' || c == '\'' || c == '`' {
			if end := findQuoteClose(src, j+1, limit, c, '\\'); end >= 0 {
				j = end
				continue
			}
		}
		if c == '/' {
			var eol bool
			if j, eol = skipJSComment(src, j, limit); eol {
				return -1
			}
			continue
		}
		if c == '{' {
			depth++
			continue
		}
		if c == '}' {
			if depth > 0 {
				depth--
				continue
			}
			if j+1 < limit && src[j+1] == '}' {
				return j
			}
		}
	}
	return -1
}

// vueAttrName reports whether the attribute name src[i:end] opens a Vue
// expression: a shorthand :, @ or # prefix, or a v- directive.
func vueAttrName(src string, i, end int) bool {
	if end-i >= 2 && src[i] == 'v' && src[i+1] == '-' {
		return true
	}
	if i < len(src) {
		switch src[i] {
		case ':', '@', '#', '.':
			return true
		}
	}
	if i > 0 {
		switch src[i-1] {
		case ':', '@', '#':
			return true
		}
	}
	return false
}
