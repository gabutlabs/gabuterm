package tui

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"gabuterm/internal/models"
	"gabuterm/internal/sshclient"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/vt"
)

type fakeTabConnection struct {
	writes     [][]byte
	resizes    [][2]int
	closeCalls int
	closeErr   error
}

func (c *fakeTabConnection) Read([]byte) (int, error) { return 0, io.EOF }

func (c *fakeTabConnection) Write(data []byte) (int, error) {
	c.writes = append(c.writes, append([]byte(nil), data...))
	return len(data), nil
}

func (c *fakeTabConnection) Resize(width, height int) error {
	c.resizes = append(c.resizes, [2]int{width, height})
	return nil
}

func (c *fakeTabConnection) Close() error {
	c.closeCalls++
	return c.closeErr
}

var _ sshclient.InteractiveConnection = (*fakeTabConnection)(nil)

type inputPumpConnection struct {
	writes chan []byte
}

func newInputPumpConnection() *inputPumpConnection {
	return &inputPumpConnection{writes: make(chan []byte, 16)}
}

func (c *inputPumpConnection) Read([]byte) (int, error) { return 0, io.EOF }

func (c *inputPumpConnection) Write(data []byte) (int, error) {
	c.writes <- append([]byte(nil), data...)
	return len(data), nil
}

func (c *inputPumpConnection) Resize(int, int) error { return nil }

func (c *inputPumpConnection) Close() error { return nil }

var _ sshclient.InteractiveConnection = (*inputPumpConnection)(nil)

func startTestInputPump(t *testing.T, tab *sessionTab) {
	t.Helper()
	tab.inputDone = startTerminalInputPump(tab.terminal, tab.connection)
	t.Cleanup(func() {
		closeTerminalInput(tab.terminal)
		<-tab.inputDone
	})
}

func awaitInput(t *testing.T, connection *inputPumpConnection) string {
	t.Helper()
	select {
	case input := <-connection.writes:
		return string(input)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for SSH input")
		return ""
	}
}

func TestConnectionResultsOpenIndependentTabs(t *testing.T) {
	first := &fakeTabConnection{}
	second := &fakeTabConnection{}
	m := model{width: 80, height: 24, screen: passwordScreen}
	updated, _ := m.Update(connectionDoneMsg{server: models.Server{Name: "prod"}, connection: first})
	m = updated.(model)
	firstTerminal := m.sessions[0].terminal

	updated, _ = m.Update(connectionDoneMsg{server: models.Server{Name: "staging"}, connection: second})
	m = updated.(model)
	if len(m.sessions) != 2 || m.activeTab != 2 {
		t.Fatalf("tabs after two connections = %d, active = %d; want 2 and 2", len(m.sessions), m.activeTab)
	}
	if m.sessions[0].connection != first || m.sessions[0].terminal != firstTerminal || first.closeCalls != 0 {
		t.Fatal("opening a second connection replaced or closed the first session")
	}
	if !strings.Contains(m.View(), "staging") {
		t.Fatal("newly connected server is not shown as the active tab")
	}
	t.Cleanup(func() {
		if err := m.CloseSessions(); err != nil {
			t.Errorf("CloseSessions() error = %v", err)
		}
	})
}

