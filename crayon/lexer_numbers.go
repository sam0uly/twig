package crayon

// scanNumber scans a numeric literal: decimal, hexadecimal, binary, octal, or
// a float with a fraction and an exponent. lits adds language-specific endings
// (Erlang bases, Verilog sizes, C++14 digit separators, CSS units), and
// numSuffix absorbs standard type suffixes (u64, f32, ULL, n, i, j).
func scanNumber(src string, i int, lits literalFlags, numSuffix bool) int {
	n := len(src)
	j := scanNumBody(src, i, lits)
	if lits&litBase != 0 && j < n && src[j] == '#' {
		// erlang's base literal, 16#FF and 2#1010: the digits after the
		// hash are the number's whatever base they spell, so the hash
		// does not end it.
		if k := j + 1; k < n && (isDigit(src[k]) || isASCIILetter(src[k])) {
			k++
			for k < n && (isDigit(src[k]) || isASCIILetter(src[k]) || src[k] == '_') {
				k++
			}
			return k
		}
	}
	if lits&litSized != 0 && j < n && src[j] == '\'' {
		// verilog's sized literal: 8'hFF, 4'b1010.
		if k := scanSized(src, j); k > j {
			return k
		}
	}
	if lits&litCSS != 0 && j < n {
		if src[j] == '%' {
			return j + 1
		}
		if isASCIILetter(src[j]) {
			return scanCSSUnit(src, j)
		}
	}
	if numSuffix && j < n && isASCIILetter(src[j]) {
		j = scanNumSuffix(src, j)
	}
	return j
}

const (
	cssUnits = " px rem em ex ch lh rlh vh vw vmin vmax svh svw lvh lvw dvh dvw " +
		"vi vb cqw cqh cqi cqb cqmin cqmax cm mm in pt pc q s ms fr deg rad grad turn " +
		"hz khz dpi dpcm dppx x "
	numSuffixExact = " u8 u16 u32 u64 u128 usize i8 i16 i32 i64 i128 isize f32 f64 n i r "
	numSuffixFold  = " u l ll ul lu ull llu f d m z uz zu j "
)

// cssUnitEnd returns the end of a CSS unit immediately following a number that
// ends at j, including a bare '%' percentage sign, or j when no unit follows.
func cssUnitEnd(src string, j int) int {
	if j >= len(src) {
		return j
	}
	if src[j] == '%' {
		return j + 1
	}
	if isASCIILetter(src[j]) {
		return scanCSSUnit(src, j)
	}
	return j
}

// scanCSSUnit absorbs a standard CSS unit suffix (px, rem, em, vh, vw, ms, s,
// deg, fr, ch, etc.) case-insensitively immediately following a numeric literal.
func scanCSSUnit(src string, j int) int {
	k := j
	for k < len(src) && isASCIILetter(src[k]) {
		k++
	}
	if k < len(src) && isIdentCont(src[k]) {
		return j
	}
	uLen := k - j
	if uLen == 0 || uLen > 8 {
		return j
	}
	var buf [8]byte
	for idx := range uLen {
		buf[idx] = lowerASCII(src[j+idx])
	}
	if wordInList(cssUnits, string(buf[:uLen])) {
		return k
	}
	return j
}

// scanNumSuffix absorbs a trailing numeric type suffix starting at src[j] if
// the full identifier matches a standard suffix (Rust i8..i128/u8..u128/f32/f64,
// C/C++/Java/C# u/l/ll/ul/ull/f/d/m/z/uz in any case, JS n, Go/Python/Ruby i/j/r).
func scanNumSuffix(src string, j int) int {
	k := j
	for k < len(src) && isIdentCont(src[k]) {
		k++
	}
	sLen := k - j
	if sLen == 0 || sLen > 8 {
		return j
	}
	if wordInList(numSuffixExact, src[j:k]) {
		return k
	}
	var buf [8]byte
	for idx := range sLen {
		buf[idx] = lowerASCII(src[j+idx])
	}
	if wordInList(numSuffixFold, string(buf[:sLen])) {
		return k
	}
	return j
}

