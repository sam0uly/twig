// Package html formats crayon tokens as HTML span elements with either inline
// CSS styles or semantic CSS classes.
//
// Formatted code text is HTML-escaped cleanly, and optional standalone pre/code
// wrappers, 1-based line numbers, and generated stylesheets ([Formatter.CSS])
// are supported. [Formatter] values are immutable and safe for concurrent use
// across goroutines.
package html
