package crayon

// lineMarkup scans a line of a markup language: HTML, XML, a Vue, Svelte, or
// Astro component, or a template page. It is kept out of lineJS so non-markup
// languages pay nothing for tags, CDATA, mustaches, or template expressions.
func (l *Language) lineMarkup(dst []Span, src string, st scanState, maxEmit int) ([]Span, scanState) {
	p := l.prepared()
	n := len(src)
	i := 0

	blockOpen, blockClose, hasBlock := p.blockOpen, p.blockClose, p.has(pfHasBlock)
	rules := p.l.stringRules()
	hyphen := p.has(pfHyphen)
	mustache, vue := p.has(pfMustache), p.has(pfVue)
	braceExpr := p.has(pfSvelte) || p.has(pfHeex) || p.has(pfAstro)

	// Resume whatever the previous line left open.
	switch {
	case st.inBlock():
		var closed bool
		dst, i, closed = scanBlockComment(dst, src, 0, 0, blockClose, Comment, maxEmit)
		if !closed {
			return dst, st
		}
		st = 0
	case st.raw():
		// Resume an open <![CDATA[ ... ]]> section.
		var closed bool
		dst, i, closed = scanCDATA(dst, src, 0, maxEmit)
		if !closed {
			return dst, st
		}
		st = 0
	case st.inString():
		if idx := st.rule() - 1; idx >= 0 && idx < len(rules) {
			var closed bool
			dst, i, closed = scanEmitString(dst, l, src, 0, 0, &rules[idx], st.triple(), false, maxEmit)
			if !closed {
				return dst, st
			}
		}
		st &^= stateOpenMask
	}

	inTag := st.inTag()
	attrVue := false

	for i < n {
		c := src[i]

		if c == ' ' || c == '\t' || c == '\r' {
			i++
			for i < n && (src[i] == ' ' || src[i] == '\t' || src[i] == '\r') {
				i++
			}
			continue
		}
		if hasBlock && c == blockOpen[0] &&
			(len(blockOpen) == 1 || (i+1 < n && src[i+1] == blockOpen[1])) &&
			strHasPrefix(src[i:], blockOpen) {
			var closed bool
			dst, i, closed = scanBlockComment(dst, src, i, i+len(blockOpen), blockClose, Comment, maxEmit)
			if !closed {
				return dst, stateBlock
			}
			continue
		}
		if c == '<' {
			var enteredTag, rawOpen bool
			dst, i, enteredTag, rawOpen = scanMarkupLT(dst, p, src, i, maxEmit)
			if rawOpen {
				return dst, stateRaw
			}
			if enteredTag {
				inTag = true
				attrVue = false
			}
			continue
		}
		if inTag && c == '/' && i+1 < n && src[i+1] == '>' {
			dst = emitCold(dst, i, i+2, Punct, maxEmit)
			inTag = false
			attrVue = false
			i += 2
			continue
		}
		if inTag && c == '>' {
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			inTag = false
			attrVue = false
			i++
			continue
		}
		if inTag && c == '?' && i+1 < n && src[i+1] == '>' {
			dst = emitCold(dst, i, i+2, Punct, maxEmit)
			inTag = false
			attrVue = false
			i += 2
			continue
		}
		if mustache && !inTag && c == '{' && i+1 < n && src[i+1] == '{' {
			if close := mustacheClose(src, i+2, n); close >= 0 {
				dst = emitDelimChild(dst, javascriptLang, src, i, close, 2, Punct, maxEmit)
				i = close + 2
				continue
			}
			// No closer on this line: leave the rest to the host.
		}
		// Svelte template blocks ({#if cond}, {:else if}, {/if}, {@html x})
		// and single-brace expressions ({count + 1}, disabled={loading}); HEEx / Astro {expr}.
		if braceExpr && c == '{' {
			if nextDst, nextI, ok := scanMarkupBrace(dst, p, src, i, inTag, maxEmit); ok {
				dst, i = nextDst, nextI
				continue
			}
		}
		if inTag && c < 128 {
			if r := p.quoteRule(c); r != 0 {
				var closed bool
				dst, i, closed, attrVue = l.scanMarkupAttrString(dst, src, i, &rules[r-1], vue, attrVue, mustache, maxEmit)
				if !closed {
					return dst, stringState(int(r)-1, false) | stateTag
				}
				continue
			}
		}
		if !inTag {
			if c == '&' {
				if el := htmlEntityLen(src, i, n); el > 0 {
					dst = emitCold(dst, i, i+el, Escape, maxEmit)
					i += el
					continue
				}
			}
			i++
			for i < n {
				b := src[i]
				switch b {
				case '<', '&':
					goto proseStop
				case '{':
					if mustache || braceExpr {
						goto proseStop
					}
				case ' ', '\t', '\r':
					// Prose whitespace emits nothing; keep scanning the run.
					goto nextProse
				default:
					if hasBlock && b == blockOpen[0] && blockOpen[0] != '<' {
						goto proseStop
					}
				}
			nextProse:
				i++
			}
		proseStop:
			continue
		}
		cls := Plain
		end := i + 1
		switch {
		case inTag && (c == ':' || c == '@' || c == '.' || c == '#') && i+1 < n && isIdentStart(src[i+1]):
			end = scanIdent(src, i+1, hyphen, 0)
			for end+1 < n && src[end] == '.' && isIdentStart(src[end+1]) {
				end = scanIdent(src, end+1, hyphen, 0)
			}
			if vue {
				attrVue = vueAttrName(src, i, end)
			}
			cls = Key
			if p.l != xmlLang {
				cls = Attribute
			}
		case isIdentStart(c):
			end = scanIdent(src, i, hyphen, 0)
			if vue {
				// A dot keeps a directive's value flag across its
				// modifiers: @click.prevent="go" is still an expression.
				if i == 0 || src[i-1] != '.' {
					attrVue = vueAttrName(src, i, end)
				}
			}
			cls = Key
			if p.l != xmlLang {
				cls = Attribute
			}
		case isDigit(c) || (c == '.' && i+1 < n && isDigit(src[i+1]) && dotStartsFloat(src, i)):
			end = scanNumber(src, i, 0, false)
			cls = Number
		case c == '=':
			dst = emitCold(dst, i, i+1, Operator, maxEmit)
			i++
			for i < n && (src[i] == ' ' || src[i] == '\t') {
				i++
			}
			end = i
			// Unquoted HTML attribute value (e.g. onclick=tap, title=foo"/>).
			if i < n && (src[i] >= 128 || p.quoteRule(src[i]) == 0) && src[i] != '>' && src[i] != '<' &&
				(!braceExpr || src[i] != '{') && !isTagClose2(src, i) && src[i] != '\r' {
				for end < n && !isSpaceByte(src[end]) && src[end] != '\r' && src[end] != '>' && src[end] != '<' {
					if isTagClose2(src, end) {
						break
					}
					end++
				}
				cls = String
			}
		case isOp(c):
			for end < n && isOp(src[end]) && src[end] != '<' && src[end] != '>' {
				if isTagClose2(src, end) {
					break
				}
				end++
			}
			cls = Operator
		case isPunct(c):
			cls = Punct
		}
		if cls != Plain {
			dst = emitCold(dst, i, end, cls, maxEmit)
		}
		i = end
	}

	end := scanState(0)
	if inTag {
		end |= stateTag
	}
	return dst, end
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

// scanMarkupLT handles '<' in lineMarkup: CDATA, DOCTYPE/PI, opening/closing
// tags, or a bare '<' operator.
//
//go:noinline
func scanMarkupLT(dst []Span, p *prepared, src string, i, maxEmit int) (spans []Span, next int, enteredTag, rawOpen bool) {
	n := len(src)
	// CDATA block: <![CDATA[ ... ]]>; DOCTYPE/PI start with <!/<? too.
	if i+1 < n && src[i+1] == '!' {
		if strHasPrefix(src[i:], "<![CDATA[") {
			openEnd := i + len("<![CDATA[")
			dst = emitCold(dst, i, openEnd, Keyword, maxEmit)
			var closed bool
			dst, next, closed = scanCDATA(dst, src, openEnd, maxEmit)
			return dst, next, false, !closed
		}
	}
	hyphen := p.has(pfHyphen)
	start, end, cls := i, i+1, Operator
	// DOCTYPE or XML processing instruction: <!DOCTYPE html>, <?xml ... ?>
	if i+1 < n && (src[i+1] == '!' || src[i+1] == '?') && i+2 < n && isIdentStart(src[i+2]) {
		if src[i+1] == '?' {
			dst = emitCold(dst, i, i+2, Punct, maxEmit)
			start, end, cls, enteredTag = i+2, scanIdent(src, i+2, hyphen, 0), Keyword, true
		} else {
			end, cls, enteredTag = scanIdent(src, i+2, hyphen, 0), Constant, true
		}
	} else if i+1 < n {
		// Real opening or closing tag: only enter tag state when '<' is
		// followed by a tag name or '/' + tag name, so bare '<' in text
		// (such as "<p>if a < b</p>") does not corrupt subsequent prose.
		j := i + 1
		if src[j] == '/' {
			j++
		}
		heex := p.has(pfHeex)
		// Phoenix HEEx components (<.button>) and slots (<:header>)
		// lead the tag name with '.' or ':'.
		tagStart := j
		if heex && j+1 < n && (src[j] == '.' || src[j] == ':') && isIdentStart(src[j+1]) {
			j++
		}
		if j < n && isIdentStart(src[j]) {
			dst = emitCold(dst, i, tagStart, Punct, maxEmit)
			start, end, cls, enteredTag = tagStart, scanTagName(src, j, hyphen, heex || p.has(pfAstro) || p.has(pfSvelte) || p.l == xmlLang), Tag, true
		}
	}
	return emitCold(dst, start, end, cls, maxEmit), end, enteredTag, false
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
	innerLang := javascriptLang
	if heex {
		innerLang = elixirLang
	} else if astro {
		innerLang = typescriptJSX
	}
	return emitDelimChild(dst, innerLang, src, i, close, 1, Punct, maxEmit), close + 1, true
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
