package tui

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	uv "github.com/charmbracelet/ultraviolet"
)

type dragSelection struct{ start, end uv.Position }

func (tab *sessionTab) topRow() int {
	if tab.terminal.IsAltScreen() {
		return 0
	}
	return tab.terminal.ScrollbackLen() - tab.scrollOffset
}
func (tab *sessionTab) mousePoint(msg tea.MouseMsg) uv.Position {
	return uv.Pos(min(max(0, msg.X), tab.terminal.Width()-1), tab.topRow()+min(max(0, msg.Y-1), tab.terminal.Height()-1))
}
func (s dragSelection) bounds() (uv.Position, uv.Position) {
	a, b := s.start, s.end
	if a.Y > b.Y || (a.Y == b.Y && a.X > b.X) {
		return b, a
	}
	return a, b
}
func (s dragSelection) columns(row, width int) (int, int) {
	a, b := s.bounds()
	left, right := 0, width
	if row == a.Y {
		left = a.X
	}
	if row == b.Y {
		right = min(width, b.X+1)
	}
	return left, right
}
func (s dragSelection) highlight(screen uv.ScreenBuffer, top int) {
	a, b := s.bounds()
	for row := max(top, a.Y); row <= min(top+screen.Height()-1, b.Y); row++ {
		left, right := s.columns(row, screen.Width())
		for x := left; x < right; x++ {
			screen.Line(row - top)[x].Style.Attrs ^= uv.AttrReverse
		}
	}
}
func (tab *sessionTab) selectedText() string {
	s := tab.selection
	a, b := s.bounds()
	var text strings.Builder
	history := tab.terminal.ScrollbackLen()
	if tab.terminal.IsAltScreen() {
		history = 0
	}
	for row := a.Y; row <= b.Y; row++ {
		var line strings.Builder
		left, right := s.columns(row, tab.terminal.Width())
		for x := left; x < right; x++ {
			var c *uv.Cell
			if row < history {
				c = tab.terminal.ScrollbackCellAt(x, row)
			} else {
				c = tab.terminal.CellAt(x, row-history)
			}
			if c == nil {
				line.WriteByte(' ')
			} else if c.Width > 0 {
				line.WriteString(c.Content)
			}
		}
		if row > a.Y {
			text.WriteByte('\n')
		}
		text.WriteString(strings.TrimRight(line.String(), " "))
	}
	return text.String()
}
func (tab *sessionTab) selectMouse(msg tea.MouseMsg) tea.Cmd {
	switch {
	case msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress:
		p := tab.mousePoint(msg)
		tab.selection = &dragSelection{p, p}
	case tab.selection != nil && msg.Action == tea.MouseActionMotion:
		if msg.Y < 1 {
			scrollTerminal(tab, 1)
		} else if msg.Y > tab.terminal.Height() {
			scrollTerminal(tab, -1)
		}
		tab.selection.end = tab.mousePoint(msg)
	case tab.selection != nil && msg.Action == tea.MouseActionRelease:
		tab.selection.end = tab.mousePoint(msg)
		defer func() { tab.selection = nil }()
		if tab.selection.start != tab.selection.end {
			return copyText(tab.selectedText())
		}
	}
	return nil
}

type clipboardResult struct{ err error }

func copyText(text string) tea.Cmd {
	return func() tea.Msg {
		var cmd *exec.Cmd
		switch runtime.GOOS {
		case "darwin":
			cmd = exec.Command("pbcopy")
		case "windows":
			cmd = exec.Command("clip.exe")
		default:
			if _, err := exec.LookPath("wl-copy"); err == nil {
				cmd = exec.Command("wl-copy")
			} else if _, err := exec.LookPath("xclip"); err == nil {
				cmd = exec.Command("xclip", "-selection", "clipboard")
			} else {
				return clipboardResult{fmt.Errorf("install wl-copy or xclip")}
			}
		}
		cmd.Stdin = strings.NewReader(text)
		return clipboardResult{cmd.Run()}
	}
}
