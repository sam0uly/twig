package crayon

// A Cursor is an opaque, immutable scanner checkpoint at a line boundary.
// Its zero value represents start-of-file state and is safe to copy by value.
// Use [Scanner.Cursor] or [IndexBuilder.Cursor] to
// capture a checkpoint and the corresponding Set method to resume from it.
type Cursor struct {
	lang     *Language
	state    scanState
	seenHost bool
	degraded bool
	embed    embedStack
	hd       *heredocSet
	delim    [3]string // raw delimiter strings for host, embed[0], embed[1]
}

// Language returns the [Language] c was captured for, or nil for the zero
// [Cursor].
func (c Cursor) Language() *Language {
	return c.lang
}

// Degraded reports whether c experienced scanner table overflow or packed-state
// saturation and therefore cannot guarantee exact convergence.
func (c Cursor) Degraded() bool {
	return c.degraded
}

// Equal reports whether c and other represent the same exact scanner state.
// Degraded cursors and cursors from different languages never compare equal.
func (c Cursor) Equal(other Cursor) bool {
	if c.degraded || other.degraded || c.lang != other.lang {
		return false
	}
	return c.state == other.state &&
		c.seenHost == other.seenHost &&
		c.delim == other.delim &&
		heredocSetEqual(c.hd, other.hd) &&
		embedStackEqual(&c.embed, &other.embed)
}

// EqualState reports whether s and other have the same scanner state without
// building [Cursor] values on the common path. Degraded scanners and scanners
// for different languages never compare equal, matching [Cursor.Equal].
func (s *Scanner) EqualState(other *Scanner) bool {
	if s == nil || other == nil {
		return s == other
	}
	if s.degraded || other.degraded || s.lang != other.lang {
		return false
	}
	if s.st == other.st && s.seenHost == other.seenHost &&
		!s.st.raw() && !s.st.inHeredoc() &&
		s.in.depth == 0 && other.in.depth == 0 &&
		!s.in.overflow && !other.in.overflow &&
		(s.hd == nil || s.hd.n == 0 && !s.hd.overflow) &&
		(other.hd == nil || other.hd.n == 0 && !other.hd.overflow) &&
		len(s.dels) <= 31 && len(other.dels) <= 31 &&
		!stateIsSaturated(s.st) {
		return true
	}
	return s.Cursor().Equal(other.Cursor())
}

func jsxReturnFramesSaturated(st scanState) bool {
	frames := [2]scanState{(st & stateJSXFrame0) >> 44, (st & stateJSXFrame1) >> 54}
	for _, frame := range frames {
		if frame&0x200 != 0 && (frame&0x1e == 0x1e || frame&0x1e0 == 0x1e0) {
			return true
		}
	}
	return false
}

func stateIsSaturated(st scanState) bool {
	if st == 0 {
		return false
	}
	if st.jsxStackFull() || jsxReturnFramesSaturated(st) {
		return true
	}
	if (st.inBlock() || st.inBlockAlt()) && st.cDepth() == 7 {
		return true
	}
	if st.inBlock() && st.raw() && st.run() == 15 {
		return true
	}
	if st.inString() {
		if st.inInterp() && st.interpBrace() == 31 {
			return true
		}
		if st.raw() {
			if st.run() == 15 {
				return true
			}
			if rawKind(st.rule()) == rawCSharpRaw && st.isInterp() && st.interpDollars() == 7 {
				return true
			}
		}
	}
	if st.inBlockScalar() && st.indent() == 63 {
		return true
	}
	if st.mode() != modeJS && (st.depth() == 15 || st.brace() == 15) {
		return true
	}
	return false
}

func (s *Scanner) sideIsSaturated(st scanState, in *embedStack, hd *heredocSet) bool {
	if len(s.dels) > 31 || stateIsSaturated(st) || in.overflow || (hd != nil && hd.overflow) ||
		st.raw() && st.delim() > 0 && resDelim(&s.dels, st.delim()) == missingRawDelimiter {
		return true
	}
	for k := uint8(0); k < in.depth; k++ {
		f := &in.frames[k]
		if stateIsSaturated(f.state) || (f.hd != nil && f.hd.overflow) ||
			f.state.raw() && f.state.delim() > 0 && resDelim(&s.dels, f.state.delim()) == missingRawDelimiter {
			return true
		}
	}
	return false
}

// Note: Once any bounded counter or auxiliary table saturates, updateDegraded
// keeps that side degraded until Reset/ResetOld/ResetNew or restoring a
// non-degraded Cursor.
func (s *Scanner) updateDegraded(degraded *bool, st scanState, in *embedStack, hd *heredocSet) {
	if *degraded {
		return
	}
	if len(s.dels) <= 31 && st == 0 && !in.overflow && in.depth == 0 && hd == nil {
		return
	}
	if s.sideIsSaturated(st, in, hd) {
		*degraded = true
	}
}

func normalizeCursorState(st scanState, dels *[]string) (scanState, string) {
	if st.raw() && st.delim() > 0 {
		d := resDelim(dels, st.delim())
		if d == missingRawDelimiter {
			return st, d
		}
		return st &^ stateDelim, d
	}
	return st, ""
}

func restoreCursorState(st scanState, delim string, dels *[]string) scanState {
	if delim == missingRawDelimiter {
		return st
	}
	if delim != "" && st.raw() {
		di := addDelim(dels, delim)
		st = (st &^ stateDelim) | scanState(min(max(di, 0), 31))<<28
	}
	return st
}

func (s *Scanner) snapshotCursor(st scanState, seenHost, degraded bool, in *embedStack, hd *heredocSet) Cursor {
	var c Cursor
	c.lang = s.lang
	c.degraded = degraded || s.sideIsSaturated(st, in, hd)
	c.state, c.delim[0] = normalizeCursorState(st, &s.dels)
	c.seenHost = seenHost
	c.hd = hd.clone()
	depth := min(in.depth, 2)
	c.embed.depth = depth
	c.embed.overflow = in.overflow
	for k := uint8(0); k < depth; k++ {
		f := in.frames[k]
		f.state, c.delim[k+1] = normalizeCursorState(f.state, &s.dels)
		f.hd = f.hd.clone()
		c.embed.frames[k] = f
	}
	return c
}

func (s *Scanner) restoreCursor(c Cursor, st *scanState, seenHost, degraded *bool, in *embedStack, hd **heredocSet) {
	if c.lang != nil && c.lang != s.lang {
		*st = 0
		*seenHost = false
		copyHeredocSet(hd, nil)
		in.reset()
		*degraded = true
		return
	}
	*st = restoreCursorState(c.state, c.delim[0], &s.dels)
	*seenHost = c.seenHost
	copyHeredocSet(hd, c.hd)
	in.reset()
	in.overflow = c.embed.overflow
	depth := min(c.embed.depth, 2)
	in.depth = depth
	for k := uint8(0); k < depth; k++ {
		f := c.embed.frames[k]
		f.state = restoreCursorState(f.state, c.delim[k+1], &s.dels)
		f.hd = f.hd.clone()
		in.frames[k] = f
	}
	*degraded = c.degraded || len(s.dels) > 31
}