func TestTabPrefixSwitchesProfilesAndSessions(t *testing.T) {
	m := model{screen: listScreen}
	m.addSession(models.Server{Name: "one"}, &fakeTabConnection{})
	m.addSession(models.Server{Name: "two"}, &fakeTabConnection{})
	m.activeTab = 2

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	m = updated.(model)
	if !m.tabPrefix || len(m.sessions[1].connection.(*fakeTabConnection).writes) != 0 {
		t.Fatal("tab prefix was sent to the active SSH session")
	}
	updated, _ = m.Update(runeKey('n'))
	m = updated.(model)
	if m.activeTab != 0 || m.tabPrefix {
		t.Fatalf("Ctrl+B then n selected tab %d, want Profiles (0)", m.activeTab)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	updated, _ = updated.Update(runeKey('1'))
	if got := updated.(model).activeTab; got != 1 {
		t.Fatalf("Ctrl+B then 1 selected tab %d, want 1", got)
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	updated, _ = updated.Update(runeKey('p'))
	if got := updated.(model).activeTab; got != 0 {
		t.Fatalf("Ctrl+B then p selected tab %d, want Profiles (0)", got)
	}
}

func TestDoubleTabPrefixSendsLiteralCtrlBToActiveSession(t *testing.T) {
	connection := newInputPumpConnection()
	m := model{screen: listScreen}
	m.addSession(models.Server{Name: "one"}, connection)
	m.activeTab = 1
	startTestInputPump(t, m.sessions[0])

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	if got := awaitInput(t, connection); got != "\x02" {
		t.Fatalf("double tab prefix sent %q, want one literal Ctrl+B byte", got)
	}
}

func TestTerminalInputOnlyReachesActiveSession(t *testing.T) {
	first := newInputPumpConnection()
	second := newInputPumpConnection()
	m := model{screen: listScreen}
	m.addSession(models.Server{Name: "one"}, first)
	m.addSession(models.Server{Name: "two"}, second)
	startTestInputPump(t, m.sessions[0])
	startTestInputPump(t, m.sessions[1])
	m.activeTab = 1

	updated, _ := m.Update(runeKey('a'))
	m = updated.(model)
	if got := awaitInput(t, first); got != "a" || len(second.writes) != 0 {
		t.Fatalf("input routing = first %q, second queued %d; want only first to receive a", got, len(second.writes))
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("line\n"), Paste: true})
	m = updated.(model)
	if got := awaitInput(t, first); got != "line\n" {
		t.Fatalf("pasted input = %q, want original text", got)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	m = updated.(model)
	if got := awaitInput(t, first); got != "\x03" {
		t.Fatalf("Ctrl+C sent %q, want remote interrupt byte", got)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	updated, _ = updated.Update(runeKey('n'))
	m = updated.(model)
	updated, _ = m.Update(runeKey('b'))
	m = updated.(model)
	if got := awaitInput(t, second); m.activeTab != 2 || got != "b" || len(first.writes) != 0 {
		t.Fatal("switching tabs did not route subsequent input only to the selected session")
	}
}

func TestPrefixedPageKeysScrollTerminalHistory(t *testing.T) {
	m := model{screen: listScreen, width: 40, height: 10}
	m.addSession(models.Server{Name: "one"}, &fakeTabConnection{})
	lines := make([]string, 30)
	for index := range lines {
		lines[index] = fmt.Sprintf("line-%02d", index)
	}
	if _, err := m.sessions[0].terminal.Write([]byte(strings.Join(lines, "\r\n") + "\r\n")); err != nil {
		t.Fatalf("write terminal output: %v", err)
	}
	if !strings.Contains(m.View(), "line-29") {
		t.Fatal("live terminal view does not show the newest output")
	}

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	m = updated.(model)
	if m.sessions[0].scrollOffset != m.sessions[0].terminal.Height()-1 || strings.Contains(m.View(), "line-29") {
		t.Fatal("Ctrl+B then PageUp did not scroll back by one page")
	}
	scrolledView := m.View()
	previousOffset := m.sessions[0].scrollOffset
	updated, _ = m.Update(sessionOutputMsg{id: m.sessions[0].id, data: []byte("line-30\r\n")})
	m = updated.(model)
	if m.sessions[0].scrollOffset <= previousOffset || !strings.Contains(scrolledView, "line-21") || !strings.Contains(m.View(), "line-21") || strings.Contains(m.View(), "line-30") {
		t.Fatal("new SSH output moved the scrolled-back view away from its current lines")
	}

	for range 20 {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
		updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyPgUp})
		m = updated.(model)
	}
	if m.sessions[0].scrollOffset != m.sessions[0].terminal.ScrollbackLen() || !strings.Contains(m.View(), "line-00") {
		t.Fatal("scrolling past available history did not stop at the oldest retained line")
	}

	for range 20 {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
		updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyPgDown})
		m = updated.(model)
	}
	if m.sessions[0].scrollOffset != 0 || !strings.Contains(m.View(), "line-29") {
		t.Fatal("wheel down did not return to the live terminal view")
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyPgDown})
	if got := updated.(model).sessions[0].scrollOffset; got != 0 {
		t.Fatalf("scroll offset below live view = %d, want 0", got)
	}
}

