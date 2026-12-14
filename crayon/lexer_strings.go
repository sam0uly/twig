package crayon

import (
	"strings"
	"unicode/utf8"

	"samouly.fun/twig/crayon/internal/slab"
)

// stringBodyEnd returns the byte offset before the closing delimiter of a
// closed string span [bodyStart, end).
func stringBodyEnd(src string, bodyStart, end int, rule *stringRule, triple bool) int {
	closeLen := 1
	switch {
	case triple:
		closeLen = 3
	case rule.Pair:
		closeLen = 2
	}
	if end-closeLen >= bodyStart && end-closeLen >= 0 && src[end-1] == rule.Quote {
		return end - closeLen
	}
	return end
}

// rawBodyEnd returns the byte offset before the closing delimiter of a closed
// C# verbatim or raw string.
func rawBodyEnd(end int, kind rawKind, count int) int {
	switch kind {
	case rawCSharpVerbatim:
		if end >= 1 {
			return end - 1
		}
	case rawCSharpRaw:
		if end >= count {
			return end - count
		}
	}
	return end
}

// appendString adds a string run [from, to), splitting escape sequences and
// embedded interpolations inside [bodyStart, bodyEnd). Prefix and closing
// delimiters merge seamlessly with adjacent String spans when uninterrupted.
func appendString(dst []Span, l *Language, src string, from, bodyStart, bodyEnd, to int, rule *stringRule, interp interpKind, noEscapes bool, depth int) []Span {
	dst, _, _ = appendStringState(dst, l, src, from, bodyStart, bodyEnd, to, rule, interp, noEscapes, 1, depth, false)
	return dst
}

