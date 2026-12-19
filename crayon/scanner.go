package crayon

import (
	"strings"
)

// A Scanner tokenizes a single source document one line at a time while
// maintaining cross-line lexical state (multi-line comments and strings, raw
// strings, heredocs, JSX elements, and embedded languages).
//
// A Scanner must be created with [NewScanner]; the zero value is not usable.
// All methods are safe to call on a nil *Scanner, acting as no-ops and returning
// zero values. A Scanner is not safe for concurrent use by multiple goroutines.
//
// ScanLine and Tokenize emit spans across the entire line; only packed
// [Token] storage in [Index] is limited to 16,383-byte start offsets.
type Scanner struct {
	lang     *Language
	p        *prepared
	fs       uint8
	embed    uint8
	markup   bool
	slashCmt bool
	hashCmt  bool
	blankOK  bool
	st       scanState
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
	dels []string
	// buf is allocated lazily on the first SkipLine so scanners that only use
	// ScanLine keep a smaller persistent footprint.
	buf []Span
}

// NewScanner returns a new [Scanner] for lang, or nil if lang is nil.
func NewScanner(lang *Language) *Scanner {
	if lang == nil {
		return nil
	}
	s := &Scanner{lang: lang, p: lang.prepared()}
	s.initProfile()
	return s
}

