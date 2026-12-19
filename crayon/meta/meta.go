// Package meta provides opt-in document metadata helpers on top of the public
// crayon API: a stateful per-line inspector that splits highlighted spans into
// syntactic layers, reports scanner state and active embedded languages, and
// offers small span/layer lookup helpers.
//
// Nothing in this package affects lexing or allocation on crayon's hot path;
// it is intended for tooling such as inspectors, status bars, and region
// classification. All line numbers are zero-based and all byte offsets are
// half-open [Start, End) ranges within a line.
package meta

import (
	"strings"

	"samouly.fun/twig/crayon"
)

// LayerKind is the broad syntactic role of a contiguous line region.
type LayerKind uint8

const (
	// CodeLayer covers ordinary source text, including punctuation and
	// unstyled gaps between spans (and spans such as keywords or numbers).
	CodeLayer LayerKind = iota
	// CommentLayer covers comment and documentation-comment spans.
	CommentLayer
	// StringLayer covers string, escape, and regular-expression spans.
	StringLayer
)

// String returns the human-readable name of k.
func (k LayerKind) String() string {
	switch k {
	case CodeLayer:
		return "code"
	case CommentLayer:
		return "comment"
	case StringLayer:
		return "string"
	}
	return "unknown"
}

// Layer is a contiguous half-open [Start, End) byte range on one line with the
// same syntactic role. Layers partition the full line text, in order, so the
// end of one layer equals the start of the next.
type Layer struct {
	Kind  LayerKind
	Start int32
	End   int32
	// Embed is true when the line began inside an embedded language region
	// (for example a Markdown fenced code block or an HTML <script> body).
	Embed bool
	// Language is the canonical language name active for this layer: the
	// innermost embedded language while Embed is true, otherwise the host
	// language. It is empty when the language is nil or a fence had no known
	// language tag.
	Language string
}

// LineInfo is the inspection result for one source line.
type LineInfo struct {
	// Line is the zero-based line index within the inspected document.
	Line int
	// Spans are the highlighted spans emitted for the line, copied so they
	// remain valid after the inspector advances.
	Spans []crayon.Span
	// State is the scanner state after scanning the line.
	State crayon.StateInfo
	// Layers partition the line into code, comment, and string regions.
	Layers []Layer
	// EmbedLanguage is the canonical name of the innermost embedded language
	// active when the line began, or "" at top level (or for an unknown fence
	// language).
	EmbedLanguage string
}

