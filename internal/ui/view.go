package ui

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/tone"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"samouly.fun/twig/internal/config"
	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/git"
	"samouly.fun/twig/internal/ui/components/composer"
	"samouly.fun/twig/internal/ui/components/filelist"
	"samouly.fun/twig/internal/ui/components/statusbar"
)

// View implements tea.Model.
func (m model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	// Regaining focus is the cheapest moment to catch up.
	v.ReportFocus = true
	v.WindowTitle = "twig"
	// The whole app paints on CharmTone Pepper.
	v.BackgroundColor = tone.Pepper
	return v
}

func (m model) render() string {
	if m.width < 30 || m.height < 6 {
		return m.tooSmallView()
	}

	switch m.state {
	case stateFatal:
		return m.errorView()
	case stateCompose:
		return m.composeModal()
	case stateConfirm:
		return m.confirmModal()
	default:
		return m.pageView()
	}
}

func (m model) tooSmallView() string {
	if m.width <= 0 || m.height <= 0 {
		return ""
	}
	msg := m.styles.Subtle().Render(
		fmt.Sprintf("terminal too small (%d x %d)", m.width, m.height),
	)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, msg)
}

// errorView is a port of glow's errorView.
func (m model) errorView() string {
	s := fmt.Sprintf(
		"%s\n\n%v\n\n%s",
		m.styles.ErrorTitle().Render("ERROR"),
		m.err,
		m.styles.Subtle().Render("press any key to exit"),
	)
	return "\n" + indent(s, 3)
}

// pageView renders a tab page: header, panes, footer, and the help view below the
// footer. With nothing to browse an animated welcome screen takes the panes' place.
func (m model) pageView() string {
	body := m.bodyView()
	if m.showWelcome() {
		body = m.welcomeView()
	}

	var b strings.Builder
	b.WriteString(m.headerView())
	b.WriteByte('\n')
	b.WriteString(body)
	b.WriteByte('\n')
	b.WriteString(m.footerView())
	b.WriteByte('\n')
	if m.help {
		help, _ := m.helpView()
		b.WriteString(help)
	}
	return b.String()
}

// headerView renders the top bar: logo, project title, branch and tab segments.
func (m model) headerView() string {
	st := m.styles

	tabs := []statusbar.Tab{
		{Label: "1 Files", Active: m.files.Tab() == filelist.TabFiles},
		{Label: "2 Commits", Active: m.files.Tab() == filelist.TabCommits},
	}

	// The branch label is its own segment, with the statistics flanking it.
	var center string
	if label := m.branch; label != "" {
		center = st.HeaderBranch().Render(" " + label + " · " + m.src.Describe() + " ")
		if m.d != nil {
			// No plain space between segments: their padding is the only gap.
			center = st.HeaderAdds().Render("+"+strconv.Itoa(m.d.Additions)) +
				center +
				st.HeaderDels().Render("-"+strconv.Itoa(m.d.Deletions))
		}
	} else if m.d != nil {
		center = st.HeaderAdds().Render("+"+strconv.Itoa(m.d.Additions)) +
			st.HeaderDels().Render("-"+strconv.Itoa(m.d.Deletions))
	}

	logoText := " Twig "
	if name := m.project; name != "" {
		// The pill owns the logo, the divider and the project name.
		logoText = " Twig · " + name + " "
	}

	return statusbar.HeaderView(st, m.width, statusbar.HeaderInfo{
		Logo: gradientPill(logoText, logoStops...),
		Tabs: tabs,
		Fill: center,
	})
}

// logoStops are the two colors of the logo pill.
var logoStops = []color.Color{tone.Hazy, tone.Salmon}

// gradientPill renders text as a chip whose background runs through the stops, with
// dark letters so the segment reads as one block.
func gradientPill(text string, stops ...color.Color) string {
	runes := []rune(text)
	if len(runes) == 0 {
		return ""
	}
	// The background runs through the stops left to right, in Salt.
	backgrounds := blendStops(len(runes), stops)

	var b strings.Builder
	for i, r := range runes {
		st := lipgloss.NewStyle().Bold(true).Foreground(tone.Salt)
		if i < len(backgrounds) && backgrounds[i] != nil {
			st = st.Background(backgrounds[i])
		}
		b.WriteString(st.Render(string(r)))
	}
	return b.String()
}

