package crayon

import (
	"strings"

	"samouly.fun/twig/crayon/internal/slab"
)

// Index holds packed [Token] slices for a single source document keyed by
// 1-based line number.
//
// Each [Token] packs a start offset (14 bits), length (14 bits), and [Class]
// (4 bits) into 32 bits, covering lines up to 16,383 bytes. Tokens live in
// geometric non-copying slabs capped at 65,536 words (256 KiB) so growing an
// index never reallocates earlier slices.
//
// After construction via [IndexDocument] or [IndexBuilder.Build], an Index is
// immutable and safe for concurrent read access. All methods are safe to call on
// a nil *Index.
type Index struct {
	lang  *Language
	store slab.Store[Token]
	side  slab.Side
}

// Line returns the packed [Token] slice for the 1-based line number, or nil if
// absent. The returned slice aliases internal slab storage and must not be
// modified.
func (x *Index) Line(line int) []Token {
	if x == nil {
		return nil
	}
	return x.store.Lookup(&x.side, line)
}

// Language returns the [Language] x was built for, or nil if x is nil.
func (x *Index) Language() *Language {
	if x == nil {
		return nil
	}
	return x.lang
}

// Bytes returns the resident heap memory held by x, in bytes.
func (x *Index) Bytes() int {
	if x == nil {
		return 0
	}
	// Note: 416 approximates unsafe.Sizeof(Index{}) on 64-bit targets
	// (including Store.slabArr and Side.dirArr inline headers); keep in sync
	// with Index, slab.Store, and slab.Side field additions.
	return 416 + x.store.Bytes() + x.side.Bytes()
}

// An IndexBuilder constructs a single-document [Index] one line at a time.
//
// All methods are safe to call on a nil *IndexBuilder. An IndexBuilder is not
// safe for concurrent use by multiple goroutines and must not be reused after
// [IndexBuilder.Build] is called.
type IndexBuilder struct {
	s      Scanner
	idx    *Index
	buf    []Span
	bufArr [32]Span
}

// NewIndexBuilder returns a new [IndexBuilder] for lang, or nil if lang is nil.
func NewIndexBuilder(lang *Language) *IndexBuilder {
	return NewIndexBuilderCap(lang, 0)
}

// NewIndexBuilderCap returns a new [IndexBuilder] pre-sized for roughly lines
// source lines, or nil if lang is nil.
func NewIndexBuilderCap(lang *Language, lines int) *IndexBuilder {
	if lang == nil {
		return nil
	}
	idx := &Index{lang: lang}
	idx.store.Init(lines)
	b := &IndexBuilder{
		s:   Scanner{lang: lang, p: lang.prepared()},
		idx: idx,
	}
	b.s.buf = b.s.bufArr[:0]
	b.buf = b.bufArr[:0]
	return b
}

// Add tokenizes src and stores its packed tokens at the 1-based line number.
// Line numbers outside 1..1<<28 still advance scanner state without storing
// tokens.
func (b *IndexBuilder) Add(src string, line int) {
	if b == nil || b.idx == nil {
		return
	}
	b.buf = b.s.ScanLine(b.buf[:0], src)
	if line <= 0 || line > slab.MaxLine {
		return
	}
	b.idx.side.Set(line, emitSpans(&b.idx.store, b.buf))
}

// Skip advances scanner state across src without emitting or storing tokens.
func (b *IndexBuilder) Skip(src string) {
	if b == nil || b.s.lang == nil {
		return
	}
	b.s.SkipLine(src)
}

// SetMaxLineBytes caps the maximum byte length of a line for which tokens are
// emitted. Longer lines still advance scanner state without emitting tokens.
// A non-positive n disables the limit.
func (b *IndexBuilder) SetMaxLineBytes(n int) {
	if b == nil || b.s.lang == nil {
		return
	}
	b.s.SetMaxLineBytes(n)
}

