package annotate

import (
	"strconv"
	"strings"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/theme"
)

// Options configures a [Renderer]. The zero value uses [theme.Default],
// fragment HTML output, and colored ANSI output.
type Options struct {
	// Theme supplies token and base colors. Nil selects [theme.Default].
	Theme *theme.Theme
	// Standalone wraps HTML output in <pre><code>...</code></pre>.
	Standalone bool
	// NoColor disables all ANSI escape sequences, including hyperlinks.
	NoColor bool
}

// Renderer renders crayon tokens plus annotation overlays to ANSI or HTML.
// Renderer is immutable after construction and safe for concurrent use.
// Methods on a nil *Renderer use default options.
type Renderer struct {
	theme      *theme.Theme
	standalone bool
	noColor    bool
}

var defaultRenderer = New(Options{})

// New constructs a Renderer configured by opts.
func New(opts Options) *Renderer {
	th := opts.Theme
	if th == nil {
		th = theme.Default
	}
	return &Renderer{
		theme:      th,
		standalone: opts.Standalone,
		noColor:    opts.NoColor,
	}
}

func (r *Renderer) effective() *Renderer {
	if r == nil {
		return defaultRenderer
	}
	return r
}

// RenderANSI renders src with lang syntax highlighting and overlays as ANSI
// text. If lang is nil, source text is rendered without syntax styling.
func (r *Renderer) RenderANSI(lang *crayon.Language, src string, overlays []Overlay) string {
	return renderANSI(r.effective(), lang, src, overlays)
}

// RenderHTML renders src with lang syntax highlighting and overlays as escaped
// HTML. If lang is nil, source text is escaped without syntax styling.
func (r *Renderer) RenderHTML(lang *crayon.Language, src string, overlays []Overlay) string {
	return renderHTML(r.effective(), lang, src, overlays)
}

// Annotations returns the resolved overlays for src, including diagnostics and
// prose notes, in ascending start order.
func (r *Renderer) Annotations(src string, overlays []Overlay) []Annotation {
	return Resolve(src, overlays)
}

// RenderANSI renders src with lang, th, and overlays as ANSI text. Nil th uses
// [theme.Default].
func RenderANSI(lang *crayon.Language, src string, th *theme.Theme, overlays []Overlay) string {
	return New(Options{Theme: th}).RenderANSI(lang, src, overlays)
}

// RenderHTML renders src with lang, th, and overlays as escaped HTML. Nil th
// uses [theme.Default].
func RenderHTML(lang *crayon.Language, src string, th *theme.Theme, overlays []Overlay) string {
	return New(Options{Theme: th}).RenderHTML(lang, src, overlays)
}

// Annotations returns the resolved overlays for src, including diagnostics and
// prose notes, in ascending start order.
func Annotations(src string, overlays []Overlay) []Annotation {
	return Resolve(src, overlays)
}

// style is the composed visual style of a rendered segment.
type style struct {
	fg, bg    theme.Color
	bold      bool
	italic    bool
	underline bool
	faint     bool
	strike    bool
}

func styleFromTheme(st theme.Style) style {
	return style{
		fg:        st.Foreground,
		bg:        st.Background,
		bold:      st.Bold,
		italic:    st.Italic,
		underline: st.Underline,
		faint:     st.Faint,
		strike:    st.Strikethrough,
	}
}

func (s style) isZero() bool {
	return !s.fg.Set && !s.bg.Set && !s.bold && !s.italic && !s.underline && !s.faint && !s.strike
}

// applyANSIOverlay layers ov onto st and updates the active link target.
func applyANSIOverlay(st *style, linkURL *string, ov Overlay) {
	switch ov.Kind {
	case Swatch:
		if ov.Color.Set {
			st.bg = ov.Color
		}
	case Diagnostic:
		st.underline = true
	case Prose:
		st.italic = true
	case Link:
		st.underline = true
		*linkURL = ov.URL
	}
}

func renderANSI(r *Renderer, lang *crayon.Language, src string, overlays []Overlay) string {
	if src == "" {
		return ""
	}
	resolved := resolveForRender(src, overlays)
	scanner := crayon.NewScanner(lang)
	var out []byte
	out = make([]byte, 0, len(src)+len(src)/4)
	var spans []crayon.Span
	splitLines(src, func(start, end int, line string, hasNL bool) {
		if scanner != nil {
			spans = scanner.ScanLine(spans[:0], line)
		} else {
			spans = spans[:0]
		}
		local := lineOverlays(resolved, start, end)
		out = appendANSILine(out, r, line, spans, local)
		if hasNL {
			out = append(out, '\n')
		}
	})
	return string(out)
}

