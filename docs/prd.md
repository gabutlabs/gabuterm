# Gabuterm MVP Product Requirements

## Product Summary

Gabuterm is a local, terminal-only SSH connection manager built with Go and Bubble Tea. It stores server profiles in SQLite and lets the user select a profile, enter a password, and open an interactive SSH session tab. Local port forwarding is optional. Session tabs are temporary and remain in one Gabuterm process.

## Goal and User

The MVP is for a user who wants to keep a small list of server connections and reach them from one TUI. The primary goal is a reliable path from launching Gabuterm to an interactive remote shell, with optional local forwarding for services reachable from the server.

## Core User Flow

1. Launch Gabuterm and view saved server profiles.
2. Add, edit, or remove a profile when needed.
3. Select a profile and enter the SSH password.
4. On first connection, review and trust the server host key. Warn and stop if a previously trusted key changes.
5. Open an interactive SSH shell in a new tab. If local forwarding is configured for the profile, start that forward for the session; otherwise connect without a tunnel.
6. Switch to Profiles and connect again to open another tab. Existing sessions stay connected while their tabs are in the background.
7. Close a tab to disconnect that SSH session, or quit Gabuterm to disconnect every open session.

## Functional Requirements

- A profile stores a display name, host, port, username, and optional local-forward settings. Default SSH port is `22`.
- Local forwarding follows `ssh -L localPort:destinationHost:destinationPort`. The local listener binds to loopback by default; the destination host is resolved from the remote server's perspective.
- The user can manage profiles through the TUI, and changes persist across restarts.
- Prompt for the SSH password at connection time and mask it during entry. Do not store passwords or private-key passphrases in SQLite.
- Store trusted host-key fingerprints and verify them before sending authentication credentials.
- Show useful errors for authentication failures, unreachable hosts, changed host keys, and local-port conflicts. Close the SSH session and any forward cleanly when its tab closes or Gabuterm exits.
- Database and network work must not freeze the Bubble Tea update loop. Render SSH sessions inside the TUI with an independent virtual terminal buffer per tab, and forward keyboard input and terminal resizes to the active session.
- Each successful Connect action opens one new tab in the existing Gabuterm process. Sessions remain live while switching tabs; closing one tab leaves other sessions open.
- Session tabs exist only in memory. Do not persist or restore them after Gabuterm exits.

## Security and Data

SQLite stores non-secret profile fields, optional tunnel settings, and trusted host-key fingerprints. Passwords remain in memory only for the connection attempt/session. Bind local forwards to loopback unless the user explicitly configures a broader interface in a future version.

## Build and Distribution

- GitHub Actions builds release binaries when a version tag is pushed (for example, `v0.1.0`).
- Release builds set `CGO_ENABLED=0` and produce downloadable artifacts for the supported operating systems and architectures.
- The SQLite driver must support pure-Go builds with CGO disabled.
- The MVP distributes a local terminal application; it does not deploy a server service.

## Out of Scope

Web or desktop GUI, cloud sync, saved passwords, jump hosts, remote or dynamic port forwarding, SFTP/file transfer, and restoring SSH sessions after Gabuterm exits.

## Acceptance Criteria

- Profiles can be added, edited, removed, listed, and recovered after restarting the app.
- A selected profile can establish an interactive password-authenticated SSH session in a new TUI tab.
- Connecting to a second profile opens a second independent tab while the first SSH session remains connected; switching tabs restores each shell's terminal screen.
- Closing one tab disconnects only that SSH session and its local forward. Quitting disconnects all remaining sessions, and a later launch restores no session tabs.
- A profile without forwarding connects normally. A profile with local forwarding exposes the configured local port to the configured remote-side destination for the duration of the SSH session.
- Unknown host keys require user confirmation; changed trusted keys stop the connection with a clear warning.
- Tunnel bind failures are reported, and no password is persisted in the SQLite database.
- Pushing a version tag triggers a GitHub Actions build with `CGO_ENABLED=0` and produces release binaries for the supported targets.
