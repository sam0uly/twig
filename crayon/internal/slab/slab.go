// Package slab stores packed 32-bit token words in geometric non-copying
// slabs and indexes them by 1-based source line number through a two-level
// sparse directory.
package slab

const (
	// TokenOffsetBits is the bit width of a packed token's start byte offset.
	TokenOffsetBits = 14
	// TokenLenBits is the bit width of a packed token's encoded byte length.
	TokenLenBits = 13
	// TokenClassBits is the bit width of a packed token's class tag.
	TokenClassBits = 5

	// TokenMax is the maximum start offset representable in a packed token.
	TokenMax = 1<<TokenOffsetBits - 1
	// TokenMaxLen is the maximum length representable in a packed token
	// (stored bias-1 in TokenLenBits).
	TokenMaxLen = 1 << TokenLenBits
	// TokenClassMask masks the low class bits of a packed token.
	TokenClassMask = 1<<TokenClassBits - 1

	// MaxLine is the highest 1-based line number storable in a Side table.
	MaxLine = 1 << 28
)

// Slab sizing: start at 2 KiB (512 uint32 words) so small indexes stay cheap
// and double up to 256 KiB (65,536 words) so every offset fits in 16 bits.
const (
	tokSlabMin = 512
	tokSlabMax = 65536
)

// Two-level sparse line directory sizing: each leaf holds 256 line entries
// (2 KiB) allocated lazily on the first non-zero write.
const (
	sideLeafBits = 8
	sideLeafSize = 1 << sideLeafBits
	sideLeafMask = sideLeafSize - 1
)

// Store holds geometric non-copying slabs of packed 32-bit token words.
// Earlier slabs are never reallocated as the store grows, so token slices
// returned by [Store.Lookup] remain valid across appends.
type Store[T ~uint32] struct {
	slabs   [][]T
	slabArr [12][]T
}

// Init initializes s and optionally pre-allocates the first slab for roughly
// lines source lines.
func (s *Store[T]) Init(lines int) {
	if s == nil {
		return
	}
	s.slabs = s.slabArr[:0]
	if lines > 0 {
		firstCap := min(max(lines*6, tokSlabMin), tokSlabMax)
		s.slabs = append(s.slabs, make([]T, 0, firstCap))
	}
}

// Reserve returns a writable scratch slice of length need inside the active
// slab along with its slab index and starting word offset. Call [Store.Commit]
// after writing cnt <= need elements.
func (s *Store[T]) Reserve(need int) (slabIdx, off int, dst []T) {
	if s == nil || need <= 0 {
		return 0, 0, nil
	}
	if need > tokSlabMax {
		need = tokSlabMax
	}
	if s.slabs == nil {
		s.slabs = s.slabArr[:0]
	}
	slabIdx = len(s.slabs) - 1
	if slabIdx < 0 || cap(s.slabs[slabIdx])-len(s.slabs[slabIdx]) < need {
		nextCap := tokSlabMin
		if slabIdx >= 0 {
			nextCap = min(cap(s.slabs[slabIdx])*2, tokSlabMax)
		}
		if nextCap < need {
			nextCap = min(need, tokSlabMax)
		}
		s.slabs = append(s.slabs, make([]T, 0, nextCap))
		slabIdx = len(s.slabs) - 1
	}
	sl := s.slabs[slabIdx]
	off = len(sl)
	return slabIdx, off, sl[off : off+need]
}

// Commit advances the active slab by cnt words starting at off and returns the
// packed line entry (slabIdx<<32 | off<<16 | cnt), or zero if cnt <= 0.
func (s *Store[T]) Commit(slabIdx, off, cnt int) uint64 {
	if s == nil || cnt <= 0 {
		return 0
	}
	s.slabs[slabIdx] = s.slabs[slabIdx][:off+cnt]
	return uint64(slabIdx)<<32 | uint64(off)<<16 | uint64(cnt)
}

// Lookup returns the packed token slice stored for the 1-based line in side,
// or nil if absent. The returned slice aliases slab memory and must not be
// modified.
func (s *Store[T]) Lookup(side *Side, line int) []T {
	if s == nil || side == nil {
		return nil
	}
	entry := side.Get(line)
	if entry == 0 {
		return nil
	}
	cnt := int(entry & 0xffff)
	off := int((entry >> 16) & 0xffff)
	slabIdx := int(entry >> 32)
	return s.slabs[slabIdx][off : off+cnt]
}

// Bytes returns the backing heap memory held by s, in bytes.
func (s *Store[T]) Bytes() int {
	if s == nil {
		return 0
	}
	n := 0
	for _, sl := range s.slabs {
		n += 4 * cap(sl)
	}
	if len(s.slabs) > len(s.slabArr) {
		n += 24 * cap(s.slabs)
	}
	return n
}

// Side maps 1-based source line numbers to packed slab entries via a two-level
// sparse directory. It anchors at the first recorded 256-line block so late
// windows do not allocate leading pages and backward writes prepend directory
// pointers without copying leaf blocks. Each entry packs
// (slabIdx<<32 | offsetInSlab<<16 | count).
type Side struct {
	base   int32
	dir    []*[sideLeafSize]uint64
	dirArr [4]*[sideLeafSize]uint64
	chunk  [][sideLeafSize]uint64
	used   int
}

