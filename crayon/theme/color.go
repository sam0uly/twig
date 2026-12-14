package theme

import (
	"image/color"
	"strings"
)

// Color represents a 24-bit sRGB color. The zero value has Set equal to false
// and represents an unspecified/transparent color so themes can leave token
// foregrounds or backgrounds inherited from the terminal or host document.
type Color struct {
	R, G, B uint8
	Set     bool
}

// RGB returns an opaque Color with the given 8-bit red, green, and blue channels.
func RGB(r, g, b uint8) Color {
	return Color{R: r, G: g, B: b, Set: true}
}

// Hex parses a 3-digit or 6-digit ASCII hex color string (with or without a
// leading '#') and returns the parsed Color and true, or zero and false if
// malformed. Surrounding ASCII spaces and tabs are ignored.
func Hex(s string) (Color, bool) {
	s = strings.Trim(s, " \t\r\n")
	if len(s) > 0 && s[0] == '#' {
		s = s[1:]
	}
	switch len(s) {
	case 3:
		r, ok1 := hexNibble(s[0])
		g, ok2 := hexNibble(s[1])
		b, ok3 := hexNibble(s[2])
		if !ok1 || !ok2 || !ok3 {
			return Color{}, false
		}
		return RGB(r<<4|r, g<<4|g, b<<4|b), true
	case 6:
		r, ok1 := hexByte(s[0], s[1])
		g, ok2 := hexByte(s[2], s[3])
		b, ok3 := hexByte(s[4], s[5])
		if !ok1 || !ok2 || !ok3 {
			return Color{}, false
		}
		return RGB(r, g, b), true
	default:
		return Color{}, false
	}
}

// mustHex parses a constant built-in theme color and panics if invalid.
func mustHex(s string) Color {
	c, ok := Hex(s)
	if !ok {
		panic("theme: invalid built-in hex color " + s)
	}
	return c
}

func hexNibble(b byte) (uint8, bool) {
	switch {
	case '0' <= b && b <= '9':
		return b - '0', true
	case 'a' <= b && b <= 'f':
		return b - 'a' + 10, true
	case 'A' <= b && b <= 'F':
		return b - 'A' + 10, true
	default:
		return 0, false
	}
}

func hexByte(hi, lo byte) (uint8, bool) {
	h, ok1 := hexNibble(hi)
	l, ok2 := hexNibble(lo)
	if !ok1 || !ok2 {
		return 0, false
	}
	return h<<4 | l, true
}

// RGBA implements [image/color.Color], returning 16-bit-per-channel
// alpha-premultiplied components. When Set is false, RGBA returns all zeros.
func (c Color) RGBA() (r, g, b, a uint32) {
	if !c.Set {
		return 0, 0, 0, 0
	}
	return uint32(c.R) * 0x101, uint32(c.G) * 0x101, uint32(c.B) * 0x101, 0xffff
}

// Hex formats c as a lowercase 7-byte "#rrggbb" string, or "" when Set is false.
func (c Color) Hex() string {
	if !c.Set {
		return ""
	}
	const digits = "0123456789abcdef"
	var buf [7]byte
	buf[0] = '#'
	buf[1] = digits[c.R>>4]
	buf[2] = digits[c.R&0x0f]
	buf[3] = digits[c.G>>4]
	buf[4] = digits[c.G&0x0f]
	buf[5] = digits[c.B>>4]
	buf[6] = digits[c.B&0x0f]
	return string(buf[:])
}

// String returns c.Hex(), implementing [fmt.Stringer].
func (c Color) String() string {
	return c.Hex()
}

var _ color.Color = Color{}
