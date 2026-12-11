package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"gabuterm/internal/models"
	"gabuterm/internal/services"
	"gabuterm/internal/sshclient"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/vt"
)

type screen int

const (
	listScreen screen = iota
	formScreen
	deleteScreen
	passwordScreen
	hostKeyScreen
)

type model struct {
	service           *services.ServerService
	connectionService *services.ConnectionService
	servers           []models.Server
	selected          int
	screen            screen
	form              []string
	field             int
	editingID         int64
	deleteID          int64
	deleteName        string
	pendingServer     models.Server
	password          string
	fingerprint       string
	sessions          []*sessionTab
	activeTab         int
	tabPrefix         bool
	mouseMode         bool
	nextSessionID     uint64
	connectCtx        context.Context
	connectCancel     context.CancelFunc
	status            string
	loading           bool
	width             int
	height            int
}

type serversLoadedMsg struct {
	servers []models.Server
	err     error
}

type mutationDoneMsg struct {
	action string
	err    error
}

type connectionDoneMsg struct {
	server     models.Server
	connection sshclient.InteractiveConnection
	err        error
}

type sessionTab struct {
	id           uint64
	server       models.Server
	connection   sshclient.InteractiveConnection
	terminal     *vt.SafeEmulator
	selection    *dragSelection
	scrollOffset int
	inputDone    <-chan struct{}
	closing      bool
	ended        bool
	endReason    string
}

type sessionOutputMsg struct {
	id   uint64
	data []byte
	err  error
}

type sessionCloseDoneMsg struct {
	id  uint64
	err error
}

type sessionCleanupDoneMsg struct {
	id  uint64
	err error
}

func New(service *services.ServerService, connectionService *services.ConnectionService, status string) tea.Model {
	return model{service: service, connectionService: connectionService, status: status, loading: true}
}

func (m model) Init() tea.Cmd {
	return loadServers(m.service)
}

func (m *model) addSession(server models.Server, connection sshclient.InteractiveConnection) {
	m.nextSessionID++
	width, height := terminalDimensions(m.width, m.height)
	tab := &sessionTab{
		id:         m.nextSessionID,
		server:     server,
		connection: connection,
		terminal:   vt.NewSafeEmulator(width, height),
	}
	m.sessions = append(m.sessions, tab)
	m.activeTab = len(m.sessions)
}

func (m model) sessionByID(id uint64) *sessionTab {
	index := m.sessionIndex(id)
	if index < 0 {
		return nil
	}
	return m.sessions[index]
}

func (m model) sessionIndex(id uint64) int {
	for index, tab := range m.sessions {
		if tab.id == id {
			return index
		}
	}
	return -1
}

func (m *model) removeSession(id uint64) {
	index := m.sessionIndex(id)
	if index < 0 {
		return
	}
	tab := m.sessions[index]
	closeTerminalInput(tab.terminal)
	if tab.inputDone != nil {
		<-tab.inputDone
	}
	m.sessions = append(m.sessions[:index], m.sessions[index+1:]...)
	if m.activeTab == index+1 {
		m.activeTab = 0
	} else if m.activeTab > index+1 {
		m.activeTab--
	}
}

func (m model) CloseSessions() error {
	var closeErrors []error
	for _, tab := range m.sessions {
		closeTerminalInput(tab.terminal)
	}
	for _, tab := range m.sessions {
		if tab.inputDone != nil {
			<-tab.inputDone
		}
		if tab.connection != nil {
			if err := tab.connection.Close(); err != nil {
				closeErrors = append(closeErrors, fmt.Errorf("close %s: %w", tab.server.Name, err))
			}
		}
	}
	return errors.Join(closeErrors...)
}

func (m model) canManageTabs() bool {
	return len(m.sessions) > 0 && (m.activeTab > 0 || m.screen == listScreen)
}

func terminalDimensions(width, height int) (int, int) {
	if width < 1 {
		width = 80
	}
	if height < 1 {
		height = 24
	}
	return width, max(1, height-3)
}