// gradientText renders text with a gradient foreground across the stops.

// blendStops spreads a set of colors evenly over n steps.
func blendStops(n int, stops []color.Color) []color.Color {
	if n <= 0 || len(stops) == 0 {
		return nil
	}
	if n == 1 || len(stops) == 1 {
		out := make([]color.Color, n)
		for i := range out {
			out[i] = stops[0]
		}
		return out
	}

	out := make([]color.Color, 0, n)
	segments := len(stops) - 1
	per := float64(n-1) / float64(segments)
	for i := 0; i < n; i++ {
		seg := min(int(float64(i)/per), segments-1)
		frac := (float64(i) - float64(seg)*per) / per
		out = append(out, blendColor(stops[seg], stops[seg+1], frac))
	}
	return out
}

// blendColor interpolates two colors in sRGB space.
func blendColor(from, to color.Color, t float64) color.Color {
	t = max(0, min(1, t))
	fr, fg, fb, _ := from.RGBA()
	tr, tg, tb, _ := to.RGBA()
	lerp := func(a, b uint32) uint8 {
		return uint8((float64(a)*(1-t) + float64(b)*t) / 257)
	}
	return color.NRGBA{R: lerp(fr, tr), G: lerp(fg, tg), B: lerp(fb, tb), A: 0xff}
}

// bodyView renders the pane split for the active tab; a hidden sidebar gives its
// space to the main pane.
func (m model) bodyView() string {
	var panes []string
	if m.showLeft {
		panes = append(panes, m.pane(m.files.ViewFocused(!m.cfg.Borderless || m.focus == focusSidebar), m.focus == focusSidebar, m.sideRect))
	}
	panes = append(panes, m.mainPane())
	if m.files.Tab() == filelist.TabCommits && m.showRight {
		panes = append(panes, m.pane(m.files.CommitFilesViewFocused(!m.cfg.Borderless || m.focus == focusCommitFiles), m.focus == focusCommitFiles, m.commitFilesRct))
	}
	if m.cfg.Borderless {
		gap := fitBlock("", 1, m.mainRect.Dy())
		spaced := make([]string, 0, 2*len(panes)-1)
		for i, pane := range panes {
			if i > 0 {
				spaced = append(spaced, gap)
			}
			spaced = append(spaced, pane)
		}
		panes = spaced
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, panes...)
}

// mainPane renders the diff of the selection, with the search bar pinned below it
// while active.
func (m model) mainPane() string {
	width := max(1, m.mainRect.Dx()-2*m.paneInset())
	var content string
	if !m.loaded || (m.view.Empty() && (m.loading() || m.allLoading)) {
		content = "\n" + m.spinner.View() + " " +
			m.styles.Subtle().Render("loading…") + "\n"
	} else {
		content = m.view.View()
	}

	if m.search.Active() {
		matchMsg := ""
		if m.view.SearchTerm() != "" {
			matchMsg = fmt.Sprintf("%d matches", m.view.MatchCount())
		}
		content = lipgloss.JoinVertical(
			lipgloss.Left,
			content,
			m.search.View(width, matchMsg),
		)
	} else if m.searchApplied && m.view.SearchTerm() != "" {
		// Applied searches stay visible, muted, until esc clears them.
		label := m.styles.Subtle().Render(" Search: " + m.view.SearchTerm() + " ")
		count := m.styles.SemiDimGreenFg(fmt.Sprintf(" %d matches", m.view.MatchCount()))
		line := ansi.Truncate(label+count, width, "…")
		content = lipgloss.JoinVertical(lipgloss.Left, content, line)
	}
	return m.pane(content, m.focus == focusMain, m.mainRect)
}

func (m model) paneInset() int {
	if m.cfg.Borderless {
		return 0
	}
	return 1
}

func (m model) loading() bool {
	return m.view.Empty() && !m.loaded
}

