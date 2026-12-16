package html

import (
	"io"
	"strconv"
	"strings"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/theme"
)

const defaultClassPrefix = "crayon-"

var classSuffixes = [crayon.ClassCount]string{
	crayon.Plain:     "",
	crayon.Keyword:   "kw",
	crayon.Type:      "ty",
	crayon.Function:  "fn",
	crayon.String:    "str",
	crayon.Escape:    "esc",
	crayon.Number:    "num",
	crayon.Constant:  "const",
	crayon.Boolean:   "bool",
	crayon.Key:       "key",
	crayon.Tag:       "tag",
	crayon.Comment:   "cmt",
	crayon.Doc:       "doc",
	crayon.Operator:  "op",
	crayon.Punct:     "punct",
	crayon.Directive: "dir",
	crayon.Attribute: "attr",
	crayon.Builtin:   "builtin",
	crayon.Heading:   "heading",
	crayon.Macro:     "macro",
	crayon.Label:     "label",
	crayon.Regex:     "regex",
	crayon.Property:  "prop",
}

// Options configures an HTML [Formatter]. The zero value uses
// [theme.Default] with inline style attributes, prefix "crayon-", and bare
// span output.
type Options struct {
	Theme       *theme.Theme
	WithClasses bool
	ClassPrefix string
	Standalone  bool
	LineNumbers bool
	StartLine   int
}

// Formatter renders crayon-tokenized source code as escaped HTML. A Formatter
// is immutable after construction via [New] and safe for concurrent use across
// goroutines. Methods are safe to call on a nil *Formatter, falling back to
// default options.
type Formatter struct {
	theme       *theme.Theme
	withClasses bool
	prefix      string
	standalone  bool
	lineNumbers bool
	startLine   int
	preOpen     string
	lineNumOpen string
	classOpen   [crayon.ClassCount]string
}

var defaultFormatter = New(Options{})

// New constructs a [Formatter] configured by opts.
func New(opts Options) *Formatter {
	th := opts.Theme
	if th == nil {
		th = theme.Default
	}
	prefix := sanitizePrefix(opts.ClassPrefix)
	startLine := opts.StartLine
	if startLine <= 0 {
		startLine = 1
	}
	f := &Formatter{
		theme:       th,
		withClasses: opts.WithClasses,
		prefix:      prefix,
		standalone:  opts.Standalone,
		lineNumbers: opts.LineNumbers,
		startLine:   startLine,
	}
	if opts.WithClasses {
		f.preOpen = `<pre class="` + prefix + `pre"><code>`
		f.lineNumOpen = `<span class="` + prefix + `ln">`
		for cls := crayon.Keyword; cls < crayon.ClassCount; cls++ {
			if suffix := classSuffixes[cls]; suffix != "" {
				f.classOpen[cls] = `<span class="` + prefix + suffix + `">`
			}
		}
		return f
	}
	preStyle := buildBaseStyle(th)
	if preStyle != "" {
		f.preOpen = `<pre style="` + preStyle + `"><code>`
	} else {
		f.preOpen = `<pre><code>`
	}
	cmtFG := th.Style(crayon.Comment).Foreground
	if cmtFG.Set {
		f.lineNumOpen = `<span style="color:` + cmtFG.Hex() + `;user-select:none;">`
	} else {
		f.lineNumOpen = `<span style="user-select:none;">`
	}
	for cls := crayon.Plain; cls < crayon.ClassCount; cls++ {
		if css := buildInlineStyle(th.Style(cls)); css != "" {
			f.classOpen[cls] = `<span style="` + css + `">`
		}
	}
	return f
}

func (f *Formatter) effective() *Formatter {
	if f == nil {
		return defaultFormatter
	}
	return f
}

func sanitizePrefix(p string) string {
	if p == "" {
		return defaultClassPrefix
	}
	var b strings.Builder
	b.Grow(len(p))
	for i := range len(p) {
		c := p[i]
		if ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9') || c == '-' || c == '_' {
			b.WriteByte(c)
		}
	}
	if b.Len() == 0 {
		return defaultClassPrefix
	}
	return b.String()
}

