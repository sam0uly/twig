// Package annotate provides opt-in annotation overlays and layered rendering on
// top of crayon token spans.
//
// Overlays attach presentation metadata to half-open UTF-8 byte ranges of a
// source document: hyperlinks, color swatches, lexical diagnostics, and prose
// notes. [RenderANSI] and [RenderHTML] combine crayon syntax spans with the
// overlays while preserving the source text and token styling. Diagnostic and
// prose metadata is also available as a resolved side channel through
// [Resolve] and [Document.Annotations].
//
// Overlays are clipped to the source bounds and snapped inward to UTF-8 rune
// boundaries. Rendering order is defined by [Kind.Layer]: swatches paint
// backgrounds first, followed by prose, diagnostics, and links. Overlays of the
// same kind apply in slice order, so later entries win conflicting attributes.
package annotate