// pane optionally wraps content in a focus-colored border and clips it to the body.
func (m model) pane(content string, focused bool, rect uv.Rectangle) string {
	if m.cfg.Borderless {
		return fitBlock(content, max(1, rect.Dx()), max(1, rect.Dy()))
	}
	st := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder())
	if focused {
		st = st.BorderForeground(m.styles.BorderFocused)
	} else {
		st = st.BorderForeground(m.styles.BorderBlurred)
	}
	return st.
		Width(max(1, rect.Dx())).
		Height(max(1, rect.Dy())).
		MaxWidth(max(1, rect.Dx())).
		MaxHeight(max(1, rect.Dy())).
		Render(content)
}

// footerView renders the bottom bar with per-state segments.
func (m model) footerView() string {
	st := m.styles

	info := statusbar.Info{}
	// A push goes over the network: the spinner says it is still working.
	if m.pushing {
		info.Message = m.pushNotice()
	} else if m.message != "" {
		info.Notice = &statusbar.Notice{
			Kind:  m.noticeKind,
			Body:  m.message,
			Since: m.noticeSince,
			Now:   time.Now(),
			Left:  m.noticeLeft,
		}
	}
	// The footer says when refreshing fell back to polling.
	info.Watch = m.refreshMode()

	switch m.files.Tab() {
	case filelist.TabCommits:
		info.State = "COMMITS"
		info.KeyStyle = st.FooterKeyCommits()
		info.Value = plural(m.files.Total(), "commit")
		if c, ok := m.files.SelectedCommit(); ok {
			info.Value = c.Short + " " + c.Subject
		}
		info.Info = position(m.files.SelectedIndex()+1, m.files.Total()) + m.viewModeLabel()
	default:
		info.State = "FILES"
		info.KeyStyle = st.FooterKeyFiles()
		var adds, dels int
		if m.d != nil {
			adds, dels = m.d.Additions, m.d.Deletions
		}
		info.Value = plural(m.files.Total(), "file") + "  +" +
			strconv.Itoa(adds) + " -" + strconv.Itoa(dels)
		if f, _ := m.files.SelectedFile(); f.Path != "" {
			info.Value = f.Letter + " " + f.Path
		}
		info.Info = position(m.files.SelectedOrdinal(), m.files.Total()) + m.viewModeLabel()
	}

	return m.status.FooterView(info)
}

// pushNotice is the footer text shown while a push runs. The spinner's own colour is
// stripped: the footer paints the segment with one background.
func (m model) pushNotice() string {
	return ansi.Strip(m.spinner.View()) + " pushing…"
}

// viewModeLabel is appended to the footer pill so the layout is visible.
func (m model) viewModeLabel() string {
	if m.view.Split() {
		return " split"
	}
	return ""
}

// composeModal renders the commit dialog over the dimmed page, at the centre, like a
// web modal over a scrim.
func (m model) composeModal() string {
	base := m.pageView()
	modal, inputRect := m.composeDialogParts()
	modalW, modalH := lipgloss.Width(modal), lipgloss.Height(modal)

	x := max(0, (m.width-modalW)/2)
	y := max(0, (m.height-modalH)/2)

	canvas := lipgloss.NewCanvas(max(1, m.width), max(1, m.height))
	canvas.Compose(lipgloss.NewLayer(base))
	dimCanvas(canvas, 0.45)
	lipgloss.NewLayer(modal).Draw(canvas, uv.Rect(x, y, modalW, modalH))

	// The textarea's ANSI resets leave cells transparent: repaint the rectangle.
	paintCanvasRect(canvas, uv.Rect(
		x+inputRect.Min.X, y+inputRect.Min.Y, inputRect.Dx(), inputRect.Dy(),
	), m.styles.ModalInput().GetBackground())
	paintCanvasRect(canvas, uv.Rect(x, y, modalW, modalH), m.styles.ModalPanel().GetBackground())

	return fitBlock(canvas.Render(), max(1, m.width), max(1, m.height))
}

// paintCanvasRect fills transparent cells inside a rectangle, leaving styled ones.
func paintCanvasRect(c *lipgloss.Canvas, r uv.Rectangle, bg color.Color) {
	if bg == nil {
		return
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			cell := c.CellAt(x, y)
			if cell == nil || cell.Style.Bg != nil {
				continue
			}
			filled := cell.Clone()
			filled.Style.Bg = bg
			c.SetCell(x, y, filled)
		}
	}
}