func (m model) updateTabPrefix(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	previousTab := m.activeTab
	if previousTab != 0 {
		m.sessions[m.activeTab-1].selection = nil
	}
	m.tabPrefix = false
	switch key := msg.String(); key {
	case "n":
		m.activeTab = (m.activeTab + 1) % (len(m.sessions) + 1)
		m.status = ""
	case "p":
		m.activeTab = (m.activeTab + len(m.sessions)) % (len(m.sessions) + 1)
		m.status = ""
	case "0":
		m.activeTab = 0
		m.status = ""
	case "1", "2", "3", "4", "5", "6", "7", "8", "9":
		index, _ := strconv.Atoi(key)
		if index <= len(m.sessions) {
			m.activeTab = index
			m.status = ""
		}
	case "x":
		return m.closeActiveSession()
	case "q":
		return m, tea.Quit
	case "ctrl+b":
		return m.sendTerminalInput([]byte{0x02})
	case "m":
		if m.activeTab <= 0 || m.activeTab > len(m.sessions) {
			m.status = "Mouse mode is available in SSH tabs"
			return m, nil
		}
		m.mouseMode = !m.mouseMode
		if m.mouseMode {
			m.status = "Mouse wheel enabled; Ctrl+B m restores native selection"
		} else {
			m.status = "Native mouse selection restored"
		}
		return m, mouseModeCommand(m.mouseMode)
	case "pgup":
		if m.activeTab > 0 && m.activeTab <= len(m.sessions) {
			tab := m.sessions[m.activeTab-1]
			scrollTerminal(tab, max(1, tab.terminal.Height()-1))
		}
	case "pgdown":
		if m.activeTab > 0 && m.activeTab <= len(m.sessions) {
			tab := m.sessions[m.activeTab-1]
			scrollTerminal(tab, -max(1, tab.terminal.Height()-1))
		}
	default:
		if m.activeTab > 0 {
			return m.updateTerminal(msg)
		}
	}
	if previousTab != m.activeTab {
		cmd := m.syncMouseMode()
		return m, cmd
	}
	return m, nil
}

func (m model) closeActiveSession() (tea.Model, tea.Cmd) {
	if m.activeTab <= 0 || m.activeTab > len(m.sessions) {
		m.status = "Select an SSH tab to close"
		return m, nil
	}
	tab := m.sessions[m.activeTab-1]
	if tab.closing {
		return m, nil
	}
	tab.closing = true
	return m, closeSession(tab.id, tab.connection)
}

func (m model) updateTerminal(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.Type == tea.KeyCtrlC {
		return m.sendTerminalInput([]byte{0x03})
	}
	if m.activeTab <= 0 || m.activeTab > len(m.sessions) {
		return m, nil
	}
	tab := m.sessions[m.activeTab-1]
	if tab.ended || tab.closing || tab.connection == nil {
		return m, nil
	}
	if msg.Paste && msg.Type == tea.KeyRunes {
		if len(msg.Runes) == 0 {
			return m, nil
		}
		tab.terminal.Paste(string(msg.Runes))
		return m, nil
	}
	key, ok := terminalKey(msg)
	if !ok {
		return m, nil
	}
	tab.terminal.SendKey(key)
	return m, nil
}

func scrollTerminal(tab *sessionTab, lines int) {
	if tab == nil || tab.terminal == nil || tab.terminal.IsAltScreen() {
		return
	}
	tab.scrollOffset = min(max(tab.scrollOffset+lines, 0), tab.terminal.ScrollbackLen())
}

func (m *model) syncMouseMode() tea.Cmd {
	enabled := m.activeTab > 0 && !m.sessions[m.activeTab-1].terminal.IsAltScreen()
	if enabled == m.mouseMode {
		return nil
	}
	m.mouseMode = enabled
	return mouseModeCommand(enabled)
}

func mouseModeCommand(enabled bool) tea.Cmd {
	return func() tea.Msg {
		if enabled {
			return tea.EnableMouseCellMotion()
		}
		return tea.DisableMouse()
	}
}

func (m model) updateTerminalMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.activeTab <= 0 || m.activeTab > len(m.sessions) {
		return m, nil
	}
	tab := m.sessions[m.activeTab-1]
	inside := msg.Y >= 1 && msg.Y <= tab.terminal.Height()
	if !inside && tab.selection == nil {
		return m, nil
	}
	if msg.Button != tea.MouseButtonWheelUp && msg.Button != tea.MouseButtonWheelDown {
		return m, tab.selectMouse(msg)
	}
	button := uv.MouseWheelUp
	if msg.Button == tea.MouseButtonWheelDown {
		button = uv.MouseWheelDown
	}
	if tab.terminal.IsAltScreen() && tab.selection == nil {
		if tab.ended || tab.closing {
			return m, nil
		}
		modifier := uv.KeyMod(0)
		if msg.Shift {
			modifier |= uv.ModShift
		}
		if msg.Alt {
			modifier |= uv.ModAlt
		}
		if msg.Ctrl {
			modifier |= uv.ModCtrl
		}
		tab.terminal.SendMouse(uv.MouseWheelEvent{
			X: msg.X, Y: max(0, msg.Y-1), Mod: modifier, Button: button,
		})
		return m, nil
	}
	if button == uv.MouseWheelUp {
		scrollTerminal(tab, 3)
	} else {
		scrollTerminal(tab, -3)
	}
	if tab.selection != nil {
		tab.selection.end = tab.mousePoint(msg)
	}
	return m, nil
}

