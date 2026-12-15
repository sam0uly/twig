package ui

import (
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"charm.land/tone"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"

	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/git"
	"samouly.fun/twig/internal/stage"
)

func sameModalColor(a, b color.Color) bool {
	if a == nil || b == nil {
		return a == b
	}
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}

func compositeModal(view string, width, height int) *lipgloss.Canvas {
	canvas := lipgloss.NewCanvas(width, height)
	lipgloss.NewLayer(view).Draw(canvas, uv.Rect(0, 0, width, height))
	return canvas
}

func requireModalRectFilled(t *testing.T, canvas *lipgloss.Canvas, r uv.Rectangle) {
	t.Helper()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			cell := canvas.CellAt(x, y)
			if cell == nil {
				t.Fatalf("cell (%d,%d) is missing", x, y)
			}
			if cell.Content == "" && cell.Width == 0 {
				continue
			}
			if cell.Style.Bg == nil {
				t.Fatalf("cell (%d,%d), content %q, has a nil background", x, y, cell.Content)
			}
		}
	}
}

func requireModalBackground(t *testing.T, canvas *lipgloss.Canvas, x, y int, want color.Color) {
	t.Helper()
	cell := canvas.CellAt(x, y)
	if cell == nil || !sameModalColor(cell.Style.Bg, want) {
		var got color.Color
		if cell != nil {
			got = cell.Style.Bg
		}
		t.Fatalf("cell (%d,%d) background = %v, want %v", x, y, got, want)
	}
}

func requireModalRowBackground(t *testing.T, canvas *lipgloss.Canvas, x, y, width int, want color.Color) {
	t.Helper()
	for col := x; col < x+width; col++ {
		cell := canvas.CellAt(col, y)
		if cell != nil && cell.Content == "" && cell.Width == 0 {
			continue
		}
		requireModalBackground(t, canvas, col, y, want)
	}
}

func requireModalHintKeycap(t *testing.T, canvas *lipgloss.Canvas, dialog string, x, y, row int, key string) {
	t.Helper()
	lines := strings.Split(ansi.Strip(dialog), "\n")
	at := strings.Index(lines[row], key)
	if at < 0 {
		t.Fatalf("dialog row %d has no keycap %q: %q", row, key, lines[row])
	}
	col := ansi.StringWidth(lines[row][:at])
	requireModalRowBackground(t, canvas, x+col-1, y+row, len(key)+2, tone.Hazy)
}

func TestComposeModalFinalCellsHaveDialogBackgrounds(t *testing.T) {
	m := testModel(72, 26)
	m.files.SetFiles([]git.FileStatus{
		{Path: "a.go", Letter: "M"},
		{Path: "b.go", Letter: "A"},
		{Path: "gone.go", Letter: "D"},
		{Path: "four.go", Letter: "M"},
		{Path: "five.go", Letter: "M"},
	}, nil)
	m.state = stateCompose
	m.compose.SetValue("")
	m.compose.Blur()

	dialog, input := m.composeDialogParts()
	modalWidth, modalHeight := lipgloss.Width(dialog), lipgloss.Height(dialog)
	x := max(0, (m.width-modalWidth)/2)
	y := max(0, (m.height-modalHeight)/2)
	canvas := compositeModal(m.composeModal(), m.width, m.height)
	r := uv.Rect(x, y, modalWidth, modalHeight)
	requireModalRectFilled(t, canvas, r)

	panel := m.styles.ModalPanel().GetBackground()
	for row := range modalHeight {
		requireModalBackground(t, canvas, x, y+row, panel)
		requireModalBackground(t, canvas, x+modalWidth-1, y+row, panel)
		requireModalBackground(t, canvas, x+1, y+row, panel)
		requireModalBackground(t, canvas, x+modalWidth-2, y+row, panel)
	}
	for row := 1; row <= 6; row++ {
		requireModalRowBackground(t, canvas, x+2, y+row, modalWidth-4, panel)
	}

	inputBackground := m.styles.ModalInput().GetBackground()
	for row := range input.Dy() {
		requireModalRowBackground(t, canvas, x+input.Min.X, y+input.Min.Y+row, input.Dx(), inputBackground)
	}
	requireModalRowBackground(t, canvas, x+1, y+input.Min.Y-1, modalWidth-2, panel)

	bottom := modalHeight - 1
	requireModalHintKeycap(t, canvas, dialog, x, y, bottom, "ctrl+s")
	requireModalHintKeycap(t, canvas, dialog, x, y, bottom, "ctrl+a")
	requireModalHintKeycap(t, canvas, dialog, x, y, bottom, "esc")
	lines := strings.Split(ansi.Strip(dialog), "\n")
	hintAt := strings.Index(lines[bottom], "commit")
	if hintAt < 0 {
		t.Fatalf("compose hint is missing: %q", lines[bottom])
	}
	hintCol := ansi.StringWidth(lines[bottom][:hintAt])
	requireModalRowBackground(t, canvas, x+hintCol, y+bottom, len("commit"), panel)
}

