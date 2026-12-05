package sshclient

import (
	"context"
	"crypto/subtle"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"gabuterm/internal/models"
	"golang.org/x/crypto/ssh"
)

type InteractiveConnection interface {
	io.Reader
	Write([]byte) (int, error)
	// Resize queues a remote PTY resize without waiting for network I/O.
	Resize(width, height int) error
	Close() error
}

type Connector interface {
	Connect(context.Context, models.Server, string, string, int, int) (InteractiveConnection, error)
}

type Client struct{}

type UnknownHostKeyError struct {
	Fingerprint string
}

func (e *UnknownHostKeyError) Error() string {
	return "server host key is not trusted"
}

type ChangedHostKeyError struct {
	Trusted  string
	Observed string
}

func (e *ChangedHostKeyError) Error() string {
	return fmt.Sprintf("server host key changed (trusted %s, received %s)", e.Trusted, e.Observed)
}

func (Client) Connect(ctx context.Context, server models.Server, password, trustedFingerprint string, width, height int) (InteractiveConnection, error) {
	address := net.JoinHostPort(server.Host, strconv.Itoa(server.Port))
	raw, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", address, err)
	}

	var hostKeyErr error
	config := &ssh.ClientConfig{
		User:    server.Username,
		Auth:    []ssh.AuthMethod{ssh.Password(password)},
		Timeout: 10 * time.Second,
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			fingerprint := ssh.FingerprintSHA256(key)
			hostKeyErr = verifyFingerprint(trustedFingerprint, fingerprint)
			return hostKeyErr
		},
	}

	if err := raw.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		raw.Close()
		return nil, fmt.Errorf("prepare SSH handshake: %w", err)
	}
	handshakeDone := make(chan struct{})
	watcherDone := make(chan struct{})
	go func() {
		defer close(watcherDone)
		select {
		case <-ctx.Done():
			raw.Close()
		case <-handshakeDone:
		}
	}()
	conn, channels, requests, err := ssh.NewClientConn(raw, address, config)
	close(handshakeDone)
	<-watcherDone
	if err != nil {
		raw.Close()
		if hostKeyErr != nil {
			return nil, hostKeyErr
		}
		return nil, fmt.Errorf("SSH handshake or authentication failed: %w", err)
	}
	if err := raw.SetDeadline(time.Time{}); err != nil {
		conn.Close()
		return nil, fmt.Errorf("finish SSH handshake: %w", err)
	}

	connection := &connection{client: ssh.NewClient(conn, channels, requests)}
	if server.Tunnel != nil {
		if err := connection.startForward(server.Tunnel); err != nil {
			connection.Close()
			return nil, err
		}
	}
	setupDone := make(chan struct{})
	setupWatcherDone := make(chan struct{})
	go func() {
		defer close(setupWatcherDone)
		select {
		case <-ctx.Done():
			connection.client.Close()
		case <-setupDone:
		}
	}()
	setupErr := connection.startInteractive(width, height)
	close(setupDone)
	<-setupWatcherDone
	if setupErr != nil {
		connection.Close()
		return nil, setupErr
	}
	if err := ctx.Err(); err != nil {
		connection.Close()
		return nil, err
	}
	return connection, nil
}

func verifyFingerprint(trusted, observed string) error {
	if trusted == "" {
		return &UnknownHostKeyError{Fingerprint: observed}
	}
	if subtle.ConstantTimeCompare([]byte(trusted), []byte(observed)) != 1 {
		return &ChangedHostKeyError{Trusted: trusted, Observed: observed}
	}
	return nil
}

type connection struct {
	client     *ssh.Client
	session    *ssh.Session
	input      io.WriteCloser
	output     *io.PipeReader
	outputPipe *io.PipeWriter
	inputQueue chan []byte
	resize     chan terminalSize
	sessionEnd chan struct{}
	stateMu    sync.RWMutex
	closed     bool
	ended      bool
	listener   net.Listener
	acceptDone chan struct{}
	forwardWG  sync.WaitGroup
	closeOnce  sync.Once
	closeErr   error
}

type terminalSize struct {
	width  int
	height int
}

