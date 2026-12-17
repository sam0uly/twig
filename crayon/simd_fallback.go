//go:build !goexperiment.simd || !amd64

package crayon

import "math/bits"

const (
	swarLo = uint64(0x0101010101010101)
	swarHi = uint64(0x8080808080808080)
)

// skipSpacesLong advances past ASCII spaces and tabs starting at src[i] using
// 8-byte SWAR on runs of 8 or more spaces.
//
//go:noinline
func skipSpacesLong(src string, i int) int {
	n := len(src)
	for i >= 0 && i <= n-8 {
		s8 := src[i : i+8]
		w := uint64(s8[0]) | uint64(s8[1])<<8 | uint64(s8[2])<<16 | uint64(s8[3])<<24 |
			uint64(s8[4])<<32 | uint64(s8[5])<<40 | uint64(s8[6])<<48 | uint64(s8[7])<<56
		diff := w ^ 0x2020202020202020
		if diff == 0 {
			i += 8
			continue
		}
		i += bits.TrailingZeros64(diff) >> 3
		break
	}
	for uint(i) < uint(n) && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	return i
}

// skipMDPlainLong advances past plain Markdown prose (everything except '`',
// '\', '*', '_', and '\r') 8 bytes at a time using pure-Go SWAR.
func skipMDPlainLong(src string, i int) int {
	n := len(src)
	for i >= 0 && i <= n-8 {
		s8 := src[i : i+8]
		w := uint64(s8[0]) | uint64(s8[1])<<8 | uint64(s8[2])<<16 | uint64(s8[3])<<24 |
			uint64(s8[4])<<32 | uint64(s8[5])<<40 | uint64(s8[6])<<48 | uint64(s8[7])<<56
		x0 := w ^ 0x6060606060606060
		x1 := w ^ 0x5c5c5c5c5c5c5c5c
		x2 := w ^ 0x2a2a2a2a2a2a2a2a
		x3 := w ^ 0x5f5f5f5f5f5f5f5f
		x4 := w ^ 0x0d0d0d0d0d0d0d0d
		m := (((x0 - swarLo) &^ x0) | ((x1 - swarLo) &^ x1) | ((x2 - swarLo) &^ x2) |
			((x3 - swarLo) &^ x3) | ((x4 - swarLo) &^ x4)) & swarHi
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

// scanQuoteBackslashLong returns the first index >= i where src[j] is q or
// '\\', or len(src) if neither occurs, scanning 8 bytes at a time via SWAR.
//
//go:noinline
func scanQuoteBackslashLong(src string, i int, q byte) int {
	n := len(src)
	qb := uint64(q) * swarLo
	for i >= 0 && i <= n-8 {
		s8 := src[i : i+8]
		w := uint64(s8[0]) | uint64(s8[1])<<8 | uint64(s8[2])<<16 | uint64(s8[3])<<24 |
			uint64(s8[4])<<32 | uint64(s8[5])<<40 | uint64(s8[6])<<48 | uint64(s8[7])<<56
		x0 := w ^ qb
		x1 := w ^ 0x5c5c5c5c5c5c5c5c
		m := (((x0 - swarLo) &^ x0) | ((x1 - swarLo) &^ x1)) & swarHi
		if m == 0 {
			i += 8
			continue
		}
		return i + bits.TrailingZeros64(m)>>3
	}
	for uint(i) < uint(n) && src[i] != q && src[i] != '\\' {
		i++
	}
	return i
}
