package crayon

import (
	"strings"
	"unicode/utf8"

	"samouly.fun/twig/crayon/internal/slab"
)

// embedFrame is one open embedded region on a side. The inner language keeps
// its own state, frontmatter flag, and lazy heredoc queue so the host's
// survives the region untouched.
type embedFrame struct {
	lang      *Language
	embed     *embedRule
	close     string
	state     scanState
	fn        uint16 // shortest run of fc that closes the fence
	fc        byte   // fence char, zero unless the region is a fenced code block
	openTag   bool   // true while a multiline <script ...> / <style ...> opener tag hasn't reached '>'
	lineFence bool   // true while inside a whole-line frontmatter fence (e.g. Astro --- ... ---)
	seenHost  bool   // true once a fenced embed-using host has seen a non-blank line or closed a LineFence
	hd        *heredocSet
}

func (f *embedFrame) isTagBody() bool {
	return f.fc == 0 && !f.lineFence && !f.openTag && !isInlineClose(f.close)
}

// embedStack holds nested embedded regions on one side.
//
// Note: Nesting is capped at 2 levels (such as Markdown fence -> Vue -> <script>,
// or ERB <script> -> <%= ... %>). Deeper pushes set overflow = true, marking the
// side degraded.
type embedStack struct {
	frames   [2]embedFrame
	depth    uint8 // 0, 1, or 2
	overflow bool  // true once a push exceeded the 2-level embed stack capacity
}

func (s *embedStack) active() bool {
	return s.depth > 0
}

func (s *embedStack) reset() {
	s.overflow = false
	if s.depth == 0 {
		return
	}
	s.frames[0] = embedFrame{}
	s.frames[1] = embedFrame{}
	s.depth = 0
}

func (s *embedStack) push(level int, f embedFrame) {
	if level < 0 {
		return
	}
	if level >= len(s.frames) {
		s.overflow = true
		return
	}
	s.frames[level] = f
	if level == 0 {
		s.frames[1] = embedFrame{}
	}
	s.depth = uint8(level + 1)
}

func (s *embedStack) popTo(level int) {
	if level < 0 {
		level = 0
	}
	for k := level; k < int(s.depth); k++ {
		if s.frames[k].hd != nil && s.frames[k].hd.overflow {
			s.overflow = true
		}
		s.frames[k] = embedFrame{}
	}
	if s.depth > uint8(level) {
		s.depth = uint8(level)
	}
}

func embedFrameEqual(a, b *embedFrame) bool {
	return a.lang == b.lang &&
		a.embed == b.embed &&
		a.close == b.close &&
		a.state == b.state &&
		a.fn == b.fn &&
		a.fc == b.fc &&
		a.openTag == b.openTag &&
		a.lineFence == b.lineFence &&
		a.seenHost == b.seenHost &&
		heredocSetEqual(a.hd, b.hd)
}

func embedStackEqual(a, b *embedStack) bool {
	if a.overflow || b.overflow {
		return false
	}
	if a.depth != b.depth {
		return false
	}
	for k := uint8(0); k < a.depth; k++ {
		if !embedFrameEqual(&a.frames[k], &b.frames[k]) {
			return false
		}
	}
	return true
}

// lineOpensUnclosedPHP reports whether line opens a PHP tag (`<?php` on a word
// boundary, case-insensitive, or `<?=`) outside HTML comments that remains open
// at end of line.
func lineOpensUnclosedPHP(line string) bool {
	inCmt := false
	for i := 0; i < len(line); {
		if inCmt {
			rel := strings.Index(line[i:], "-->")
			if rel < 0 {
				return false
			}
			i += rel + 3
			inCmt = false
			continue
		}
		rel := strings.IndexByte(line[i:], '<')
		if rel < 0 {
			return false
		}
		i += rel
		if strings.HasPrefix(line[i:], "<!--") {
			inCmt = true
			i += 4
			continue
		}
		openEnd := -1
		if foldAt(line, i, "<?php") {
			if end := i + 5; end == len(line) || !nameByte(line[end]) {
				openEnd = end
			}
		} else if strings.HasPrefix(line[i:], "<?=") {
			openEnd = i + 3
		}
		if openEnd >= 0 {
			closeRel := findEmbedClose(line[openEnd:], 0, "?>", phpLang)
			if closeRel < 0 {
				return true
			}
			i = openEnd + closeRel + 2
			continue
		}
		i++
	}
	return false
}

func (s *Scanner) maxEmit() int {
	if s.noEmit {
		return -1
	}
	return slab.TokenMax
}

func (s *Scanner) emitSpan(dst []Span, start, end int, class Class) []Span {
	if s.noEmit || start >= end || start > slab.TokenMax {
		return dst
	}
	return append(dst, Span{int32(start), int32(end), class})
}

func (s *Scanner) emitTrimmedSpan(dst []Span, src string, class Class) []Span {
	if s.noEmit {
		return dst
	}
	return appendTrimmedSpan(dst, src, class)
}

// scan tokenizes one line with whichever table owns it, suppressing span
// emission when s.noEmit is set or the line exceeds s.maxLineBytes while still
// advancing scanner state accurately.
func (s *Scanner) scan(dst []Span, src string, st scanState, stack *embedStack, hds **heredocSet, seenHost *bool) ([]Span, scanState) {
	prevNoEmit := s.noEmit
	if s.maxLineBytes > 0 && len(src) > s.maxLineBytes {
		s.noEmit = true
	}
	dst, st = s.scanOuter(dst, src, st, stack, hds, seenHost)
	s.noEmit = prevNoEmit
	return dst, st
}

// scanOuter dispatches one line at top level (level 0), handling:
//   - Top-level heredocs
//   - Case A: Markdown/Typst fenced code blocks (frames[0].fc != 0), delegating
//     embed-using fenced languages (```vue, ```html, ```astro, ```erb, etc.) to
//     level 1 using frames[1]
//   - Case B: Template hosts with inline embeds (ERB, EJS, Jinja, Handlebars,
//     Liquid, HEEx, PHP) inside a <script>/<style> tag body, allowing single-line
//     and multiline inline template tags via frames[1]
//   - Normal level-0 host/embed scanning.
func (s *Scanner) scanOuter(dst []Span, src string, st scanState, stack *embedStack, hds **heredocSet, seenHost *bool) ([]Span, scanState) {
	host := s.lang
	if st.inHeredoc() {
		if hds != nil && *hds != nil {
			return (*hds).line(dst, host, src, st, &s.dels, s.maxEmit())
		}
		return dst, st &^ stateHeredoc
	}
	// Case A: top-level fenced code block (``` or ~~~).
	if stack.depth >= 1 && stack.frames[0].fc != 0 {
		f0 := &stack.frames[0]
		if fenceCloses(src, f0.fc, int(f0.fn)) {
			stack.popTo(0)
			dst = s.emitTrimmedSpan(dst, src, String)
			return dst, st &^ stateOpenMask
		}
		if f0.lang == nil {
			return dst, st
		}
		if len(f0.lang.embed) > 0 {
			dst, f0.state = s.scanLevel(dst, f0.lang, src, f0.state, stack, 1, &f0.hd, &f0.seenHost)
			return dst, st
		}
		// Fast path for non-embed languages inside fences (Go, Rust, Python, etc.).
		if f0.state.inHeredoc() {
			if f0.hd != nil {
				dst, f0.state = f0.hd.line(dst, f0.lang, src, f0.state, &s.dels, s.maxEmit())
			} else {
				f0.state &^= stateHeredoc
			}
		} else {
			dst, f0.state = f0.lang.scanLine(dst, src, f0.state, &s.dels, &f0.hd, s.maxEmit())
		}
		return dst, st
	}
	// Case B: template host with inline embeds inside a <script>/<style> tag body.
	if stack.depth >= 1 && stack.frames[0].isTagBody() && host != nil && host.prepared().hasInlineEmbed {
		if stack.depth == 2 {
			return s.scanInlineInTagBody(dst, host, src, st, stack, hds, seenHost)
		}
		return s.scanTagBodyWithInline(dst, host, src, 0, st, stack, hds, seenHost)
	}
	return s.scanLevel(dst, host, src, st, stack, 0, hds, seenHost)
}

