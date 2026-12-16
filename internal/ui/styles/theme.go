// Package styles holds the twig theme. Every color comes from the CharmTone
// palette (charm.land/tone) — nothing is hardcoded. The whole app paints on
// a Pepper background, with chrome in the spirit of soft-serve and diff
// washes in the spirit of Zed/VS Code.
package styles

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/tone"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/internal/notes"
)

// NoticeKind names the tone family a footer notice draws its colours from, so a
// copy, a warning and a failure each read at a glance.
type NoticeKind int

// The notice kinds. Each picks a darker tone for its word and the brighter one
// of the same family for its body.
const (
	NoticeOkay NoticeKind = iota
	NoticeInfo
	NoticeWarn
	NoticeFail
)

// noticeSpec is one notice kind's word and its CharmTone colours: the pill the
// word sits in, the body's text and the wash it paints on.
type noticeSpec struct {
	word string
	pill color.Color
	text color.Color
	wash color.Color
}

var noticeSpecs = map[NoticeKind]noticeSpec{
	NoticeOkay: {word: "OKAY!", pill: tone.Guac, text: tone.Julep, wash: tone.Spinach},
	NoticeInfo: {word: "FYI!", pill: tone.Sardine, text: tone.Lichen, wash: tone.Oceania},
	NoticeWarn: {word: "HMM!", pill: tone.Paprika, text: tone.Yam, wash: tone.Toast},
	NoticeFail: {word: "OOPS!", pill: tone.Cherry, text: tone.Salmon, wash: tone.Steak},
}

// Notice returns one notice kind's word, the pill colour behind it, the body's
// text colour and the wash behind the body. Every colour is a CharmTone key,
// never an edit of one.
func (s Styles) Notice(kind NoticeKind) (word string, pill, text, wash color.Color) {
	spec, ok := noticeSpecs[kind]
	if !ok {
		spec = noticeSpecs[NoticeInfo]
	}
	return spec.word, spec.pill, spec.text, spec.wash
}

// Styles is an immutable handle to the UI theme. Wrapping the style tables
// behind a single pointer keeps Styles 8 bytes when passed by value in hot
// render loops while preserving every field and method on Styles.
type Styles struct {
	*theme
}

type theme struct {
	dimNormalFg     func(...string) string
	brightGrayFg    func(...string) string
	dimBrightGrayFg func(...string) string
	grayFg          func(...string) string
	midGrayFg       func(...string) string
	darkGrayFg      lipgloss.Style
	greenFg         func(...string) string
	semiDimGreenFg  func(...string) string
	dimGreenFg      func(...string) string
	fuchsiaFg       func(...string) string
	dimFuchsiaFg    func(...string) string
	dullFuchsiaFg   func(...string) string
	redFg           func(...string) string

	errorTitleStyle lipgloss.Style
	subtleStyle     lipgloss.Style
	paginationStyle lipgloss.Style

	statusBarScrollPosStyle        func(...string) string
	statusBarNoteStyle             func(...string) string
	statusBarHelpStyle             func(...string) string
	statusBarMessageStyle          func(...string) string
	statusBarMessageHelpStyle      func(...string) string
	statusBarMessageScrollPosStyle func(...string) string
	lineNumberStyle                func(...string) string

	dividers     lipgloss.Style
	logoStyle    lipgloss.Style
	spinnerStyle lipgloss.Style

	tabStyle         lipgloss.Style
	selectedTabStyle lipgloss.Style

	selectorFg    color.Color
	hashFg        color.Color
	hashActiveFg  color.Color
	titleNormalFg color.Color
	titleActiveFg color.Color
	descNormalFg  color.Color
	descActiveFg  color.Color
	noContentFg   color.Color

	diffAdd       lipgloss.Style
	diffAddWord   lipgloss.Style
	diffAddSign   lipgloss.Style
	diffDel       lipgloss.Style
	diffDelWord   lipgloss.Style
	diffDelSign   lipgloss.Style
	diffContext   lipgloss.Style
	diffHunk      lipgloss.Style
	diffNoNewline lipgloss.Style
	diffBinary    lipgloss.Style
	diffFill      lipgloss.Style

	headerTab        lipgloss.Style
	headerTabActive  lipgloss.Style
	headerAdds       lipgloss.Style
	headerDels       lipgloss.Style
	headerBranch     lipgloss.Style
	footerKeyFiles   lipgloss.Style
	footerKeyDiff    lipgloss.Style
	footerKeyCommits lipgloss.Style
	footerKeyCommit  lipgloss.Style
	footerValue      lipgloss.Style
	footerInfo       lipgloss.Style
	footerHelp       lipgloss.Style
	footerMessage    lipgloss.Style

	searchHi    lipgloss.Style
	searchHiSel lipgloss.Style
	selection   lipgloss.Style

	// Staging affordances. None of these may paint a background across the
	// line: the diff wash and the syntax colours are what the reader is
	// looking at while deciding.
	cursorBar   lipgloss.Style
	stageMark   lipgloss.Style
	pendingMark lipgloss.Style
	hunkEdge    lipgloss.Style

	scrollTrack lipgloss.Style
	scrollThumb lipgloss.Style

	// Modal chrome: the dimmed page behind a dialog and the dialog itself.
	modalBorder lipgloss.Style
	modalPanel  lipgloss.Style
	modalInput  lipgloss.Style
	modalTitle  lipgloss.Style
	modalHint   lipgloss.Style
	modalKeycap lipgloss.Style

	// syn and synWord hold one style per token class for each kind of diff
	// row, so the render path picks a style by index instead of composing one
	// per segment. Plain is the diff wash itself. synANSI / synWordANSI cache
	// their precomputed SGR open/close sequences for zero-allocation painting.
	syn             [3][crayon.ClassCount]lipgloss.Style
	synWord         [3][crayon.ClassCount]lipgloss.Style
	synANSI         [3][crayon.ClassCount]ansiPair
	synWordANSI     [3][crayon.ClassCount]ansiPair
	diffAddSignANSI ansiPair
	diffDelSignANSI ansiPair
	searchANSI      ansiPair
	searchSelANS    ansiPair
	selectANSI      ansiPair

	// Background is the whole-app background color (CharmTone Pepper).
	Background color.Color
	// BorderFocused and BorderBlurred color the pane borders.
	BorderFocused color.Color
	BorderBlurred color.Color
}