// scanNumBody scans the forms the C family shares: a decimal or based integer,
// or a float with a fraction and an exponent. A hex float carries its own p
// exponent, such as Go 0x1p-2 and 0x1.fp+3. When litDigitQuote is set,
// C++14 single-quote digit separators (1'000'000) are absorbed.
func scanNumBody(src string, i int, lits literalFlags) int {
	n := len(src)
	dq := lits&litDigitQuote != 0
	if src[i] == '0' && i+1 < n {
		switch src[i+1] {
		case 'x', 'X':
			j := i + 2
			for j < n {
				if isHex(src[j]) || src[j] == '_' {
					j++
				} else if dq && src[j] == '\'' && j+1 < n && isHex(src[j+1]) {
					j += 2
				} else {
					break
				}
			}
			if j < n && src[j] == '.' && j+1 < n && isHex(src[j+1]) {
				j++
				for j < n {
					if isHex(src[j]) || src[j] == '_' {
						j++
					} else if dq && src[j] == '\'' && j+1 < n && isHex(src[j+1]) {
						j += 2
					} else {
						break
					}
				}
			}
			if j < n && (src[j] == 'p' || src[j] == 'P') {
				k := j + 1
				if k < n && (src[k] == '+' || src[k] == '-') {
					k++
				}
				if k < n && isDigit(src[k]) {
					for k < n {
						if isDigit(src[k]) || src[k] == '_' {
							k++
						} else if dq && src[k] == '\'' && k+1 < n && isDigit(src[k+1]) {
							k += 2
						} else {
							break
						}
					}
					j = k
				}
			}
			return j
		case 'b', 'B':
			j := i + 2
			for j < n {
				if src[j] == '0' || src[j] == '1' || src[j] == '_' {
					j++
				} else if dq && src[j] == '\'' && j+1 < n && (src[j+1] == '0' || src[j+1] == '1') {
					j += 2
				} else {
					break
				}
			}
			return j
		case 'o', 'O':
			j := i + 2
			for j < n {
				if (src[j] >= '0' && src[j] <= '7') || src[j] == '_' {
					j++
				} else if dq && src[j] == '\'' && j+1 < n && src[j+1] >= '0' && src[j+1] <= '7' {
					j += 2
				} else {
					break
				}
			}
			return j
		}
	}
	j := i
	for j < n {
		if isDigit(src[j]) || src[j] == '_' {
			j++
		} else if dq && src[j] == '\'' && j+1 < n && isDigit(src[j+1]) {
			j += 2
		} else {
			break
		}
	}
	if j < n && src[j] == '.' && j+1 < n && isDigit(src[j+1]) {
		j++
		for j < n {
			if isDigit(src[j]) || src[j] == '_' {
				j++
			} else if dq && src[j] == '\'' && j+1 < n && isDigit(src[j+1]) {
				j += 2
			} else {
				break
			}
		}
	}
	if j < n && (src[j] == 'e' || src[j] == 'E') {
		k := j + 1
		if k < n && (src[k] == '+' || src[k] == '-') {
			k++
		}
		if k < n && isDigit(src[k]) {
			for k < n {
				if isDigit(src[k]) || src[k] == '_' {
					k++
				} else if dq && src[k] == '\'' && k+1 < n && isDigit(src[k+1]) {
					k += 2
				} else {
					break
				}
			}
			j = k
		}
	}
	return j
}

// scanSized scans verilog's sized literal from the quote in 8'hFF and 4'b1010,
// and the unbased form, '1 or 'z. It reports the end, or zero when the quote
// opens no literal, so an apostrophe in Verilog text still reads as one.
func scanSized(src string, i int) int {
	n := len(src)
	j := i + 1
	if j >= n {
		return 0
	}
	switch src[j] {
	case '0', '1', 'x', 'X', 'z', 'Z':
		return j + 1
	}
	if src[j] == 's' || src[j] == 'S' {
		j++
	}
	if j >= n {
		return 0
	}
	switch src[j] {
	case 'b', 'B', 'o', 'O', 'd', 'D', 'h', 'H':
	default:
		return 0
	}
	j++
	k := j
	for k < n && (isHex(src[k]) || src[k] == '_' || src[k] == 'x' || src[k] == 'X' ||
		src[k] == 'z' || src[k] == 'Z' || src[k] == '?') {
		k++
	}
	if k == j {
		// No digits: "'h" in prose is not a literal.
		return 0
	}
	return k
}

// scanChar scans the character literal at src[i] ('x', '\n', '\x1b', '\u{1F600}'):
// one rune or one full escape sequence between quotes. It reports the end, or
// zero when the quote closes none, keeping foldl', Rust lifetimes ('a), and
// Template Haskell 'Name untouched.
func scanChar(src string, i int) int {
	n := len(src)
	j := i + 1
	if j >= n {
		return 0
	}
	if src[j] == '\\' {
		j += escapeLen(src, j, n, '\\')
	} else {
		w := decodeRuneWidth(src[j:])
		j += w
	}
	if j >= n || src[j] != '\'' {
		return 0
	}
	return j + 1
}

// scanDollarLit scans erlang's character literal at the $ in $a, $\n, $\x1b,
// and $\123. It reports the end, or zero when the dollar stands alone.
func scanDollarLit(src string, i int) int {
	n := len(src)
	j := i + 1
	if j >= n {
		return 0
	}
	if src[j] == '\\' {
		if j+1 >= n {
			return 0
		}
		return j + escapeLen(src, j, n, '\\')
	}
	w := decodeRuneWidth(src[j:])
	return j + w
}

// scanVar scans the variable at the $ in src[i]: a name (hyphenated when hyphen
// is set, for SCSS `$primary-color`), or one of the special parameters a shell
// and awk spell with a sigil and a punctuation byte ($1, $?, $#).
func scanVar(src string, i int, hyphen bool) int {
	if i+1 >= len(src) {
		return 0
	}
	c := src[i+1]
	if isIdentStart(c) {
		return scanIdent(src, i+1, hyphen, 0)
	}
	if isDigit(c) {
		return i + 2
	}
	switch c {
	case '#', '?', '@', '*', '$', '!', '-':
		return i + 2
	}
	return 0
}
