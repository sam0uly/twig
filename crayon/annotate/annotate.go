package annotate

import (
	"cmp"
	"slices"
	"strings"
	"unicode/utf8"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/theme"
)

// Kind identifies the presentation role of an [Overlay].
type Kind uint8

// Overlay kinds.
const (
	// Link renders the covered source as a hyperlink to Overlay.URL.
	Link Kind = iota
	// Swatch paints Overlay.Color behind the covered source.
	Swatch
	// Diagnostic marks the covered source with Overlay.Severity and
	// Overlay.Message.
	Diagnostic
	// Prose attaches Overlay.Text as an editorial note to the covered source.
	Prose
)

// Convenience aliases using the Kind prefix.
const (
	KindLink       = Link
	KindSwatch     = Swatch
	KindDiagnostic = Diagnostic
	KindProse      = Prose
)

// String returns the canonical name of k, or "Unknown" for an invalid kind.
func (k Kind) String() string {
	switch k {
	case Link:
		return "Link"
	case Swatch:
		return "Swatch"
	case Diagnostic:
		return "Diagnostic"
	case Prose:
		return "Prose"
	default:
		return "Unknown"
	}
}

// Layer defines the compositing order of overlay kinds from lowest to highest.
type Layer uint8

// Rendering layers, ordered from background to foreground.
const (
	// LayerSwatch paints background colors.
	LayerSwatch Layer = iota
	// LayerProse adds prose note markup and the prose side channel.
	LayerProse
	// LayerDiagnostic adds diagnostic markup, decoration, and the diagnostic
	// side channel.
	LayerDiagnostic
	// LayerLink adds hyperlink markup/sequences and link decoration.
	LayerLink
)

// Layer returns the compositing layer of k. Invalid kinds return 255, which
// sorts after all valid layers; callers normally discard invalid kinds first.
func (k Kind) Layer() Layer {
	switch k {
	case Swatch:
		return LayerSwatch
	case Prose:
		return LayerProse
	case Diagnostic:
		return LayerDiagnostic
	case Link:
		return LayerLink
	default:
		return Layer(255)
	}
}

// valid reports whether k is a supported overlay kind.
func (k Kind) valid() bool {
	return k <= Prose
}

// String returns the canonical name of l, or "Unknown" for an invalid layer.
func (l Layer) String() string {
	switch l {
	case LayerSwatch:
		return "Swatch"
	case LayerProse:
		return "Prose"
	case LayerDiagnostic:
		return "Diagnostic"
	case LayerLink:
		return "Link"
	default:
		return "Unknown"
	}
}

// Severity describes the severity of a diagnostic overlay. The zero value is
// [SeverityInfo].
type Severity uint8

// Diagnostic severities.
const (
	// SeverityInfo is an informational diagnostic.
	SeverityInfo Severity = iota
	// SeverityWarning is a warning diagnostic.
	SeverityWarning
	// SeverityError is an error diagnostic.
	SeverityError
	// SeverityHint is a hint diagnostic.
	SeverityHint
)

// Convenience aliases for diagnostic severities.
const (
	Info    = SeverityInfo
	Warning = SeverityWarning
	Error   = SeverityError
	Hint    = SeverityHint
)

// String returns the lower-case name of s, or "unknown" for an invalid value.
func (s Severity) String() string {
	switch s {
	case SeverityInfo:
		return "info"
	case SeverityWarning:
		return "warning"
	case SeverityError:
		return "error"
	case SeverityHint:
		return "hint"
	default:
		return "unknown"
	}
}

// Overlay attaches annotation metadata to the half-open UTF-8 byte range
// [Start, End) of a source document. Which fields apply depends on Kind:
//
//   - Link uses URL, and optionally Message as a tooltip.
//   - Swatch uses Color.
//   - Diagnostic uses Severity and Message.
//   - Prose uses Text.
//
// Start and End are rune-boundary byte offsets in the original source. They are
// clipped to the source bounds during rendering and resolution.
type Overlay struct {
	Start, End int
	Kind       Kind
	URL        string
	Color      theme.Color
	Severity   Severity
	Message    string
	Text       string
}

// Clip returns o clipped to [0, len(src)] and snapped inward to valid UTF-8
// rune boundaries. It reports false for invalid kinds, empty ranges, or ranges
// that fall entirely outside src.
func (o Overlay) Clip(src string) (Overlay, bool) {
	if !o.Kind.valid() {
		return Overlay{}, false
	}
	n := len(src)
	if o.Start < 0 {
		o.Start = 0
	}
	if o.End > n {
		o.End = n
	}
	if o.Start >= n || o.End <= 0 || o.End <= o.Start {
		return Overlay{}, false
	}
	for o.Start < o.End && o.Start < n && !utf8.RuneStart(src[o.Start]) {
		o.Start++
	}
	for o.End > o.Start && o.End < n && !utf8.RuneStart(src[o.End]) {
		o.End--
	}
	if o.End <= o.Start {
		return Overlay{}, false
	}
	return o, true
}

// Annotation is a clipped overlay paired with 1-based source coordinates.
// StartLine/EndLine count lines from 1; StartColumn/EndColumn count UTF-8 runes
// from 1. EndLine and EndColumn are exclusive.
type Annotation struct {
	Overlay
	StartLine, StartColumn int
	EndLine, EndColumn     int
}