func startTerminalInputPump(terminal *vt.SafeEmulator, connection io.Writer) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		buffer := make([]byte, 4096)
		for {
			n, err := terminal.Read(buffer)
			if n > 0 {
				if _, writeErr := connection.Write(buffer[:n]); errors.Is(writeErr, io.ErrClosedPipe) {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	return done
}

func closeTerminalInput(terminal *vt.SafeEmulator) {
	if terminal == nil {
		return
	}
	if closer, ok := terminal.InputPipe().(io.Closer); ok {
		_ = closer.Close()
	}
}

func (m model) sendTerminalInput(input []byte) (tea.Model, tea.Cmd) {
	if m.activeTab <= 0 || m.activeTab > len(m.sessions) {
		return m, nil
	}
	tab := m.sessions[m.activeTab-1]
	if tab.ended || tab.closing || tab.connection == nil {
		return m, nil
	}
	tab.terminal.SendText(string(input))
	return m, nil
}

func terminalKey(msg tea.KeyMsg) (uv.KeyEvent, bool) {
	modifier := uv.KeyMod(0)
	if msg.Alt {
		modifier |= uv.ModAlt
	}
	if msg.Type == tea.KeyRunes {
		if len(msg.Runes) == 0 {
			return nil, false
		}
		if msg.Paste {
			return nil, false
		}
		return uv.KeyPressEvent{Code: msg.Runes[0], Text: string(msg.Runes), Mod: modifier}, true
	}
	parts := strings.Split(msg.String(), "+")
	keyName := parts[len(parts)-1]
	for _, part := range parts[:len(parts)-1] {
		switch part {
		case "ctrl":
			modifier |= uv.ModCtrl
		case "alt":
			modifier |= uv.ModAlt
		case "shift":
			modifier |= uv.ModShift
		}
	}
	if len(keyName) == 1 && keyName[0] >= 'a' && keyName[0] <= 'z' && modifier&uv.ModCtrl != 0 {
		return uv.KeyPressEvent{Code: rune(keyName[0]), Mod: modifier}, true
	}
	code := map[string]rune{
		"enter":     uv.KeyEnter,
		"tab":       uv.KeyTab,
		" ":         uv.KeySpace,
		"space":     uv.KeySpace,
		"esc":       uv.KeyEscape,
		"backspace": uv.KeyBackspace,
		"up":        uv.KeyUp,
		"down":      uv.KeyDown,
		"left":      uv.KeyLeft,
		"right":     uv.KeyRight,
		"home":      uv.KeyHome,
		"end":       uv.KeyEnd,
		"pgup":      uv.KeyPgUp,
		"pgdown":    uv.KeyPgDown,
		"delete":    uv.KeyDelete,
		"insert":    uv.KeyInsert,
		"f1":        uv.KeyF1,
		"f2":        uv.KeyF2,
		"f3":        uv.KeyF3,
		"f4":        uv.KeyF4,
		"f5":        uv.KeyF5,
		"f6":        uv.KeyF6,
		"f7":        uv.KeyF7,
		"f8":        uv.KeyF8,
		"f9":        uv.KeyF9,
		"f10":       uv.KeyF10,
		"f11":       uv.KeyF11,
		"f12":       uv.KeyF12,
	}
	codeValue, ok := code[keyName]
	if !ok {
		return nil, false
	}
	if modifier != 0 && modifier != uv.ModAlt && modifier != uv.ModCtrl && !(modifier == uv.ModShift && codeValue == uv.KeyTab) {
		return nil, false
	}
	if modifier == uv.ModCtrl && codeValue != uv.KeySpace {
		return nil, false
	}
	return uv.KeyPressEvent{Code: codeValue, Mod: modifier}, true
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		width, height := terminalDimensions(m.width, m.height)
		for _, tab := range m.sessions {
			if tab.terminal != nil {
				tab.selection = nil
				tab.terminal.Resize(width, height)
			}
			if tab.connection != nil && !tab.ended {
				if err := tab.connection.Resize(width, height); err != nil {
					m.status = "Could not resize SSH terminal: " + err.Error()
				}
			}
		}
		return m, nil
	case serversLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.status = "Could not load servers: " + msg.err.Error()
			return m, nil
		}
		m.servers = msg.servers
		if m.selected >= len(m.servers) {
			m.selected = len(m.servers) - 1
		}
		if m.selected < 0 {
			m.selected = 0
		}
		return m, nil
	case mutationDoneMsg:
		m.loading = false
		if msg.err != nil {
			m.status = msg.err.Error()
			return m, nil
		}
		m.screen = listScreen
		m.form = nil
		m.status = msg.action
		m.loading = true
		return m, loadServers(m.service)
	case connectionDoneMsg:
		wasCancelled := m.connectCtx != nil && m.connectCtx.Err() != nil
		if m.connectCancel != nil {
			m.connectCancel()
		}
		m.connectCtx = nil
		m.connectCancel = nil
		m.loading = false
		if wasCancelled {
			m.screen = listScreen
			m.password = ""
			m.status = "Connection cancelled"
			if msg.connection != nil {
				return m, closeConnection(msg.connection)
			}
			return m, nil
		}
		if msg.err != nil {
			var unknown *sshclient.UnknownHostKeyError
			if errors.As(msg.err, &unknown) {
				m.screen = hostKeyScreen
				m.fingerprint = unknown.Fingerprint
				m.status = ""
				return m, nil
			}
			m.screen = listScreen
			m.password = ""
			m.status = msg.err.Error()
			return m, nil
		}
		m.password = ""
		m.status = ""
		m.screen = listScreen
		m.addSession(msg.server, msg.connection)
		tab := m.sessions[len(m.sessions)-1]
		tab.inputDone = startTerminalInputPump(tab.terminal, tab.connection)
		width, height := terminalDimensions(m.width, m.height)
		tab.selection = nil
		tab.terminal.Resize(width, height)
		if err := tab.connection.Resize(width, height); err != nil {
			m.status = "Could not resize SSH terminal: " + err.Error()
		}
		m.mouseMode = true
		return m, tea.Batch(tea.EnableMouseCellMotion, readSession(tab.id, tab.connection))
	case sessionOutputMsg:
		tab := m.sessionByID(msg.id)
		if tab == nil || tab.ended || tab.closing {
			return m, nil
		}
		var mouseCmd tea.Cmd
		if len(msg.data) > 0 {
			wasAlt := tab.terminal.IsAltScreen()
			previousScrollback := tab.terminal.ScrollbackLen()
			_, _ = tab.terminal.Write(msg.data)
			if wasAlt != tab.terminal.IsAltScreen() {
				tab.selection = nil
				if m.activeTab > 0 && m.sessions[m.activeTab-1] == tab {
					mouseCmd = m.syncMouseMode()
				}
			}
			if tab.scrollOffset > 0 && !tab.terminal.IsAltScreen() {
				tab.scrollOffset = min(max(tab.scrollOffset+tab.terminal.ScrollbackLen()-previousScrollback, 0), tab.terminal.ScrollbackLen())
			}
			if tab.terminal.IsAltScreen() {
				tab.scrollOffset = 0
			}
		}
		if msg.err != nil {
			tab.ended = true
			closeTerminalInput(tab.terminal)
			if !errors.Is(msg.err, io.EOF) {
				tab.endReason = msg.err.Error()
			} else {
				tab.endReason = "Disconnected"
			}
			return m, tea.Batch(mouseCmd, cleanupSession(tab.id, tab.connection))
		}
		return m, tea.Batch(mouseCmd, readSession(tab.id, tab.connection))
	case sessionCloseDoneMsg:
		if m.sessionIndex(msg.id) >= 0 {
			m.removeSession(msg.id)
		}
		if msg.err != nil {
			m.status = "Session closed with an error: " + msg.err.Error()
		} else {
			m.status = "SSH tab closed"
		}
		if m.activeTab == 0 && m.mouseMode {
			m.mouseMode = false
			return m, mouseModeCommand(false)
		}
		return m, nil
	case sessionCleanupDoneMsg:
		if msg.err != nil {
			if tab := m.sessionByID(msg.id); tab != nil {
				tab.endReason = "Disconnected: " + msg.err.Error()
			}
		}
		return m, nil
	case clipboardResult:
		if msg.err != nil {
			m.status = "Copy failed: " + msg.err.Error()
		} else {
			m.status = "Selection copied"
		}
		return m, nil
	case tea.MouseMsg:
		if m.mouseMode && !m.loading && m.screen == listScreen && m.activeTab > 0 {
			return m.updateTerminalMouse(msg)
		}
		return m, nil
	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlC && m.connectCancel != nil {
			m.connectCancel()
			m.status = "Cancelling connection…"
			return m, nil
		}
		if m.loading {
			return m, nil
		}
		if m.tabPrefix {
			return m.updateTabPrefix(msg)
		}
		if m.canManageTabs() && msg.String() == "ctrl+b" {
			m.tabPrefix = true
			return m, nil
		}
		if m.activeTab > 0 && m.screen == listScreen {
			return m.updateTerminal(msg)
		}
		if msg.Type == tea.KeyCtrlC {
			return m, tea.Quit
		}
		if m.screen == formScreen {
			return m.updateForm(msg)
		}
		if m.screen == deleteScreen {
			return m.updateDelete(msg)
		}
		if m.screen == passwordScreen {
			return m.updatePassword(msg)
		}
		if m.screen == hostKeyScreen {
			return m.updateHostKey(msg)
		}
		return m.updateList(msg)
	}
	return m, nil
}