func TestMouseModeTogglesBetweenNativeSelectionAndWheelInput(t *testing.T) {
	m := model{screen: listScreen}
	m.addSession(models.Server{Name: "one"}, &fakeTabConnection{})
	if m.mouseMode {
		t.Fatal("mouse reporting should be off by default for native text selection")
	}

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	updated, cmd := updated.Update(runeKey('m'))
	m = updated.(model)
	if !m.mouseMode || cmd == nil {
		t.Fatal("Ctrl+B then m did not enable mouse reporting")
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	updated, cmd = updated.Update(runeKey('m'))
	m = updated.(model)
	if m.mouseMode || cmd == nil {
		t.Fatal("Ctrl+B then m did not restore native mouse selection")
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	updated, _ = updated.Update(runeKey('m'))
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	updated, cmd = updated.Update(runeKey('0'))
	m = updated.(model)
	if m.activeTab != 0 || m.mouseMode || cmd == nil {
		t.Fatal("switching to Profiles did not restore native mouse selection")
	}
}

func TestMouseWheelScrollsHistoryWhenMouseModeIsEnabled(t *testing.T) {
	m := model{screen: listScreen, width: 40, height: 10, mouseMode: true}
	m.addSession(models.Server{Name: "one"}, &fakeTabConnection{})
	lines := make([]string, 30)
	for index := range lines {
		lines[index] = fmt.Sprintf("line-%02d", index)
	}
	if _, err := m.sessions[0].terminal.Write([]byte(strings.Join(lines, "\r\n") + "\r\n")); err != nil {
		t.Fatalf("write terminal output: %v", err)
	}

	updated, _ := m.Update(tea.MouseMsg{Y: 2, Button: tea.MouseButtonWheelUp, Action: tea.MouseActionPress})
	m = updated.(model)
	if m.sessions[0].scrollOffset == 0 || strings.Contains(m.View(), "line-29") {
		t.Fatal("wheel up did not scroll local SSH history when mouse mode was enabled")
	}
	updated, _ = m.Update(tea.MouseMsg{Y: 2, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress})
	if got := updated.(model).sessions[0].scrollOffset; got != 0 {
		t.Fatalf("wheel down returned scroll offset %d, want 0", got)
	}
}

func TestMouseWheelForwardsToRemoteAlternateScreen(t *testing.T) {
	connection := newInputPumpConnection()
	m := model{screen: listScreen, width: 40, height: 10, mouseMode: true}
	m.addSession(models.Server{Name: "one"}, connection)
	tab := m.sessions[0]
	if _, err := tab.terminal.Write([]byte("\x1b[?1000h\x1b[?1006h\x1b[?1049h")); err != nil {
		t.Fatalf("enable remote mouse mode: %v", err)
	}
	startTestInputPump(t, tab)

	updated, _ := m.Update(tea.MouseMsg{
		X: 3, Y: 2, Button: tea.MouseButtonWheelUp, Action: tea.MouseActionPress,
	})
	m = updated.(model)
	if got := awaitInput(t, connection); got == "" {
		t.Fatal("mouse wheel event was not forwarded to the remote alternate-screen app")
	}
	if m.sessions[0].scrollOffset != 0 {
		t.Fatal("remote alternate-screen wheel event also changed local scrollback")
	}
}

func TestPageKeysReachRemoteSession(t *testing.T) {
	connection := newInputPumpConnection()
	m := model{screen: listScreen}
	m.addSession(models.Server{Name: "one"}, connection)
	startTestInputPump(t, m.sessions[0])

	for _, key := range []tea.KeyType{tea.KeyPgUp, tea.KeyPgDown} {
		updated, _ := m.Update(tea.KeyMsg{Type: key})
		m = updated.(model)
		if got := awaitInput(t, connection); got == "" {
			t.Fatalf("PageUp/PageDown key %v was not forwarded to the SSH session", key)
		}
		if m.sessions[0].scrollOffset != 0 {
			t.Fatalf("PageUp/PageDown changed local scrollback offset to %d", m.sessions[0].scrollOffset)
		}
	}
}

func TestTerminalInputPumpForwardsStatusReportsWithoutBlocking(t *testing.T) {
	terminal := vt.NewSafeEmulator(80, 24)
	connection := newInputPumpConnection()
	done := startTerminalInputPump(terminal, connection)
	defer func() {
		closeTerminalInput(terminal)
		<-done
	}()

	writeDone := make(chan error, 1)
	go func() {
		_, err := terminal.Write([]byte("\x1b[6n"))
		writeDone <- err
	}()
	select {
	case err := <-writeDone:
		if err != nil {
			t.Fatalf("Write(status report) error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("terminal output blocked while writing a cursor-position response")
	}
	if got := awaitInput(t, connection); got != "\x1b[1;1R" {
		t.Fatalf("cursor-position response = %q, want %q", got, "\x1b[1;1R")
	}
}

func TestTerminalOutputStaysInItsOwnTab(t *testing.T) {
	m := model{screen: listScreen, width: 80, height: 24}
	m.addSession(models.Server{Name: "one"}, &fakeTabConnection{})
	m.addSession(models.Server{Name: "two"}, &fakeTabConnection{})
	firstID, secondID := m.sessions[0].id, m.sessions[1].id

	updated, _ := m.Update(sessionOutputMsg{id: firstID, data: []byte("first-shell")})
	m = updated.(model)
	updated, _ = m.Update(sessionOutputMsg{id: secondID, data: []byte("second-shell")})
	m = updated.(model)
	if got := m.sessions[0].terminal.String(); !strings.Contains(got, "first-shell") || strings.Contains(got, "second-shell") {
		t.Fatalf("first terminal buffer contains unexpected output: %q", got)
	}
	if got := m.sessions[1].terminal.String(); !strings.Contains(got, "second-shell") || strings.Contains(got, "first-shell") {
		t.Fatalf("second terminal buffer contains unexpected output: %q", got)
	}
}

func TestClosingOneTabLeavesOtherSessionsOpen(t *testing.T) {
	first := &fakeTabConnection{}
	second := &fakeTabConnection{}
	m := model{screen: listScreen}
	m.addSession(models.Server{Name: "one"}, first)
	m.addSession(models.Server{Name: "two"}, second)
	m.activeTab = 2
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlB})
	updated, cmd := updated.Update(runeKey('x'))
	if cmd == nil || !updated.(model).sessions[1].closing {
		t.Fatal("Ctrl+B then x did not begin closing the active tab")
	}
	updated, _ = updated.Update(cmd())
	m = updated.(model)
	if len(m.sessions) != 1 || m.sessions[0].connection != first || first.closeCalls != 0 || second.closeCalls != 1 {
		t.Fatal("closing the active tab did not preserve the other SSH session")
	}
}

func TestEndedSessionRemainsVisibleUntilClosed(t *testing.T) {
	connection := &fakeTabConnection{}
	m := model{screen: listScreen, width: 80, height: 24}
	m.addSession(models.Server{Name: "prod"}, connection)
	updated, cleanup := m.Update(sessionOutputMsg{id: m.sessions[0].id, err: io.EOF})
	m = updated.(model)
	if !m.sessions[0].ended || m.sessions[0].endReason != "Disconnected" || cleanup == nil {
		t.Fatal("ended session did not remain marked in its tab")
	}
	if !strings.Contains(m.View(), "prod (closed)") || !strings.Contains(m.View(), "Disconnected") {
		t.Fatal("ended tab does not show its closed state and reason")
	}
}

func TestWindowResizeUpdatesEveryLiveSession(t *testing.T) {
	first := &fakeTabConnection{}
	second := &fakeTabConnection{}
	m := model{screen: listScreen}
	m.addSession(models.Server{Name: "one"}, first)
	m.addSession(models.Server{Name: "two"}, second)
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 28})
	m = updated.(model)
	if first.resizes[len(first.resizes)-1] != [2]int{120, 25} || second.resizes[len(second.resizes)-1] != [2]int{120, 25} {
		t.Fatalf("PTY dimensions after resize: first %#v, second %#v", first.resizes, second.resizes)
	}
	if m.sessions[0].terminal.Width() != 120 || m.sessions[1].terminal.Height() != 25 {
		t.Fatal("terminal emulator buffers did not resize with their SSH PTYs")
	}
}