// scanInlineInTagBody resumes a multiline inline template embed (frames[1])
// opened inside a <script>/<style> tag body (frames[0]). When the inline embed
// closes on this line, it pops frames[1] and continues scanning the rest of the
// line inside frames[0] via scanTagBodyWithInline.
func (s *Scanner) scanInlineInTagBody(dst []Span, host *Language, src string, st scanState, stack *embedStack, hds **heredocSet, seenHost *bool) ([]Span, scanState) {
	f1 := &stack.frames[1]
	base := 0
	if f1.state.inHeredoc() {
		if f1.hd == nil {
			f1.state &^= stateHeredoc
		} else {
			end, closed := f1.hd.closeEnd(src)
			if !closed {
				dst, f1.state = f1.hd.line(dst, f1.lang, src, f1.state, &s.dels, s.maxEmit())
				return dst, st
			}
			dst = s.emitSpan(dst, 0, end, String)
			f1.hd.close(int(f1.hd.q[0]))
			if f1.hd.n == 0 {
				f1.state &^= stateHeredoc
			}
			if end >= len(src) {
				return dst, st
			}
			base = end
		}
	}
	closeRel := findEmbedClose(src[base:], f1.state, f1.close, f1.lang)
	if closeRel < 0 {
		if f1.lang == nil {
			dst = s.emitSpan(dst, base, len(src), Comment)
			return dst, st
		}
		if f1.state.inHeredoc() {
			dst, f1.state = s.scanHeredocShifted(dst, f1.lang, src, base, len(src), f1.state, f1.hd)
		} else {
			dst, f1.state = s.scanShifted(dst, f1.lang, src, base, len(src), f1.state, &f1.hd)
		}
		return dst, st
	}
	closeAt := base + closeRel
	closeMark := f1.close
	closeStart := inlineCloseTrim(host, src, base, closeAt, closeMark)
	if closeStart > base {
		if f1.lang == nil {
			dst = s.emitSpan(dst, base, closeStart, Comment)
		} else if f1.state.inHeredoc() {
			dst, f1.state = s.scanHeredocShifted(dst, f1.lang, src, base, closeStart, f1.state, f1.hd)
		} else {
			dst, f1.state = s.scanShifted(dst, f1.lang, src, base, closeStart, f1.state, &f1.hd)
		}
	}
	closeEnd := min(closeAt+len(closeMark), len(src))
	dst = s.emitSpan(dst, closeStart, closeEnd, Tag)
	stack.popTo(1)
	if closeEnd >= len(src) {
		return dst, st
	}
	return s.scanTagBodyWithInline(dst, host, src, closeEnd, st, stack, hds, seenHost)
}

// scanTagBodyWithInline scans src[base:] inside an active <script>/<style> tag
// embed (frames[0]) of a template host with inline embeds (ERB, EJS, Jinja,
// Handlebars, Liquid, HEEx, PHP), allowing inline template tags (<%= ... %>,
// <?php ... ?>, {{ ... }}, {% ... %}) inside script/style bodies and pushing
// multiline inline embeds onto frames[1].
func (s *Scanner) scanTagBodyWithInline(dst []Span, host *Language, src string, base int, st scanState, stack *embedStack, hds **heredocSet, seenHost *bool) ([]Span, scanState) {
	f0 := &stack.frames[0]
	if base == 0 && f0.state.inHeredoc() {
		if f0.hd == nil {
			f0.state &^= stateHeredoc
		} else {
			end, closed := f0.hd.closeEnd(src)
			if !closed {
				dst, f0.state = f0.hd.line(dst, f0.lang, src, f0.state, &s.dels, s.maxEmit())
				return dst, st
			}
			dst = s.emitSpan(dst, 0, end, String)
			f0.hd.close(int(f0.hd.q[0]))
			if f0.hd.n == 0 {
				f0.state &^= stateHeredoc
			}
			if end >= len(src) {
				return dst, st
			}
			base = end
		}
	}
	for base < len(src) {
		closeAt := -1
		if !f0.state.inHeredoc() {
			closeAt = closeIndexAfter(src, base, f0.close)
		}
		// Find the leftmost host inline embed opener strictly before closeAt
		// (or anywhere in src[base:] when closeAt < 0).
		searchLimit := len(src)
		if closeAt >= 0 {
			searchLimit = closeAt
		}
		bestIdx := -1
		bestAt := searchLimit
		for i := range host.embed {
			e := &host.embed[i]
			if !isInlineEmbed(e.Open) {
				continue
			}
			eMax := searchLimit - 1
			if bestIdx >= 0 {
				if len(e.Open) > len(host.embed[bestIdx].Open) {
					eMax = bestAt
				} else {
					eMax = bestAt - 1
				}
			}
			if eMax < base {
				continue
			}
			end := min(len(src), eMax+len(e.Open)+1)
			if end-base < len(e.Open) {
				continue
			}
			rel := openAt(src[base:end], e.Open)
			if rel < 0 {
				continue
			}
			at := base + rel
			if at > eMax {
				continue
			}
			if at < bestAt || (at == bestAt && bestIdx >= 0 && len(e.Open) > len(host.embed[bestIdx].Open)) {
				bestIdx = i
				bestAt = at
			}
		}
		if bestIdx >= 0 {
			e := &host.embed[bestIdx]
			if bestAt > base && f0.lang != nil {
				if f0.state.inHeredoc() {
					dst, f0.state = s.scanHeredocShifted(dst, f0.lang, src, base, bestAt, f0.state, f0.hd)
				} else {
					dst, f0.state = s.scanShifted(dst, f0.lang, src, base, bestAt, f0.state, &f0.hd)
				}
			}
			openEnd := bestAt + len(e.Open)
			dst = s.emitSpan(dst, bestAt, openEnd, Tag)
			initSt := scanState(0)
			if e.Lang != nil && e.Lang.regex {
				initSt = stateExpr
			}
			if relClose := findEmbedClose(src[openEnd:], initSt, e.Close, e.Lang); relClose >= 0 {
				closePos := openEnd + relClose
				closeStart := inlineCloseTrim(host, src, openEnd, closePos, e.Close)
				if openEnd < closeStart {
					if e.Lang != nil {
						dst, _ = s.scanShifted(dst, e.Lang, src, openEnd, closeStart, initSt, nil)
					} else {
						dst = s.emitSpan(dst, openEnd, closeStart, Comment)
					}
				}
				closeEnd := min(closePos+len(e.Close), len(src))
				dst = s.emitSpan(dst, closeStart, closeEnd, Tag)
				base = closeEnd
				continue
			}
			// Inline embed stays open past EOL: push onto frames[1].
			stack.push(1, embedFrame{lang: e.Lang, close: e.Close, state: initSt})
			if openEnd < len(src) {
				if e.Lang != nil {
					f1 := &stack.frames[1]
					dst, f1.state = s.scanShifted(dst, e.Lang, src, openEnd, len(src), initSt, &f1.hd)
				} else {
					dst = s.emitSpan(dst, openEnd, len(src), Comment)
				}
			}
			return dst, st
		}
		if closeAt >= 0 {
			if closeAt > base && f0.lang != nil {
				if f0.state.inHeredoc() {
					dst, f0.state = s.scanHeredocShifted(dst, f0.lang, src, base, closeAt, f0.state, f0.hd)
				} else {
					dst, f0.state = s.scanShifted(dst, f0.lang, src, base, closeAt, f0.state, &f0.hd)
				}
			}
			stack.popTo(0)
			return s.scanHostFrom(dst, host, src, closeAt, st, stack, 0, hds, seenHost)
		}
		if f0.lang != nil {
			if f0.state.inHeredoc() {
				dst, f0.state = s.scanHeredocShifted(dst, f0.lang, src, base, len(src), f0.state, f0.hd)
			} else {
				dst, f0.state = s.scanShifted(dst, f0.lang, src, base, len(src), f0.state, &f0.hd)
			}
		}
		return dst, st
	}
	return dst, st
}

