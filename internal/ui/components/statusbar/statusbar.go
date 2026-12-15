// Package statusbar renders twig's persistent chrome: a segmented header
// bar and a segmented footer bar in the style of soft-serve's status bar.
// The bars are always present; only their segments change per state.
package statusbar

import (
	"math"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"samouly.fun/twig/internal/ui/styles"
)

// Tab is one segment in the header bar.
type Tab struct {
	Label  string
	Active bool
}

// HeaderInfo describes the header bar contents.
type HeaderInfo struct {
	// Logo is the pre-rendered logo segment (gradient background), including
	// the divider dot and project name when there is one.
	Logo  string
	Tabs  []Tab
	Fill  string
	Right string
}

// Info describes the footer bar contents.
type Info struct {
	// State is the footer key pill label, e.g. "FILES" or "DIFF".
	State string
	// KeyStyle picks the key pill colors for the state.
	KeyStyle lipgloss.Style
	// Value is the flexible middle segment.
	Value string
	// Info is the informational pill, e.g. scroll percent or position.
	Info string
	// Watch is the refresh-mode pill, shown only when kernel events are not
	// carrying the view, so "slow" is never silent.
	Watch string
	// Message replaces the value segment when set.
	Message string
	// Notice replaces Message with a coloured status word and a scrambling
	// body, which is how every transient message is drawn.
	Notice *Notice
}

// HeaderView renders the top bar: gradient logo, project title, flexible
// branch info and right-aligned tab segments.
func HeaderView(st styles.Styles, width int, info HeaderInfo) string {
	if width < 1 {
		return ""
	}

	left := info.Logo

	var tabs string
	for _, t := range info.Tabs {
		if t.Active {
			tabs += st.HeaderTabActive().Render(t.Label)
		} else {
			tabs += st.HeaderTab().Render(t.Label)
		}
	}

	right := info.Right
	if tabs != "" {
		// Tab segments end the bar; info.Right trails them when set.
		if right != "" {
			right = tabs + "  " + right
		} else {
			right = tabs
		}
	}

	rightWidth := lipgloss.Width(right)
	if rightWidth >= width {
		return fitStatusText(right, width)
	}
	left = ansi.Truncate(left, width-rightWidth, "")

	used := lipgloss.Width(left) + rightWidth
	fill := max(0, width-used)
	fillText := ""
	if fill > 0 {
		text := info.Fill
		if lipgloss.Width(text) > fill-2 {
			text = ansi.Truncate(text, max(0, fill-2), "…")
		}
		pad := max(0, fill-lipgloss.Width(text))
		fillText = strings.Repeat(" ", pad/2) + text + strings.Repeat(" ", pad-pad/2)
	}

	return padStatusText(left+fillText+right, width)
}

// Model holds the footer bar state.
type Model struct {
	styles styles.Styles
	width  int
}

// New builds the status bar model.
func New(st styles.Styles) Model { return Model{styles: st, width: 80} }

// SetStyles updates the theme.
func (m *Model) SetStyles(st styles.Styles) { m.styles = st }

// SetWidth resizes the bar.
func (m *Model) SetWidth(width int) { m.width = width }

// FooterView renders the footer bar: state key pill, flexible value
// segment, info pill and help pill.
func (m Model) FooterView(info Info) string {
	st := m.styles
	w := m.width
	if w < 1 {
		return ""
	}

	help := footerHelpSegment(st.FooterHelp(), w)
	key := info.KeyStyle.Render(" " + statusLineText(info.State) + " ")
	keyWidth := min(lipgloss.Width(key), max(0, w-lipgloss.Width(help)))
	key = fitStatusText(key, keyWidth)

	var infoSeg string
	if info.Info != "" {
		infoSeg = st.FooterInfo().Render(" " + statusLineText(info.Info) + " ")
	}

	// the refresh-mode pill only exists when kernel events are not carrying
	// the view, so the slow path is visible rather than silent
	var watchSeg string
	if info.Watch != "" {
		watchSeg = st.FooterInfo().Render(" " + statusLineText(info.Watch) + " ")
	}

	maxValue := w - lipgloss.Width(key) - lipgloss.Width(watchSeg) - lipgloss.Width(infoSeg) - lipgloss.Width(help)
	if maxValue < 0 && infoSeg != "" {
		infoSeg = ""
		maxValue = w - lipgloss.Width(key) - lipgloss.Width(watchSeg) - lipgloss.Width(help)
	}
	if maxValue < 0 && watchSeg != "" {
		watchSeg = ""
		maxValue = w - lipgloss.Width(key) - lipgloss.Width(help)
	}
	value := m.valueSegment(info, max(0, maxValue))

	return padStatusText(lipgloss.JoinHorizontal(lipgloss.Top, key, value, watchSeg, infoSeg, help), w)
}

func (m Model) valueSegment(info Info, width int) string {
	if width <= 0 {
		return ""
	}
	if info.Notice != nil {
		return m.noticeSegment(*info.Notice, width)
	}
	if info.Message != "" {
		return footerTextSegment(m.styles.FooterMessage(), " "+info.Message+" ", width)
	}
	return footerTextSegment(m.styles.FooterValue(), " "+info.Value+" ", width)
}

func footerTextSegment(style lipgloss.Style, text string, width int) string {
	if width <= 0 {
		return ""
	}
	text = ansi.Truncate(statusLineText(text), width, "…")
	pad := max(0, width-ansi.StringWidth(text))
	return style.Render(text + strings.Repeat(" ", pad))
}

func footerHelpSegment(style lipgloss.Style, width int) string {
	full := style.Render(" ? Help ")
	if width >= lipgloss.Width(full) {
		return full
	}
	compact := style.Padding(0, 0).Render("? Help")
	return fitStatusText(compact, min(width, lipgloss.Width(compact)))
}

func fitStatusText(text string, width int) string {
	if width <= 0 {
		return ""
	}
	return padStatusText(ansi.Truncate(text, width, ""), width)
}

func padStatusText(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if pad := width - ansi.StringWidth(text); pad > 0 {
		text += strings.Repeat(" ", pad)
	}
	return text
}

func statusLineText(text string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\n', '\r', '\v', '\f', '\u0085', '\u2028', '\u2029':
			return ' '
		}
		return r
	}, text)
}

// FormatPercent renders a 0..1 fraction as a padded percentage.
func FormatPercent(p float64) string {
	p = math.Max(0, math.Min(1, p))
	return strconv.Itoa(int(math.Round(p*100))) + "%"
}