// appendStringState is appendString with optional detection of an unclosed
// multiline interpolation opener at end of line (when allowOpenInterp is true).
func appendStringState(dst []Span, l *Language, src string, from, bodyStart, bodyEnd, to int, rule *stringRule, interp interpKind, noEscapes bool, braceCount, depth int, allowOpenInterp bool) ([]Span, bool, int) {
	if from >= to {
		return dst, false, 0
	}
	if braceCount < 1 {
		braceCount = 1
	}
	var lcSlash, lcHash, hasCBlock, rawPython, isMarkup, hashSpace bool
	var lits literalFlags
	if l != nil {
		p := l.prepared()
		lcSlash, lcHash, hasCBlock, rawPython, hashSpace = p.lcSlash, p.lcHash, p.hasCBlock, p.rawPython, p.hashSpace
		lits = l.literals
		isMarkup = l.markup
	}
	bodyStart = min(max(bodyStart, from), to)
	bodyEnd = min(max(bodyEnd, bodyStart), to)
	if !rule.Pair && !rule.DoubleEscape && interp == interpNone && !isMarkup && lits&litBraceFmt == 0 {
		esc := rule.Escape
		hasPrintf := !noEscapes && lits&litPrintf != 0
		if noEscapes {
			esc = 0
		}
		if esc == 0 && !hasPrintf {
			return append(dst, Span{int32(from), int32(to), String}), false, 0
		}
		seg := from
		if !hasPrintf {
			for j := bodyStart; j < bodyEnd; {
				k := strings.IndexByte(src[j:bodyEnd], esc)
				if k < 0 {
					break
				}
				j += k
				if j+1 >= bodyEnd {
					break
				}
				n := escapeLen(src, j, bodyEnd, esc)
				if seg < j {
					dst = append(dst, Span{int32(seg), int32(j), String})
				}
				dst = append(dst, Span{int32(j), int32(j + n), Escape})
				j += n
				seg = j
			}
			if seg < to {
				dst = append(dst, Span{int32(seg), int32(to), String})
			}
			return dst, false, 0
		}
		for j := bodyStart; j < bodyEnd; {
			c := src[j]
			if esc != 0 && c == esc && j+1 < bodyEnd {
				n := escapeLen(src, j, bodyEnd, esc)
				if seg < j {
					dst = append(dst, Span{int32(seg), int32(j), String})
				}
				dst = append(dst, Span{int32(j), int32(j + n), Escape})
				j += n
				seg = j
				continue
			}
			if c == '%' {
				if pl := scanPrintfVerb(src, j, bodyEnd, rawPython); pl > 0 {
					if seg < j {
						dst = append(dst, Span{int32(seg), int32(j), String})
					}
					dst = append(dst, Span{int32(j), int32(j + pl), Escape})
					j += pl
					seg = j
					continue
				}
			}
			j++
		}
		if seg < to {
			dst = append(dst, Span{int32(seg), int32(to), String})
		}
		return dst, false, 0
	}
	seg := from
	for j := bodyStart; j < bodyEnd; {
		c := src[j]
		// Nix ''...'' escapes: ''${, ''', and ''\<char> stay escaped literal
		// bytes, not interpolations or closers.
		if rule.Pair && c == rule.Quote && j+2 < bodyEnd && src[j+1] == rule.Quote {
			n := 0
			switch src[j+2] {
			case rule.Quote:
				n = 3
			case '$':
				if j+3 < bodyEnd && src[j+3] == '{' {
					n = 4
				}
			case '\\':
				n = 3
				if j+3 < bodyEnd {
					_, w := utf8.DecodeRuneInString(src[j+3 : bodyEnd])
					n = 3 + w
				}
			}
			if n > 0 {
				if seg < j {
					dst = append(dst, Span{int32(seg), int32(j), String})
				}
				dst = append(dst, Span{int32(j), int32(j + n), Escape})
				j += n
				seg = j
				continue
			}
		}
		// Doubled-quote escapes ('' in SQL, Fortran, YAML/PowerShell single quotes).
		if rule.DoubleEscape && c == rule.Quote && j+1 < bodyEnd && src[j+1] == rule.Quote {
			if seg < j {
				dst = append(dst, Span{int32(seg), int32(j), String})
			}
			dst = append(dst, Span{int32(j), int32(j + 2), Escape})
			j += 2
			seg = j
			continue
		}
		// Swift \(expr) interpolation precedes backslash escape handling.
		if interp == interpBackslash && depth < 2 && c == '\\' && j+1 < bodyEnd && src[j+1] == '(' {
			if close := scanInterpClose(src, j+2, bodyEnd, '(', ')', lcSlash, hasCBlock); close >= 0 {
				if seg < j {
					dst = append(dst, Span{int32(seg), int32(j), String})
				}
				dst = append(dst, Span{int32(j), int32(j + 2), Punct})
				dst = appendChildDepth(dst, l, src, j+2, close, depth+1)
				dst = append(dst, Span{int32(close), int32(close + 1), Punct})
				j = close + 1
				seg = j
				continue
			}
			if allowOpenInterp && depth == 0 {
				if seg < j {
					dst = append(dst, Span{int32(seg), int32(j), String})
				}
				dst = append(dst, Span{int32(j), int32(j + 2), Punct})
				dst = appendChildDepth(dst, l, src, j+2, to, depth+1)
				_, _, d := scanMultilineInterpClose(src, j+2, 1, '(', ')', 1, lcSlash, lcHash, hasCBlock, hashSpace)
				return dst, true, d
			}
		}
		if !noEscapes && rule.Escape != 0 && c == rule.Escape && j+1 < bodyEnd {
			n := escapeLen(src, j, bodyEnd, rule.Escape)
			if seg < j {
				dst = append(dst, Span{int32(seg), int32(j), String})
			}
			dst = append(dst, Span{int32(j), int32(j + n), Escape})
			j += n
			seg = j
			continue
		}
		// Unquoted heredoc bodies suppress ordinary \n escapes but still honor
		// \$ and \# so an escaped sigil does not start an interpolation.
		if noEscapes && rule.Escape == '\\' && c == '\\' && j+1 < bodyEnd &&
			(interp == interpShell || interp == interpDollarVar || interp == interpDollarBrace || interp == interpHashBrace) &&
			(src[j+1] == '$' || src[j+1] == '#' || src[j+1] == '\\') {
			j += 2
			continue
		}
		switch interp {
		case interpBrace:
			if c == '{' || c == '}' {
				run := 1
				for j+run < bodyEnd && src[j+run] == c {
					run++
				}
				if braceCount == 1 {
					if run >= 2 {
						if seg < j {
							dst = append(dst, Span{int32(seg), int32(j), String})
						}
						dst = append(dst, Span{int32(j), int32(j + 2), Escape})
						j += 2
						seg = j
						continue
					}
					if c == '{' && depth < 2 {
						if close := scanInterpClose(src, j+1, bodyEnd, '{', '}', lcSlash, hasCBlock); close >= 0 {
							if seg < j {
								dst = append(dst, Span{int32(seg), int32(j), String})
							}
							dst = append(dst, Span{int32(j), int32(j + 1), Punct})
							exprEnd := splitFormatSpec(src, j+1, close, rawPython)
							dst = appendChildDepth(dst, l, src, j+1, exprEnd, depth+1)
							if exprEnd < close {
								dst = append(dst, Span{int32(exprEnd), int32(close), Escape})
							}
							dst = append(dst, Span{int32(close), int32(close + 1), Punct})
							j = close + 1
							seg = j
							continue
						}
						if allowOpenInterp && depth == 0 {
							if seg < j {
								dst = append(dst, Span{int32(seg), int32(j), String})
							}
							dst = append(dst, Span{int32(j), int32(j + 1), Punct})
							dst = appendChildDepth(dst, l, src, j+1, to, depth+1)
							_, _, d := scanMultilineInterpClose(src, j+1, 1, '{', '}', 1, lcSlash, lcHash, hasCBlock, hashSpace)
							return dst, true, d
						}
					}
				} else {
					// C# multi-dollar raw string ($$"""..."""): fewer than
					// braceCount braces stay literal; braceCount opens an expr.
					if run < braceCount {
						j += run
						continue
					}
					if c == '{' && depth < 2 {
						// Extra leading braces before the final braceCount stay literal.
						openAt := j + run - braceCount
						if close := scanInterpCloseN(src, j+run, bodyEnd, braceCount, lcSlash, hasCBlock); close >= 0 {
							if seg < openAt {
								dst = append(dst, Span{int32(seg), int32(openAt), String})
							}
							dst = append(dst, Span{int32(openAt), int32(j + run), Punct})
							exprEnd := splitFormatSpec(src, j+run, close, rawPython)
							dst = appendChildDepth(dst, l, src, j+run, exprEnd, depth+1)
							if exprEnd < close {
								dst = append(dst, Span{int32(exprEnd), int32(close), Escape})
							}
							dst = append(dst, Span{int32(close), int32(close + braceCount), Punct})
							j = close + braceCount
							seg = j
							continue
						}
						if allowOpenInterp && depth == 0 {
							if seg < openAt {
								dst = append(dst, Span{int32(seg), int32(openAt), String})
							}
							dst = append(dst, Span{int32(openAt), int32(j + run), Punct})
							dst = appendChildDepth(dst, l, src, j+run, to, depth+1)
							_, _, d := scanMultilineInterpClose(src, j+run, 1, '{', '}', braceCount, lcSlash, lcHash, hasCBlock, hashSpace)
							return dst, true, d
						}
					}
					j += run
					continue
				}
			}
		case interpBraceLuau:
			if c == '{' && depth < 2 {
				if close := scanInterpClose(src, j+1, bodyEnd, '{', '}', lcSlash, hasCBlock); close >= 0 {
					if seg < j {
						dst = append(dst, Span{int32(seg), int32(j), String})
					}
					dst = append(dst, Span{int32(j), int32(j + 1), Punct})
					dst = appendChildDepth(dst, l, src, j+1, close, depth+1)
					dst = append(dst, Span{int32(close), int32(close + 1), Punct})
					j = close + 1
					seg = j
					continue
				}
				if allowOpenInterp && depth == 0 {
					if seg < j {
						dst = append(dst, Span{int32(seg), int32(j), String})
					}
					dst = append(dst, Span{int32(j), int32(j + 1), Punct})
					dst = appendChildDepth(dst, l, src, j+1, to, depth+1)
					_, _, d := scanMultilineInterpClose(src, j+1, 1, '{', '}', 1, lcSlash, lcHash, hasCBlock, hashSpace)
					return dst, true, d
				}
			}
		case interpDollarBrace:
			// HCL escapes literal ${ as $${ (both inside double-quoted strings and heredocs).
			if lits&litHCL != 0 && c == '$' && j+2 < bodyEnd && src[j+1] == '$' && src[j+2] == '{' {
				if seg < j {
					dst = append(dst, Span{int32(seg), int32(j), String})
				}
				dst = append(dst, Span{int32(j), int32(j + 3), Escape})
				j += 3
				seg = j
				continue
			}
			if depth < 2 && c == '$' && j+1 < bodyEnd && src[j+1] == '{' {
				if close := scanInterpClose(src, j+2, bodyEnd, '{', '}', lcSlash, hasCBlock); close >= 0 {
					if seg < j {
						dst = append(dst, Span{int32(seg), int32(j), String})
					}
					dst = append(dst, Span{int32(j), int32(j + 2), Punct})
					dst = appendChildDepth(dst, l, src, j+2, close, depth+1)
					dst = append(dst, Span{int32(close), int32(close + 1), Punct})
					j = close + 1
					seg = j
					continue
				}
				if allowOpenInterp && depth == 0 {
					if seg < j {
						dst = append(dst, Span{int32(seg), int32(j), String})
					}
					dst = append(dst, Span{int32(j), int32(j + 2), Punct})
					dst = appendChildDepth(dst, l, src, j+2, to, depth+1)
					_, _, d := scanMultilineInterpClose(src, j+2, 1, '{', '}', 1, lcSlash, lcHash, hasCBlock, hashSpace)
					return dst, true, d
				}
			}
		case interpHashBrace:
			if depth < 2 && c == '#' && j+1 < bodyEnd && src[j+1] == '{' {
				if close := scanInterpClose(src, j+2, bodyEnd, '{', '}', lcSlash, hasCBlock); close >= 0 {
					if seg < j {
						dst = append(dst, Span{int32(seg), int32(j), String})
					}
					dst = append(dst, Span{int32(j), int32(j + 2), Punct})
					dst = appendChildDepth(dst, l, src, j+2, close, depth+1)
					dst = append(dst, Span{int32(close), int32(close + 1), Punct})
					j = close + 1
					seg = j
					continue
				}
				if allowOpenInterp && depth == 0 {
					if seg < j {
						dst = append(dst, Span{int32(seg), int32(j), String})
					}
					dst = append(dst, Span{int32(j), int32(j + 2), Punct})
					dst = appendChildDepth(dst, l, src, j+2, to, depth+1)
					_, _, d := scanMultilineInterpClose(src, j+2, 1, '{', '}', 1, lcSlash, lcHash, hasCBlock, hashSpace)
					return dst, true, d
				}
			}
		case interpDollarVar, interpShell:
			// PHP curly syntax: "{$obj->prop}" / "{$arr['k']}".
			if lits&litPHP != 0 && depth < 2 && c == '{' && j+1 < bodyEnd && src[j+1] == '$' {
				if close := scanInterpClose(src, j+1, bodyEnd, '{', '}', lcSlash, hasCBlock); close >= 0 {
					if seg < j {
						dst = append(dst, Span{int32(seg), int32(j), String})
					}
					dst = append(dst, Span{int32(j), int32(j + 1), Punct})
					dst = appendChildDepth(dst, l, src, j+1, close, depth+1)
					dst = append(dst, Span{int32(close), int32(close + 1), Punct})
					j = close + 1
					seg = j
					continue
				}
			}
			if c == '$' && j+1 < bodyEnd {
				if depth < 2 && src[j+1] == '{' {
					if close := scanInterpClose(src, j+2, bodyEnd, '{', '}', lcSlash, hasCBlock); close >= 0 {
						if seg < j {
							dst = append(dst, Span{int32(seg), int32(j), String})
						}
						if interp == interpShell {
							dst = appendShellBrace(dst, l, src, j, close, depth)
						} else {
							dst = append(dst, Span{int32(j), int32(j + 2), Punct})
							if l != nil && l.vars && j+2 < close && isIdentStart(src[j+2]) {
								vEnd := scanIdent(src[:close], j+2, false, 0)
								dst = append(dst, Span{int32(j + 2), int32(vEnd), Constant})
								if vEnd < close {
									dst = appendChildDepth(dst, l, src, vEnd, close, depth+1)
								}
							} else {
								dst = appendChildDepth(dst, l, src, j+2, close, depth+1)
							}
							dst = append(dst, Span{int32(close), int32(close + 1), Punct})
						}
						j = close + 1
						seg = j
						continue
					}
					if allowOpenInterp && depth == 0 {
						if seg < j {
							dst = append(dst, Span{int32(seg), int32(j), String})
						}
						dst = append(dst, Span{int32(j), int32(j + 2), Punct})
						dst = appendChildDepth(dst, l, src, j+2, to, depth+1)
						_, _, d := scanMultilineInterpClose(src, j+2, 1, '{', '}', 1, lcSlash, lcHash, hasCBlock, hashSpace)
						return dst, true, d
					}
				}
				if depth < 2 && interp == interpShell && src[j+1] == '(' {
					if close := scanInterpClose(src, j+2, bodyEnd, '(', ')', false, false); close >= 0 {
						if seg < j {
							dst = append(dst, Span{int32(seg), int32(j), String})
						}
						dst = append(dst, Span{int32(j), int32(j + 2), Punct})
						dst = appendChildDepth(dst, l, src, j+2, close, depth+1)
						dst = append(dst, Span{int32(close), int32(close + 1), Punct})
						j = close + 1
						seg = j
						continue
					}
				}
				var varEnd int
				if l != nil && l.vars {
					varEnd = scanVar(src[:bodyEnd], j, l.hyphen)
				} else if isIdentStart(src[j+1]) {
					varEnd = scanIdent(src[:bodyEnd], j+1, false, 0)
				}
				if varEnd > j {
					if seg < j {
						dst = append(dst, Span{int32(seg), int32(j), String})
					}
					dst = append(dst, Span{int32(j), int32(varEnd), Constant})
					j = varEnd
					seg = j
					continue
				}
			}
		}
		if !noEscapes && lits&litPrintf != 0 && c == '%' {
			if pl := scanPrintfVerb(src, j, bodyEnd, rawPython); pl > 0 {
				if seg < j {
					dst = append(dst, Span{int32(seg), int32(j), String})
				}
				dst = append(dst, Span{int32(j), int32(j + pl), Escape})
				j += pl
				seg = j
				continue
			}
		}
		if !noEscapes && lits&litBraceFmt != 0 && (c == '{' || c == '}') {
			if fl := scanRustFmtBrace(src, j, bodyEnd); fl > 0 {
				if seg < j {
					dst = append(dst, Span{int32(seg), int32(j), String})
				}
				dst = append(dst, Span{int32(j), int32(j + fl), Escape})
				j += fl
				seg = j
				continue
			}
		}
		if isMarkup && c == '&' {
			if el := htmlEntityLen(src, j, bodyEnd); el > 0 {
				if seg < j {
					dst = append(dst, Span{int32(seg), int32(j), String})
				}
				dst = append(dst, Span{int32(j), int32(j + el), Escape})
				j += el
				seg = j
				continue
			}
		}
		j++
	}
	if seg < to {
		dst = append(dst, Span{int32(seg), int32(to), String})
	}
	return dst, false, 0
}

