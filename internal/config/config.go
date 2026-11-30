package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// ServerProfile represents a single VPS connection configuration and its
// default Docker Compose project location on the remote host.
type ServerProfile struct {
	Name                  string `yaml:"name"`
	Host                  string `yaml:"host"`
	User                  string `yaml:"user"`
	PrivateKey            string `yaml:"private_key,omitempty"`
	ProjectDir            string `yaml:"project_dir,omitempty"`
	ComposeFile           string `yaml:"compose_file,omitempty"`
	InsecureIgnoreHostKey bool   `yaml:"insecure_ignore_host_key,omitempty"`
}

// Config is the root configuration persisted to disk.
type Config struct {
	DefaultServer string          `yaml:"default_server,omitempty"`
	Servers       []ServerProfile `yaml:"servers"`

	// Legacy single-server fields kept for seamless migration from older configs.
	LegacyServerIP       string `yaml:"server_ip,omitempty"`
	LegacyServerUsername string `yaml:"server_username,omitempty"`
	LegacyNamePrivateKey string `yaml:"name_private_key,omitempty"`
	LegacyProjectDir     string `yaml:"project_dir,omitempty"`
}

// Address returns the host:port pair, defaulting to port 22 when no port is specified.
func (s ServerProfile) Address() string {
	host := strings.TrimSpace(s.Host)
	if host == "" {
		return ""
	}
	if _, _, err := net.SplitHostPort(host); err == nil {
		return host
	}
	// Bare IPv6 address without brackets or port.
	if strings.Count(host, ":") > 1 && !strings.HasPrefix(host, "[") {
		return net.JoinHostPort(host, "22")
	}
	return net.JoinHostPort(host, "22")
}

