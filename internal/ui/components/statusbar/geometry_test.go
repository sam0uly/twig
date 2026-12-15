package statusbar

import (
	"fmt"
	"image/color"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"samouly.fun/twig/internal/ui/styles"
)

func sameStatusColor(a, b color.Color) bool {
	if a == nil || b == nil {
		return a == b
	}
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}

func statusCanvas(view string, width int) *lipgloss.Canvas {
	canvas := lipgloss.NewCanvas(width, 1)
	lipgloss.NewLayer(view).Draw(canvas, uv.Rect(0, 0, width, 1))
	return canvas
}

func statusRegionText(canvas *lipgloss.Canvas, x, width int) string {
	var b strings.Builder
	for col := x; col < x+width; col++ {
		if cell := canvas.CellAt(col, 0); cell != nil {
			b.WriteString(cell.Content)
		}
	}
	return b.String()
}

func TestNoticeGraphemeGeometryAndBackgrounds(t *testing.T) {
	base := time.Unix(1700000000, 0)
	phases := []struct {
		name string
		now  time.Time
		left time.Time
	}{
		{name: "settled", now: base.Add(NoticeDuration)},
		{name: "arriving", now: base.Add(NoticeDuration / 2)},
		{name: "leaving", now: base.Add(NoticeDuration + NoticeDuration/2), left: base.Add(NoticeDuration)},
	}
	bodies := []struct {
		name string
		body string
	}{
		{name: "CJK", body: "保存しました"},
		{name: "emoji", body: "copy 🚀 done"},
		{name: "combining", body: "cre\u0300me e\u0301lan"},
		{name: "ZWJ", body: "saved 👩\u200d💻 twice"},
	}
	for _, body := range bodies {
		for _, phase := range phases {
			for _, width := range []int{18, 24, 32} {
				t.Run(fmt.Sprintf("%s/%s/%d", body.name, phase.name, width), func(t *testing.T) {
					m := New(styles.New())
					n := Notice{Kind: styles.NoticeOkay, Body: body.body, Since: base, Now: phase.now, Left: phase.left}
					segment := m.noticeSegment(n, width)
					if strings.Contains(segment, "\n") {
						t.Fatalf("notice wrapped: %q", segment)
					}
					if got := ansi.StringWidth(segment); got != width {
						t.Fatalf("notice width = %d, want %d: %q", got, width, ansi.Strip(segment))
					}

					label, pill, _, wash := m.styles.Notice(n.Kind)
					wordWidth := ansi.StringWidth(" " + label + " ")
					canvas := statusCanvas(segment, width)
					for x := range width {
						want := wash
						if x < wordWidth {
							want = pill
						}
						cell := canvas.CellAt(x, 0)
						if cell != nil && cell.Content == "" && cell.Width == 0 {
							continue
						}
						if cell == nil || !sameStatusColor(cell.Style.Bg, want) {
							t.Fatalf("cell %d background = %v, want %v in %q", x, cell.Style.Bg, want, ansi.Strip(segment))
						}
					}

					room := width - wordWidth - 1
					used := ansi.StringWidth(ansi.Truncate(body.body, room, "…"))
					for x := wordWidth + 1 + used; x < width; x++ {
						if got := canvas.CellAt(x, 0).Content; got != " " {
							t.Fatalf("unused cell %d = %q, want washed padding in %q", x, got, ansi.Strip(segment))
						}
					}
				})
			}
		}

		t.Run(body.name+"/retained", func(t *testing.T) {
			m := New(styles.New())
			n := Notice{Kind: styles.NoticeOkay, Body: body.body, Since: base, Now: base.Add(NoticeDuration)}
			label, _, _, _ := m.styles.Notice(n.Kind)
			width := ansi.StringWidth(" "+label+" ") + 1 + ansi.StringWidth(body.body)
			segment := m.noticeSegment(n, width)
			if got := ansi.Strip(segment); !strings.Contains(got, body.body) {
				t.Fatalf("settled notice = %q, want complete body %q", got, body.body)
			}
			if got := ansi.StringWidth(segment); got != width {
				t.Fatalf("settled notice width = %d, want %d", got, width)
			}
		})
	}
}