func buildBaseStyle(th *theme.Theme) string {
	var b strings.Builder
	if bg := th.Background(); bg.Set {
		b.WriteString("background-color:")
		b.WriteString(bg.Hex())
		b.WriteByte(';')
	}
	if fg := th.Foreground(); fg.Set {
		b.WriteString("color:")
		b.WriteString(fg.Hex())
		b.WriteByte(';')
	}
	return b.String()
}

func buildInlineStyle(st theme.Style) string {
	if st.IsZero() {
		return ""
	}
	var b strings.Builder
	if st.Foreground.Set {
		b.WriteString("color:")
		b.WriteString(st.Foreground.Hex())
		b.WriteByte(';')
	}
	if st.Background.Set {
		b.WriteString("background-color:")
		b.WriteString(st.Background.Hex())
		b.WriteByte(';')
	}
	if st.Bold {
		b.WriteString("font-weight:bold;")
	}
	if st.Italic {
		b.WriteString("font-style:italic;")
	}
	if st.Faint {
		b.WriteString("opacity:0.75;")
	}
	if st.Underline && st.Strikethrough {
		b.WriteString("text-decoration:underline line-through;")
	} else if st.Underline {
		b.WriteString("text-decoration:underline;")
	} else if st.Strikethrough {
		b.WriteString("text-decoration:line-through;")
	}
	return b.String()
}

// Format scans src using lang and writes escaped HTML output to w. If lang is
// nil, src is HTML-escaped without token spans while preserving line numbers,
// standalone wrappers, and line endings.
func (f *Formatter) Format(w io.Writer, lang *crayon.Language, src string) error {
	if w == nil {
		return nil
	}
	f = f.effective()
	if src == "" && !f.standalone {
		return nil
	}
	var buf [4096]byte
	out := buf[:0]
	if f.standalone {
		out = append(out, f.preOpen...)
	}

	var spanArr [64]crayon.Span
	spans := spanArr[:0]
	scanner := crayon.NewScanner(lang)

	width := 0
	lineNum := f.startLine
	if f.lineNumbers && src != "" {
		lines := countLines(src)
		width = digitWidth(lineNum + max(lines-1, 0))
	}

	pos := 0
	for pos < len(src) {
		nl := strings.IndexByte(src[pos:], '\n')
		var rawLine string
		hasNL := nl >= 0
		if hasNL {
			rawLine = src[pos : pos+nl]
			pos += nl + 1
		} else {
			rawLine = src[pos:]
			pos = len(src)
		}
		line := strings.TrimSuffix(rawLine, "\r")

		if f.lineNumbers {
			out = appendLineNumberHTML(out, lineNum, width, f.lineNumOpen)
			lineNum++
		}
		if scanner != nil {
			spans = scanner.ScanLine(spans[:0], line)
			out = appendFormattedHTML(out, line, spans, &f.classOpen)
		} else {
			out = appendEscapedHTML(out, line)
		}
		if hasNL {
			out = append(out, '\n')
		}
		if len(out) >= 4096 {
			if _, err := w.Write(out); err != nil {
				return err
			}
			out = out[:0]
		}
	}
	if f.standalone {
		out = append(out, "</code></pre>"...)
	}
	if len(out) > 0 {
		_, err := w.Write(out)
		return err
	}
	return nil
}

// FormatString scans src using lang and returns the formatted HTML string.
func (f *Formatter) FormatString(lang *crayon.Language, src string) string {
	var b strings.Builder
	b.Grow(len(src) + len(src)/2)
	_ = f.Format(&b, lang, src)
	return b.String()
}

// FormatLine writes HTML for a single tokenized source line (without trailing
// newline) using precomputed [crayon.Span] values. Out-of-bounds or overlapping
// spans are safely clamped.
func (f *Formatter) FormatLine(w io.Writer, line string, spans []crayon.Span) error {
	if w == nil {
		return nil
	}
	f = f.effective()
	var buf [512]byte
	out := appendFormattedHTML(buf[:0], line, spans, &f.classOpen)
	_, err := w.Write(out)
	return err
}

