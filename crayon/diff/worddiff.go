package diff

import (
	"unicode"
	"unicode/utf8"

	"samouly.fun/twig/crayon"
)

// Change pairs a differing half-open byte range in an old line with the
// corresponding differing half-open byte range in a new line. Either range may
// be empty (Start == End) to represent a pure insertion or deletion at that
// byte offset.
type Change struct {
	OldStart, OldEnd int
	NewStart, NewEnd int
}

// lexicalToken is one run of a source line used by word and token diffs.
type lexicalToken struct {
	start, end int
	text       string
	class      crayon.Class
	space      bool
	word       bool
}

// tokenizeWords splits s into whitespace runs, identifier/number runs, and
// single non-word runes. Byte offsets remain valid for multi-byte UTF-8 input.
func tokenizeWords(s string) []lexicalToken {
	var toks []lexicalToken
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		start := i
		switch {
		case unicode.IsSpace(r):
			i += size
			for i < len(s) {
				r2, size2 := utf8.DecodeRuneInString(s[i:])
				if !unicode.IsSpace(r2) {
					break
				}
				i += size2
			}
			toks = append(toks, lexicalToken{start: start, end: i, text: s[start:i], space: true})
		case isWordRune(r):
			i += size
			for i < len(s) {
				r2, size2 := utf8.DecodeRuneInString(s[i:])
				if !isWordRune(r2) {
					break
				}
				i += size2
			}
			toks = append(toks, lexicalToken{start: start, end: i, text: s[start:i], word: true})
		default:
			i += size
			toks = append(toks, lexicalToken{start: start, end: i, text: s[start:i]})
		}
	}
	return toks
}

func isWordRune(r rune) bool {
	return r == '_' || r == '$' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

// assignClasses tags tokens with the scanner class whose span covers the
// token's starting byte.
func assignClasses(toks []lexicalToken, spans []crayon.Span) {
	si := 0
	for k := range toks {
		t := &toks[k]
		for si < len(spans) && int(spans[si].End) <= t.start {
			si++
		}
		if si < len(spans) {
			sp := spans[si]
			if int(sp.Start) <= t.start && t.start < int(sp.End) {
				t.class = sp.Class
			}
		}
	}
}

// semanticTokens tokenizes one line and assigns scanner classes to the word
// tokens. A nil language leaves every token Plain.
func semanticTokens(lang *crayon.Language, line string) []lexicalToken {
	toks := tokenizeWords(line)
	if lang == nil || len(toks) == 0 {
		return toks
	}
	sc := crayon.NewScanner(lang)
	spans := sc.ScanLine(nil, line)
	assignClasses(toks, spans)
	return toks
}

func tokenEqual(a, b lexicalToken) bool {
	return a.text == b.text && a.class == b.class
}

const (
	maxLCSTokens = 4096
	maxLCSCells  = 1 << 20
)

// lcsMatches returns the order-preserving equal-token pairs of a and b. It
// reports false when the inputs exceed the bounded DP budget.
func lcsMatches(a, b []lexicalToken) ([][2]int, bool) {
	n, m := len(a), len(b)
	if n == 0 || m == 0 {
		return nil, true
	}
	if n > maxLCSTokens || m > maxLCSTokens || n > maxLCSCells/m {
		return nil, false
	}
	w := m + 1
	dp := make([]uint16, (n+1)*w)
	for i := n - 1; i >= 0; i-- {
		row := i * w
		next := (i + 1) * w
		for j := m - 1; j >= 0; j-- {
			switch {
			case tokenEqual(a[i], b[j]):
				dp[row+j] = dp[next+j+1] + 1
			case dp[next+j] >= dp[row+j+1]:
				dp[row+j] = dp[next+j]
			default:
				dp[row+j] = dp[row+j+1]
			}
		}
	}
	pairs := make([][2]int, 0, min(n, m))
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case tokenEqual(a[i], b[j]):
			pairs = append(pairs, [2]int{i, j})
			i++
			j++
		case dp[(i+1)*w+j] >= dp[i*w+j+1]:
			i++
		default:
			j++
		}
	}
	return pairs, true
}

func tokenRange(toks []lexicalToken, lo, hi, lineLen int) (int, int) {
	if lo < hi {
		return toks[lo].start, toks[hi-1].end
	}
	if lo < len(toks) {
		return toks[lo].start, toks[lo].start
	}
	return lineLen, lineLen
}

func subTokenRange(toks []lexicalToken, lo, hi, end int) (int, int) {
	if lo < hi {
		return toks[lo].start, toks[hi-1].end
	}
	if lo < len(toks) {
		return toks[lo].start, toks[lo].start
	}
	return end, end
}