// New builds all styles on the CharmTone palette.
func New() Styles {
	s := Styles{theme: new(theme)}
	s.Background = tone.Pepper

	// Text colors on the Pepper background.
	fg := tone.Steep

	s.dimNormalFg = lipgloss.NewStyle().Foreground(tone.Squid).Render
	s.brightGrayFg = lipgloss.NewStyle().Foreground(tone.Steam).Render
	s.dimBrightGrayFg = lipgloss.NewStyle().Foreground(tone.Smoke).Render
	s.grayFg = lipgloss.NewStyle().Foreground(tone.Squid).Render
	s.midGrayFg = lipgloss.NewStyle().Foreground(tone.Steep).Render
	s.darkGrayFg = lipgloss.NewStyle().Foreground(tone.Iron)
	s.greenFg = lipgloss.NewStyle().Foreground(tone.Julep).Render
	s.semiDimGreenFg = lipgloss.NewStyle().Foreground(tone.Pickle).Render
	s.dimGreenFg = lipgloss.NewStyle().Foreground(tone.Gator).Render
	s.fuchsiaFg = lipgloss.NewStyle().Foreground(tone.Dolly).Render
	s.dimFuchsiaFg = lipgloss.NewStyle().Foreground(tone.Blush).Render
	s.dullFuchsiaFg = lipgloss.NewStyle().Foreground(tone.Macaron).Render
	s.redFg = lipgloss.NewStyle().Foreground(tone.Cherry).Render

	// Named styles.
	s.errorTitleStyle = lipgloss.NewStyle().
		Foreground(tone.Pepper).Background(tone.Cherry).Padding(0, 1)
	s.subtleStyle = lipgloss.NewStyle().Foreground(tone.Squid)
	s.paginationStyle = s.subtleStyle

	// Pager styles, kept for the search view.
	s.statusBarScrollPosStyle = lipgloss.NewStyle().
		Foreground(tone.Squid).Background(tone.BBQ).Render
	s.statusBarNoteStyle = lipgloss.NewStyle().
		Foreground(tone.Squid).Background(tone.BBQ).Render
	s.statusBarHelpStyle = lipgloss.NewStyle().
		Foreground(tone.Squid).Background(tone.Char).Render
	s.statusBarMessageStyle = lipgloss.NewStyle().
		Foreground(tone.Julep).Background(tone.Gator).Render
	s.statusBarMessageScrollPosStyle = s.statusBarMessageStyle
	s.statusBarMessageHelpStyle = lipgloss.NewStyle().
		Foreground(tone.Pepper).Background(tone.Julep).Render

	s.lineNumberStyle = lipgloss.NewStyle().Foreground(tone.Oyster).Render

	// Logo block: soft-serve's ServerName on the Charple ramp.
	s.dividers = darkGrayFgStyle(tone.Iron)
	s.logoStyle = lipgloss.NewStyle().
		Foreground(tone.Butter).Background(tone.Charple).Bold(true).Padding(0, 1)
	s.spinnerStyle = lipgloss.NewStyle().Foreground(tone.Hazy)

	// Tabs.
	s.tabStyle = lipgloss.NewStyle().Foreground(tone.Oyster)
	s.selectedTabStyle = lipgloss.NewStyle().Foreground(tone.Hazy)

	// List item styles: soft-serve's LogItem roles on CharmTone colors.
	s.selectorFg = tone.Dolly
	s.hashFg = tone.Orchid
	s.hashActiveFg = tone.Blush
	s.titleNormalFg = tone.Smoke
	s.titleActiveFg = tone.Sash
	s.descNormalFg = tone.Oyster
	s.descActiveFg = tone.Steam
	s.noContentFg = tone.Iron

	// Diff styles: Zed/VS Code-style washes on the CharmTone diff ramps.
	// Added/deleted lines keep neutral foreground text so syntax highlighting
	// stays clear; the +/- gutter markers keep the diff ramp foreground.
	s.diffAdd = lipgloss.NewStyle().Foreground(fg).Background(tone.Spinach)
	s.diffAddWord = lipgloss.NewStyle().
		Bold(true).Foreground(tone.Bok).Background(tone.Gator)
	s.diffDel = lipgloss.NewStyle().Foreground(fg).Background(tone.Toast)
	s.diffDelWord = lipgloss.NewStyle().
		Bold(true).Foreground(tone.Sash).Background(tone.Steak)
	s.diffAddSign = lipgloss.NewStyle().Foreground(tone.Julep).Background(tone.Spinach)
	s.diffDelSign = lipgloss.NewStyle().Foreground(tone.Salmon).Background(tone.Toast)
	s.diffContext = lipgloss.NewStyle().Foreground(fg)
	s.diffHunk = lipgloss.NewStyle().Foreground(tone.Hazy).Background(tone.BBQ)
	s.diffNoNewline = lipgloss.NewStyle().Foreground(tone.Oyster).Italic(true)
	s.diffBinary = lipgloss.NewStyle().Foreground(tone.Zest).Italic(true)
	// Split-view filler for the side that has no line on a paired row.
	s.diffFill = lipgloss.NewStyle().Foreground(tone.Iron)

	// Staging affordances: a solid bar for the cursor, a quiet edge for hunk
	// extent, and a bright mark for a pending selection. The bar is a glyph in a
	// bright colour rather than a background swap: a coloured space disappears
	// on any terminal that does not paint backgrounds, and the cursor has to be
	// the most obvious thing on its row.
	s.cursorBar = lipgloss.NewStyle().Foreground(tone.Zest).Bold(true)
	s.stageMark = lipgloss.NewStyle().Foreground(tone.Julep).Bold(true)
	s.pendingMark = lipgloss.NewStyle().Foreground(tone.Zest).Bold(true)
	s.hunkEdge = lipgloss.NewStyle().Foreground(tone.Iron)

	// Search highlights.
	s.searchHi = lipgloss.NewStyle().
		Background(tone.Zest).Foreground(tone.Pepper)
	s.searchHiSel = lipgloss.NewStyle().
		Bold(true).Background(tone.Bok).Foreground(tone.Pepper)
	s.selection = lipgloss.NewStyle().
		Background(tone.Hazy).Foreground(tone.Pepper)

	// Scrollbars: a dim track with a bright thumb.
	s.scrollTrack = lipgloss.NewStyle().Foreground(tone.Iron)
	s.scrollThumb = lipgloss.NewStyle().Foreground(tone.Hazy).Bold(true)

	// Modal: the page behind a dialog is dimmed cell by cell; the dialog box
	// sits on the app background and only its editor area is a lifted panel.
	s.modalBorder = lipgloss.NewStyle().Foreground(tone.Hazy).Background(tone.Pepper)
	s.modalPanel = lipgloss.NewStyle().Background(tone.Pepper)
	s.modalInput = lipgloss.NewStyle().Background(tone.Char)
	s.modalTitle = lipgloss.NewStyle().
		Bold(true).
		Foreground(tone.Pepper).
		Background(tone.Hazy).
		Padding(0, 1)
	s.modalHint = lipgloss.NewStyle().Foreground(tone.Squid)
	s.modalKeycap = lipgloss.NewStyle().
		Bold(true).
		Foreground(tone.Pepper).
		Background(tone.Hazy).
		Padding(0, 1)

	// Segmented chrome: soft-serve's status bar roles on tone colors.
	// Header tabs are colored segments on the right side of the bar.
	// Header segments keep their normal horizontal padding: the bar supplies
	// the rhythm, the segments just sit in it.
	// Every top bar segment writes its text in Salt, whatever its background.
	s.headerTab = lipgloss.NewStyle().
		Foreground(tone.Salt).Background(tone.Char).Padding(0, 1)
	s.headerTabActive = lipgloss.NewStyle().
		Foreground(tone.Salt).Background(tone.Hazy).Bold(true).Padding(0, 1)

	// The diff statistics sit left of the tabs on two palette colors nothing
	// else uses yet.
	s.headerAdds = lipgloss.NewStyle().
		Foreground(tone.Salt).Background(tone.Guac).Bold(true).Padding(0, 1)
	s.headerDels = lipgloss.NewStyle().
		Foreground(tone.Salt).Background(tone.Paprika).Bold(true).Padding(0, 1)
	// The branch and view label is a segment too, on a color of its own.
	s.headerBranch = lipgloss.NewStyle().
		Foreground(tone.Salt).Background(tone.Pom).Padding(0, 1)

	// The footer key pills name the page: Hazy behind Salt, the one loud
	// segment of the bar.
	s.footerKeyFiles = lipgloss.NewStyle().
		Bold(true).Foreground(tone.Salt).Background(tone.Hazy).Padding(0, 1)
	s.footerKeyDiff = lipgloss.NewStyle().
		Bold(true).Foreground(tone.Salt).Background(tone.Hazy).Padding(0, 1)
	s.footerKeyCommits = lipgloss.NewStyle().
		Bold(true).Foreground(tone.Salt).Background(tone.Hazy).Padding(0, 1)
	s.footerKeyCommit = lipgloss.NewStyle().
		Bold(true).Foreground(tone.Salt).Background(tone.Hazy).Padding(0, 1)

	s.footerValue = lipgloss.NewStyle().
		Foreground(tone.Salt).Background(tone.BBQ)
	s.footerInfo = lipgloss.NewStyle().
		Foreground(tone.Salt).Background(tone.Hazy).Padding(0, 1)
	s.footerHelp = lipgloss.NewStyle().
		Foreground(tone.Salt).Background(tone.Char).Padding(0, 1)
	s.footerMessage = lipgloss.NewStyle().
		Foreground(tone.Salt).Background(tone.Gator)

	// Pane borders.
	s.BorderFocused = tone.Hazy
	s.BorderBlurred = tone.Char

	s.buildSyntax()

	return s
}

