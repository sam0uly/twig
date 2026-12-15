package searchbar

import (
	"image/color"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"charm.land/tone"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"samouly.fun/twig/internal/ui/styles"
)

func sameSearchColor(a, b color.Color) bool {
	if a == nil || b == nil {
		return a == b
	}
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}

func TestSearchBandMatchCountCells(t *testing.T) {
	for _, tc := range []struct {
		name    string
		width   int
		message string
	}{
		{name: "no count", width: 24},
		{name: "short count", width: 36, message: "1 match"},
		{name: "long count", width: 48, message: "123456 matches"},
		{name: "narrow", width: 12, message: "2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := styles.New()
			m := New(st)
			m.SetStyles(st)
			m.Activate()
			view := m.View(tc.width, tc.message)
			if strings.Contains(view, "\n") {
				t.Fatalf("search bar wrapped: %q", view)
			}
			if got := ansi.StringWidth(view); got != tc.width {
				t.Fatalf("search bar width = %d, want %d: %q", got, tc.width, ansi.Strip(view))
			}

			canvas := lipgloss.NewCanvas(tc.width, 1)
			lipgloss.NewLayer(view).Draw(canvas, uv.Rect(0, 0, tc.width, 1))
			for x := range 2 {
				cell := canvas.CellAt(x, 0)
				if cell == nil || !sameSearchColor(cell.Style.Bg, st.SearchBand().GetBackground()) {
					t.Fatalf("prefix cell %d background = %v, want %v", x, cell.Style.Bg, st.SearchBand().GetBackground())
				}
			}

			if tc.message == "" {
				return
			}
			plain := ansi.Strip(view)
			at := strings.LastIndex(plain, tc.message)
			if at < 0 {
				t.Fatalf("count %q is missing from %q", tc.message, plain)
			}
			start := ansi.StringWidth(plain[:at])
			if start == 0 || start+len(tc.message) > tc.width {
				t.Fatalf("count %q at byte %d in %q (width %d)", tc.message, start, plain, tc.width)
			}
			for x := start - 1; x < tc.width; x++ {
				cell := canvas.CellAt(x, 0)
				if cell == nil || !sameSearchColor(cell.Style.Bg, st.SearchBand().GetBackground()) {
					t.Fatalf("count allocation cell %d background = %v, want %v", x, cell.Style.Bg, st.SearchBand().GetBackground())
				}
			}
			for x := start; x < start+len(tc.message); x++ {
				cell := canvas.CellAt(x, 0)
				if !sameSearchColor(cell.Style.Fg, tone.Pickle) {
					t.Fatalf("count cell %d foreground = %v, want %v", x, cell.Style.Fg, tone.Pickle)
				}
			}
		})
	}
}
