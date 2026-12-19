package crayon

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
	fsCSS
)

// Stop-byte bitmask flags for single-pass quoted string scanning.
const (
	smDbl       uint8 = 1 << 0
	smSgl       uint8 = 1 << 1
	smBackslash uint8 = 1 << 2
	smPercent   uint8 = 1 << 3
	smBrace     uint8 = 1 << 4
	smDollar    uint8 = 1 << 5
)

var strStop = [256]uint8{
	'"':  smDbl,
	'\'': smSgl,
	'\\': smBackslash,
	'%':  smPercent,
	'{':  smBrace,
	'}':  smBrace,
	'$':  smDollar,
}

// mdPlain marks bytes that never start a Markdown inline construct (everything
// except `, \, *, and _) so prose runs skip in one tight loop without an
// ASCII range check.
var mdPlain = [256]bool{
	0: true, 1: true, 2: true, 3: true, 4: true, 5: true, 6: true, 7: true,
	8: true, '\t': true, 10: true, 11: true, 12: true, 13: true, 14: true, 15: true,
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
	128: true, 129: true, 130: true, 131: true, 132: true, 133: true, 134: true, 135: true,
	136: true, 137: true, 138: true, 139: true, 140: true, 141: true, 142: true, 143: true,
	144: true, 145: true, 146: true, 147: true, 148: true, 149: true, 150: true, 151: true,
	152: true, 153: true, 154: true, 155: true, 156: true, 157: true, 158: true, 159: true,
	160: true, 161: true, 162: true, 163: true, 164: true, 165: true, 166: true, 167: true,
	168: true, 169: true, 170: true, 171: true, 172: true, 173: true, 174: true, 175: true,
	176: true, 177: true, 178: true, 179: true, 180: true, 181: true, 182: true, 183: true,
	184: true, 185: true, 186: true, 187: true, 188: true, 189: true, 190: true, 191: true,
	192: true, 193: true, 194: true, 195: true, 196: true, 197: true, 198: true, 199: true,
	200: true, 201: true, 202: true, 203: true, 204: true, 205: true, 206: true, 207: true,
	208: true, 209: true, 210: true, 211: true, 212: true, 213: true, 214: true, 215: true,
	216: true, 217: true, 218: true, 219: true, 220: true, 221: true, 222: true, 223: true,
	224: true, 225: true, 226: true, 227: true, 228: true, 229: true, 230: true, 231: true,
	232: true, 233: true, 234: true, 235: true, 236: true, 237: true, 238: true, 239: true,
	240: true, 241: true, 242: true, 243: true, 244: true, 245: true, 246: true, 247: true,
	248: true, 249: true, 250: true, 251: true, 252: true, 253: true, 254: true, 255: true,
}

// scanFastQuoted finishes scanning a single-line quoted string starting at
// src[seg] (where src[seg] == q) from the first interesting byte at src[j],
// splitting backslash escapes, printf verbs, and Rust format braces in one pass.
//
//go:noinline
func scanFastQuoted(dst []Span, src string, seg, j int, q byte, lits literalFlags, allowPyKey bool) ([]Span, int, bool) {
	n := len(src)
	hasPrintf := lits&litPrintf != 0
	hasBrace := lits&litBraceFmt != 0
	for uint(j) < uint(n) {
		b := src[j]
		if b == q {
			end := j + 1
			if seg < end {
				dst = appendSpanGrow(dst, seg, end, String)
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
				dst = appendSpanGrow(dst, seg, j, String)
			}
			dst = appendSpanGrow(dst, j, j+el, Escape)
			j += el
			seg = j
			continue
		}
		j++
	}
	return dst, n, false
}

// hasCFieldKind reports whether src contains any of the C-family declaration
// kind keywords that introduce a field body, in one pass.
func hasCFieldKind(src string) bool {
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case 's':
			if i+6 <= len(src) && src[i+1] == 't' && src[i+2] == 'r' && src[i+3] == 'u' && src[i+4] == 'c' && src[i+5] == 't' {
				return true
			}
		case 'c':
			if i+5 <= len(src) && src[i+1] == 'l' && src[i+2] == 'a' && src[i+3] == 's' && src[i+4] == 's' {
				return true
			}
			if i+7 <= len(src) && src[i+1] == 'b' && src[i+2] == 'u' && src[i+3] == 'f' && src[i+4] == 'f' && src[i+5] == 'e' && src[i+6] == 'r' {
				return true
			}
		case 'u':
			if i+5 <= len(src) && src[i+1] == 'n' && src[i+2] == 'i' && src[i+3] == 'o' && src[i+4] == 'n' {
				return true
			}
		}
	}
	return false
}

// javaDeclPrefixBefore cheaply checks whether the previous token before start
// is one of the declaration keywords that can introduce a lowercase Java type
// name, avoiding a precededByTypeDecl call for the vast majority of names.
func javaDeclPrefixBefore(src string, start int) bool {
	k := start
	for k > 0 && isSpaceByte(src[k-1]) {
		k--
	}
	if k == start || k == 0 || !identContTable[src[k-1]] {
		return false
	}
	end := k
	for k > 0 && identContTable[src[k-1]] {
		k--
	}
	switch src[k:end] {
	case "class", "interface", "enum", "record":
		return true
	}
	return false
}

// scanFastTripleSpan scans a triple-quoted string whose content begins at
// src[bodyStart] for its closing `"""` (honoring backslash escapes and the
// trailing-quote close rule) and appends its String/Escape spans to dst. It
// matches the generic appendStringState splitting for simple repeat-quote
// rules such as Java text blocks.
func scanFastTripleSpan(dst []Span, src string, from, bodyStart int, lits literalFlags) ([]Span, int, bool) {
	n := len(src)
	special := false
	end := n
	closed := false
	hasPrintf := lits&litPrintf != 0
	if strIndexByte(src[bodyStart:], '\\') < 0 && (!hasPrintf || strIndexByte(src[bodyStart:], '%') < 0) {
		if k := strIndex(src[bodyStart:], `"""`); k >= 0 {
			j := bodyStart + k
			kk := j + 3
			for kk < n && src[kk] == '"' {
				kk++
			}
			if kk-j <= 5 {
				end = kk
			} else {
				end = j + 3
			}
			closed = true
		}
		if from < end {
			dst = pushSpan(dst, from, end, String)
		}
		return dst, end, closed
	}
	for j := bodyStart; j < n; {
		c := src[j]
		if c == '\\' && j+1 < n {
			special = true
			j += 2
			continue
		}
		if c == '%' && hasPrintf {
			special = true
		}
		if c == '"' && j+2 < n && src[j+1] == '"' && src[j+2] == '"' {
			k := j + 3
			for k < n && src[k] == '"' {
				k++
			}
			if k-j <= 5 {
				end = k
			} else {
				end = j + 3
			}
			closed = true
			break
		}
		j++
	}
	if !special {
		if from < end {
			dst = pushSpan(dst, from, end, String)
		}
		return dst, end, closed
	}
	bodyEnd := end
	if closed {
		bodyEnd = end - 3
	}
	seg := from
	for j := bodyStart; j < bodyEnd; {
		c := src[j]
		var escN int
		if c == '\\' && j+1 < bodyEnd {
			escN = escapeLen(src, j, bodyEnd, '\\')
		} else if c == '%' && hasPrintf {
			escN = scanPrintfVerb(src, j, bodyEnd, false)
		}
		if escN > 0 {
			if seg < j {
				dst = pushSpan(dst, seg, j, String)
			}
			dst = pushSpan(dst, j, j+escN, Escape)
			j += escN
			seg = j
			continue
		}
		j++
	}
	if seg < end {
		dst = pushSpan(dst, seg, end, String)
	}
	return dst, end, closed
}

// scanFastInterp handles simple single-line Python f"..." / f'...' strings
// (dollar=false) and JS/TS `...` template literals (dollar=true) containing
// plain {ident} or ${ident} interpolations in one pass over the body.
//
//go:noinline
func scanFastInterp(l *Language, p *prepared, dst []Span, src string, start, bodyStart int, q byte, dollar bool) ([]Span, int, bool, bool) {
	n := len(src)
	base := dst[:]
	openLen := 1
	if dollar {
		openLen = 2
	}
	seg := start
	j := bodyStart
	for {
		if uint(j) >= uint(n) {
			if !dollar {
				return base, 0, false, false
			}
			if seg < n {
				dst = pushSpan(dst, seg, n, String)
			}
			return dst, n, false, true
		}
		c := src[j]
		if c == '\\' || (!dollar && c == '%') {
			return base, 0, false, false
		}
		if c == q {
			end := j + 1
			if seg < end {
				dst = pushSpan(dst, seg, end, String)
			}
			return dst, end, true, true
		}
		open := false
		if dollar {
			open = c == '$' && j >= 0 && j <= n-2 && src[j+1] == '{'
		} else if c == '{' {
			open = true
		} else if c == '}' {
			return base, 0, false, false
		}
		if !open {
			j++
			continue
		}
		openAt := j
		exprStart := openAt + openLen
		if exprStart < 0 || exprStart >= n || !isIdentStart(src[exprStart]) {
			return base, 0, false, false
		}
		k := exprStart + 1
		for uint(k) < uint(n) {
			cc := src[k]
			if cc == '}' {
				break
			}
			if cc == q || cc == '\\' || !identContTable[cc] {
				return base, 0, false, false
			}
			k++
		}
		if uint(k) >= uint(n) || src[k] != '}' {
			return base, 0, false, false
		}
		closeAt := k
		if seg < openAt {
			dst = pushSpan(dst, seg, openAt, String)
		}
		dst = pushSpan(dst, openAt, exprStart, Punct)
		if cls := l.classify(p, src, exprStart, closeAt, exprStart, 0, false); cls != Plain {
			dst = pushSpan(dst, exprStart, closeAt, cls)
		}
		dst = pushSpan(dst, closeAt, closeAt+1, Punct)
		j = closeAt + 1
		seg = j
	}
}

