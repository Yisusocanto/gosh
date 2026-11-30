//go:build !windows

package sshclient

import (
	"fmt"
	"net"
	"os"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

func LoadAgentAuthMethod() (ssh.AuthMethod, func() error, error) {
	socketPath := os.Getenv("SSH_AUTH_SOCK")
	if socketPath == "" {
		return nil, nil, fmt.Errorf("SSH_AUTH_SOCK not defined")
	}

	conn, err := net.Dial("unix", socketPath)
	if err != nil {
		return nil, nil, err
	}

	agentClient := agent.NewClient(conn)
	agentMethod := ssh.PublicKeysCallback(agentClient.Signers)
	return agentMethod, conn.Close, nil
}
