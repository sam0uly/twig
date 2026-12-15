package statusbar

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"samouly.fun/twig/internal/ui/styles"
)

func TestFooterTinyWidthsAlwaysFit(t *testing.T) {
	st := styles.New()
	fullHelp := st.FooterHelp().Render(" ? Help ")
	fullHelpWidth := lipgloss.Width(fullHelp)
	fullKey := st.FooterKeyFiles().Render(" FILES ")
	fullKeyWidth := lipgloss.Width(fullKey)
	for width := -3; width <= 27; width++ {
		t.Run(fmt.Sprintf("width/%d", width), func(t *testing.T) {
			m := New(st)
			m.SetWidth(width)
			footer := m.FooterView(Info{
				State:    "FILES",
				KeyStyle: st.FooterKeyFiles(),
				Value:    "M a/path/that/cannot/fit.go",
				Info:     "123/456 split",
				Watch:    "polling",
			})
			want := max(0, width)
			if got := ansi.StringWidth(footer); got != want {
				t.Fatalf("footer width = %d, want %d: %q", got, want, ansi.Strip(footer))
			}
			if lipgloss.Height(footer) != 1 {
				t.Fatalf("footer height = %d, want 1: %q", lipgloss.Height(footer), footer)
			}
			if want == 0 {
				if footer != "" {
					t.Fatalf("nonpositive width rendered %q", footer)
				}
				return
			}

			canvas := statusCanvas(footer, width)
			if got := canvas.CellAt(width-1, 0).Style.Bg; !sameStatusColor(got, st.FooterHelp().GetBackground()) {
				t.Fatalf("right help cell background = %v, want %v", got, st.FooterHelp().GetBackground())
			}
			if width < fullHelpWidth {
				if !strings.Contains(ansi.Strip(footer), "?") {
					t.Fatalf("compact help lost its control: %q", ansi.Strip(footer))
				}
				return
			}
			if !strings.HasSuffix(footer, fullHelp) {
				t.Fatalf("full right help was not retained: %q", ansi.Strip(footer))
			}
			if got, wantText := statusRegionText(canvas, width-fullHelpWidth, fullHelpWidth), ansi.Strip(fullHelp); got != wantText {
				t.Fatalf("right help = %q, want %q", got, wantText)
			}
			if width >= fullHelpWidth+fullKeyWidth && !strings.HasPrefix(footer, fullKey) {
				t.Fatalf("full key was not retained when it fits: %q", ansi.Strip(footer))
			}
		})
	}
}

func TestFooterSegmentsNormalizeLineBreaks(t *testing.T) {
	st := styles.New()
	base := time.Unix(1700000000, 0)
	controls := []string{"\n", "\r", "\r\n", "\v", "\f", "\u0085", "\u2028", "\u2029"}
	segments := []struct {
		name  string
		apply func(*Info, string)
	}{
		{name: "key", apply: func(info *Info, text string) { info.State = text }},
		{name: "value", apply: func(info *Info, text string) { info.Value = text }},
		{name: "message", apply: func(info *Info, text string) { info.Message = text }},
		{name: "info", apply: func(info *Info, text string) { info.Info = text }},
		{name: "watch", apply: func(info *Info, text string) { info.Watch = text }},
		{name: "notice", apply: func(info *Info, text string) {
			info.Notice = &Notice{Kind: styles.NoticeOkay, Body: text, Since: base, Now: base.Add(NoticeDuration)}
		}},
	}
	for _, segment := range segments {
		for _, control := range controls {
			t.Run(fmt.Sprintf("%s/%q", segment.name, control), func(t *testing.T) {
				info := Info{State: "FILES", KeyStyle: st.FooterKeyFiles(), Value: "ordinary", Info: "1/1", Watch: "polling"}
				segment.apply(&info, "before"+control+"after")
				m := New(st)
				m.SetWidth(100)
				footer := m.FooterView(info)
				if got := ansi.StringWidth(footer); got != 100 {
					t.Fatalf("footer width = %d, want 100: %q", got, ansi.Strip(footer))
				}
				if lipgloss.Height(footer) != 1 {
					t.Fatalf("footer height = %d, want 1: %q", lipgloss.Height(footer), footer)
				}
				plain := ansi.Strip(footer)
				for _, r := range "\n\r\v\f\u0085\u2028\u2029" {
					if strings.ContainsRune(plain, r) {
						t.Fatalf("footer retained line-breaking control %q: %q", r, plain)
					}
				}
				if !strings.Contains(plain, "before") || !strings.Contains(plain, "after") {
					t.Fatalf("normalized segment lost surrounding text: %q", plain)
				}
			})
		}
	}
}

func TestHeaderWideRightOverflowPadsToWidth(t *testing.T) {
	st := styles.New()
	for _, right := range []string{"界", "A界B", "🚀", "A🚀B", "👩\u200d💻", "A👩\u200d💻B"} {
		for width := 1; width <= 6; width++ {
			t.Run(fmt.Sprintf("%s/%d", right, width), func(t *testing.T) {
				header := HeaderView(st, width, HeaderInfo{Right: right})
				if got := ansi.StringWidth(header); got != width {
					t.Fatalf("header width = %d, want %d: %q", got, width, ansi.Strip(header))
				}
				if lipgloss.Height(header) != 1 {
					t.Fatalf("header height = %d, want 1: %q", lipgloss.Height(header), header)
				}
				if width >= ansi.StringWidth(right) && !strings.HasSuffix(header, right) {
					t.Fatalf("complete right segment was not retained: %q", ansi.Strip(header))
				}
			})
		}
	}
}
