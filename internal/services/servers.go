package services

import (
	"context"
	"fmt"
	"strings"

	"gabuterm/internal/models"
	"gabuterm/internal/repository"
)

type ServerService struct {
	store repository.ServerStore
}

func NewServerService(store repository.ServerStore) *ServerService {
	return &ServerService{store: store}
}

func (s *ServerService) List(ctx context.Context) ([]models.Server, error) {
	return s.store.ListServers(ctx)
}

func (s *ServerService) Create(ctx context.Context, server models.Server) (models.Server, error) {
	server, err := normalizeServer(server)
	if err != nil {
		return models.Server{}, err
	}
	return s.store.CreateServer(ctx, server)
}

func (s *ServerService) Update(ctx context.Context, server models.Server) (models.Server, error) {
	if server.ID <= 0 {
		return models.Server{}, repository.ErrNotFound
	}
	server, err := normalizeServer(server)
	if err != nil {
		return models.Server{}, err
	}
	return s.store.UpdateServer(ctx, server)
}

func (s *ServerService) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return repository.ErrNotFound
	}
	return s.store.DeleteServer(ctx, id)
}

func normalizeServer(server models.Server) (models.Server, error) {
	server.Name = strings.TrimSpace(server.Name)
	server.Host = strings.TrimSpace(server.Host)
	server.Username = strings.TrimSpace(server.Username)

	if server.Name == "" {
		return models.Server{}, fmt.Errorf("name is required")
	}
	if server.Host == "" {
		return models.Server{}, fmt.Errorf("host is required")
	}
	if server.Username == "" {
		return models.Server{}, fmt.Errorf("username is required")
	}
	if server.Port == 0 {
		server.Port = 22
	}
	if server.Port < 1 || server.Port > 65535 {
		return models.Server{}, fmt.Errorf("port must be between 1 and 65535")
	}
	if server.Tunnel != nil {
		tunnel := *server.Tunnel
		tunnel.DestinationHost = strings.TrimSpace(tunnel.DestinationHost)
		if tunnel.LocalPort < 1 || tunnel.LocalPort > 65535 {
			return models.Server{}, fmt.Errorf("tunnel local port must be between 1 and 65535")
		}
		if tunnel.DestinationHost == "" {
			return models.Server{}, fmt.Errorf("tunnel destination host is required")
		}
		if tunnel.DestinationPort < 1 || tunnel.DestinationPort > 65535 {
			return models.Server{}, fmt.Errorf("tunnel destination port must be between 1 and 65535")
		}
		server.Tunnel = &tunnel
	}
	return server, nil
}
