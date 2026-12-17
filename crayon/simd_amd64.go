//go:build goexperiment.simd && amd64

package crayon

import (
	"math/bits"
	"simd/archsimd"
)

const (
	swarLo = uint64(0x0101010101010101)
	swarHi = uint64(0x8080808080808080)
)

var (
	hasAVX2  = archsimd.X86.AVX2()
	vSpace32 = archsimd.BroadcastUint8x32(' ')
	vTab32   = archsimd.BroadcastUint8x32('\t')
	vTick32  = archsimd.BroadcastUint8x32('`')
	vSlash32 = archsimd.BroadcastUint8x32('\\')
	vStar32  = archsimd.BroadcastUint8x32('*')
	vUnder32 = archsimd.BroadcastUint8x32('_')
	vCR32    = archsimd.BroadcastUint8x32('\r')
)

// skipSpacesLong advances past ASCII spaces and tabs starting at src[i],
// using 32-byte AVX2 vectors when available and 8-byte SWAR for shorter runs.
//
//go:noinline
func skipSpacesLong(src string, i int) int {
	n := len(src)
	if hasAVX2 && i >= 0 && i <= n-32 {
		var buf [32]byte
		for i >= 0 && i <= n-32 {
			copy(buf[:], src[i:i+32])
			v := archsimd.LoadUint8x32Array(&buf)
			m := ^v.Equal(vSpace32).Or(v.Equal(vTab32)).ToBits()
			if m == 0 {
				i += 32
				continue
			}
			return i + bits.TrailingZeros32(m)
		}
	}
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
// '\', '*', '_', and '\r'), using 32-byte AVX2 vectors when available and
// 8-byte SWAR for shorter runs.
func skipMDPlainLong(src string, i int) int {
	n := len(src)
	if hasAVX2 && i >= 0 && i <= n-32 {
		var buf [32]byte
		for i >= 0 && i <= n-32 {
			copy(buf[:], src[i:i+32])
			v := archsimd.LoadUint8x32Array(&buf)
			m := v.Equal(vTick32).
				Or(v.Equal(vSlash32)).
				Or(v.Equal(vStar32)).
				Or(v.Equal(vUnder32)).
				Or(v.Equal(vCR32)).ToBits()
			if m == 0 {
				i += 32
				continue
			}
			return i + bits.TrailingZeros32(m)
		}
	}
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
// '\\', or len(src) if neither occurs.
//
//go:noinline
func scanQuoteBackslashLong(src string, i int, q byte) int {
	n := len(src)
	if hasAVX2 && i >= 0 && i <= n-32 {
		vq := archsimd.BroadcastUint8x32(q)
		var buf [32]byte
		for i >= 0 && i <= n-32 {
			copy(buf[:], src[i:i+32])
			v := archsimd.LoadUint8x32Array(&buf)
			m := v.Equal(vq).Or(v.Equal(vSlash32)).ToBits()
			if m == 0 {
				i += 32
				continue
			}
			return i + bits.TrailingZeros32(m)
		}
	}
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