// Resolve clips overlays to src and returns resolved annotations ordered by
// ascending clipped Start offset. Overlays with the same start preserve their
// input order. Invalid and empty overlays are omitted.
func Resolve(src string, overlays []Overlay) []Annotation {
	out := make([]Annotation, 0, len(overlays))
	for _, ov := range overlays {
		clipped, ok := ov.Clip(src)
		if !ok {
			continue
		}
		sl, sc := lineColumn(src, clipped.Start)
		el, ec := lineColumn(src, clipped.End)
		out = append(out, Annotation{
			Overlay:     clipped,
			StartLine:   sl,
			StartColumn: sc,
			EndLine:     el,
			EndColumn:   ec,
		})
	}
	slices.SortStableFunc(out, func(a, b Annotation) int {
		return cmp.Compare(a.Start, b.Start)
	})
	return out
}

// lineColumn converts a byte offset in src into a 1-based line and 1-based
// rune column.
func lineColumn(src string, off int) (line, column int) {
	if off < 0 {
		off = 0
	}
	if off > len(src) {
		off = len(src)
	}
	line = 1
	lineStart := 0
	for i := range off {
		if src[i] == '\n' {
			line++
			lineStart = i + 1
		}
	}
	column = utf8.RuneCountInString(src[lineStart:off]) + 1
	return line, column
}

// Document bundles a language, source text, and annotation overlays.
type Document struct {
	Lang     *crayon.Language
	Source   string
	Overlays []Overlay
}

// Annotations returns the resolved diagnostics, prose notes, and other overlay
// annotations for d, in ascending start order.
func (d Document) Annotations() []Annotation {
	return Resolve(d.Source, d.Overlays)
}

// RenderANSI renders d as ANSI-styled text using th, or [theme.Default] when
// th is nil.
func (d Document) RenderANSI(th *theme.Theme) string {
	return New(Options{Theme: th}).RenderANSI(d.Lang, d.Source, d.Overlays)
}

// RenderHTML renders d as escaped HTML using th, or [theme.Default] when th is
// nil.
func (d Document) RenderHTML(th *theme.Theme) string {
	return New(Options{Theme: th}).RenderHTML(d.Lang, d.Source, d.Overlays)
}

// resolvedOverlay is a clipped overlay ordered by its rendering layer.
type resolvedOverlay struct {
	ov    Overlay
	layer Layer
}

// resolveForRender clips overlays and stably orders them from lowest to highest
// layer so that within-layer slice order is preserved.
func resolveForRender(src string, overlays []Overlay) []resolvedOverlay {
	out := make([]resolvedOverlay, 0, len(overlays))
	for _, ov := range overlays {
		clipped, ok := ov.Clip(src)
		if !ok {
			continue
		}
		out = append(out, resolvedOverlay{ov: clipped, layer: clipped.Kind.Layer()})
	}
	slices.SortStableFunc(out, func(a, b resolvedOverlay) int {
		return cmp.Compare(a.layer, b.layer)
	})
	return out
}

// lineOverlay is an overlay clipped to line-local byte offsets.
type lineOverlay struct {
	start, end int
	ov         Overlay
}

// splitLines walks src and calls visit with each line's byte range, line text
// without its trailing newline or carriage return, and whether a newline
// followed. Offsets are relative to the original src.
func splitLines(src string, visit func(start, end int, line string, hasNL bool)) {
	pos := 0
	for pos < len(src) {
		nl := strings.IndexByte(src[pos:], '\n')
		var rawEnd, next int
		hasNL := nl >= 0
		if hasNL {
			rawEnd = pos + nl
			next = rawEnd + 1
		} else {
			rawEnd = len(src)
			next = len(src)
		}
		contentEnd := rawEnd
		if contentEnd > pos && src[contentEnd-1] == '\r' {
			contentEnd--
		}
		visit(pos, contentEnd, src[pos:contentEnd], hasNL)
		pos = next
	}
}

// lineOverlays returns overlays overlapping [start, end) in line-local
// coordinates. Overlays are already stably ordered by layer.
func lineOverlays(resolved []resolvedOverlay, start, end int) []lineOverlay {
	var out []lineOverlay
	for _, ro := range resolved {
		ov := ro.ov
		if ov.End <= start || ov.Start >= end {
			continue
		}
		s := max(ov.Start, start) - start
		e := min(ov.End, end) - start
		if e <= s {
			continue
		}
		out = append(out, lineOverlay{start: s, end: e, ov: ov})
	}
	return out
}

// lineBounds collects segment boundaries for line from tokens and overlays.
func lineBounds(line string, spans []crayon.Span, overlays []lineOverlay) []int {
	bounds := make([]int, 0, 2+2*len(spans)+2*len(overlays))
	bounds = append(bounds, 0, len(line))
	for _, sp := range spans {
		s, e := clampSpan(int(sp.Start), int(sp.End), len(line))
		if e > s {
			bounds = append(bounds, s, e)
		}
	}
	for _, lo := range overlays {
		bounds = append(bounds, lo.start, lo.end)
	}
	slices.Sort(bounds)
	return slices.Compact(bounds)
}

// clampSpan clips [start, end) to [0, n].
func clampSpan(start, end, n int) (int, int) {
	if start < 0 {
		start = 0
	}
	if end > n {
		end = n
	}
	if start > n {
		start = n
	}
	if end < 0 {
		end = 0
	}
	return start, end
}

// classAt returns the class of the first span covering [start, end), advancing
// si past spans that end at or before start. Non-overlapping ordered spans from
// the scanner make this a linear scan across segments.
func classAt(spans []crayon.Span, si *int, start, end int) crayon.Class {
	for *si < len(spans) && int(spans[*si].End) <= start {
		*si = *si + 1
	}
	if *si < len(spans) {
		sp := spans[*si]
		if int(sp.Start) <= start && int(sp.End) >= end && sp.Class < crayon.ClassCount {
			return sp.Class
		}
	}
	return crayon.Plain
}
