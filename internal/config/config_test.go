package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()

	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load missing config failed: %v", err)
	}
	if cfg.Theme != "catppuccin" || cfg.IconMode != "unicode" || cfg.SortBy != "name" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	cfg.Theme = "nord"
	cfg.ShowHidden = true
	cfg.SSHHostAlias = "myhost"
	if err := Save(dir, cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	reloaded, err := Load(dir)
	if err != nil {
		t.Fatalf("Reload failed: %v", err)
	}
	if reloaded.Theme != "nord" || !reloaded.ShowHidden || reloaded.SSHHostAlias != "myhost" {
		t.Fatalf("reloaded mismatch: %+v", reloaded)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json")); err != nil {
		t.Fatalf("config.json not written: %v", err)
	}
}

func TestIsSSHSession(t *testing.T) {
	t.Setenv("SSH_CONNECTION", "")
	t.Setenv("SSH_CLIENT", "")
	t.Setenv("SSH_TTY", "")
	if IsSSHSession() {
		t.Fatal("expected false when SSH env vars are empty")
	}

	t.Setenv("SSH_CONNECTION", "10.0.0.1 51234 10.0.0.2 22")
	if !IsSSHSession() {
		t.Fatal("expected true when SSH_CONNECTION is set")
	}
}
