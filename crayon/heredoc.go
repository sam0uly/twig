package crayon

import "strings"

// Here-document state and parsing for Shell, Ruby, Perl, PHP, and HCL.
//
// An opener is matched while scanning the line where "<<" or "<<<" appears in
// code position. Subsequent lines see stateHeredoc in scanState and route
// through heredocSet.line until the matching terminator line closes the front
// queue slot.

const (
	heredocSlots   = 8 // maximum simultaneous open heredocs per scanner side
	heredocWordMax = 24
)

// heredocKind is how a language spells a here-document. It is zero for
// languages without one, which keeps the scanner's only cost one flag test.
type heredocKind uint8

const (
	hdNone  heredocKind = iota
	hdShell             // <<WORD, <<-WORD, <<'WORD', <<"WORD", <<\WORD
	hdRuby              // <<WORD, <<-WORD, <<~WORD, <<'WORD', <<"WORD"
	hdPerl              // <<WORD, <<'WORD', <<"WORD", <<~WORD
	hdPHP               // <<<WORD, <<<'WORD'
	hdHCL               // <<WORD, <<-WORD; no quoting, the word is bare
)

// Slot flags carried with a terminator.
const (
	heredocFlagIndent uint8 = 1 << 0 // the terminator line may be indented
	heredocFlagTab    uint8 = 1 << 1 // only tabs may indent it (shell "<<-")
	heredocFlagWord   uint8 = 1 << 2 // php: the word closes on a non-word byte
	heredocFlagQuoted uint8 = 1 << 3 // quoted delimiter suppresses body interpolation
)

// heredocSlot is one open heredoc: its terminator and how to match it.
type heredocSlot struct {
	word  [heredocWordMax]byte
	n     uint8
	flags uint8
}

// heredocSet holds one scanner side's FIFO queue of open heredocs.
// Multi-heredoc lines such as "cat <<A <<B" deliver body lines to A first and
// then to B. All fields are value types so the queue adds zero per-line
// allocations once allocated.
//
// Note: Heredocs always close from q[0], and close() zeros freed slots so
// heredocSetEqual can compare two diff sides by direct struct equality.
type heredocSet struct {
	slots    [heredocSlots]heredocSlot
	q        [heredocSlots]uint8 // open slots, earliest first
	n        uint8               // how many are open
	used     uint8               // bitmap of taken slots
	overflow bool                // true once an opener exceeded slot or word capacity
}

// open records a new heredoc and returns its slot, or -1 if the table is full
// or the delimiter exceeds heredocWordMax.
func (h *heredocSet) open(word string, flags uint8) int {
	if h.n >= heredocSlots || len(word) > heredocWordMax {
		h.overflow = true
		return -1
	}
	var i uint8
	for i = 0; i < heredocSlots; i++ {
		if h.used&(1<<i) == 0 {
			break
		}
	}
	if i == heredocSlots {
		h.overflow = true
		return -1
	}
	h.used |= 1 << i
	s := &h.slots[i]
	s.n = uint8(len(word))
	s.flags = flags
	copy(s.word[:], word)
	h.q[h.n] = i
	h.n++
	return int(i)
}

// hasActive reports whether h is non-nil and holds at least one open heredoc.
func (h *heredocSet) hasActive() bool {
	return h != nil && h.n > 0
}

// clone returns a shallow copy of h if it has open heredocs, or nil otherwise.
func (h *heredocSet) clone() *heredocSet {
	if h == nil || h.n == 0 && !h.overflow {
		return nil
	}
	cp := *h
	return &cp
}

// copyHeredocSet copies src into *dst (reusing *dst when already allocated,
// or clearing it when src is empty) so two diff sides never share mutable state.
func copyHeredocSet(dst **heredocSet, src *heredocSet) {
	if src == nil || src.n == 0 && !src.overflow {
		if *dst != nil {
			**dst = heredocSet{}
		}
		return
	}
	if *dst == nil {
		cp := *src
		*dst = &cp
		return
	}
	**dst = *src
}

// heredocSetEqual reports whether a and b hold identical open heredoc queues.
func heredocSetEqual(a, b *heredocSet) bool {
	if a != nil && a.overflow || b != nil && b.overflow {
		return false
	}
	aActive := a != nil && a.n > 0
	bActive := b != nil && b.n > 0
	if !aActive && !bActive {
		return true
	}
	if aActive != bActive {
		return false
	}
	return a.n == b.n && a.used == b.used && a.q == b.q && a.slots == b.slots
}

// has reports whether slot is one of the open heredocs.
func (h *heredocSet) has(slot int) bool {
	return slot >= 0 && slot < heredocSlots && h.used&(1<<uint(slot)) != 0
}

var (
	heredocEscRule = stringRule{Escape: '\\'}
	heredocHCLRule = stringRule{}
)

