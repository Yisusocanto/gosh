package sshclient

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Yisusocanto/gosh/internal/config"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// Client wraps an active SSH connection along with its lifecycle, keep-alive
// heartbeat, and agent cleanup resources.
type Client struct {
	raw          *ssh.Client
	profile      config.ServerProfile
	cancelKA     context.CancelFunc
	agentCleanup func()
	closeOnce    sync.Once
}

// Connect establishes a new SSH connection using the provided ServerProfile.
// Callers own the returned Client and must call Close() when finished.
func Connect(ctx context.Context, profile config.ServerProfile) (*Client, error) {
	if err := profile.Validate(); err != nil {
		return nil, err
	}

	hostKeyCallback, err := buildHostKeyCallback(profile.InsecureIgnoreHostKey)
	if err != nil {
		return nil, err
	}

	keyPath, err := profile.ResolvedKeyPath()
	if err != nil {
		return nil, err
	}

	methods, agentCleanup, authErr := buildAuthMethods(keyPath, "")
	if len(methods) == 0 {
		agentCleanup()
		if authErr != nil {
			return nil, fmt.Errorf("no valid SSH auth methods available (%w)", authErr)
		}
		return nil, errors.New("no valid SSH auth methods available (configure private_key or start ssh-agent)")
	}

	sshCfg := &ssh.ClientConfig{
		User:            profile.User,
		Timeout:         10 * time.Second,
		HostKeyCallback: hostKeyCallback,
		Auth:            methods,
	}

	addr := profile.Address()
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	netConn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		agentCleanup()
		return nil, fmt.Errorf("dial %s: %w", addr, err)
	}

	sshConn, chans, reqs, err := ssh.NewClientConn(netConn, addr, sshCfg)
	if err != nil {
		_ = netConn.Close()
		agentCleanup()
		return nil, formatHandshakeError(profile, err)
	}

	rawClient := ssh.NewClient(sshConn, chans, reqs)

	kaCtx, cancelKA := context.WithCancel(context.Background())
	c := &Client{
		raw:          rawClient,
		profile:      profile,
		cancelKA:     cancelKA,
		agentCleanup: agentCleanup,
	}

	go c.keepAlive(kaCtx)
	return c, nil
}

// Profile returns the ServerProfile used to establish this connection.
func (c *Client) Profile() config.ServerProfile {
	return c.profile
}

// Close terminates the keep-alive loop, closes the SSH connection, and releases
// any SSH agent resources. It is safe to call multiple times.
func (c *Client) Close() error {
	var closeErr error
	c.closeOnce.Do(func() {
		if c.cancelKA != nil {
			c.cancelKA()
		}
		if c.raw != nil {
			closeErr = c.raw.Close()
		}
		if c.agentCleanup != nil {
			c.agentCleanup()
		}
	})
	return closeErr
}

func (c *Client) keepAlive(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			_, _, err := c.raw.SendRequest("keepalive@openssh.com", true, nil)
			if err != nil {
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

func buildHostKeyCallback(insecure bool) (ssh.HostKeyCallback, error) {
	if insecure {
		return ssh.InsecureIgnoreHostKey(), nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("resolve user home dir: %w", err)
	}
	knownHostsPath := filepath.Join(home, ".ssh", "known_hosts")
	cb, err := knownhosts.New(knownHostsPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("~/.ssh/known_hosts not found — connect once with `ssh` or set insecure_ignore_host_key: true")
		}
		return nil, fmt.Errorf("load known_hosts: %w", err)
	}
	return cb, nil
}

func buildAuthMethods(keyPath, passphrase string) ([]ssh.AuthMethod, func(), error) {
	var methods []ssh.AuthMethod
	var lastErr error
	cleanup := func() {}

	if agentMethod, closeAgent, err := LoadAgentAuthMethod(); err == nil {
		methods = append(methods, agentMethod)
		cleanup = func() {
			_ = closeAgent()
		}
	} else {
		lastErr = err
	}

	if keyPath != "" {
		if keyMethod, err := loadPrivateKeyMethod(keyPath, passphrase); err == nil {
			methods = append(methods, keyMethod)
		} else {
			lastErr = fmt.Errorf("key %s: %w", keyPath, err)
		}
	}

	return methods, cleanup, lastErr
}

func loadPrivateKeyMethod(path, passphrase string) (ssh.AuthMethod, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var signer ssh.Signer
	if passphrase != "" {
		signer, err = ssh.ParsePrivateKeyWithPassphrase(raw, []byte(passphrase))
	} else {
		signer, err = ssh.ParsePrivateKey(raw)
	}
	if err != nil {
		return nil, err
	}

	return ssh.PublicKeys(signer), nil
}

func formatHandshakeError(profile config.ServerProfile, err error) error {
	var keyErr *knownhosts.KeyError
	if errors.As(err, &keyErr) {
		if len(keyErr.Want) == 0 {
			return fmt.Errorf("host %s is not in ~/.ssh/known_hosts — run `ssh %s@%s` once to trust it", profile.Host, profile.User, profile.Host)
		}
		return fmt.Errorf("host key mismatch for %s — check ~/.ssh/known_hosts", profile.Host)
	}
	return fmt.Errorf("SSH handshake with %s@%s failed: %w", profile.User, profile.Address(), err)
}
