package services

import (
	"context"
	"errors"
	"io"
	"testing"

	"gabuterm/internal/models"
	"gabuterm/internal/sshclient"
)

type memoryHostKeys struct {
	values map[int64]string
}

func (m *memoryHostKeys) GetTrustedHostKey(_ context.Context, id int64) (string, error) {
	return m.values[id], nil
}

func (m *memoryHostKeys) SaveTrustedHostKey(_ context.Context, id int64, fingerprint string) error {
	if m.values == nil {
		m.values = make(map[int64]string)
	}
	m.values[id] = fingerprint
	return nil
}

type fakeSSHConnector struct {
	fingerprint string
	seen        []string
	connection  sshclient.InteractiveConnection
}

func (f *fakeSSHConnector) Connect(_ context.Context, _ models.Server, _ string, trusted string, _, _ int) (sshclient.InteractiveConnection, error) {
	f.seen = append(f.seen, trusted)
	if trusted == "" {
		return nil, &sshclient.UnknownHostKeyError{Fingerprint: f.fingerprint}
	}
	if trusted != f.fingerprint {
		return nil, &sshclient.ChangedHostKeyError{Trusted: trusted, Observed: f.fingerprint}
	}
	return f.connection, nil
}

type fakeInteractiveConnection struct{}

func (fakeInteractiveConnection) Read([]byte) (int, error)       { return 0, io.EOF }
func (fakeInteractiveConnection) Write(data []byte) (int, error) { return len(data), nil }
func (fakeInteractiveConnection) Resize(int, int) error          { return nil }
func (fakeInteractiveConnection) Close() error                   { return nil }

func TestConnectionServiceTrustsUnknownHostThenReconnects(t *testing.T) {
	const fingerprint = "SHA256:trusted-fingerprint"
	keys := &memoryHostKeys{values: make(map[int64]string)}
	connection := fakeInteractiveConnection{}
	connector := &fakeSSHConnector{fingerprint: fingerprint, connection: connection}
	service := NewConnectionService(keys, connector)
	server := models.Server{ID: 7, Host: "example.com", Port: 22, Username: "root"}

	_, err := service.Connect(context.Background(), server, "password", 80, 21)
	var unknown *sshclient.UnknownHostKeyError
	if !errors.As(err, &unknown) || unknown.Fingerprint != fingerprint {
		t.Fatalf("Connect() error = %v, want unknown fingerprint %q", err, fingerprint)
	}

	got, err := service.TrustAndConnect(context.Background(), server, "password", unknown.Fingerprint, 80, 21)
	if err != nil {
		t.Fatal(err)
	}
	if got != connection {
		t.Fatalf("TrustAndConnect() = %#v, want fake connection", got)
	}
	if keys.values[server.ID] != fingerprint {
		t.Fatalf("saved fingerprint = %q, want %q", keys.values[server.ID], fingerprint)
	}
	if len(connector.seen) != 2 || connector.seen[0] != "" || connector.seen[1] != fingerprint {
		t.Fatalf("trusted fingerprints passed to connector = %#v", connector.seen)
	}
}