// appendShellBrace emits a shell ${...} parameter expansion starting at start
// with its closing '}' at close, treating '#' and '%' operators inside the
// expansion as Operator rather than a line comment.
func appendShellBrace(dst []Span, l *Language, src string, start, close, depth int) []Span {
	dst = append(dst, Span{int32(start), int32(start + 2), Punct})
	k := start + 2
	// Prefix length (${#arr[@]}) or indirect (${!ref}) operator.
	if k < close && (src[k] == '#' || src[k] == '!') {
		dst = append(dst, Span{int32(k), int32(k + 1), Operator})
		k++
	}
	// Variable name or special parameter.
	if k < close {
		if isIdentStart(src[k]) {
			vEnd := scanIdent(src[:close], k, false, 0)
			dst = append(dst, Span{int32(k), int32(vEnd), Constant})
			k = vEnd
		} else if isDigit(src[k]) || src[k] == '@' || src[k] == '*' || src[k] == '?' || src[k] == '#' || src[k] == '$' || src[k] == '!' {
			dst = append(dst, Span{int32(k), int32(k + 1), Constant})
			k++
		}
	}
	// Optional array subscript: [idx], [@], [*].
	if k < close && src[k] == '[' {
		if subClose := scanInterpClose(src, k+1, close, '[', ']', false, false); subClose >= 0 {
			dst = append(dst, Span{int32(k), int32(k + 1), Punct})
			if k+1 < subClose {
				if subClose == k+2 && (src[k+1] == '@' || src[k+1] == '*') {
					dst = append(dst, Span{int32(k + 1), int32(subClose), Constant})
				} else {
					dst = appendChildDepth(dst, l, src, k+1, subClose, depth+1)
				}
			}
			dst = append(dst, Span{int32(subClose), int32(subClose + 1), Punct})
			k = subClose + 1
		}
	}
	// Parameter expansion operator run (##, #, %%, %, :-, :=, //, /, ^^, ,, etc.).
	if k < close {
		opStart := k
		switch src[k] {
		case '#', '%', '/', '^', ',':
			k++
			if k < close && src[k] == src[opStart] {
				k++
			}
		case ':':
			k++
			if k < close && (src[k] == '-' || src[k] == '=' || src[k] == '?' || src[k] == '+') {
				k++
			}
		case '-', '=', '?', '+':
			k++
		}
		if k > opStart {
			dst = append(dst, Span{int32(opStart), int32(k), Operator})
		}
	}
	// Scan remainder without letting '#' open a shell comment.
	for k < close {
		hash := strings.IndexByte(src[k:close], '#')
		if hash < 0 {
			dst = appendChildDepth(dst, l, src, k, close, depth+1)
			break
		}
		if hash > 0 {
			dst = appendChildDepth(dst, l, src, k, k+hash, depth+1)
		}
		hEnd := k + hash + 1
		for hEnd < close && src[hEnd] == '#' {
			hEnd++
		}
		dst = append(dst, Span{int32(k + hash), int32(hEnd), Operator})
		k = hEnd
	}
	dst = append(dst, Span{int32(close), int32(close + 1), Punct})
	return dst
}

