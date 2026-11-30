package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestServerProfileAddress(t *testing.T) {
	tests := []struct {
		host string
		want string
	}{
		{"203.0.113.10", "203.0.113.10:22"},
		{"203.0.113.10:2222", "203.0.113.10:2222"},
		{"vps.example.com", "vps.example.com:22"},
		{"vps.example.com:2200", "vps.example.com:2200"},
		{"", ""},
	}
	for _, tt := range tests {
		p := ServerProfile{Host: tt.host}
		if got := p.Address(); got != tt.want {
			t.Errorf("Address(%q) = %q, want %q", tt.host, got, tt.want)
		}
	}
}

func TestSaveLoadAndLegacyMigration(t *testing.T) {
	tmpDir := t.TempDir()

	// 1. Test legacy single-server config migration.
	legacyPath := filepath.Join(tmpDir, "legacy.yaml")
	legacyYAML := "server_ip: 10.0.0.5:22\nserver_username: ubuntu\nname_private_key: id_ed25519\n"
	if err := os.WriteFile(legacyPath, []byte(legacyYAML), 0o600); err != nil {
		t.Fatalf("write legacy config: %v", err)
	}

	cfg, _, err := Load(legacyPath)
	if err != nil {
		t.Fatalf("Load legacy config: %v", err)
	}
	if len(cfg.Servers) != 1 {
		t.Fatalf("expected 1 migrated server, got %d", len(cfg.Servers))
	}
	if cfg.Servers[0].Host != "10.0.0.5:22" || cfg.Servers[0].User != "ubuntu" || cfg.Servers[0].PrivateKey != "id_ed25519" {
		t.Fatalf("unexpected migrated server: %+v", cfg.Servers[0])
	}

	// 2. Test Upsert, Save, Load, Delete cycle.
	cfgPath := filepath.Join(tmpDir, "sub", "config.yaml")
	c := &Config{}
	c.UpsertServer("", ServerProfile{
		Name:       "prod",
		Host:       "203.0.113.10",
		User:       "deploy",
		PrivateKey: "prod_key",
		ProjectDir: "~/apps/api/deploy",
	})
	c.UpsertServer("", ServerProfile{
		Name:       "staging",
		Host:       "203.0.113.20:2222",
		User:       "ubuntu",
		ProjectDir: "/srv/staging",
	})

	if err := Save(cfgPath, c); err != nil {
		t.Fatalf("Save config: %v", err)
	}

	loaded, _, err := Load(cfgPath)
	if err != nil {
		t.Fatalf("Load saved config: %v", err)
	}
	if len(loaded.Servers) != 2 {
		t.Fatalf("expected 2 servers, got %d", len(loaded.Servers))
	}
	if loaded.DefaultServer != "prod" {
		t.Fatalf("expected default_server=prod, got %q", loaded.DefaultServer)
	}

	if !loaded.DeleteServer("prod") {
		t.Fatalf("expected DeleteServer to return true")
	}
	if loaded.DefaultServer != "staging" {
		t.Fatalf("expected default_server to fall back to staging, got %q", loaded.DefaultServer)
	}
}

func TestLoadMissingFileReturnsEmptyConfig(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist.yaml")
	cfg, path, err := Load(missing)
	if err != nil {
		t.Fatalf("Load missing file returned error: %v", err)
	}
	if path != missing {
		t.Fatalf("expected path %q, got %q", missing, path)
	}
	if len(cfg.Servers) != 0 {
		t.Fatalf("expected empty servers slice, got %d", len(cfg.Servers))
	}
}