// confirmModal draws the discard dialog over the dimmed page.
func (m model) confirmModal() string {
	base := m.pageView()
	modal := m.confirmDialog()
	mw, mh := lipgloss.Width(modal), lipgloss.Height(modal)

	x := max(0, (m.width-mw)/2)
	y := max(0, (m.height-mh)/2)

	canvas := lipgloss.NewCanvas(max(1, m.width), max(1, m.height))
	canvas.Compose(lipgloss.NewLayer(base))
	dimCanvas(canvas, 0.45)
	lipgloss.NewLayer(modal).Draw(canvas, uv.Rect(x, y, mw, mh))
	paintCanvasRect(canvas, uv.Rect(x, y, mw, mh), m.styles.ModalPanel().GetBackground())
	return fitBlock(canvas.Render(), max(1, m.width), max(1, m.height))
}

// confirmDialog shows the exact lines a discard would throw away: the answer is the
// lines, not a sentence about them.
func (m model) confirmDialog() string {
	innerW := m.confirmInnerWidth()
	boxW := innerW + 4
	dialog := m.styles.ModalPanel()
	border := m.styles.ModalBorder()

	row := func(text string) string {
		text = ansi.Truncate(text, innerW, "…")
		pad := max(0, innerW-ansi.StringWidth(text))
		return border.Render("│") + " " + dialog.Render(text+strings.Repeat(" ", pad)) + " " + border.Render("│")
	}

	cs := m.confirm
	n := cs.sel.Len()
	unit := "lines"
	if n == 1 {
		unit = "line"
	}
	title := "Discard " + itoa(n) + " " + unit

	// The position rides on the path row: a scrolled preview must not read as the whole
	// discard.
	path := ansi.Truncate(cs.path, innerW, "…")
	if len(cs.lines) > m.confirmRows() {
		last := min(len(cs.lines), cs.off+m.confirmRows())
		pos := itoa(cs.off+1) + "–" + itoa(last) + "/" + itoa(len(cs.lines))
		path = ansi.Truncate(cs.path, max(0, innerW-ansi.StringWidth(pos)-1), "…")
		gap := max(1, innerW-ansi.StringWidth(path)-ansi.StringWidth(pos))
		path += strings.Repeat(" ", gap) + pos
	}

	// The preview paints edge to edge, so a line reads as one discarded row.
	previewRow := func(l diff.Line) string {
		w := innerW + 1
		// Tabs are expanded before measuring.
		text := expandTabs(l.Text)
		// The preview scrolls, so a clipped line carries no ellipsis.
		text = ansi.TruncateLeft(text, cs.x, "…")
		text = ansi.Truncate(text, w, "")
		pad := max(0, w-ansi.StringWidth(text))
		style := m.styles.DiffContext()
		switch l.Kind {
		case diff.Addition:
			style = m.styles.DiffAdd()
		case diff.Deletion:
			style = m.styles.DiffDel()
		}
		return border.Render("│") + " " + style.Render(text+strings.Repeat(" ", pad)) + border.Render("│")
	}
	lines := make([]string, 0, m.confirmRows()+confirmChrome)
	lines = append(lines, m.dialogTop(title, boxW))
	lines = append(lines, row(m.styles.Subtle().Render(path)), row(""))
	for _, l := range cs.lines[min(cs.off, len(cs.lines)):min(cs.off+m.confirmRows(), len(cs.lines))] {
		lines = append(lines, previewRow(l))
	}
	lines = append(lines, row(""), row(m.styles.ModalHint().Render("z restores it")))
	lines = append(lines, m.confirmBottom(boxW))
	return strings.Join(lines, "\n")
}

// confirmBottom draws the dialog's footer with its two answers.
func (m model) confirmBottom(boxW int) string {
	border := m.styles.ModalBorder()
	hints := m.styles.ModalKeycap().Render("enter") + " " +
		m.styles.ModalHint().Render("discard") +
		m.styles.ModalHint().Render("   ") +
		m.styles.ModalKeycap().Render("esc") + " " +
		m.styles.ModalHint().Render("keep") + " "
	hints = ansi.Truncate(hints, max(1, boxW-4), "…")
	dashes := max(0, boxW-3-lipgloss.Width(hints))
	return border.Render("╰─") + hints + border.Render(strings.Repeat("─", dashes)+"╯")
}