// htmlEntityLen reports the byte length of an HTML/XML character reference
// (&amp;, &#123;, &#x1F600;) starting at src[j], or 0 when not a valid entity.
func htmlEntityLen(src string, j, limit int) int {
	if j+3 >= limit || src[j] != '&' {
		return 0
	}
	k := j + 1
	if src[k] == '#' {
		k++
		if k >= limit {
			return 0
		}
		if src[k] == 'x' || src[k] == 'X' {
			k++
			start := k
			for k < limit && k-start < 6 && isHex(src[k]) {
				k++
			}
			if k > start && k < limit && src[k] == ';' {
				return k + 1 - j
			}
			return 0
		}
		start := k
		for k < limit && k-start < 7 && isDigit(src[k]) {
			k++
		}
		if k > start && k < limit && src[k] == ';' {
			return k + 1 - j
		}
		return 0
	}
	if !isASCIILetter(src[k]) {
		return 0
	}
	start := k
	k++
	for k < limit && k-start < 32 && (isASCIILetter(src[k]) || isDigit(src[k])) {
		k++
	}
	if k-start >= 2 && k < limit && src[k] == ';' {
		return k + 1 - j
	}
	return 0
}

// scanPrintfVerb reports the byte length of a printf-family format verb
// starting at '%' in src[j:limit), or 0 when not a valid format specifier.
// Space is intentionally excluded from flags so prose like "50% done" stays String.
func scanPrintfVerb(src string, j, limit int, allowPyKey bool) int {
	if j+1 >= limit || src[j] != '%' {
		return 0
	}
	if src[j+1] == '%' {
		return 2
	}
	k := j + 1
	if allowPyKey && src[k] == '(' {
		end := k + 1
		for end < limit && end-k <= 32 && src[end] != ')' && !isSpaceByte(src[end]) && src[end] != '"' && src[end] != '\'' {
			end++
		}
		if end > k+1 && end < limit && src[end] == ')' {
			k = end + 1
		}
	}
	// Optional Go argument index [1] or positional 1$ before flags.
	if k < limit && src[k] == '[' {
		end := k + 1
		for end < limit && isDigit(src[end]) {
			end++
		}
		if end > k+1 && end < limit && src[end] == ']' {
			k = end + 1
		}
	} else if k < limit && isDigit(src[k]) {
		end := k
		for end < limit && isDigit(src[end]) {
			end++
		}
		if end < limit && src[end] == '$' {
			k = end + 1
		}
	}
	for k < limit && (src[k] == '-' || src[k] == '+' || src[k] == '#' || src[k] == '0') {
		k++
	}
	hasWidth := false
	if k < limit && src[k] == '*' {
		hasWidth = true
		k++
	} else if k < limit && isDigit(src[k]) {
		hasWidth = true
		for k < limit && isDigit(src[k]) {
			k++
		}
	}
	hasPrec := false
	if k < limit && src[k] == '.' {
		hasPrec = true
		k++
		if k < limit && src[k] == '*' {
			k++
		} else {
			for k < limit && isDigit(src[k]) {
				k++
			}
		}
	}
	// Go argument index right before verb (e.g. %[1]v, %.2[1]f).
	if k < limit && src[k] == '[' {
		end := k + 1
		for end < limit && isDigit(src[end]) {
			end++
		}
		if end > k+1 && end < limit && src[end] == ']' {
			k = end + 1
		}
	}
	hasMod := false
	if k < limit {
		switch src[k] {
		case 'h', 'l':
			hasMod = true
			ch := src[k]
			k++
			if k < limit && src[k] == ch {
				k++
			}
		case 'L', 'z', 'j', 't':
			hasMod = true
			k++
		}
	}
	if k >= limit {
		return 0
	}
	switch src[k] {
	case 'd', 'i', 'u', 'o', 'x', 'X', 'f', 'e', 'E', 'g', 'G', 's', 'c', 'p', 'v', 'q', 't', 'b':
		// Avoid false-matching URL percent-escapes glued inside URLs like
		// "https://example.com/a%2fb%3dc" (%2f, %3d, %2b, %2c, %2e, %3b, %3c, %3e, %3f).
		if hasWidth && !hasPrec && !hasMod && j > 0 && isIdentCont(src[j-1]) && k+1 < limit && isIdentCont(src[k+1]) {
			return 0
		}
		return k + 1 - j
	case 'F':
		// Avoid false-matching URL percent-escapes like %2F while keeping %.2F and %F.
		if !hasWidth || hasPrec || hasMod {
			return k + 1 - j
		}
	case 'T', 'w', 'r':
		if !hasWidth && !hasPrec && !hasMod {
			return k + 1 - j
		}
	}
	return 0
}

// scanRustFmtBrace reports the byte length of a Rust format! placeholder
// ({}, {0}, {name:?}, {val:08x}, {{, }}) starting at src[j:limit), or 0 when
// the braces look like literal prose or JSON rather than a format placeholder.
func scanRustFmtBrace(src string, j, limit int) int {
	c := src[j]
	if j+1 < limit && src[j+1] == c {
		return 2
	}
	if c != '{' {
		return 0
	}
	k := j + 1
	if k < limit && isDigit(src[k]) {
		for k < limit && isDigit(src[k]) {
			k++
		}
	} else if k < limit && isIdentStart(src[k]) {
		k = scanIdent(src[:limit], k, false, 0)
	}
	if k < limit && src[k] == '}' {
		return k + 1 - j
	}
	if k >= limit || src[k] != ':' {
		return 0
	}
	k++
	// Optional fill + alignment (<, ^, >).
	if k+1 < limit && (src[k+1] == '<' || src[k+1] == '^' || src[k+1] == '>') &&
		src[k] != '{' && src[k] != '}' && src[k] != '"' && src[k] != '\'' && !isSpaceByte(src[k]) {
		k += 2
	} else if k < limit && (src[k] == '<' || src[k] == '^' || src[k] == '>') {
		k++
	}
	for k < limit && src[k] != '}' {
		b := src[k]
		if isDigit(b) || isASCIILetter(b) || b == '_' || b == '+' || b == '-' ||
			b == '#' || b == '.' || b == '*' || b == '$' || b == '?' {
			k++
			continue
		}
		return 0
	}
	if k < limit && src[k] == '}' {
		return k + 1 - j
	}
	return 0
}