// close removes slot from the front of the queue and zeros its storage so
// two diff sides that finished their heredocs compare equal again.
func (h *heredocSet) close(slot int) {
	if !h.has(slot) || h.n == 0 {
		return
	}
	h.used &^= 1 << uint(slot)
	h.slots[slot] = heredocSlot{}
	for j := uint8(0); j < h.n; j++ {
		if h.q[j] == uint8(slot) {
			copy(h.q[j:h.n-1], h.q[j+1:h.n])
			h.n--
			h.q[h.n] = 0
			return
		}
	}
}

// closeEnd reports whether src closes the front heredoc slot and returns the
// byte offset immediately after the terminator (for PHP, trailing code like
// `;` or `?>` may follow on the same line; for other languages end is len(src)).
func (h *heredocSet) closeEnd(src string) (int, bool) {
	if h.n == 0 {
		return 0, false
	}
	return h.slots[h.q[0]].closeEnd(src)
}

// line tokenizes one line while scanState has stateHeredoc set. Unquoted
// heredoc bodies highlight interpolations ($var, ${expr}, #{expr}); quoted
// heredocs and closing terminator lines emit a single String span.
func (h *heredocSet) line(dst []Span, lang *Language, src string, st scanState, dels *[]string, maxEmit int) ([]Span, scanState) {
	if h == nil || h.n == 0 {
		// Stale stateHeredoc flag: emit nothing and clear it.
		return dst, st &^ stateHeredoc
	}
	s := &h.slots[h.q[0]]
	if end, ok := s.closeEnd(src); ok {
		dst = emitCold(dst, 0, end, String, maxEmit)
		h.close(int(h.q[0]))
		nextSt := st &^ stateHeredoc
		if h.n > 0 {
			nextSt |= stateHeredoc
		}
		// PHP 7.3+ allows trailing code after the closing identifier (e.g.
		// `EOT;` or `EOT . " world";`). Scan that suffix as normal code.
		if end < len(src) && h.n == 0 && lang != nil {
			prev := len(dst)
			hp := h
			dst, nextSt = lang.scanLine(dst, src[end:], nextSt, dels, &hp, maxEmit-end)
			for k := prev; k < len(dst); k++ {
				dst[k].Start += int32(end)
				dst[k].End += int32(end)
			}
		}
		return dst, nextSt
	}
	if len(src) > 0 && 0 <= maxEmit {
		if s.flags&heredocFlagQuoted == 0 && lang != nil && !heredocBodyPlain(lang.heredoc, src) {
			if ik := heredocInterp(lang.heredoc); ik != interpNone {
				rule := &heredocEscRule
				if lang.heredoc == hdHCL {
					rule = &heredocHCLRule
				}
				dst = appendString(dst, lang, src, 0, 0, len(src), len(src), rule, ik, true, 0)
				return dst, st
			}
		}
		dst = pushSpan(dst, 0, len(src), String)
	}
	return dst, st
}

// heredocBodyPlain reports whether src contains no byte that can start an
// interpolation inside an unquoted heredoc body of kind, allowing the body to
// be emitted as one String span without the general string scanner. It scans
// src once for the kind's single trigger byte.
func heredocBodyPlain(kind heredocKind, src string) bool {
	var trigger byte
	switch kind {
	case hdShell, hdPerl, hdPHP, hdHCL:
		trigger = '$'
	case hdRuby:
		trigger = '#'
	default:
		return true
	}
	return strings.IndexByte(src, trigger) < 0
}

// heredocInterp returns the interpolation syntax active inside an unquoted
// heredoc body for kind.
func heredocInterp(kind heredocKind) interpKind {
	switch kind {
	case hdShell:
		return interpShell
	case hdPerl, hdPHP:
		return interpDollarVar
	case hdRuby:
		return interpHashBrace
	case hdHCL:
		return interpDollarBrace
	default:
		return interpNone
	}
}