// TokenAt returns the span containing byte offset in spans, if any. Spans must
// be ordered and non-overlapping as emitted by crayon. A negative offset or an
// empty slice returns false.
func TokenAt(spans []crayon.Span, offset int) (crayon.Span, bool) {
	if offset < 0 || len(spans) == 0 {
		return crayon.Span{}, false
	}
	lo, hi := 0, len(spans)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if int(spans[mid].End) <= offset {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(spans) {
		sp := spans[lo]
		if int(sp.Start) <= offset && offset < int(sp.End) {
			return sp, true
		}
	}
	return crayon.Span{}, false
}

// TokenAt returns the highlighted span in li containing byte offset.
func (li LineInfo) TokenAt(offset int) (crayon.Span, bool) {
	return TokenAt(li.Spans, offset)
}

// LayerAt returns the layer in layers containing byte offset, if any. Layers
// must be ordered and non-overlapping as produced by [Inspector.InspectLine].
func LayerAt(layers []Layer, offset int) (Layer, bool) {
	if offset < 0 || len(layers) == 0 {
		return Layer{}, false
	}
	lo, hi := 0, len(layers)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if int(layers[mid].End) <= offset {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(layers) {
		layer := layers[lo]
		if int(layer.Start) <= offset && offset < int(layer.End) {
			return layer, true
		}
	}
	return Layer{}, false
}

// LayerAt returns the layer in li containing byte offset.
func (li LineInfo) LayerAt(offset int) (Layer, bool) {
	return LayerAt(li.Layers, offset)
}

// Inspector scans a single document line by line, carrying scanner state and
// producing [LineInfo] metadata. A new Inspector should be created with
// [NewInspector]; the zero value is not usable. Like [crayon.Scanner], an
// Inspector is not safe for concurrent use by multiple goroutines.
type Inspector struct {
	lang    *crayon.Language
	scanner *crayon.Scanner
	line    int
	buf     []crayon.Span
}

// NewInspector returns an Inspector for lang. If lang is nil the Inspector is
// still usable: it advances line numbers and returns empty spans, state, and
// layers.
func NewInspector(lang *crayon.Language) *Inspector {
	return &Inspector{lang: lang, scanner: crayon.NewScanner(lang)}
}

// Language returns the language configured for in, or nil.
func (in *Inspector) Language() *crayon.Language {
	if in == nil {
		return nil
	}
	return in.lang
}

// Reset clears scanner state and restarts line numbering at zero.
func (in *Inspector) Reset() {
	if in == nil {
		return
	}
	in.line = 0
	if in.scanner != nil {
		in.scanner.Reset()
	}
}

// State returns the current scanner state at the line boundary. A nil
// Inspector or one with a nil language returns the zero [crayon.StateInfo].
func (in *Inspector) State() crayon.StateInfo {
	if in == nil || in.scanner == nil {
		return crayon.StateInfo{}
	}
	return in.scanner.StateInfo()
}

// InspectLine scans one line (without a trailing newline), advances the
// Inspector, and returns its metadata. A nil Inspector returns the zero
// LineInfo.
func (in *Inspector) InspectLine(line string) LineInfo {
	if in == nil {
		return LineInfo{}
	}
	info := LineInfo{Line: in.line}
	in.line++
	if in.scanner == nil {
		return info
	}
	startState := in.scanner.StateInfo()
	in.buf = in.scanner.ScanLine(in.buf[:0], line)
	if len(in.buf) > 0 {
		info.Spans = append([]crayon.Span(nil), in.buf...)
	}
	info.Layers = buildLayers(in.lang, len(line), info.Spans, startState)
	if len(startState.EmbedLanguages) > 0 {
		info.EmbedLanguage = startState.EmbedLanguages[len(startState.EmbedLanguages)-1]
	}
	info.State = in.scanner.StateInfo()
	return info
}

// Inspect scans src and returns one LineInfo per line. Lines are split on LF
// and CRLF like [crayon.Tokenize], dropping one trailing newline. An empty src
// returns nil.
func (in *Inspector) Inspect(src string) []LineInfo {
	if in == nil || src == "" {
		return nil
	}
	lines := splitLines(src)
	out := make([]LineInfo, len(lines))
	for i, line := range lines {
		out[i] = in.InspectLine(line)
	}
	return out
}

// Inspect scans src with a fresh Inspector and returns per-line metadata.
func Inspect(lang *crayon.Language, src string) []LineInfo {
	if src == "" {
		return nil
	}
	return NewInspector(lang).Inspect(src)
}

func splitLines(src string) []string {
	trimmed := strings.TrimSuffix(src, "\n")
	lines := strings.Split(trimmed, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSuffix(line, "\r")
	}
	return lines
}

func classifySpan(class crayon.Class) LayerKind {
	switch class {
	case crayon.Comment, crayon.Doc:
		return CommentLayer
	case crayon.String, crayon.Escape, crayon.Regex:
		return StringLayer
	}
	return CodeLayer
}

func buildLayers(lang *crayon.Language, lineLen int, spans []crayon.Span, startState crayon.StateInfo) []Layer {
	if lineLen <= 0 {
		return nil
	}
	hostName := ""
	if lang != nil {
		hostName = lang.Name()
	}
	embed := startState.EmbedDepth > 0
	activeLang := hostName
	if embed && len(startState.EmbedLanguages) > 0 {
		activeLang = startState.EmbedLanguages[len(startState.EmbedLanguages)-1]
	}

	limit := int32(lineLen)
	pos := int32(0)
	var layers []Layer
	for _, sp := range spans {
		start, end := sp.Start, sp.End
		if start < pos {
			start = pos
		}
		if end > limit {
			end = limit
		}
		if start >= end {
			continue
		}
		if start > pos {
			layers = appendLayer(layers, Layer{Kind: CodeLayer, Start: pos, End: start, Embed: embed, Language: activeLang})
		}
		layers = appendLayer(layers, Layer{
			Kind:     classifySpan(sp.Class),
			Start:    start,
			End:      end,
			Embed:    embed,
			Language: activeLang,
		})
		pos = end
	}
	if pos < limit {
		layers = appendLayer(layers, Layer{Kind: CodeLayer, Start: pos, End: limit, Embed: embed, Language: activeLang})
	}
	return layers
}

func appendLayer(layers []Layer, layer Layer) []Layer {
	if layer.End <= layer.Start {
		return layers
	}
	if n := len(layers); n > 0 {
		last := &layers[n-1]
		if last.Kind == layer.Kind && last.Embed == layer.Embed &&
			last.Language == layer.Language && last.End == layer.Start {
			last.End = layer.End
			return layers
		}
	}
	return append(layers, layer)
}