// escapeLen returns the byte length of the escape sequence starting at src[j].
// Backtick escapes (PowerShell) honor `u{...} and single-character escapes;
// backslash escapes cover hex (\xHH), Unicode (\uHHHH, \UHHHHHHHH, \u{...}),
// octal (\033), and UTF-8 rune escapes without splitting a multi-byte rune.
func escapeLen(src string, j, limit int, esc byte) int {
	if j+1 >= limit {
		return 1
	}
	c := src[j+1]
	if esc == '`' {
		if c == 'u' && j+2 < limit && src[j+2] == '{' {
			k := j + 3
			for k < limit && k < j+9 && isHex(src[k]) {
				k++
			}
			if k > j+3 && k < limit && src[k] == '}' {
				return k + 1 - j
			}
		}
		if _, w := utf8.DecodeRuneInString(src[j+1 : limit]); w > 1 {
			return 1 + w
		}
		return 2
	}
	switch c {
	case 'x', 'X':
		k := j + 2
		for k < limit && k < j+4 && isHex(src[k]) {
			k++
		}
		if k > j+2 {
			return k - j
		}
	case 'u':
		if j+2 < limit && src[j+2] == '{' {
			k := j + 3
			for k < limit && k < j+11 && isHex(src[k]) {
				k++
			}
			if k > j+3 && k < limit && src[k] == '}' {
				return k + 1 - j
			}
		}
		k := j + 2
		for k < limit && k < j+6 && isHex(src[k]) {
			k++
		}
		if k > j+2 {
			return k - j
		}
	case 'U':
		k := j + 2
		for k < limit && k < j+10 && isHex(src[k]) {
			k++
		}
		if k > j+2 {
			return k - j
		}
	default:
		if c >= '0' && c <= '7' {
			k := j + 2
			for k < limit && k < j+4 && src[k] >= '0' && src[k] <= '7' {
				k++
			}
			return k - j
		}
	}
	if _, w := utf8.DecodeRuneInString(src[j+1 : limit]); w > 1 {
		return 1 + w
	}
	return 2
}

// openInterpConfig resolves the interpolation kind, delimiters, and closing
// brace count for an open multiline string state.
func openInterpConfig(st scanState, rules []stringRule) (ik interpKind, openCh, closeCh byte, braceCount int) {
	openCh, closeCh, braceCount = '{', '}', 1
	if st.raw() {
		ik = interpBrace
		if rawKind(st.rule()) == rawCSharpRaw {
			braceCount = st.interpDollars()
		}
		return ik, openCh, closeCh, braceCount
	}
	if idx := st.rule() - 1; idx >= 0 && idx < len(rules) {
		ik = rules[idx].Interp
		if st.isInterp() {
			ik = interpBrace
		}
		if ik == interpBackslash {
			openCh, closeCh = '(', ')'
		}
	}
	return ik, openCh, closeCh, braceCount
}

// findQuoteClose finds the matching closing quote q inside src[from:limit),
// honoring esc escapes when esc != 0 (for example '\\' in JS/TS/PHP/C strings
// and template literals, or 0 for HTML attributes and TOML literal strings),
// or returns -1 if unclosed.
func findQuoteClose(src string, from, limit int, q, esc byte) int {
	for k := from; k < limit; {
		if esc != 0 && src[k] == esc && k+1 < limit {
			k += 2
			continue
		}
		if src[k] == q {
			return k
		}
		k++
	}
	return -1
}

// scanInterpClose finds the matching closeCh for an interpolation opened with
// openCh before from, staying inside [from, limit) and skipping balanced inner
// quotes (plus inline comments when lcSlash or hasCBlock is set) so an embedded
// "}" or ")" inside a nested string or comment does not close early, while a
// lone apostrophe (such as Shell "${VAR:-don't}") never swallows "}".
func scanInterpClose(src string, from, limit int, openCh, closeCh byte, lcSlash, hasCBlock bool) int {
	depth := 1
	for k := from; k < limit; k++ {
		c := src[k]
		if c == '"' || c == '\'' || c == '`' {
			if end := findQuoteClose(src, k+1, limit, c, '\\'); end >= 0 {
				k = end
				continue
			}
		}
		if lcSlash && c == '/' && k+1 < limit && src[k+1] == '/' {
			return -1
		}
		if hasCBlock && c == '/' && k+1 < limit && src[k+1] == '*' {
			if end := strings.Index(src[k+2:limit], "*/"); end >= 0 {
				k = k + 2 + end + 1
				continue
			}
			return -1
		}
		switch c {
		case openCh:
			depth++
		case closeCh:
			depth--
			if depth == 0 {
				return k
			}
		}
	}
	return -1
}

// scanInterpCloseN finds the matching run of n '}' braces for C# multi-dollar
// raw string interpolations (e.g. $$"""{{expr}}"""), or -1 if unclosed.
func scanInterpCloseN(src string, from, limit, n int, lcSlash, hasCBlock bool) int {
	depth := 1
	for k := from; k < limit; k++ {
		c := src[k]
		if c == '"' || c == '\'' {
			if end := findQuoteClose(src, k+1, limit, c, '\\'); end >= 0 {
				k = end
				continue
			}
		}
		if lcSlash && c == '/' && k+1 < limit && src[k+1] == '/' {
			return -1
		}
		if hasCBlock && c == '/' && k+1 < limit && src[k+1] == '*' {
			if end := strings.Index(src[k+2:limit], "*/"); end >= 0 {
				k = k + 2 + end + 1
				continue
			}
			return -1
		}
		switch c {
		case '{':
			depth++
		case '}':
			if depth == 1 {
				run := 1
				for k+run < limit && src[k+run] == '}' && run < n {
					run++
				}
				if run == n {
					return k
				}
			} else {
				depth--
			}
		}
	}
	return -1
}

// scanMultilineInterpClose scans src[from:] tracking openCh/closeCh depth for
// an interpolation that spans multiple lines. It returns (closeAt, closeEnd,
// newDepth); closeAt is -1 when the interpolation stays open past EOL.
func scanMultilineInterpClose(src string, from, depth int, openCh, closeCh byte, braceCount int, lcSlash, lcHash, hasCBlock, hashSpace bool) (closeAt, closeEnd, newDepth int) {
	if depth < 1 {
		depth = 1
	}
	if depth >= 31 {
		return -1, -1, 31
	}
	n := len(src)
	for k := from; k < n; k++ {
		c := src[k]
		if c == '"' || c == '\'' || c == '`' {
			if end := findQuoteClose(src, k+1, n, c, '\\'); end >= 0 {
				k = end
				continue
			}
		}
		if lcSlash && c == '/' && k+1 < n && src[k+1] == '/' {
			break
		}
		if lcHash && c == '#' && (!hashSpace || k == from || isSpaceByte(src[k-1])) {
			break
		}
		if hasCBlock && c == '/' && k+1 < n && src[k+1] == '*' {
			if end := strings.Index(src[k+2:], "*/"); end >= 0 {
				k = k + 2 + end + 1
				continue
			}
			break
		}
		switch c {
		case openCh:
			if depth+1 >= 31 {
				return -1, -1, 31
			}
			depth++
		case closeCh:
			if depth == 1 && braceCount > 1 {
				run := 1
				for k+run < n && src[k+run] == closeCh && run < braceCount {
					run++
				}
				if run == braceCount {
					return k, k + braceCount, 0
				}
				continue
			}
			depth--
			if depth == 0 {
				return k, k + 1, 0
			}
		}
	}
	return -1, -1, depth
}

