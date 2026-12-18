package crayon

import (
	"math/bits"
	"strings"
	"unicode/utf8"
)

// Thin noinline wrappers around hot strings helpers. The compiler inlines the
// stdlib bodies at every call site, which duplicates their tight loops across
// the scanner; routing through one shared body keeps the binary small.
//
//go:noinline
func strIndexByte(s string, c byte) int { return strings.IndexByte(s, c) }

//go:noinline
func strHasPrefix(s, prefix string) bool { return strings.HasPrefix(s, prefix) }

//go:noinline
func strIndex(s, substr string) int { return strings.Index(s, substr) }

//go:noinline
func strContains(s, substr string) bool { return strings.Contains(s, substr) }

// decodeRuneWidth returns the byte width of the first UTF-8 rune in s, or 0 if
// s is empty. All call sites only need the width, so one shared out-of-line
// body replaces the inlined decoder at each one.
//
//go:noinline
func decodeRuneWidth(s string) int {
	_, w := utf8.DecodeRuneInString(s)
	return w
}

const (
	swarLo = uint64(0x0101010101010101)
	swarHi = uint64(0x8080808080808080)
)

// loadWord8 reads eight bytes from s[i:i+8] little-endian using safe slicing
// and scalar shifts (no unsafe). The compiler turns this into a single word
// load on 64-bit targets and eliminates the bounds checks at inlined call sites.
func loadWord8(s string, i int) uint64 {
	b := s[i : i+8]
	return uint64(b[0]) | uint64(b[1])<<8 | uint64(b[2])<<16 | uint64(b[3])<<24 |
		uint64(b[4])<<32 | uint64(b[5])<<40 | uint64(b[6])<<48 | uint64(b[7])<<56
}

// skipSpacesLong advances past leading ASCII spaces and tabs, using 8-byte
// SWAR on long runs and a scalar tail.
//
//go:noinline
func skipSpacesLong(src string) int {
	n := len(src)
	i := 0
	for i >= 0 && i <= n-8 {
		diff := loadWord8(src, i) ^ 0x2020202020202020
		if diff == 0 {
			i += 8
			continue
		}
		return i + bits.TrailingZeros64(diff)>>3
	}
	for uint(i) < uint(n) && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	return i
}

// skipMDPlainLong advances past plain Markdown prose (everything except '`',
// '\', '*', and '_') 8 bytes at a time using pure-Go SWAR.
func skipMDPlainLong(src string, i int) int {
	n := len(src)
	for i >= 0 && i <= n-8 {
		w := loadWord8(src, i)
		x0 := w ^ 0x6060606060606060
		x1 := w ^ 0x5c5c5c5c5c5c5c5c
		x2 := w ^ 0x2a2a2a2a2a2a2a2a
		x3 := w ^ 0x5f5f5f5f5f5f5f5f
		m := (((x0 - swarLo) &^ x0) | ((x1 - swarLo) &^ x1) | ((x2 - swarLo) &^ x2) |
			((x3 - swarLo) &^ x3)) & swarHi
		if m == 0 {
			i += 8
			continue
		}
		return i + bits.TrailingZeros64(m)>>3
	}
	for uint(i) < uint(n) && mdPlain[src[i]] {
		i++
	}
	return i
}

// scanStringStopLong returns the first index j >= i where src[j] is the quote
// q or one of the stop bytes selected by mask (backslash, '%', and Rust/JS
// format braces), or len(src) if none occurs, scanning 8 bytes at a time.
func scanStringStopLong(src string, i int, q byte, mask uint8) int {
	n := len(src)
	qb := uint64(q) * swarLo
	backslash := mask&smBackslash != 0
	percent := mask&smPercent != 0
	brace := mask&smBrace != 0
	for i >= 0 && i <= n-8 {
		w := loadWord8(src, i)
		x := w ^ qb
		m := (x - swarLo) &^ x
		if backslash {
			x = w ^ 0x5c5c5c5c5c5c5c5c
			m |= (x - swarLo) &^ x
		}
		if percent {
			x = w ^ 0x2525252525252525
			m |= (x - swarLo) &^ x
		}
		if brace {
			x = w ^ 0x7b7b7b7b7b7b7b7b
			m |= (x - swarLo) &^ x
			x = w ^ 0x7d7d7d7d7d7d7d7d
			m |= (x - swarLo) &^ x
		}
		m &= swarHi
		if m == 0 {
			i += 8
			continue
		}
		return i + bits.TrailingZeros64(m)>>3
	}
	for uint(i) < uint(n) && strStop[src[i]]&mask == 0 {
		i++
	}
	return i
}