// Row kinds the syntax table is indexed by.
const (
	// SyntaxContext is an unchanged or non-diff row.
	SyntaxContext = iota
	// SyntaxAdd is an added line.
	SyntaxAdd
	// SyntaxDel is a deleted line.
	SyntaxDel
)

// ansiPair holds the precomputed ANSI SGR open and close sequences of a style.
type ansiPair struct {
	open, close string
}

// probeANSI extracts the exact ANSI prefix and suffix emitted by st.Render for
// a single-line non-tab segment.
func probeANSI(st lipgloss.Style) ansiPair {
	const sentinel = "\x00"
	r := st.Render(sentinel)
	idx := strings.IndexByte(r, 0)
	if idx < 0 {
		return ansiPair{}
	}
	return ansiPair{open: r[:idx], close: r[idx+1:]}
}

// syntaxPalette follows Crush's charmtone-panther syntax color mapping.
//
//	keyword, boolean      malibu
//	type                  guppy
//	function              guac
//	string                cumin
//	escape, constant      bok
//	number                julep
//	key                   hazy
//	tag                   mauve
//	comment, doc          oyster
//	operator              salmon
//	punctuation           zest
var syntaxPalette = [crayon.ClassCount]color.Color{
	crayon.Plain:     nil,
	crayon.Keyword:   tone.Malibu,
	crayon.Type:      tone.Guppy,
	crayon.Function:  tone.Guac,
	crayon.String:    tone.Cumin,
	crayon.Escape:    tone.Bok,
	crayon.Number:    tone.Julep,
	crayon.Constant:  tone.Bok,
	crayon.Boolean:   tone.Malibu,
	crayon.Key:       tone.Hazy,
	crayon.Tag:       tone.Mauve,
	crayon.Comment:   tone.Oyster,
	crayon.Doc:       tone.Oyster,
	crayon.Operator:  tone.Salmon,
	crayon.Punct:     tone.Zest,
	crayon.Directive: tone.Malibu,
	crayon.Attribute: tone.Mauve,
	crayon.Builtin:   tone.Guac,
	crayon.Heading:   tone.Malibu,
	crayon.Macro:     tone.Guac,
	crayon.Label:     tone.Mauve,
	crayon.Regex:     tone.Cumin,
	crayon.Property:  tone.Hazy,
}