// splitFormatSpec splits an f-string / C# interpolation interior [from, to) at
// a top-level format specifier (':') or (when allowConv is set, for Python) a
// conversion ('!r', '!s', '!a'), returning the end of the expression part.
// Ternary '?' / ':' pairs at top level stay part of the expression.
func splitFormatSpec(src string, from, to int, allowConv bool) int {
	paren, brack, brace, tern := 0, 0, 0, 0
	for k := from; k < to; k++ {
		c := src[k]
		if c == '"' || c == '\'' {
			q := c
			k++
			for k < to {
				if src[k] == '\\' && k+1 < to {
					k += 2
					continue
				}
				if src[k] == q {
					break
				}
				k++
			}
			continue
		}
		switch c {
		case '(':
			paren++
		case ')':
			if paren > 0 {
				paren--
			}
		case '[':
			brack++
		case ']':
			if brack > 0 {
				brack--
			}
		case '{':
			brace++
		case '}':
			if brace > 0 {
				brace--
			}
		case '?':
			if paren == 0 && brack == 0 && brace == 0 {
				// Ignore nullish coalescing '??', optional chaining '?.', and
				// C# null-conditional indexing '?['.
				if k+1 < to && (src[k+1] == '?' || src[k+1] == '.' || src[k+1] == '[') {
					k++
					if src[k] == '[' {
						brack++
					}
					continue
				}
				tern++
			}
		case ':':
			if paren == 0 && brack == 0 && brace == 0 {
				// Leave Python walrus ":=" and C# namespace alias "::" as part of the expression.
				if k+1 < to && (src[k+1] == '=' || src[k+1] == ':') {
					k++
					continue
				}
				if tern > 0 {
					tern--
					continue
				}
				return k
			}
		case '!':
			if allowConv && k > from && paren == 0 && brack == 0 && brace == 0 && k+1 < to {
				switch src[k+1] {
				case 'r', 's', 'a':
					if k+2 == to || src[k+2] == ':' {
						return k
					}
				}
			}
		}
	}
	return to
}

// appendChild scans src[from:to] with inner and appends its spans, shifted by
// from, to dst. A child region is a fresh expression: it carries no state into
// the next line.
func appendChild(dst []Span, inner *Language, src string, from, to int) []Span {
	return appendChildDepth(dst, inner, src, from, to, 1)
}

// appendChildDepth is appendChild with an explicit interpolation nesting depth.
func appendChildDepth(dst []Span, inner *Language, src string, from, to, depth int) []Span {
	if from >= to || inner == nil {
		return dst
	}
	prev := len(dst)
	if inner.markup {
		dst, _ = inner.lineMarkup(dst, src[from:to], 0, slab.TokenMax)
	} else {
		initSt := scanState(0)
		if inner.regex || inner.jsx {
			initSt = stateExpr
		}
		dst, _ = inner.lineJS(dst, src[from:to], 0, initSt, nil, nil, depth, slab.TokenMax)
	}
	for k := prev; k < len(dst); k++ {
		dst[k].Start += int32(from)
		dst[k].End += int32(from)
	}
	return dst
}

// scanString scans from i for the close of rule, reporting where the string
// ends, whether it closed on this line, and whether the body contains any
// escape, interpolation, or format placeholder that requires appendStringState.
// When interp is active, balanced interpolation regions on the same line are
// stepped over so inner quotes do not close the outer string early; an
// unclosed interpolation in a multiline string ends the scan at EOL so quotes
// inside the multiline expression cannot close the outer string prematurely.
func scanString(src string, i int, rule *stringRule, triple bool, interp interpKind, lits literalFlags, lcSlash, hasCBlock bool) (int, bool, bool) {
	n := len(src)
	if !rule.Pair && !triple && interp == interpNone && !rule.DoubleEscape {
		quote := rule.Quote
		esc := rule.Escape
		hasPrintf := lits&litPrintf != 0
		hasBraceFmt := lits&litBraceFmt != 0
		if esc == 0 && !hasPrintf && !hasBraceFmt {
			if k := strings.IndexByte(src[i:], quote); k >= 0 {
				return i + k + 1, true, false
			}
			return n, false, false
		}
		special := false
		if !hasPrintf && !hasBraceFmt {
			for j := i; j < n; j++ {
				c := src[j]
				if esc != 0 && c == esc && j+1 < n {
					special = true
					j++
					continue
				}
				if c == quote {
					return j + 1, true, special
				}
			}
			return n, false, special
		}
		for j := i; j < n; j++ {
			c := src[j]
			if esc != 0 && c == esc && j+1 < n {
				special = true
				j++
				continue
			}
			if c == quote {
				return j + 1, true, special
			}
			if (hasPrintf && c == '%') || (hasBraceFmt && (c == '{' || c == '}')) {
				special = true
			}
		}
		return n, false, special
	}
	multi := rule.MultiLine || triple
	special := false
	for j := i; j < n; {
		c := src[j]
		if rule.Pair {
			// nix spells both the delimiter and its escapes with '':
			// ''', ''${, and ''\<char> stay escaped, never closing.
			if c == rule.Quote && j+1 < n && src[j+1] == rule.Quote {
				if j+2 < n {
					switch src[j+2] {
					case rule.Quote:
						special = true
						j += 3
						continue
					case '$':
						if j+3 < n && src[j+3] == '{' {
							special = true
							j += 4
							continue
						}
					case '\\':
						special = true
						if j+3 < n {
							_, w := utf8.DecodeRuneInString(src[j+3:])
							j += 3 + w
						} else {
							j += 3
						}
						continue
					}
				}
				return j + 2, true, special
			}
			if interp == interpDollarBrace && c == '$' && j+1 < n && src[j+1] == '{' {
				special = true
				if close := scanInterpClose(src, j+2, n, '{', '}', lcSlash, hasCBlock); close >= 0 {
					j = close + 1
					continue
				}
				if multi {
					return n, false, true
				}
			}
			j++
			continue
		}
		if rule.Escape != 0 && c == rule.Escape && j+1 < n {
			special = true
			if interp == interpBackslash && src[j+1] == '(' {
				if close := scanInterpClose(src, j+2, n, '(', ')', lcSlash, hasCBlock); close >= 0 {
					j = close + 1
					continue
				}
				if multi {
					return n, false, true
				}
			}
			j += 2
			continue
		}
		switch interp {
		case interpDollarBrace:
			if c == '$' && j+1 < n {
				if lits&litHCL != 0 && j+2 < n && src[j+1] == '$' && src[j+2] == '{' {
					special = true
					j += 3
					continue
				}
				if src[j+1] == '{' {
					special = true
					if close := scanInterpClose(src, j+2, n, '{', '}', lcSlash, hasCBlock); close >= 0 {
						j = close + 1
						continue
					}
					if multi {
						return n, false, true
					}
				}
			}
		case interpDollarVar:
			if lits&litPHP != 0 && c == '{' && j+1 < n && src[j+1] == '$' {
				special = true
				if close := scanInterpClose(src, j+1, n, '{', '}', lcSlash, hasCBlock); close >= 0 {
					j = close + 1
					continue
				}
			}
			if c == '$' && j+1 < n {
				special = true
				if src[j+1] == '{' {
					if close := scanInterpClose(src, j+2, n, '{', '}', lcSlash, hasCBlock); close >= 0 {
						j = close + 1
						continue
					}
					if multi {
						return n, false, true
					}
				}
			}
		case interpShell:
			if c == '$' && j+1 < n {
				special = true
				if src[j+1] == '{' {
					if close := scanInterpClose(src, j+2, n, '{', '}', false, false); close >= 0 {
						j = close + 1
						continue
					}
					if multi {
						return n, false, true
					}
				} else if src[j+1] == '(' {
					if close := scanInterpClose(src, j+2, n, '(', ')', false, false); close >= 0 {
						j = close + 1
						continue
					}
				}
			}
		case interpHashBrace:
			if c == '#' && j+1 < n && src[j+1] == '{' {
				special = true
				if close := scanInterpClose(src, j+2, n, '{', '}', lcSlash, hasCBlock); close >= 0 {
					j = close + 1
					continue
				}
				if multi {
					return n, false, true
				}
			}
		case interpBrace:
			if c == '{' {
				special = true
				if j+1 < n && src[j+1] == '{' {
					j += 2
					continue
				}
				if close := scanInterpClose(src, j+1, n, '{', '}', lcSlash, hasCBlock); close >= 0 {
					j = close + 1
					continue
				}
				if multi {
					return n, false, true
				}
			} else if c == '}' && j+1 < n && src[j+1] == '}' {
				special = true
				j += 2
				continue
			}
		case interpBraceLuau:
			if c == '{' {
				special = true
				if close := scanInterpClose(src, j+1, n, '{', '}', lcSlash, hasCBlock); close >= 0 {
					j = close + 1
					continue
				}
				if multi {
					return n, false, true
				}
			}
		}
		if lits&litPrintf != 0 && c == '%' {
			special = true
		} else if lits&litBraceFmt != 0 && (c == '{' || c == '}') {
			special = true
		}
		if c == rule.Quote {
			if !triple && rule.DoubleEscape && j+1 < n && src[j+1] == rule.Quote {
				special = true
				j += 2
				continue
			}
			if !triple {
				return j + 1, true, special
			}
			if j+3 <= n && src[j+1] == rule.Quote && src[j+2] == rule.Quote {
				// Triple-quoted strings ending with 1-2 literal quotes
				// (e.g. `"""He said "hi""""`) close on the final three quotes.
				k := j + 3
				for k < n && src[k] == rule.Quote {
					k++
				}
				if k-j <= 5 {
					return k, true, special
				}
				return j + 3, true, special
			}
			j++
			continue
		}
		j++
	}
	return n, false, special
}