// closeEnd reports whether src ends this slot's heredoc and returns the byte
// offset just past the closing terminator.
func (h *heredocSlot) closeEnd(src string) (int, bool) {
	n := len(src)
	end := n
	if end > 0 && src[end-1] == '\r' {
		end--
	}
	off := 0
	if h.flags&heredocFlagIndent != 0 {
		if h.flags&heredocFlagTab != 0 {
			for off < end && src[off] == '\t' {
				off++
			}
		} else {
			for off < end && (src[off] == ' ' || src[off] == '\t') {
				off++
			}
		}
	}
	w := h.word[:int(h.n)]
	isWord := h.flags&heredocFlagWord != 0
	if (!isWord && end-off != len(w)) || (isWord && end-off < len(w)) {
		return 0, false
	}
	for i := range w {
		if src[off+i] != w[i] {
			return 0, false
		}
	}
	if !isWord {
		return n, true
	}
	// php closes on the word followed by a non-word byte and a valid PHP
	// terminator continuation (EOL, ';', ',', ')', ']', '.', '?>', or a
	// comment), so "EOT;" / "EOT . '!';" close while a body line like
	// "    SQL query failed" stays inside the heredoc.
	wordEnd := off + len(w)
	if wordEnd == end {
		return wordEnd, true
	}
	if isWordByte(src[wordEnd]) {
		return 0, false
	}
	k := wordEnd
	for k < end && (src[k] == ' ' || src[k] == '\t') {
		k++
	}
	if k == end {
		return wordEnd, true
	}
	switch src[k] {
	case ';', ',', ')', ']', '}', '.', '?', '/', '#', '=', '!', ':', '&', '|', '+', '-', '<', '>':
		return wordEnd, true
	}
	return 0, false
}