// SyntaxPalette returns the CharmTone foreground colors indexed by syntax
// class. Both the TUI and CLI patch output use it so their colors never drift.
func SyntaxPalette() [crayon.ClassCount]color.Color {
	return syntaxPalette
}

// buildSyntax lays out the token styles: the diff wash for the background, one
// foreground per class from SyntaxPalette, and a bolder variant for the words a
// diff highlights.
func (s *Styles) buildSyntax() {
	palette := SyntaxPalette()
	base := [3]lipgloss.Style{s.diffContext, s.diffAdd, s.diffDel}
	wordBg := [3]color.Color{nil, tone.Gator, tone.Steak}

	for kind := range base {
		for class, fg := range palette {
			style := base[kind]
			if crayon.Class(class) != crayon.Plain && fg != nil {
				style = style.Foreground(fg)
			}
			s.syn[kind][class] = style

			word := style.Bold(true)
			if wordBg[kind] != nil {
				word = word.Background(wordBg[kind])
			}
			s.synWord[kind][class] = word
		}
	}

	// A word the diff highlights keeps its old look when no token owns it, so
	// turning the colouring off is byte-identical to the renderer before it.
	s.synWord[SyntaxContext][crayon.Plain] = s.diffContext
	s.synWord[SyntaxAdd][crayon.Plain] = s.diffAddWord
	s.synWord[SyntaxDel][crayon.Plain] = s.diffDelWord

	for kind := range base {
		for class := range crayon.ClassCount {
			s.synANSI[kind][class] = probeANSI(s.syn[kind][class])
			s.synWordANSI[kind][class] = probeANSI(s.synWord[kind][class])
		}
	}
	s.diffAddSignANSI = probeANSI(s.diffAddSign)
	s.diffDelSignANSI = probeANSI(s.diffDelSign)
	s.searchANSI = probeANSI(s.searchHi)
	s.searchSelANS = probeANSI(s.searchHiSel)
	s.selectANSI = probeANSI(s.selection)
}