// rawOpen recognizes a raw string opener at src[i] permitted by rawMask. It
// reports the kind, terminator run or quote count, body start, and (for C++ or
// SQL dollar quotes) the delimiter, or ok false to fall through.
func rawOpen(src string, i int, c byte, rawMask uint16) (kind rawKind, count, body int, delim string, ok bool) {
	n := len(src)
	switch c {
	case 'r':
		if rawMask&(1<<rawRust) != 0 { // Rust r"..." / r#"..."#
			j, hash := i+1, 0
			for j < n && src[j] == '#' {
				j, hash = j+1, min(hash+1, 15)
			}
			if j < n && src[j] == '"' {
				return rawRust, hash, j + 1, "", true
			}
		}
		if rawMask&(1<<rawNim) != 0 && i+1 < n && src[i+1] == '"' { // Nim r"..." / r"""..."""
			if i+3 < n && src[i+2] == '"' && src[i+3] == '"' {
				return rawNim, 3, i + 4, "", true
			}
			return rawNim, 1, i + 2, "", true
		}
	case 'b', 'c': // Rust br"..." / br#"..."# and cr"..." / cr#"..."#
		if rawMask&(1<<rawRust) != 0 && i+1 < n && src[i+1] == 'r' {
			j, hash := i+2, 0
			for j < n && src[j] == '#' {
				j, hash = j+1, min(hash+1, 15)
			}
			if j < n && src[j] == '"' {
				return rawRust, hash, j + 1, "", true
			}
		}
	case '#': // Swift #"..."#, ##"..."## and multiline #"""..."""#
		if rawMask&(1<<rawSwift) != 0 {
			j, hash := i, 0
			for j < n && src[j] == '#' {
				j, hash = j+1, min(hash+1, 15)
			}
			if hash >= 1 && j < n && src[j] == '"' {
				if j+2 < n && src[j+1] == '"' && src[j+2] == '"' {
					return rawSwiftMulti, hash, j + 3, "", true
				}
				return rawSwift, hash, j + 1, "", true
			}
		}
	case '@': // C# / F# / Jsonnet @"...", Jsonnet @'...'
		if rawMask&(1<<rawCSharpVerbatim) != 0 && i+1 < n && src[i+1] == '"' {
			return rawCSharpVerbatim, 0, i + 2, "", true
		}
		if rawMask&(1<<rawSingleVerbatim) != 0 && i+1 < n && src[i+1] == '\'' {
			return rawSingleVerbatim, 0, i + 2, "", true
		}
	case '"': // C# """...""" with three or more quotes (supports 4+ quote delimiters)
		if rawMask&(1<<rawCSharpRaw) != 0 {
			j := i
			for j < n && src[j] == '"' {
				j++
			}
			q := j - i
			if q >= 3 {
				// An even run of 6+ quotes with nothing trailing (like """""")
				// is an empty raw string: half opener, half closer.
				if q >= 6 && q%2 == 0 && (j == n || src[j] == ';' || src[j] == ',' ||
					src[j] == ')' || src[j] == '}' || src[j] == ' ' || src[j] == '\t') {
					half := min(q/2, 15)
					return rawCSharpRaw, half, i + half, "", true
				}
				return rawCSharpRaw, min(q, 15), j, "", true
			}
		}
	case '[': // Lua [==[ ... ]==]
		if rawMask&(1<<rawLua) != 0 {
			if eq, body, ok := luaLevelOpen(src, i); ok {
				return rawLua, eq, body, "", true
			}
		}
	case 'R':
		if rawMask&(1<<rawNim) != 0 && i+1 < n && src[i+1] == '"' { // Nim R"..." / R"""..."""
			if i+3 < n && src[i+2] == '"' && src[i+3] == '"' {
				return rawNim, 3, i + 4, "", true
			}
			return rawNim, 1, i + 2, "", true
		}
		if rawMask&(1<<rawCpp) != 0 && i+1 < n && src[i+1] == '"' { // C++ R"delim( ... )delim"
			if d, j, ok := scanCppDelim(src, i+2); ok {
				return rawCpp, 0, j + 1, d, true
			}
		}
	case 'L', 'u', 'U': // C++ wide/UTF raw strings: LR"(", uR"(", UR"(", u8R"("
		if rawMask&(1<<rawCpp) != 0 {
			rPos := i + 1
			if c == 'u' && rPos < n && src[rPos] == '8' {
				rPos++
			}
			if rPos+1 < n && src[rPos] == 'R' && src[rPos+1] == '"' {
				if d, j, ok := scanCppDelim(src, rPos+2); ok {
					return rawCpp, 0, j + 1, d, true
				}
			}
		}
	case '$': // PostgreSQL dollar-quoted strings: $$...$$ and $tag$...$tag$
		if rawMask&(1<<rawSQLDollar) != 0 && i+1 < n {
			if src[i+1] == '$' {
				return rawSQLDollar, 0, i + 2, "", true
			}
			if isIdentStart(src[i+1]) {
				k := i + 2
				for k < n && k-(i+1) < 16 && isIdentCont(src[k]) {
					k++
				}
				if k < n && src[k] == '$' {
					return rawSQLDollar, 0, k + 1, src[i+1 : k], true
				}
			}
		}
	}
	return 0, 0, 0, "", false
}

// scanCppDelim reads the 0-16 character delimiter between R" and (.
func scanCppDelim(src string, i int) (string, int, bool) {
	j := i
	for j < len(src) && j-i < 16 && src[j] != '(' {
		c := src[j]
		if c == ' ' || c == ')' || c == '\\' || c < 0x20 || c == 0x7f {
			return "", 0, false
		}
		j++
	}
	if j >= len(src) || src[j] != '(' {
		return "", 0, false
	}
	return src[i:j], j, true
}