func (m model) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "esc":
		return m, tea.Quit
	case "up", "k":
		if m.selected > 0 {
			m.selected--
		}
	case "down", "j":
		if m.selected < len(m.servers)-1 {
			m.selected++
		}
	case "n":
		m.beginForm(models.Server{}, false)
	case "r":
		m.loading = true
		m.status = ""
		return m, loadServers(m.service)
	case "c", "enter":
		if len(m.servers) == 0 {
			m.status = "No server selected"
			return m, nil
		}
		m.pendingServer = m.servers[m.selected]
		m.password = ""
		m.screen = passwordScreen
		m.status = ""
	case "e":
		if len(m.servers) == 0 {
			m.status = "No server selected"
			return m, nil
		}
		m.beginForm(m.servers[m.selected], true)
	case "d":
		if len(m.servers) == 0 {
			m.status = "No server selected"
			return m, nil
		}
		server := m.servers[m.selected]
		m.deleteID = server.ID
		m.deleteName = server.Name
		m.screen = deleteScreen
	}
	return m, nil
}

func (m *model) beginForm(server models.Server, editing bool) {
	m.screen = formScreen
	m.field = 0
	m.editingID = 0
	if editing {
		m.editingID = server.ID
	}
	m.form = []string{server.Name, server.Host, "", server.Username, "no", "", "", ""}
	if server.Port != 0 {
		m.form[2] = strconv.Itoa(server.Port)
	}
	if server.Tunnel != nil {
		m.form[4] = "yes"
		m.form[5] = strconv.Itoa(server.Tunnel.LocalPort)
		m.form[6] = server.Tunnel.DestinationHost
		m.form[7] = strconv.Itoa(server.Tunnel.DestinationPort)
	}
	m.status = ""
}

