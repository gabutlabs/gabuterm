package services

import (
	"context"

	"gabuterm/internal/models"
	"gabuterm/internal/repository"
	"gabuterm/internal/sshclient"
)

type ConnectionService struct {
	hostKeys  repository.TrustedHostKeyStore
	connector sshclient.Connector
}

func NewConnectionService(hostKeys repository.TrustedHostKeyStore, connector sshclient.Connector) *ConnectionService {
	return &ConnectionService{hostKeys: hostKeys, connector: connector}
}

func (s *ConnectionService) Connect(ctx context.Context, server models.Server, password string, width, height int) (sshclient.InteractiveConnection, error) {
	fingerprint, err := s.hostKeys.GetTrustedHostKey(ctx, server.ID)
	if err != nil {
		return nil, err
	}
	return s.connector.Connect(ctx, server, password, fingerprint, width, height)
}

func (s *ConnectionService) TrustAndConnect(ctx context.Context, server models.Server, password, fingerprint string, width, height int) (sshclient.InteractiveConnection, error) {
	if err := s.hostKeys.SaveTrustedHostKey(ctx, server.ID, fingerprint); err != nil {
		return nil, err
	}
	return s.connector.Connect(ctx, server, password, fingerprint, width, height)
}