// scanRaw scans a raw string from the first body byte for its terminator.
// When interpBraces > 0 (C# verbatim/raw interpolated strings), balanced
// interpolation regions are stepped over so quotes inside {expr} do not close
// the outer literal early, and an unclosed multiline interpolation stops the
// scan at EOL.
func scanRaw(src string, i int, kind rawKind, count int, delim string, interpBraces int) (int, bool) {
	n := len(src)
	if count >= 15 {
		switch kind {
		case rawRust, rawSwift, rawSwiftMulti, rawCSharpRaw, rawLua:
			return n, false
		}
	}
	if kind == rawCSharpRaw && interpBraces >= 7 {
		return n, false
	}
	if delim == missingRawDelimiter && (kind == rawCpp || kind == rawSQLDollar) {
		return n, false
	}
	switch kind {
	case rawCpp:
		// The closer is ")" plus the delimiter plus a quote.
		for j := i; j < n; j++ {
			if src[j] == ')' && j+len(delim)+1 < n && src[j+1+len(delim)] == '"' &&
				(len(delim) == 0 || src[j+1:j+1+len(delim)] == delim) {
				return j + 2 + len(delim), true
			}
		}
		return n, false
	case rawSQLDollar:
		// The closer is "$" plus the delimiter plus "$".
		dLen := len(delim)
		for j := i; j+dLen+1 < n; j++ {
			if src[j] == '$' && src[j+1+dLen] == '$' &&
				(dLen == 0 || src[j+1:j+1+dLen] == delim) {
				return j + 2 + dLen, true
			}
		}
		return n, false
	case rawRust, rawSwift:
		// The closer is a quote followed by exactly count hashes.
		for j := i; j < n; j++ {
			if src[j] == '"' {
				k := j + 1
				for k < n && k-(j+1) < count && src[k] == '#' {
					k++
				}
				if k-(j+1) == count {
					return k, true
				}
			}
		}
		return n, false
	case rawSwiftMulti:
		// The closer is three quotes followed by exactly count hashes.
		for j := i; j+2 < n; j++ {
			if src[j] == '"' && src[j+1] == '"' && src[j+2] == '"' {
				k := j + 3
				for k < n && k-(j+3) < count && src[k] == '#' {
					k++
				}
				if k-(j+3) == count {
					return k, true
				}
			}
		}
		return n, false
	case rawCSharpVerbatim:
		// A doubled quote is an escaped quote; a lone quote closes. When
		// interpolated ($@"..."), step over {expr} so inner quotes stay inside.
		for j := i; j < n; j++ {
			if interpBraces > 0 && src[j] == '{' {
				if j+1 < n && src[j+1] == '{' {
					j++
					continue
				}
				if close := scanInterpClose(src, j+1, n, '{', '}', true, true); close >= 0 {
					j = close
					continue
				}
				return n, false
			}
			if src[j] == '"' {
				if j+1 < n && src[j+1] == '"' {
					j++
					continue
				}
				return j + 1, true
			}
		}
		return n, false
	case rawSingleVerbatim:
		// Jsonnet @'...' single-quoted verbatim string ('' escapes ').
		for j := i; j < n; j++ {
			if src[j] == '\'' {
				if j+1 < n && src[j+1] == '\'' {
					j++
					continue
				}
				return j + 1, true
			}
		}
		return n, false
	case rawCSharpRaw:
		// The closer is at least count quotes. When interpolated ($""" / $$"""),
		// step over runs of interpBraces braces so inner quotes stay inside.
		for j := i; j < n; {
			if interpBraces > 0 && src[j] == '{' {
				run := 1
				for j+run < n && src[j+run] == '{' {
					run++
				}
				if interpBraces == 1 {
					if run >= 2 {
						j += 2
						continue
					}
					if close := scanInterpClose(src, j+1, n, '{', '}', true, true); close >= 0 {
						j = close + 1
						continue
					}
					return n, false
				} else if run >= interpBraces {
					if close := scanInterpCloseN(src, j+run, n, interpBraces, true, true); close >= 0 {
						j = close + interpBraces
						continue
					}
					return n, false
				}
				j += run
				continue
			}
			if src[j] != '"' {
				j++
				continue
			}
			k := j
			for k < n && src[k] == '"' {
				k++
			}
			if k-j >= count {
				return k, true
			}
			j = k
		}
		return n, false
	case rawLua:
		// The closer is "]" plus exactly count "=" plus "]".
		for j := i; j < n; j++ {
			if src[j] != ']' {
				continue
			}
			k := j + 1
			for k < n && k-(j+1) < count && src[k] == '=' {
				k++
			}
			if k-(j+1) == count && k < n && src[k] == ']' {
				return k + 1, true
			}
		}
		return n, false
	}
	return n, false
}

// addDelim interns a raw string delimiter in the builder's side table and
// returns its one-based index, or zero if dels is nil or full.
//
// Note: stateDelim is 5 bits (values 1..31), so at most 31 distinct multiline
// raw delimiters can be interned per builder. Overflow appends an empty 32nd
// sentinel so len(*dels) > 31 reliably marks the cursor degraded and resDelim
// returns missingRawDelimiter to prevent premature closes.
func addDelim(dels *[]string, d string) int {
	if dels == nil {
		return 0
	}
	limit := min(len(*dels), 31)
	for i, e := range (*dels)[:limit] {
		if e == d {
			return i + 1
		}
	}
	if len(*dels) >= 31 {
		if len(*dels) == 31 {
			*dels = append(*dels, "")
		}
		return 0
	}
	*dels = append(*dels, d)
	return len(*dels)
}

const missingRawDelimiter = "\x00"

// resDelim resolves a state delimiter index against the side table, using an
// impossible delimiter when the index is missing so the raw state cannot close.
func resDelim(dels *[]string, idx int) string {
	if idx <= 0 {
		return ""
	}
	if dels == nil || idx > 31 || idx > len(*dels) {
		return missingRawDelimiter
	}
	return (*dels)[idx-1]
}

// interpOpen recognizes a C# interpolated string prefix at src[i], where the
// quote is preceded by "$", "$@" or "@$". It reports where the body starts,
// whether that body is verbatim, the quote count (>=3) for raw interpolated
// strings ($""" / $$"""), and the leading '$' count (1..7).
func interpOpen(src string, i int) (body int, verbatim bool, rawQuotes, dollars int, ok bool) {
	n := len(src)
	j := i
	dollars = 1
	switch src[i] {
	case '$':
		for j < n && src[j] == '$' {
			j++
		}
		dollars = min(j-i, 7)
		if j < n && src[j] == '@' && j == i+1 {
			j++
			verbatim = true
		}
	case '@':
		if i+1 >= n || src[i+1] != '$' {
			return 0, false, 0, 0, false
		}
		j, verbatim = i+2, true
	default:
		return 0, false, 0, 0, false
	}
	if j >= n || src[j] != '"' {
		return 0, false, 0, 0, false
	}
	if !verbatim && j+2 < n && src[j+1] == '"' && src[j+2] == '"' {
		k := j
		for k < n && src[k] == '"' {
			k++
		}
		q := k - j
		if q >= 6 && q%2 == 0 && (k == n || src[k] == ';' || src[k] == ',' ||
			src[k] == ')' || src[k] == '}' || src[k] == ' ' || src[k] == '\t') {
			half := min(q/2, 15)
			return j + half, false, half, dollars, true
		}
		return k, false, min(q, 15), dollars, true
	}
	if j > i+1 && !verbatim {
		// Multiple '$' without """ is not an ordinary C# interpolated string.
		return 0, false, 0, 0, false
	}
	return j + 1, verbatim, 0, dollars, true
}
