package theme

import "samouly.fun/twig/crayon"

// Style describes the visual attributes applied to tokens of a single
// [crayon.Class].
type Style struct {
	Foreground    Color
	Background    Color
	Bold          bool
	Italic        bool
	Underline     bool
	Faint         bool
	Strikethrough bool
}

// IsZero reports whether s carries no foreground, background, or text style
// attributes.
func (s Style) IsZero() bool {
	return !s.Foreground.Set && !s.Background.Set &&
		!s.Bold && !s.Italic && !s.Underline && !s.Faint && !s.Strikethrough
}

// Spec describes the inputs used to construct an immutable [Theme] via [New].
type Spec struct {
	Name       string
	Background Color
	Foreground Color
	Styles     [crayon.ClassCount]Style
}

// A Theme is an immutable syntax highlighting color palette and style table.
// Values constructed via [New] and all built-in themes are safe for concurrent
// read access across goroutines. All methods are safe to call on a nil *Theme.
type Theme struct {
	name       string
	background Color
	foreground Color
	styles     [crayon.ClassCount]Style
}

// New constructs an immutable [Theme] from spec. Zero styles for extended
// classes inherit their [crayon.Class.Fallback] style so 15-class palettes
// remain valid.
func New(spec Spec) *Theme {
	styles := spec.Styles
	for cls := crayon.Directive; cls < crayon.ClassCount; cls++ {
		if styles[cls].IsZero() {
			styles[cls] = styles[cls.Fallback()]
		}
	}
	return &Theme{
		name:       spec.Name,
		background: spec.Background,
		foreground: spec.Foreground,
		styles:     styles,
	}
}

// Name returns the canonical name of t, or "" if t is nil.
func (t *Theme) Name() string {
	if t == nil {
		return ""
	}
	return t.name
}

// Background returns the base editor/block background color of t, or the zero
// [Color] if t is nil or unspecified.
func (t *Theme) Background() Color {
	if t == nil {
		return Color{}
	}
	return t.background
}

// Foreground returns the base foreground text color of t, or the zero [Color]
// if t is nil or unspecified.
func (t *Theme) Foreground() Color {
	if t == nil {
		return Color{}
	}
	return t.foreground
}

// Style returns the [Style] configured for class, or the zero [Style] if t is
// nil or class is out of range.
func (t *Theme) Style(class crayon.Class) Style {
	if t == nil || class >= crayon.ClassCount {
		return Style{}
	}
	return t.styles[class]
}

// String returns t.Name(), implementing [fmt.Stringer].
func (t *Theme) String() string {
	return t.Name()
}
