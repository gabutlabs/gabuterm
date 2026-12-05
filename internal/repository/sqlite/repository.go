package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"gabuterm/internal/models"
	"gabuterm/internal/repository"
	_ "modernc.org/sqlite"
)

type Repository struct {
	db *sql.DB
}

func Open(path string) (*Repository, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open server database: %w", err)
	}
	db.SetMaxOpenConns(1)

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect to server database: %w", err)
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}

	return &Repository{db: db}, nil
}

func migrate(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS servers (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		host TEXT NOT NULL,
		port INTEGER NOT NULL,
		username TEXT NOT NULL,
		tunnel_enabled INTEGER NOT NULL DEFAULT 0,
		tunnel_local_port INTEGER NOT NULL DEFAULT 0,
		tunnel_destination_host TEXT NOT NULL DEFAULT '',
		tunnel_destination_port INTEGER NOT NULL DEFAULT 0
	)`); err != nil {
		return fmt.Errorf("initialize server database: %w", err)
	}

	rows, err := db.Query(`PRAGMA table_info(servers)`)
	if err != nil {
		return fmt.Errorf("inspect server database schema: %w", err)
	}
	columns := make(map[string]bool)
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return fmt.Errorf("read server database schema: %w", err)
		}
		columns[name] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("finish reading server database schema: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close server database schema rows: %w", err)
	}

	additions := []struct {
		name string
		sql  string
	}{
		{name: "tunnel_enabled", sql: `ALTER TABLE servers ADD COLUMN tunnel_enabled INTEGER NOT NULL DEFAULT 0`},
		{name: "tunnel_local_port", sql: `ALTER TABLE servers ADD COLUMN tunnel_local_port INTEGER NOT NULL DEFAULT 0`},
		{name: "tunnel_destination_host", sql: `ALTER TABLE servers ADD COLUMN tunnel_destination_host TEXT NOT NULL DEFAULT ''`},
		{name: "tunnel_destination_port", sql: `ALTER TABLE servers ADD COLUMN tunnel_destination_port INTEGER NOT NULL DEFAULT 0`},
	}
	for _, addition := range additions {
		if !columns[addition.name] {
			if _, err := db.Exec(addition.sql); err != nil {
				return fmt.Errorf("add %s to server database: %w", addition.name, err)
			}
		}
	}
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS trusted_host_keys (
		server_id INTEGER PRIMARY KEY,
		fingerprint TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("initialize trusted host keys: %w", err)
	}
	return nil
}

func (r *Repository) Close() error {
	return r.db.Close()
}

func (r *Repository) ListServers(ctx context.Context) ([]models.Server, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, name, host, port, username,
		tunnel_enabled, tunnel_local_port, tunnel_destination_host, tunnel_destination_port
		FROM servers ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list server profiles: %w", err)
	}
	defer rows.Close()

	servers := make([]models.Server, 0)
	for rows.Next() {
		var server models.Server
		var tunnelEnabled int
		var tunnelLocalPort, tunnelDestinationPort int
		var tunnelDestinationHost string
		if err := rows.Scan(
			&server.ID, &server.Name, &server.Host, &server.Port, &server.Username,
			&tunnelEnabled, &tunnelLocalPort, &tunnelDestinationHost, &tunnelDestinationPort,
		); err != nil {
			return nil, fmt.Errorf("read server profile: %w", err)
		}
		if tunnelEnabled != 0 {
			server.Tunnel = &models.Tunnel{
				LocalPort:       tunnelLocalPort,
				DestinationHost: tunnelDestinationHost,
				DestinationPort: tunnelDestinationPort,
			}
		}
		servers = append(servers, server)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("finish listing server profiles: %w", err)
	}
	return servers, nil
}

func (r *Repository) CreateServer(ctx context.Context, server models.Server) (models.Server, error) {
	tunnelEnabled, localPort, destinationHost, destinationPort := tunnelValues(server.Tunnel)
	result, err := r.db.ExecContext(ctx,
		`INSERT INTO servers (name, host, port, username, tunnel_enabled, tunnel_local_port,
		 tunnel_destination_host, tunnel_destination_port) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		server.Name, server.Host, server.Port, server.Username, tunnelEnabled, localPort, destinationHost, destinationPort,
	)
	if err != nil {
		return models.Server{}, fmt.Errorf("create server profile: %w", err)
	}
	server.ID, err = result.LastInsertId()
	if err != nil {
		return models.Server{}, fmt.Errorf("get created server profile ID: %w", err)
	}
	return server, nil
}

func (r *Repository) UpdateServer(ctx context.Context, server models.Server) (models.Server, error) {
	tunnelEnabled, localPort, destinationHost, destinationPort := tunnelValues(server.Tunnel)
	result, err := r.db.ExecContext(ctx,
		`UPDATE servers SET name = ?, host = ?, port = ?, username = ?, tunnel_enabled = ?,
		tunnel_local_port = ?, tunnel_destination_host = ?, tunnel_destination_port = ? WHERE id = ?`,
		server.Name, server.Host, server.Port, server.Username, tunnelEnabled, localPort, destinationHost, destinationPort, server.ID,
	)
	if err != nil {
		return models.Server{}, fmt.Errorf("update server profile: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return models.Server{}, fmt.Errorf("check updated server profile: %w", err)
	}
	if rows == 0 {
		return models.Server{}, repository.ErrNotFound
	}
	return server, nil
}

func (r *Repository) DeleteServer(ctx context.Context, id int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("delete server profile: %w", err)
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM servers WHERE id = ?`, id)
	if err != nil {
		tx.Rollback()
		return fmt.Errorf("delete server profile: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		tx.Rollback()
		return fmt.Errorf("check deleted server profile: %w", err)
	}
	if rows == 0 {
		tx.Rollback()
		return repository.ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM trusted_host_keys WHERE server_id = ?`, id); err != nil {
		tx.Rollback()
		return fmt.Errorf("delete trusted host key: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit server profile deletion: %w", err)
	}
	return nil
}

func (r *Repository) GetTrustedHostKey(ctx context.Context, serverID int64) (string, error) {
	var fingerprint string
	err := r.db.QueryRowContext(ctx,
		`SELECT fingerprint FROM trusted_host_keys WHERE server_id = ?`, serverID,
	).Scan(&fingerprint)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get trusted host key: %w", err)
	}
	return fingerprint, nil
}

func (r *Repository) SaveTrustedHostKey(ctx context.Context, serverID int64, fingerprint string) error {
	if _, err := r.db.ExecContext(ctx, `INSERT INTO trusted_host_keys (server_id, fingerprint)
		VALUES (?, ?) ON CONFLICT(server_id) DO UPDATE SET fingerprint = excluded.fingerprint`, serverID, fingerprint); err != nil {
		return fmt.Errorf("save trusted host key: %w", err)
	}
	return nil
}

var _ repository.ServerStore = (*Repository)(nil)
var _ repository.TrustedHostKeyStore = (*Repository)(nil)

func tunnelValues(tunnel *models.Tunnel) (int, int, string, int) {
	if tunnel == nil {
		return 0, 0, "", 0
	}
	return 1, tunnel.LocalPort, tunnel.DestinationHost, tunnel.DestinationPort
}
