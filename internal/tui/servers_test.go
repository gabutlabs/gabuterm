package tui

import (
	"strconv"
	"strings"
	"testing"

	"gabuterm/internal/models"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestParsePort(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    int
		wantErr bool
	}{
		{name: "empty defaults in service", value: "", want: 0},
		{name: "valid port", value: "2222", want: 2222},
		{name: "not numeric", value: "ssh", wantErr: true},
		{name: "zero", value: "0", wantErr: true},
		{name: "too high", value: "65536", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parsePort(tt.value, "port")
			if (err != nil) != tt.wantErr {
				t.Fatalf("parsePort() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && got != tt.want {
				t.Fatalf("parsePort() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestTunnelEnabled(t *testing.T) {
	if !tunnelEnabled("yes") || !tunnelEnabled("Y") {
		t.Fatal("tunnelEnabled() did not accept yes/y")
	}
	if tunnelEnabled("no") || tunnelEnabled("") {
		t.Fatal("tunnelEnabled() enabled a disabled value")
	}
}

func TestPasswordPromptMasksPassword(t *testing.T) {
	view := (model{
		screen:        passwordScreen,
		pendingServer: models.Server{Name: "prod", Host: "server.example.com", Port: 22, Username: "root"},
		password:      "secret",
	}).View()
	if strings.Contains(view, "secret") || !strings.Contains(view, strings.Repeat("•", 6)) {
		t.Fatalf("password prompt did not mask password: %q", view)
	}
}

func TestViewsFitTerminalWidths(t *testing.T) {
	server := models.Server{
		ID: 1, Name: "production-cluster-with-long-name", Host: "very-long-hostname.example.internal", Port: 2200, Username: "deployment-user",
		Tunnel: &models.Tunnel{LocalPort: 5433, DestinationHost: "database.internal", DestinationPort: 5432},
	}
	for _, width := range []int{40, 76, 120} {
		for _, height := range []int{16, 24} {
			for _, current := range []struct {
				name  string
				model model
			}{
				{name: "list", model: model{screen: listScreen, servers: []models.Server{server}, width: width, height: height}},
				{name: "form", model: model{screen: formScreen, form: []string{"name", "host", "22", "user", "yes", "5433", "localhost", "5432"}, field: 0, width: width, height: height}},
			} {
				t.Run(current.name+"/width_"+strconv.Itoa(width)+"_height_"+strconv.Itoa(height), func(t *testing.T) {
					view := current.model.View()
					if !strings.Contains(view, "›") {
						t.Fatal("view does not show the active row or field marker")
					}
					lines := strings.Split(view, "\n")
					if len(lines) > height {
						t.Fatalf("rendered lines = %d, terminal height = %d", len(lines), height)
					}
					for _, line := range lines {
						if got := lipgloss.Width(line); got > width {
							t.Fatalf("rendered line width = %d, terminal width = %d: %q", got, width, line)
						}
					}
				})
			}
		}
	}
}

func TestListAndFormKeyboardNavigation(t *testing.T) {
	server := models.Server{ID: 1, Name: "prod", Host: "server.example.com", Port: 22, Username: "root"}
	tests := []struct {
		name       string
		key        tea.KeyMsg
		wantScreen screen
	}{
		{name: "add", key: runeKey('n'), wantScreen: formScreen},
		{name: "edit", key: runeKey('e'), wantScreen: formScreen},
		{name: "delete", key: runeKey('d'), wantScreen: deleteScreen},
		{name: "connect shortcut", key: runeKey('c'), wantScreen: passwordScreen},
		{name: "connect with enter", key: tea.KeyMsg{Type: tea.KeyEnter}, wantScreen: passwordScreen},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := model{screen: listScreen, servers: []models.Server{server}}
			updated, _ := m.Update(tt.key)
			if got := updated.(model).screen; got != tt.wantScreen {
				t.Fatalf("screen after %s = %v, want %v", tt.name, got, tt.wantScreen)
			}
		})
	}

	m := model{screen: formScreen, form: make([]string, 8), field: 2}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if got := updated.(model).field; got != 3 {
		t.Fatalf("field after Tab = %d, want 3", got)
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	if got := updated.(model).field; got != 2 {
		t.Fatalf("field after Shift+Tab = %d, want 2", got)
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if got := updated.(model).screen; got != listScreen {
		t.Fatalf("screen after Esc = %v, want list", got)
	}

	m = model{screen: listScreen, servers: []models.Server{server, server}, selected: 1}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	if got := updated.(model).selected; got != 0 {
		t.Fatalf("selection after Up = %d, want 0", got)
	}
	updated, cmd := m.Update(runeKey('r'))
	if cmd == nil || !updated.(model).loading {
		t.Fatal("r did not start reloading the profile list")
	}
	_, cmd = m.Update(runeKey('q'))
	if cmd == nil {
		t.Fatal("q did not quit the TUI")
	}
}

func TestTunnelToggleAndFormSaveKeys(t *testing.T) {
	m := model{screen: formScreen, form: []string{"", "", "", "", "no", "", "", ""}, field: 4}
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeySpace})
	if got := updated.(model).form[4]; got != "yes" {
		t.Fatalf("tunnel state after Space = %q, want yes", got)
	}
	updated, _ = updated.Update(runeKey('n'))
	if got := updated.(model).form[4]; got != "no" {
		t.Fatalf("tunnel state after n = %q, want no", got)
	}

	m = model{screen: formScreen, form: []string{"prod", "host", "22", "root", "no", "", "", ""}}
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd == nil || !updated.(model).loading {
		t.Fatal("Ctrl+S did not start saving the profile")
	}
}

func TestPasswordAndTrustKeyboardActions(t *testing.T) {
	server := models.Server{ID: 1, Name: "prod", Host: "server.example.com", Port: 22, Username: "root"}
	m := model{screen: passwordScreen, pendingServer: server, password: "secret"}
	updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || !updated.(model).loading {
		t.Fatal("Enter did not start the SSH connection")
	}
	updated.(model).connectCancel()

	m = model{screen: hostKeyScreen, pendingServer: server, password: "secret", fingerprint: "SHA256:key"}
	updated, cmd = m.Update(runeKey('y'))
	if cmd == nil || !updated.(model).loading || updated.(model).password != "" {
		t.Fatal("y did not start trust and clear the prompt password")
	}
	updated.(model).connectCancel()

	m = model{screen: hostKeyScreen, pendingServer: server, password: "secret", fingerprint: "SHA256:key"}
	updated, _ = m.Update(runeKey('n'))
	if got := updated.(model); got.screen != listScreen || got.password != "" {
		t.Fatalf("n did not cancel trust: %#v", got)
	}

	m = model{screen: passwordScreen, pendingServer: server, password: "secret"}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if got := updated.(model); got.screen != listScreen || got.password != "" {
		t.Fatalf("Esc did not cancel password entry: %#v", got)
	}
}

func TestDeleteKeyboardConfirmation(t *testing.T) {
	m := model{screen: deleteScreen, deleteID: 1, deleteName: "prod"}
	updated, cmd := m.Update(runeKey('y'))
	if cmd == nil || !updated.(model).loading {
		t.Fatal("y did not start profile deletion")
	}
	updated, _ = m.Update(runeKey('n'))
	if got := updated.(model); got.screen != listScreen || got.status != "Delete cancelled" {
		t.Fatalf("n did not cancel deletion: %#v", got)
	}
}

func runeKey(value rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{value}}
}