func darkGrayFgStyle(c color.Color) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(c)
}

// Exposed styles and render helpers for components.

// Logo renders the " Twig " wordmark block.
func (s Styles) Logo() string { return s.logoStyle.Render(" Twig ") }

// DividerDot renders the " • " divider.
func (s Styles) DividerDot() string { return s.dividers.Render(" • ") }

// DividerBar renders the " │ " divider.
func (s Styles) DividerBar() string { return s.dividers.Render(" │ ") }

// StatusBarScrollPos renders scroll percentage text.
func (s Styles) StatusBarScrollPos(text string) string { return s.statusBarScrollPosStyle(text) }

// StatusBarNote renders the note section of the status bar.
func (s Styles) StatusBarNote(text string) string { return s.statusBarNoteStyle(text) }

// StatusBarHelp renders the " ? Help " button.
func (s Styles) StatusBarHelp(text string) string { return s.statusBarHelpStyle(text) }

// StatusBarMessage renders a status message segment.
func (s Styles) StatusBarMessage(text string) string { return s.statusBarMessageStyle(text) }

// StatusBarMessageScrollPos renders the scroll percent in message mode.
func (s Styles) StatusBarMessageScrollPos(text string) string {
	return s.statusBarMessageScrollPosStyle(text)
}

// StatusBarMessageHelp renders the help button in message mode.
func (s Styles) StatusBarMessageHelp(text string) string { return s.statusBarMessageHelpStyle(text) }

// LineNumber renders a line number in the gutter.
func (s Styles) LineNumber(text string) string { return s.lineNumberStyle(text) }

// ErrorTitle renders the "ERROR" badge used by the error view.
func (s Styles) ErrorTitle() lipgloss.Style { return s.errorTitleStyle }

// Subtle renders dim, secondary text.
func (s Styles) Subtle() lipgloss.Style { return s.subtleStyle }

// Pagination renders pagination dots.
func (s Styles) Pagination() lipgloss.Style { return s.paginationStyle }

// SpinnerStyle styles the loading spinner.
func (s Styles) SpinnerStyle() lipgloss.Style { return s.spinnerStyle }

// Tab renders an unselected tab.
func (s Styles) Tab() lipgloss.Style { return s.tabStyle }

// SelectedTab renders the selected tab.
func (s Styles) SelectedTab() lipgloss.Style { return s.selectedTabStyle }

// SelectorFg is the list selector color.
func (s Styles) SelectorFg() color.Color { return s.selectorFg }

// HashFg is the hash color.
func (s Styles) HashFg() color.Color { return s.hashFg }

// HashActiveFg is the active hash color.
func (s Styles) HashActiveFg() color.Color { return s.hashActiveFg }

// TitleNormalFg is the normal item title color.
func (s Styles) TitleNormalFg() color.Color { return s.titleNormalFg }