// ResolvedKeyPath expands PrivateKey into an absolute filesystem path.
// If PrivateKey is empty, it returns "" (signaling SSH-agent-only authentication).
// If PrivateKey is a bare filename (e.g. "id_ed25519"), it resolves under ~/.ssh/.
func (s ServerProfile) ResolvedKeyPath() (string, error) {
	key := strings.TrimSpace(s.PrivateKey)
	if key == "" {
		return "", nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}

	if key == "~" {
		return home, nil
	}
	if strings.HasPrefix(key, "~/") || strings.HasPrefix(key, `~\`) {
		return filepath.Join(home, key[2:]), nil
	}
	if filepath.IsAbs(key) {
		return key, nil
	}
	// If the user passed a relative path containing separators (e.g. "./id_ed25519"),
	// respect it directly; otherwise treat it as a key name inside ~/.ssh/.
	if strings.ContainsAny(key, `/\`) {
		return filepath.Abs(key)
	}
	return filepath.Join(home, ".ssh", key), nil
}

// EffectiveProjectDir returns the configured project directory or "~" if unset.
func (s ServerProfile) EffectiveProjectDir() string {
	dir := strings.TrimSpace(s.ProjectDir)
	if dir == "" {
		return "~"
	}
	return dir
}

// Validate verifies required fields on a ServerProfile.
func (s ServerProfile) Validate() error {
	if strings.TrimSpace(s.Name) == "" {
		return errors.New("profile name cannot be empty")
	}
	if strings.TrimSpace(s.Host) == "" {
		return errors.New("server host cannot be empty")
	}
	if strings.TrimSpace(s.User) == "" {
		return errors.New("SSH username cannot be empty")
	}
	return nil
}

// DefaultPath determines the configuration file path.
// It prefers the standard OS config directory (~/.config/gosh/config.yaml on Linux/macOS,
// %AppData%\gosh\config.yaml on Windows), while preserving backward compatibility if a
// legacy ~/gosh/config.yaml file already exists.
func DefaultPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err == nil && configDir != "" {
		stdPath := filepath.Join(configDir, "gosh", "config.yaml")
		if _, statErr := os.Stat(stdPath); statErr == nil {
			return stdPath, nil
		}
		// Check legacy ~/gosh/config.yaml before defaulting to standard path.
		if home, homeErr := os.UserHomeDir(); homeErr == nil {
			legacyPath := filepath.Join(home, "gosh", "config.yaml")
			if _, legacyErr := os.Stat(legacyPath); legacyErr == nil {
				return legacyPath, nil
			}
		}
		return stdPath, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("determine config path: %w", err)
	}
	return filepath.Join(home, ".config", "gosh", "config.yaml"), nil
}

// Load reads a Config from disk. If the file does not exist yet, it returns an empty
// Config without error so the TUI can guide the user through adding their first server.
func Load(path string) (*Config, string, error) {
	if strings.TrimSpace(path) == "" {
		var err error
		path, err = DefaultPath()
		if err != nil {
			return nil, "", err
		}
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Config{Servers: []ServerProfile{}}, path, nil
		}
		return nil, path, fmt.Errorf("read config %s: %w", path, err)
	}

	var cfg Config
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, path, fmt.Errorf("parse config %s: %w", path, err)
	}

	cfg.migrateLegacy()
	if cfg.Servers == nil {
		cfg.Servers = []ServerProfile{}
	}

	return &cfg, path, nil
}

// Save writes the configuration to disk in the clean multi-server YAML format.
func Save(path string, cfg *Config) error {
	if strings.TrimSpace(path) == "" {
		var err error
		path, err = DefaultPath()
		if err != nil {
			return err
		}
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("create config directory %s: %w", dir, err)
	}

	clean := Config{
		DefaultServer: cfg.DefaultServer,
		Servers:       cfg.Servers,
	}

	data, err := yaml.Marshal(&clean)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}

	header := "# gosh configuration - https://github.com/Yisusocanto/gosh\n"
	if err := os.WriteFile(path, append([]byte(header), data...), 0o600); err != nil {
		return fmt.Errorf("write config %s: %w", path, err)
	}
	return nil
}

// FindServer looks up a server profile by name (case-insensitive).
func (c *Config) FindServer(name string) (ServerProfile, bool) {
	needle := strings.ToLower(strings.TrimSpace(name))
	for _, s := range c.Servers {
		if strings.ToLower(s.Name) == needle {
			return s, true
		}
	}
	return ServerProfile{}, false
}

// UpsertServer inserts a new server profile or replaces an existing one.
// When prevName is non-empty, the profile matching prevName is updated in place.
func (c *Config) UpsertServer(prevName string, profile ServerProfile) {
	target := strings.ToLower(strings.TrimSpace(prevName))
	if target == "" {
		target = strings.ToLower(strings.TrimSpace(profile.Name))
	}

	for i, s := range c.Servers {
		if strings.ToLower(s.Name) == target {
			c.Servers[i] = profile
			if strings.EqualFold(c.DefaultServer, prevName) {
				c.DefaultServer = profile.Name
			}
			return
		}
	}

	c.Servers = append(c.Servers, profile)
	if c.DefaultServer == "" {
		c.DefaultServer = profile.Name
	}
}

// DeleteServer removes a server profile by name.
func (c *Config) DeleteServer(name string) bool {
	target := strings.ToLower(strings.TrimSpace(name))
	for i, s := range c.Servers {
		if strings.ToLower(s.Name) == target {
			c.Servers = append(c.Servers[:i], c.Servers[i+1:]...)
			if strings.EqualFold(c.DefaultServer, name) {
				if len(c.Servers) > 0 {
					c.DefaultServer = c.Servers[0].Name
				} else {
					c.DefaultServer = ""
				}
			}
			return true
		}
	}
	return false
}

func (c *Config) migrateLegacy() {
	if len(c.Servers) > 0 {
		return
	}
	if c.LegacyServerIP == "" && c.LegacyServerUsername == "" {
		return
	}

	profile := ServerProfile{
		Name:       "default",
		Host:       c.LegacyServerIP,
		User:       c.LegacyServerUsername,
		PrivateKey: c.LegacyNamePrivateKey,
		ProjectDir: c.LegacyProjectDir,
	}
	c.Servers = []ServerProfile{profile}
	if c.DefaultServer == "" {
		c.DefaultServer = profile.Name
	}
	c.LegacyServerIP = ""
	c.LegacyServerUsername = ""
	c.LegacyNamePrivateKey = ""
	c.LegacyProjectDir = ""
}
