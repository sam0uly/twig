package crayon

import (
	"strings"
	"unicode/utf8"

	"samouly.fun/twig/crayon/internal/slab"
)

// line tokenizes one line, appending its spans to dst and returning the state
// at the end of the line without allocating when dst has capacity.
func (l *Language) line(dst []Span, src string, st scanState) ([]Span, scanState) {
	if l == nil {
		return dst, 0
	}
	if !l.jsx && !l.markup {
		return l.lineJS(dst, src, 0, st, nil, nil, 0, slab.TokenMax)
	}
	return l.scanLine(dst, src, st, nil, nil, slab.TokenMax)
}

// scanLine is like line, adding the scanner's raw-delimiter table and lazy
// heredoc queue. maxEmit caps emitted spans by start offset (slab.TokenMax for
// normal lines, -1 when only advancing scanner state).
func (l *Language) scanLine(dst []Span, src string, st scanState, dels *[]string, hds **heredocSet, maxEmit int) ([]Span, scanState) {
	if l == nil {
		return dst, 0
	}
	if l.jsx && st.mode() != modeJS {
		return l.lineJSX(dst, src, st, dels, maxEmit)
	}
	before := uint8(0)
	if hds != nil && *hds != nil {
		before = (*hds).n
	}
	if l.markup {
		return l.lineMarkup(dst, src, st, maxEmit)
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
	p := l.prepared()
	n := len(src)
	i := start
	resumePos := start

	disp := &p.dispatch
	fastIdent := p.fastIdent
	keySep := p.keySep
	lits := p.lits
	jsx := l.jsx
	inExpr := jsx && st.mode() == modeExpr
	brace := 0
	if inExpr {
		brace = st.brace()
	}
	// directive records that this line carried a preprocessor directive, so
	// a trailing backslash hands the next line to it too.
	directive := p.preproc && st&statePreproc != 0
	dockerCont := lits&litDocker != 0 && st&statePreproc != 0

	// first is the index of the first non-blank byte, computed lazily when an
	// open multiline comment/string is being resumed so lines that stay inside
	// a comment/string skip the leading-whitespace pass.
	first := -1

	if start == 0 {
		if st != 0 {
			// Resume a YAML indented block scalar before anything else.
			if st.inBlockScalar() {
				first = 0
				for first < n && isSpaceByte(src[first]) {
					first++
				}
				if first == n || src[first] == '\r' {
					return dst, st
				}
				if first >= st.indent() {
					if first <= maxEmit {
						dst = append(dst, Span{int32(first), int32(n), String})
					}
					return dst, st
				}
				st &^= stateBlockScalar | stateIndent
			}

			// Resume an unclosed multiline string interpolation (${ ... }, #{ ... },
			// { ... }, \( ... )) before resuming the surrounding string literal.
			if st.inString() && st.inInterp() {
				ik, openCh, closeCh, bc := openInterpConfig(st, p.strings)
				closeAt, closeEnd, newDepth := scanMultilineInterpClose(src, 0, st.interpBrace(), openCh, closeCh, bc, p.lcSlash, p.lcHash, p.hasCBlock, p.hashSpace)
				if closeAt < 0 {
					if 0 <= maxEmit {
						dst = appendChildDepth(dst, l, src, 0, n, depth+1)
					}
					return dst, st.withInterpBrace(newDepth)
				}
				if 0 <= maxEmit {
					if closeAt > 0 {
						if ik == interpBrace {
							exprEnd := splitFormatSpec(src, 0, closeAt, p.rawPython)
							dst = appendChildDepth(dst, l, src, 0, exprEnd, depth+1)
							if exprEnd < closeAt {
								dst = append(dst, Span{int32(exprEnd), int32(closeAt), Escape})
							}
						} else {
							dst = appendChildDepth(dst, l, src, 0, closeAt, depth+1)
						}
					}
					if closeAt <= maxEmit {
						dst = append(dst, Span{int32(closeAt), int32(closeEnd), Punct})
					}
				}
				i = closeEnd
				st &^= stateInInterp | stateInterpBrace
			}

			// Resume whatever the previous line left open, preserving JSX state if we
			// are inside a JSX {expression}.
			switch {
			case st.inBlock():
				class := Comment
				if st.doc() {
					class = Doc
				}
				if st.raw() {
					if lits&litAsciiDoc != 0 {
						// AsciiDoc delimited comment block: lines of 4+ '/' of matching run length.
						if n > 0 && 0 <= maxEmit {
							dst = append(dst, Span{0, int32(n), Comment})
						}
						f := 0
						for f < n && isSpaceByte(src[f]) {
							f++
						}
						if run := asciidocCommentRun(src, f); run >= 4 && min(run, 15) == st.run() {
							return dst, 0
						}
						return dst, st
					}
					// Lua leveled block comment: --[==[ ... ]==].
					end, closed := scanRaw(src, 0, rawLua, st.run(), "", 0)
					if end > 0 && 0 <= maxEmit {
						dst = append(dst, Span{0, int32(end), Comment})
					}
					if !closed {
						return dst, st
					}
					i = end
					resumePos = end
					st &^= stateOpenMask
				} else if p.nest {
					// A nesting language counts open and close delimiters: the comment
					// ends at the one that balances the opens, not at the first close.
					end, d := scanBlockNested(src, 0, p.blockOpen, p.blockClose, st.cDepth())
					if (n > 0 || end > 0) && 0 <= maxEmit {
						dst = append(dst, Span{0, int32(end), class})
					}
					if d != 0 {
						return dst, blockState(st.doc(), d) | (st & (stateJSXMask | stateExpr))
					}
					i = end
					resumePos = end
					st &^= stateOpenMask
				} else if !p.hasBlock {
					// Ruby =begin..=end and Perl POD =head*/=pod..=cut blocks.
					if n > 0 && 0 <= maxEmit {
						dst = append(dst, Span{0, int32(n), class})
					}
					if (l == rubyLang && startsLineWord(src, "=end")) ||
						(l == perlLang && (startsLineWord(src, "=cut") || startsLineWord(src, "=end"))) {
						return dst, 0
					}
					return dst, st
				} else {
					if k := strings.Index(src, p.blockClose); k >= 0 {
						end := k + len(p.blockClose)
						if 0 <= maxEmit {
							dst = appendDocLine(dst, src, 0, end, class, p.docTag, maxEmit)
						}
						i = end
						resumePos = end
						st &^= stateOpenMask
					} else {
						if n > 0 && 0 <= maxEmit {
							dst = appendDocLine(dst, src, 0, n, class, p.docTag, maxEmit)
						}
						return dst, st
					}
				}
			case st.inBlockAlt() && p.hasBlockAlt:
				if p.nestAlt {
					end, d := scanBlockNested(src, 0, p.blockAltOpen, p.blockAltCls, st.cDepth())
					if (n > 0 || end > 0) && 0 <= maxEmit {
						dst = append(dst, Span{0, int32(end), Comment})
					}
					if d != 0 {
						return dst, blockAltState(d) | (st & stateJSXMask)
					}
					i = end
					resumePos = end
					st &^= stateOpenMask
				} else {
					if k := strings.Index(src, p.blockAltCls); k >= 0 {
						end := k + len(p.blockAltCls)
						if 0 <= maxEmit {
							dst = append(dst, Span{0, int32(end), Comment})
						}
						i = end
						resumePos = end
						st &^= stateOpenMask
					} else {
						if n > 0 && 0 <= maxEmit {
							dst = append(dst, Span{0, int32(n), Comment})
						}
						return dst, st
					}
				}
			case st.inString():
				rules := p.strings
				if st.raw() {
					kind := rawKind(st.rule())
					switch kind {
					case rawPython:
						qIdx := st.run() & 1
						triple := st.run()&2 != 0
						if qIdx < len(rules) {
							rule := &rules[qIdx]
							ik := interpNone
							if st.isInterp() {
								ik = interpBrace
							}
							end, closed, special := scanString(src, i, rule, triple, ik, lits, p.lcSlash, p.hasCBlock)
							if i <= maxEmit {
								if !special && closed {
									if end > i {
										dst = append(dst, Span{int32(i), int32(end), String})
									}
								} else {
									bodyEnd := end
									if closed {
										bodyEnd = stringBodyEnd(src, i, end, rule, triple)
									}
									var openInterp bool
									var openDepth int
									dst, openInterp, openDepth = appendStringState(dst, l, src, i, i, bodyEnd, end, rule, ik, true, 1, depth, !closed && (rule.MultiLine || triple))
									if openInterp {
										return dst, st.withInterpBrace(openDepth)
									}
								}
							} else if !closed && ik != interpNone && (rule.MultiLine || triple) {
								prev := len(dst)
								var openInterp bool
								var openDepth int
								dst, openInterp, openDepth = appendStringState(dst, l, src, i, i, end, end, rule, ik, true, 1, depth, true)
								dst = dst[:prev]
								if openInterp {
									return dst, st.withInterpBrace(openDepth)
								}
							}
							if !closed {
								return dst, st
							}
							i = end
							st &^= stateOpenMask
						} else {
							st &^= stateOpenMask
						}
					case rawNim:
						end, closed, _ := scanString(src, i, &nimRawTriple, true, interpNone, 0, false, false)
						if end > i && i <= maxEmit {
							dst = append(dst, Span{int32(i), int32(end), String})
						}
						if !closed {
							return dst, st
						}
						i = end
						st &^= stateOpenMask
					case rawShellAnsiC:
						end, closed, special := scanString(src, i, &shellAnsiCRule, false, interpNone, lits, false, false)
						if i <= maxEmit {
							if !special && closed {
								if end > i {
									dst = append(dst, Span{int32(i), int32(end), String})
								}
							} else {
								bodyEnd := end
								if closed {
									bodyEnd = stringBodyEnd(src, i, end, &shellAnsiCRule, false)
								}
								dst = appendString(dst, l, src, i, i, bodyEnd, end, &shellAnsiCRule, interpNone, false, depth)
							}
						}
						if !closed {
							return dst, st
						}
						i = end
						st &^= stateOpenMask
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
							if i <= maxEmit {
								bodyEnd := end
								if closed {
									bodyEnd = rawBodyEnd(end, kind, st.run())
								}
								var openInterp bool
								var openDepth int
								dst, openInterp, openDepth = appendStringState(dst, l, src, i, i, bodyEnd, end, &emptyStringRule, interpBrace, true, bc, depth, !closed)
								if openInterp {
									return dst, st.withInterpBrace(openDepth)
								}
							} else if !closed {
								prev := len(dst)
								var openInterp bool
								var openDepth int
								dst, openInterp, openDepth = appendStringState(dst, l, src, i, i, end, end, &emptyStringRule, interpBrace, true, bc, depth, true)
								dst = dst[:prev]
								if openInterp {
									return dst, st.withInterpBrace(openDepth)
								}
							}
						} else if end > i && i <= maxEmit {
							dst = append(dst, Span{int32(i), int32(end), String})
						}
						if !closed {
							return dst, st
						}
						i = end
						st &^= stateOpenMask
					}
				} else if idx := st.rule() - 1; idx >= 0 && idx < len(rules) {
					rule := &rules[idx]
					ik := rule.Interp
					if st.isInterp() {
						ik = interpBrace
					}
					triple := st.triple()
					noEsc := triple && lits&litRawTriple != 0
					scanRule := rule
					if noEsc {
						scanRule = &stringRule{Quote: rule.Quote, MultiLine: true, Repeat: true, Interp: rule.Interp}
					}
					end, closed, special := scanString(src, i, scanRule, triple, ik, lits, p.lcSlash, p.hasCBlock)
					if i <= maxEmit {
						if !special && closed {
							if end > i {
								dst = append(dst, Span{int32(i), int32(end), String})
							}
						} else {
							bodyEnd := end
							if closed {
								bodyEnd = stringBodyEnd(src, i, end, scanRule, triple)
							}
							var openInterp bool
							var openDepth int
							dst, openInterp, openDepth = appendStringState(dst, l, src, i, i, bodyEnd, end, scanRule, ik, noEsc, 1, depth, !closed && (rule.MultiLine || triple))
							if openInterp {
								return dst, st.withInterpBrace(openDepth)
							}
						}
					} else if !closed && ik != interpNone && (rule.MultiLine || triple) {
						prev := len(dst)
						var openInterp bool
						var openDepth int
						dst, openInterp, openDepth = appendStringState(dst, l, src, i, i, end, end, scanRule, ik, noEsc, 1, depth, true)
						dst = dst[:prev]
						if openInterp {
							return dst, st.withInterpBrace(openDepth)
						}
					}
					if !closed {
						if rule.MultiLine || triple || rule.Pair || stringContinues(src, rule.Escape) {
							return dst, st
						}
						return dst, st & stateJSXMask
					}
					i = end
					st &^= stateOpenMask
				} else {
					st &^= stateOpenMask
				}
			default:
				if first < 0 {
					first = 0
					for first < n && isSpaceByte(src[first]) {
						first++
					}
				}
				if i == 0 {
					i = first
				}
			}
		} else {
			// Nothing open from the previous line: jump straight past leading whitespace.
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

	// Line-start-only constructs (headings, Zig \\, C/C++ #preproc, YAML ---/...,
	// TOML [section], unified diffs, AsciiDoc //// blocks) run once before the
	// character loop rather than testing i == first on every byte.
	if p.hasLineStart && start == 0 {
		if lits&litDiff != 0 {
			return lineDiff(dst, src, st, maxEmit)
		}
		if i == first && i < n {
			c := src[i]
			if p.heading != 0 && c == p.heading {
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(n), Keyword})
				}
				return dst, 0
			}
			if p.lineStr != "" && c == p.lineStr[0] && strings.HasPrefix(src[i:], p.lineStr) {
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(n), String})
				}
				return dst, 0
			}
			if lits&litAsciiDoc != 0 && c == '/' {
				if run := asciidocCommentRun(src, i); run >= 4 {
					if i <= maxEmit {
						dst = append(dst, Span{int32(i), int32(n), Comment})
					}
					return dst, stateBlock | stateRaw | scanState(min(run, 15))<<21
				}
			}
			if p.preproc && !directive && c == '#' {
				dst, i = preprocDirective(dst, src, i, i <= maxEmit)
				directive = true
			} else if lits&litYAML != 0 && i+3 <= n &&
				((c == '-' && src[i:i+3] == "---") || (c == '.' && src[i:i+3] == "...")) &&
				(i+3 == n || isSpaceByte(src[i+3]) || src[i+3] == '\r') {
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(i + 3), Punct})
				}
				i += 3
			} else if lits&litTOML != 0 && c == '[' {
				var out *[]Span
				if i <= maxEmit {
					out = &dst
				}
				if end, ok := scanTOMLSection(out, src, i); ok {
					i = end
				}
			} else if i == 0 && c == '=' {
				if (l == rubyLang && startsLineWord(src, "=begin")) ||
					(l == perlLang && isPerlPODOpen(src)) {
					if 0 <= maxEmit {
						dst = append(dst, Span{0, int32(n), Doc})
					}
					return dst, stateBlock | stateDoc
				}
			}
		}
	}

	var ternDepths [8]uint8
	ternTop := 0
	var braceDepth uint8
	afterCase := false
	dockerFrom := false
	dockerChain := uint8(0) // 1: ONBUILD next instruction; 2: HEALTHCHECK CMD/NONE

	for i < n {
		c := src[i]
		switch disp[c] {
		case dispSpace:
			i++
			continue
		case dispIdent:
			if fastIdent {
				end := i + 1
				for end < n && identContTable[src[end]] {
					end++
				}
				if i <= maxEmit {
					// Fast inline reject: a lowercase non-keyword identifier not
					// followed by a call opener is guaranteed Plain unless an explicit
					// type-declaration keyword immediately precedes it.
					if c >= 'a' && c <= 'z' && p.wordLenMask[c]&(uint32(1)<<min(end-i, 31)) == 0 {
						skip := end == n
						if !skip {
							nb := src[end]
							skip = nb != '(' && nb != '<' && nb != '[' && nb != '?' && nb != ':' &&
								((nb != ' ' && nb != '\t') || (end+1 < n && src[end+1] != '(' && src[end+1] != ' ' && src[end+1] != '\t'))
						}
						if skip && (!l.hints || !precededByTypeDecl(l, p, src, i)) {
							i = end
							continue
						}
					}
					if class := l.classify(p, src, i, end, first, braceDepth); class != Plain {
						dst = append(dst, Span{int32(i), int32(end), class})
					}
				}
				i = end
				continue
			}
			goto scanIdentFull
		case dispPunct:
			if c == '.' && i+1 < n && charClass[src[i+1]]&ccDigit != 0 && dotStartsFloat(src, i) {
				end := scanNumber(src, i, lits, p.numSuffix)
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(end), Number})
				}
				i = end
				continue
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
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(i + 1), Punct})
			}
			i++
			continue
		case dispOp:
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
				for end < n {
					nb := src[end]
					if disp[nb] == dispOp {
						if lits&litJS != 0 && (nb == '?' || nb == ':') {
							break
						}
						end++
						continue
					}
					// Allow '/' inside operators like "*/" when it does not start
					// a comment ("//", "/*", or alternate block "/+") or a regex literal.
					if nb == '/' && !p.regex &&
						(end+1 >= n || (src[end+1] != '/' && src[end+1] != '*' && (!p.hasBlockAlt || p.blockAltOpen[0] != '/' || src[end+1] != p.blockAltOpen[1]))) {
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
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(end), Operator})
			}
			i = end
			continue
		case dispDigit:
			end := scanNumber(src, i, lits, p.numSuffix)
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(end), Number})
			}
			i = end
			continue
		case dispOther:
			i++
			continue
		}

		// dispSpecial: handle language-specific comments, strings, raw literals,
		// sigils, JSX, regexes, and heredocs.
		// Lua leveled block comment: --[=[ ... ]=], --[==[ ... ]==], etc.
		if p.luaBlock && c == '-' && i+3 < n && src[i+1] == '-' && src[i+2] == '[' {
			if eq, body, ok := luaLevelOpen(src, i+2); ok && eq > 0 {
				end, closed := scanRaw(src, body, rawLua, eq, "", 0)
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(end), Comment})
				}
				if !closed {
					return dst, luaBlockState(eq) | (st & stateJSXMask)
				}
				i = end
				continue
			}
		}
		// The block check comes before the line comment check: lua, julia
		// and nim open a block comment with the same byte their line comment
		// starts with, and at the same offset the block opener is the longer
		// and the truer reading.
		// Common Lisp / Scheme character literals: #\", #\(, #\a, #\Space, #3\a.
		if l == lispLang && c == '#' && i+1 < n {
			k := i + 1
			for k < n && isDigit(src[k]) {
				k++
			}
			if k+1 < n && src[k] == '\\' {
				_, w := utf8.DecodeRuneInString(src[k+1:])
				end := k + 1 + w
				if isASCIILetter(src[k+1]) {
					for end < n && (isIdentCont(src[end]) || src[end] == '-' || src[end] == '\\') {
						if src[end] == '\\' && end+1 < n {
							_, rw := utf8.DecodeRuneInString(src[end+1:])
							end += 1 + rw
							continue
						}
						end++
					}
				}
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(end), String})
				}
				i = end
				continue
			}
		}
		if p.hasBlock && c == p.blockOpen[0] && strings.HasPrefix(src[i:], p.blockOpen) {
			open := i + len(p.blockOpen)
			class, doc := Comment, false
			if p.docBlock && isDocBlock(src[i:], p.blockOpen, p.blockClose) {
				class, doc = Doc, true
			}
			if p.nest {
				end, d := scanBlockNested(src, open, p.blockOpen, p.blockClose, 1)
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(end), class})
				}
				if d != 0 {
					ret := blockState(doc, d) | (st & stateJSXMask)
					if p.regex || jsx {
						ret |= exprCarry(src[resumePos:i], st)
					}
					return dst, ret
				}
				i = end
				continue
			}
			if k := strings.Index(src[open:], p.blockClose); k >= 0 {
				end := open + k + len(p.blockClose)
				if i <= maxEmit {
					dst = appendDocLine(dst, src, i, end, class, p.docTag, maxEmit)
				}
				i = end
				continue
			}
			if i <= maxEmit {
				dst = appendDocLine(dst, src, i, n, class, p.docTag, maxEmit)
			}
			end := stateBlock | (st & stateJSXMask)
			if p.regex || jsx {
				end |= exprCarry(src[resumePos:i], st)
			}
			if doc {
				end |= stateDoc
			}
			return dst, end
		}
		if p.hasBlockAlt && c == p.blockAltOpen[0] && strings.HasPrefix(src[i:], p.blockAltOpen) {
			open := i + len(p.blockAltOpen)
			if p.nestAlt {
				end, d := scanBlockNested(src, open, p.blockAltOpen, p.blockAltCls, 1)
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(end), Comment})
				}
				if d != 0 {
					return dst, blockAltState(d) | (st & stateJSXMask)
				}
				i = end
				continue
			}
			if k := strings.Index(src[open:], p.blockAltCls); k >= 0 {
				end := open + k + len(p.blockAltCls)
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(end), Comment})
				}
				i = end
				continue
			}
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(n), Comment})
			}
			return dst, blockAltState(1) | (st & stateJSXMask)
		}
		if p.docFirst.has(c) && docMarkerAt(src, i, p.doc) {
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(n), Doc})
			}
			ret := st & stateJSXMask
			if p.regex || jsx {
				ret |= exprCarry(src[resumePos:i], st)
			}
			return dst, ret
		}
		if p.lcFirst.has(c) && (!p.cmtFirst || i == first) {
			// php 8 spells an attribute "#[", which a '#' comment marker
			// would otherwise swallow; CSS unquoted url(https://...) carries "://"
			// which must not open a SCSS "//" line comment.
			attr := p.attrs && c == '#' && i+1 < n && src[i+1] == '['
			cssURL := lits&litCSS != 0 && c == '/' && i > 0 && src[i-1] == ':'
			if !attr && !cssURL && lineCommentAt(p.lc, src, i, p.hashSpace, p.vars) {
				if lits&litGo != 0 && i == first && (strings.HasPrefix(src[i:], "//go:") || strings.HasPrefix(src[i:], "//+build")) {
					if i <= maxEmit {
						dirEnd := i
						for dirEnd < n && !isSpaceByte(src[dirEnd]) && src[dirEnd] != '\r' {
							dirEnd++
						}
						dst = append(dst, Span{int32(i), int32(dirEnd), Keyword})
						if dirEnd < n {
							dst = append(dst, Span{int32(dirEnd), int32(n), Doc})
						}
					}
					return dst, st & stateJSXMask
				}
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(n), Comment})
				}
				ret := st & stateJSXMask
				if p.regex || jsx {
					ret |= exprCarry(src[resumePos:i], st)
				}
				if (directive && lineContinues(src)) || dockerCont {
					ret |= statePreproc
				}
				return dst, ret
			}
		}
		if p.blockScalar && (c == '|' || c == '>') && afterYAMLValueStart(src, i) {
			if opEnd, cmtStart, ok := yamlBlockScalarHeader(src, i); ok {
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(i + 1), Keyword})
					for k := i + 1; k < opEnd; k++ {
						if k > maxEmit {
							break
						}
						if src[k] >= '0' && src[k] <= '9' {
							dst = append(dst, Span{int32(k), int32(k + 1), Number})
						} else {
							dst = append(dst, Span{int32(k), int32(k + 1), Keyword})
						}
					}
					if cmtStart >= 0 && cmtStart <= maxEmit {
						dst = append(dst, Span{int32(cmtStart), int32(n), Comment})
					}
				}
				return dst, blockScalarState(yamlBlockMinIndent(src, first, i))
			}
		}
		if l == markdownLang && c == '\\' && i+1 < n && isASCIIPunct(src[i+1]) {
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(i + 2), Escape})
			}
			i += 2
			continue
		}
		if lits&(litShell|litDocker) != 0 && c == '\\' && i+1 < n {
			// Bare backslash escapes outside quotes (`echo don\'t`, `tr -d \'\"`)
			// must not open an unclosed multiline string.
			next := src[i+1]
			if next != '\r' && next != '\n' {
				_, w := utf8.DecodeRuneInString(src[i+1:])
				if i <= maxEmit && (next == '\'' || next == '"' || next == '\\' || next == '$' || next == '`' || next == ' ') {
					dst = append(dst, Span{int32(i), int32(i + 1 + w), Escape})
				}
				i += 1 + w
				continue
			}
		}
		if p.backslashCmd && c == '\\' && i+1 < n {
			if isASCIILetter(src[i+1]) {
				end := i + 2
				for end < n && isASCIILetter(src[end]) {
					end++
				}
				cls := Function
				if latexKeywordCmd(src[i+1 : end]) {
					cls = Keyword
				}
				if latexDefinerRole(src[:i]) {
					cls = Function
				}
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(end), cls})
				}
				i = end
				continue
			}
			_, w := utf8.DecodeRuneInString(src[i+1:])
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(i + 1 + w), Escape})
			}
			i += 1 + w
			continue
		}
		if p.atPrefix != atNone && c == '@' {
			switch p.atPrefix {
			case atObjC:
				if i+1 < n && src[i+1] == '"' {
					if r := p.quote['"']; r != 0 {
						rule := &p.strings[r-1]
						end, closed, special := scanString(src, i+2, rule, false, interpNone, lits, p.lcSlash, p.hasCBlock)
						if i <= maxEmit {
							if !special && closed {
								dst = append(dst, Span{int32(i), int32(end), String})
							} else {
								bodyEnd := end
								if closed {
									bodyEnd = stringBodyEnd(src, i+2, end, rule, false)
								}
								dst = appendString(dst, l, src, i, i+2, bodyEnd, end, rule, interpNone, false, depth)
							}
						}
						if !closed {
							if rule.MultiLine || stringContinues(src, rule.Escape) {
								return dst, stringState(int(r)-1, false)
							}
							return dst, st & stateJSXMask
						}
						i = end
						continue
					}
				}
				if i+1 < n && isIdentStart(src[i+1]) {
					end := scanIdent(src, i+1, false, 0)
					if i <= maxEmit {
						class := Keyword
						if c2, ok := p.lookupWord(src[i+1 : end]); ok {
							class = c2
						}
						dst = append(dst, Span{int32(i), int32(end), class})
					}
					i = end
					continue
				}
			case atDecorator:
				start := i
				if start+1 < n && src[start+1] == '@' {
					start++
				}
				if i == 0 || (!isIdentCont(src[i-1]) && src[i-1] != ')' && src[i-1] != ']' && src[i-1] != '@') {
					if start+1 < n && isIdentStart(src[start+1]) {
						end := scanIdent(src, start+1, false, 0)
						for end+1 < n && src[end] == '.' && (isIdentStart(src[end+1]) || (l == llvmLang && isDigit(src[end+1]))) {
							end = scanIdent(src, end+1, false, 0)
						}
						if i <= maxEmit {
							dst = append(dst, Span{int32(i), int32(end), Tag})
						}
						i = end
						continue
					}
					if l == llvmLang && start+2 < n && src[start+1] == '.' && isIdentStart(src[start+2]) {
						end := scanIdent(src, start+2, false, 0)
						for end+1 < n && src[end] == '.' && isIdentCont(src[end+1]) {
							end = scanIdent(src, end+1, false, 0)
						}
						if i <= maxEmit {
							dst = append(dst, Span{int32(i), int32(end), Tag})
						}
						i = end
						continue
					}
					if l == odinLang && start == i && i+1 < n && src[i+1] == '(' {
						if i <= maxEmit {
							dst = append(dst, Span{int32(i), int32(i + 1), Tag})
						}
						i++
						continue
					}
				}
			}
		}
		// Rust raw identifiers (r#type, r#match, r#async) stay Plain (or Function
		// if called) instead of highlighting the suffix as a keyword or opening a
		// raw string.
		if lits&litRust != 0 && c == 'r' && i+2 < n && src[i+1] == '#' && isIdentStart(src[i+2]) {
			end := scanIdent(src, i+2, false, 0)
			if i <= maxEmit && end < n && src[end] == '(' {
				dst = append(dst, Span{int32(i), int32(end), Function})
			}
			i = end
			continue
		}
		if p.hasRaw && p.rawFirst.has(c) {
			rules := p.strings
			// Rust byte and C-string literals (b"...", c"...", b'x') keep escapes.
			if lits&litRust != 0 && (c == 'b' || c == 'c') && i+1 < n {
				if src[i+1] == '"' && len(rules) > 0 {
					rule := &rules[0]
					end, closed, special := scanString(src, i+2, rule, false, interpNone, lits, p.lcSlash, p.hasCBlock)
					if i <= maxEmit {
						if !special && closed {
							dst = append(dst, Span{int32(i), int32(end), String})
						} else {
							bodyEnd := end
							if closed {
								bodyEnd = stringBodyEnd(src, i+2, end, rule, false)
							}
							dst = appendString(dst, l, src, i, i+2, bodyEnd, end, rule, interpNone, false, depth)
						}
					}
					if !closed {
						return dst, stringState(0, false) | (st & stateJSXMask)
					}
					i = end
					continue
				}
				if c == 'b' && src[i+1] == '\'' {
					if end := scanChar(src, i+1); end > 0 {
						if i <= maxEmit {
							dst = append(dst, Span{int32(i), int32(end), String})
						}
						i = end
						continue
					}
				}
			}
			// C / C++ / CUDA wide and UTF non-raw string & character literals
			// (L"...", u8"...", u"...", U"...", L'a', u8'a').
			if p.cWideStr && (c == 'L' || c == 'u' || c == 'U') && (i == 0 || !isIdentCont(src[i-1])) {
				qPos := i + 1
				if c == 'u' && qPos < n && src[qPos] == '8' {
					qPos++
				}
				if qPos < n && (src[qPos] == '"' || src[qPos] == '\'') {
					if r := p.quote[src[qPos]]; r != 0 {
						rule := &rules[r-1]
						end, closed, special := scanString(src, qPos+1, rule, false, interpNone, lits, p.lcSlash, p.hasCBlock)
						if i <= maxEmit {
							if !special && closed {
								dst = append(dst, Span{int32(i), int32(end), String})
							} else {
								bodyEnd := end
								if closed {
									bodyEnd = stringBodyEnd(src, qPos+1, end, rule, false)
								}
								dst = appendString(dst, l, src, i, qPos+1, bodyEnd, end, rule, interpNone, false, depth)
							}
						}
						if !closed {
							if rule.MultiLine || stringContinues(src, rule.Escape) {
								return dst, stringState(int(r)-1, false)
							}
							return dst, st & stateJSXMask
						}
						i = end
						continue
					}
				}
			}
			// Python prefix strings: r"...", f"...", b"...", u"...", rf"...",
			// rb"...", and their triple-quoted variants.
			if p.rawPython {
				if qIdx, body, triple, isRaw, isF, ok := pythonStrOpen(src, i); ok && qIdx < len(rules) {
					rule := &rules[qIdx]
					ik := interpNone
					if isF {
						ik = interpBrace
					}
					end, closed, special := scanString(src, body, rule, triple, ik, lits, p.lcSlash, p.hasCBlock)
					var openInterp bool
					var openDepth int
					if i <= maxEmit {
						if !special && closed {
							dst = append(dst, Span{int32(i), int32(end), String})
						} else {
							bodyEnd := end
							if closed {
								bodyEnd = stringBodyEnd(src, body, end, rule, triple)
							}
							dst, openInterp, openDepth = appendStringState(dst, l, src, i, body, bodyEnd, end, rule, ik, isRaw, 1, depth, !closed && (rule.MultiLine || triple))
						}
					} else if !closed && ik != interpNone && (rule.MultiLine || triple) {
						prev := len(dst)
						dst, openInterp, openDepth = appendStringState(dst, l, src, i, body, end, end, rule, ik, isRaw, 1, depth, true)
						dst = dst[:prev]
					}
					if !closed {
						if triple || rule.MultiLine || (!isRaw && stringContinues(src, rule.Escape)) {
							var next scanState
							if isRaw {
								flags := qIdx
								if triple {
									flags |= 2
								}
								next = rawStringState(rawPython, flags, 0)
							} else {
								next = stringState(qIdx, triple)
							}
							if isF {
								next |= stateInterp
							}
							if openInterp {
								next = next.withInterpBrace(openDepth)
							}
							return dst, next | (st & stateJSXMask)
						}
						return dst, st & stateJSXMask
					}
					i = end
					continue
				}
			}
			// The $ of a C# interpolated string belongs to the literal, and
			// an @ in its prefix makes the body verbatim; $""" / $$""" opens an
			// interpolated raw string with N-brace interpolation delimiters.
			if p.interp && (c == '$' || c == '@') {
				if body, verbatim, rawQuotes, dollars, ok := interpOpen(src, i); ok {
					if rawQuotes >= 3 {
						end, closed := scanRaw(src, body, rawCSharpRaw, rawQuotes, "", dollars)
						var openInterp bool
						var openDepth int
						if i <= maxEmit {
							bodyEnd := end
							if closed {
								bodyEnd = rawBodyEnd(end, rawCSharpRaw, rawQuotes)
							}
							dst, openInterp, openDepth = appendStringState(dst, l, src, i, body, bodyEnd, end, &emptyStringRule, interpBrace, true, dollars, depth, !closed)
						} else if !closed {
							prev := len(dst)
							dst, openInterp, openDepth = appendStringState(dst, l, src, i, body, end, end, &emptyStringRule, interpBrace, true, dollars, depth, true)
							dst = dst[:prev]
						}
						if !closed {
							next := rawStringState(rawCSharpRaw, rawQuotes, 0).withInterpDollars(dollars) | stateInterp
							if openInterp {
								next = next.withInterpBrace(openDepth)
							}
							return dst, next | (st & stateJSXMask)
						}
						i = end
						continue
					}
					r := p.quote['"']
					if verbatim || r != 0 {
						var end int
						var closed, openInterp bool
						var openDepth int
						if verbatim {
							end, closed = scanRaw(src, body, rawCSharpVerbatim, 0, "", 1)
							if i <= maxEmit {
								bodyEnd := end
								if closed {
									bodyEnd = rawBodyEnd(end, rawCSharpVerbatim, 0)
								}
								dst, openInterp, openDepth = appendStringState(dst, l, src, i, body, bodyEnd, end, &emptyStringRule, interpBrace, true, 1, depth, !closed)
							} else if !closed {
								prev := len(dst)
								dst, openInterp, openDepth = appendStringState(dst, l, src, i, body, end, end, &emptyStringRule, interpBrace, true, 1, depth, true)
								dst = dst[:prev]
							}
						} else {
							rule := &rules[r-1]
							end, closed, _ = scanString(src, body, rule, false, interpBrace, lits, p.lcSlash, p.hasCBlock)
							if i <= maxEmit {
								bodyEnd := end
								if closed {
									bodyEnd = stringBodyEnd(src, body, end, rule, false)
								}
								dst = appendString(dst, l, src, i, body, bodyEnd, end, rule, interpBrace, false, depth)
							}
						}
						if !closed {
							if verbatim {
								next := rawStringState(rawCSharpVerbatim, 0, 0) | stateInterp
								if openInterp {
									next = next.withInterpBrace(openDepth)
								}
								return dst, next | (st & stateJSXMask)
							}
							if rules[r-1].MultiLine || stringContinues(src, rules[r-1].Escape) {
								return dst, stringState(int(r)-1, false) | stateInterp | (st & stateJSXMask)
							}
							return dst, st & stateJSXMask
						}
						i = end
						continue
					}
				}
			}
			if kind, count, body, delim, ok := rawOpen(src, i, c, p.rawMask); ok {
				if kind == rawNim {
					if count == 3 {
						end, closed, _ := scanString(src, body, &nimRawTriple, true, interpNone, 0, false, false)
						if i <= maxEmit {
							dst = append(dst, Span{int32(i), int32(end), String})
						}
						if !closed {
							return dst, rawStringState(rawNim, 3, 0) | (st & stateJSXMask)
						}
						i = end
						continue
					}
					end, _, _ := scanString(src, body, &nimRawRule, false, interpNone, 0, false, false)
					if i <= maxEmit {
						dst = append(dst, Span{int32(i), int32(end), String})
					}
					i = end
					continue
				}
				end, closed := scanRaw(src, body, kind, count, delim, 0)
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(end), String})
				}
				if !closed {
					di := 0
					if (kind == rawCpp || kind == rawSQLDollar) && delim != "" {
						di = addDelim(dels, delim)
					}
					return dst, rawStringState(kind, count, di) | (st & stateJSXMask)
				}
				i = end
				continue
			}
		}
		// Markdown inline code spans (`code`, ``a ` b``, ```code```).
		if lits&litMarkdown != 0 && c == '`' {
			if end := scanMarkdownCode(src, i); end > 0 {
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(end), String})
				}
				i = end
				continue
			}
		}
		// Tcl braced words ({...}) are strings unless immediately after '$' or
		// opening a control-statement body.
		if p.braceStr && c == '{' && (i == 0 || src[i-1] != '$') && !tclBlockBrace(src, i) {
			end := scanTclBrace(src, i)
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(end), String})
			}
			i = end
			continue
		}
		if p.braceStr && c == '\\' && i+1 < n && src[i+1] != '\n' && src[i+1] != '\r' {
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(i + 2), Escape})
			}
			i += 2
			continue
		}
		if c < 128 && p.quote[c] != 0 {
			// In Markdown, backticks only open a multiline triple-backtick fence
			// at the start of a line (inline backtick spans are handled above by
			// scanMarkdownCode), so mid-line "```" prose never corrupts the file.
			if lits&litMarkdown != 0 && c == '`' && (i != first || i+2 >= n || src[i+1] != '`' || src[i+2] != '`') {
				i++
				continue
			}
			// In YAML and INI, an apostrophe inside unquoted prose ("Don't run")
			// must not open a single-quoted string.
			if c == '\'' && (lits&litYAML != 0 || l == iniLang) && i > first {
				prev := src[i-1]
				if !isSpaceByte(prev) && prev != ':' && prev != '=' && prev != '[' && prev != ',' && prev != '{' && prev != '-' {
					i++
					continue
				}
			}
			r := p.quote[c]
			rule := &p.strings[r-1]
			open, triple := 1, false
			if rule.Repeat && i+2 < n && src[i+1] == rule.Quote && src[i+2] == rule.Quote {
				open, triple = 3, true
			}
			if rule.Pair && (i+1 >= n || src[i+1] != rule.Quote) {
				// A lone quote does not open a two-quote rule: nix has no
				// single-quoted string, so the byte is just punctuation.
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
			end, closed, special := scanString(src, i+open, scanRule, triple, rule.Interp, lits, p.lcSlash, p.hasCBlock)
			var openInterp bool
			var openDepth int
			if i <= maxEmit {
				inTern := ternTop > 0 && ternDepths[ternTop-1] == braceDepth
				if keySep != 0 && closed && !triple && !inTern && !afterCase && keyFollowsSep(src, end, keySep, lits) {
					dst = append(dst, Span{int32(i), int32(end), Key})
				} else if !special && closed {
					dst = append(dst, Span{int32(i), int32(end), String})
				} else {
					bodyEnd := end
					if closed {
						bodyEnd = stringBodyEnd(src, i+open, end, scanRule, triple)
					}
					dst, openInterp, openDepth = appendStringState(dst, l, src, i, i+open, bodyEnd, end, scanRule, rule.Interp, noEsc, 1, depth, !closed && (rule.MultiLine || triple))
				}
			} else if !closed && rule.Interp != interpNone && (rule.MultiLine || triple) {
				prev := len(dst)
				dst, openInterp, openDepth = appendStringState(dst, l, src, i, i+open, end, end, scanRule, rule.Interp, noEsc, 1, depth, true)
				dst = dst[:prev]
			}
			if !closed {
				if rule.MultiLine || triple || rule.Pair || stringContinues(src, rule.Escape) {
					next := stringState(int(r)-1, triple)
					if openInterp {
						next = next.withInterpBrace(openDepth)
					}
					return dst, next | (st & stateJSXMask)
				}
				return dst, st & stateJSXMask
			}
			i = end
			continue
		}
		if p.atoms && c == ':' && i+1 < n && isIdentStart(src[i+1]) {
			end := scanIdent(src, i+1, p.hyphen, lits)
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(end), Constant})
			}
			i = end
			continue
		}
		// Shell ANSI-C quoted strings: $'hello\nworld'.
		if lits&litShell != 0 && c == '$' && i+1 < n && src[i+1] == '\'' {
			end, closed, special := scanString(src, i+2, &shellAnsiCRule, false, interpNone, lits, false, false)
			if i <= maxEmit {
				if !special && closed {
					dst = append(dst, Span{int32(i), int32(end), String})
				} else {
					bodyEnd := end
					if closed {
						bodyEnd = stringBodyEnd(src, i+2, end, &shellAnsiCRule, false)
					}
					dst = appendString(dst, l, src, i, i+2, bodyEnd, end, &shellAnsiCRule, interpNone, false, depth)
				}
			}
			if !closed {
				return dst, rawStringState(rawShellAnsiC, 0, 0)
			}
			i = end
			continue
		}
		// Makefile automatic variables ($<, $^, $+, $@, $*, $?, $%), $$ escapes, and $(VAR)/${VAR}.
		if lits&litMake != 0 && c == '$' && i+1 < n {
			nextC := src[i+1]
			if nextC == '(' || nextC == '{' {
				closeCh := byte(')')
				if nextC == '{' {
					closeCh = '}'
				}
				if close := scanInterpClose(src, i+2, n, nextC, closeCh, false, false); close >= 0 {
					if i <= maxEmit {
						dst = append(dst, Span{int32(i), int32(i + 2), Punct})
						if i+2 < close {
							dst = append(dst, Span{int32(i + 2), int32(close), Constant})
						}
						dst = append(dst, Span{int32(close), int32(close + 1), Punct})
					}
					i = close + 1
					continue
				}
			}
			if nextC == '$' {
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(i + 2), Escape})
				}
				i += 2
				continue
			}
			switch nextC {
			case '<', '^', '+', '@', '*', '?', '%':
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(i + 2), Constant})
				}
				i += 2
				continue
			}
		}
		// Unquoted shell parameter expansions: ${VAR}, ${#arr[@]}, ${path##*/}.
		if lits&litShell != 0 && c == '$' && i+1 < n && src[i+1] == '{' {
			if close := scanInterpClose(src, i+2, n, '{', '}', false, false); close >= 0 {
				if i <= maxEmit {
					dst = appendShellBrace(dst, l, src, i, close, depth)
				}
				i = close + 1
				continue
			}
		}
		if p.vars && c == '$' {
			if end := scanVar(src, i, p.hyphen); end > 0 {
				if i <= maxEmit {
					cls := Constant
					if c2, ok := p.lookupWord(src[i:end]); ok {
						cls = c2
					}
					dst = append(dst, Span{int32(i), int32(end), cls})
				}
				i = end
				continue
			}
		}
		if p.hasLitCheck {
			switch {
			case c == '\'' && lits&litChar != 0:
				if i == 0 || !isIdentCont(src[i-1]) {
					if end := scanChar(src, i); end > 0 {
						if i <= maxEmit {
							dst = append(dst, Span{int32(i), int32(end), String})
						}
						i = end
						continue
					}
				}
				if lits&litRust != 0 && i+1 < n && isIdentStart(src[i+1]) {
					end := scanIdent(src, i+1, false, 0)
					if i <= maxEmit {
						dst = append(dst, Span{int32(i), int32(end), Tag})
					}
					i = end
					continue
				}
			case c == '#' && lits&litRust != 0:
				if i+1 < n && src[i+1] == '[' {
					j := i + 2
					for j < n && isSpaceByte(src[j]) {
						j++
					}
					if i <= maxEmit {
						dst = append(dst, Span{int32(i), int32(i + 1), Tag})
						dst = append(dst, Span{int32(i + 1), int32(i + 2), Punct})
					}
					if j < n && isIdentStart(src[j]) {
						end := scanRustAttrPath(src, j)
						if j <= maxEmit {
							dst = append(dst, Span{int32(j), int32(end), Tag})
						}
						i = end
						continue
					}
					i += 2
					continue
				}
				if i+2 < n && src[i+1] == '!' && src[i+2] == '[' {
					j := i + 3
					for j < n && isSpaceByte(src[j]) {
						j++
					}
					if i <= maxEmit {
						dst = append(dst, Span{int32(i), int32(i + 2), Tag})
						dst = append(dst, Span{int32(i + 2), int32(i + 3), Punct})
					}
					if j < n && isIdentStart(src[j]) {
						end := scanRustAttrPath(src, j)
						if j <= maxEmit {
							dst = append(dst, Span{int32(j), int32(end), Tag})
						}
						i = end
						continue
					}
					i += 3
					continue
				}
			case c == '#' && lits&litJS != 0 && i+1 < n && isIdentStart(src[i+1]):
				end := scanIdent(src, i+1, false, 0)
				if i <= maxEmit {
					cls := Constant
					if (end < n && src[end] == '(') ||
						(end+2 < n && src[end] == '?' && src[end+1] == '.' && src[end+2] == '(') {
						cls = Function
					}
					dst = append(dst, Span{int32(i), int32(end), cls})
				}
				i = end
				continue
			case c == '@' && lits&litRuby != 0 && i+1 < n:
				j := i + 1
				if src[j] == '@' {
					j++
				}
				if j < n && isIdentStart(src[j]) {
					end := scanIdent(src, j, false, 0)
					if i <= maxEmit {
						dst = append(dst, Span{int32(i), int32(end), Constant})
					}
					i = end
					continue
				}
			case c == '?' && lits&litRuby != 0 && i+1 < n && !isSpaceByte(src[i+1]) && src[i+1] != '\r' &&
				(i == 0 || (!isIdentCont(src[i-1]) && src[i-1] != ')' && src[i-1] != ']')):
				// Ruby character literals (?a, ?*, ?\", ?\', ?\n).
				if src[i+1] == '\\' && i+2 < n {
					end := i + 1 + escapeLen(src, i+1, n, '\\')
					if i <= maxEmit {
						dst = append(dst, Span{int32(i), int32(end), String})
					}
					i = end
					continue
				}
				_, w := utf8.DecodeRuneInString(src[i+1:])
				end := i + 1 + w
				if end == n || !isIdentCont(src[end]) {
					if i <= maxEmit {
						dst = append(dst, Span{int32(i), int32(end), String})
					}
					i = end
					continue
				}
			case lits&litCSS != 0 && c == '@' && i+1 < n && isIdentStart(src[i+1]):
				end := scanIdent(src, i+1, true, 0)
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(end), Keyword})
				}
				i = end
				continue
			case lits&litCSS != 0 && c == '!' && foldAt(src, i+1, "important") && (i+10 == n || !isIdentCont(src[i+10])):
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(i + 10), Keyword})
				}
				i += 10
				continue
			case lits&litCSS != 0 && c == '#':
				if end := scanHexColor(src, i); end > 0 {
					if i <= maxEmit {
						dst = append(dst, Span{int32(i), int32(end), Constant})
					}
					i = end
					continue
				}
				// CSS ID selector (#name).
				end := i + 1
				for end < n && (identContTable[src[end]] || src[end] == '-') {
					end++
				}
				if end > i+1 {
					if i <= maxEmit {
						dst = append(dst, Span{int32(i), int32(end), Key})
					}
					i = end
					continue
				}
			case lits&litCSS != 0 && c == '-' && i+2 < n && src[i+1] == '-' && isIdentStart(src[i+2]):
				end := scanIdent(src, i+2, true, 0)
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(end), Constant})
				}
				i = end
				continue
			case lits&litYAML != 0 && c == '&' && i+1 < n && isIdentStart(src[i+1]) &&
				(i == first || isSpaceByte(src[i-1]) || src[i-1] == ':' || src[i-1] == '[' || src[i-1] == ',' || src[i-1] == '-'):
				end := scanIdent(src, i+1, true, 0)
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(end), Tag})
				}
				i = end
				continue
			case lits&litYAML != 0 && c == '*' && i+1 < n && isIdentStart(src[i+1]) &&
				(i == first || isSpaceByte(src[i-1]) || src[i-1] == ':' || src[i-1] == '[' || src[i-1] == ',' || src[i-1] == '-'):
				end := scanIdent(src, i+1, true, 0)
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(end), Constant})
				}
				i = end
				continue
			case lits&litYAML != 0 && c == '!' && i+1 < n && (src[i+1] == '!' || isIdentStart(src[i+1])) &&
				(i == first || isSpaceByte(src[i-1]) || src[i-1] == ':' || src[i-1] == '[' || src[i-1] == ',' || src[i-1] == '-'):
				j := i + 1
				if src[j] == '!' {
					j++
				}
				if j < n && isIdentStart(src[j]) {
					end := scanIdent(src, j, true, 0)
					if i <= maxEmit {
						dst = append(dst, Span{int32(i), int32(end), Type})
					}
					i = end
					continue
				}
			case lits&litMarkdown != 0 && (c == '*' || c == '_'):
				if end := scanMarkdownEmph(src, i); end > 0 {
					if i <= maxEmit {
						dst = append(dst, Span{int32(i), int32(end), String})
					}
					i = end
					continue
				}
			case c == '\'' && lits&litSized != 0:
				if end := scanSized(src, i); end > 0 {
					if i <= maxEmit {
						dst = append(dst, Span{int32(i), int32(end), Number})
					}
					i = end
					continue
				}
			case c == '$' && lits&litDollar != 0:
				if end := scanDollarLit(src, i); end > 0 {
					if i <= maxEmit {
						dst = append(dst, Span{int32(i), int32(end), Number})
					}
					i = end
					continue
				}
			}
		}
		if isDigit(c) || (c == '.' && i+1 < n && isDigit(src[i+1]) && dotStartsFloat(src, i)) {
			end := scanNumber(src, i, lits, p.numSuffix)
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(end), Number})
			}
			i = end
			continue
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
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(i + 1), Punct})
			}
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
		if p.regex && c == '/' && i+1 < n && src[i+1] != '=' && (exprOKAt(src, i, st) || (l == awkLang && i == first)) {
			// "/" where an expression may start is a regex literal. scanRegex
			// demands a closing "/" and its flags on this line; failing that it
			// returns not-ok and "/" stays an operator, which is what protects
			// "a++ / 2" and a stray "</div>".
			if end, ok := scanRegex(src, i+1); ok {
				if i <= maxEmit {
					dst = append(dst, Span{int32(i), int32(end), String})
				}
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
						dst = append(dst, Span{int32(i), int32(opEnd), Operator})
						dst = append(dst, Span{int32(strStart), int32(strEnd), String})
					}
					i = strEnd
					continue
				}
			}
			// Not a heredoc, or the queue is full, or the delimiter exceeds the
			// length limit: fall through and emit '<' as an operator.
		}
		if isOp(c) {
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
					if nb == '/' && !p.regex &&
						(end+1 >= n || (src[end+1] != '/' && src[end+1] != '*' && (!p.hasBlockAlt || p.blockAltOpen[0] != '/' || src[end+1] != p.blockAltOpen[1]))) {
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
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(end), Operator})
			}
			i = end
			continue
		}
		if isPunct(c) {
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
			if i <= maxEmit {
				dst = append(dst, Span{int32(i), int32(i + 1), Punct})
			}
		}
		i++
		continue

	scanIdentFull:
		end := scanIdent(src, i, p.hyphen, lits)
		if i > maxEmit {
			i = end
			continue
		}
		if lits&litRust != 0 && end < n && src[end] == '!' && (end+1 >= n || src[end+1] != '=') {
			end++
			dst = append(dst, Span{int32(i), int32(end), Function})
			i = end
			continue
		}
		class := l.classify(p, src, i, end, first, braceDepth)
		if p.isLisp && class == Plain && i > 0 && src[i-1] == '(' && (i < 2 || src[i-2] != '(') {
			class = Function
		} else if p.isPerl && class == Plain && ((end < n && src[end] == '(') || perlFollowsSub(src, i)) {
			class = Function
		}
		// CSS pseudo-classes/elements, attribute selectors, media logical ops,
		// function calls, and unquoted url(...) operands.
		if lits&litCSS != 0 && (class == Plain || class == Type) {
			if i > 0 && (src[i-1] == ':' || src[i-1] == '[') {
				if src[i-1] == '[' {
					class = Key
				} else if cssSelectorFollow(src, end, n) {
					class = Tag
				}
			} else if e := end - i; e >= 2 && e <= 3 && (src[i] == 'a' || src[i] == 'o' || src[i] == 'n') && cssMediaLogical(src, i, end, n) {
				class = Keyword
			} else if end < n {
				nb := src[end]
				if nb == '(' || ((nb == ' ' || nb == '\t') && cssSpacedCall(src, end, n)) {
					if src[i:end] == "url" {
						if parenAt, bodyStart, closeAt, ok := cssURLBody(src, end, n); ok {
							dst = append(dst, Span{int32(i), int32(end), Function})
							if parenAt <= maxEmit {
								dst = append(dst, Span{int32(parenAt), int32(parenAt + 1), Punct})
							}
							if bodyStart < closeAt && bodyStart <= maxEmit {
								dst = append(dst, Span{int32(bodyStart), int32(closeAt), String})
							}
							if closeAt <= maxEmit {
								dst = append(dst, Span{int32(closeAt), int32(closeAt + 1), Punct})
							}
							i = closeAt + 1
							continue
						}
					}
					class = Function
				}
			}
		}
		// JS/TS names bound to functions/arrows (`name = (...) =>`,
		// `name = function`) and tagged template functions (`tag`...“).
		if lits&litJS != 0 && class == Plain && end < n {
			switch nb := src[end]; nb {
			case '=', '`':
				if jsFuncDecl(src, end) {
					class = Function
				}
			case ' ', '\t':
				j := end
				for j < n && (src[j] == ' ' || src[j] == '\t') {
					j++
				}
				if j < n && (src[j] == '=' || src[j] == '`') && jsFuncDecl(src, end) {
					class = Function
				}
			}
		}
		// Dockerfile instruction keywords apply only at start of line (when not
		// continuing a previous \-terminated instruction), AS inside a FROM line,
		// the chained instruction after ONBUILD, or CMD/NONE after HEALTHCHECK,
		// keeping `RUN git add . && env` and `RUN apt-get update && \\\n env` accurate.
		if lits&litDocker != 0 && class == Keyword {
			w := src[i:end]
			switch {
			case i == first && !dockerCont:
				switch {
				case strings.EqualFold(w, "from"):
					dockerFrom = true
				case strings.EqualFold(w, "onbuild"):
					dockerChain = 1
				case strings.EqualFold(w, "healthcheck"):
					dockerChain = 2
				}
			case dockerChain == 1:
				dockerChain = 0
				if strings.EqualFold(w, "from") {
					dockerFrom = true
				}
			case dockerChain == 2 && (strings.EqualFold(w, "cmd") || strings.EqualFold(w, "none")):
				dockerChain = 0
			case dockerFrom && strings.EqualFold(w, "as"):
			default:
				class = Plain
			}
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
				}
			case lits&litJS != 0 && (class == Plain || class == Type || (class == Keyword && (src[i:end] != "default" || !isSwitchDefault(src, i, end, first, braceDepth)))):
				if keyFollowsSep(src, end, keySep, lits) {
					class = Key
				}
			case class == Plain || class == Type:
				if keyFollows(src, end, keySep) {
					class = Key
				}
			}
		} else if lits&litShell != 0 && class == Plain && end < n && src[end] == '=' && (end+1 >= n || src[end+1] != '=') &&
			(i == first || isSpaceByte(src[i-1]) || src[i-1] == ';' || src[i-1] == '&' || src[i-1] == '|') {
			class = Key
		}
		if keySep == ':' && class == Keyword && src[i:end] == "case" {
			afterCase = true
		}
		if class != Plain {
			dst = append(dst, Span{int32(i), int32(end), class})
		} else if lits&litYAML != 0 && end > i {
			dst = append(dst, Span{int32(i), int32(end), String})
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
	if p.regex || jsx {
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

// exprCarry returns the stateExpr bit to carry into the next line after
// scanning fragment, preserving st's prior bit when fragment is blank or
// comment-only.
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
func dotStartsFloat(src string, i int) bool {
	if i == 0 {
		return true
	}
	prev := src[i-1]
	return prev != '.' && !isIdentCont(prev) && prev != ')' && prev != ']' && prev != '}'
}

// startsLineWord reports whether src begins at column 0 with word followed by
// EOL or whitespace (used for Ruby =begin/=end and Perl =cut).
func startsLineWord(src, word string) bool {
	if !strings.HasPrefix(src, word) {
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
	emit := func(start, end int, cls Class) {
		if start <= maxEmit && end > start {
			dst = append(dst, Span{int32(start), int32(end), cls})
		}
	}
	switch clean[0] {
	case '@':
		if strings.HasPrefix(clean, "@@ ") || strings.HasPrefix(clean, "@@@ ") {
			openLen := 3
			closeMark := " @@"
			if strings.HasPrefix(clean, "@@@ ") {
				openLen = 4
				closeMark = " @@@"
			}
			if end := strings.Index(clean[openLen:], closeMark); end >= 0 {
				hdrEnd := openLen + end + len(closeMark)
				emit(0, hdrEnd, Tag)
				rest := hdrEnd
				for rest < len(clean) && isSpaceByte(clean[rest]) {
					rest++
				}
				if rest < n {
					emit(rest, n, Comment)
				}
				return dst, stateExpr
			}
			emit(0, n, Tag)
			return dst, stateExpr
		}
	case '+':
		isHdr := clean == "+++" || strings.HasPrefix(clean, "+++ ") || strings.HasPrefix(clean, "+++\t")
		if isHdr && (!inHunk || strings.HasPrefix(clean, "+++ b/") || strings.HasPrefix(clean, "+++ /dev/null") || strings.IndexByte(clean, '\t') >= 0) {
			emit(0, n, Keyword)
			return dst, 0
		}
		emit(0, n, String)
		return dst, st
	case '-':
		isHdr := clean == "---" || strings.HasPrefix(clean, "--- ") || strings.HasPrefix(clean, "---\t")
		if isHdr && (!inHunk || strings.HasPrefix(clean, "--- a/") || strings.HasPrefix(clean, "--- /dev/null") || strings.IndexByte(clean, '\t') >= 0) {
			emit(0, n, Keyword)
			return dst, 0
		}
		emit(0, n, Operator)
		return dst, st
	case '!':
		if len(clean) == 1 || clean[1] == ' ' {
			emit(0, n, Function)
			return dst, st
		}
	case '\\':
		if strings.HasPrefix(clean, `\ `) {
			emit(0, n, Comment)
			return dst, st
		}
	case 'd':
		if strings.HasPrefix(clean, "diff ") || strings.HasPrefix(clean, "deleted file mode ") || strings.HasPrefix(clean, "dissimilarity index ") {
			emit(0, n, Keyword)
			return dst, 0
		}
	case 'i':
		if strings.HasPrefix(clean, "index ") {
			emit(0, n, Keyword)
			return dst, 0
		}
	case 'I':
		if strings.HasPrefix(clean, "Index: ") {
			emit(0, n, Keyword)
			return dst, 0
		}
	case 'n':
		if strings.HasPrefix(clean, "new file mode ") || strings.HasPrefix(clean, "new mode ") {
			emit(0, n, Keyword)
			return dst, 0
		}
	case 'o':
		if strings.HasPrefix(clean, "old mode ") {
			emit(0, n, Keyword)
			return dst, 0
		}
	case 'r':
		if strings.HasPrefix(clean, "rename from ") || strings.HasPrefix(clean, "rename to ") {
			emit(0, n, Keyword)
			return dst, 0
		}
	case 'c':
		if strings.HasPrefix(clean, "copy from ") || strings.HasPrefix(clean, "copy to ") {
			emit(0, n, Keyword)
			return dst, 0
		}
	case 's':
		if strings.HasPrefix(clean, "similarity index ") {
			emit(0, n, Keyword)
			return dst, 0
		}
	case 'B':
		if strings.HasPrefix(clean, "Binary files ") {
			emit(0, n, Keyword)
			return dst, 0
		}
	case 'G':
		if clean == "GIT binary patch" {
			emit(0, n, Keyword)
			return dst, 0
		}
	case '=':
		if strings.HasPrefix(clean, "====") {
			emit(0, n, Keyword)
			return dst, 0
		}
	case '*':
		if strings.HasPrefix(clean, "*** ") {
			emit(0, n, Keyword)
			return dst, 0
		}
	}
	return dst, st
}

// classify names an identifier.
func (l *Language) classify(p *prepared, src string, start, end, first int, braceDepth uint8) Class {
	word := src[start:end]
	if p.plainHooks {
		if p.ctxTab != nil {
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
		if p.lits&litJava != 0 {
			if javaTypeChain(src, start) {
				return Type
			}
			if prevWordIs(src, start, "new") {
				return Type
			}
			if prevSigIs(src, start, "::") {
				return Function
			}
		}
		if p.cWideStr && len(word) > 2 && word[len(word)-2] == '_' && word[len(word)-1] == 't' {
			return Type
		}
	} else if class, ok := p.lookupWord(word); ok {
		return class
	}
	if !l.hints {
		return Plain
	}
	// Declaration keywords, unlike capitalization, identify a type name even
	// when it is lowercase, a single letter, or followed by constructor parens.
	if precededByTypeDecl(l, p, src, start) {
		return Type
	}
	// In Lisp / Clojure S-expressions, parenthesized arguments like
	// `(add x (mul y z))` are never C-style calls on `x`.
	if !p.isLisp && end < len(src) {
		// Fast check on src[end]: skip the call-lookahead loop for the common
		// trailing delimiters ('.', ',', ')', ';', '=', '{', '}', etc.).
		isCall := false
		switch next := src[end]; next {
		case '(':
			isCall = true
		case ' ', '\t':
			if !p.noSpaceCall {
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
	// C# generic type parameters (single capital like T, or T-prefixed like TKey/T1).
	if p.csGenerics && word[0] >= 'A' && word[0] <= 'Z' {
		if end-start == 1 || (word[0] == 'T' && ((word[1] >= 'A' && word[1] <= 'Z') || (word[1] >= '0' && word[1] <= '9'))) {
			return Type
		}
	}
	// Lowercase identifiers cannot be shouted constants or capitalized types.
	if end-start < 2 || (word[0] >= 'a' && word[0] <= 'z') {
		return Plain
	}
	// Fast path for PascalCase types (e.g. ResponseWriter, Request): an ASCII
	// capital followed by an ASCII lowercase letter cannot be a shouted constant.
	if word[0] >= 'A' && word[0] <= 'Z' && word[1] >= 'a' && word[1] <= 'z' {
		if start > 0 && src[start-1] == '.' && p.lits&litJava == 0 && !isDotType(l, p, src, start, end, first, braceDepth) {
			return Plain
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
		return Constant
	}
	// A type starts with a capital. After a dot (e.g. m.Width vs http.Request),
	// treat it as a type only when the surrounding syntax indicates a type or
	// composite literal, not an exported field access. Java dotted member
	// chains ending in a capitalized class name (java.util.List) are types.
	if word[0] >= 'A' && word[0] <= 'Z' {
		if start > 0 && src[start-1] == '.' && p.lits&litJava == 0 && !isDotType(l, p, src, start, end, first, braceDepth) {
			return Plain
		}
		return Type
	}
	return Plain
}

// precededByTypeDecl reports whether the token immediately preceding start is a
// type-declaration keyword (class, struct, record, enum, trait, interface,
// type, union), so declarations like `class name():`, `struct point;`, or
// `type result = ...` classify the declared name as Type.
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
	// Fast first-letter gate before probing the keyword hash table so non-decl
	// preceding words exit without hashing.
	first := src[k]
	if p.noCase {
		first = lowerASCII(first)
	}
	var hit bool
	switch first {
	case 'c':
		hit = matchesDeclKeyword(p, decl, "class")
	case 'd':
		hit = matchesDeclKeyword(p, decl, "data") || (l == haskellLang && decl == "default")
	case 'n':
		hit = matchesDeclKeyword(p, decl, "newtype") || matchesDeclKeyword(p, decl, "namespace")
	case 's':
		hit = matchesDeclKeyword(p, decl, "struct")
	case 'r':
		hit = matchesDeclKeyword(p, decl, "record")
	case 'e':
		hit = matchesDeclKeyword(p, decl, "enum")
	case 't':
		hit = matchesDeclKeyword(p, decl, "trait") || matchesDeclKeyword(p, decl, "type")
	case 'i':
		hit = matchesDeclKeyword(p, decl, "interface")
	case 'u':
		hit = matchesDeclKeyword(p, decl, "union")
	default:
		return false
	}
	if !hit {
		return false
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

// matchesDeclKeyword compares a declaration keyword using the language's case
// sensitivity without allocating a folded copy.
func matchesDeclKeyword(p *prepared, word, want string) bool {
	if p.noCase {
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
		return inTypeList(src, prevEnd-1)
	case ',', '[':
		// Multi-return tuple (pkg.Type, error) / (int, pkg.Type), func(pkg.T),
		// map[pkg.K]V, or generic type argument list Foo[pkg.A, pkg.B].
		return inTypeList(src, prevEnd-1)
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
		if p.wordLenMask[prevWord[0]]&(uint32(1)<<min(len(prevWord), 31)) != 0 {
			if cls, ok := p.lookupWord(prevWord); ok && cls == Keyword {
				switch prevWord {
				case "type", "extends", "implements", "new", "as", "is", "chan", "interface", "of":
					return true
				}
				return false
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
func inTypeList(src string, pos int) bool {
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
	idx := strings.Index(s, word)
	for idx >= 0 {
		beforeOK := idx == 0 || !isIdentCont(s[idx-1])
		after := idx + len(word)
		afterOK := after == len(s) || !isIdentCont(s[after])
		if beforeOK && afterOK {
			return true
		}
		next := strings.Index(s[after:], word)
		if next < 0 {
			return false
		}
		idx = after + next
	}
	return false
}

// keyFollows reports whether the next non-space byte is sep and does not open a
// doubled separator or URL scheme ("://"), so "a::b" and "https://x" stay plain.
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
func keyFollowsYAML(src string, from int) bool {
	n := len(src)
	for i := from; i < n; i++ {
		if src[i] == ' ' || src[i] == '\t' {
			continue
		}
		if src[i] != ':' {
			return false
		}
		return i+1 >= n || isSpaceByte(src[i+1]) || src[i+1] == '\r'
	}
	return false
}

// isSwitchDefault reports whether a JS/TS "default" keyword followed by ':' is
// a switch default label rather than an object property key (`{ default: 1 }`).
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
			if strings.IndexByte(src[k+1:close], ':') >= 0 && strings.IndexByte(src[k+1:close], ';') < 0 {
				return false
			}
		}
		return true
	}
	if isIdentStart(src[k]) {
		wEnd := scanIdent(src, k, false, 0)
		switch src[k:wEnd] {
		case "break", "return", "throw", "continue", "const", "let", "var",
			"if", "for", "while", "switch", "try", "case":
			return true
		}
		// Standalone `default: foo();` or `default: x = 1;` at line start.
		if start == first {
			tail := n
			for tail > wEnd && (isSpaceByte(src[tail-1]) || src[tail-1] == '\r') {
				tail--
			}
			if tail > wEnd && src[tail-1] == ';' {
				if strings.IndexByte(src[wEnd:tail], '(') >= 0 || strings.IndexByte(src[wEnd:tail], '=') >= 0 {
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
	return !strings.HasPrefix(src[len(open):], close)
}

// docMarkerAt reports whether one of the doc-comment markers starts at i,
// rejecting decorative "////" banners so they stay ordinary Comment spans.
func docMarkerAt(src string, i int, markers []string) bool {
	for _, m := range markers {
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
	*dst = append(*dst, Span{int32(i), int32(openEnd), Punct})
	// Paint dotted key segments as Key and separator dots as Punct.
	for k := openEnd; k < closeAt; {
		c := src[k]
		if isSpaceByte(c) {
			k++
			continue
		}
		if c == '.' {
			*dst = append(*dst, Span{int32(k), int32(k + 1), Punct})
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
				*dst = append(*dst, Span{int32(k), int32(end + 1), Key})
				k = end + 1
				continue
			}
		}
		start := k
		for k < closeAt && src[k] != '.' && !isSpaceByte(src[k]) {
			k++
		}
		*dst = append(*dst, Span{int32(start), int32(k), Key})
	}
	*dst = append(*dst, Span{int32(closeAt), int32(closeEnd), Punct})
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
func lineCommentAt(markers []string, src string, i int, hashSpace, shell bool) bool {
	for _, m := range markers {
		if len(src)-i < len(m) {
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

// preprocDirective highlights a preprocessor directive at src[i], a '#' that is
// the first non-blank byte of the line: '#' and the directive name are marked
// Keyword, angle-bracket headers on #include/#import are String, and #error or
// #warning messages stay String so apostrophes do not open character literals.
func preprocDirective(dst []Span, src string, i int, emit bool) ([]Span, int) {
	n := len(src)
	if emit {
		dst = append(dst, Span{int32(i), int32(i + 1), Keyword})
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
		dst = append(dst, Span{int32(name), int32(j), Keyword})
	}
	if dir == "error" || dir == "warning" {
		for j < n && isSpaceByte(src[j]) {
			j++
		}
		if emit && j < n {
			dst = append(dst, Span{int32(j), int32(n), String})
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
		if k := strings.IndexByte(src[j:], '>'); k >= 0 {
			if emit {
				dst = append(dst, Span{int32(j), int32(j + k + 1), String})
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
		case strings.HasPrefix(src[i:], close):
			d--
			i += len(close)
			if d == 0 {
				return i, 0
			}
		case strings.HasPrefix(src[i:], open):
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
var charClass = func() [256]uint8 {
	var t [256]uint8
	for c := '0'; c <= '9'; c++ {
		t[c] |= ccDigit | ccHex | ccIdentCont
	}
	for c := 'a'; c <= 'z'; c++ {
		t[c] |= ccLetter | ccIdentStart | ccIdentCont
		if c <= 'f' {
			t[c] |= ccHex
		}
	}
	for c := 'A'; c <= 'Z'; c++ {
		t[c] |= ccLetter | ccIdentStart | ccIdentCont
		if c <= 'F' {
			t[c] |= ccHex
		}
	}
	t['_'] |= ccIdentStart | ccIdentCont
	for c := 0x80; c < 256; c++ {
		t[c] |= ccIdentStart | ccIdentCont
	}
	for _, c := range []byte{'+', '-', '*', '/', '%', '=', '<', '>', '!', '&', '|', '^', '~', ':', '?'} {
		t[c] |= ccOp
	}
	for _, c := range []byte{'(', ')', '{', '}', '[', ']', ',', ';', '.'} {
		t[c] |= ccPunct
	}
	return t
}()

// identContTable is a direct boolean mirror of charClass&ccIdentCont for tight
// identifier-scanning loops without an extra bitmask instruction.
var identContTable = func() [256]bool {
	var t [256]bool
	for c := range 256 {
		t[c] = charClass[c]&ccIdentCont != 0
	}
	return t
}()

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