// TitleActiveFg is the active item title color.
func (s Styles) TitleActiveFg() color.Color { return s.titleActiveFg }

// DescNormalFg is the normal item description color.
func (s Styles) DescNormalFg() color.Color { return s.descNormalFg }

// DescActiveFg is the active item description color.
func (s Styles) DescActiveFg() color.Color { return s.descActiveFg }

// NoContentFg is the empty-state color.
func (s Styles) NoContentFg() color.Color { return s.noContentFg }

// StatAddFg is the commit stats addition color.
func (s Styles) StatAddFg() color.Color { return tone.Julep }

// StatDelFg is the commit stats deletion color.
func (s Styles) StatDelFg() color.Color { return tone.Cherry }

// HeaderTab renders an inactive header bar tab.
func (s Styles) HeaderTab() lipgloss.Style { return s.headerTab }

// HeaderTabActive renders the active header bar tab.
func (s Styles) HeaderTabActive() lipgloss.Style { return s.headerTabActive }

// HeaderAdds renders the additions pill in the header bar.
func (s Styles) HeaderAdds() lipgloss.Style { return s.headerAdds }

// HeaderDels renders the deletions pill in the header bar.
func (s Styles) HeaderDels() lipgloss.Style { return s.headerDels }

// HeaderBranch renders the branch and view label segment.
func (s Styles) HeaderBranch() lipgloss.Style { return s.headerBranch }

// FooterKeyFiles renders the FILES key pill.
func (s Styles) FooterKeyFiles() lipgloss.Style { return s.footerKeyFiles }

// FooterKeyDiff renders the DIFF key pill.
func (s Styles) FooterKeyDiff() lipgloss.Style { return s.footerKeyDiff }

// FooterKeyCommits renders the COMMITS key pill.
func (s Styles) FooterKeyCommits() lipgloss.Style { return s.footerKeyCommits }

// FooterKeyCommit renders the COMMIT key pill.
func (s Styles) FooterKeyCommit() lipgloss.Style { return s.footerKeyCommit }

// FooterValue renders the flexible footer value segment.
func (s Styles) FooterValue() lipgloss.Style { return s.footerValue }

// FooterInfo renders the footer info pill.
func (s Styles) FooterInfo() lipgloss.Style { return s.footerInfo }

// FooterHelp renders the footer help pill.
func (s Styles) FooterHelp() lipgloss.Style { return s.footerHelp }

// ScrollTrack renders the unfilled part of a scrollbar.
func (s Styles) ScrollTrack(text string) string { return s.scrollTrack.Render(text) }

// ScrollThumb renders the filled part of a scrollbar.
func (s Styles) ScrollThumb(text string) string { return s.scrollThumb.Render(text) }

// FooterMessage renders the footer message segment.
func (s Styles) FooterMessage() lipgloss.Style { return s.footerMessage }

// DiffAdd returns the style for added lines.
func (s Styles) DiffAdd() lipgloss.Style { return s.diffAdd }

// DiffAddWord returns the style for changed words in added lines.
func (s Styles) DiffAddWord() lipgloss.Style { return s.diffAddWord }

// DiffAddSign returns the style for the '+' marker on added lines.
func (s Styles) DiffAddSign() lipgloss.Style { return s.diffAddSign }

// DiffDel returns the style for deleted lines.
func (s Styles) DiffDel() lipgloss.Style { return s.diffDel }

// DiffDelWord returns the style for changed words in deleted lines.
func (s Styles) DiffDelWord() lipgloss.Style { return s.diffDelWord }

// DiffDelSign returns the style for the '-' marker on deleted lines.
func (s Styles) DiffDelSign() lipgloss.Style { return s.diffDelSign }

// DiffContext returns the style for context lines.
func (s Styles) DiffContext() lipgloss.Style { return s.diffContext }

// DiffHunk returns the style for hunk headers.
func (s Styles) DiffHunk() lipgloss.Style { return s.diffHunk }

// DiffNoNewline returns the style for "no newline" markers.
func (s Styles) DiffNoNewline() lipgloss.Style { return s.diffNoNewline }

// DiffBinary returns the style for binary file notices.
func (s Styles) DiffBinary() lipgloss.Style { return s.diffBinary }

// noteSpec is one tag's glyph, word and colours.
type noteSpec struct {
	icon, word string
	pill       color.Color
	fg         color.Color
	text       color.Color
	wash       color.Color
}

