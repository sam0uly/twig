package crayon

import "strings"

// A Scanner tokenizes a single source document one line at a time while
// maintaining cross-line lexical state (multi-line comments and strings, raw
// strings, heredocs, JSX elements, and embedded languages).
//
// A Scanner must be created with [NewScanner]; the zero value is not usable.
// All methods are safe to call on a nil *Scanner, acting as no-ops and returning
// zero values. A Scanner is not safe for concurrent use by multiple goroutines.
//
// Spans starting past byte 16,383 on a line are omitted while scanner state
// continues to advance across the full line.
type Scanner struct {
	lang *Language
	st   scanState
	// hd holds open heredocs allocated lazily on the first heredoc opener so
	// files without heredocs pay only a nil check.
	hd *heredocSet
	// in holds up to two nested embedded regions (e.g. a Markdown ```vue fence
	// containing <script>, or an ERB/PHP/Jinja <script> block containing inline
	// template tags).
	in embedStack
	// seenHost tracks whether the top-level host has scanned any non-blank host
	// line or closed a frontmatter LineFence, guarding Astro `---` against later
	// horizontal rules reopening TypeScript.
	seenHost     bool
	degraded     bool
	maxLineBytes int
	noEmit       bool
	// dels interns open C++ raw string and PostgreSQL dollar-quote delimiters
	// across line boundaries; scanState carries only the 1-based index.
	dels   []string
	buf    []Span
	bufArr [32]Span
}

// NewScanner returns a new [Scanner] for lang, or nil if lang is nil.
func NewScanner(lang *Language) *Scanner {
	if lang == nil {
		return nil
	}
	s := &Scanner{lang: lang}
	s.buf = s.bufArr[:0]
	return s
}

// Language returns the [Language] configured for s, or nil if s is nil.
func (s *Scanner) Language() *Language {
	if s == nil {
		return nil
	}
	return s.lang
}

// SetMaxLineBytes sets the maximum byte length of a line for which spans are
// emitted. Longer lines still advance scanner state without emitting spans.
// A non-positive n disables the limit.
func (s *Scanner) SetMaxLineBytes(n int) {
	if s == nil {
		return
	}
	s.maxLineBytes = n
}

// ScanLine tokenizes a single source line (without trailing newline), appends
// its [Span] values to dst while preserving dst[:len(dst)], and returns the
// extended slice. Reusing dst[:0] across calls avoids per-line heap allocations
// on normal lines. If s is nil, ScanLine returns dst unchanged.
func (s *Scanner) ScanLine(dst []Span, line string) []Span {
	if s == nil {
		return dst
	}
	dst, s.st = s.scan(dst, line, s.st, &s.in, &s.hd, &s.seenHost)
	s.updateDegraded(&s.degraded, s.st, &s.in, s.hd)
	return dst
}

// SkipLine advances scanner state across line without emitting spans.
func (s *Scanner) SkipLine(line string) {
	if s == nil {
		return
	}
	s.noEmit = true
	s.buf, s.st = s.scan(s.buf[:0], line, s.st, &s.in, &s.hd, &s.seenHost)
	s.updateDegraded(&s.degraded, s.st, &s.in, s.hd)
	s.noEmit = false
}

// Cursor returns an immutable [Cursor] checkpoint representing s's state at
// the current line boundary.
func (s *Scanner) Cursor() Cursor {
	if s == nil {
		return Cursor{}
	}
	return s.snapshotCursor(s.st, s.seenHost, s.degraded, &s.in, s.hd)
}

// SetCursor restores scanner state from c, or to start-of-file state when c is
// the zero [Cursor]. If c belongs to a different [Language] than s, state is
// reset and marked degraded.
func (s *Scanner) SetCursor(c Cursor) {
	if s == nil {
		return
	}
	s.dels = s.dels[:0]
	s.restoreCursor(c, &s.st, &s.seenHost, &s.degraded, &s.in, &s.hd)
}

// SeedMidFile seeds mid-file scanner assumptions when starting after line 1
// (marking leading frontmatter fences seen and entering unclosed PHP tags if
// firstLine opens one).
func (s *Scanner) SeedMidFile(firstLine string, startLine int) {
	if s == nil {
		return
	}
	if startLine > 1 {
		s.seenHost = true
		if s.lang == phpPageLang && lineOpensUnclosedPHP(firstLine) {
			s.in.push(0, embedFrame{lang: phpLang, close: "?>"})
		}
	}
}

// Reset clears scanner state, open embedded regions, heredocs, and raw
// delimiters back to start-of-file state.
func (s *Scanner) Reset() {
	if s == nil {
		return
	}
	s.st = 0
	s.seenHost = false
	s.degraded = false
	s.in.reset()
	if s.hd != nil {
		*s.hd = heredocSet{}
	}
	s.dels = s.dels[:0]
}

func splitLines(src string) []string {
	trimmed := strings.TrimSuffix(src, "\n")
	lines := strings.Split(trimmed, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSuffix(line, "\r")
	}
	return lines
}

// Tokenize scans src using lang and returns one slice of [Span] values per
// line. Input is split on LF or CRLF, dropping one trailing newline; lines that
// produce no tokens contain nil. Tokenize returns nil if lang is nil or src is
// empty.
func Tokenize(lang *Language, src string) [][]Span {
	if lang == nil || src == "" {
		return nil
	}
	lines := splitLines(src)
	out := make([][]Span, len(lines))
	s := NewScanner(lang)
	var buf []Span
	for i, line := range lines {
		buf = s.ScanLine(buf[:0], line)
		if len(buf) > 0 {
			cp := make([]Span, len(buf))
			copy(cp, buf)
			out[i] = cp
		}
	}
	return out
}