// initProfile caches the language's immutable scan profile on the scanner so
// each ScanLine dispatches without reloading flags from Language and prepared.
func (s *Scanner) initProfile() {
	s.fs = s.lang.fastScan
	s.embed = s.lang.embed
	s.markup = s.lang.hasFlag(lfMarkup)
	s.slashCmt = s.p.has(pfSlashCmt)
	s.hashCmt = s.p.has(pfHashCmt)
	s.blankOK = s.p.has(pfBlankNoop)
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
	if !s.degraded && (s.maxLineBytes <= 0 || len(line) <= s.maxLineBytes) {
		// Fast path for ordinary code lines at top level with no carried state.
		if s.fs == fsCode && s.embed == embNone && !s.markup && s.in.depth == 0 && s.st == 0 && (s.hd == nil || s.hd.n == 0) {
			if !s.seenHost && !isBlankLine(line) {
				s.seenHost = true
			}
			dst, s.st = lineCodeFast(s.lang, s.p, dst, line, 0, &s.dels)
			if s.st&^stateExpr != 0 {
				s.updateDegraded(&s.degraded, s.st, &s.in, s.hd)
			}
			return dst
		}
		// Fast path for active heredoc body lines (e.g. Bash <<EOF).
		if s.in.depth == 0 && s.st.inHeredoc() && s.hd != nil && s.hd.n > 0 {
			slot := &s.hd.slots[s.hd.q[0]]
			if end, closed := slot.closeEnd(line); !closed {
				if slot.flags&heredocFlagQuoted != 0 || heredocBodyPlain(s.lang.heredoc, line) {
					if len(line) > 0 {
						dst = append(dst, Span{0, int32(len(line)), String})
					}
					return dst
				}
			} else if end == len(line) {
				if end > 0 {
					dst = append(dst, Span{0, int32(end), String})
				}
				s.hd.close(int(s.hd.q[0]))
				if s.hd.n == 0 {
					s.st &^= stateHeredoc
				}
				return dst
			}
		}
		// Fast path inside a Markdown/Typst fenced code block.
		if s.in.depth == 1 && s.in.frames[0].fc != 0 {
			f0 := &s.in.frames[0]
			if fenceCloses(line, f0.fc, int(f0.fn)) {
				s.in.popTo(0)
				if !s.noEmit {
					first, end := trimBlankBounds(line)
					if first < end {
						dst = append(dst, Span{int32(first), int32(end), Punct})
					}
				}
				s.st &^= stateOpenMask
				return dst
			}
			if f0.lang != nil && f0.lang.fastScan != fsNone && f0.lang.embed == embNone && (f0.hd == nil || f0.hd.n == 0) {
				if f0.lang.fastScan == fsCode {
					dst, f0.state = lineCodeFast(f0.lang, f0.lang.prepared(), dst, line, f0.state, &s.dels)
					return dst
				}
			} else if f0.lang == nil {
				return dst
			}
		}
		if s.in.depth == 0 && (s.hd == nil || s.hd.n == 0) {
			if s.blankOK && s.st == 0 {
				first := 0
				for first < len(line) && (line[first] == ' ' || line[first] == '\t') {
					first++
				}
				if first >= len(line) {
					return dst
				}
				c0 := line[first]
				if s.slashCmt && c0 == '/' && first+1 < len(line) && line[first+1] == '/' {
					dst = append(dst, Span{int32(first), int32(len(line)), Comment})
					if !s.seenHost {
						s.seenHost = true
					}
					return dst
				}
				if s.hashCmt && c0 == '#' && (first+1 >= len(line) || line[first+1] != '!') {
					dst = append(dst, Span{int32(first), int32(len(line)), Comment})
					if !s.seenHost {
						s.seenHost = true
					}
					return dst
				}
			}
			fs := s.fs
			if fs == fsMarkdown {
				first := 0
				for first < len(line) && (line[first] == ' ' || line[first] == '\t') {
					first++
				}
				if first >= len(line) || (line[first] != '`' && line[first] != '~') {
					if !s.seenHost && first < len(line) && line[first] != '\r' {
						s.seenHost = true
					}
					dst = lineMarkdownFast(dst, line)
					return dst
				}
				// Markdown fence opener: bypass the generic embed host scanner.
				if s.st == 0 {
					if ch, run, tag, ok := fenceOpen(line, false); ok {
						s.seenHost = true
						if !s.noEmit {
							bFirst, bEnd := trimBlankBounds(line)
							delimEnd := min(first+run, bEnd)
							if bFirst < delimEnd {
								dst = append(dst, Span{int32(bFirst), int32(delimEnd), Punct})
							}
							tagStart := delimEnd
							for tagStart < bEnd && blank(line[tagStart]) {
								tagStart++
							}
							if tagStart < bEnd {
								dst = append(dst, Span{int32(tagStart), int32(bEnd), String})
							}
						}
						if run > 0xffff {
							s.in.overflow = true
						}
						s.in.push(0, embedFrame{lang: fenceTag(tag), fc: ch, fn: uint16(min(run, 0xffff))})
						s.st &^= stateOpenMask
						return dst
					}
				}
			} else if s.markup && (s.embed == embNone || s.embed == embHtml) {
				origDst := dst
				var lst scanState
				var embedded bool
				dst, lst, embedded = s.lang.lineMarkup(dst, line, s.st, s.maxEmit())
				if embedded && s.embed == embHtml {
					dst, s.st = s.scan(origDst, line, s.st, &s.in, &s.hd, &s.seenHost)
					return dst
				}
				if !s.seenHost && !isBlankLine(line) {
					s.seenHost = true
				}
				s.st = lst
				if s.st != 0 {
					s.updateDegraded(&s.degraded, s.st, &s.in, s.hd)
				}
				return dst
			} else if s.embed == embNone {
				if !s.seenHost && !isBlankLine(line) {
					s.seenHost = true
				}
				switch fs {
				case fsCode:
					dst, s.st = lineCodeFast(s.lang, s.p, dst, line, s.st, &s.dels)
					if s.st&^stateExpr != 0 {
						s.updateDegraded(&s.degraded, s.st, &s.in, s.hd)
					}
					return dst
				case fsCSS:
					dst, s.st = lineCSSFast(s.lang, s.p, dst, line, s.st, &s.dels)
					if s.st&^stateExpr != 0 {
						s.updateDegraded(&s.degraded, s.st, &s.in, s.hd)
					}
					return dst
				case fsJS:
					if !s.lang.hasFlag(lfJSX) || s.st.mode() == modeJS {
						dst, s.st = lineJSFast(s.lang, s.p, dst, line, s.st, &s.dels)
						if s.st&^stateExpr != 0 {
							s.updateDegraded(&s.degraded, s.st, &s.in, s.hd)
						}
						return dst
					}
				case fsJSON:
					dst, s.st = lineJSONFast(s.lang, s.p, dst, line, s.st, &s.dels)
					if s.st&^stateExpr != 0 || (s.hd != nil && s.hd.n > 0) {
						s.updateDegraded(&s.degraded, s.st, &s.in, s.hd)
					}
					return dst
				case fsYAML:
					dst, s.st = lineYAMLFast(s.lang, s.p, dst, line, s.st, &s.dels)
					if s.st&^stateExpr != 0 || (s.hd != nil && s.hd.n > 0) {
						s.updateDegraded(&s.degraded, s.st, &s.in, s.hd)
					}
					return dst
				case fsTOML:
					dst, s.st = lineTOMLFast(s.lang, s.p, dst, line, s.st, &s.dels)
					if s.st&^stateExpr != 0 || (s.hd != nil && s.hd.n > 0) {
						s.updateDegraded(&s.degraded, s.st, &s.in, s.hd)
					}
					return dst
				case fsShell:
					dst, s.st = lineShellFast(s.lang, s.p, dst, line, s.st, &s.dels, &s.hd)
					if s.st&^stateExpr != 0 || (s.hd != nil && s.hd.n > 0) {
						s.updateDegraded(&s.degraded, s.st, &s.in, s.hd)
					}
					return dst
				}
				if s.p.hd == hdNone && !s.lang.hasFlag(lfJSX|lfMarkup) {
					dst, s.st = s.lang.lineJSPrepared(s.p, dst, line, 0, s.st, &s.dels, nil, 0, emitAll)
					if s.st&^stateExpr != 0 {
						s.updateDegraded(&s.degraded, s.st, &s.in, s.hd)
					}
					return dst
				}
			}
		}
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
	if s.buf == nil {
		s.buf = make([]Span, 0, 32)
	}
	s.noEmit = true
	out := s.ScanLine(s.buf[:0], line)
	s.buf = out[:0]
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
	if s.hd != nil && (s.hd.n != 0 || s.hd.used != 0 || s.hd.overflow) {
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