// scanLevel tokenizes one line for host at stack level (0 for top-level, 1 for
// an embed-using language inside a Markdown/Typst fence). Its active child, if
// any, lives in stack.frames[level] when int(stack.depth) > level.
func (s *Scanner) scanLevel(dst []Span, host *Language, src string, st scanState, stack *embedStack, level int, hds **heredocSet, seenHost *bool) ([]Span, scanState) {
	if st.inHeredoc() {
		if hds != nil && *hds != nil {
			return (*hds).line(dst, host, src, st, &s.dels, s.maxEmit())
		}
		return dst, st &^ stateHeredoc
	}
	if int(stack.depth) > level {
		in := &stack.frames[level]
		// Multiline opening tag (<script\n setup\n lang="ts"\n>): keep scanning
		// attributes as host markup until '>' closes the opening tag, respecting
		// any open multiline attribute string.
		if in.openTag {
			scanFrom := 0
			if st.inString() {
				if idx := st.rule() - 1; idx >= 0 && idx < len(host.strings) {
					q := host.strings[idx].Quote
					if end := findQuoteClose(src, 0, len(src), q, 0); end >= 0 {
						scanFrom = end + 1
					} else {
						return s.scanShifted(dst, host, src, 0, len(src), st, hds)
					}
				}
			}
			inlineCapable := host != nil && host.prepared().hasInlineEmbed
			gt := findTagEnd(src, scanFrom, inlineCapable)
			tagSlice := src[scanFrom:]
			if gt >= 0 {
				tagSlice = src[scanFrom : gt+1]
			}
			if in.embed != nil {
				if picked := pickEmbedAttrLang(in.embed, tagSlice); picked != nil {
					in.lang = picked
				}
			}
			if gt < 0 {
				return s.scanShifted(dst, host, src, 0, len(src), st, hds)
			}
			openEnd := gt + 1
			if selfClosingAt(src, scanFrom, gt) {
				stack.popTo(level)
				dst, st = s.scanShifted(dst, host, src, 0, openEnd, st, hds)
				if openEnd < len(src) {
					return s.scanHostFrom(dst, host, src, openEnd, st, stack, level, hds, seenHost)
				}
				return dst, st
			}
			in.openTag = false
			in.embed = nil
			dst, st = s.scanShifted(dst, host, src, 0, openEnd, st, hds)
			if openEnd >= len(src) {
				return dst, st
			}
			if level == 0 && inlineCapable {
				return s.scanTagBodyWithInline(dst, host, src, openEnd, st, stack, hds, seenHost)
			}
			// Check whether the body also closes on the same line after '>'.
			if relClose := findEmbedClose(src[openEnd:], 0, in.close, in.lang); relClose >= 0 {
				closeAt := openEnd + relClose
				if openEnd < closeAt {
					dst, _ = s.scanShifted(dst, in.lang, src, openEnd, closeAt, 0, nil)
				}
				stack.popTo(level)
				return s.scanHostFrom(dst, host, src, closeAt, st, stack, level, hds, seenHost)
			}
			dst, in.state = s.scanShifted(dst, in.lang, src, openEnd, len(src), 0, &in.hd)
			return dst, st
		}
		if in.lineFence {
			if in.state&stateOpenMask == 0 && !in.state.inHeredoc() && isTrimmedLine(src, in.close) {
				stack.popTo(level)
				if seenHost != nil {
					*seenHost = true
				}
				dst = s.emitTrimmedSpan(dst, src, Punct)
				return dst, st &^ stateOpenMask
			}
			if in.lang != nil {
				if in.state.inHeredoc() {
					if in.hd != nil {
						dst, in.state = in.hd.line(dst, in.lang, src, in.state, &s.dels, s.maxEmit())
					} else {
						in.state &^= stateHeredoc
					}
				} else {
					dst, in.state = in.lang.scanLine(dst, src, in.state, &s.dels, &in.hd, s.maxEmit())
				}
			}
			return dst, st
		}
		if in.fc != 0 {
			if !fenceCloses(src, in.fc, int(in.fn)) {
				if in.lang != nil {
					if in.state.inHeredoc() {
						if in.hd != nil {
							dst, in.state = in.hd.line(dst, in.lang, src, in.state, &s.dels, s.maxEmit())
						} else {
							in.state &^= stateHeredoc
						}
					} else {
						dst, in.state = in.lang.scanLine(dst, src, in.state, &s.dels, &in.hd, s.maxEmit())
					}
				}
				return dst, st
			}
			// A fence closer is never an opener. Emit the closing fence run as
			// a String without running markdown's triple-backtick rule so 6+
			// backtick closers cannot leave host stateTriple stuck open.
			stack.popTo(level)
			dst = s.emitTrimmedSpan(dst, src, String)
			return dst, st &^ stateOpenMask
		}
		// Embedded heredoc closing on the same line as an inline close marker
		// (e.g. PHP `EOT; ?> <p>hi</p>`): close the heredoc prefix first, then
		// check the suffix for `?>` or normal embedded code.
		base := 0
		if in.state.inHeredoc() {
			if in.hd == nil {
				in.state &^= stateHeredoc
			} else {
				end, closed := in.hd.closeEnd(src)
				if !closed {
					dst, in.state = in.hd.line(dst, in.lang, src, in.state, &s.dels, s.maxEmit())
					return dst, st
				}
				dst = s.emitSpan(dst, 0, end, String)
				in.hd.close(int(in.hd.q[0]))
				if in.hd.n == 0 {
					in.state &^= stateHeredoc
				}
				if end >= len(src) {
					return dst, st
				}
				base = end
			}
		}
		closeRel := findEmbedClose(src[base:], in.state, in.close, in.lang)
		if closeRel < 0 {
			if in.lang == nil {
				dst = s.emitSpan(dst, base, len(src), Comment)
				return dst, st
			}
			if in.state.inHeredoc() {
				dst, in.state = s.scanHeredocShifted(dst, in.lang, src, base, len(src), in.state, in.hd)
			} else {
				dst, in.state = s.scanShifted(dst, in.lang, src, base, len(src), in.state, &in.hd)
			}
			return dst, st
		}
		closeAt := base + closeRel
		closeMark := in.close
		inlineClose := isInlineClose(closeMark)
		closeStart := closeAt
		if inlineClose {
			closeStart = inlineCloseTrim(host, src, base, closeAt, closeMark)
		}
		if closeStart > base {
			if in.lang == nil {
				dst = s.emitSpan(dst, base, closeStart, Comment)
			} else if in.state.inHeredoc() {
				dst, in.state = s.scanHeredocShifted(dst, in.lang, src, base, closeStart, in.state, in.hd)
			} else {
				dst, in.state = s.scanShifted(dst, in.lang, src, base, closeStart, in.state, &in.hd)
			}
		}
		stack.popTo(level)
		if inlineClose {
			closeEnd := min(closeAt+len(closeMark), len(src))
			dst = s.emitSpan(dst, closeStart, closeEnd, Tag)
			if closeEnd < len(src) {
				return s.scanHostFrom(dst, host, src, closeEnd, st, stack, level, hds, seenHost)
			}
			return dst, st
		}
		return s.scanHostFrom(dst, host, src, closeAt, st, stack, level, hds, seenHost)
	}
	if host != nil && len(host.embed) > 0 {
		return s.scanHostFrom(dst, host, src, 0, st, stack, level, hds, seenHost)
	}
	if seenHost != nil && !*seenHost && !isBlankLine(src) {
		*seenHost = true
	}
	return host.scanLine(dst, src, st, &s.dels, hds, s.maxEmit())
}