// Empty reports whether s has not recorded any anchored blocks.
func (s *Side) Empty() bool {
	return s == nil || s.base == 0
}

// Get returns the packed token entry for the 1-based line, or zero if absent.
func (s *Side) Get(line int) uint64 {
	if s == nil || s.base == 0 || line < int(s.base) {
		return 0
	}
	idx := line - int(s.base)
	pg := idx >> sideLeafBits
	if pg >= len(s.dir) {
		return 0
	}
	leaf := s.dir[pg]
	if leaf == nil {
		return 0
	}
	return leaf[idx&sideLeafMask]
}

// Set records the packed slab entry for the 1-based line, allocating 256-entry
// leaf pages lazily and prepending directory pointers without copying leaf
// blocks when lines arrive below base.
//
// Note: 1-based lines outside 1..MaxLine are ignored without storing.
func (s *Side) Set(line int, entry uint64) {
	if s == nil || line <= 0 || line > MaxLine {
		return
	}
	if entry == 0 {
		if s.base == 0 || line < int(s.base) {
			return
		}
		idx := line - int(s.base)
		pg := idx >> sideLeafBits
		if pg < len(s.dir) {
			if leaf := s.dir[pg]; leaf != nil {
				leaf[idx&sideLeafMask] = 0
			}
		}
		return
	}
	if s.base == 0 {
		s.base = int32(((line - 1) &^ sideLeafMask) + 1)
	} else if line < int(s.base) {
		newBase := int32(((line - 1) &^ sideLeafMask) + 1)
		shiftPages := (int(s.base) - int(newBase)) >> sideLeafBits
		need := len(s.dir) + shiftPages
		if need <= len(s.dirArr) && cap(s.dir) <= len(s.dirArr) {
			next := s.dirArr[:need]
			copy(next[shiftPages:], s.dir)
			clear(next[:shiftPages])
			s.dir = next
		} else if need <= cap(s.dir) {
			next := s.dir[:need]
			copy(next[shiftPages:], s.dir)
			clear(next[:shiftPages])
			s.dir = next
		} else {
			newCap := max(cap(s.dir)*2, need)
			next := make([]*[sideLeafSize]uint64, need, newCap)
			copy(next[shiftPages:], s.dir)
			s.dir = next
		}
		s.base = newBase
	}
	idx := line - int(s.base)
	pg := idx >> sideLeafBits
	if pg >= len(s.dir) {
		need := pg + 1
		if need <= len(s.dirArr) && cap(s.dir) <= len(s.dirArr) {
			oldLen := len(s.dir)
			s.dir = s.dirArr[:need]
			clear(s.dir[oldLen:])
		} else if need <= cap(s.dir) {
			oldLen := len(s.dir)
			s.dir = s.dir[:need]
			clear(s.dir[oldLen:])
		} else {
			newCap := max(cap(s.dir)*2, need)
			next := make([]*[sideLeafSize]uint64, need, newCap)
			copy(next, s.dir)
			s.dir = next
		}
	}
	leaf := s.dir[pg]
	if leaf == nil {
		leaf = s.newLeaf()
		s.dir[pg] = leaf
	}
	leaf[idx&sideLeafMask] = entry
}

// newLeaf returns a zeroed 256-entry leaf page allocated from geometrically
// growing chunks (1, 2, 4, capped at 8 pages) so large indexes amortize leaf
// allocations without inflating small files.
func (s *Side) newLeaf() *[sideLeafSize]uint64 {
	if s.used >= len(s.chunk) {
		pages := 1
		if len(s.chunk) > 0 {
			pages = min(len(s.chunk)*2, 8)
		}
		s.chunk = make([][sideLeafSize]uint64, pages)
		s.used = 0
	}
	leaf := &s.chunk[s.used]
	s.used++
	return leaf
}

// Clone copies s's directory and leaf blocks into dst so future writes to
// either Side remain independent.
func (s *Side) Clone(dst *Side) {
	if s == nil || dst == nil {
		return
	}
	*dst = Side{base: s.base}
	if len(s.dir) == 0 {
		return
	}
	if len(s.dir) <= len(dst.dirArr) {
		dst.dir = dst.dirArr[:len(s.dir)]
	} else {
		dst.dir = make([]*[sideLeafSize]uint64, len(s.dir))
	}
	for pg, leaf := range s.dir {
		if leaf != nil {
			cp := *leaf
			dst.dir[pg] = &cp
		}
	}
}

// Bytes returns the heap memory held by s's directory and allocated leaves, in
// bytes.
func (s *Side) Bytes() int {
	if s == nil {
		return 0
	}
	n := 0
	if cap(s.dir) > len(s.dirArr) {
		n += 8 * cap(s.dir)
	}
	for _, leaf := range s.dir {
		if leaf != nil {
			n += 8 * sideLeafSize
		}
	}
	if rem := len(s.chunk) - s.used; rem > 0 {
		n += 8 * sideLeafSize * rem
	}
	return n
}
