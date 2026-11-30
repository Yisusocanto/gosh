package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"github.com/Yisusocanto/gosh/internal/config"
	"github.com/Yisusocanto/gosh/internal/tui"
)

// version can be overridden at build time via -ldflags "-X main.version=1.0.0".
var version = "1.0.0"

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "gosh: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		configPath   string
		serverName   string
		host         string
		user         string
		privateKey   string
		projectDir   string
		composeFile  string
		insecureHost bool
		showVersion  bool
	)

	flag.StringVar(&configPath, "config", "", "Path to gosh config YAML file")
	flag.StringVar(&serverName, "server", "", "Connect directly to a saved server profile by name")
	flag.StringVar(&serverName, "s", "", "Shorthand for --server")
	flag.StringVar(&host, "host", "", "Ad-hoc VPS host or IP[:port] (bypasses saved profiles)")
	flag.StringVar(&user, "user", "", "SSH username for ad-hoc --host connection")
	flag.StringVar(&privateKey, "key", "", "SSH private key filename (in ~/.ssh/) or path")
	flag.StringVar(&projectDir, "dir", "", "Remote Docker Compose project directory on the VPS")
	flag.StringVar(&composeFile, "compose-file", "", "Optional custom docker-compose filename")
	flag.BoolVar(&insecureHost, "insecure-host-key", false, "Skip ~/.ssh/known_hosts verification (not recommended for production)")
	flag.BoolVar(&showVersion, "version", false, "Print version and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "gosh v%s — Modern SSH & Docker Compose TUI for VPS management\n\n", version)
		fmt.Fprintf(os.Stderr, "Usage:\n  gosh [flags]\n\nExamples:\n")
		fmt.Fprintf(os.Stderr, "  gosh                                              Open server profile manager\n")
		fmt.Fprintf(os.Stderr, "  gosh -s production                                Connect directly to saved profile\n")
		fmt.Fprintf(os.Stderr, "  gosh --host 203.0.113.10 --user ubuntu --dir /srv/app  Ad-hoc connection\n\nFlags:\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if showVersion {
		fmt.Printf("gosh v%s\n", version)
		return nil
	}

	cfg, resolvedPath, err := config.Load(configPath)
	if err != nil {
		return err
	}

	var directProfile *config.ServerProfile
	persistProfile := true

	switch {
	case strings.TrimSpace(host) != "":
		p := config.ServerProfile{
			Name:                  "ad-hoc",
			Host:                  strings.TrimSpace(host),
			User:                  strings.TrimSpace(user),
			PrivateKey:            strings.TrimSpace(privateKey),
			ProjectDir:            strings.TrimSpace(projectDir),
			ComposeFile:           strings.TrimSpace(composeFile),
			InsecureIgnoreHostKey: insecureHost,
		}
		if err := p.Validate(); err != nil {
			return fmt.Errorf("invalid ad-hoc flags: %w (hint: pass --host and --user)", err)
		}
		directProfile = &p
		persistProfile = false

	case strings.TrimSpace(serverName) != "":
		p, ok := cfg.FindServer(serverName)
		if !ok {
			return fmt.Errorf("server profile %q not found in %s", serverName, resolvedPath)
		}
		if strings.TrimSpace(projectDir) != "" {
			p.ProjectDir = strings.TrimSpace(projectDir)
		}
		if strings.TrimSpace(composeFile) != "" {
			p.ComposeFile = strings.TrimSpace(composeFile)
		}
		if insecureHost {
			p.InsecureIgnoreHostKey = true
		}
		directProfile = &p
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	app := tui.New(tui.Options{
		Ctx:            ctx,
		Config:         cfg,
		ConfigPath:     resolvedPath,
		DirectProfile:  directProfile,
		PersistProfile: persistProfile,
		Version:        version,
	})
	defer app.Cleanup()

	program := tea.NewProgram(app)
	_, err = program.Run()
	return err
}