func appendTrimmedSpan(dst []Span, src string, class Class) []Span {
	first := 0
	for first < len(src) && blank(src[first]) {
		first++
	}
	end := len(src)
	for end > first && blank(src[end-1]) {
		end--
	}
	if first < end && first <= slab.TokenMax {
		dst = append(dst, Span{int32(first), int32(end), class})
	}
	return dst
}

func isBlankLine(src string) bool {
	for i := 0; i < len(src); i++ {
		if !blank(src[i]) {
			return false
		}
	}
	return true
}

func isTrimmedLine(src, want string) bool {
	if want == "" {
		return false
	}
	first := 0
	for first < len(src) && blank(src[first]) {
		first++
	}
	end := len(src)
	for end > first && blank(src[end-1]) {
		end--
	}
	return end-first == len(want) && src[first:end] == want
}

func shiftSpans(dst []Span, from, delta int) {
	if delta == 0 {
		return
	}
	for k := from; k < len(dst); k++ {
		dst[k].Start += int32(delta)
		dst[k].End += int32(delta)
	}
}

func isInlineEmbed(open string) bool {
	if len(open) < 2 {
		return false
	}
	switch open[0] {
	case '<':
		return open[1] == '?' || open[1] == '%'
	case '{':
		return open[1] == '{' || open[1] == '%' || open[1] == '#'
	}
	return false
}

func isInlineClose(closeMark string) bool {
	switch closeMark {
	case "?>", "%>", "}}", "}}}", "%}", "#}", "--}}":
		return true
	}
	return false
}

// inlineCloseTrim extends closeAt left by 1 byte when a template closing
// delimiter carries a whitespace-trim sigil (-%>, _%>, -%}, -}}, -#}, ~}}, ~}}}).
// `_%>` is restricted to EJS and guarded against trailing identifier underscores
// (`foo_%>`), and `-` never splits a decrement operator (`--%>`, `--}}`).
func inlineCloseTrim(host *Language, src string, bodyStart, closeAt int, closeMark string) int {
	if closeAt <= bodyStart {
		return closeAt
	}
	prev := src[closeAt-1]
	notDoubleDash := closeAt-2 < bodyStart || src[closeAt-2] != '-'
	switch closeMark {
	case "%>":
		if prev == '-' && notDoubleDash {
			return closeAt - 1
		}
		if prev == '_' && host == ejsLang && (closeAt-2 < bodyStart || !isIdentCont(src[closeAt-2])) {
			return closeAt - 1
		}
	case "%}", "#}":
		if prev == '-' && notDoubleDash {
			return closeAt - 1
		}
	case "}}":
		if (prev == '-' && notDoubleDash) || prev == '~' {
			return closeAt - 1
		}
	case "}}}":
		if prev == '~' {
			return closeAt - 1
		}
	}
	return closeAt
}

// scanShifted scans src[from:to] with lang, shifting every emitted span by from.
func (s *Scanner) scanShifted(dst []Span, lang *Language, src string, from, to int, st scanState, hds **heredocSet) ([]Span, scanState) {
	if from >= to || lang == nil {
		return dst, st
	}
	me := -1
	if !s.noEmit {
		me = slab.TokenMax - from
	}
	prev := len(dst)
	dst, st = lang.scanLine(dst, src[from:to], st, &s.dels, hds, me)
	if prev < len(dst) {
		shiftSpans(dst, prev, from)
	}
	return dst, st
}

// scanHeredocShifted scans src[from:to] through hd, shifting every emitted span by from.
func (s *Scanner) scanHeredocShifted(dst []Span, lang *Language, src string, from, to int, st scanState, hd *heredocSet) ([]Span, scanState) {
	if hd == nil {
		return dst, st &^ stateHeredoc
	}
	me := -1
	if !s.noEmit {
		me = slab.TokenMax - from
	}
	prev := len(dst)
	dst, st = hd.line(dst, lang, src[from:to], st, &s.dels, me)
	if prev < len(dst) {
		shiftSpans(dst, prev, from)
	}
	return dst, st
}

