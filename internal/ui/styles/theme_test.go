package styles

import (
	"image/color"
	"math"
	"strings"
	"testing"
	"unsafe"

	"charm.land/tone"

	"samouly.fun/twig/crayon"
)

// relativeLuminance is the sRGB luminance the contrast ratio is built on.
func relativeLuminance(c color.Color) float64 {
	r, g, b, _ := c.RGBA()
	lin := func(v uint32) float64 {
		s := float64(v) / 0xffff
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

// contrast is the WCAG ratio between two colors.
func contrast(a, b color.Color) float64 {
	la, lb := relativeLuminance(a), relativeLuminance(b)
	hi, lo := max(la, lb), min(la, lb)
	return (hi + 0.05) / (lo + 0.05)
}

var charmToneReference = map[crayon.Class]tone.Key{
	crayon.Keyword:  tone.Malibu,
	crayon.Type:     tone.Guppy,
	crayon.Function: tone.Guac,
	crayon.String:   tone.Cumin,
	crayon.Escape:   tone.Bok,
	crayon.Number:   tone.Julep,
	crayon.Constant: tone.Bok,
	crayon.Boolean:  tone.Malibu,
	crayon.Key:      tone.Hazy,
	crayon.Tag:      tone.Mauve,
	crayon.Comment:  tone.Oyster,
	crayon.Doc:      tone.Oyster,
	crayon.Operator: tone.Salmon,
	crayon.Punct:    tone.Zest,
}

func TestSyntaxPaletteMatchesReference(t *testing.T) {
	s := New()
	for class, want := range charmToneReference {
		style := s.Syntax(SyntaxContext, class)
		if got := style.GetForeground(); got != want {
			t.Errorf("class %d foreground = %v, want %s", class, got, want)
		}
		if style.GetBold() {
			t.Errorf("class %d is bold, want unbold", class)
		}
	}
	if got := s.Syntax(SyntaxContext, crayon.Plain).GetForeground(); got != tone.Steep {
		t.Errorf("plain foreground = %v, want %s", got, tone.Steep)
	}
}

// TestSyntaxContrast measures every syntax class, including inherited Plain
// text, against all five actual row backgrounds, verifying readability floors
// for the CharmTone Panther palette.
func TestSyntaxContrast(t *testing.T) {
	s := New()
	backgrounds := []struct {
		name       string
		kind       int
		word       bool
		background color.Color
		plain      color.Color
	}{
		{name: "context", kind: SyntaxContext, background: tone.Pepper, plain: tone.Steep},
		{name: "added", kind: SyntaxAdd, background: tone.Spinach, plain: tone.Steep},
		{name: "deleted", kind: SyntaxDel, background: tone.Toast, plain: tone.Steep},
		{name: "added changed word", kind: SyntaxAdd, word: true, background: tone.Gator, plain: tone.Bok},
		{name: "deleted changed word", kind: SyntaxDel, word: true, background: tone.Steak, plain: tone.Sash},
	}
	for _, background := range backgrounds {
		for class := crayon.Plain; class < crayon.ClassCount; class++ {
			style := s.Syntax(background.kind, class)
			if background.word {
				style = s.SyntaxWord(background.kind, class)
			}
			fg := style.GetForeground()
			if class == crayon.Plain && fg != background.plain {
				t.Errorf("Plain foreground on %s = %v, want %s", background.name, fg, background.plain)
			}
			if fg == nil {
				t.Errorf("class %d on %s has no foreground", class, background.name)
				continue
			}
			floor := 2.8
			switch {
			case class == crayon.Plain:
				floor = 4.5
			case (class == crayon.Comment || class == crayon.Doc) && background.kind == SyntaxContext:
				floor = 2.5
			case class == crayon.Comment || class == crayon.Doc:
				floor = 1.6
			case background.kind == SyntaxContext:
				floor = 4.0
			}
			got := contrast(fg, background.background)
			t.Logf("class %2d on %-19s %.3f:1", class, background.name, got)
			if got < floor {
				t.Errorf("class %d on %s: %.6f:1 is below %.1f:1", class, background.name, got, floor)
			}
		}
	}
	if got := contrast(s.DiffAddSign().GetForeground(), tone.Spinach); got < 4.5 {
		t.Errorf("DiffAddSign contrast %.6f:1 is below 4.5:1", got)
	}
	if got := contrast(s.DiffDelSign().GetForeground(), tone.Toast); got < 4.5 {
		t.Errorf("DiffDelSign contrast %.6f:1 is below 4.5:1", got)
	}
}

// TestWordStylesKeepTheDiffWash checks that the emphasised variant of a token
// keeps its own foreground and only adds the stronger background, which is what
// makes a changed word still read as a keyword.
func TestWordStylesKeepTheDiffWash(t *testing.T) {
	s := New()
	for _, kind := range []int{SyntaxContext, SyntaxAdd, SyntaxDel} {
		for class := crayon.Plain + 1; class < crayon.ClassCount; class++ {
			word := s.SyntaxWord(kind, class)
			if word.GetForeground() != s.Syntax(kind, class).GetForeground() {
				t.Fatalf("kind %d class %d: emphasis changed the foreground", kind, class)
			}
			// Word emphasis only exists on changed lines; a context row has
			// nothing to emphasise.
			if kind != SyntaxContext && !word.GetBold() {
				t.Fatalf("kind %d class %d: emphasis is not bold", kind, class)
			}
		}
	}

	// A word with no token of its own keeps the style the renderer used before
	// there was syntax colouring at all.
	if s.SyntaxWord(SyntaxAdd, crayon.Plain).GetForeground() != s.DiffAddWord().GetForeground() {
		t.Fatal("an unowned word lost the added-word colour")
	}
	if s.SyntaxWord(SyntaxDel, crayon.Plain).GetForeground() != s.DiffDelWord().GetForeground() {
		t.Fatal("an unowned word lost the deleted-word colour")
	}
}

// TestStylesHandleIsPointerSized verifies that passing Styles by value in hot
// render loops copies one pointer rather than kilobytes of lipgloss tables,
// and that WriteSyntax/WriteHighlight/WritePad match lipgloss byte-for-byte
// (including inline tab expansion).
func TestStylesHandleIsPointerSized(t *testing.T) {
	if sz := unsafe.Sizeof(Styles{}); sz != unsafe.Sizeof((*theme)(nil)) {
		t.Fatalf("Styles size = %d bytes, want pointer size %d", sz, unsafe.Sizeof((*theme)(nil)))
	}
	s := New()
	samples := []string{"func", "\tindented", "a\tb\tc", "    "}
	for _, kind := range []int{SyntaxContext, SyntaxAdd, SyntaxDel} {
		for _, class := range []crayon.Class{crayon.Plain, crayon.Keyword, crayon.Boolean, crayon.String} {
			for _, word := range []bool{false, true} {
				for _, txt := range samples {
					var b strings.Builder
					s.WriteSyntax(&b, kind, class, word, txt)
					var want string
					if word {
						want = s.SyntaxWord(kind, class).Render(txt)
					} else {
						want = s.Syntax(kind, class).Render(txt)
					}
					if b.String() != want {
						t.Fatalf("WriteSyntax(%d,%d,%v,%q) = %q, want %q", kind, class, word, txt, b.String(), want)
					}
				}
			}
		}
	}
	for _, kind := range []int{SyntaxAdd, SyntaxDel} {
		got := s.PadSyntax(kind, 12)
		want := s.Syntax(kind, crayon.Plain).Render(strings.Repeat(" ", 12))
		if got != want {
			t.Fatalf("PadSyntax(%d, 12) = %q, want %q", kind, got, want)
		}
	}
	for _, tc := range []struct {
		kind int
		sign string
		want string
	}{
		{SyntaxAdd, "+", s.DiffAddSign().Render("+")},
		{SyntaxDel, "-", s.DiffDelSign().Render("-")},
	} {
		var b strings.Builder
		s.WriteDiffSign(&b, tc.kind, tc.sign)
		if b.String() != tc.want {
			t.Fatalf("WriteDiffSign(%d, %q) = %q, want %q", tc.kind, tc.sign, b.String(), tc.want)
		}
	}
}

// TestSyntaxPalette verifies the shared CharmTone token palette that drives
// both TUI styles and CLI patch ANSI escapes.
func TestSyntaxPalette(t *testing.T) {
	palette := SyntaxPalette()

	if palette[crayon.Plain] != nil {
		t.Errorf("Plain foreground = %v, want nil", palette[crayon.Plain])
	}

	for class := crayon.Keyword; class < crayon.ClassCount; class++ {
		if palette[class] == nil {
			t.Errorf("class %d has nil foreground", class)
		}
	}
}
