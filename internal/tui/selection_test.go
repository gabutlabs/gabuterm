package tui

import (
	"gabuterm/internal/models"
	tea "github.com/charmbracelet/bubbletea"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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

func TestCopyVisibleViLinesToClipboard(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS clipboard helper")
	}
	dir := t.TempDir()
	output := filepath.Join(dir, "clipboard")
	t.Setenv("CLIPBOARD_TEST_OUTPUT", output)
	t.Setenv("PATH", dir)
	if err := os.WriteFile(filepath.Join(dir, "pbcopy"), []byte("#!/bin/sh\n/bin/cat > \"$CLIPBOARD_TEST_OUTPUT\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	m := model{width: 80, height: 10, mouseMode: true}
	m.addSession(models.Server{Name: "test"}, &fakeTabConnection{})
	tab := m.sessions[0]
	tab.terminal.Write([]byte(strings.Repeat("shell\r\n", 12) + "\x1b[?1049h\x1b[2J\x1b[H[Service]\r\nExecStart=/opt/app"))
	for _, ev := range []tea.MouseMsg{{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, Y: 1}, {Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion, Y: 2, X: 17}, {Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease, Y: 2, X: 17}} {
		updated, cmd := m.Update(ev)
		m = updated.(model)
		if cmd != nil {
			if result := cmd().(clipboardResult); result.err != nil {
				t.Fatal(result.err)
			}
		}
	}
	b, err := os.ReadFile(output)
	if err != nil || string(b) != "[Service]\nExecStart=/opt/app" {
		t.Fatalf("clipboard = %q, err %v", b, err)
	}
}

func TestNativeMouseFollowsForegroundVi(t *testing.T) {
	m := model{mouseMode: true}
	m.addSession(models.Server{Name: "editor"}, &fakeTabConnection{})
	editor := m.sessions[0]
	m.addSession(models.Server{Name: "shell"}, &fakeTabConnection{})
	update := func(msg tea.Msg) { next, _ := m.Update(msg); m = next.(model) }
	focus := func(n rune) { update(tea.KeyMsg{Type: tea.KeyCtrlB}); update(runeKey(n)) }
	update(sessionOutputMsg{id: editor.id, data: []byte("\x1b[?1049h")})
	if !m.mouseMode {
		t.Fatal("background editor disabled shell wheel")
	}
	focus('1')
	if m.mouseMode {
		t.Fatal("focused editor captured drag")
	}
	focus('2')
	if !m.mouseMode {
		t.Fatal("shell lost wheel capture")
	}
	focus('1')
	update(sessionOutputMsg{id: editor.id, data: []byte("\x1b[?1049l")})
	if !m.mouseMode {
		t.Fatal("leaving vi did not restore wheel")
	}
	update(sessionOutputMsg{id: editor.id, data: []byte("\x1b[?1049h")})
	update(tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, Y: 1})
	if m.mouseMode || editor.selection != nil {
		t.Fatal("vi drag handled by Gabuterm")
	}
}