func TestConfirmModalFinalCellsHaveDialogBackgrounds(t *testing.T) {
	m := testModel(72, 26)
	sel := stage.NewSelection()
	for line := 1; line <= 3; line++ {
		sel.Add(stage.NewPre(line))
	}
	m.state = stateConfirm
	m.confirm = &confirmState{
		path: "dir/a.go",
		sel:  sel,
		lines: []diff.Line{
			{Kind: diff.Addition, Text: "+added"},
			{Kind: diff.Deletion, Text: "-removed"},
			{Kind: diff.Context, Text: " context"},
		},
	}

	dialog := m.confirmDialog()
	modalWidth, modalHeight := lipgloss.Width(dialog), lipgloss.Height(dialog)
	x := max(0, (m.width-modalWidth)/2)
	y := max(0, (m.height-modalHeight)/2)
	canvas := compositeModal(m.confirmModal(), m.width, m.height)
	r := uv.Rect(x, y, modalWidth, modalHeight)
	requireModalRectFilled(t, canvas, r)

	panel := m.styles.ModalPanel().GetBackground()
	for row := range modalHeight {
		requireModalBackground(t, canvas, x, y+row, panel)
		requireModalBackground(t, canvas, x+1, y+row, panel)
		requireModalBackground(t, canvas, x+modalWidth-1, y+row, panel)
		if row < 3 || row > 5 {
			requireModalBackground(t, canvas, x+modalWidth-2, y+row, panel)
		}
	}
	for _, row := range []int{1, 2, 6, 7} {
		requireModalRowBackground(t, canvas, x+2, y+row, modalWidth-4, panel)
	}

	previewBackgrounds := []color.Color{
		m.styles.DiffAdd().GetBackground(),
		m.styles.DiffDel().GetBackground(),
		panel,
	}
	for i, background := range previewBackgrounds {
		requireModalRowBackground(t, canvas, x+2, y+3+i, m.confirmInnerWidth()+1, background)
	}

	bottom := modalHeight - 1
	requireModalHintKeycap(t, canvas, dialog, x, y, bottom, "enter")
	requireModalHintKeycap(t, canvas, dialog, x, y, bottom, "esc")
	lines := strings.Split(ansi.Strip(dialog), "\n")
	hintAt := strings.Index(lines[bottom], "discard")
	if hintAt < 0 {
		t.Fatalf("confirm hint is missing: %q", lines[bottom])
	}
	hintCol := ansi.StringWidth(lines[bottom][:hintAt])
	requireModalRowBackground(t, canvas, x+hintCol, y+bottom, len("discard"), panel)
}

func TestComposeModalSelectionBackgroundSurvivesPanelFill(t *testing.T) {
	m := testModel(72, 26)
	m.files.SetFiles([]git.FileStatus{{Path: "a.go", Letter: "M"}}, nil)
	m.state = stateCompose
	m.compose.SetValue("hello")
	m.compose.Focus()
	updated, _ := m.compose.Update(tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModShift})
	*m.compose = updated

	_, input := m.composeDialogParts()
	dialog := m.composeDialog()
	modalWidth, modalHeight := lipgloss.Width(dialog), lipgloss.Height(dialog)
	x := max(0, (m.width-modalWidth)/2)
	y := max(0, (m.height-modalHeight)/2)
	canvas := compositeModal(m.composeModal(), m.width, m.height)
	requireModalRectFilled(t, canvas, uv.Rect(x, y, modalWidth, modalHeight))

	foundSelection := false
	for row := range input.Dy() {
		for col := range input.Dx() {
			cell := canvas.CellAt(x+input.Min.X+col, y+input.Min.Y+row)
			if sameModalColor(cell.Style.Bg, tone.Hazy) {
				foundSelection = true
			}
		}
	}
	if !foundSelection {
		t.Fatal("editor selection background was replaced by the dialog fill")
	}
}