func TestFooterValueAllocations(t *testing.T) {
	base := time.Unix(1700000000, 0)
	m := New(styles.New())
	variants := []struct {
		name string
		info Info
		bg   color.Color
	}{
		{name: "normal", info: Info{Value: "M a/very/long/path.go"}, bg: m.styles.FooterValue().GetBackground()},
		{name: "message", info: Info{Message: "pushing changes"}, bg: m.styles.FooterMessage().GetBackground()},
		{name: "notice", info: Info{Notice: &Notice{Kind: styles.NoticeOkay, Body: "界e\u0301🚀", Since: base, Now: base.Add(NoticeDuration)}}},
	}
	for _, variant := range variants {
		for _, allocation := range []int{-1, 0, 1, 2, 3, 7, 16} {
			t.Run(fmt.Sprintf("%s/%d", variant.name, allocation), func(t *testing.T) {
				segment := m.valueSegment(variant.info, allocation)
				want := max(0, allocation)
				if got := ansi.StringWidth(segment); got != want {
					t.Fatalf("value width = %d, want %d: %q", got, want, ansi.Strip(segment))
				}
				if strings.Contains(segment, "\n") {
					t.Fatalf("value wrapped: %q", segment)
				}
				if want == 0 {
					if segment != "" {
						t.Fatalf("empty allocation rendered %q", segment)
					}
					return
				}
				canvas := statusCanvas(segment, want)
				for x := range want {
					cell := canvas.CellAt(x, 0)
					if cell != nil && cell.Content == "" && cell.Width == 0 {
						continue
					}
					if cell == nil || cell.Style.Bg == nil {
						t.Fatalf("cell %d has no segment background", x)
					}
					if variant.bg != nil && !sameStatusColor(cell.Style.Bg, variant.bg) {
						t.Fatalf("cell %d background = %v, want %v", x, cell.Style.Bg, variant.bg)
					}
				}
			})
		}
	}
}

func TestFooterNarrowGeometryPreservesKeyAndHelp(t *testing.T) {
	st := styles.New()
	base := time.Unix(1700000000, 0)
	variants := []struct {
		name string
		info Info
	}{
		{name: "split", info: Info{State: "FILES", KeyStyle: st.FooterKeyFiles(), Value: "M internal/ui/a/very/long/path.go", Info: "123/456 split"}},
		{name: "polling", info: Info{State: "FILES", KeyStyle: st.FooterKeyFiles(), Value: "M internal/ui/a/very/long/path.go", Info: "123/456 split", Watch: "polling"}},
		{name: "message", info: Info{State: "FILES", KeyStyle: st.FooterKeyFiles(), Message: "pushing a long branch", Info: "123/456 split", Watch: "polling"}},
		{name: "notice", info: Info{State: "FILES", KeyStyle: st.FooterKeyFiles(), Notice: &Notice{Kind: styles.NoticeOkay, Body: "saved 界e\u0301👩\u200d💻", Since: base, Now: base.Add(NoticeDuration)}, Info: "123/456 split", Watch: "polling"}},
		{name: "commits", info: Info{State: "COMMITS", KeyStyle: st.FooterKeyCommits(), Value: "abcdefg a commit subject that does not fit", Info: "123/456 split", Watch: "polling"}},
	}
	for _, variant := range variants {
		for width := 28; width <= 40; width++ {
			t.Run(fmt.Sprintf("%s/%d", variant.name, width), func(t *testing.T) {
				m := New(st)
				m.SetWidth(width)
				footer := m.FooterView(variant.info)
				if strings.Contains(footer, "\n") {
					t.Fatalf("footer wrapped: %q", footer)
				}
				if got := ansi.StringWidth(footer); got != width {
					t.Fatalf("footer width = %d, want %d: %q", got, width, ansi.Strip(footer))
				}

				canvas := statusCanvas(footer, width)
				key := variant.info.KeyStyle.Render(" " + variant.info.State + " ")
				keyWidth := lipgloss.Width(key)
				if got, want := statusRegionText(canvas, 0, keyWidth), ansi.Strip(key); got != want {
					t.Fatalf("key = %q, want %q", got, want)
				}
				for x := range keyWidth {
					if got := canvas.CellAt(x, 0).Style.Bg; !sameStatusColor(got, variant.info.KeyStyle.GetBackground()) {
						t.Fatalf("key cell %d background = %v, want %v", x, got, variant.info.KeyStyle.GetBackground())
					}
				}

				help := st.FooterHelp().Render(" ? Help ")
				helpWidth := lipgloss.Width(help)
				helpX := width - helpWidth
				if got, want := statusRegionText(canvas, helpX, helpWidth), ansi.Strip(help); got != want {
					t.Fatalf("help at %d = %q, want %q in %q", helpX, got, want, ansi.Strip(footer))
				}
				for x := helpX; x < width; x++ {
					if got := canvas.CellAt(x, 0).Style.Bg; !sameStatusColor(got, st.FooterHelp().GetBackground()) {
						t.Fatalf("help cell %d background = %v, want %v", x, got, st.FooterHelp().GetBackground())
					}
				}
			})
		}
	}
}
