package statusbar

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"charm.land/tone"
	"github.com/charmbracelet/x/ansi"

	"samouly.fun/twig/internal/ui/styles"
)

func TestHeaderReservesCompleteTabs(t *testing.T) {
	st := styles.New()
	tabs := []Tab{{Label: "1 Files", Active: true}, {Label: "2 Commits"}}
	tabSegment := st.HeaderTabActive().Render(tabs[0].Label) + st.HeaderTab().Render(tabs[1].Label)
	tabsWidth := lipgloss.Width(tabSegment)
	activeWidth := lipgloss.Width(st.HeaderTabActive().Render(tabs[0].Label))
	for _, project := range []string{"Twig", "a-project-name-that-cannot-fit", "木の枝", "cafe\u0301", "🚀 launch", "👩\u200d💻 project"} {
		for _, width := range []int{30, 32, 36, 40} {
			t.Run(fmt.Sprintf("%s/%d", project, width), func(t *testing.T) {
				logo := lipgloss.NewStyle().Bold(true).Foreground(tone.Salt).Background(tone.Hazy).Render(" Twig · " + project + " ")
				header := HeaderView(st, width, HeaderInfo{
					Logo: logo,
					Tabs: tabs,
					Fill: st.HeaderBranch().Render(" a-branch-name-that-also-cannot-fit "),
				})
				if strings.Contains(header, "\n") {
					t.Fatalf("header wrapped: %q", header)
				}
				if got := ansi.StringWidth(header); got != width {
					t.Fatalf("header width = %d, want %d: %q", got, width, ansi.Strip(header))
				}
				if !strings.HasSuffix(header, tabSegment) {
					t.Fatalf("complete tabs are not retained: %q", ansi.Strip(header))
				}

				canvas := statusCanvas(header, width)
				rightX := width - tabsWidth
				if got, want := statusRegionText(canvas, rightX, tabsWidth), ansi.Strip(tabSegment); got != want {
					t.Fatalf("tabs at %d = %q, want %q", rightX, got, want)
				}
				for x := rightX; x < width; x++ {
					want := st.HeaderTab().GetBackground()
					if x < rightX+activeWidth {
						want = st.HeaderTabActive().GetBackground()
					}
					if got := canvas.CellAt(x, 0).Style.Bg; !sameStatusColor(got, want) {
						t.Fatalf("tab cell %d background = %v, want %v", x, got, want)
					}
				}

				left := ansi.Truncate(logo, width-tabsWidth, "")
				for x := range ansi.StringWidth(left) {
					cell := canvas.CellAt(x, 0)
					if cell != nil && cell.Content == "" && cell.Width == 0 {
						continue
					}
					if cell == nil || !sameStatusColor(cell.Style.Bg, tone.Hazy) {
						t.Fatalf("logo cell %d lost its pill background", x)
					}
				}
			})
		}
	}
}