func (c *connection) startInteractive(width, height int) error {
	if width < 1 {
		width = 80
	}
	if height < 1 {
		height = 24
	}
	session, err := c.client.NewSession()
	if err != nil {
		return fmt.Errorf("open SSH session: %w", err)
	}
	c.session = session
	input, err := session.StdinPipe()
	if err != nil {
		return fmt.Errorf("open SSH input: %w", err)
	}
	c.input = input
	c.output, c.outputPipe = io.Pipe()
	session.Stdout = c.outputPipe
	session.Stderr = c.outputPipe
	if err := session.RequestPty("xterm-256color", height, width, ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}); err != nil {
		return fmt.Errorf("request remote PTY: %w", err)
	}
	if err := session.Shell(); err != nil {
		return fmt.Errorf("start remote shell: %w", err)
	}
	c.inputQueue = make(chan []byte, 128)
	c.resize = make(chan terminalSize, 1)
	c.sessionEnd = make(chan struct{})
	go c.writeInputLoop()
	go c.resizeLoop()
	go func() {
		err := session.Wait()
		if err != nil {
			c.outputPipe.CloseWithError(err)
		} else {
			c.outputPipe.Close()
		}
		c.stateMu.Lock()
		c.ended = true
		c.stateMu.Unlock()
		close(c.sessionEnd)
	}()
	return nil
}

func (c *connection) Write(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	copyOfData := append([]byte(nil), data...)
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	if c.closed || c.ended {
		return 0, io.ErrClosedPipe
	}
	select {
	case c.inputQueue <- copyOfData:
		return len(data), nil
	default:
		return 0, fmt.Errorf("SSH input queue is full")
	}
}

func (c *connection) Read(data []byte) (int, error) {
	if c.output == nil {
		return 0, io.ErrClosedPipe
	}
	return c.output.Read(data)
}

func (c *connection) Resize(width, height int) error {
	if width < 1 || height < 1 {
		return fmt.Errorf("terminal dimensions must be positive")
	}
	c.stateMu.RLock()
	defer c.stateMu.RUnlock()
	if c.closed || c.ended {
		return io.ErrClosedPipe
	}
	size := terminalSize{width: width, height: height}
	select {
	case c.resize <- size:
	default:
		select {
		case <-c.resize:
		default:
		}
		select {
		case c.resize <- size:
		default:
		}
	}
	return nil
}

func (c *connection) writeInputLoop() {
	for {
		select {
		case <-c.sessionEnd:
			return
		case data := <-c.inputQueue:
			if _, err := c.input.Write(data); err != nil {
				return
			}
		}
	}
}

func (c *connection) resizeLoop() {
	for {
		select {
		case <-c.sessionEnd:
			return
		case size := <-c.resize:
			if err := c.session.WindowChange(size.height, size.width); err != nil {
				return
			}
		}
	}
}

func (c *connection) startForward(tunnel *models.Tunnel) error {
	if tunnel.LocalPort < 1 || tunnel.LocalPort > 65535 || tunnel.DestinationPort < 1 || tunnel.DestinationPort > 65535 || strings.TrimSpace(tunnel.DestinationHost) == "" {
		return fmt.Errorf("invalid local tunnel settings")
	}
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(tunnel.LocalPort)))
	if err != nil {
		return fmt.Errorf("listen on local tunnel port %d: %w", tunnel.LocalPort, err)
	}
	c.listener = listener
	c.acceptDone = make(chan struct{})
	go c.acceptForwardConnections(tunnel)
	return nil
}

func (c *connection) acceptForwardConnections(tunnel *models.Tunnel) {
	defer close(c.acceptDone)
	for {
		local, err := c.listener.Accept()
		if err != nil {
			return
		}
		c.forwardWG.Add(1)
		go c.forwardConnection(local, tunnel)
	}
}

func (c *connection) forwardConnection(local net.Conn, tunnel *models.Tunnel) {
	defer c.forwardWG.Done()
	remoteAddress := net.JoinHostPort(tunnel.DestinationHost, strconv.Itoa(tunnel.DestinationPort))
	remote, err := c.client.Dial("tcp", remoteAddress)
	if err != nil {
		local.Close()
		return
	}

	copyDone := make(chan struct{}, 2)
	go func() {
		io.Copy(remote, local)
		if closeWriter, ok := remote.(interface{ CloseWrite() error }); ok {
			closeWriter.CloseWrite()
		}
		copyDone <- struct{}{}
	}()
	go func() {
		io.Copy(local, remote)
		local.Close()
		copyDone <- struct{}{}
	}()
	<-copyDone
	local.Close()
	remote.Close()
	<-copyDone
}

func (c *connection) Close() error {
	c.closeOnce.Do(func() {
		c.stateMu.Lock()
		c.closed = true
		c.stateMu.Unlock()
		if c.session != nil {
			c.session.Close()
		}
		if c.input != nil {
			c.input.Close()
		}
		if c.output != nil {
			c.output.Close()
		}
		if c.outputPipe != nil {
			c.outputPipe.Close()
		}
		if c.listener != nil {
			c.listener.Close()
			<-c.acceptDone
		}
		if c.client != nil {
			c.closeErr = c.client.Close()
		}
		if c.sessionEnd != nil {
			<-c.sessionEnd
		}
		c.forwardWG.Wait()
	})
	return c.closeErr
}