func TestQuitCleanupClosesAllSessions(t *testing.T) {
	first := &fakeTabConnection{}
	second := &fakeTabConnection{}
	m := model{screen: listScreen}
	m.addSession(models.Server{Name: "one"}, first)
	m.addSession(models.Server{Name: "two"}, second)
	if err := m.CloseSessions(); err != nil {
		t.Fatal(err)
	}
	if first.closeCalls != 1 || second.closeCalls != 1 {
		t.Fatalf("close calls = %d and %d, want one per session", first.closeCalls, second.closeCalls)
	}
}

func TestNewModelDoesNotRestoreSessionTabs(t *testing.T) {
	created := New(nil, nil, "").(model)
	if len(created.sessions) != 0 || created.activeTab != 0 || created.mouseMode {
		t.Fatalf("new model restored SSH tabs: %#v", created.sessions)
	}
}

func TestTerminalTabViewFitsAvailableSize(t *testing.T) {
	for _, size := range [][2]int{{40, 16}, {76, 24}, {120, 24}} {
		m := model{screen: listScreen, width: size[0], height: size[1]}
		m.addSession(models.Server{Name: "production"}, &fakeTabConnection{})
		m.sessions[0].terminal.Write([]byte("session output"))
		view := m.View()
		lines := strings.Split(view, "\n")
		if len(lines) > size[1] {
			t.Fatalf("view has %d lines at height %d", len(lines), size[1])
		}
		for _, line := range lines {
			if got := lipgloss.Width(line); got > size[0] {
				t.Fatalf("view line width %d exceeds terminal width %d", got, size[0])
			}
		}
		if !strings.Contains(view, "› 1 production") {
			t.Fatalf("active tab is not marked at size %dx%d: %q", size[0], size[1], view)
		}
	}
}