// scanFastNum handles decimal, hex, binary, octal, float, and underscore
// numeric literals inline. Complex edge cases delegate to scanNumber.
func scanFastNum(src string, i int, lits literalFlags, numSuffix bool) int {
	n := len(src)
	end := i + 1
	if uint(i) < uint(n) && src[i] == '0' && uint(end) < uint(n) {
		switch src[end] {
		case 'x', 'X':
			end++
			for uint(end) < uint(n) && (charClass[src[end]]&ccHex != 0 || src[end] == '_') {
				end++
			}
			if uint(end) < uint(n) && (src[end] == '.' || src[end] == 'p' || src[end] == 'P' || (numSuffix && identContTable[src[end]])) {
				return scanNumber(src, i, lits, numSuffix)
			}
			return end
		case 'b', 'B':
			end++
			for uint(end) < uint(n) && (src[end] == '0' || src[end] == '1' || src[end] == '_') {
				end++
			}
			if uint(end) < uint(n) && numSuffix && identContTable[src[end]] {
				return scanNumber(src, i, lits, numSuffix)
			}
			return end
		case 'o', 'O':
			end++
			for uint(end) < uint(n) && ((src[end] >= '0' && src[end] <= '7') || src[end] == '_') {
				end++
			}
			if uint(end) < uint(n) && numSuffix && identContTable[src[end]] {
				return scanNumber(src, i, lits, numSuffix)
			}
			return end
		}
	}
	for uint(end) < uint(n) && (isDigit(src[end]) || src[end] == '_') {
		end++
	}
	if end >= 0 && end <= n-2 && src[end] == '.' && isDigit(src[end+1]) {
		end += 2
		for uint(end) < uint(n) && (isDigit(src[end]) || src[end] == '_') {
			end++
		}
	}
	if uint(end) < uint(n) && (src[end] == 'e' || src[end] == 'E') {
		k := end + 1
		if uint(k) < uint(n) && (src[k] == '+' || src[k] == '-') {
			k++
		}
		if uint(k) < uint(n) && isDigit(src[k]) {
			end = k + 1
			for uint(end) < uint(n) && (isDigit(src[end]) || src[end] == '_') {
				end++
			}
		}
	}
	if uint(end) < uint(n) && ((numSuffix && identContTable[src[end]]) || src[end] == '\'') {
		return scanNumber(src, i, lits, numSuffix)
	}
	return end
}

