// Package ansi formats crayon tokens into ANSI SGR escape sequences for
// terminals, CLI tools, and pagers.
//
// It supports 24-bit truecolor, 256-color, 16-color, and plain uncolored
// profiles, optional block background painting, and optional 1-based line
// numbers. [Formatter] values are immutable and safe for concurrent use across
// goroutines.
package ansi