func appendANSILine(out []byte, r *Renderer, line string, spans []crayon.Span, overlays []lineOverlay) []byte {
	if line == "" {
		return out
	}
	bounds := lineBounds(line, spans, overlays)
	si := 0
	for i := 0; i+1 < len(bounds); i++ {
		start, end := bounds[i], bounds[i+1]
		if end <= start {
			continue
		}
		cls := classAt(spans, &si, start, end)
		st := styleFromTheme(r.theme.Style(cls))
		var linkURL string
		for _, lo := range overlays {
			if lo.start <= start && lo.end >= end {
				applyANSIOverlay(&st, &linkURL, lo.ov)
			}
		}
		out = appendANSISegment(out, line[start:end], st, linkURL, r.noColor)
	}
	return out
}

func appendANSISegment(out []byte, text string, st style, linkURL string, noColor bool) []byte {
	if noColor {
		return append(out, text...)
	}
	url := sanitizeANSIURL(linkURL)
	if url != "" {
		out = append(out, "\x1b]8;;"...)
		out = append(out, url...)
		out = append(out, "\x1b\\"...)
	}
	styled := !st.isZero()
	if styled {
		out = append(out, "\x1b["...)
		out = appendSGR(out, st)
		out = append(out, 'm')
	}
	out = append(out, text...)
	if styled {
		out = append(out, "\x1b[0m"...)
	}
	if url != "" {
		out = append(out, "\x1b]8;;\x1b\\"...)
	}
	return out
}

func appendSGR(out []byte, st style) []byte {
	first := true
	addCode := func(code string) {
		if !first {
			out = append(out, ';')
		}
		first = false
		out = append(out, code...)
	}
	addColor := func(c theme.Color, bg bool) {
		if !first {
			out = append(out, ';')
		}
		first = false
		if bg {
			out = append(out, "48;2;"...)
		} else {
			out = append(out, "38;2;"...)
		}
		out = strconv.AppendInt(out, int64(c.R), 10)
		out = append(out, ';')
		out = strconv.AppendInt(out, int64(c.G), 10)
		out = append(out, ';')
		out = strconv.AppendInt(out, int64(c.B), 10)
	}
	if st.bold {
		addCode("1")
	}
	if st.faint {
		addCode("2")
	}
	if st.italic {
		addCode("3")
	}
	if st.underline {
		addCode("4")
	}
	if st.strike {
		addCode("9")
	}
	if st.fg.Set {
		addColor(st.fg, false)
	}
	if st.bg.Set {
		addColor(st.bg, true)
	}
	return out
}