// scanHostFrom scans src[base:] in host mode, handling zero, one, or many
// inline or multiline embedded regions on the same line while keeping host
// scanner state intact across segments.
func (s *Scanner) scanHostFrom(dst []Span, host *Language, src string, base int, st scanState, stack *embedStack, level int, hds **heredocSet, seenHost *bool) ([]Span, scanState) {
	if len(src) == 0 || base >= len(src) {
		if base == 0 {
			return host.scanLine(dst, src, st, &s.dels, hds, s.maxEmit())
		}
		return dst, st
	}
	inlineCapable := host.prepared().hasInlineEmbed
	for base < len(src) {
		if st.inBlock() {
			if seenHost != nil && !*seenHost && !isBlankLine(src[base:]) {
				*seenHost = true
			}
			if host.block[1] != "" {
				if k := strings.Index(src[base:], host.block[1]); k >= 0 {
					end := base + k + len(host.block[1])
					dst, st = s.scanShifted(dst, host, src, base, end, st, hds)
					base = end
					continue
				}
			}
			return s.scanShifted(dst, host, src, base, len(src), st, hds)
		}
		if st.raw() && host.markup {
			if seenHost != nil && !*seenHost && !isBlankLine(src[base:]) {
				*seenHost = true
			}
			// Inside an open <![CDATA[ ... ]]> block, do not match embed tags.
			if k := strings.Index(src[base:], "]]>"); k >= 0 {
				end := base + k + 3
				dst, st = s.scanShifted(dst, host, src, base, end, st, hds)
				base = end
				continue
			}
			return s.scanShifted(dst, host, src, base, len(src), st, hds)
		}
		inStr := st.inString()
		if inStr && !inlineCapable {
			if seenHost != nil && !*seenHost && !isBlankLine(src[base:]) {
				*seenHost = true
			}
			return s.scanShifted(dst, host, src, base, len(src), st, hds)
		}

		// When inside an open host attribute string (e.g. `<a href="<?= $a ?>/<?= $b ?>">`),
		// only allow inline embeds (<?php, <?=, <%=) that appear BEFORE the string closes.
		strClose := -1
		if inStr {
			if idx := st.rule() - 1; idx >= 0 && idx < len(host.strings) {
				q := host.strings[idx].Quote
				if end := findQuoteClose(src, base, len(src), q, 0); end >= 0 {
					strClose = end
				}
			}
		}

		// Pick the leftmost embed opener in src[base:] that is not hidden inside
		// a host comment (<!-- <script> -->) or attribute string (<input placeholder="<script>">).
		bestIdx := -1
		bestAt := len(src) + 1
		var bestPicked *Language
		var bestFC byte
		var bestFN int
		inTag := st.inTag()
		limit := len(src) - base
		if inStr && strClose >= 0 && strClose-base < limit {
			limit = strClose - base
		}
		for i := range host.embed {
			e := &host.embed[i]
			if inStr && !isInlineEmbed(e.Open) {
				continue
			}
			if e.Fence && base != 0 {
				continue
			}
			if e.LineFence && (base != 0 || (seenHost != nil && *seenHost)) {
				continue
			}
			eLimit := limit
			if bestIdx >= 0 {
				if len(e.Open) > len(host.embed[bestIdx].Open) {
					eLimit = min(eLimit, bestAt)
				} else {
					eLimit = min(eLimit, bestAt-1)
				}
			}
			picked, fc, fn, at, matched := e.matchUncommented(host, src[base:], inStr, inTag, eLimit)
			if matched && (at < bestAt || (at == bestAt && bestIdx >= 0 && len(e.Open) > len(host.embed[bestIdx].Open))) {
				bestIdx = i
				bestAt = at
				bestPicked = picked
				bestFC = fc
				bestFN = fn
			}
		}
		if inStr && strClose >= 0 && (bestIdx < 0 || base+bestAt > strClose) {
			if seenHost != nil && !*seenHost {
				*seenHost = true
			}
			// Close the open host attribute string first so tags after it
			// (e.g. `<a href="..."><script>`) can be seen with inStr == false.
			dst, st = s.scanShifted(dst, host, src, base, strClose+1, st, hds)
			base = strClose + 1
			continue
		}
		if bestIdx < 0 {
			if seenHost != nil && !*seenHost && !isBlankLine(src[base:]) {
				*seenHost = true
			}
			return s.scanShifted(dst, host, src, base, len(src), st, hds)
		}
		if bestFC != 0 {
			if seenHost != nil {
				*seenHost = true
			}
			dst = s.emitTrimmedSpan(dst, src, String)
			if bestFN > 0xffff {
				stack.overflow = true
			}
			stack.push(level, embedFrame{lang: bestPicked, fc: bestFC, fn: uint16(min(bestFN, 0xffff))})
			return dst, st &^ stateOpenMask
		}

		e := &host.embed[bestIdx]
		if e.LineFence {
			dst = s.emitTrimmedSpan(dst, src, Punct)
			stack.push(level, embedFrame{lang: bestPicked, close: e.Close, lineFence: true})
			return dst, st &^ stateOpenMask
		}
		if seenHost != nil {
			*seenHost = true
		}
		absAt := base + bestAt
		if isInlineEmbed(e.Open) {
			if absAt > base {
				dst, st = s.scanShifted(dst, host, src, base, absAt, st, hds)
			}
			openEnd := absAt + len(e.Open)
			dst = s.emitSpan(dst, absAt, openEnd, Tag)
			initSt := scanState(0)
			if bestPicked != nil && bestPicked.regex {
				initSt = stateExpr
			}
			if relClose := findEmbedClose(src[openEnd:], initSt, e.Close, bestPicked); relClose >= 0 {
				closeAt := openEnd + relClose
				closeStart := inlineCloseTrim(host, src, openEnd, closeAt, e.Close)
				if openEnd < closeStart {
					if bestPicked != nil {
						dst, _ = s.scanShifted(dst, bestPicked, src, openEnd, closeStart, initSt, nil)
					} else {
						// Comment embed like <%# ... %> or {# ... #} has Lang == nil.
						dst = s.emitSpan(dst, openEnd, closeStart, Comment)
					}
				}
				closeEnd := min(closeAt+len(e.Close), len(src))
				dst = s.emitSpan(dst, closeStart, closeEnd, Tag)
				base = closeEnd
				continue
			}
			stack.push(level, embedFrame{lang: bestPicked, close: e.Close, state: initSt})
			if openEnd < len(src) {
				if bestPicked != nil {
					in := &stack.frames[level]
					dst, in.state = s.scanShifted(dst, bestPicked, src, openEnd, len(src), initSt, &in.hd)
				} else {
					dst = s.emitSpan(dst, openEnd, len(src), Comment)
				}
			}
			return dst, st
		}

		// HTML tag embed (<script ...> or <style ...>).
		gt := findTagEnd(src, absAt+len(e.Open), inlineCapable)
		if gt < 0 {
			// Opening tag spans multiple lines: keep scanning attributes as
			// host markup until '>' arrives on a later line.
			dst, st = s.scanShifted(dst, host, src, base, len(src), st, hds)
			stack.push(level, embedFrame{lang: bestPicked, embed: e, close: e.Close, openTag: true})
			return dst, st
		}
		openEnd := gt + 1
		if selfClosingAt(src, absAt, gt) {
			dst, st = s.scanShifted(dst, host, src, base, openEnd, st, hds)
			base = openEnd
			continue
		}
		dst, st = s.scanShifted(dst, host, src, base, openEnd, st, hds)
		if level == 0 && inlineCapable {
			stack.push(level, embedFrame{lang: bestPicked, close: e.Close})
			if openEnd < len(src) {
				return s.scanTagBodyWithInline(dst, host, src, openEnd, st, stack, hds, seenHost)
			}
			return dst, st
		}
		if relClose := findEmbedClose(src[openEnd:], 0, e.Close, bestPicked); relClose >= 0 {
			closeAt := openEnd + relClose
			if openEnd < closeAt {
				dst, _ = s.scanShifted(dst, bestPicked, src, openEnd, closeAt, 0, nil)
			}
			if cgt := findTagEnd(src, closeAt+len(e.Close), inlineCapable); cgt >= 0 {
				dst, st = s.scanShifted(dst, host, src, closeAt, cgt+1, st, hds)
				base = cgt + 1
				continue
			}
			return s.scanShifted(dst, host, src, closeAt, len(src), st, hds)
		}
		stack.push(level, embedFrame{lang: bestPicked, close: e.Close})
		if openEnd < len(src) {
			in := &stack.frames[level]
			dst, in.state = s.scanShifted(dst, bestPicked, src, openEnd, len(src), 0, &in.hd)
		}
		return dst, st
	}
	return dst, st
}

// pickEmbedAttrLang inspects attributes on tagSlice and returns an override
// language when lang="..." or <script type="..."> selects one, or nil.
func pickEmbedAttrLang(e *embedRule, tagSlice string) *Language {
	if e.Attr != "" && len(e.ByAttr) > 0 {
		if v, ok := attrValue(tagSlice, e.Attr); ok {
			if l := lookupFold(e.ByAttr, v); l != nil {
				return l
			}
		}
	}
	if foldAt(e.Open, 0, "<script") {
		if v, ok := attrValue(tagSlice, "type"); ok {
			switch {
			case strings.EqualFold(v, "application/json"),
				strings.EqualFold(v, "application/ld+json"),
				strings.EqualFold(v, "importmap"):
				return jsonLang
			case strings.EqualFold(v, "text/typescript"),
				strings.EqualFold(v, "application/typescript"):
				return typescriptLang
			}
		}
	}
	return nil
}