var noteSpecs = map[notes.Tag]noteSpec{
	notes.Fyi:   {icon: "i", word: "FYI", pill: tone.Sardine, fg: tone.Salt, text: tone.Lichen, wash: tone.Oceania},
	notes.Todo:  {icon: "☐", word: "TODO", pill: tone.Charple, fg: tone.Butter, text: tone.Butter, wash: tone.Jelly},
	notes.Warn:  {icon: "!", word: "WARN", pill: tone.Paprika, fg: tone.Salt, text: tone.Yam, wash: tone.Toast},
	notes.Error: {icon: "×", word: "ERROR", pill: tone.Cherry, fg: tone.Salt, text: tone.Salmon, wash: tone.Steak},
}

// Note returns the pill and body styles of one tag.
func (s Styles) Note(tag notes.Tag) (icon, word string, pill, body lipgloss.Style) {
	spec, ok := noteSpecs[tag]
	if !ok {
		spec = noteSpecs[notes.Fyi]
	}
	pill = lipgloss.NewStyle().Bold(true).Foreground(spec.fg).Background(spec.pill)
	body = lipgloss.NewStyle().Foreground(spec.text).Background(spec.wash)
	return spec.icon, spec.word, pill, body
}

// Syntax returns the style a token class takes on a kind of diff row.
func (s Styles) Syntax(kind int, class crayon.Class) lipgloss.Style {
	return s.syn[kind][class]
}

// SyntaxWord returns the same style for a word the diff highlights, which keeps
// the token colour and adds the emphasis background.
func (s Styles) SyntaxWord(kind int, class crayon.Class) lipgloss.Style {
	return s.synWord[kind][class]
}

// padSpaces is a static run of 256 spaces so background padding never
// allocates via strings.Repeat.
const padSpaces = "                                                                " +
	"                                                                " +
	"                                                                " +
	"                                                                "

// writeANSISeg emits text wrapped in p's SGR open/close pair, expanding any
// tabs to 4 spaces (matching lipgloss's default tab width) with zero extra
// allocations.
func writeANSISeg(b *strings.Builder, p ansiPair, text string) {
	b.WriteString(p.open)
	if strings.IndexByte(text, '\t') < 0 {
		b.WriteString(text)
	} else {
		for {
			t := strings.IndexByte(text, '\t')
			if t < 0 {
				b.WriteString(text)
				break
			}
			b.WriteString(text[:t])
			b.WriteString("    ")
			text = text[t+1:]
		}
	}
	b.WriteString(p.close)
}

// WriteSyntax writes text styled for (kind, class, word) into b using
// precomputed SGR sequences (including inline 4-space tab expansion),
// avoiding per-token lipgloss allocations while staying byte-identical to
// Syntax/SyntaxWord.Render.
func (s Styles) WriteSyntax(b *strings.Builder, kind int, class crayon.Class, word bool, text string) {
	if word {
		writeANSISeg(b, s.synWordANSI[kind][class], text)
		return
	}
	writeANSISeg(b, s.synANSI[kind][class], text)
}

// WriteDiffSign writes a diff +/- sign prefix styled with the diff ramp
// foreground for kind (SyntaxAdd / SyntaxDel), falling back to plain syntax
// styling for other row kinds.
func (s Styles) WriteDiffSign(b *strings.Builder, kind int, text string) {
	switch kind {
	case SyntaxAdd:
		writeANSISeg(b, s.diffAddSignANSI, text)
	case SyntaxDel:
		writeANSISeg(b, s.diffDelSignANSI, text)
	default:
		writeANSISeg(b, s.synANSI[kind][crayon.Plain], text)
	}
}

// WriteHighlight writes text styled for search match (0), selected search match
// (1), or mouse selection (2) using precomputed SGR sequences.
func (s Styles) WriteHighlight(b *strings.Builder, mode int, text string) {
	switch mode {
	case 1:
		writeANSISeg(b, s.searchSelANS, text)
	case 2:
		writeANSISeg(b, s.selectANSI, text)
	default:
		writeANSISeg(b, s.searchANSI, text)
	}
}

// WritePad appends spaces painted with the row background wash for kind
// (SyntaxAdd / SyntaxDel) directly into b with zero allocations.
func (s Styles) WritePad(b *strings.Builder, kind, spaces int) {
	if spaces <= 0 {
		return
	}
	p := s.synANSI[kind][crayon.Plain]
	b.WriteString(p.open)
	for spaces > 0 {
		n := min(spaces, len(padSpaces))
		b.WriteString(padSpaces[:n])
		spaces -= n
	}
	b.WriteString(p.close)
}

// PadSyntax returns spaces painted with the row background wash for kind in a
// single allocation.
func (s Styles) PadSyntax(kind, spaces int) string {
	if spaces <= 0 {
		return ""
	}
	p := s.synANSI[kind][crayon.Plain]
	var b strings.Builder
	b.Grow(len(p.open) + spaces + len(p.close))
	s.WritePad(&b, kind, spaces)
	return b.String()
}