// sanitizeANSIURL drops ASCII control characters so a URL cannot terminate or
// inject terminal escape sequences.
func sanitizeANSIURL(raw string) string {
	if raw == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func renderHTML(r *Renderer, lang *crayon.Language, src string, overlays []Overlay) string {
	if src == "" && !r.standalone {
		return ""
	}
	resolved := resolveForRender(src, overlays)
	scanner := crayon.NewScanner(lang)
	var out []byte
	if r.standalone {
		out = append(out, "<pre><code>"...)
	}
	var spans []crayon.Span
	splitLines(src, func(start, end int, line string, hasNL bool) {
		if scanner != nil {
			spans = scanner.ScanLine(spans[:0], line)
		} else {
			spans = spans[:0]
		}
		local := lineOverlays(resolved, start, end)
		out = appendHTMLLine(out, r, line, spans, local)
		if hasNL {
			out = append(out, '\n')
		}
	})
	if r.standalone {
		out = append(out, "</code></pre>"...)
	}
	return string(out)
}

func appendHTMLLine(out []byte, r *Renderer, line string, spans []crayon.Span, overlays []lineOverlay) []byte {
	if line == "" {
		return out
	}
	bounds := lineBounds(line, spans, overlays)
	si := 0
	for i := 0; i+1 < len(bounds); i++ {
		start, end := bounds[i], bounds[i+1]
		if end <= start {
			continue
		}
		cls := classAt(spans, &si, start, end)
		st := styleFromTheme(r.theme.Style(cls))
		var active [4]Overlay
		var has [4]bool
		for _, lo := range overlays {
			if lo.start <= start && lo.end >= end {
				active[lo.ov.Kind] = lo.ov
				has[lo.ov.Kind] = true
			}
		}
		if has[Swatch] && active[Swatch].Color.Set {
			st.bg = active[Swatch].Color
		}
		if has[Prose] {
			st.italic = true
		}
		if has[Diagnostic] {
			st.underline = true
		}
		if has[Link] {
			st.underline = true
		}
		out = appendHTMLSegment(out, line[start:end], st, active, has)
	}
	return out
}

func appendHTMLSegment(out []byte, text string, st style, active [4]Overlay, has [4]bool) []byte {
	var closed [4]string
	nclosed := 0
	if has[Link] {
		ov := active[Link]
		if url := safeHTMLURL(ov.URL); url != "" {
			out = append(out, `<a class="crayon-link" href="`...)
			out = appendEscapedHTML(out, url)
			out = appendHTMLTitle(out, ov.Message)
			out = append(out, `">`...)
			closed[nclosed] = `</a>`
		} else {
			out = append(out, `<span class="crayon-link"`...)
			out = appendHTMLTitle(out, ov.Message)
			out = append(out, `>`...)
			closed[nclosed] = `</span>`
		}
		nclosed++
	}
	if has[Diagnostic] {
		ov := active[Diagnostic]
		sev := ov.Severity.String()
		out = append(out, `<span class="crayon-diagnostic crayon-diagnostic-`...)
		out = append(out, sev...)
		out = append(out, `" data-severity="`...)
		out = append(out, sev...)
		out = append(out, '"')
		out = appendHTMLTitle(out, ov.Message)
		out = append(out, '>')
		closed[nclosed] = `</span>`
		nclosed++
	}
	if has[Prose] {
		out = append(out, `<span class="crayon-prose"`...)
		out = appendHTMLTitle(out, active[Prose].Text)
		out = append(out, '>')
		closed[nclosed] = `</span>`
		nclosed++
	}
	if has[Swatch] && active[Swatch].Color.Set {
		hex := active[Swatch].Color.Hex()
		out = append(out, `<span class="crayon-swatch" data-color="`...)
		out = append(out, hex...)
		out = append(out, `">`...)
		closed[nclosed] = `</span>`
		nclosed++
	}
	if !st.isZero() {
		out = append(out, `<span style="`...)
		out = appendInlineStyleHTML(out, st)
		out = append(out, `">`...)
		out = appendEscapedHTML(out, text)
		out = append(out, `</span>`...)
	} else {
		out = appendEscapedHTML(out, text)
	}
	for i := nclosed - 1; i >= 0; i-- {
		out = append(out, closed[i]...)
	}
	return out
}

func appendHTMLTitle(out []byte, title string) []byte {
	if title == "" {
		return out
	}
	out = append(out, ` title="`...)
	out = appendEscapedHTML(out, title)
	return append(out, '"')
}

// safeHTMLURL rejects control characters and active URL schemes that could
// execute script when placed in an anchor href.
func safeHTMLURL(raw string) string {
	if raw == "" {
		return ""
	}
	for i := range len(raw) {
		if raw[i] < 0x20 || raw[i] == 0x7f {
			return ""
		}
	}
	url := strings.TrimSpace(raw)
	if url == "" {
		return ""
	}
	lower := strings.ToLower(url)
	for _, scheme := range [...]string{"javascript:", "vbscript:", "data:"} {
		if strings.HasPrefix(lower, scheme) {
			return ""
		}
	}
	return url
}

func appendInlineStyleHTML(out []byte, st style) []byte {
	if st.fg.Set {
		out = append(out, "color:"...)
		out = append(out, st.fg.Hex()...)
		out = append(out, ';')
	}
	if st.bg.Set {
		out = append(out, "background-color:"...)
		out = append(out, st.bg.Hex()...)
		out = append(out, ';')
	}
	if st.bold {
		out = append(out, "font-weight:bold;"...)
	}
	if st.italic {
		out = append(out, "font-style:italic;"...)
	}
	if st.faint {
		out = append(out, "opacity:0.75;"...)
	}
	if st.underline && st.strike {
		out = append(out, "text-decoration:underline line-through;"...)
	} else if st.underline {
		out = append(out, "text-decoration:underline;"...)
	} else if st.strike {
		out = append(out, "text-decoration:line-through;"...)
	}
	return out
}

func appendEscapedHTML(out []byte, s string) []byte {
	last := 0
	for i := range len(s) {
		var esc string
		switch s[i] {
		case '&':
			esc = "&amp;"
		case '<':
			esc = "&lt;"
		case '>':
			esc = "&gt;"
		case '"':
			esc = "&quot;"
		case '\'':
			esc = "&#39;"
		default:
			continue
		}
		out = append(out, s[last:i]...)
		out = append(out, esc...)
		last = i + 1
	}
	return append(out, s[last:]...)
}