// lookupFold looks up v in a small lowercase-keyed map without allocating.
func lookupFold(m map[string]*Language, v string) *Language {
	if l, ok := m[v]; ok {
		return l
	}
	if len(v) > 32 {
		return nil
	}
	var buf [32]byte
	for i := range len(v) {
		buf[i] = lowerASCII(v[i])
	}
	return m[string(buf[:len(v)])]
}

// matchUncommented reports the leftmost occurrence of e in src at or before
// limit that does not sit inside a host block comment (such as <!-- <script> -->)
// or attribute value.
func (e *embedRule) matchUncommented(host *Language, src string, inStr, inTag bool, limit int) (*Language, byte, int, int, bool) {
	if limit < 0 {
		return nil, 0, 0, 0, false
	}
	if e.Fence {
		if ch, run, tag, ok := fenceOpen(src, e.BacktickOnly); ok {
			return fenceTag(tag), ch, run, 0, true
		}
		return nil, 0, 0, 0, false
	}
	if e.LineFence {
		if !inStr && !inTag && isTrimmedLine(src, e.Open) {
			return e.Lang, 0, 0, 0, true
		}
		return nil, 0, 0, 0, false
	}
	inline := isInlineEmbed(e.Open)
	// Bound the search slice to avoid scanning past limit, retaining one extra
	// byte so openAt can still test the trailing nameByte boundary.
	searchEnd := len(src)
	if maxEnd := limit + len(e.Open) + 1; maxEnd < searchEnd {
		searchEnd = maxEnd
	}
	searchFrom := 0
	var hidden hostHiddenScanner
	for searchFrom <= limit && searchFrom < searchEnd {
		rel := openAt(src[searchFrom:searchEnd], e.Open)
		if rel < 0 {
			return nil, 0, 0, 0, false
		}
		at := searchFrom + rel
		if at > limit {
			return nil, 0, 0, 0, false
		}
		if !inStr && host != nil && at > 0 {
			if !hidden.init {
				hidden.reset(host, !inline, inTag)
			}
			if hidden.advanceTo(src, at) {
				searchFrom = at + len(e.Open)
				continue
			}
		}
		if inline {
			return e.Lang, 0, 0, at, true
		}
		// Inspect attributes only within this opening tag so a later tag
		// on the same line cannot influence this region's language.
		tagEnd := len(src)
		if gt := findTagEnd(src, at+len(e.Open), host != nil && host.prepared().hasInlineEmbed); gt >= 0 {
			tagEnd = gt + 1
		}
		if picked := pickEmbedAttrLang(e, src[at:tagEnd]); picked != nil {
			return picked, 0, 0, at, true
		}
		return e.Lang, 0, 0, at, true
	}
	return nil, 0, 0, 0, false
}

// hostHiddenScanner incrementally tracks whether monotonically increasing byte
// offsets on a host line sit inside a host block comment (<!-- ... -->), a
// CDATA block (<![CDATA[ ... ]]>), or — when checkAttr is true (for tag embeds
// like <script>/<style>) — inside a quoted attribute value of an earlier or
// multiline-continued tag (e.g. `<input\n placeholder="<script>">`).
//
// Scanning monotonically keeps matchUncommented O(N) even when a single line
// contains thousands of hidden embed openers inside a comment or attribute.
type hostHiddenScanner struct {
	open      string
	closeMark string
	pos       int
	attrQuote byte
	hasBlock  bool
	heex      bool
	checkAttr bool
	inTag     bool
	inCmt     bool
	inCDATA   bool
	init      bool
}

func (h *hostHiddenScanner) reset(host *Language, checkAttr, inTag bool) {
	h.init = true
	h.pos = 0
	h.attrQuote = 0
	h.checkAttr = checkAttr
	h.inTag = inTag
	h.inCmt = false
	h.inCDATA = false
	if host == nil {
		h.open = ""
		h.closeMark = ""
		h.hasBlock = false
		h.heex = false
		return
	}
	h.open, h.closeMark = host.block[0], host.block[1]
	h.hasBlock = h.open != "" && h.closeMark != ""
	h.heex = host.prepared().heex
}

// advanceTo advances h monotonically to target and reports whether target sits
// inside a hidden host region. Callers must pass strictly increasing targets
// and stop calling advanceTo once it returns false.
func (h *hostHiddenScanner) advanceTo(src string, target int) bool {
	if target <= 0 {
		return false
	}
	if !h.checkAttr && !h.inCmt && !h.inCDATA && h.attrQuote == 0 &&
		(!h.hasBlock || !strings.Contains(src[h.pos:target], h.open)) &&
		!strings.Contains(src[h.pos:target], "<![CDATA[") {
		h.pos = target
		return false
	}
	for h.pos < target {
		if h.inCmt {
			rel := strings.Index(src[h.pos:target], h.closeMark)
			if rel < 0 {
				if next := target - (len(h.closeMark) - 1); next > h.pos {
					h.pos = next
				}
				return true
			}
			h.pos += rel + len(h.closeMark)
			h.inCmt = false
			continue
		}
		if h.inCDATA {
			rel := strings.Index(src[h.pos:target], "]]>")
			if rel < 0 {
				if next := target - 2; next > h.pos {
					h.pos = next
				}
				return true
			}
			h.pos += rel + 3
			h.inCDATA = false
			continue
		}
		if h.attrQuote != 0 {
			rel := strings.IndexByte(src[h.pos:target], h.attrQuote)
			if rel < 0 {
				h.pos = target
				return h.checkAttr
			}
			h.pos += rel + 1
			h.attrQuote = 0
			continue
		}
		k := h.pos
		c := src[k]
		if !h.inTag && h.hasBlock && c == h.open[0] && k+len(h.open) <= target && strings.HasPrefix(src[k:], h.open) {
			h.inCmt = true
			h.pos = k + len(h.open)
			continue
		}
		if !h.inTag && c == '<' && k+len("<![CDATA[") <= target && strings.HasPrefix(src[k:], "<![CDATA[") {
			h.inCDATA = true
			h.pos = k + len("<![CDATA[")
			continue
		}
		if !h.inTag && c == '<' && k+1 < target {
			next := src[k+1]
			if isIdentStart(next) || next == '/' {
				h.inTag = true
				h.pos = k + 2
				continue
			}
			if (next == '!' || next == '?') && k+2 < target && isIdentStart(src[k+2]) {
				h.inTag = true
				h.pos = k + 2
				continue
			}
			if h.heex && (next == '.' || next == ':') && k+2 < target && isIdentStart(src[k+2]) {
				h.inTag = true
				h.pos = k + 2
				continue
			}
		}
		if h.inTag {
			if c == '"' || c == '\'' {
				if rel := strings.IndexByte(src[k+1:target], c); rel >= 0 {
					h.pos = k + 1 + rel + 1
					continue
				}
				// target falls inside this attribute string.
				h.attrQuote = c
				h.pos = target
				return h.checkAttr
			}
			if c == '?' && k+1 < target && src[k+1] == '>' {
				h.inTag = false
				h.pos = k + 2
				continue
			}
			if c == '>' {
				h.inTag = false
			}
		}
		h.pos = k + 1
	}
	return h.inCmt || h.inCDATA
}

