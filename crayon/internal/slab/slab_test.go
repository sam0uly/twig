package slab

import "testing"

type word uint32

func TestStoreReserveCommitAndGrowth(t *testing.T) {
	var s Store[word]
	s.Init(0)

	if idx, off, dst := s.Reserve(0); idx != 0 || off != 0 || dst != nil {
		t.Fatalf("Reserve(0) = (%d, %d, %v), want zero", idx, off, dst)
	}
	if entry := s.Commit(0, 0, 0); entry != 0 {
		t.Fatalf("Commit(0) = %d, want 0", entry)
	}

	var side Side
	// Write enough lines to cross multiple slabs cleanly.
	const lines = 250
	for line := 1; line <= lines; line++ {
		idx, off, dst := s.Reserve(5)
		for j := range 4 {
			dst[j] = word(line*10 + j)
		}
		entry := s.Commit(idx, off, 4)
		side.Set(line, entry)
	}

	if got := s.Bytes(); got < tokSlabMin*4 {
		t.Fatalf("Store.Bytes() = %d, want >= %d", got, tokSlabMin*4)
	}
	for line := 1; line <= lines; line++ {
		got := s.Lookup(&side, line)
		if len(got) != 4 {
			t.Fatalf("line %d len = %d, want 4", line, len(got))
		}
		for j := range 4 {
			if want := word(line*10 + j); got[j] != want {
				t.Fatalf("line %d word %d = %d, want %d", line, j, got[j], want)
			}
		}
	}
	if got := s.Lookup(&side, lines+1); got != nil {
		t.Fatalf("missing line = %v, want nil", got)
	}
}

func TestSideSparseForwardBackwardClearAndClone(t *testing.T) {
	var s Side
	if !s.Empty() {
		t.Fatal("zero Side must report Empty")
	}

	// Clearing before any write must keep the Side empty.
	s.Set(10, 0)
	if !s.Empty() || s.Get(10) != 0 {
		t.Fatal("clearing empty Side changed state")
	}

	// Out-of-range lines are ignored.
	s.Set(0, 123)
	s.Set(-5, 123)
	s.Set(MaxLine+1, 123)
	if !s.Empty() {
		t.Fatal("out-of-range Set anchored Side")
	}

	// Forward sparse window anchored at page containing 1000.
	s.Set(1000, 11)
	if s.Empty() {
		t.Fatal("Side must not be empty after write")
	}
	if s.Bytes() != 8*sideLeafSize {
		t.Fatalf("first leaf Bytes() = %d, want %d", s.Bytes(), 8*sideLeafSize)
	}

	// Backward write well below initial base prepends directory pointers.
	s.Set(12, 22)
	// Forward growth far past initial 4-page inline directory.
	s.Set(5000, 33)

	if s.Get(1000) != 11 || s.Get(12) != 22 || s.Get(5000) != 33 {
		t.Fatalf("unexpected values after re-anchor/grow: %d, %d, %d", s.Get(12), s.Get(1000), s.Get(5000))
	}

	var cp Side
	s.Clone(&cp)
	cp.Set(1000, 99)
	cp.Set(6000, 77)
	if s.Get(1000) != 11 || s.Get(6000) != 0 {
		t.Fatal("mutating cloned Side affected original")
	}

	// Clear an existing line and confirm original returns 0 while clone keeps 99.
	s.Set(1000, 0)
	if s.Get(1000) != 0 || cp.Get(1000) != 99 {
		t.Fatalf("clear isolated failed: orig=%d clone=%d", s.Get(1000), cp.Get(1000))
	}
}

func TestSideLeafChunkGrowthCloneAndBytes(t *testing.T) {
	var s Side
	// Write across 4 distinct 256-line pages: chunk sequence is 1 -> 2 -> 4,
	// leaving 3 unused tail pages in the 3rd chunk (4 + 3 = 7 leaf pages total).
	for pg := range 4 {
		line := pg*sideLeafSize + 1
		s.Set(line, uint64(pg+1))
	}
	if got, want := len(s.chunk), 4; got != want {
		t.Fatalf("4th leaf chunk len = %d, want %d", got, want)
	}
	if got, want := s.used, 1; got != want {
		t.Fatalf("4th leaf chunk used = %d, want %d", got, want)
	}
	// Bytes counts 4 used leaves + 3 unused tail pages = 7 leaves (zero dir heap).
	if got, want := s.Bytes(), 7*8*sideLeafSize; got != want {
		t.Fatalf("Bytes() with unused chunk tail = %d, want %d", got, want)
	}

	// Grow past page 16 so chunks hit and stay at the 8-page cap.
	for pg := 4; pg < 16; pg++ {
		line := pg*sideLeafSize + 1
		s.Set(line, uint64(pg+1))
	}
	if got, want := len(s.chunk), 8; got != want {
		t.Fatalf("16th leaf chunk len = %d, want capped at %d", got, want)
	}
	for pg := range 16 {
		line := pg*sideLeafSize + 1
		if got := s.Get(line); got != uint64(pg+1) {
			t.Fatalf("Get(%d) = %d, want %d", line, got, pg+1)
		}
	}

	// Clone must isolate all pages sharing an underlying chunk backing array.
	var cp Side
	s.Clone(&cp)
	cp.Set(1, 999)
	cp.Set(20*sideLeafSize+1, 888)
	if s.Get(1) != 1 || s.Get(20*sideLeafSize+1) != 0 {
		t.Fatalf("cloned Side mutation leaked: line1=%d line20=%d", s.Get(1), s.Get(20*sideLeafSize+1))
	}
}
