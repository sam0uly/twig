package crayon

import (
	"strings"
	"unicode/utf8"
)

// Thin noinline wrappers around hot strings helpers. The compiler inlines the
// stdlib bodies at every call site, which duplicates their tight loops across
// the scanner; routing through one shared body keeps the binary small.
//
//go:noinline
func strIndexByte(s string, c byte) int { return strings.IndexByte(s, c) }

//go:noinline
func strHasPrefix(s, prefix string) bool { return strings.HasPrefix(s, prefix) }

//go:noinline
func strIndex(s, substr string) int { return strings.Index(s, substr) }

//go:noinline
func strContains(s, substr string) bool { return strings.Contains(s, substr) }

// decodeRuneWidth returns the byte width of the first UTF-8 rune in s, or 0 if
// s is empty. All call sites only need the width, so one shared out-of-line
// body replaces the inlined decoder at each one.
//
//go:noinline
func decodeRuneWidth(s string) int {
	_, w := utf8.DecodeRuneInString(s)
	return w
}
