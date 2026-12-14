package ansi

import (
	"io"
	"strconv"
	"strings"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/theme"
)

// Profile selects the terminal color capability targeted by a [Formatter].
type Profile uint8

const (
	// TrueColor emits 24-bit RGB SGR sequences (default).
	TrueColor Profile = iota
	// ANSI256 quantizes theme colors to the 256-color xterm palette.
	ANSI256
	// ANSI16 quantizes theme colors to standard 16-color ANSI codes.
	ANSI16
	// NoColor disables all ANSI escape sequences and emits plain source text.
	NoColor
)

// Options configures an ANSI [Formatter]. The zero value selects
// [theme.Default] with [TrueColor] output, no line numbers, and transparent
// background.
type Options struct {
	Theme       *theme.Theme
	Profile     Profile
	LineNumbers bool
	StartLine   int
	Background  bool
}

// Formatter renders crayon-tokenized source code with ANSI escape sequences.
// A Formatter is immutable after construction via [New] and safe for
// concurrent use across goroutines. Methods are safe to call on a nil
// *Formatter, falling back to default options.
type Formatter struct {
	profile     Profile
	lineNumbers bool
	startLine   int
	bgOpen      string
	lineNumOpen string
	classOpen   [crayon.ClassCount]string
	resetSeq    string
}

var defaultFormatter = New(Options{})

// New constructs a [Formatter] configured by opts.
func New(opts Options) *Formatter {
	th := opts.Theme
	if th == nil {
		th = theme.Default
	}
	startLine := opts.StartLine
	if startLine <= 0 {
		startLine = 1
	}
	f := &Formatter{
		profile:     opts.Profile,
		lineNumbers: opts.LineNumbers,
		startLine:   startLine,
	}
	if opts.Profile == NoColor {
		return f
	}
	f.resetSeq = "\x1b[0m"
	if opts.Background && th.Background().Set {
		f.bgOpen = "\x1b[" + colorSGR(th.Background(), true, opts.Profile) + "m"
	}
	if opts.LineNumbers {
		gutter := theme.Style{Foreground: th.Style(crayon.Comment).Foreground, Faint: true}
		f.lineNumOpen = buildSGR(gutter, opts.Profile)
	}
	for cls := crayon.Plain; cls < crayon.ClassCount; cls++ {
		f.classOpen[cls] = buildSGR(th.Style(cls), opts.Profile)
	}
	return f
}

func (f *Formatter) effective() *Formatter {
	if f == nil {
		return defaultFormatter
	}
	return f
}

func colorSGR(c theme.Color, bg bool, prof Profile) string {
	switch prof {
	case TrueColor:
		prefix := "38;2;"
		if bg {
			prefix = "48;2;"
		}
		return prefix + strconv.Itoa(int(c.R)) + ";" + strconv.Itoa(int(c.G)) + ";" + strconv.Itoa(int(c.B))
	case ANSI256:
		prefix := "38;5;"
		if bg {
			prefix = "48;5;"
		}
		return prefix + strconv.Itoa(int(rgbTo256(c.R, c.G, c.B)))
	case ANSI16:
		idx := int(rgbTo16(c.R, c.G, c.B))
		base := 30
		if idx >= 8 {
			base = 90
			idx -= 8
		}
		if bg {
			base += 10
		}
		return strconv.Itoa(base + idx)
	default:
		return ""
	}
}

func buildSGR(st theme.Style, prof Profile) string {
	if prof == NoColor || st.IsZero() {
		return ""
	}
	var b strings.Builder
	b.WriteString("\x1b[")
	wrote := false
	addCode := func(code string) {
		if code == "" {
			return
		}
		if wrote {
			b.WriteByte(';')
		}
		b.WriteString(code)
		wrote = true
	}
	if st.Bold {
		addCode("1")
	}
	if st.Faint {
		addCode("2")
	}
	if st.Italic {
		addCode("3")
	}
	if st.Underline {
		addCode("4")
	}
	if st.Strikethrough {
		addCode("9")
	}
	if st.Foreground.Set {
		addCode(colorSGR(st.Foreground, false, prof))
	}
	if st.Background.Set {
		addCode(colorSGR(st.Background, true, prof))
	}
	if !wrote {
		return ""
	}
	b.WriteByte('m')
	return b.String()
}