// composeDialog renders the dialog on its own.
func (m model) composeDialog() string {
	dialog, _ := m.composeDialogParts()
	return dialog
}

// composeDialogParts builds the dialog and returns the rectangle of its
// editor panel, relative to the dialog's top-left corner.
func (m model) composeDialogParts() (string, uv.Rectangle) {
	innerW := max(20, min(66, m.width-4))
	boxW := innerW + 4 // rounded border plus one cell of padding each side

	dialog := m.styles.ModalPanel() // Pepper, the app background
	input := m.styles.ModalInput()  // Char, the lifted editor
	inputBG := input.GetBackground()
	border := m.styles.ModalBorder() // Hazy frame on Pepper

	staged := m.files.StagedFiles()
	title := "Commit staged changes"
	switch len(staged) {
	case 1:
		title = "Commit 1 staged file"
	default:
		if len(staged) > 1 {
			title = "Commit " + itoa(len(staged)) + " staged files"
		}
	}
	if m.amend {
		// Amending is a different commit, not a checkbox on this one: say so
		// where the reader is looking.
		title = "Amend HEAD"
		if len(staged) > 0 {
			title += " + " + itoa(len(staged)) + " staged"
		}
	}

	editor := *m.compose
	editor.SetBackground(inputBG)
	// The cursor line shares the panel color: the editor must read as one
	// solid block, with only the cursor itself marking the caret.
	editor.SetCursorLineColor(inputBG)
	editor.SetSelectionColors(tone.Hazy, tone.Pepper)

	// The editor shows three lines; a right scrollbar appears once the
	// message outgrows them.
	const editorH = 3
	total := editor.LineCount()
	barW := 0
	if total > editorH {
		barW = 1
	}
	editor.SetEditorSize(innerW-barW, editorH)

	row := func(text string) string {
		text = ansi.Truncate(text, innerW, "…")
		pad := max(0, innerW-ansi.StringWidth(text))
		return border.Render("│") + " " + dialog.Render(text+strings.Repeat(" ", pad)) + " " + border.Render("│")
	}

	// Rows: staged files, a blank, then the editor panel.
	body := make([]string, 0, len(staged)+2)
	for i, f := range staged {
		if i == modalFileRows {
			body = append(body, m.styles.ModalHint().Render(
				fmt.Sprintf("… and %d more", len(staged)-modalFileRows),
			))
			break
		}
		body = append(body, m.fileRow(f))
	}
	body = append(body, "")

	lines := make([]string, 0, len(body)+editorH+2)
	lines = append(lines, m.dialogTop(title, boxW))
	for _, r := range body {
		lines = append(lines, row(r))
	}
	// The editor block starts right after the top border and the body rows.
	inputRect := uv.Rect(2, 1+len(body), innerW, editorH)
	lines = append(lines, m.dialogInputRows(editor, innerW, editorH, barW, input)...)
	lines = append(lines, m.dialogBottom(boxW))

	return strings.Join(lines, "\n"), inputRect
}

// dialogTop draws the top edge with the title embedded in it:
// ╭─ Title ──────────────────╮
func (m model) dialogTop(title string, boxW int) string {
	border := m.styles.ModalBorder()
	label := ansi.Truncate(m.styles.ModalTitle().Render(title), max(1, boxW-4), "…")
	dashes := max(0, boxW-3-lipgloss.Width(label))
	return border.Render("╭─") + label + border.Render(strings.Repeat("─", dashes)+"╮")
}

// dialogBottom draws the bottom edge with the key hints embedded in it:
// ╰─ ctrl+s commit   esc cancel ──────────╯
func (m model) dialogBottom(boxW int) string {
	border := m.styles.ModalBorder()
	hints := m.styles.ModalKeycap().Render("ctrl+s") + " " +
		m.styles.ModalHint().Render("commit") +
		m.styles.ModalHint().Render("   ") +
		m.styles.ModalKeycap().Render("ctrl+a") + " " +
		m.styles.ModalHint().Render("amend") +
		m.styles.ModalHint().Render("   ") +
		m.styles.ModalKeycap().Render("esc") + " " +
		m.styles.ModalHint().Render("cancel") + " "
	hints = ansi.Truncate(hints, max(1, boxW-4), "…")
	dashes := max(0, boxW-3-lipgloss.Width(hints))
	return border.Render("╰─") + hints + border.Render(strings.Repeat("─", dashes)+"╯")
}

