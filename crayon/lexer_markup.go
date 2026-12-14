package crayon

import "strings"

// lineMarkup scans a line of a markup language: HTML, XML, a Vue, Svelte, or
// Astro component, or a template page. It is kept out of lineJS so non-markup
// languages pay nothing for tags, CDATA, mustaches, or template expressions.
func (l *Language) lineMarkup(dst []Span, src string, st scanState, maxEmit int) ([]Span, scanState) {
	p := l.prepared()
	n := len(src)
	i := 0

	quote := &p.quote
	blockOpen, blockClose, hasBlock := p.blockOpen, p.blockClose, p.hasBlock
	rules := p.strings
	hyphen := p.hyphen
	mustache, vue, svelte, heex, astro := p.mustache, p.vue, p.svelte, p.heex, p.astro

	// Resume whatever the previous line left open.
	switch {
	case st.inBlock():
		if k := strings.Index(src, blockClose); k >= 0 {
			end := k + len(blockClose)
			if 0 <= maxEmit {
				dst = append(dst, Span{0, int32(end), Comment})
			}
			i, st = end, 0
		} else {
			if n > 0 && 0 <= maxEmit {
				dst = append(dst, Span{0, int32(n), Comment})
			}
			return dst, st
		}
	case st.raw():
		// Resume an open <![CDATA[ ... ]]> section.
		if k := strings.Index(src, "]]>"); k >= 0 {
			if 0 <= maxEmit {
				if k > 0 {
					dst = append(dst, Span{0, int32(k), String})
				}
				if k <= maxEmit {
					dst = append(dst, Span{int32(k), int32(k + 3), Punct})
				}
			}
			i, st = k+3, 0
		} else {
			if n > 0 && 0 <= maxEmit {
				dst = append(dst, Span{0, int32(n), String})
			}
			return dst, st
		}
	case st.inString():
		if idx := st.rule() - 1; idx >= 0 && idx < len(rules) {
			rule := &rules[idx]
			end, closed, _ := scanString(src, 0, rule, st.triple(), rule.Interp, 0, false, false)
			if 0 <= maxEmit {
				bodyEnd := end
				if closed {
					bodyEnd = stringBodyEnd(src, 0, end, rule, st.triple())
				}
				dst = appendString(dst, l, src, 0, 0, bodyEnd, end, rule, rule.Interp, false, 0)
			}
			if !closed {
				return dst, st
			}
			i = end
			st &^= stateOpenMask
		} else {
			st &^= stateOpenMask
		}
	}

	inTag := st.inTag()
	attrVue := false

	for i < n {
		c := src[i]

		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if hasBlock && c == blockOpen[0] && strings.HasPrefix(src[i:], blockOpen) {
			open := i + len(blockOpen)
			if k := strings.Index(src[open:], blockClose); k >= 0 {
				end := open + k + len(blockClose)
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(end), Comment})
				}
				i = end
				continue
			}
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(n), Comment})
			}
			return dst, stateBlock
		}
		if c == '<' {
			// CDATA block: <![CDATA[ ... ]]>
			if strings.HasPrefix(src[i:], "<![CDATA[") {
				openEnd := i + len("<![CDATA[")
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(openEnd), Keyword})
				}
				if k := strings.Index(src[openEnd:], "]]>"); k >= 0 {
					if openEnd <= maxEmit && k > 0 {
						dst = append(dst, Span{int32(openEnd), int32(openEnd + k), String})
					}
					closeEnd := openEnd + k + 3
					if openEnd+k <= maxEmit {
						dst = append(dst, Span{int32(openEnd + k), int32(closeEnd), Punct})
					}
					i = closeEnd
					continue
				}
				if openEnd < n && openEnd <= maxEmit {
					dst = append(dst, Span{int32(openEnd), int32(n), String})
				}
				return dst, stateRaw
			}
			// DOCTYPE or XML processing instruction: <!DOCTYPE html>, <?xml ... ?>
			if i+1 < n && (src[i+1] == '!' || src[i+1] == '?') && i+2 < n && isIdentStart(src[i+2]) {
				end := scanIdent(src, i+2, hyphen, 0)
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(end), Keyword})
				}
				inTag = true
				attrVue = false
				i = end
				continue
			}
			// Real opening or closing tag: only enter tag state when '<' is
			// followed by a tag name or '/' + tag name, so bare '<' in text
			// (such as "<p>if a < b</p>") does not corrupt subsequent prose.
			if i+1 < n {
				j := i + 1
				if src[j] == '/' {
					j++
				}
				// Phoenix HEEx components (<.button>) and slots (<:header>)
				// lead the tag name with '.' or ':'.
				tagStart := j
				if heex && j+1 < n && (src[j] == '.' || src[j] == ':') && isIdentStart(src[j+1]) {
					j++
				}
				if j < n && isIdentStart(src[j]) {
					inTag = true
					attrVue = false
					end := scanIdent(src, j, hyphen, 0)
					for end+1 < n && (src[end] == ':' || ((heex || astro || svelte) && src[end] == '.')) && isIdentStart(src[end+1]) {
						end = scanIdent(src, end+1, hyphen, 0)
					}
					if tagStart <= maxEmit {
						dst = append(dst, Span{int32(tagStart), int32(end), Tag})
					}
					i = end
					continue
				}
			}
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(i + 1), Operator})
			}
			i++
			continue
		}
		if inTag && c == '/' && i+1 < n && src[i+1] == '>' {
			// "/>" is one operator run, so a self-closing tag has to
			// step over the slash to reach the '>' that closes it.
			i++
			continue
		}
		if inTag && c == '>' {
			inTag = false
			attrVue = false
			i++
			continue
		}
		if inTag && c == '?' && i+1 < n && src[i+1] == '>' {
			inTag = false
			attrVue = false
			i += 2
			continue
		}
		if inTag && (svelte || heex || astro) && c == '{' {
			// Svelte / HEEx / Astro attribute expression or shorthand: disabled={loading}, class={@cls}.
			innerLang := javascriptLang
			if heex {
				innerLang = elixirLang
			} else if astro {
				innerLang = typescriptJSX
			}
			if close := scanInterpClose(src, i+1, n, '{', '}', svelte || astro, svelte || astro); close >= 0 {
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(i + 1), Punct})
					dst = appendChildDepth(dst, innerLang, src, i+1, close, 1)
					if close <= maxEmit {
						dst = append(dst, Span{int32(close), int32(close + 1), Punct})
					}
				}
				i = close + 1
				continue
			}
		}
		if inTag && isIdentStart(c) {
			end := scanIdent(src, i, hyphen, 0)
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(end), Key})
			}
			if vue {
				// A dot keeps a directive's value flag across its
				// modifiers: @click.prevent="go" is still an expression.
				if i == 0 || src[i-1] != '.' {
					attrVue = vueAttrName(src, i, end)
				}
			}
			i = end
			continue
		}
		if mustache && !inTag && c == '{' && i+1 < n && src[i+1] == '{' {
			if close := mustacheClose(src, i+2, n); close >= 0 {
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(i + 2), Punct})
					dst = appendChild(dst, javascriptLang, src, i+2, close)
					if close <= maxEmit {
						dst = append(dst, Span{int32(close), int32(close + 2), Punct})
					}
				}
				i = close + 2
				continue
			}
			// No closer on this line: leave the rest to the host.
		}
		// Svelte template blocks ({#if cond}, {:else if}, {/if}, {@html x})
		// and single-brace text expressions ({count + 1}); HEEx / Astro {expr}.
		if (svelte || heex || astro) && !inTag && c == '{' {
			if svelte && i+1 < n {
				switch src[i+1] {
				case '#', ':', '/', '@':
					if close := scanInterpClose(src, i+1, n, '{', '}', true, true); close >= 0 {
						if i <= maxEmit {
							dst = append(dst, Span{int32(i), int32(i + 1), Punct})
							kwEnd := i + 2
							for kwEnd < close && isASCIILetter(src[kwEnd]) {
								kwEnd++
							}
							if kwEnd > i+2 {
								dst = append(dst, Span{int32(i + 1), int32(kwEnd), Keyword})
							} else {
								kwEnd = i + 1
							}
							if kwEnd < close {
								dst = appendChildDepth(dst, javascriptLang, src, kwEnd, close, 1)
							}
							if close <= maxEmit {
								dst = append(dst, Span{int32(close), int32(close + 1), Punct})
							}
						}
						i = close + 1
						continue
					}
				}
			}
			innerLang := javascriptLang
			if heex {
				innerLang = elixirLang
			} else if astro {
				innerLang = typescriptJSX
			}
			if close := scanInterpClose(src, i+1, n, '{', '}', svelte || astro, svelte || astro); close >= 0 {
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(i + 1), Punct})
					dst = appendChildDepth(dst, innerLang, src, i+1, close, 1)
					if close <= maxEmit {
						dst = append(dst, Span{int32(close), int32(close + 1), Punct})
					}
				}
				i = close + 1
				continue
			}
		}
		if !inTag && c == '&' {
			if el := htmlEntityLen(src, i, n); el > 0 {
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(i + el), Escape})
				}
				i += el
				continue
			}
		}
		if inTag && c < 128 && quote[c] != 0 {
			r := quote[c]
			rule := &rules[r-1]
			end, closed, _ := scanString(src, i+1, rule, false, rule.Interp, 0, false, false)
			closedHere := closed && end > i+1 && src[end-1] == c
			if vue && attrVue && closedHere {
				// A Vue attribute value is an expression: <div :class="a ? 'b' : 'c'">.
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(i + 1), Punct})
					dst = appendChild(dst, javascriptLang, src, i+1, end-1)
					if end-1 <= maxEmit {
						dst = append(dst, Span{int32(end - 1), int32(end), Punct})
					}
				}
				attrVue = false
				i = end
				continue
			}
			if mustache && closedHere && strings.Contains(src[i+1:end-1], "{{") {
				// A mustache inside an attribute value: <a title="{{ msg }}">.
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(i + 1), String})
					dst = appendMustaches(dst, src, i+1, end-1)
					if end-1 <= maxEmit {
						dst = append(dst, Span{int32(end - 1), int32(end), String})
					}
				}
				i = end
				continue
			}
			if i <= maxEmit {
				bodyEnd := end
				if closed {
					bodyEnd = stringBodyEnd(src, i+1, end, rule, false)
				}
				dst = appendString(dst, l, src, i, i+1, bodyEnd, end, rule, rule.Interp, false, 0)
			}
			if !closed {
				return dst, stringState(int(r)-1, false) | stateTag
			}
			i = end
			continue
		}
		if isDigit(c) || (c == '.' && i+1 < n && isDigit(src[i+1]) && dotStartsFloat(src, i)) {
			end := scanNumber(src, i, 0, false)
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(end), Number})
			}
			i = end
			continue
		}
		if isIdentStart(c) {
			i = scanIdent(src, i, hyphen, 0)
			continue
		}
		if inTag && c == '=' {
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(i + 1), Operator})
			}
			i++
			for i < n && (src[i] == ' ' || src[i] == '\t') {
				i++
			}
			// Unquoted HTML attribute value (e.g. onclick=tap, title=foo"/>).
			if i < n && (src[i] >= 128 || quote[src[i]] == 0) && src[i] != '>' && src[i] != '<' &&
				((!svelte && !heex && !astro) || src[i] != '{') &&
				(src[i] != '/' || i+1 >= n || src[i+1] != '>') &&
				(src[i] != '?' || i+1 >= n || src[i+1] != '>') &&
				src[i] != '\r' {
				vStart := i
				for i < n && !isSpaceByte(src[i]) && src[i] != '\r' && src[i] != '>' && src[i] != '<' {
					if (src[i] == '/' || src[i] == '?') && i+1 < n && src[i+1] == '>' {
						break
					}
					i++
				}
				if i > vStart && vStart <= maxEmit {
					dst = append(dst, Span{int32(vStart), int32(i), String})
				}
			}
			continue
		}
		if isOp(c) {
			end := i + 1
			for end < n && isOp(src[end]) && src[end] != '<' && src[end] != '>' {
				if inTag && (src[end] == '/' || src[end] == '?') && end+1 < n && src[end+1] == '>' {
					break
				}
				end++
			}
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(end), Operator})
			}
			i = end
			continue
		}
		if isPunct(c) {
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(i + 1), Punct})
			}
		}
		i++
	}

	end := scanState(0)
	if inTag {
		end |= stateTag
	}
	return dst, end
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
					dst = append(dst, Span{int32(seg), int32(j), String})
				}
				dst = append(dst, Span{int32(j), int32(j + 2), Punct})
				dst = appendChild(dst, javascriptLang, src, j+2, close)
				dst = append(dst, Span{int32(close), int32(close + 2), Punct})
				j = close + 2
				seg = j
				continue
			}
		}
		j++
	}
	if seg < to {
		dst = append(dst, Span{int32(seg), int32(to), String})
	}
	return dst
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
		if c == '/' && j+1 < limit {
			if src[j+1] == '/' {
				return -1
			}
			if src[j+1] == '*' {
				if end := strings.Index(src[j+2:limit], "*/"); end >= 0 {
					j = j + 2 + end + 1
					continue
				}
				return -1
			}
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
	if i > 0 {
		switch src[i-1] {
		case ':', '@', '#':
			return true
		}
	}
	return false
}