// lineCodeFast is a register-resident single-line scanner for Go, Rust, Python,
// C, C++, and other C/hash-style languages using packed uint64 keyword lookup,
// single-pass string scanning, and a direct-write output buffer.
func lineCodeFast(l *Language, p *prepared, dst []Span, src string, st scanState, dels *[]string) ([]Span, scanState) {
	n := len(src)
	i := 0
	origBase := dst[:]
	origSt := st
	hf := p.flags
	lits := p.lits
	if st != 0 {
		if st.inBlock() && hf&pfHasCBlock != 0 {
			if hf&pfNest != 0 && strContains(src, "/*") {
				return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
			}
			cls := Comment
			if st.doc() {
				if p.docTag != Plain && strIndexByte(src, '@') >= 0 {
					return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
				}
				cls = Doc
			}
			if k := strIndex(src, "*/"); k >= 0 {
				if hf&pfNest != 0 && st.cDepth() > 1 {
					return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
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
		} else if st.inString() && !st.raw() && !st.isInterp() && !st.doc() {
			rules := l.stringRules()
			if idx := st.rule() - 1; idx >= 0 && idx < len(rules) {
				rule := &rules[idx]
				if st.triple() && rule.Quote == '"' && l == javaLang {
					var closed bool
					dst, i, closed = scanFastTripleSpan(dst, src, 0, 0, lits)
					if !closed {
						return dst, st
					}
					st = 0
				} else if st.triple() && rule.Quote == '"' && strIndexByte(src, '\\') < 0 && (lits&litPrintf == 0 || strIndexByte(src, '%') < 0) {
					if k := strIndex(src, `"""`); k >= 0 {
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
					if k := strIndexByte(src, '`'); k >= 0 {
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
					return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
				}
			} else {
				return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
			}
		} else {
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
		}
	}

	first := 0
	if uint(first) < uint(n) && (src[first] == ' ' || src[first] == '\t') {
		if first+8 <= n && src[first] == ' ' && src[first+4] == ' ' {
			first = skipSpacesLong(src)
		} else {
			first++
			for uint(first) < uint(n) && (src[first] == ' ' || src[first] == '\t') {
				first++
			}
		}
	}
	if i == 0 && (uint(first) >= uint(n) || src[first] == '\r') {
		return dst, 0
	}
	out := dst[:cap(dst)]
	pos := len(dst)
	preprocLine := false
	if i == 0 {
		if hf&pfPreproc != 0 && src[first] == '#' {
			if origSt != 0 {
				return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
			}
			dirCls := preprocClass(l)
			j := first + 1
			for uint(j) < uint(n) && isSpaceByte(src[j]) {
				j++
			}
			if uint(j) < uint(n) && isIdentStart(src[j]) {
				name := j
				for uint(j) < uint(n) && identContTable[src[j]] {
					j++
				}
				out, pos = appendSpanAt(out, pos, first, first+1, dirCls)
				out, pos = appendSpanAt(out, pos, name, j, dirCls)
				dir := src[name:j]
				switch dir {
				case "error", "warning":
					for uint(j) < uint(n) && isSpaceByte(src[j]) {
						j++
					}
					if uint(j) < uint(n) {
						out, pos = appendSpanAt(out, pos, j, n, String)
					}
					i = n
				case "include", "import":
					for uint(j) < uint(n) && isSpaceByte(src[j]) {
						j++
					}
					i = j
					if uint(j) < uint(n) && src[j] == '<' {
						if k := strIndexByte(src[j:], '>'); k >= 0 {
							out, pos = appendSpanAt(out, pos, j, j+k+1, String)
							i = j + k + 1
						}
					}
				default:
					i = j
				}
				preprocLine = true
				if uint(i) >= uint(n) {
					if lineContinues(src) {
						return out[:pos], statePreproc
					}
					return out[:pos], 0
				}
			} else {
				d2, ni := preprocDirective(out[:pos], src, first, dirCls, true)
				out = d2[:cap(d2)]
				pos = len(d2)
				i = ni
				preprocLine = true
				if uint(i) >= uint(n) {
					if lineContinues(src) {
						return out[:pos], statePreproc
					}
					return out[:pos], 0
				}
			}
		} else {
			i = first
		}
	}

	disp := &p.dispatch
	ftab := p.fastTab

	fseed := p.fastSeed
	prof := p.scanProf
	kind := p.scanKind
	javaImportPkg := false
	if kind == skJava && uint(first) < uint(n) {
		rest := src[first:]
		if len(rest) >= 6 && rest[:6] == "import" && (len(rest) == 6 || !identContTable[rest[6]]) {
			javaImportPkg = true
		} else if len(rest) >= 7 && rest[:7] == "package" && (len(rest) == 7 || !identContTable[rest[7]]) {
			javaImportPkg = true
		}
	}
	javaTyping := uint8(0)
	firstBrace := -2      // -2: not computed; -1: no '{'; >=0: first brace offset
	fieldKind := uint8(0) // 0: unchecked; 1: no decl keyword; 2: decl keyword present
	maybeTypeDecl := false

	var end int
	var cls Class
	for uint(i) < uint(n) {
		c := src[i]
		switch disp[c] {
		case dispSpace:
			if javaTyping == 2 {
				javaTyping = 0
			}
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
			if prof&spPromQL != 0 {
				for end+1 < n && src[end] == ':' && isIdentStart(src[end+1]) {
					end = scanIdent(src, end+1, false, 0)
				}
			}
			ln := end - i
			if ln <= 3 && uint(end) < uint(n) {
				nb := src[end]
				if (nb == '"' || nb == '\'' || nb == '#') &&
					((hf&pfHasRaw != 0 && p.rawFirst.has(c)) || (lits&litRust != 0 && c == 'r' && nb == '#')) {
					if hf&pfRawPython != 0 && ln == 1 && (c == 'f' || c == 'F') && (nb == '"' || nb == '\'') &&
						(end < 0 || end > n-3 || src[end+1] != nb || src[end+2] != nb) {
						if dst2, end2, _, ok := scanFastInterp(l, p, out[:pos], src, i, end+1, nb, false); ok {
							out = dst2[:cap(dst2)]
							pos = len(dst2)
							maybeTypeDecl = false
							i = end2
							continue
						}
					}
					if kind == skC && p.rawMask&(1<<rawCpp) != 0 {
						if kind, count, body, delim, ok := rawOpen(src, i, c, p.rawMask); ok && kind == rawCpp {
							if rawEnd, closed := scanRaw(src, body, kind, count, delim, 0); closed {
								out, pos = appendSpanAt(out, pos, i, rawEnd, String)
								maybeTypeDecl = false
								i = rawEnd
								continue
							}
						}
					}
					return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
				}
			}
			prevDecl := maybeTypeDecl
			maybeTypeDecl = false

			if lits&litRust != 0 && uint(end) < uint(n) && src[end] == '!' && (end+1 >= n || src[end+1] != '=') {
				end++
				cls = Macro
				goto emit
			}

			if ln <= 31 && p.wordLenMask[c&63]&wordLenBit(ln) != 0 {
				var isDecl, hit bool
				if ln <= 7 && len(ftab) > 0 {
					var key uint64
					if i >= 0 && i <= n-8 {
						key = loadWord8(src, i) & fastLenMask[ln&7]
					} else {
						key = packWord7(src[i:end])
					}
					cls, isDecl, hit = fastLookupTab(ftab, fseed, key)
				} else if hf&pfNoCase != 0 {
					cls, isDecl, hit = p.lookupWordNoCaseProbe(src[i:end])
				} else if len(p.wordTab) > 0 {
					w := src[i:end]
					h := wordHash(w)
					if p.wordTab[h&uint32(len(p.wordTab)-1)] != 0 {
						cls, isDecl, hit = p.lookupWordProbe(w, h)
					}
				} else {
					cls, isDecl, hit = p.lookupWordSorted(src[i:end])
				}
				if hit {
					if javaImportPkg && cls != Keyword {
						i = end
						continue
					}
					if cls == ctxSentinel {
						if c2, matched := ctxClass(p, src, i, end, first); matched {
							cls = c2
							if kind == skJava {
								javaTyping = 0
							}
							goto emit
						}
					} else {
						maybeTypeDecl = isDecl
						if kind == skJava {
							if cls == Keyword {
								w := src[i:end]
								switch w {
								case "new", "extends", "implements", "instanceof":
									k := end
									for uint(k) < uint(n) && (src[k] == ' ' || src[k] == '\t') {
										k++
									}
									if uint(k) < uint(n) && isIdentStart(src[k]) {
										javaTyping = 1
									} else {
										javaTyping = 0
									}
								default:
									javaTyping = 0
								}
							} else {
								javaTyping = 0
							}
						}
						goto emit
					}
				}
			}

			if !prevDecl && prof&spLocalClass != 0 {
				if kind != skOther {
					switch kind {
					case skJava:
						if !javaImportPkg && i > 0 && isSpaceByte(src[i-1]) && javaDeclPrefixBefore(src, i) && precededByTypeDecl(l, p, src, i) {
							cls = Type
							goto emit
						}
						if javaTyping != 0 {
							cls = Type
							javaTyping = 2
							goto emit
						}
					case skHaskell:
						if haskellFuncHead(src, i, end, first) {
							cls = Function
							goto emit
						}
					case skObjc:
						if objcPropertyDeclName(src, i, end) {
							cls = Property
							goto emit
						}
						if uint(end) < uint(n) && src[end] == ':' && (end+1 >= n || src[end+1] != ':') &&
							!prevWordIs(src, i, "case") && !prevWordIs(src, i, "default") && !prevWordIs(src, i, "goto") {
							cls = Function
							goto emit
						}
						if i > 0 && src[i-1] == '(' && isObjCMemoryAttr(src[i:end]) {
							cls = Keyword
							goto emit
						}
					}
					if kind == skC || kind == skObjc {
						if kind == skC && ln > 2 && src[end-2] == '_' && src[end-1] == 't' {
							cls = Type
							goto emit
						}
						j := end
						for uint(j) < uint(n) && isSpaceByte(src[j]) {
							j++
						}
						if uint(j) < uint(n) {
							switch src[j] {
							case ';', '[', '=', ':', ',', '{':
								if firstBrace == -2 {
									firstBrace = strIndexByte(src, '{')
								}
								if firstBrace >= 0 && firstBrace < i {
									if fieldKind == 0 {
										fieldKind = 1
										if hasCFieldKind(src) {
											fieldKind = 2
										}
									}
									if fieldKind == 2 && cFieldDeclName(src, i, end) {
										cls = Property
										goto emit
									}
								}
							}
						}
					}
				}
				if uint(end) < uint(n) && src[end] == '(' {
					if c >= 'A' && c <= 'Z' && (prevWordIs(src, i, "new") ||
						(kind == skJava && (prevWordIs(src, i, "public") || prevWordIs(src, i, "private") || prevWordIs(src, i, "protected")))) {
						cls = Type
					} else {
						cls = Function
					}
					if kind == skJava {
						javaTyping = 0
					}
					goto emit
				}
				if c >= 'a' && c <= 'z' {
					if kind == skJava && i > 0 && src[i-1] == '.' && (i < 2 || (src[i-2] != '.' && src[i-2] != '?')) {
						w := src[i:end]
						isCtxWord := w == "var" || w == "record" || w == "sealed" || w == "permits" || w == "yield"
						if !javaImportPkg && !isCtxWord {
							k := end
							for uint(k) < uint(n) && (src[k] == ' ' || src[k] == '\t') {
								k++
							}
							if uint(k) < uint(n) && src[k] == '(' {
								cls = Function
							} else {
								cls = Property
							}
							goto emit
						}
					}
					if lits&litRust != 0 && i > 0 && src[i-1] == '.' {
						if uint(end) >= uint(n) || (src[end] != ':' && src[end] != '<' && src[end] != '[' && src[end] != ' ' && src[end] != '\t') {
							cls = Property
							goto emit
						}
					} else if lits&litRust != 0 && uint(end) < uint(n) && src[end] == ':' && (end+1 >= n || src[end+1] != ':') {
						if i == first {
							cls = Property
							goto emit
						}
					} else if i == 0 || (src[i-1] != '.' && (i <= 1 || src[i-1] != '>' || src[i-2] != '-')) {
						if uint(end) >= uint(n) {
							i = end
							continue
						}
						nb := src[end]
						if nb == ' ' || nb == '\t' {
							k := end + 1
							for uint(k) < uint(n) && (src[k] == ' ' || src[k] == '\t') {
								k++
							}
							if uint(k) >= uint(n) || src[k] != '(' {
								i = end
								continue
							}
						} else if nb != '<' && nb != '[' && (lits&litRust == 0 || nb != ':' || end < 0 || end > n-3 || src[end+1] != ':' || src[end+2] != '<') {
							i = end
							continue
						}
					}
				} else if c >= 'A' && c <= 'Z' && ln >= 2 && src[i+1] >= 'a' && src[i+1] <= 'z' && (i == 0 || src[i-1] != '.' || kind == skJava) && !javaImportPkg {
					if uint(end) >= uint(n) {
						cls = Type
						goto emit
					}
					nb := src[end]
					if nb == ' ' || nb == '\t' {
						k := end + 1
						for uint(k) < uint(n) && (src[k] == ' ' || src[k] == '\t') {
							k++
						}
						if uint(k) >= uint(n) || src[k] != '(' {
							if lits&litGo != 0 && i == first && i > 0 && uint(k) < uint(n) {
								kc := src[k]
								if kc == '*' || kc == '[' || (kc >= 'A' && kc <= 'Z') ||
									(kc >= 'a' && kc <= 'z' && isGoFieldTypeStart(src, k)) {
									cls = Property
									goto emit
								}
							}
							cls = Type
							goto emit
						}
					} else if nb != '<' && nb != '[' {
						cls = Type
						goto emit
					}
				}
				if kind == skC {
					if uint(end) < uint(n) && (src[end] == ' ' || src[end] == '\t') {
						k := end + 1
						for uint(k) < uint(n) && (src[k] == ' ' || src[k] == '\t') {
							k++
						}
						if uint(k) < uint(n) && src[k] == '(' && (hf&pfPreproc == 0 || !prevWordIs(src, i, "define")) {
							cls = Function
							goto emit
						}
					}
					if c >= 'A' && c <= 'Z' {
						if ln == 1 {
							if prof&spCppLike != 0 {
								if cppSingleTypePosition(src, i, end) {
									cls = Type
								} else {
									cls = Constant
								}
								goto emit
							}
						} else if src[i+1] < 'a' || src[i+1] > 'z' {
							shout := true
							for k := i + 1; k < end; k++ {
								kc := src[k]
								if (kc >= 'a' && kc <= 'z') || kc >= 0x80 {
									shout = false
									break
								}
							}
							if shout {
								cls = Constant
								goto emit
							}
						}
					} else if c >= 'a' && c <= 'z' || c >= 0x80 || c == '_' {
						afterDot := i > 0 && src[i-1] == '.' && (i < 2 || (src[i-2] != '.' && src[i-2] != '?'))
						afterArrow := i >= 2 && src[i-1] == '>' && src[i-2] == '-'
						if afterDot || afterArrow {
							if uint(end) < uint(n) {
								nb := src[end]
								if nb == '<' || nb == '[' {
									goto classifyFallback
								}
								if nb == ' ' || nb == '\t' {
									k := end + 1
									for uint(k) < uint(n) && (src[k] == ' ' || src[k] == '\t') {
										k++
									}
									if uint(k) < uint(n) && src[k] == '(' && (hf&pfPreproc == 0 || !prevWordIs(src, i, "define")) {
										cls = Function
										goto emit
									}
								}
							}
							cls = Property
							goto emit
						}
					}
				}
				if kind == skJava {
					if javaImportPkg {
						i = end
						continue
					}
					if uint(end) < uint(n) {
						nb := src[end]
						if nb == ' ' || nb == '\t' {
							k := end + 1
							for uint(k) < uint(n) && (src[k] == ' ' || src[k] == '\t') {
								k++
							}
							if uint(k) < uint(n) && src[k] == '(' {
								cls = Function
								goto emit
							}
						} else if nb == '<' || (nb == '[' && end+1 < n && (isIdentStart(src[end+1]) || src[end+1] == '*' || src[end+1] == '[')) {
							if after := skipGenericArgs(src, end); after > 0 {
								for uint(after) < uint(n) && isSpaceByte(src[after]) {
									after++
								}
								if uint(after) < uint(n) && src[after] == '(' {
									cls = Function
									goto emit
								}
							}
						}
					}
					if c >= 'A' && c <= 'Z' && ln >= 2 {
						shout := true
						for k := i + 1; k < end; k++ {
							kc := src[k]
							if kc >= 'a' && kc <= 'z' || kc >= 0x80 {
								shout = false
								break
							}
						}
						if !shout {
							cls = Type
						} else {
							cls = Constant
						}
						goto emit
					}
					if i >= 2 && src[i-1] == '>' && src[i-2] == '-' {
						i = end
						continue
					}
					if i > 0 && src[i-1] == '.' && (i < 2 || (src[i-2] != '.' && src[i-2] != '?')) {
						i = end
						continue
					}
					i = end
					continue
				}
			}
		classifyFallback:
			if cls = l.classify(p, src, i, end, first, 0, true); cls != Plain {
				goto emit
			}
			i = end
			continue

		case dispPunct:
			maybeTypeDecl = false
			if javaImportPkg && c == ';' {
				javaImportPkg = false
			}
			if c == '.' && uint(i+1) < uint(n) && charClass[src[i+1]]&ccDigit != 0 && dotStartsFloat(src, i) {
				javaTyping = 0
				end = scanNumber(src, i, lits, hf&pfNumSuffix != 0)
				cls = Number
				goto emit
			}
			if c != '.' {
				javaTyping = 0
			}
			end = i + 1
			cls = Punct
			goto emit

		case dispOp:
			maybeTypeDecl = false
			javaTyping = 0
			end = i + 1
			for uint(end) < uint(n) {
				nb := src[end]
				if disp[nb] == dispOp {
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
			javaTyping = 0
			end = scanFastNum(src, i, lits, hf&pfNumSuffix != 0)
			cls = Number
			goto emit

		case dispSlash:
			if uint(i+1) < uint(n) && src[i+1] == '/' {
				cls = Comment
				if p.docFirst.has('/') && uint(i+2) < uint(n) && (src[i+2] == '/' || (lits&litRust != 0 && src[i+2] == '!')) {
					if l.docCmt == docQuadSlash || i < 0 || i > n-4 || src[i+2] != '/' || src[i+3] != '/' {
						cls = Doc
					}
				} else if lits&litGo != 0 && i == first && uint(i+2) < uint(n) && (src[i+2] == 'g' || src[i+2] == '+') {
					return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
				}
				if uint(pos) < uint(len(out)) {
					out[pos] = Span{int32(i), int32(n), cls}
					if preprocLine && lineContinues(src) {
						return out[:pos+1], statePreproc
					}
					return out[:pos+1], 0
				}
				if preprocLine && lineContinues(src) {
					return appendSpanGrow(out, i, n, cls), statePreproc
				}
				return appendSpanGrow(out, i, n, cls), 0
			}
			if i >= 0 && i <= n-2 && src[i+1] == '*' {
				if hf&pfHasCBlock == 0 {
					return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
				}
				if hf&pfDocBlock != 0 && isDocBlock(src[i:], "/*", "*/") {
					if hf&pfNest != 0 {
						return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
					}
					k := strIndex(src[i+2:], "*/")
					if k < 0 {
						return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
					}
					end = i + 2 + k + 2
					if p.docTag != 0 && strIndexByte(src[i:end], '@') >= 0 {
						return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
					}
					maybeTypeDecl = false
					cls = Doc
					goto emit
				}
				if hf&pfNest != 0 && strContains(src[i+2:], "/*") {
					return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
				}
				if k := strIndex(src[i+2:], "*/"); k >= 0 {
					maybeTypeDecl = false
					end = i + 2 + k + 2
					cls = Comment
					goto emit
				}
				dst = pushSpan(out[:pos], i, n, Comment)
				if hf&pfNest != 0 {
					return dst, blockState(false, 1)
				}
				return dst, stateBlock
			}
			maybeTypeDecl = false
			end = i + 1
			for uint(end) < uint(n) && disp[src[end]] == dispOp {
				end++
			}
			cls = Operator
			goto emit

		case dispHash:
			if p.docFirst.has('#') && uint(i+1) < uint(n) && src[i+1] == '#' {
				return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
			}
			if uint(pos) < uint(len(out)) {
				out[pos] = Span{int32(i), int32(n), Comment}
				return out[:pos+1], 0
			}
			return appendSpanGrow(out, i, n, Comment), 0

		case dispQuote:
			maybeTypeDecl = false
			javaTyping = 0
			if i >= 0 && i <= n-3 && src[i+1] == '"' && src[i+2] == '"' {
				if kind == skJava {
					dst2, end2, closed := scanFastTripleSpan(out[:pos], src, i, i+3, lits)
					if closed {
						out = dst2[:cap(dst2)]
						pos = len(dst2)
						i = end2
						continue
					}
					return dst2, stringState(int(p.quoteDbl)-1, true)
				}
				if hf&pfRawPython != 0 && strIndexByte(src[i+3:], '\\') < 0 && (lits&litPrintf == 0 || strIndexByte(src[i+3:], '%') < 0) {
					if k := strIndex(src[i+3:], `"""`); k >= 0 {
						end = i + 3 + k + 3
						cls = String
						goto emit
					}
					return pushSpan(out[:pos], i, n, String), stringState(int(p.quoteDbl)-1, true)
				}
				return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
			}
			j := i + 1
			if j >= 0 && j <= n-8 {
				j = scanStringStopLong(src, j, '"', p.strMask)
			} else {
				for uint(j) < uint(n) && strStop[src[j]]&p.strMask == 0 {
					j++
				}
			}
			if uint(j) < uint(n) {
				if src[j] == '"' {
					end = j + 1
					cls = String
					goto emit
				}
				var closed bool
				dst2, end2, closed := scanFastQuoted(out[:pos], src, i, j, '"', lits, hf&pfRawPython != 0)
				if closed {
					out = dst2[:cap(dst2)]
					pos = len(dst2)
					i = end2
					continue
				}
			}
			return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)

		case dispOther:
			maybeTypeDecl = false
			i++
			continue

		default:
			maybeTypeDecl = false
			javaTyping = 0
			if prof&spVerilog != 0 {
				if c == '$' && uint(i+1) < uint(n) && isIdentStart(src[i+1]) {
					end = scanIdent(src, i+1, false, 0)
					cls = Builtin
					goto emit
				}
				if c == '@' {
					end = i + 1
					cls = Operator
					goto emit
				}
			}
			if hf&(pfHasBlock|pfHasBlockAlt|pfLuaBlock) != 0 {
				if op := p.blockOpen; op != "" && c == op[0] && strHasPrefix(src[i:], op) {
					return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
				}
				if op := p.blockAltOpen; op != "" && c == op[0] && strHasPrefix(src[i:], op) {
					return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
				}
			}
			if p.docFirst.has(c) && docMarkerAt(src, i, p.l.docCmts()) {
				return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
			}
			if p.lcFirst.has(c) && (hf&pfCmtFirst == 0 || i == first) {
				attr := hf&pfAttrs != 0 && c == '#' && uint(i+1) < uint(n) && src[i+1] == '['
				cssURL := lits&litCSS != 0 && c == '/' && i > 0 && src[i-1] == ':'
				if !attr && !cssURL && lineCommentAt(p.lc, src, i, hf&pfHashSpace != 0, hf&pfVars != 0) {
					if uint(pos) < uint(len(out)) {
						out[pos] = Span{int32(i), int32(n), Comment}
						return out[:pos+1], 0
					}
					return appendSpanGrow(out, i, n, Comment), 0
				}
			}
			if c == '@' && p.atPrefix == atDecorator && uint(i+1) < uint(n) && isIdentStart(src[i+1]) &&
				(i == 0 || (!identContTable[src[i-1]] && src[i-1] != ')' && src[i-1] != ']' && src[i-1] != '@')) {
				end = i + 2
				for uint(end) < uint(n) && (identContTable[src[end]] || src[end] == '.') {
					end++
				}
				if kind == skJava && end-i == 10 && src[i:end] == "@interface" {
					maybeTypeDecl = true
				}
				cls = Attribute
				goto emit
			}
			if c == '`' && p.quoteTick != 0 {
				rule := &l.stringRules()[p.quoteTick-1]
				if rule.Escape == 0 && rule.MultiLine && !rule.Repeat && rule.Interp == interpNone {
					if k := strIndexByte(src[i+1:], '`'); k >= 0 {
						end = i + k + 2
						cls = String
						goto emit
					}
					return pushSpan(out[:pos], i, n, String), stringState(int(p.quoteTick)-1, false)
				}
			}
			if c == '\'' {
				if lits&litRust != 0 {
					if uint(i+1) < uint(n) && isIdentStart(src[i+1]) {
						end = i + 2
						for uint(end) < uint(n) && identContTable[src[end]] {
							end++
						}
						if uint(end) >= uint(n) || src[end] != '\'' {
							cls = Label
							goto emit
						}
					}
					if end = scanChar(src, i); end > 0 {
						cls = String
						goto emit
					}
					return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
				}
				if hf&pfSglSimple == 0 {
					return l.lineJSPrepared(p, origBase, src, 0, origSt, dels, nil, 0, emitAll)
				}
				if p.quoteSgl != 0 && (i < 0 || i > n-3 || src[i+1] != '\'' || src[i+2] != '\'') {
					sglMask := smSgl | smBackslash
					if lits&litPrintf != 0 {
						sglMask |= smPercent
					}
					j := i + 1
					if j >= 0 && j <= n-8 {
						j = scanStringStopLong(src, j, '\'', sglMask)
					} else {
						for uint(j) < uint(n) && strStop[src[j]]&sglMask == 0 {
							j++
						}
					}
					if uint(j) < uint(n) {
						if src[j] == '\'' {
							end = j + 1
							cls = String
							goto emit
						}
						dst2, end2, closed := scanFastQuoted(out[:pos], src, i, j, '\'', lits, hf&pfRawPython != 0)
						if closed {
							out = dst2[:cap(dst2)]
							pos = len(dst2)
							i = end2
							continue
						}
					}
				}
			}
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
	if preprocLine && lineContinues(src) {
		return out[:pos], statePreproc
	}
	return out[:pos], 0
}

// lineJSFast is a dedicated, register-resident single-line scanner for
// JavaScript, TypeScript, and TSX (when in modeJS), using packed uint64
// keyword lookup, single-pass string scanning, and a direct-write buffer.
func lineJSFast(l *Language, p *prepared, dst []Span, src string, st scanState, dels *[]string) ([]Span, scanState) {
	n := len(src)
	jsx := l.hasFlag(lfJSX)
	i := 0
	if st != 0 && st != stateExpr {
		if st.inBlock() && st&stateJSXMask == 0 {
			cls := Comment
			if st.doc() {
				if p.docTag != Plain && strIndexByte(src, '@') >= 0 {
					return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, emitAll)
				}
				cls = Doc
			}
			if k := strIndex(src, "*/"); k >= 0 {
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
			if k := strIndexByte(src, '`'); k >= 0 {
				body := src[:k]
				if strIndexByte(body, '\\') < 0 && !strContains(body, "${") {
					dst = pushSpan(dst, 0, k+1, String)
					i = k + 1
					st = 0
				} else {
					return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, emitAll)
				}
			} else if strIndexByte(src, '\\') < 0 && !strContains(src, "${") {
				if n > 0 {
					dst = pushSpan(dst, 0, n, String)
				}
				return dst, st
			} else {
				return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, emitAll)
			}
		} else {
			return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, emitAll)
		}
	}

	first := 0
	if uint(first) < uint(n) && (src[first] == ' ' || src[first] == '\t') {
		if first+8 <= n && src[first] == ' ' && src[first+4] == ' ' {
			first = skipSpacesLong(src)
		} else {
			first++
			for uint(first) < uint(n) && (src[first] == ' ' || src[first] == '\t') {
				first++
			}
		}
	}
	if i == 0 {
		if uint(first) >= uint(n) || src[first] == '\r' {
			return dst, st & stateExpr
		}
		i = first
	}

	out := dst[:cap(dst)]
	base := dst[:]
	pos := len(base)

	disp := &p.dispatch
	ftab := p.fastTab

	fseed := p.fastSeed

	var braceDepth uint8
	maybeTypeDecl := false
	afterCase := false
	exprKnown := false
	exprVal := scanState(0)
	hasToken := false

	var end int
	var cls Class
	for uint(i) < uint(n) {
		c := src[i]
		switch disp[c] {
		case dispSpace:
			i++
			for uint(i) < uint(n) && (src[i] == ' ' || src[i] == '\t') {
				i++
			}
			continue
		case dispIdent:
			end = i + 1
			for uint(end) < uint(n) && identContTable[src[end]] {
				end++
			}
			ln := end - i
			prevDecl := maybeTypeDecl
			maybeTypeDecl = false
			hasToken = true
			exprKnown = true
			exprVal = 0

			if ln <= 31 && p.wordLenMask[c&63]&wordLenBit(ln) != 0 {
				var isDecl, hit bool
				if ln <= 7 && len(ftab) > 0 {
					var key uint64
					if i >= 0 && i <= n-8 {
						key = loadWord8(src, i) & fastLenMask[ln&7]
					} else {
						key = packWord7(src[i:end])
					}
					cls, isDecl, hit = fastLookupTab(ftab, fseed, key)
				} else if len(p.wordTab) > 0 {
					w := src[i:end]
					h := wordHash(w)
					if p.wordTab[h&uint32(len(p.wordTab)-1)] != 0 {
						cls, isDecl, hit = p.lookupWordProbe(w, h)
					}
				} else {
					cls, isDecl, hit = p.lookupWordSorted(src[i:end])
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
							if ln == 4 && src[i:end] == "case" {
								afterCase = true
							} else if !afterCase && uint(end) < uint(n) && (src[end] == ':' || src[end] == '?' || src[end] == ' ' || src[end] == '\t') {
								if (ln != 7 || src[i:end] != "default" || !isSwitchDefault(src, i, end, first, braceDepth)) && keyFollowsSep(src, end, ':', litJS) {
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
				if uint(end) < uint(n) && src[end] == '(' {
					if c >= 'A' && c <= 'Z' && prevWordIs(src, i, "new") {
						cls = Type
					} else {
						cls = Function
					}
					goto emit
				}
				if c >= 'a' && c <= 'z' {
					if i > 0 && src[i-1] == '.' && (i < 2 || (src[i-2] != '.' && src[i-2] != '?')) {
						if uint(end) >= uint(n) {
							cls = Property
							goto emit
						}
						nb := src[end]
						if nb == ' ' || nb == '\t' {
							k := end + 1
							for uint(k) < uint(n) && (src[k] == ' ' || src[k] == '\t') {
								k++
							}
							if uint(k) >= uint(n) || (src[k] != '(' && src[k] != ':' && src[k] != '=' && src[k] != '`') {
								cls = Property
								goto emit
							}
						} else if nb != '?' && nb != '<' && nb != '[' && nb != '`' && nb != '=' {
							cls = Property
							goto emit
						}
					} else {
						if uint(end) >= uint(n) {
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
						if (nb == ' ' || nb == '\t') && uint(end+1) < uint(n) {
							nb2 := src[end+1]
							if nb2 == '=' {
								k := end + 2
								for uint(k) < uint(n) && (src[k] == ' ' || src[k] == '\t') {
									k++
								}
								if uint(k) >= uint(n) || (src[k] != '(' && src[k] != 'a' && src[k] != 'f' && (!isIdentStart(src[k]) || !strContains(src[k:], "=>"))) {
									if i == first && i > 0 && (end+2 >= n || (src[end+2] != '=' && src[end+2] != '>')) {
										cls = Property
										goto emit
									}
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
						if uint(end) >= uint(n) {
							cls = Type
							goto emit
						}
						nb := src[end]
						if nb == ' ' || nb == '\t' {
							k := end + 1
							for uint(k) < uint(n) && (src[k] == ' ' || src[k] == '\t') {
								k++
							}
							if uint(k) >= uint(n) || (src[k] != '(' && src[k] != ':' && src[k] != '?' && src[k] != '=' && src[k] != '`') {
								cls = Type
								goto emit
							}
						} else if nb != '<' && nb != '[' && nb != '?' && nb != ':' && nb != '=' && nb != '`' {
							cls = Type
							goto emit
						}
					} else if src[i+1] >= 'A' && src[i+1] <= 'Z' && (uint(end) >= uint(n) || (src[end] != ':' && src[end] != '?' && src[end] != '=' && src[end] != '`')) {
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

			cls = l.classify(p, src, i, end, first, braceDepth, true)
			if cls == Plain && uint(end) < uint(n) {
				nb := src[end]
				if nb == '=' || nb == '`' || nb == ' ' || nb == '\t' {
					j := end
					for uint(j) < uint(n) && (src[j] == ' ' || src[j] == '\t') {
						j++
					}
					if uint(j) < uint(n) && (src[j] == '=' || src[j] == '`') && jsFuncDecl(src, end) {
						cls = Function
					}
				}
			}
			if !afterCase && (cls == Plain || cls == Type) && uint(end) < uint(n) && (src[end] == ':' || src[end] == '?' || src[end] == ' ' || src[end] == '\t') && keyFollowsSep(src, end, ':', litJS) {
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
			if c == '.' && uint(i+1) < uint(n) && charClass[src[i+1]]&ccDigit != 0 && dotStartsFloat(src, i) {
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
				return l.lineJSPrepared(p, base, src, 0, st, dels, nil, 0, emitAll)
			}
			end = i + 1
			switch c {
			case '?':
				if uint(end) < uint(n) && src[end] == '?' {
					end++
					if uint(end) < uint(n) && src[end] == '=' {
						end++
					}
				}
			case ':':
				afterCase = false
				if uint(end) < uint(n) && (src[end] == ':' || src[end] == '=') {
					end++
				}
			default:
				for uint(end) < uint(n) && disp[src[end]] == dispOp && src[end] != '?' && src[end] != ':' {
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
			j := i + 1
			if j >= 0 && j <= n-8 {
				j = scanStringStopLong(src, j, '"', smDbl|smBackslash)
			} else {
				for uint(j) < uint(n) && strStop[src[j]]&(smDbl|smBackslash) == 0 {
					j++
				}
			}
			if uint(j) < uint(n) {
				if src[j] == '"' {
					end = j + 1
					cls = String
					if !afterCase && uint(end) < uint(n) && (src[end] == ':' || src[end] == '?' || src[end] == ' ' || src[end] == '\t') && keyFollowsSep(src, end, ':', litJS) {
						cls = Key
					}
					goto emit
				}
				dst2, end2, closed := scanFastQuoted(out[:pos], src, i, j, '"', 0, false)
				if closed {
					out = dst2[:cap(dst2)]
					pos = len(dst2)
					i = end2
					continue
				}
			}
			return l.lineJSPrepared(p, base, src, 0, st, dels, nil, 0, emitAll)

		case dispOther:
			maybeTypeDecl = false
			i++
			continue

		default:
			maybeTypeDecl = false
			if c == '/' {
				if uint(i+1) < uint(n) && src[i+1] == '/' {
					if uint(pos) < uint(len(out)) {
						out[pos] = Span{int32(i), int32(n), Comment}
						dst = out[:pos+1]
					} else {
						dst = appendSpanGrow(out, i, n, Comment)
					}
					if !hasToken {
						return dst, st & stateExpr
					}
					if exprKnown {
						return dst, exprVal
					}
					return dst, exprCarry(src[:i], st)
				}
				if i >= 0 && i <= n-2 && src[i+1] == '*' {
					if isDocBlock(src[i:], "/*", "*/") {
						return l.lineJSPrepared(p, base, src, 0, st, dels, nil, 0, emitAll)
					}
					if k := strIndex(src[i+2:], "*/"); k >= 0 {
						end = i + 2 + k + 2
						cls = Comment
						goto emit
					}
					dst = pushSpan(out[:pos], i, n, Comment)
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
				if uint(i+1) < uint(n) && src[i+1] != '=' && ((exprKnown && exprVal != 0) || (!exprKnown && exprOKAt(src, i, st))) {
					if reEnd, ok := scanRegex(src, i+1); ok {
						hasToken = true
						exprKnown = true
						exprVal = 0
						end = reEnd
						cls = Regex
						goto emit
					}
				}
				hasToken = true
				exprKnown = true
				exprVal = stateExpr
				end = i + 1
				if uint(end) < uint(n) && src[end] == '=' {
					end++
				}
				cls = Operator
				goto emit
			}
			if c == '\'' {
				hasToken = true
				exprKnown = true
				exprVal = 0
				j := i + 1
				if j >= 0 && j <= n-8 {
					j = scanStringStopLong(src, j, '\'', smSgl|smBackslash)
				} else {
					for uint(j) < uint(n) && strStop[src[j]]&(smSgl|smBackslash) == 0 {
						j++
					}
				}
				if uint(j) < uint(n) {
					if src[j] == '\'' {
						end = j + 1
						cls = String
						if !afterCase && uint(end) < uint(n) && (src[end] == ':' || src[end] == '?' || src[end] == ' ' || src[end] == '\t') && keyFollowsSep(src, end, ':', litJS) {
							cls = Key
						}
						goto emit
					}
					dst2, end2, closed := scanFastQuoted(out[:pos], src, i, j, '\'', 0, false)
					if closed {
						out = dst2[:cap(dst2)]
						pos = len(dst2)
						i = end2
						continue
					}
				}
				return l.lineJSPrepared(p, base, src, 0, st, dels, nil, 0, emitAll)
			}
			if c == '`' {
				hasToken = true
				exprKnown = true
				exprVal = 0
				if dst2, end2, closed, ok := scanFastInterp(l, p, out[:pos], src, i, i+1, '`', true); ok {
					if !closed {
						return dst2, stringState(int(p.quoteTick)-1, false)
					}
					out = dst2[:cap(dst2)]
					pos = len(dst2)
					i = end2
					continue
				}
				return l.lineJSPrepared(p, base, src, 0, st, dels, nil, 0, emitAll)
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
				for uint(end) < uint(n) && (src[end] == '<' || (disp[src[end]] == dispOp && src[end] != '?' && src[end] != ':')) {
					end++
				}
				cls = Operator
				goto emit
			}
			return l.lineJSPrepared(p, base, src, 0, st, dels, nil, 0, emitAll)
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

	if !hasToken {
		return out[:pos], st & stateExpr
	}
	if exprKnown {
		return out[:pos], exprVal
	}
	return out[:pos], exprCarry(src, st)
}

// lineJSONFast scans JSON and JSONC lines using single-pass string scanning
// and a direct-write output buffer.
func lineJSONFast(l *Language, p *prepared, dst []Span, src string, st scanState, dels *[]string) ([]Span, scanState) {
	if st != 0 {
		return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, emitAll)
	}
	n := len(src)
	neutralPunct := p.has(pfNeutralPunct)
	out := dst[:cap(dst)]
	base := dst[:]
	pos := len(base)
	i := 0
	if uint(i) < uint(n) && (src[i] == ' ' || src[i] == '\t') {
		if i >= 0 && i <= n-8 && src[i] == ' ' && src[i+4] == ' ' {
			i = skipSpacesLong(src)
		} else {
			i++
			for uint(i) < uint(n) && (src[i] == ' ' || src[i] == '\t') {
				i++
			}
		}
	}
	var end int
	var cls Class
	for uint(i) < uint(n) {
		c := src[i]
		switch c {
		case ' ', '\t', '\r':
			i++
			for uint(i) < uint(n) && (src[i] == ' ' || src[i] == '\t') {
				i++
			}
			continue
		case '"':
			j := i + 1
			if j >= 0 && j <= n-8 {
				j = scanStringStopLong(src, j, '"', smDbl|smBackslash)
			} else {
				for uint(j) < uint(n) && strStop[src[j]]&(smDbl|smBackslash) == 0 {
					j++
				}
			}
			if uint(j) >= uint(n) || src[j] != '"' {
				return l.lineJSPrepared(p, base, src, 0, 0, dels, nil, 0, emitAll)
			}
			end = j + 1
			k := end
			for uint(k) < uint(n) && (src[k] == ' ' || src[k] == '\t') {
				k++
			}
			cls = String
			if uint(k) < uint(n) && src[k] == ':' {
				cls = Key
			}
		case '{', '}', '[', ']', ',':
			if neutralPunct {
				i++
				continue
			}
			end = i + 1
			cls = Punct
		case ':', '-':
			if neutralPunct {
				i++
				continue
			}
			end = i + 1
			cls = Operator
		case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			end = i + 1
			for uint(end) < uint(n) && (isDigit(src[end]) || src[end] == '.' || src[end] == 'e' || src[end] == 'E' || src[end] == '+' || src[end] == '-') {
				end++
			}
			cls = Number
		case 't':
			if i >= 0 && i <= n-4 && src[i:i+4] == "true" && (uint(i+4) >= uint(n) || !identContTable[src[i+4]]) {
				end = i + 4
				cls = Boolean
				break
			}
			for uint(i) < uint(n) && identContTable[src[i]] {
				i++
			}
			continue
		case 'f':
			if i >= 0 && i <= n-5 && src[i:i+5] == "false" && (uint(i+5) >= uint(n) || !identContTable[src[i+5]]) {
				end = i + 5
				cls = Boolean
				break
			}
			for uint(i) < uint(n) && identContTable[src[i]] {
				i++
			}
			continue
		case 'n':
			if i >= 0 && i <= n-4 && src[i:i+4] == "null" && (uint(i+4) >= uint(n) || !identContTable[src[i+4]]) {
				end = i + 4
				cls = Constant
				break
			}
			for uint(i) < uint(n) && identContTable[src[i]] {
				i++
			}
			continue
		case '/':
			if uint(i+1) < uint(n) && src[i+1] == '/' {
				if uint(pos) < uint(len(out)) {
					out[pos] = Span{int32(i), int32(n), Comment}
					return out[:pos+1], 0
				}
				return appendSpanGrow(out, i, n, Comment), 0
			}
			if i >= 0 && i <= n-2 && src[i+1] == '*' {
				if k := strIndex(src[i+2:], "*/"); k >= 0 {
					end = i + 2 + k + 2
					cls = Comment
					break
				}
				return pushSpan(out[:pos], i, n, Comment), stateBlock
			}
			if neutralPunct {
				i++
				continue
			}
			end = i + 1
			cls = Operator
		default:
			if isIdentStart(c) {
				i++
				for uint(i) < uint(n) && identContTable[src[i]] {
					i++
				}
				continue
			}
			if isOp(c) {
				if neutralPunct {
					i++
					continue
				}
				end = i + 1
				cls = Operator
				break
			}
			if isPunct(c) {
				if neutralPunct {
					i++
					continue
				}
				end = i + 1
				cls = Punct
				break
			}
			i++
			continue
		}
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

// lineYAMLFast scans YAML lines directly using single-pass string scanning
// and a direct-write output buffer.
func lineYAMLFast(l *Language, p *prepared, dst []Span, src string, st scanState, dels *[]string) ([]Span, scanState) {
	n := len(src)
	if st != 0 {
		if st.inBlockScalar() {
			first := 0
			if uint(first) < uint(n) && (src[first] == ' ' || src[first] == '\t') {
				if first+8 <= n && src[first] == ' ' && src[first+4] == ' ' {
					first = skipSpacesLong(src)
				} else {
					first++
					for uint(first) < uint(n) && (src[first] == ' ' || src[first] == '\t') {
						first++
					}
				}
			}
			if uint(first) >= uint(n) || src[first] == '\r' {
				return dst, st
			}
			if first >= st.indent() {
				return pushSpan(dst, first, n, String), st
			}
		} else {
			return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, emitAll)
		}
	}
	first := 0
	if uint(first) < uint(n) && (src[first] == ' ' || src[first] == '\t') {
		if first+8 <= n && src[first] == ' ' && src[first+4] == ' ' {
			first = skipSpacesLong(src)
		} else {
			first++
			for uint(first) < uint(n) && (src[first] == ' ' || src[first] == '\t') {
				first++
			}
		}
	}
	if uint(first) >= uint(n) || src[first] == '\r' {
		return dst, 0
	}
	out := dst[:cap(dst)]
	base := dst[:]
	pos := len(base)
	i := first
	c0 := src[i]
	if c0 == '#' {
		if uint(pos) < uint(len(out)) {
			out[pos] = Span{int32(i), int32(n), Comment}
			return out[:pos+1], 0
		}
		return append(out[:pos], Span{int32(i), int32(n), Comment}), 0
	}
	if i >= 0 && i <= n-3 && ((c0 == '-' && src[i:i+3] == "---") || (c0 == '.' && src[i:i+3] == "...")) &&
		(uint(i+3) >= uint(n) || isSpaceByte(src[i+3]) || src[i+3] == '\r') {
		if uint(pos) < uint(len(out)) {
			out[pos] = Span{int32(i), int32(i + 3), Punct}
			pos++
		} else {
			dst = appendSpanGrow(out[:pos], i, i+3, Punct)
			out = dst[:cap(dst)]
			pos = len(dst)
		}
		i += 3
	}
	var end int
	var cls Class
	for uint(i) < uint(n) {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		switch c {
		case '#':
			if i <= first || isSpaceByte(src[i-1]) {
				if uint(pos) < uint(len(out)) {
					out[pos] = Span{int32(i), int32(n), Comment}
					return out[:pos+1], 0
				}
				return appendSpanGrow(out, i, n, Comment), 0
			}
			i++
			continue
		case '"':
			j := i + 1
			if j >= 0 && j <= n-8 {
				j = scanStringStopLong(src, j, '"', smDbl|smBackslash)
			} else {
				for uint(j) < uint(n) && strStop[src[j]]&(smDbl|smBackslash) == 0 {
					j++
				}
			}
			if uint(j) >= uint(n) || src[j] != '"' {
				return l.lineJSPrepared(p, base, src, 0, 0, dels, nil, 0, emitAll)
			}
			end = j + 1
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
			j := i + 1
			for uint(j) < uint(n) && src[j] != '\'' {
				j++
			}
			if uint(j) >= uint(n) || (j+1 < n && src[j+1] == '\'') {
				return l.lineJSPrepared(p, base, src, 0, 0, dels, nil, 0, emitAll)
			}
			end = j + 1
			cls = String
			if keyFollowsYAML(src, end) {
				cls = Key
			}
		case '|', '>':
			if afterYAMLValueStart(src, i) {
				return l.lineJSPrepared(p, base, src, 0, 0, dels, nil, 0, emitAll)
			}
			end = i + 1
			cls = Operator
		case '&', '*':
			if uint(i+1) < uint(n) && isIdentStart(src[i+1]) {
				end = i + 2
				for uint(end) < uint(n) && (identContTable[src[end]] || src[end] == '-') {
					end++
				}
				cls = Tag
				break
			}
			end = i + 1
			cls = Operator
		case '!':
			if uint(i+1) < uint(n) && !isSpaceByte(src[i+1]) && src[i+1] != '\r' {
				end = i + 1
				for uint(end) < uint(n) && !isSpaceByte(src[end]) && src[end] != ',' && src[end] != ']' && src[end] != '}' && src[end] != '\r' {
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
			for uint(end) < uint(n) && isOp(src[end]) && src[end] != '#' && src[end] != '&' && src[end] != '*' && src[end] != '!' && src[end] != '|' && src[end] != '>' {
				end++
			}
			cls = Operator
		case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			end = scanFastNum(src, i, litYAML, false)
			cls = Number
		default:
			if isIdentStart(c) {
				end = i + 1
				for uint(end) < uint(n) && (identContTable[src[end]] || src[end] == '-') {
					end++
				}
				cls = String
				if uint(end) < uint(n) && src[end] == ':' && (uint(end+1) >= uint(n) || src[end+1] == ' ' || src[end+1] == '\t' || src[end+1] == '\r') {
					cls = Key
				} else if uint(end) < uint(n) && (src[end] == ':' || src[end] == ' ' || src[end] == '\t') && keyFollowsYAML(src, end) {
					cls = Key
				} else if uint(end) < uint(n) && yamlScalarCont(src, end) {
					end = scanYAMLScalarTail(src, end)
				} else {
					switch end - i {
					case 2:
						w := src[i:end]
						if w == "on" || w == "no" {
							cls = Constant
						}
					case 3:
						w := src[i:end]
						if w == "yes" || w == "off" {
							cls = Constant
						}
					case 4:
						switch w := src[i:end]; w {
						case "true", "True", "TRUE":
							cls = Boolean
						case "null":
							cls = Constant
						}
					case 5:
						w := src[i:end]
						if w == "false" || w == "False" || w == "FALSE" {
							cls = Boolean
						}
					}
				}
				break
			}
			if c == '.' && uint(i+1) < uint(n) && (src[i+1] == '/' || src[i+1] == '.') {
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

// lineTOMLFast scans TOML and INI-family lines directly using single-pass
// string scanning and a direct-write output buffer.
func lineTOMLFast(l *Language, p *prepared, dst []Span, src string, st scanState, dels *[]string) ([]Span, scanState) {
	if st != 0 {
		return l.lineJSPrepared(p, dst, src, 0, st, dels, nil, 0, emitAll)
	}
	n := len(src)
	i := 0
	for uint(i) < uint(n) && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	if uint(i) >= uint(n) || src[i] == '\r' {
		return dst, 0
	}
	semiCmt := p.lcFirst.has(';')
	if src[i] == '#' || (semiCmt && src[i] == ';') {
		if len(dst) < cap(dst) {
			out := dst[:len(dst)+1]
			out[len(dst)] = Span{int32(i), int32(n), Comment}
			return out, 0
		}
		return appendSpanGrow(dst, i, n, Comment), 0
	}
	out := dst[:cap(dst)]
	base := dst[:]
	pos := len(base)
	if src[i] == '[' {
		openEnd := i + 1
		dbl := uint(openEnd) < uint(n) && src[openEnd] == '['
		if dbl {
			openEnd++
		}
		closeAt := openEnd
		hasQuote := false
		for uint(closeAt) < uint(n) {
			b := src[closeAt]
			if b == ']' {
				break
			}
			if b == '"' || b == '\'' {
				hasQuote = true
				break
			}
			closeAt++
		}
		if !hasQuote && uint(closeAt) < uint(n) {
			closeEnd := closeAt + 1
			ok := !dbl || (uint(closeEnd) < uint(n) && src[closeEnd] == ']')
			if dbl && ok {
				closeEnd++
			}
			if ok {
				rest := closeEnd
				for uint(rest) < uint(n) && (src[rest] == ' ' || src[rest] == '\t' || src[rest] == '\r') {
					rest++
				}
				if uint(rest) >= uint(n) || src[rest] == '#' || (semiCmt && src[rest] == ';') {
					dst2 := emitSpan(out[:pos], i, openEnd, Punct)
					secCls := Key
					if l == gitconfigLang {
						secCls = Tag
					}
					for k := openEnd; k < closeAt; {
						if src[k] == ' ' || src[k] == '\t' {
							k++
							continue
						}
						if src[k] == '.' {
							dst2 = emitSpan(dst2, k, k+1, Punct)
							k++
							continue
						}
						s0 := k
						for k < closeAt && src[k] != '.' && src[k] != ' ' && src[k] != '\t' {
							k++
						}
						dst2 = emitSpan(dst2, s0, k, secCls)
					}
					dst2 = emitSpan(dst2, closeAt, closeEnd, Punct)
					if rest < n {
						dst2 = emitSpan(dst2, rest, n, Comment)
					}
					return dst2, 0
				}
			}
		}
		dst2 := out[:pos]
		if end, ok := scanTOMLSection(&dst2, src, i); ok {
			out = dst2[:cap(dst2)]
			pos = len(dst2)
			i = end
		}
	}
	var end int
	var cls Class
	for uint(i) < uint(n) {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		switch c {
		case '#':
			if uint(pos) < uint(len(out)) {
				out[pos] = Span{int32(i), int32(n), Comment}
				return out[:pos+1], 0
			}
			return appendSpanGrow(out, i, n, Comment), 0
		case ';':
			if semiCmt {
				if uint(pos) < uint(len(out)) {
					out[pos] = Span{int32(i), int32(n), Comment}
					return out[:pos+1], 0
				}
				return appendSpanGrow(out, i, n, Comment), 0
			}
			end = i + 1
			cls = Punct
		case '"', '\'':
			if i >= 0 && i <= n-3 && src[i+1] == c && src[i+2] == c {
				return l.lineJSPrepared(p, base, src, 0, 0, dels, nil, 0, emitAll)
			}
			j := i + 1
			if c == '"' {
				if j >= 0 && j <= n-8 {
					j = scanStringStopLong(src, j, '"', smDbl|smBackslash)
				} else {
					for uint(j) < uint(n) && strStop[src[j]]&(smDbl|smBackslash) == 0 {
						j++
					}
				}
			} else {
				for uint(j) < uint(n) && src[j] != '\'' {
					j++
				}
			}
			if uint(j) >= uint(n) || src[j] != c {
				return l.lineJSPrepared(p, base, src, 0, 0, dels, nil, 0, emitAll)
			}
			end = j + 1
			cls = String
			k := end
			for uint(k) < uint(n) && (src[k] == ' ' || src[k] == '\t') {
				k++
			}
			if uint(k) < uint(n) && src[k] == '=' && (k+1 >= n || src[k+1] != '=') {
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
				for uint(end) < uint(n) && (identContTable[src[end]] || src[end] == '-') {
					end++
				}
				j := end
				for uint(j) < uint(n) && (src[j] == ' ' || src[j] == '\t') {
					j++
				}
				if uint(j) < uint(n) && src[j] == '=' && (j+1 >= n || src[j+1] != '=') {
					cls = Key
					break
				}
				ln := end - i
				if (c == 't' && ln == 4 && src[i:end] == "true") || (c == 'f' && ln == 5 && src[i:end] == "false") {
					cls = Boolean
					break
				}
				if semiCmt && ln <= 5 && p.wordLenMask[c&63]&wordLenBit(ln) != 0 {
					if c2, ok := p.lookupWord(src[i:end]); ok {
						cls = c2
						break
					}
				}
				if l == gitconfigLang {
					vEnd := end
					for uint(vEnd) < uint(n) && src[vEnd] != '#' && src[vEnd] != ';' && src[vEnd] != '\r' {
						vEnd++
					}
					for vEnd > end && (src[vEnd-1] == ' ' || src[vEnd-1] == '\t') {
						vEnd--
					}
					end = vEnd
					cls = String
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

// lineShellFast scans POSIX/Bash/Fish shell lines directly using packed uint64
// keyword lookup, single-pass string scanning, and a direct-write buffer.
func lineShellFast(l *Language, p *prepared, dst []Span, src string, st scanState, dels *[]string, hds **heredocSet) ([]Span, scanState) {
	if st != 0 {
		return l.scanLine(dst, src, st, dels, hds, emitAll)
	}
	n := len(src)
	first := 0
	for uint(first) < uint(n) && (src[first] == ' ' || src[first] == '\t') {
		first++
	}
	if uint(first) >= uint(n) || src[first] == '\r' {
		return dst, 0
	}
	if src[first] == '#' {
		if len(dst) < cap(dst) {
			out := dst[:len(dst)+1]
			out[len(dst)] = Span{int32(first), int32(n), Comment}
			return out, 0
		}
		return appendSpanGrow(dst, first, n, Comment), 0
	}
	out := dst[:cap(dst)]
	base := dst[:]
	pos := len(base)
	var retSt scanState
	shell := l == shellLang
	shellCmd := shell
	shellWantIn := false
	shellFuncName := false
	shellCond := false
	ftab := p.fastTab

	fseed := p.fastSeed
	i := first
	var end int
	var cls Class
	for uint(i) < uint(n) {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if shell {
			if c == '[' && uint(i+1) < uint(n) && src[i+1] == '[' {
				end = i + 2
				cls = Keyword
				shellCond = true
				shellCmd = false
				goto shellEmit
			}
			if c == ']' && shellCond && uint(i+1) < uint(n) && src[i+1] == ']' {
				end = i + 2
				cls = Keyword
				shellCond = false
				shellCmd = false
				goto shellEmit
			}
			if shellCond && c == '-' && uint(i+1) < uint(n) && isASCIILetter(src[i+1]) {
				end = i + 2
				for uint(end) < uint(n) && identContTable[src[end]] {
					end++
				}
				cls = Operator
				goto shellEmit
			}
			if !shellCond && (c == '<' || c == '>') && uint(i+1) < uint(n) && src[i+1] == '(' {
				end = i + 2
				cls = Punct
				shellCmd = true
				goto shellEmit
			}
		}
		switch c {
		case '#':
			if i <= first || isSpaceByte(src[i-1]) || src[i-1] == ';' || src[i-1] == '|' || src[i-1] == '&' {
				if uint(pos) < uint(len(out)) {
					out[pos] = Span{int32(i), int32(n), Comment}
					return out[:pos+1], retSt
				}
				return appendSpanGrow(out, i, n, Comment), retSt
			}
			i++
			continue
		case '\'':
			j := i + 1
			for uint(j) < uint(n) && src[j] != '\'' {
				j++
			}
			if uint(j) >= uint(n) {
				return l.scanLine(base, src, 0, dels, hds, emitAll)
			}
			end = j + 1
			cls = String
		case '"':
			j := i + 1
			for uint(j) < uint(n) && strStop[src[j]]&(smDbl|smBackslash|smDollar) == 0 {
				j++
			}
			if uint(j) >= uint(n) || src[j] != '"' {
				return l.scanLine(base, src, 0, dels, hds, emitAll)
			}
			end = j + 1
			cls = String
		case '$':
			if uint(i+1) < uint(n) {
				nc := src[i+1]
				if nc == '{' || nc == '\'' || nc == '(' {
					return l.scanLine(base, src, 0, dels, hds, emitAll)
				}
				if end = scanVar(src, i, false); end > 0 {
					cls = Constant
					break
				}
			}
			i++
			continue
		case '<':
			if uint(i+1) < uint(n) && src[i+1] == '<' && p.hd == hdShell {
				if word, fl, opEnd, strStart, strEnd, ok := parseHeredoc(hdShell, src, i); ok && hds != nil {
					if *hds == nil {
						*hds = new(heredocSet)
					}
					if slot := (*hds).open(word, fl); slot >= 0 {
						dst2 := pushSpan(out[:pos], i, opEnd, Operator)
						dst2 = pushSpan(dst2, strStart, strEnd, String)
						out = dst2[:cap(dst2)]
						pos = len(dst2)
						retSt |= stateHeredoc
						i = strEnd
						continue
					}
				}
			}
			end = i + 1
			for uint(end) < uint(n) && isOp(src[end]) {
				end++
			}
			cls = Operator
		case '\\':
			if uint(i+1) < uint(n) && src[i+1] != '\r' && src[i+1] != '\n' {
				next := src[i+1]
				if next >= 128 {
					return l.scanLine(base, src, 0, dels, hds, emitAll)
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
				for uint(end) < uint(n) && identContTable[src[end]] {
					end++
				}
				ln := end - i
				cls = Plain
				if shell {
					w := src[i:end]
					if uint(end) < uint(n) && src[end] == '=' && (end+1 >= n || src[end+1] != '=') &&
						(i <= first || isSpaceByte(src[i-1]) || src[i-1] == ';' || src[i-1] == '&' || src[i-1] == '|' || src[i-1] == '(' || src[i-1] == '{') {
						cls = Key
						shellCmd = false
					} else if shellFuncName {
						shellFuncName = false
						shellCmd = false
						cls = Function
					} else if shellCond {
						cls = Plain
					} else if shellCmd {
						cls = Plain
						if c2, ok := p.lookupWord(w); ok && c2 != ctxSentinel {
							cls = c2
						} else if uint(end) < uint(n) && src[end] == '(' {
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
					} else if shellWantIn && w == "in" {
						shellWantIn = false
						cls = Keyword
					}
					if cls != Plain {
						goto shellEmit
					}
					i = end
					continue
				}
				if ln <= 31 && p.wordLenMask[c&63]&wordLenBit(ln) != 0 {
					if ln <= 7 && len(ftab) > 0 {
						var key uint64
						if i >= 0 && i <= n-8 {
							key = loadWord8(src, i) & fastLenMask[ln&7]
						} else {
							key = packWord7(src[i:end])
						}
						cls, _, _ = fastLookupTab(ftab, fseed, key)
					} else if len(p.wordTab) > 0 {
						w := src[i:end]
						cls, _, _ = p.lookupWordProbe(w, wordHash(w))
					} else {
						cls, _, _ = p.lookupWordSorted(src[i:end])
					}
					if cls == ctxSentinel {
						cls = Plain
					}
				}
				if cls == Plain && uint(end) < uint(n) {
					if src[end] == '=' && (end+1 >= n || src[end+1] != '=') &&
						(i <= first || isSpaceByte(src[i-1]) || src[i-1] == ';' || src[i-1] == '&' || src[i-1] == '|') {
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
				for uint(end) < uint(n) && charClass[src[end]]&ccOp != 0 {
					end++
				}
				cls = Operator
				break
			}
			i++
			continue
		}
	shellEmit:
		if uint(pos) < uint(len(out)) {
			out[pos] = Span{int32(i), int32(end), cls}
			pos++
		} else {
			dst = appendSpanGrow(out, i, end, cls)
			out = dst[:cap(dst)]
			pos = len(dst)
		}
		if shell {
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
		i = end
	}
	return out[:pos], retSt
}

// lineMarkdownFast scans non-fenced Markdown lines without entering the embed
// host scanner, using 8-byte SWAR / 32-byte SIMD prose skipping and a
// direct-write output buffer.
func lineMarkdownFast(dst []Span, src string) []Span {
	n := len(src)
	first := 0
	for uint(first) < uint(n) && (src[first] == ' ' || src[first] == '\t') {
		first++
	}
	if uint(first) >= uint(n) || src[first] == '\r' {
		return dst
	}
	if src[first] == '#' {
		mEnd := first
		for uint(mEnd) < uint(n) && src[mEnd] == '#' {
			mEnd++
		}
		tStart := mEnd
		for uint(tStart) < uint(n) && (src[tStart] == ' ' || src[tStart] == '\t') {
			tStart++
		}
		if len(dst)+2 <= cap(dst) {
			pos := len(dst)
			out := dst[:len(dst)+2]
			out[pos] = Span{int32(first), int32(mEnd), Punct}
			pos++
			if tStart < n {
				out[pos] = Span{int32(tStart), int32(n), Heading}
				pos++
			}
			return out[:pos]
		}
		dst = appendSpanGrow(dst, first, mEnd, Punct)
		if tStart < n {
			dst = appendSpanGrow(dst, tStart, n, Heading)
		}
		return dst
	}
	out := dst[:cap(dst)]
	pos := len(dst)
	i := first
	if c0 := src[i]; c0 == '>' || ((c0 == '-' || c0 == '+' || c0 == '*') && i+1 < n && isSpaceByte(src[i+1])) {
		if uint(pos) < uint(len(out)) {
			out[pos] = Span{int32(i), int32(i + 1), Operator}
			pos++
		} else {
			dst = appendSpanGrow(out[:pos], i, i+1, Operator)
			out = dst[:cap(dst)]
			pos = len(dst)
		}
		i++
	}
	var end int
	var cls Class
	for uint(i) < uint(n) {
		if i >= 0 && i <= n-8 {
			i = skipMDPlainLong(src, i)
		} else {
			for uint(i) < uint(n) && mdPlain[src[i]] {
				i++
			}
		}
		if uint(i) >= uint(n) {
			break
		}
		switch src[i] {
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
	return out[:pos]
}

// isGoFieldTypeStart reports whether the lowercase identifier at src[k:] starts
// a Go type expression in a struct field declaration (e.g. `Name string`,
// `Value int32`, `Items map[string]int`, `Ctx context.Context`).
func isGoFieldTypeStart(src string, k int) bool {
	n := len(src)
	end := k + 1
	for uint(end) < uint(n) && identContTable[src[end]] {
		end++
	}
	if uint(end) < uint(n) && src[end] == '.' && end+1 < n && src[end+1] >= 'A' && src[end+1] <= 'Z' {
		return true
	}
	switch src[k:end] {
	case "any", "bool", "byte", "chan", "comparable", "complex64", "complex128",
		"error", "float32", "float64", "func", "int", "int8", "int16", "int32",
		"int64", "interface", "map", "rune", "string", "struct", "uint", "uint8",
		"uint16", "uint32", "uint64", "uintptr":
		return true
	}
	return false
}