// dialogInputRows renders the editor block: a full BBQ panel with an optional
// scrollbar on its right edge.
func (m model) dialogInputRows(editor composer.Model, innerW, height, barW int, input lipgloss.Style) []string {
	border := m.styles.ModalBorder()
	bg := input.GetBackground()

	editorW := innerW - barW
	editor.SetEditorSize(editorW, height)

	textLines := strings.Split(editor.View(), "\n")
	for len(textLines) < height {
		textLines = append(textLines, "")
	}

	thumbStart, thumbLen := 0, 0
	total := editor.LineCount()
	if barW > 0 && total > height {
		thumbLen = max(1, height*height/total)
		maxOff := max(1, total-height)
		off := min(max(0, editor.ScrollYOffset()), maxOff)
		thumbStart = off * (height - thumbLen) / maxOff
	}

	track := lipgloss.NewStyle().Background(bg).Foreground(tone.Iron).Render("│")
	thumb := lipgloss.NewStyle().Background(bg).Foreground(tone.Hazy).Bold(true).Render("┃")

	rows := make([]string, 0, height)
	for i := 0; i < height; i++ {
		text := ansi.Truncate(textLines[i], editorW, "…")
		pad := max(0, editorW-ansi.StringWidth(text))
		line := input.Render(text + strings.Repeat(" ", pad))

		if barW > 0 {
			cell := track
			if i >= thumbStart && i < thumbStart+thumbLen {
				cell = thumb
			}
			line += cell
		}
		rows = append(rows, border.Render("│")+" "+line+" "+border.Render("│"))
	}
	return rows
}

// modalFileRows is how many staged files the dialog lists before folding the
// rest into an "and N more" line.
const modalFileRows = 4

// fileRow renders one staged file inside the dialog: status letter and path.
func (m model) fileRow(f git.FileStatus) string {
	letter := f.Letter
	if f.Untracked {
		letter = "?"
	}

	mark := m.styles.MidGrayFg(letter)
	switch letter {
	case "A":
		mark = m.styles.GreenFg(letter)
	case "D":
		mark = m.styles.RedFg(letter)
	}
	return mark + " " + m.styles.MidGrayFg(f.Path)
}

// dimCanvas scales every cell's colors down so the page reads as the backdrop
// of a dialog while keeping its structure and hues. Cells with no explicit
// foreground (plain text such as the header fill and the line-number gutter)
// are dimmed too, otherwise they would stay at full brightness.
func dimCanvas(c *lipgloss.Canvas, factor float64) {
	b := c.Bounds()
	scrim := dimColor(tone.Pepper, factor)
	text := dimColor(tone.Steep, factor)

	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			cell := c.CellAt(x, y)
			if cell == nil {
				continue
			}
			dimmed := cell.Clone()
			if dimmed.Style.Fg == nil {
				dimmed.Style.Fg = text
			} else {
				dimmed.Style.Fg = dimColor(dimmed.Style.Fg, factor)
			}
			dimmed.Style.UnderlineColor = dimColor(dimmed.Style.UnderlineColor, factor)
			if dimmed.Style.Bg == nil {
				dimmed.Style.Bg = scrim
			} else {
				dimmed.Style.Bg = dimColor(dimmed.Style.Bg, factor)
			}
			c.SetCell(x, y, dimmed)
		}
	}
}

// dimColor multiplies a color's channels, leaving nil colors alone.
func dimColor(c color.Color, factor float64) color.Color {
	if c == nil {
		return nil
	}
	r, g, b, a := c.RGBA()
	scale := func(v uint32) uint8 {
		return uint8(min(255.0, float64(v>>8)*factor))
	}
	return color.NRGBA{R: scale(r), G: scale(g), B: scale(b), A: uint8(a >> 8)}
}

