package diff

import (
	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/internal/slab"
)

// Index holds packed tokens for both sides of a diff keyed by 1-based source
// line number. Unchanged lines recorded via [Builder.Context] share a single
// side table and token storage until the sides diverge.
//
// Each [crayon.Token] packs a start offset (14 bits), length (14 bits), and
// [crayon.Class] (4 bits) into 32 bits, covering lines up to 16,383 bytes.
// Tokens live in geometric non-copying slabs capped at 65,536 words (256 KiB)
// so growing an index never reallocates earlier slices.
//
// After construction via [Builder.Build], an Index is immutable and safe for
// concurrent read access. All methods are safe to call on a nil *Index.
type Index struct {
	lang     *crayon.Language
	store    slab.Store[crayon.Token]
	old      slab.Side
	new      slab.Side
	diverged bool
}

// Old returns the packed [crayon.Token] slice for the 1-based old-side line
// number, or nil if absent. The returned slice aliases internal slab storage
// and must not be modified.
func (x *Index) Old(line int) []crayon.Token {
	if x == nil {
		return nil
	}
	return x.store.Lookup(&x.old, line)
}

// New returns the packed [crayon.Token] slice for the 1-based new-side line
// number, or nil if absent. The returned slice aliases internal slab storage
// and must not be modified.
func (x *Index) New(line int) []crayon.Token {
	if x == nil {
		return nil
	}
	if !x.diverged {
		return x.store.Lookup(&x.old, line)
	}
	return x.store.Lookup(&x.new, line)
}

// diverge splits the shared side table on the first old-only, new-only, or
// line-shifted write so unchanged context-only builds never allocate a second
// side table.
func (x *Index) diverge() {
	if x.diverged {
		return
	}
	x.diverged = true
	if !x.old.Empty() {
		x.old.Clone(&x.new)
	}
}

// Language returns the [crayon.Language] x was built for, or nil if x is nil.
func (x *Index) Language() *crayon.Language {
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
	// Note: 520 approximates unsafe.Sizeof(Index{}) on 64-bit targets
	// (including Store.slabArr and both Side.dirArr inline headers); keep in
	// sync with Index, slab.Store, and slab.Side field additions.
	return 520 + x.store.Bytes() + x.old.Bytes() + x.new.Bytes()
}