// isWordByte reports whether c is a word character as a heredoc sees it: an
// ASCII letter, digit or underscore. A byte above ASCII that starts a language
// identifier is not a word byte to a shell, so it does not guard here.
func isWordByte(c byte) bool {
	return c == '_' ||
		(c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9')
}

// isLetter reports whether c starts a bare heredoc word.
func isLetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// parseHeredoc parses a heredoc opener at src[i] (where src[i] == '<').
// It returns the terminator word, slot flags, operator end, delimiter span,
// and whether a valid opener matched (rejecting shift/append operators,
// invalid delimiters, Ruby array appends, and shell arithmetic groups).
func parseHeredoc(kind heredocKind, src string, i int) (word string, flags uint8, opEnd, strStart, strEnd int, ok bool) {
	n := len(src)
	if i > 0 {
		p := src[i-1]
		if p == '<' {
			return "", 0, 0, 0, 0, false
		}
		// Allow a single shell file-descriptor digit right before << (e.g. "0<<EOF"
		// or "cmd 3<<EOF"), while still rejecting identifiers/variables ("cat<<EOF",
		// "out<<EOF", "$x<<2") and multi-digit integers ("12<<EOF").
		isFD := kind == hdShell && isDigit(p) && (i == 1 || (!isWordByte(src[i-2]) && src[i-2] != '$'))
		if !isFD && (p == '$' || isWordByte(p)) {
			return "", 0, 0, 0, 0, false
		}
		// Ruby's `<<` append operator frequently follows `]`, `)`, or a closing
		// quote without spaces (`items[0]<<"hi"`, `foo()<<bar`).
		if kind == hdRuby && (p == ']' || p == ')' || p == '"' || p == '\'') {
			return "", 0, 0, 0, 0, false
		}
	}
	// php spells it with three "<"; the rest with two. Reject longer runs like
	// shell here-strings ("<<<") or Git conflict markers ("<<<<<<< HEAD").
	op := 2
	if kind == hdPHP {
		if i+2 >= n || src[i+1] != '<' || src[i+2] != '<' {
			return "", 0, 0, 0, 0, false
		}
		op = 3
		flags |= heredocFlagIndent | heredocFlagWord
	} else if i+1 >= n || src[i+1] != '<' {
		return "", 0, 0, 0, 0, false
	}
	if i+op < n && src[i+op] == '<' {
		return "", 0, 0, 0, 0, false
	}
	j := i + op
	if j < n {
		c := src[j]
		if (c == '-' && (kind == hdShell || kind == hdRuby || kind == hdHCL)) ||
			(c == '~' && (kind == hdRuby || kind == hdPerl)) {
			flags |= heredocFlagIndent
			if kind == hdShell {
				flags |= heredocFlagTab
			}
			j++
		}
	}
	if j >= n {
		return "", 0, 0, 0, 0, false
	}
	opEnd = j
	spaced := false
	if kind == hdShell || kind == hdPerl || kind == hdPHP {
		for j < n && (src[j] == ' ' || src[j] == '\t') {
			j++
			spaced = true
		}
	}
	if j >= n {
		return "", 0, 0, 0, 0, false
	}
	if spaced && kind != hdPHP {
		// Guard against arithmetic bit-shifts like "1 << N" or "$((a << B))".
		prev := i - 1
		for prev >= 0 && (src[prev] == ' ' || src[prev] == '\t') {
			prev--
		}
		if prev >= 0 && isDigit(src[prev]) {
			return "", 0, 0, 0, 0, false
		}
		if inArithParens(src[:i]) {
			return "", 0, 0, 0, 0, false
		}
	}
	quot := byte(0)
	switch src[j] {
	case '\'', '"', '`':
		if kind == hdHCL || (src[j] == '`' && kind != hdRuby && kind != hdPerl) {
			// HCL's word is bare; backtick heredocs exist in Ruby and Perl only.
			return "", 0, 0, 0, 0, false
		}
		quot = src[j]
		if quot == '\'' || (kind == hdShell && quot == '"') {
			flags |= heredocFlagQuoted
		}
		strStart = j
		j++
	case '\\':
		if kind != hdShell {
			return "", 0, 0, 0, 0, false
		}
		// <<\EOF quotes the word; the backslash belongs to the operator when
		// adjacent, or to the literal token when separated by spaces.
		flags |= heredocFlagQuoted
		j++
		if !spaced {
			opEnd = j
			strStart = j
		} else {
			strStart = j - 1
		}
	default:
		strStart = j
	}
	if j >= n {
		return "", 0, 0, 0, 0, false
	}
	if quot == 0 && !isLetter(src[j]) && src[j] != '_' {
		return "", 0, 0, 0, 0, false
	}
	// In Perl, whitespace between "<<" and an unquoted identifier ("$v = << _EOD_")
	// is always a bitwise shift, never a heredoc; only quoted words allow space.
	if spaced && kind == hdPerl && quot == 0 {
		return "", 0, 0, 0, 0, false
	}
	if quot != 0 {
		for j < n && src[j] != quot {
			j++
		}
		if j >= n {
			return "", 0, 0, 0, 0, false
		}
		word = src[strStart+1 : j]
		strEnd = j + 1
	} else {
		wordStart := j
		for j < n && (isWordByte(src[j]) || (kind == hdShell && (src[j] == '-' || src[j] == '.'))) {
			j++
		}
		word = src[wordStart:j]
		strEnd = j
		// A space-separated bare word (e.g. "cat << EOF" vs "a << b") must
		// look like a conventional terminator (2+ uppercase/digit/_/- chars) so
		// bit-shifts between ordinary identifiers stay operators. PHP's <<< is
		// never a bit-shift so lowercase "<<< end" is always a heredoc.
		if spaced && kind != hdPHP && flags&heredocFlagQuoted == 0 && !isShoutedWord(word) {
			return "", 0, 0, 0, 0, false
		}
	}
	if len(word) == 0 {
		return "", 0, 0, 0, 0, false
	}
	// In Ruby, plain "bar <<string" / "bar <<'string'" / "bar <<\"string\"" after
	// an ordinary receiver identifier is array append, not a heredoc.
	if kind == hdRuby && flags&heredocFlagIndent == 0 && !isShoutedWord(word) && rubyAppendReceiver(src, i) {
		return "", 0, 0, 0, 0, false
	}
	return word, flags, opEnd, strStart, strEnd, true
}

const rubyHeredocSenders = " puts print p warn raise return yield eval exec system send " +
	"and or not if unless while until when else elsif then do case begin rescue ensure "

// rubyAppendReceiver reports whether src[:i] ends with whitespace after an
// ordinary identifier receiver (e.g. "bar <<string"), excluding statement
// keywords and common print/eval methods that take a heredoc argument.
func rubyAppendReceiver(src string, i int) bool {
	k := i
	for k > 0 && (src[k-1] == ' ' || src[k-1] == '\t') {
		k--
	}
	if k == i || k == 0 {
		return false
	}
	last := src[k-1]
	if last == ']' || last == ')' || last == '"' || last == '\'' {
		return true
	}
	if last == '?' || last == '!' {
		k--
		if k == 0 || !isWordByte(src[k-1]) {
			return false
		}
	} else if !isWordByte(last) {
		return false
	}
	end := k
	for k > 0 && isWordByte(src[k-1]) {
		k--
	}
	return !wordInList(rubyHeredocSenders, src[k:end])
}

// inArithParens reports whether the end of prefix sits inside an unclosed
// shell arithmetic `(( ... ))` group, so `if (( n > 0 )); then cat << EOF`
// still opens a heredoc while `$((a << B))` stays a bit-shift.
func inArithParens(prefix string) bool {
	depth := 0
	for k := 0; k+1 < len(prefix); k++ {
		if prefix[k] == '(' && prefix[k+1] == '(' {
			depth++
			k++
		} else if prefix[k] == ')' && prefix[k+1] == ')' && depth > 0 {
			depth--
			k++
		}
	}
	return depth > 0
}

// isShoutedWord reports whether word is at least two bytes long, contains an
// ASCII uppercase letter, and contains no lowercase letters.
//
//go:noinline
func isShoutedWord(word string) bool {
	if len(word) < 2 {
		return false
	}
	hasUpper := false
	for i := 0; i < len(word); i++ {
		c := word[i]
		if c >= 'A' && c <= 'Z' {
			hasUpper = true
		} else if c >= 'a' && c <= 'z' {
			return false
		}
	}
	return hasUpper
}
