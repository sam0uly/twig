// Package semantic provides an opt-in LSP semantic-token adapter and theme
// helpers for crayon tokenization.
//
// [DefaultLegend] returns the standard LSP semantic token types and modifiers
// used by this package. [MapClass] maps crayon classes to semantic token types
// and modifiers, and [EncodeLSP] (or [Encoder] for precomputed line spans)
// converts crayon spans into LSP delta-encoded 5-tuples with UTF-16 columns and
// lengths.
//
// Plain spans, unknown classes, and classes outside supported mappings are
// omitted from semantic token output. Span byte ranges are clipped to their
// source line and snapped inward to UTF-8 rune boundaries, so multi-line spans
// are never emitted (crayon spans are line-local by contract). Overlapping
// spans are clipped at the end of the previously emitted token, with input
// order breaking ties. For custom legends, a token type used by a mapped class
// must exist in the legend or encoding returns an error; modifiers absent from
// the legend are simply not set.
package semantic