// Format scans src using lang and writes ANSI-styled output to w. If lang is
// nil, src is written without token styling while preserving line numbers and
// line endings.
func (f *Formatter) Format(w io.Writer, lang *crayon.Language, src string) error {
	if w == nil || src == "" {
		return nil
	}
	f = f.effective()
	var buf [4096]byte
	out := buf[:0]
	var spanArr [64]crayon.Span
	spans := spanArr[:0]
	scanner := crayon.NewScanner(lang)

	width := 0
	lineNum := f.startLine
	if f.lineNumbers {
		lines := countLines(src)
		width = digitWidth(lineNum + max(lines-1, 0))
	}

	closeSeq := f.resetSeq
	if f.bgOpen != "" {
		closeSeq = f.resetSeq + f.bgOpen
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
			out = appendLineNumber(out, lineNum, width, f.bgOpen, f.lineNumOpen, f.resetSeq)
			lineNum++
		}
		if f.bgOpen != "" {
			out = append(out, f.bgOpen...)
		}
		if scanner != nil {
			spans = scanner.ScanLine(spans[:0], line)
			out = appendFormattedSpans(out, line, spans, &f.classOpen, closeSeq)
		} else {
			out = append(out, line...)
		}
		if f.bgOpen != "" {
			out = append(out, f.resetSeq...)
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
	if len(out) > 0 {
		_, err := w.Write(out)
		return err
	}
	return nil
}

// FormatString scans src using lang and returns the ANSI-styled string.
func (f *Formatter) FormatString(lang *crayon.Language, src string) string {
	var b strings.Builder
	b.Grow(len(src) + len(src)/4)
	_ = f.Format(&b, lang, src)
	return b.String()
}

// FormatLine writes a single tokenized source line (without trailing newline)
// using precomputed [crayon.Span] values. Out-of-bounds or overlapping spans are
// safely clamped.
func (f *Formatter) FormatLine(w io.Writer, line string, spans []crayon.Span) error {
	if w == nil {
		return nil
	}
	f = f.effective()
	closeSeq := f.resetSeq
	if f.bgOpen != "" {
		closeSeq = f.resetSeq + f.bgOpen
	}
	var buf [256]byte
	out := buf[:0]
	if f.bgOpen != "" {
		out = append(out, f.bgOpen...)
	}
	out = appendFormattedSpans(out, line, spans, &f.classOpen, closeSeq)
	if f.bgOpen != "" {
		out = append(out, f.resetSeq...)
	}
	_, err := w.Write(out)
	return err
}

// FormatTokens writes a single tokenized source line (without trailing newline)
// using packed [crayon.Token] values such as those returned by [crayon.Index]
// or [samouly.fun/twig/crayon/diff.Index].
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

// Format scans src using lang and th with [TrueColor] output and writes ANSI
// output to w. When th is nil, [theme.Default] is used.
func Format(w io.Writer, lang *crayon.Language, src string, th *theme.Theme) error {
	if th == nil || th == theme.Default {
		return defaultFormatter.Format(w, lang, src)
	}
	return New(Options{Theme: th}).Format(w, lang, src)
}

// FormatString scans src using lang and th with [TrueColor] output and returns
// the formatted ANSI string. When th is nil, [theme.Default] is used.
func FormatString(lang *crayon.Language, src string, th *theme.Theme) string {
	var b strings.Builder
	b.Grow(len(src) + len(src)/4)
	_ = Format(&b, lang, src, th)
	return b.String()
}

func appendFormattedSpans(out []byte, line string, spans []crayon.Span, classOpen *[crayon.ClassCount]string, closeSeq string) []byte {
	pos := 0
	n := len(line)
	for _, sp := range spans {
		start := max(int(sp.Start), pos)
		end := min(int(sp.End), n)
		if end <= start {
			continue
		}
		if start > pos {
			out = append(out, line[pos:start]...)
		}
		var seq string
		if sp.Class < crayon.ClassCount {
			seq = classOpen[sp.Class]
		}
		if seq != "" {
			out = append(out, seq...)
			out = append(out, line[start:end]...)
			out = append(out, closeSeq...)
		} else {
			out = append(out, line[start:end]...)
		}
		pos = end
	}
	if pos < n {
		out = append(out, line[pos:]...)
	}
	return out
}

func appendLineNumber(out []byte, lineNum, width int, bgOpen, numOpen, resetSeq string) []byte {
	if bgOpen != "" {
		out = append(out, bgOpen...)
	}
	if numOpen != "" {
		out = append(out, numOpen...)
	}
	var numBuf [24]byte
	s := strconv.AppendInt(numBuf[:0], int64(lineNum), 10)
	for range width - len(s) {
		out = append(out, ' ')
	}
	out = append(out, s...)
	out = append(out, ' ')
	if numOpen != "" || bgOpen != "" {
		out = append(out, resetSeq...)
	}
	return out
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