// FormatTokens writes HTML for a single tokenized source line (without trailing
// newline) using packed [crayon.Token] values.
func (f *Formatter) FormatTokens(w io.Writer, line string, tokens []crayon.Token) error {
	if w == nil {
		return nil
	}
	var spanArr [64]crayon.Span
	spans := spanArr[:0]
	for _, tok := range tokens {
		spans = append(spans, tok.Span())
	}
	return f.FormatLine(w, line, spans)
}

// CSS writes a CSS stylesheet matching f's theme and class prefix to w.
func (f *Formatter) CSS(w io.Writer) error {
	if w == nil {
		return nil
	}
	f = f.effective()
	var b strings.Builder
	if base := buildBaseStyle(f.theme); base != "" {
		b.WriteByte('.')
		b.WriteString(f.prefix)
		b.WriteString("pre { ")
		b.WriteString(base)
		b.WriteString(" }\n")
	}
	b.WriteByte('.')
	b.WriteString(f.prefix)
	b.WriteString("ln { ")
	if cmt := f.theme.Style(crayon.Comment).Foreground; cmt.Set {
		b.WriteString("color:")
		b.WriteString(cmt.Hex())
		b.WriteByte(';')
	}
	b.WriteString("user-select:none; }\n")

	for cls := crayon.Keyword; cls < crayon.ClassCount; cls++ {
		suffix := classSuffixes[cls]
		css := buildInlineStyle(f.theme.Style(cls))
		if suffix == "" || css == "" {
			continue
		}
		b.WriteByte('.')
		b.WriteString(f.prefix)
		b.WriteString(suffix)
		b.WriteString(" { ")
		b.WriteString(css)
		b.WriteString(" }\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// Format scans src using lang and th with inline CSS styles and writes HTML to
// w. When th is nil, [theme.Default] is used.
func Format(w io.Writer, lang *crayon.Language, src string, th *theme.Theme) error {
	if th == nil || th == theme.Default {
		return defaultFormatter.Format(w, lang, src)
	}
	return New(Options{Theme: th}).Format(w, lang, src)
}

// FormatString scans src using lang and th with inline CSS styles and returns
// the formatted HTML string. When th is nil, [theme.Default] is used.
func FormatString(lang *crayon.Language, src string, th *theme.Theme) string {
	var b strings.Builder
	b.Grow(len(src) + len(src)/2)
	_ = Format(&b, lang, src, th)
	return b.String()
}

// CSS returns the stylesheet string for th using class prefix (defaulting to
// "crayon-" when empty). When th is nil, [theme.Default] is used.
func CSS(th *theme.Theme, prefix string) string {
	var b strings.Builder
	_ = New(Options{Theme: th, WithClasses: true, ClassPrefix: prefix}).CSS(&b)
	return b.String()
}

func appendFormattedHTML(out []byte, line string, spans []crayon.Span, classOpen *[crayon.ClassCount]string) []byte {
	pos := 0
	n := len(line)
	for _, sp := range spans {
		start := max(int(sp.Start), pos)
		end := min(int(sp.End), n)
		if end <= start {
			continue
		}
		if start > pos {
			out = appendEscapedHTML(out, line[pos:start])
		}
		var tag string
		if sp.Class < crayon.ClassCount {
			tag = classOpen[sp.Class]
		}
		if tag != "" {
			out = append(out, tag...)
			out = appendEscapedHTML(out, line[start:end])
			out = append(out, "</span>"...)
		} else {
			out = appendEscapedHTML(out, line[start:end])
		}
		pos = end
	}
	if pos < n {
		out = appendEscapedHTML(out, line[pos:])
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

func appendLineNumberHTML(out []byte, lineNum, width int, openTag string) []byte {
	out = append(out, openTag...)
	var numBuf [24]byte
	s := strconv.AppendInt(numBuf[:0], int64(lineNum), 10)
	for range width - len(s) {
		out = append(out, ' ')
	}
	out = append(out, s...)
	out = append(out, ' ')
	return append(out, "</span>"...)
}

func countLines(src string) int {
	if src == "" {
		return 0
	}
	n := strings.Count(src, "\n")
	if src[len(src)-1] != '\n' {
		n++
	}
	return n
}

func digitWidth(n int) int {
	w := 1
	for n >= 10 {
		n /= 10
		w++
	}
	return w
}
