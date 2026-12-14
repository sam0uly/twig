// Package crayon implements line-incremental syntax tokenization for source code.
//
// It is a lexical scanner rather than a full parser. Each call emits ordered,
// non-overlapping byte ranges tagged with semantic [Class] roles while carrying
// compact scanner state across line boundaries (multi-line comments and strings,
// raw strings, heredocs, JSX elements, string interpolations, and up to two
// levels of embedded languages). All 100 built-in language tables are static Go
// data with zero external dependencies.
//
// For two-sided diff indexing, use package [samouly.fun/twig/crayon/diff].
// For color palettes and ANSI or HTML formatting, use packages
// [samouly.fun/twig/crayon/theme], [samouly.fun/twig/crayon/format/ansi], and
// [samouly.fun/twig/crayon/format/html].
//
// # Scanning
//
// For streaming single-document highlighting with zero per-line allocations on
// normal lines, create a [Scanner] and reuse the destination slice:
//
//	s := crayon.NewScanner(crayon.Detect("main.go", ""))
//	var spans []crayon.Span
//	for _, line := range lines {
//		spans = s.ScanLine(spans[:0], line)
//	}
//
// For whole-document convenience, see [Tokenize] and [IndexDocument].
//
// # Indexing
//
// For streaming random access keyed by 1-based line number, use [IndexBuilder]
// to construct an [Index]:
//
//	b := crayon.NewIndexBuilder(crayon.Detect("main.go", ""))
//	for i, line := range lines {
//		b.Add(line, i+1)
//	}
//	idx := b.Build()
//
// # Checkpoints
//
// [Scanner] and [IndexBuilder] expose immutable [Cursor] checkpoints at any
// line boundary so callers can skip regions or resume mid-file scans
// deterministically. If internal nesting limits saturate on extreme input,
// [Cursor.Degraded] reports true and equal-state convergence checks return false.
//
// # Concurrency
//
// [Language], [Cursor], and [Index] values are safe for concurrent read access
// across goroutines. [Scanner] and [IndexBuilder] maintain mutable scanning
// state and must not be used concurrently.
package crayon