// findTagEnd returns the index of the first unquoted '>' at or after from,
// skipping quoted attribute values (with literal backslashes, per HTML/XML) so
// `<script title="a>b">` and `<script data-re="foo\">` close accurately. When
// inlineCapable is true, balanced inline template embeds (`<% ... %>`,
// `<? ... ?>`, `{{ ... }}`, `{% ... %}`, `{# ... #}`) are also stepped over so
// `>` inside `<script <%= attr %>>` does not close the tag early.
func findTagEnd(src string, from int, inlineCapable bool) int {
	n := len(src)
	for k := from; k < n; k++ {
		c := src[k]
		if inlineCapable && k+1 < n {
			if c == '<' && (src[k+1] == '%' || src[k+1] == '?') {
				closeMark := "%>"
				if src[k+1] == '?' {
					closeMark = "?>"
				}
				if end := strings.Index(src[k+2:], closeMark); end >= 0 {
					k = k + 2 + end + len(closeMark) - 1
					continue
				}
				return -1
			}
			if c == '{' {
				var closeMark string
				openLen := 2
				switch src[k+1] {
				case '{':
					if k+4 < n && src[k+2] == '!' && src[k+3] == '-' && src[k+4] == '-' {
						closeMark = "--}}"
						openLen = 5
					} else if k+2 < n && src[k+2] == '{' {
						closeMark = "}}}"
						openLen = 3
					} else {
						closeMark = "}}"
					}
				case '%':
					closeMark = "%}"
				case '#':
					closeMark = "#}"
				}
				if closeMark != "" {
					if end := strings.Index(src[k+openLen:], closeMark); end >= 0 {
						k = k + openLen + end + len(closeMark) - 1
						continue
					}
					return -1
				}
			}
		}
		switch c {
		case '"', '\'':
			end := findQuoteClose(src, k+1, n, c, 0)
			if end < 0 {
				return -1
			}
			k = end
		case '>':
			return k
		}
	}
	return -1
}

// findEmbedClose finds where closeMark ends an embedded region on src. For
// inline embeds (`?>`, `%>`, `}}`, etc.), quoted strings (including multiline,
// triple-quoted, double-escaped, pair, and interpolated strings), multiline
// string interpolations, block comments, Ruby `=begin` and `?<char>` literals,
// regex literals, PHP 8 `#[...]` attributes, line comments, and open heredocs
// are respected so `echo "?>";` and regexes like `/%>/` do not close early
// while `<?php // don't ?>` closes cleanly.
func findEmbedClose(src string, st scanState, closeMark string, innerLang *Language) int {
	if closeMark == "" {
		return -1
	}
	if !isInlineClose(closeMark) {
		return closeIndexAfter(src, 0, closeMark)
	}
	if innerLang == nil {
		// Comment embed (e.g. `<%# don't break %>`, `{# ... #}`, `{{!-- ... --}}`):
		// no code strings or inner comments.
		return strings.Index(src, closeMark)
	}
	if st.inHeredoc() {
		return -1
	}
	p := innerLang.prepared()
	k := 0
	if st.inBlock() {
		if p.hasBlock {
			if p.nest {
				end, d := scanBlockNested(src, 0, p.blockOpen, p.blockClose, st.cDepth())
				if d != 0 {
					return -1
				}
				k = end
			} else {
				end := strings.Index(src, p.blockClose)
				if end < 0 {
					return -1
				}
				k = end + len(p.blockClose)
			}
		} else {
			return -1
		}
	} else if st.inString() && !st.raw() {
		if st.inInterp() {
			_, openCh, closeCh, bc := openInterpConfig(st, p.strings)
			closeAt, closeEnd, _ := scanMultilineInterpClose(src, 0, st.interpBrace(), openCh, closeCh, bc, p.lcSlash, p.lcHash, p.hasCBlock, p.hashSpace)
			if closeAt < 0 {
				return -1
			}
			k = closeEnd
		}
		// Resume an open multiline string (e.g. Elixir """...""" or PHP "...")
		// before looking for an inline close marker.
		if idx := st.rule() - 1; idx >= 0 && idx < len(p.strings) {
			rule := &p.strings[idx]
			ik := rule.Interp
			if st.isInterp() {
				ik = interpBrace
			}
			triple := st.triple()
			scanRule := rule
			if triple && p.lits&litRawTriple != 0 {
				scanRule = &stringRule{Quote: rule.Quote, MultiLine: true, Repeat: true, Interp: rule.Interp}
			}
			end, closed, _ := scanString(src, k, scanRule, triple, ik, p.lits, p.lcSlash, p.hasCBlock)
			if !closed {
				return -1
			}
			k = end
		}
	}
	if k == 0 && innerLang == rubyLang && startsLineWord(src, "=begin") {
		return -1
	}
	n := len(src)
	for k < n {
		c := src[k]
		// Ruby character literals (?a, ?', ?", ?#, ?\n) must not open strings or comments.
		if p.lits&litRuby != 0 && c == '?' && k+1 < n && !isSpaceByte(src[k+1]) && src[k+1] != '\r' &&
			(k == 0 || (!isIdentCont(src[k-1]) && src[k-1] != ')' && src[k-1] != ']')) {
			if src[k+1] == '\\' && k+2 < n {
				k += 1 + escapeLen(src, k+1, n, '\\')
				continue
			}
			_, w := utf8.DecodeRuneInString(src[k+1:])
			end := k + 1 + w
			if end == n || !isIdentCont(src[end]) {
				k = end
				continue
			}
		}
		if c < 128 && p.quote[c] != 0 {
			rule := &p.strings[p.quote[c]-1]
			open, triple := 1, false
			if rule.Repeat && k+2 < n && src[k+1] == c && src[k+2] == c {
				open, triple = 3, true
			}
			if rule.Pair {
				if k+1 >= n || src[k+1] != c {
					open = 0
				} else {
					open = 2
				}
			}
			if open > 0 {
				scanRule := rule
				if triple && p.lits&litRawTriple != 0 {
					scanRule = &stringRule{Quote: rule.Quote, MultiLine: true, Repeat: true, Interp: rule.Interp}
				}
				end, closed, _ := scanString(src, k+open, scanRule, triple, rule.Interp, p.lits, p.lcSlash, p.hasCBlock)
				if !closed {
					return -1
				}
				k = end
				continue
			}
		}
		if c == '/' && k+1 < n {
			if p.hasCBlock && src[k+1] == '*' {
				end := strings.Index(src[k+2:], "*/")
				if end < 0 {
					return -1
				}
				k = k + 2 + end + 2
				continue
			}
			if p.lcSlash && src[k+1] == '/' {
				// Inline close marker terminates a `//` single-line comment.
				if rel := strings.Index(src[k+2:], closeMark); rel >= 0 {
					return k + 2 + rel
				}
				return -1
			}
			if p.regex && src[k+1] != '=' && exprOKAt(src, k, st) {
				if end, ok := scanRegex(src, k+1); ok {
					k = end
					continue
				}
			}
		}
		if p.lcHash && c == '#' {
			// Guard PHP 8 attributes (`#[Attr("?>")]`) and hashSpace languages.
			attr := p.attrs && k+1 < n && src[k+1] == '['
			hashOK := !p.hashSpace || k == 0 || isSpaceByte(src[k-1]) ||
				(p.vars && (src[k-1] == ';' || src[k-1] == '|' || src[k-1] == '&' || src[k-1] == '(' || src[k-1] == ')'))
			if !attr && hashOK {
				// Inline close marker terminates a `#` comment even if the comment
				// holds apostrophes.
				if rel := strings.Index(src[k+1:], closeMark); rel >= 0 {
					return k + 1 + rel
				}
				return -1
			}
		}
		if c == closeMark[0] && strings.HasPrefix(src[k:], closeMark) {
			return k
		}
		k++
	}
	return -1
}