func (m model) updateForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.screen = listScreen
		m.form = nil
		m.status = "Cancelled"
	case "tab", "enter":
		if m.field < len(m.form)-1 {
			m.field++
			return m, nil
		}
		return m.saveForm()
	case "shift+tab":
		m.field = (m.field + len(m.form) - 1) % len(m.form)
	case "ctrl+s":
		return m.saveForm()
	case "backspace", "delete":
		value := []rune(m.form[m.field])
		if len(value) > 0 {
			m.form[m.field] = string(value[:len(value)-1])
		}
	case " ":
		if m.field == 4 {
			if tunnelEnabled(m.form[4]) {
				m.form[4] = "no"
			} else {
				m.form[4] = "yes"
			}
		} else {
			m.form[m.field] += " "
		}
	case "y", "Y":
		if m.field == 4 {
			m.form[4] = "yes"
		} else if msg.Type == tea.KeyRunes {
			m.form[m.field] += string(msg.Runes)
		}
	case "n", "N":
		if m.field == 4 {
			m.form[4] = "no"
		} else if msg.Type == tea.KeyRunes {
			m.form[m.field] += string(msg.Runes)
		}
	default:
		if msg.Type == tea.KeyRunes {
			m.form[m.field] += string(msg.Runes)
		}
	}
	return m, nil
}

func (m model) saveForm() (tea.Model, tea.Cmd) {
	sshPort, err := parsePort(m.form[2], "SSH port")
	if err != nil {
		m.status = err.Error()
		return m, nil
	}
	server := models.Server{
		ID:       m.editingID,
		Name:     m.form[0],
		Host:     m.form[1],
		Username: m.form[3],
		Port:     sshPort,
	}
	if tunnelEnabled(m.form[4]) {
		localPort, err := parsePort(m.form[5], "tunnel local port")
		if err != nil {
			m.status = err.Error()
			return m, nil
		}
		destinationPort, err := parsePort(m.form[7], "tunnel destination port")
		if err != nil {
			m.status = err.Error()
			return m, nil
		}
		server.Tunnel = &models.Tunnel{
			LocalPort:       localPort,
			DestinationHost: m.form[6],
			DestinationPort: destinationPort,
		}
	}
	m.loading = true
	if m.editingID == 0 {
		return m, createServer(m.service, server)
	}
	return m, updateServer(m.service, server)
}

func tunnelEnabled(value string) bool {
	value = strings.TrimSpace(value)
	return strings.EqualFold(value, "yes") || strings.EqualFold(value, "y")
}

func parsePort(value, label string) (int, error) {
	if strings.TrimSpace(value) == "" {
		return 0, nil
	}
	port, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return 0, fmt.Errorf("%s must be a number", label)
	}
	if port < 1 || port > 65535 {
		return 0, fmt.Errorf("%s must be between 1 and 65535", label)
	}
	return port, nil
}

func (m model) updateDelete(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "Y":
		m.loading = true
		return m, deleteServer(m.service, m.deleteID)
	default:
		m.screen = listScreen
		m.status = "Delete cancelled"
	}
	return m, nil
}

func (m model) updatePassword(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.screen = listScreen
		m.password = ""
		m.status = "Connection cancelled"
	case "enter":
		ctx, cancel := context.WithCancel(context.Background())
		m.connectCtx = ctx
		m.connectCancel = cancel
		m.loading = true
		width, height := terminalDimensions(m.width, m.height)
		return m, connectToServer(ctx, m.connectionService, m.pendingServer, m.password, width, height)
	case "backspace", "delete":
		value := []rune(m.password)
		if len(value) > 0 {
			m.password = string(value[:len(value)-1])
		}
	case " ":
		m.password += " "
	default:
		if msg.Type == tea.KeyRunes {
			m.password += string(msg.Runes)
		}
	}
	return m, nil
}

func (m model) updateHostKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "Y":
		ctx, cancel := context.WithCancel(context.Background())
		m.connectCtx = ctx
		m.connectCancel = cancel
		m.loading = true
		password := m.password
		m.password = ""
		width, height := terminalDimensions(m.width, m.height)
		return m, trustAndConnect(ctx, m.connectionService, m.pendingServer, password, m.fingerprint, width, height)
	default:
		m.screen = listScreen
		m.password = ""
		m.fingerprint = ""
		m.status = "Host key was not trusted; connection cancelled"
	}
	return m, nil
}

