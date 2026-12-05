package repository

import (
	"context"
	"errors"

	"gabuterm/internal/models"
)

var ErrNotFound = errors.New("server profile not found")

type ServerStore interface {
	ListServers(context.Context) ([]models.Server, error)
	CreateServer(context.Context, models.Server) (models.Server, error)
	UpdateServer(context.Context, models.Server) (models.Server, error)
	DeleteServer(context.Context, int64) error
}

type TrustedHostKeyStore interface {
	GetTrustedHostKey(context.Context, int64) (string, error)
	SaveTrustedHostKey(context.Context, int64, string) error
}
