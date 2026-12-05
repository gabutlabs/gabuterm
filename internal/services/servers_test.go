package services

import (
	"context"
	"errors"
	"testing"

	"gabuterm/internal/models"
	"gabuterm/internal/repository"
)

type memoryServerStore struct {
	servers []models.Server
	nextID  int64
}

func (m *memoryServerStore) ListServers(context.Context) ([]models.Server, error) {
	return append([]models.Server(nil), m.servers...), nil
}

func (m *memoryServerStore) CreateServer(_ context.Context, server models.Server) (models.Server, error) {
	server.ID = m.nextID
	m.nextID++
	m.servers = append(m.servers, server)
	return server, nil
}

func (m *memoryServerStore) UpdateServer(_ context.Context, server models.Server) (models.Server, error) {
	for i := range m.servers {
		if m.servers[i].ID == server.ID {
			m.servers[i] = server
			return server, nil
		}
	}
	return models.Server{}, repository.ErrNotFound
}

func (m *memoryServerStore) DeleteServer(_ context.Context, id int64) error {
	for i := range m.servers {
		if m.servers[i].ID == id {
			m.servers = append(m.servers[:i], m.servers[i+1:]...)
			return nil
		}
	}
	return repository.ErrNotFound
}

func TestCreateNormalizesProfileAndDefaultsPort(t *testing.T) {
	store := &memoryServerStore{nextID: 1}
	service := NewServerService(store)

	got, err := service.Create(context.Background(), models.Server{
		Name: "  prod  ", Host: "  example.com ", Username: " root ",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := models.Server{ID: 1, Name: "prod", Host: "example.com", Port: 22, Username: "root"}
	if got != want {
		t.Fatalf("Create() = %#v, want %#v", got, want)
	}
}

func TestCreateKeepsCustomPort(t *testing.T) {
	store := &memoryServerStore{nextID: 1}
	got, err := NewServerService(store).Create(context.Background(), models.Server{
		Name: "staging", Host: "stage.example.com", Port: 2200, Username: "deploy",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Port != 2200 {
		t.Fatalf("Create() port = %d, want 2200", got.Port)
	}
}

func TestCreateKeepsTunnelSettings(t *testing.T) {
	store := &memoryServerStore{nextID: 1}
	got, err := NewServerService(store).Create(context.Background(), models.Server{
		Name: "db", Host: "bastion.example.com", Port: 22, Username: "deploy",
		Tunnel: &models.Tunnel{LocalPort: 5433, DestinationHost: " localhost ", DestinationPort: 5432},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := &models.Tunnel{LocalPort: 5433, DestinationHost: "localhost", DestinationPort: 5432}
	if got.Tunnel == nil || *got.Tunnel != *want {
		t.Fatalf("Create() tunnel = %#v, want %#v", got.Tunnel, want)
	}
}

func TestCreateRejectsInvalidTunnel(t *testing.T) {
	base := models.Server{Name: "server", Host: "host", Port: 22, Username: "user"}
	tests := []struct {
		name   string
		tunnel *models.Tunnel
	}{
		{name: "blank destination host", tunnel: &models.Tunnel{LocalPort: 5433, DestinationPort: 5432}},
		{name: "invalid local port", tunnel: &models.Tunnel{LocalPort: 65536, DestinationHost: "localhost", DestinationPort: 5432}},
		{name: "invalid destination port", tunnel: &models.Tunnel{LocalPort: 5433, DestinationHost: "localhost", DestinationPort: 0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &memoryServerStore{nextID: 1}
			server := base
			server.Tunnel = tt.tunnel
			if _, err := NewServerService(store).Create(context.Background(), server); err == nil {
				t.Fatal("Create() error = nil, want tunnel validation error")
			}
			if len(store.servers) != 0 {
				t.Fatalf("stored %d profiles after tunnel validation failure", len(store.servers))
			}
		})
	}
}

func TestUpdateRejectsInvalidTunnelWithoutChangingStoredProfile(t *testing.T) {
	original := models.Server{ID: 1, Name: "original", Host: "host", Port: 22, Username: "user"}
	store := &memoryServerStore{servers: []models.Server{original}, nextID: 2}
	invalid := original
	invalid.Tunnel = &models.Tunnel{LocalPort: 5433, DestinationHost: " ", DestinationPort: 5432}
	if _, err := NewServerService(store).Update(context.Background(), invalid); err == nil {
		t.Fatal("Update() error = nil, want tunnel validation error")
	}
	if store.servers[0] != original {
		t.Fatalf("stored profile changed after invalid tunnel update: %#v", store.servers[0])
	}
}

func TestCreateRejectsInvalidProfiles(t *testing.T) {
	tests := []struct {
		name   string
		server models.Server
	}{
		{name: "blank name", server: models.Server{Host: "host", Username: "user"}},
		{name: "blank host", server: models.Server{Name: "server", Username: "user"}},
		{name: "blank username", server: models.Server{Name: "server", Host: "host"}},
		{name: "port too low", server: models.Server{Name: "server", Host: "host", Username: "user", Port: -1}},
		{name: "port too high", server: models.Server{Name: "server", Host: "host", Username: "user", Port: 65536}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &memoryServerStore{nextID: 1}
			_, err := NewServerService(store).Create(context.Background(), tt.server)
			if err == nil {
				t.Fatal("Create() error = nil, want validation error")
			}
			if len(store.servers) != 0 {
				t.Fatalf("stored %d profiles after validation failure", len(store.servers))
			}

			store.servers = []models.Server{{ID: 1, Name: "original", Host: "original.example.com", Port: 22, Username: "original"}}
			_, err = NewServerService(store).Update(context.Background(), models.Server{
				ID: 1, Name: tt.server.Name, Host: tt.server.Host, Port: tt.server.Port, Username: tt.server.Username,
			})
			if err == nil {
				t.Fatal("Update() error = nil, want validation error")
			}
			if got := store.servers[0]; got.Name != "original" {
				t.Fatalf("stored profile changed after validation failure: %#v", got)
			}
		})
	}
}

func TestUpdateAndDeleteMissingProfile(t *testing.T) {
	service := NewServerService(&memoryServerStore{nextID: 1})
	if _, err := service.Update(context.Background(), models.Server{
		ID: 42, Name: "server", Host: "host", Username: "user",
	}); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("Update() error = %v, want ErrNotFound", err)
	}
	if err := service.Delete(context.Background(), 42); !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("Delete() error = %v, want ErrNotFound", err)
	}
}
