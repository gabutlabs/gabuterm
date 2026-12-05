# Gabuterm

Gabuterm is a terminal SSH connection manager. Save a server profile once, then select it to open a password-authenticated shell. Each connection opens in its own tab and stays live while you work in another.

## Run from source

With Go 1.27.1 or later, run this from the repository root in an interactive terminal:

```sh
go run ./cmd
```

To install the executable for regular use, run `sh install.sh` from the checkout. It builds Gabuterm and installs it at `~/.local/bin/gabuterm`. If that directory is on your `PATH`, launch it with `gabuterm`. To remove the executable, run `sh uninstall.sh`.

## Open your first session

1. In **Profiles**, press `n` to add a server. Enter a display name, host, SSH port (default `22`), and username. Use `Tab` to move between fields and `Ctrl+S` to save.
2. Select the profile with the arrow keys and press `Enter`. Enter your SSH password.
3. On the first connection, compare the displayed host-key fingerprint with the one provided by the server administrator. Confirm a match to open the shell. Gabuterm blocks the connection if the trusted key later changes.

To open another shell, press `Ctrl+B`, release it, then press `0` to return to Profiles. Select a profile and connect again.

| Shortcut | Action |
| --- | --- |
| `Ctrl+B`, then `n` or `p` | Switch to the next or previous tab |
| `Ctrl+B`, then `1`–`9` | Switch to the numbered session |
| `Ctrl+B`, then `x` | Close the active SSH session |
| `Ctrl+B`, then `q` | Quit Gabuterm and disconnect all sessions |

## Local port forwarding

Leave **Use local tunnel** at `no` for a regular shell. To reach a PostgreSQL instance listening on the SSH server's loopback interface, set **Use local tunnel** to `yes`, the local port to `5433`, the destination host to `localhost`, and the destination port to `5432`. While the session is open, point your local database client at `127.0.0.1:5433`. The SSH server connects to the destination on your behalf.

## Local storage

Gabuterm keeps profiles, forwarding settings, and trusted fingerprints in `gabuterm/servers.db` under your operating system's user configuration directory. It prompts for the password on each connection. Profiles survive a restart. Open shells and their forwards end when you quit.

## Development

```sh
go test ./...
go vet ./...
go build ./...
```

See the [architecture](docs/architecture.md) for package responsibilities and the [product requirements](docs/prd.md) for the MVP scope.
