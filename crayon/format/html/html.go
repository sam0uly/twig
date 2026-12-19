package html

import (
	"io"
	"strconv"
	"strings"
	"sync"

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

	var buf [4096]byte
	out := buf[:0]
	var preStart, preEnd, lineStart, lineEnd int
	var off [crayon.ClassCount + 1]int
	if opts.WithClasses {
		preStart = len(out)
		out = append(out, `<pre class="`...)
		out = append(out, prefix...)
		out = append(out, `pre"><code>`...)
		preEnd = len(out)

		lineStart = len(out)
		out = append(out, `<span class="`...)
		out = append(out, prefix...)
		out = append(out, `ln">`...)
		lineEnd = len(out)

		for cls := crayon.Plain; cls < crayon.ClassCount; cls++ {
			off[cls] = len(out)
			if suffix := classSuffixes[cls]; suffix != "" {
				out = append(out, `<span class="`...)
				out = append(out, prefix...)
				out = append(out, suffix...)
				out = append(out, `">`...)
			}
		}
		off[crayon.ClassCount] = len(out)
	} else {
		preStart = len(out)
		if th.Background().Set || th.Foreground().Set {
			out = append(out, `<pre style="`...)
			out = appendBaseStyle(out, th)
			out = append(out, `"><code>`...)
		} else {
			out = append(out, `<pre><code>`...)
		}
		preEnd = len(out)

		lineStart = len(out)
		out = append(out, `<span style="`...)
		if cmtFG := th.Style(crayon.Comment).Foreground; cmtFG.Set {
			out = append(out, "color:"...)
			out = appendColorHex(out, cmtFG)
			out = append(out, ';')
		}
		out = append(out, `user-select:none;">`...)
		lineEnd = len(out)

		for cls := crayon.Plain; cls < crayon.ClassCount; cls++ {
			off[cls] = len(out)
			st := th.Style(cls)
			if st.IsZero() {
				continue
			}
			out = append(out, `<span style="`...)
			out = appendInlineStyle(out, st)
			out = append(out, `">`...)
		}
		off[crayon.ClassCount] = len(out)
	}

	blob := string(out)
	f.preOpen = blob[preStart:preEnd]
	f.lineNumOpen = blob[lineStart:lineEnd]
	for cls := crayon.Plain; cls < crayon.ClassCount; cls++ {
		f.classOpen[cls] = blob[off[cls]:off[cls+1]]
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
	valid := true
	for i := 0; i < len(p); i++ {
		c := p[i]
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '-' && c != '_' {
			valid = false
			break
		}
	}
	if valid {
		return p
	}
	var buf [64]byte
	out := buf[:0]
	for i := 0; i < len(p); i++ {
		c := p[i]
		if ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9') || c == '-' || c == '_' {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return defaultClassPrefix
	}
	return string(out)
}

const hexDigits = "0123456789abcdef"

func appendColorHex(dst []byte, c theme.Color) []byte {
	if !c.Set {
		return dst
	}
	return append(dst, '#',
		hexDigits[c.R>>4], hexDigits[c.R&0x0f],
		hexDigits[c.G>>4], hexDigits[c.G&0x0f],
		hexDigits[c.B>>4], hexDigits[c.B&0x0f])
}

func appendBaseStyle(dst []byte, th *theme.Theme) []byte {
	if bg := th.Background(); bg.Set {
		dst = append(dst, "background-color:"...)
		dst = appendColorHex(dst, bg)
		dst = append(dst, ';')
	}
	if fg := th.Foreground(); fg.Set {
		dst = append(dst, "color:"...)
		dst = appendColorHex(dst, fg)
		dst = append(dst, ';')
	}
	return dst
}

func appendInlineStyle(dst []byte, st theme.Style) []byte {
	if st.IsZero() {
		return dst
	}
	if st.Foreground.Set {
		dst = append(dst, "color:"...)
		dst = appendColorHex(dst, st.Foreground)
		dst = append(dst, ';')
	}
	if st.Background.Set {
		dst = append(dst, "background-color:"...)
		dst = appendColorHex(dst, st.Background)
		dst = append(dst, ';')
	}
	if st.Bold {
		dst = append(dst, "font-weight:bold;"...)
	}
	if st.Italic {
		dst = append(dst, "font-style:italic;"...)
	}
	if st.Faint {
		dst = append(dst, "opacity:0.75;"...)
	}
	if st.Underline && st.Strikethrough {
		dst = append(dst, "text-decoration:underline line-through;"...)
	} else if st.Underline {
		dst = append(dst, "text-decoration:underline;"...)
	} else if st.Strikethrough {
		dst = append(dst, "text-decoration:line-through;"...)
	}
	return dst
}

type scratch struct {
	buf   []byte
	spans []crayon.Span
}

var scratchPool = sync.Pool{
	New: func() any {
		return &scratch{
			buf:   make([]byte, 0, 4096),
			spans: make([]crayon.Span, 0, 64),
		}
	},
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
	s := scratchPool.Get().(*scratch)
	out := s.buf[:0]
	spans := s.spans[:0]
	defer func() {
		s.buf = out[:0]
		s.spans = spans[:0]
		scratchPool.Put(s)
	}()
	if f.standalone {
		out = append(out, f.preOpen...)
	}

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
	s := scratchPool.Get().(*scratch)
	out := appendFormattedHTML(s.buf[:0], line, spans, &f.classOpen)
	defer func() {
		s.buf = out[:0]
		scratchPool.Put(s)
	}()
	_, err := w.Write(out)
	return err
}

// FormatTokens writes HTML for a single tokenized source line (without trailing
// newline) using packed [crayon.Token] values.
func (f *Formatter) FormatTokens(w io.Writer, line string, tokens []crayon.Token) error {
	if w == nil {
		return nil
	}
	f = f.effective()
	s := scratchPool.Get().(*scratch)
	spans := s.spans[:0]
	for _, tok := range tokens {
		spans = append(spans, tok.Span())
	}
	out := appendFormattedHTML(s.buf[:0], line, spans, &f.classOpen)
	defer func() {
		s.buf = out[:0]
		s.spans = spans[:0]
		scratchPool.Put(s)
	}()
	_, err := w.Write(out)
	return err
}

// CSS writes a CSS stylesheet matching f's theme and class prefix to w.
func (f *Formatter) CSS(w io.Writer) error {
	if w == nil {
		return nil
	}
	f = f.effective()
	s := scratchPool.Get().(*scratch)
	out := s.buf[:0]
	defer func() {
		s.buf = out[:0]
		scratchPool.Put(s)
	}()
	if f.theme.Background().Set || f.theme.Foreground().Set {
		out = append(out, '.')
		out = append(out, f.prefix...)
		out = append(out, "pre { "...)
		out = appendBaseStyle(out, f.theme)
		out = append(out, " }\n"...)
	}
	out = append(out, '.')
	out = append(out, f.prefix...)
	out = append(out, "ln { "...)
	if cmt := f.theme.Style(crayon.Comment).Foreground; cmt.Set {
		out = append(out, "color:"...)
		out = appendColorHex(out, cmt)
		out = append(out, ';')
	}
	out = append(out, "user-select:none; }\n"...)

	for cls := crayon.Keyword; cls < crayon.ClassCount; cls++ {
		suffix := classSuffixes[cls]
		st := f.theme.Style(cls)
		if suffix == "" || st.IsZero() {
			continue
		}
		out = append(out, '.')
		out = append(out, f.prefix...)
		out = append(out, suffix...)
		out = append(out, " { "...)
		out = appendInlineStyle(out, st)
		out = append(out, " }\n"...)
	}
	_, err := w.Write(out)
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
