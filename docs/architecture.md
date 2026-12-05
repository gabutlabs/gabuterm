# Architecture

Gabuterm is a terminal-only SSH connection manager built with Bubble Tea. It lists saved server profiles, prompts for a password, and opens temporary SSH session tabs. Each tab owns a live SSH connection and virtual terminal buffer; sessions are not saved or restored.

## Project Layout

```text
cmd/
  main.go                    # application entry point and dependency wiring
internal/
  config/                    # application settings
  models/                    # server profiles and tunnel settings
  repository/
    sqlite/                  # profile storage and database migrations
  services/                  # profile and connection workflows
  sshclient/                 # SSH authentication, host verification, and sessions
  tui/                       # Bubble Tea model, screens, and terminal interaction
docs/
  architecture.md
```

Keep application code under `internal/`. Add subpackages only when a feature needs a distinct boundary. `cmd/main.go` constructs the SQLite repository, SSH client, and services, then passes them to the TUI.

## Layer Responsibilities

### TUI

The Bubble Tea model renders screens, handles key input, and sends user actions to services. It must not query SQLite or implement SSH protocol behavior. Run database and network work through Bubble Tea commands so slow operations do not block the update loop. Gabuterm owns the local terminal while running; an embedded virtual terminal buffer per SSH tab renders remote PTY output and preserves each shell's screen while other tabs are active. SSH input, output, and resize requests are queued or handled asynchronously.

### Services

Services implement workflows such as listing profiles, validating a profile, and connecting to a selected server. They coordinate repository and SSH interfaces without depending on Bubble Tea types.

### Repository

The SQLite repository stores connection profiles and schema migrations. Choose a SQLite driver that supports pure-Go builds because tagged release builds use `CGO_ENABLED=0`. Keep queries focused and load the fields needed for a profile list in one query. When persistence grows, batch related reads to avoid N+1 queries and keep transactions short.

### SSH Client and Models

The SSH client owns authentication, host-key verification, session and PTY setup, input/output streams, resize requests, and tunnel operations. Each connection is closed when its tab is closed or Gabuterm exits. Models describe server profiles and tunnel settings without depending on Bubble Tea, SQLite, or SSH library types.

## Connection and Credential Flow

On startup, the TUI requests saved profiles from the service. After selection, it prompts for the SSH password and asks the service to connect. Verify the server host key before sending credentials, and show a clear confirmation when the key is unknown or has changed. A successful connection opens a new numbered session tab and focuses it. The Profiles tab remains available so another Connect action can open another independent session. Switching tabs leaves background SSH sessions and their tunnels active; closing a tab closes only that connection. Quitting closes all tabs. Session tabs exist only in memory and are not restored on the next launch.

Use SQLite for non-secret profile data such as alias, host, port, username, and tunnel settings. Do not store passwords or private-key passphrases there in plaintext. For the MVP, prompt for the password on each connection; a later version can use the operating system's secure credential store. Persist trusted host-key fingerprints with profiles or in a separate SQLite table.

The MVP optionally supports local port forwarding, equivalent to SSH's `-L` option; a normal SSH session works without a tunnel. For example, `ssh -L 5433:localhost:5432 user@server` opens port `5433` on the local machine and forwards connections through the SSH server to `localhost:5432` as seen from that server. Store the local port, destination host, and destination port in the tunnel settings. Keep the forward active for the lifetime of its SSH connection, report bind or connection errors in the TUI, and close the listener when the session ends. A jump host is a separate feature and is outside this tunnel setting.

## Dependency Rules and Testing

The normal flow is `tui -> services -> repository/ssh interfaces`. SQLite and SSH implementations satisfy interfaces consumed by the services; `cmd/main.go` wires them together. Keep dependencies pointing inward and avoid circular imports.

Test service workflows with fake repository and SSH implementations. Test SQLite migrations and profile operations using a temporary database. Keep tests beside their Go packages in `*_test.go` files.
