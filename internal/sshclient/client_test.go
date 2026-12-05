package sshclient

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"testing"

	"golang.org/x/crypto/ssh"
)

func TestVerifyFingerprint(t *testing.T) {
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	publicKey, err := ssh.NewPublicKey(privateKey.Public())
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := ssh.FingerprintSHA256(publicKey)

	t.Run("unknown key requests trust", func(t *testing.T) {
		var unknown *UnknownHostKeyError
		if err := verifyFingerprint("", fingerprint); !errors.As(err, &unknown) || unknown.Fingerprint != fingerprint {
			t.Fatalf("verifyFingerprint() error = %v, want unknown key %q", err, fingerprint)
		}
	})
	t.Run("trusted key matches", func(t *testing.T) {
		if err := verifyFingerprint(fingerprint, fingerprint); err != nil {
			t.Fatalf("verifyFingerprint() error = %v, want nil", err)
		}
	})
	t.Run("changed key is rejected", func(t *testing.T) {
		var changed *ChangedHostKeyError
		if err := verifyFingerprint("SHA256:old", fingerprint); !errors.As(err, &changed) {
			t.Fatalf("verifyFingerprint() error = %v, want changed key", err)
		}
		if changed.Trusted != "SHA256:old" || changed.Observed != fingerprint {
			t.Fatalf("changed key details = %#v", changed)
		}
	})
}

func TestInteractiveInputQueueOwnsCopiedBytes(t *testing.T) {
	connection := &connection{
		inputQueue: make(chan []byte, 1),
		sessionEnd: make(chan struct{}),
	}
	input := []byte("hello")
	if n, err := connection.Write(input); err != nil || n != len(input) {
		t.Fatalf("Write() = %d, %v; want %d, nil", n, err, len(input))
	}
	input[0] = 'j'
	if got := string(<-connection.inputQueue); got != "hello" {
		t.Fatalf("queued SSH input = %q, want original bytes", got)
	}
}

func TestInteractiveInputQueueReportsFullAndClosed(t *testing.T) {
	connection := &connection{
		inputQueue: make(chan []byte, 1),
		sessionEnd: make(chan struct{}),
	}
	connection.inputQueue <- []byte("pending")
	if _, err := connection.Write([]byte("next")); err == nil {
		t.Fatal("Write() on a full queue returned no error")
	}
	<-connection.inputQueue
	connection.stateMu.Lock()
	connection.ended = true
	close(connection.sessionEnd)
	connection.stateMu.Unlock()
	if _, err := connection.Write([]byte("after close")); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("Write() after close = %v, want %v", err, io.ErrClosedPipe)
	}
}

func TestResizeQueueKeepsLatestDimensions(t *testing.T) {
	connection := &connection{
		resize:     make(chan terminalSize, 1),
		sessionEnd: make(chan struct{}),
	}
	if err := connection.Resize(80, 24); err != nil {
		t.Fatal(err)
	}
	if err := connection.Resize(120, 40); err != nil {
		t.Fatal(err)
	}
	if got := <-connection.resize; got != (terminalSize{width: 120, height: 40}) {
		t.Fatalf("queued PTY size = %#v, want 120x40", got)
	}
	if err := connection.Resize(0, 40); err == nil {
		t.Fatal("Resize() accepted a zero-width PTY")
	}
}

func TestCloseStopsFurtherInputAndResize(t *testing.T) {
	connection := &connection{inputQueue: make(chan []byte, 1)}
	if err := connection.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Write([]byte("after close")); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("Write() after Close() = %v, want %v", err, io.ErrClosedPipe)
	}
	if err := connection.Resize(80, 24); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("Resize() after Close() = %v, want %v", err, io.ErrClosedPipe)
	}
}