// changesFromMatches turns an LCS match list into paired changes covering the
// unmatched runs between matches.
func changesFromMatches(oldToks, newToks []lexicalToken, matches [][2]int, oldEnd, newEnd int) []Change {
	var out []Change
	appendGap := func(oLo, oHi, nLo, nHi int) {
		oS, oE := subTokenRange(oldToks, oLo, oHi, oldEnd)
		nS, nE := subTokenRange(newToks, nLo, nHi, newEnd)
		if oS == oE && nS == nE {
			return
		}
		out = append(out, Change{OldStart: oS, OldEnd: oE, NewStart: nS, NewEnd: nE})
	}
	po, pn := 0, 0
	for _, m := range matches {
		appendGap(po, m[0], pn, m[1])
		po, pn = m[0]+1, m[1]+1
	}
	appendGap(po, len(oldToks), pn, len(newToks))
	return out
}

// WordDiff returns the changed byte ranges between oldLine and newLine using
// word boundaries: whitespace runs, identifier/number runs, and single
// non-word runes are treated as tokens. Common token prefixes and suffixes are
// trimmed before a bounded LCS pass pairs the remaining tokens. An identical
// pair returns nil.
func WordDiff(oldLine, newLine string) []Change {
	if oldLine == newLine {
		return nil
	}
	oldToks := tokenizeWords(oldLine)
	newToks := tokenizeWords(newLine)
	pre := 0
	for pre < len(oldToks) && pre < len(newToks) && tokenEqual(oldToks[pre], newToks[pre]) {
		pre++
	}
	suf := 0
	for suf < len(oldToks)-pre && suf < len(newToks)-pre &&
		tokenEqual(oldToks[len(oldToks)-1-suf], newToks[len(newToks)-1-suf]) {
		suf++
	}
	om := oldToks[pre : len(oldToks)-suf]
	nm := newToks[pre : len(newToks)-suf]
	oldStart, oldEnd := tokenRange(oldToks, pre, len(oldToks)-suf, len(oldLine))
	newStart, newEnd := tokenRange(newToks, pre, len(newToks)-suf, len(newLine))
	if len(om) == 0 || len(nm) == 0 {
		return []Change{{OldStart: oldStart, OldEnd: oldEnd, NewStart: newStart, NewEnd: newEnd}}
	}
	matches, ok := lcsMatches(om, nm)
	if !ok {
		return []Change{{OldStart: oldStart, OldEnd: oldEnd, NewStart: newStart, NewEnd: newEnd}}
	}
	return changesFromMatches(om, nm, matches, oldEnd, newEnd)
}

// DiffLineTokens returns changed byte ranges like [WordDiff], but tags tokens
// with [crayon.Scanner] classes for lang so equal text in different lexical
// roles does not match. Changed regions are refined with [WordDiff] to keep
// highlighting inside strings and comments precise. A nil lang behaves like
// [WordDiff].
func DiffLineTokens(lang *crayon.Language, oldLine, newLine string) []Change {
	if lang == nil {
		return WordDiff(oldLine, newLine)
	}
	if oldLine == newLine {
		return nil
	}
	oldToks := semanticTokens(lang, oldLine)
	newToks := semanticTokens(lang, newLine)
	pre := 0
	for pre < len(oldToks) && pre < len(newToks) && tokenEqual(oldToks[pre], newToks[pre]) {
		pre++
	}
	suf := 0
	for suf < len(oldToks)-pre && suf < len(newToks)-pre &&
		tokenEqual(oldToks[len(oldToks)-1-suf], newToks[len(newToks)-1-suf]) {
		suf++
	}
	om := oldToks[pre : len(oldToks)-suf]
	nm := newToks[pre : len(newToks)-suf]
	oldStart, oldEnd := tokenRange(oldToks, pre, len(oldToks)-suf, len(oldLine))
	newStart, newEnd := tokenRange(newToks, pre, len(newToks)-suf, len(newLine))
	if len(om) == 0 || len(nm) == 0 {
		return []Change{{OldStart: oldStart, OldEnd: oldEnd, NewStart: newStart, NewEnd: newEnd}}
	}
	matches, ok := lcsMatches(om, nm)
	if !ok {
		return WordDiff(oldLine, newLine)
	}
	raw := changesFromMatches(om, nm, matches, oldEnd, newEnd)
	var out []Change
	for _, c := range raw {
		sub := WordDiff(oldLine[c.OldStart:c.OldEnd], newLine[c.NewStart:c.NewEnd])
		if len(sub) == 0 {
			out = append(out, c)
			continue
		}
		for _, sc := range sub {
			out = append(out, Change{
				OldStart: c.OldStart + sc.OldStart,
				OldEnd:   c.OldStart + sc.OldEnd,
				NewStart: c.NewStart + sc.NewStart,
				NewEnd:   c.NewStart + sc.NewEnd,
			})
		}
	}
	return out
}