// DiffFill returns the style for empty split-view cells.
func (s Styles) DiffFill() lipgloss.Style { return s.diffFill }

// CursorBar returns the solid bar that marks the staging cursor.
func (s Styles) CursorBar() lipgloss.Style { return s.cursorBar }

// StageMark returns the glyph style for a line that is being staged.
func (s Styles) StageMark() lipgloss.Style { return s.stageMark }

// PendingMark returns the glyph style for a marked but unapplied line.
func (s Styles) PendingMark() lipgloss.Style { return s.pendingMark }

// HunkEdge returns the quiet style for hunk boundary glyphs.
func (s Styles) HunkEdge() lipgloss.Style { return s.hunkEdge }

// ModalBorder returns the dialog frame style.
func (s Styles) ModalBorder() lipgloss.Style { return s.modalBorder }

// ModalPanel returns the dialog's background style.
func (s Styles) ModalPanel() lipgloss.Style { return s.modalPanel }

// ModalInput returns the editor panel style (the one lifted area).
func (s Styles) ModalInput() lipgloss.Style { return s.modalInput }

// ModalTitle returns the dialog title style.
func (s Styles) ModalTitle() lipgloss.Style { return s.modalTitle }

// ModalHint returns the dialog hint style.
func (s Styles) ModalHint() lipgloss.Style { return s.modalHint }

// ModalKeycap returns the key cap style used in the dialog footer.
func (s Styles) ModalKeycap() lipgloss.Style { return s.modalKeycap }

// NoteDrift marks a note whose anchor no longer holds.
func (s Styles) NoteDrift() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(tone.Paprika).Bold(true)
}

// SearchBand is the strip the diff search sits on.
func (s Styles) SearchBand() lipgloss.Style {
	return lipgloss.NewStyle().Background(tone.BBQ)
}

// SearchPrompt styles the marker in front of the query.
func (s Styles) SearchPrompt() lipgloss.Style {
	return lipgloss.NewStyle().Background(tone.BBQ).Foreground(tone.Zest).Bold(true)
}

// SearchText styles the query.
func (s Styles) SearchText() lipgloss.Style {
	return lipgloss.NewStyle().Background(tone.BBQ).Foreground(tone.Salt)
}

// SearchHint styles the placeholder that says what the box takes.
func (s Styles) SearchHint() lipgloss.Style {
	return lipgloss.NewStyle().Background(tone.BBQ).Foreground(tone.Squid)
}

// SearchCursor is the colour of the caret in the search box.
func (s Styles) SearchCursor() lipgloss.Style {
	return lipgloss.NewStyle().Background(tone.Zest).Foreground(tone.Pepper)
}

// SearchHi returns the style for search matches.
func (s Styles) SearchHi() lipgloss.Style { return s.searchHi }

// SearchHiSel returns the style for the selected search match.
func (s Styles) SearchHiSel() lipgloss.Style { return s.searchHiSel }

// Selection returns the style for a mouse text selection.
func (s Styles) Selection() lipgloss.Style { return s.selection }

// GreenFg renders text in the green accent.
func (s Styles) GreenFg(text string) string { return s.greenFg(text) }

// RedFg renders text in the red accent.
func (s Styles) RedFg(text string) string { return s.redFg(text) }

// GrayFg renders text in gray.
func (s Styles) GrayFg(text string) string { return s.grayFg(text) }

// MidGrayFg renders text in mid gray.
func (s Styles) MidGrayFg(text string) string { return s.midGrayFg(text) }

// BrightGrayFg renders text in bright gray.
func (s Styles) BrightGrayFg(text string) string { return s.brightGrayFg(text) }

// DimBrightGrayFg renders text in dim bright gray.
func (s Styles) DimBrightGrayFg(text string) string { return s.dimBrightGrayFg(text) }

// DimNormalFg renders text in dim normal.
func (s Styles) DimNormalFg(text string) string { return s.dimNormalFg(text) }

// FuchsiaFg renders text in the fuchsia accent.
func (s Styles) FuchsiaFg(text string) string { return s.fuchsiaFg(text) }

// DimFuchsiaFg renders text in dim fuchsia.
func (s Styles) DimFuchsiaFg(text string) string { return s.dimFuchsiaFg(text) }

// DullFuchsiaFg renders text in dull fuchsia.
func (s Styles) DullFuchsiaFg(text string) string { return s.dullFuchsiaFg(text) }

// SemiDimGreenFg renders text in semi-dim green.
func (s Styles) SemiDimGreenFg(text string) string { return s.semiDimGreenFg(text) }

// DimGreenFg renders text in dim green.
func (s Styles) DimGreenFg(text string) string { return s.dimGreenFg(text) }