// fitBlock pads a rendered block to the full terminal, so the composited view
// covers the whole screen.
func fitBlock(block string, w, h int) string {
	lines := strings.Split(block, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for i, line := range lines {
		if pad := w - ansi.StringWidth(line); pad > 0 {
			lines[i] = line + strings.Repeat(" ", pad)
		}
	}
	for len(lines) < h {
		lines = append(lines, strings.Repeat(" ", w))
	}
	return strings.Join(lines, "\n")
}

// helpView renders the help columns for the active tab.
func (m model) helpView() (string, int) {
	return helpView(m.styles, m.width, m.helpColumns()...)
}

// helpHeight is the number of rows the help view occupies for the active
// tab, so the panes shrink by exactly that amount instead of being clipped.
func (m model) helpHeight() int {
	rows := 0
	for _, c := range m.helpColumns() {
		rows = max(rows, len(c))
	}
	return rows
}

// helpColumns returns the key reference columns for the active tab.
func (m model) helpColumns() []helpColumn {
	if m.files.Tab() == filelist.TabCommits {
		c1 := newHelpColumn(
			"j/↓", "down",
			"k/↑", "up",
			"g", "top",
			"G", "bottom",
			"[", "prev hunk",
			"]", "next hunk",
			"J", "next file",
			"K", "prev file",
		)
		c2 := newHelpColumn(
			"enter", "open commit",
			"tab", "next pane",
			"S-tab", "prev pane",
			"esc", "back",
			"1/2", "tabs",
			"/", "find",
			"n", "next match",
			"N", "prev match",
		)
		c3 := newHelpColumn(
			"y", "yank patch",
			"Y", "yank hunk",
			"v", "split view",
			"o", "fold",
			"w", "wrap",
			"Z", "ignore ws",
			"c", "context",
			"m", "smooth",
			"r", "refresh",
		)
		c4 := newHelpColumn(
			"C", "commit",
			"P", "push",
		)
		c5 := newHelpColumn(
			"H/L", "sidebars",
			"?", "hide help",
			"q", "quit",
		)
		return []helpColumn{c1, c2, c3, c4, c5}
	}

	// The Files tab is where the diff is written to the index, so the staging
	// keys get a column of their own. Everything that works is listed: a key
	// that only appears in the README is a key the reader has to remember.
	c1 := newHelpColumn(
		"j/↓", "down",
		"k/↑", "up",
		"g", "top",
		"G", "bottom",
		"[", "prev hunk",
		"]", "next hunk",
		"J", "next file",
		"K", "prev file",
		"1/2", "tabs",
	)
	c2 := newHelpColumn(
		"enter", "open",
		"tab", "next pane",
		"S-tab", "prev pane",
		"esc", "back",
		"/", "find",
		"n", "next match",
		"N", "prev match",
		"y", "yank patch",
		"Y", "yank hunk",
	)
	c3 := newHelpColumn(
		"space", "stage here",
		"V", "select range",
		"z", "undo",
		"x", "discard",
		"s", "stage file",
		"u", "unstage",
		"M", "note · tab tag",
		"X", "drop note",
		"C", "commit",
	)
	if m.cfg.StageApply == config.StageApplySelect {
		// The apply key only exists in select mode, so it is only listed
		// there: a reference that mentions a key which does nothing is worse
		// than a shorter one.
		c3 = append(c3, helpEntry{key: "enter", val: "apply marks"})
	}
	c4 := newHelpColumn(
		"v", "split view",
		"o", "fold",
		"w", "wrap",
		"Z", "ignore ws",
		"c", "context",
		"m", "smooth",
		"t", "tree view",
		"a", "all changes",
		"P", "push",
		"r", "refresh",
	)
	c5 := newHelpColumn(
		"H/L", "sidebars",
		"?", "hide help",
		"q", "quit",
	)
	return []helpColumn{c1, c2, c3, c4, c5}
}

// indent pads every non-empty line, like glow's indent helper.
func indent(s string, n int) string {
	if n <= 0 || s == "" {
		return s
	}
	pad := strings.Repeat(" ", n)
	var b strings.Builder
	for i, line := range strings.Split(s, "\n") {
		if i > 0 {
			b.WriteByte('\n')
		}
		if strings.TrimSpace(line) != "" {
			b.WriteString(pad)
		}
		b.WriteString(line)
	}
	return b.String()
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}

func position(i, total int) string {
	if total == 0 {
		return "0/0"
	}
	return strconv.Itoa(i) + "/" + strconv.Itoa(total)
}
