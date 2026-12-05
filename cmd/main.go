package main

import (
	"fmt"
	"os"
	"path/filepath"

	"gabuterm/internal/repository/sqlite"
	"gabuterm/internal/services"
	"gabuterm/internal/sshclient"
	"gabuterm/internal/tui"
	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "gabuterm:", err)
		os.Exit(1)
	}
}

func run() error {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return fmt.Errorf("find user config directory: %w", err)
	}
	appDir := filepath.Join(configDir, "gabuterm")
	if err := os.MkdirAll(appDir, 0700); err != nil {
		return fmt.Errorf("create app data directory: %w", err)
	}

	store, err := sqlite.Open(filepath.Join(appDir, "servers.db"))
	if err != nil {
		return err
	}
	defer store.Close()

	serverService := services.NewServerService(store)
	connectionService := services.NewConnectionService(store, sshclient.Client{})
	program := tea.NewProgram(tui.New(serverService, connectionService, ""), tea.WithAltScreen())
	finalModel, runErr := program.Run()
	var closeErr error
	if closer, ok := finalModel.(interface{ CloseSessions() error }); ok {
		closeErr = closer.CloseSessions()
	}
	if runErr != nil {
		return fmt.Errorf("run terminal interface: %w", runErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close SSH sessions: %w", closeErr)
	}
	return nil
}