// openAt is where an embed's opener starts, or -1. Markup opens the same region
// in any case; openers ending in a name byte (`<script`, `<?php`) require a
// word boundary so `<scripting` opens none, while punctuation-ended openers
// (`<?=`, `<%=`, `<%`, `<%#`) match directly before identifiers (`<?=foo()?>`).
func openAt(src, open string) int {
	if open == "" || len(open) > len(src) {
		return -1
	}
	needBoundary := nameByte(open[len(open)-1])
	first := open[0]
	if !isASCIILetter(first) {
		limit := len(src) - len(open)
		for i := 0; i <= limit; {
			rel := strings.IndexByte(src[i:limit+1], first)
			if rel < 0 {
				return -1
			}
			i += rel
			if foldAt(src, i, open) {
				if !needBoundary {
					return i
				}
				if j := i + len(open); j == len(src) || !nameByte(src[j]) {
					return i
				}
			}
			i++
		}
		return -1
	}
	for i := 0; i+len(open) <= len(src); i++ {
		if !foldAt(src, i, open) {
			continue
		}
		if !needBoundary {
			return i
		}
		if j := i + len(open); j == len(src) || !nameByte(src[j]) {
			return i
		}
	}
	return -1
}

// selfClosingAt reports whether the tag spanning src[off..gt] ends with "/>",
// making it an empty element that opens no embedded region.
func selfClosingAt(src string, off, gt int) bool {
	if off < 0 || gt < off || gt >= len(src) {
		return false
	}
	end := gt
	for end > off && blank(src[end-1]) {
		end--
	}
	return end > off && src[end-1] == '/'
}

// closeIndexAfter returns the byte index where close appears at or after off
// (ASCII case-insensitively), guarding tag closers (`</script`) against longer
// names (`</scripting>`), or -1.
func closeIndexAfter(src string, off int, close string) int {
	if close == "" || off < 0 || off+len(close) > len(src) {
		return -1
	}
	checkBoundary := len(close) >= 2 && close[0] == '<' && close[1] == '/'
	first := close[0]
	if !isASCIILetter(first) {
		limit := len(src) - len(close)
		for i := off; i <= limit; {
			rel := strings.IndexByte(src[i:limit+1], first)
			if rel < 0 {
				return -1
			}
			i += rel
			if foldAt(src, i, close) {
				if !checkBoundary {
					return i
				}
				if j := i + len(close); j == len(src) || !nameByte(src[j]) {
					return i
				}
			}
			i++
		}
		return -1
	}
	for i := off; i+len(close) <= len(src); i++ {
		if !foldAt(src, i, close) {
			continue
		}
		if checkBoundary {
			if j := i + len(close); j < len(src) && nameByte(src[j]) {
				continue
			}
		}
		return i
	}
	return -1
}

// foldAt reports whether src has want at i, comparing ASCII case-insensitively.
func foldAt(src string, i int, want string) bool {
	if i < 0 || i+len(want) > len(src) {
		return false
	}
	for j := range len(want) {
		if lowerASCII(src[i+j]) != lowerASCII(want[j]) {
			return false
		}
	}
	return true
}

// lowerASCII folds one ASCII letter to lower case, leaving every other byte.
func lowerASCII(c byte) byte {
	if 'A' <= c && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

// nameByte reports whether c continues a tag or attribute name, which is how a
// longer word after an opener (`<scripting`) is told from a real region.
func nameByte(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' ||
		'0' <= c && c <= '9' || c == '_' || c == '-'
}

// fenceOpen reports whether src opens a fenced code block: three or more
// backticks (or tildes when !backtickOnly) as the first non-blank bytes. Per
// CommonMark, a backtick fence info string cannot contain another backtick
// (which protects inline triple-backtick code like ```` ```code``` text ````).
// It returns the fence char, the run length that a closer must reach, and the
// info tag, if any.
func fenceOpen(src string, backtickOnly bool) (ch byte, run int, tag string, ok bool) {
	i := 0
	for i < len(src) && blank(src[i]) {
		i++
	}
	if i >= len(src) {
		return 0, 0, "", false
	}
	ch = src[i]
	if ch != '`' && (backtickOnly || ch != '~') {
		return 0, 0, "", false
	}
	j := i
	for j < len(src) && src[j] == ch {
		j++
	}
	if j-i < 3 {
		return 0, 0, "", false
	}
	run = j - i
	if ch == '`' && strings.IndexByte(src[j:], '`') >= 0 {
		return 0, 0, "", false
	}
	for j < len(src) && blank(src[j]) {
		j++
	}
	tagStart := j
	for j < len(src) && !blank(src[j]) && src[j] != '{' && src[j] != ',' {
		j++
	}
	return ch, run, src[tagStart:j], true
}

// blank reports whether c is whitespace at a fence boundary.
func blank(c byte) bool { return c == ' ' || c == '\t' || c == '\r' }

// fenceCloses reports whether src ends a fence opened with min of ch: its
// first non-blank run is at least min of ch and the rest of the line is blank.
func fenceCloses(src string, ch byte, min int) bool {
	i := 0
	for i < len(src) && blank(src[i]) {
		i++
	}
	j := i
	for j < len(src) && src[j] == ch {
		j++
	}
	if j-i < min {
		return false
	}
	for ; j < len(src); j++ {
		if !blank(src[j]) {
			return false
		}
	}
	return true
}

// attrValue reads attr="value", attr='value', or an unquoted HTML5 attr=value
// from a tag slice, skipping quoted attribute values and matching attribute
// names ASCII case-insensitively on full name boundaries (so data-type="..."
// never matches type="...").
func attrValue(src, attr string) (string, bool) {
	for i := 0; i < len(src); {
		c := src[i]
		if c == '"' || c == '\'' {
			end := findQuoteClose(src, i+1, len(src), c, 0)
			if end < 0 {
				return "", false
			}
			i = end + 1
			continue
		}
		if i+len(attr) < len(src) && foldAt(src, i, attr) && (i == 0 || !nameByte(src[i-1])) {
			j := i + len(attr)
			if j < len(src) && nameByte(src[j]) {
				i++
				continue
			}
			for j < len(src) && blank(src[j]) {
				j++
			}
			if j < len(src) && src[j] == '=' {
				j++
				for j < len(src) && blank(src[j]) {
					j++
				}
				if j < len(src) {
					if src[j] == '"' || src[j] == '\'' {
						q := src[j]
						end := j + 1
						for end < len(src) && src[end] != q {
							end++
						}
						return src[j+1 : end], true
					}
					// Unquoted HTML5 attribute value (e.g. `<script lang=ts>`,
					// `<script type=importmap>`, `<script type=application/json>`).
					end := j
					for end < len(src) && !blank(src[end]) && src[end] != '>' && src[end] != '<' &&
						src[end] != '"' && src[end] != '\'' && src[end] != '`' {
						if src[end] == '/' && end+1 < len(src) && src[end+1] == '>' {
							break
						}
						end++
					}
					if end > j {
						return src[j:end], true
					}
				}
			}
		}
		i++
	}
	return "", false
}
