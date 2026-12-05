package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"gabuterm/internal/models"
	"gabuterm/internal/repository"
)

func TestServerCRUDPersistsAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "servers.db")
	ctx := context.Background()

	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	servers, err := db.ListServers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 0 {
		t.Fatalf("initial list has %d profiles, want 0", len(servers))
	}

	created, err := db.CreateServer(ctx, models.Server{
		Name: "prod", Host: "example.com", Port: 22, Username: "root",
		Tunnel: &models.Tunnel{LocalPort: 5433, DestinationHost: "localhost", DestinationPort: 5432},
	})
	if err != nil {
		t.Fatal(err)
	}
	created.ID = 0
	wantCreated := models.Server{
		Name: "prod", Host: "example.com", Port: 22, Username: "root",
		Tunnel: &models.Tunnel{LocalPort: 5433, DestinationHost: "localhost", DestinationPort: 5432},
	}
	if !reflect.DeepEqual(created, wantCreated) {
		t.Fatalf("CreateServer() = %#v, want %#v", created, wantCreated)
	}
	created.ID = 1
	if err := db.SaveTrustedHostKey(ctx, created.ID, "SHA256:test-host-key"); err != nil {
		t.Fatal(err)
	}

	updated, err := db.UpdateServer(ctx, models.Server{
		ID: created.ID, Name: "staging", Host: "stage.example.com", Port: 2200, Username: "deploy",
		Tunnel: &models.Tunnel{LocalPort: 5440, DestinationHost: "db.internal", DestinationPort: 5432},
	})
	if err != nil {
		t.Fatal(err)
	}
	wantUpdated := models.Server{
		ID: created.ID, Name: "staging", Host: "stage.example.com", Port: 2200, Username: "deploy",
		Tunnel: &models.Tunnel{LocalPort: 5440, DestinationHost: "db.internal", DestinationPort: 5432},
	}
	if !reflect.DeepEqual(updated, wantUpdated) {
		t.Fatalf("UpdateServer() = %#v, want %#v", updated, wantUpdated)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	db, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	fingerprint, err := db.GetTrustedHostKey(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fingerprint != "SHA256:test-host-key" {
		t.Fatalf("GetTrustedHostKey() = %q, want persisted fingerprint", fingerprint)
	}
	servers, err = db.ListServers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(servers, []models.Server{wantUpdated}) {
		t.Fatalf("ListServers() after reopen = %#v, want %#v", servers, []models.Server{wantUpdated})
	}
	withoutTunnel := wantUpdated
	withoutTunnel.Tunnel = nil
	if _, err := db.UpdateServer(ctx, withoutTunnel); err != nil {
		t.Fatal(err)
	}
	servers, err = db.ListServers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(servers, []models.Server{withoutTunnel}) {
		t.Fatalf("ListServers() after disabling tunnel = %#v, want %#v", servers, []models.Server{withoutTunnel})
	}

	if err := db.DeleteServer(ctx, created.ID); err != nil {
		t.Fatal(err)
	}
	fingerprint, err = db.GetTrustedHostKey(ctx, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fingerprint != "" {
		t.Fatalf("fingerprint after profile deletion = %q, want empty", fingerprint)
	}
	servers, err = db.ListServers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 0 {
		t.Fatalf("list after delete has %d profiles, want 0", len(servers))
	}
}

func TestUpdateAndDeleteMissingProfile(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "servers.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.UpdateServer(context.Background(), models.Server{ID: 99, Name: "x", Host: "x", Port: 22, Username: "x"}); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("UpdateServer() error = %v, want ErrNotFound", err)
	}
	if err := db.DeleteServer(context.Background(), 99); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("DeleteServer() error = %v, want ErrNotFound", err)
	}
}

func TestOpenMigratesLegacyServerTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "servers.db")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.Exec(`CREATE TABLE servers (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		host TEXT NOT NULL,
		port INTEGER NOT NULL,
		username TEXT NOT NULL
	)`); err != nil {
		legacy.Close()
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.CreateServer(context.Background(), models.Server{
		Name: "legacy", Host: "legacy.example.com", Port: 22, Username: "root",
		Tunnel: &models.Tunnel{LocalPort: 8080, DestinationHost: "localhost", DestinationPort: 80},
	})
	if err != nil {
		t.Fatal(err)
	}
	servers, err := db.ListServers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 1 || servers[0].Tunnel == nil || servers[0].Tunnel.DestinationPort != 80 {
		t.Fatalf("ListServers() after migration = %#v, want saved tunnel", servers)
	}
}
