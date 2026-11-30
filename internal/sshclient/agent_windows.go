//go:build windows

package sshclient

import (
	"os"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

func LoadAgentAuthMethod() (ssh.AuthMethod, func() error, error) {
	pipePath := os.Getenv("SSH_AUTH_SOCK")
	if pipePath == "" {
		pipePath = `\\.\pipe\openssh-ssh-agent`
	}

	timeout := 3 * time.Second
	conn, err := winio.DialPipe(pipePath, &timeout)
	if err != nil {
		return nil, nil, err
	}

	agentClient := agent.NewClient(conn)
	return ssh.PublicKeysCallback(agentClient.Signers), conn.Close, nil
}
