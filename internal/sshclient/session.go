package sshclient

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// ExecResult holds the captured output and status of a remote SSH command.
type ExecResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
	Duration time.Duration
}

// CombinedOutput returns trimmed stdout and stderr joined cleanly.
func (r ExecResult) CombinedOutput() string {
	out := strings.TrimRight(r.Stdout, "\r\n")
	errOut := strings.TrimRight(r.Stderr, "\r\n")
	switch {
	case out != "" && errOut != "":
		return out + "\n" + errOut
	case out != "":
		return out
	default:
		return errOut
	}
}

// Run executes a single command on the remote host and captures its stdout, stderr,
// and exit code. Transport or context errors are returned via error; non-zero remote
// exit codes are reported via ExecResult.ExitCode.
func (c *Client) Run(ctx context.Context, command string) (ExecResult, error) {
	start := time.Now()
	session, err := c.raw.NewSession()
	if err != nil {
		return ExecResult{}, fmt.Errorf("open SSH session: %w", err)
	}
	defer func() {
		_ = session.Close()
	}()

	var stdoutBuf, stderrBuf bytes.Buffer
	session.Stdout = &stdoutBuf
	session.Stderr = &stderrBuf

	if err := session.Start(command); err != nil {
		return ExecResult{}, fmt.Errorf("start remote command: %w", err)
	}

	done := make(chan struct{})
	defer close(done)

	go func() {
		select {
		case <-ctx.Done():
			_ = session.Signal(ssh.SIGTERM)
			_ = session.Close()
		case <-done:
		}
	}()

	waitErr := session.Wait()
	res := ExecResult{
		Stdout:   stdoutBuf.String(),
		Stderr:   stderrBuf.String(),
		Duration: time.Since(start),
	}

	if ctx.Err() != nil {
		res.ExitCode = -1
		return res, ctx.Err()
	}

	if waitErr != nil {
		var exitErr *ssh.ExitError
		if errors.As(waitErr, &exitErr) {
			res.ExitCode = exitErr.ExitStatus()
			return res, nil
		}
		var exitMissing *ssh.ExitMissingError
		if errors.As(waitErr, &exitMissing) {
			res.ExitCode = -1
			return res, fmt.Errorf("remote session closed without exit status: %w", waitErr)
		}
		res.ExitCode = -1
		return res, fmt.Errorf("wait remote command: %w", waitErr)
	}

	return res, nil
}

// Stream runs a long-lived remote command (such as `docker compose logs -f`) and
// invokes onLine for every line emitted to stdout or stderr until the command exits
// or ctx is canceled.
func (c *Client) Stream(ctx context.Context, command string, onLine func(string)) error {
	session, err := c.raw.NewSession()
	if err != nil {
		return fmt.Errorf("open SSH stream session: %w", err)
	}
	defer func() {
		_ = session.Close()
	}()

	stdoutPipe, err := session.StdoutPipe()
	if err != nil {
		return fmt.Errorf("stdout pipe: %w", err)
	}
	stderrPipe, err := session.StderrPipe()
	if err != nil {
		return fmt.Errorf("stderr pipe: %w", err)
	}

	if err := session.Start(command); err != nil {
		return fmt.Errorf("start stream command: %w", err)
	}

	done := make(chan struct{})
	defer close(done)

	go func() {
		select {
		case <-ctx.Done():
			_ = session.Signal(ssh.SIGTERM)
			_ = session.Close()
		case <-done:
		}
	}()

	var mu sync.Mutex
	emit := func(line string) {
		mu.Lock()
		defer mu.Unlock()
		onLine(line)
	}

	readPipe := func(r io.Reader) {
		scanner := bufio.NewScanner(r)
		// Allow long JSON or stack-trace log lines (up to 1 MB).
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			if ctx.Err() != nil {
				return
			}
			emit(scanner.Text())
		}
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		readPipe(stdoutPipe)
	}()
	go func() {
		defer wg.Done()
		readPipe(stderrPipe)
	}()

	wg.Wait()
	waitErr := session.Wait()

	if ctx.Err() != nil {
		return ctx.Err()
	}
	if waitErr != nil {
		var exitErr *ssh.ExitError
		if errors.As(waitErr, &exitErr) {
			return nil
		}
		if errors.Is(waitErr, io.EOF) {
			return nil
		}
		return waitErr
	}
	return nil
}