func (m model) View() string {
	width, height := m.width, m.height
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}
	if width < 12 || height < 5 {
		return fitLine("Resize terminal to continue", width)
	}
	if m.activeTab > 0 && m.activeTab <= len(m.sessions) && m.screen == listScreen {
		return m.terminalView(width, height)
	}

	var content, footer string
	switch m.screen {
	case formScreen:
		content = m.formView(width, height)
		footer = "Tab/Enter next   Shift+Tab previous   Ctrl+S save   Esc back"
	case deleteScreen:
		content = panel(strings.Join([]string{
			primaryStyle.Bold(true).Render("Delete profile"),
			fitLine(fmt.Sprintf("Remove %q from this device?", m.deleteName), width-10),
			mutedStyle.Render("The saved host-key fingerprint will also be removed."),
		}, "\n"), width-2, true)
		footer = "y confirm   Any other key cancel"
	case passwordScreen:
		content = m.passwordView(width)
		footer = "Enter connect   Esc back"
	case hostKeyScreen:
		content = m.hostKeyView(width)
		footer = "y trust and continue   Any other key cancel"
	default:
		listHeight := height
		if len(m.sessions) > 0 {
			listHeight--
		}
		content = m.listView(width, listHeight)
		footer = "↑/↓ select   Enter/c connect   n new   e edit   d delete   r reload   q quit"
	}

	header := primaryStyle.Bold(true).Render("Gabuterm")
	if width >= 32 {
		header = lipgloss.JoinHorizontal(lipgloss.Center, header, "   ", mutedStyle.Render("SSH profiles"))
	} else {
		header = lipgloss.JoinVertical(lipgloss.Left, header, mutedStyle.Render("SSH profiles"))
	}
	rule := mutedStyle.Render(strings.Repeat("─", min(32, width-2)))
	if len(m.sessions) > 0 && m.screen == listScreen {
		footer = fitLine(footer+"   Ctrl+B then n/p or 0–9 for tabs", width)
	}
	footerView := lipgloss.NewStyle().Width(width).Foreground(mutedInk).Render(fitLine(footer, width))
	parts := []string{header, rule}
	if len(m.sessions) > 0 && m.screen == listScreen {
		parts = append(parts, m.tabBar(width))
	}
	parts = append(parts, content, footerView)
	if m.status != "" {
		parts = append(parts, lipgloss.NewStyle().Width(width).Foreground(mutedInk).Render(fitLine("Notice: "+m.status, width)))
	}
	return lipgloss.JoinVertical(lipgloss.Left, parts...)
}

func (m model) terminalView(width, height int) string {
	tab := m.sessions[m.activeTab-1]
	contentHeight := max(1, height-3)
	content := renderTerminalBuffer(tab, width, contentHeight)
	mouseHelp := "Drag to select · Use terminal Copy · Ctrl+B m enables wheel"
	if m.mouseMode {
		mouseHelp = "Wheel scroll · Drag to copy"
	}
	footer := mouseHelp + " · Ctrl+B PgUp/Dn history · Ctrl+B n/p tabs · Ctrl+B x/q"
	if tab.ended {
		footer = "SSH tab ended · Ctrl+B PgUp/Dn history · Ctrl+B x close · Ctrl+B n/p tabs"
	}
	parts := []string{m.tabBar(width), fitTerminalContent(content, width, contentHeight), fitLine(footer, width)}
	status := m.status
	if tab.endReason != "" {
		status = "Session: " + tab.endReason
	}
	parts = append(parts, mutedStyle.Render(fitLine(status, width)))
	return strings.Join(parts, "\n")
}

func renderTerminalBuffer(tab *sessionTab, width, height int) string {
	terminal, scrollOffset := tab.terminal, tab.scrollOffset
	screen := uv.NewScreenBuffer(width, height)
	terminal.Draw(&screen, screen.Bounds())
	scrollbackLen := terminal.ScrollbackLen()
	if terminal.IsAltScreen() {
		scrollOffset = 0
	} else {
		scrollOffset = min(max(scrollOffset, 0), scrollbackLen)
	}
	if scrollOffset > 0 {
		visible := uv.NewScreenBuffer(width, height)
		start := scrollbackLen - scrollOffset
		empty := uv.EmptyCell
		empty.Style.Bg = terminal.BackgroundColor()
		for y := 0; y < height; y++ {
			line := start + y
			for x := 0; x < width; x++ {
				var cell *uv.Cell
				if line < scrollbackLen {
					cell = terminal.ScrollbackCellAt(x, line)
				} else {
					cell = screen.CellAt(x, line-scrollbackLen)
				}
				if cell == nil {
					cell = empty.Clone()
				} else {
					cell = cell.Clone()
				}
				visible.SetCell(x, y, cell)
			}
		}
		screen = visible
	}
	if tab.selection != nil {
		tab.selection.highlight(screen, tab.topRow())
	} else if scrollOffset == 0 && !terminal.CursorHidden() {
		position := terminal.CursorPosition()
		if cell := screen.CellAt(position.X, position.Y); cell != nil {
			cursor := cell.Clone()
			cursor.Style.Attrs ^= uv.AttrReverse
			screen.SetCell(position.X, position.Y, cursor)
		}
	}
	return strings.TrimRight(screen.Render(), "\n")
}