// SeedMidFile seeds mid-file scanner assumptions when starting after line 1.
func (b *IndexBuilder) SeedMidFile(firstLine string, startLine int) {
	if b == nil || b.s.lang == nil {
		return
	}
	b.s.SeedMidFile(firstLine, startLine)
}

// Cursor returns an immutable [Cursor] checkpoint representing b's state at
// the current line boundary.
func (b *IndexBuilder) Cursor() Cursor {
	if b == nil || b.s.lang == nil {
		return Cursor{}
	}
	return b.s.Cursor()
}

// SetCursor restores scanner state from c, or to start-of-file state when c is
// the zero [Cursor]. If c belongs to a different [Language] than b, state is
// reset and marked degraded.
func (b *IndexBuilder) SetCursor(c Cursor) {
	if b == nil || b.s.lang == nil {
		return
	}
	b.s.SetCursor(c)
}

// Reset clears scanner state, open embedded regions, heredocs, and raw
// delimiters back to start-of-file state.
func (b *IndexBuilder) Reset() {
	if b == nil || b.s.lang == nil {
		return
	}
	b.s.Reset()
}

// Bytes returns the resident heap memory currently held by the index under
// construction, in bytes.
func (b *IndexBuilder) Bytes() int {
	if b == nil || b.idx == nil {
		return 0
	}
	return b.idx.Bytes()
}

// Build finalizes the build and returns the resulting [Index].
// After Build returns, b should not be used again.
func (b *IndexBuilder) Build() *Index {
	if b == nil {
		return nil
	}
	b.buf = nil
	return b.idx
}

func emitSpans(store *slab.Store[Token], buf []Span) uint64 {
	if len(buf) == 0 {
		return 0
	}
	need := len(buf)
	if len(buf) > 0 && buf[len(buf)-1].End-buf[0].Start > slab.TokenMaxLen {
		need = 0
		for _, s := range buf {
			if s.Start < 0 || s.Start > slab.TokenMax || s.End <= s.Start {
				continue
			}
			n := int(min(s.End, slab.TokenMax) - s.Start)
			need += (n + slab.TokenMaxLen - 1) / slab.TokenMaxLen
		}
		if need == 0 {
			return 0
		}
	}
	need = min(need, 0xffff)
	slabIdx, off, dst := store.Reserve(need)
	_ = dst[need-1]
	cnt := 0
	for _, s := range buf {
		if s.Start < 0 || s.Start > slab.TokenMax || s.End <= s.Start {
			continue
		}
		end := min(s.End, slab.TokenMax)
		for pos := s.Start; pos < end && cnt < need; {
			n := min(end-pos, slab.TokenMaxLen)
			dst[cnt] = Token(uint32(pos)<<(slab.TokenLenBits+slab.TokenClassBits) |
				uint32(n-1)<<slab.TokenClassBits |
				uint32(s.Class)&slab.TokenClassMask)
			cnt++
			pos += n
		}
		if cnt == need {
			break
		}
	}
	return store.Commit(slabIdx, off, cnt)
}

// IndexDocument scans src using lang into a packed random-access [Index]
// keyed by 1-based line numbers. Input is split on LF or CRLF, dropping one
// trailing newline. If src is empty and lang is non-nil, IndexDocument returns
// an empty [Index]; if lang is nil, it returns nil.
func IndexDocument(lang *Language, src string) *Index {
	if lang == nil {
		return nil
	}
	if src == "" {
		return NewIndexBuilder(lang).Build()
	}
	trimmed := strings.TrimSuffix(src, "\n")
	b := NewIndexBuilderCap(lang, strings.Count(trimmed, "\n")+1)
	line := 1
	for {
		nl := strings.IndexByte(trimmed, '\n')
		if nl < 0 {
			b.Add(strings.TrimSuffix(trimmed, "\r"), line)
			break
		}
		b.Add(strings.TrimSuffix(trimmed[:nl], "\r"), line)
		line++
		trimmed = trimmed[nl+1:]
	}
	return b.Build()
}
