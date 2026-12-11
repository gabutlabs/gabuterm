package tui

import (
	"gabuterm/internal/models"
	tea "github.com/charmbracelet/bubbletea"
	"testing"
)

func TestDragCopyAcrossScrollback(t *testing.T) {
	m := model{width: 40, height: 7}
	updated, _ := m.Update(connectionDoneMsg{server: models.Server{Name: "test"}, connection: &fakeTabConnection{}})
	m = updated.(model)
	defer m.CloseSessions()
	if !m.mouseMode {
		t.Fatal("new SSH tab requires manual mouse toggle")
	}
	tab := m.sessions[0]
	tab.terminal.Write([]byte("zero\r\none\r\ntwo\r\nthree\r\nfour\r\nfive\r\nsix"))
	send := func(button tea.MouseButton, action tea.MouseAction, x, y int) tea.Cmd {
		u, c := m.Update(tea.MouseMsg{X: x, Y: y, Action: action, Button: button})
		m = u.(model)
		return c
	}
	for _, reverse := range []bool{false, true} {
		if !reverse {
			send(tea.MouseButtonWheelUp, tea.MouseActionPress, 0, 1)
			send(tea.MouseButtonLeft, tea.MouseActionPress, 1, 1)
			send(tea.MouseButtonWheelDown, tea.MouseActionPress, 1, 4)
		} else {
			send(tea.MouseButtonLeft, tea.MouseActionPress, 1, 4)
			send(tea.MouseButtonWheelUp, tea.MouseActionPress, 1, 1)
		}
		if got := tab.selectedText(); got != "ero\none\ntwo\nthree\nfour\nfive\nsi" {
			t.Fatalf("selected %q", got)
		}
		y := 4
		if reverse {
			y = 1
		}
		if c := send(tea.MouseButtonLeft, tea.MouseActionRelease, 1, y); c == nil || tab.selection != nil {
			t.Fatal("release should finish selection and schedule copy")
		}
	}
	send(tea.MouseButtonLeft, tea.MouseActionPress, 0, 1)
	if c := send(tea.MouseButtonLeft, tea.MouseActionRelease, 0, 1); c != nil {
		t.Fatal("click overwrites clipboard")
	}
}