func (m model) tabBar(width int) string {
	labels := make([]string, 1, len(m.sessions)+1)
	labels[0] = "Profiles"
	for index, tab := range m.sessions {
		label := fmt.Sprintf("%d %s", index+1, tab.server.Name)
		if tab.ended {
			label += " (closed)"
		}
		labels = append(labels, label)
	}
	var result strings.Builder
	used := 0
	for index, label := range labels {
		if used >= width {
			break
		}
		prefix, style := "  ", mutedStyle
		if index == m.activeTab {
			prefix, style = "› ", accentStyle
		}
		if used > 0 {
			if width-used < 3 {
				break
			}
			result.WriteString("  ")
			used += 2
		}
		text := fitLine(prefix+label, width-used)
		result.WriteString(style.Render(text))
		used += lipgloss.Width(text)
	}
	return result.String()
}

func fitTerminalContent(content string, width, height int) string {
	lines := strings.Split(content, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for index, line := range lines {
		lines[index] = fitLine(line, width)
	}
	return strings.Join(lines, "\n")
}

func (m model) listView(width, height int) string {
	if m.loading {
		return panel("Loading saved profiles...", width-2, false)
	}
	if width >= 100 && height >= 18 {
		available := width - 4
		leftWidth := available * 54 / 100
		rightWidth := available - leftWidth
		rows := max(1, height-11)
		left := panel(m.profileRows(leftWidth-4, rows), leftWidth, false)
		right := panel(m.profileDetails(rightWidth-4), rightWidth, false)
		return lipgloss.JoinHorizontal(lipgloss.Top, left, "  ", right)
	}
	if width >= 66 && height >= 22 && len(m.servers) > 0 {
		rows := max(1, height-20)
		list := panel(m.profileRows(width-6, rows), width-2, false)
		details := panel(m.profileDetails(width-6), width-2, false)
		return lipgloss.JoinVertical(lipgloss.Left, list, details)
	}
	return panel(m.profileRows(width-6, max(1, height-9)), width-2, false)
}

func (m model) profileRows(width, maxRows int) string {
	lines := []string{primaryStyle.Bold(true).Render("Saved servers")}
	if len(m.servers) == 0 {
		return strings.Join(append(lines, "No profiles saved yet.", mutedStyle.Render("Press n to add your first server.")), "\n")
	}
	start := max(0, m.selected-maxRows/2)
	if start+maxRows > len(m.servers) {
		start = max(0, len(m.servers)-maxRows)
	}
	end := min(len(m.servers), start+maxRows)
	for i := start; i < end; i++ {
		server := m.servers[i]
		marker := "  "
		if i == m.selected {
			marker = "› "
		}
		detail := fmt.Sprintf("%s@%s:%d", server.Username, server.Host, server.Port)
		if server.Tunnel != nil {
			detail += fmt.Sprintf("   local %d", server.Tunnel.LocalPort)
		}
		line := fitLine(marker+server.Name+"   "+detail, width)
		if i == m.selected {
			lines = append(lines, accentStyle.Render(line))
		} else {
			lines = append(lines, primaryStyle.Render(line))
		}
	}
	return strings.Join(lines, "\n")
}

func (m model) profileDetails(width int) string {
	if len(m.servers) == 0 {
		return strings.Join([]string{accentStyle.Render("Profile details"), mutedStyle.Render("Select a saved server to inspect it.")}, "\n")
	}
	server := m.servers[m.selected]
	lines := []string{
		primaryStyle.Bold(true).Render("Selected profile"),
		primaryStyle.Bold(true).Render(fitLine(server.Name, width)),
		"",
		mutedStyle.Render("SSH endpoint"),
		fitLine(fmt.Sprintf("%s@%s:%d", server.Username, server.Host, server.Port), width),
	}
	if server.Tunnel == nil {
		lines = append(lines, "", mutedStyle.Render("Local tunnel"), "Not configured")
	} else {
		lines = append(lines, "", mutedStyle.Render("Local tunnel"), fitLine(
			fmt.Sprintf("127.0.0.1:%d → %s:%d", server.Tunnel.LocalPort, server.Tunnel.DestinationHost, server.Tunnel.DestinationPort), width,
		))
	}
	return strings.Join(lines, "\n")
}

func (m model) formView(width, height int) string {
	title := "New server profile"
	if m.editingID != 0 {
		title = "Edit server profile"
	}
	labels := []string{"Name", "SSH host", "SSH port", "Username", "Use local tunnel", "Tunnel local port", "Destination host", "Destination port"}
	lines := []string{primaryStyle.Bold(true).Render(title)}
	if height >= 18 {
		lines = append(lines, mutedStyle.Render("Save the connection details you use to sign in."), "")
	}
	for i, label := range labels {
		value := m.form[i]
		inactive := i >= 5 && !tunnelEnabled(m.form[4])
		if i == 4 {
			if tunnelEnabled(value) {
				value = "Enabled"
			} else {
				value = "Disabled"
			}
		}
		marker, style := "  ", primaryStyle
		if i == m.field {
			marker, style = "› ", accentStyle
		}
		if inactive {
			style = mutedStyle
		}
		if value == "" {
			value = " "
		}
		value = fitInput(value, max(1, width-26))
		if i == m.field {
			value += "▏"
		}
		line := fitLine(marker+fmt.Sprintf("%-20s", label)+"  "+value, width-6)
		lines = append(lines, markerStyle(marker, i == m.field)+style.Render(line[len(marker):]))
	}
	if height >= 18 {
		lines = append(lines, "", mutedStyle.Render("Destination host resolves from the SSH server."))
	}
	return panel(strings.Join(lines, "\n"), width-2, true)
}

func markerStyle(marker string, active bool) string {
	if active {
		return accentStyle.Render(marker)
	}
	return primaryStyle.Render(marker)
}

func (m model) passwordView(width int) string {
	lines := []string{
		primaryStyle.Bold(true).Render("Connect to server"),
		primaryStyle.Bold(true).Render(fitLine(m.pendingServer.Name, width-6)),
		mutedStyle.Render(fitLine(fmt.Sprintf("%s@%s:%d", m.pendingServer.Username, m.pendingServer.Host, m.pendingServer.Port), width-6)),
		"",
	}
	if m.loading {
		lines = append(lines, "Connecting to server...")
	} else {
		lines = append(lines, "SSH password", primaryStyle.Render(strings.Repeat("•", len([]rune(m.password)))+"▏"))
	}
	return panel(strings.Join(lines, "\n"), width-2, true)
}

func (m model) hostKeyView(width int) string {
	lines := []string{
		primaryStyle.Bold(true).Render("Verify server identity"),
		fitLine(fmt.Sprintf("%s:%d presented an unknown host key.", m.pendingServer.Host, m.pendingServer.Port), width-6),
		"",
		mutedStyle.Render("SHA-256 fingerprint"),
		fitLine(m.fingerprint, width-6),
		"",
		"Trust this key before sending your password?",
	}
	if m.loading {
		lines = append(lines, "", "Saving trust and connecting...")
	}
	return panel(strings.Join(lines, "\n"), width-2, true)
}

func loadServers(service *services.ServerService) tea.Cmd {
	return func() tea.Msg {
		servers, err := service.List(context.Background())
		return serversLoadedMsg{servers: servers, err: err}
	}
}

func createServer(service *services.ServerService, server models.Server) tea.Cmd {
	return func() tea.Msg {
		_, err := service.Create(context.Background(), server)
		return mutationDoneMsg{action: "Server added", err: err}
	}
}

func updateServer(service *services.ServerService, server models.Server) tea.Cmd {
	return func() tea.Msg {
		_, err := service.Update(context.Background(), server)
		return mutationDoneMsg{action: "Server updated", err: err}
	}
}

func deleteServer(service *services.ServerService, id int64) tea.Cmd {
	return func() tea.Msg {
		err := service.Delete(context.Background(), id)
		return mutationDoneMsg{action: "Server deleted", err: err}
	}
}

func trustAndConnect(ctx context.Context, service *services.ConnectionService, server models.Server, password, fingerprint string, width, height int) tea.Cmd {
	return func() tea.Msg {
		connection, err := service.TrustAndConnect(ctx, server, password, fingerprint, width, height)
		return connectionDoneMsg{server: server, connection: connection, err: err}
	}
}

func connectToServer(ctx context.Context, service *services.ConnectionService, server models.Server, password string, width, height int) tea.Cmd {
	return func() tea.Msg {
		connection, err := service.Connect(ctx, server, password, width, height)
		return connectionDoneMsg{server: server, connection: connection, err: err}
	}
}

func readSession(id uint64, connection sshclient.InteractiveConnection) tea.Cmd {
	return func() tea.Msg {
		buffer := make([]byte, 4096)
		n, err := connection.Read(buffer)
		return sessionOutputMsg{id: id, data: append([]byte(nil), buffer[:n]...), err: err}
	}
}

func closeConnection(connection sshclient.InteractiveConnection) tea.Cmd {
	return func() tea.Msg {
		connection.Close()
		return nil
	}
}

func closeSession(id uint64, connection sshclient.InteractiveConnection) tea.Cmd {
	return func() tea.Msg {
		return sessionCloseDoneMsg{id: id, err: connection.Close()}
	}
}

func cleanupSession(id uint64, connection sshclient.InteractiveConnection) tea.Cmd {
	return func() tea.Msg {
		return sessionCleanupDoneMsg{id: id, err: connection.Close()}
	}
}
