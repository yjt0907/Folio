package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Config holds user preferences stored locally in the Folio data directory.
type Config struct {
	Theme           string `json:"theme"`
	IconMode        string `json:"icon_mode"`         // "unicode" (default, zero-glitch) or "nerd"
	ShowHidden      bool   `json:"show_hidden"`       // show dotfiles and hidden files
	SortBy          string `json:"sort_by"`           // "name", "modified", "size", "type"
	SortAsc         bool   `json:"sort_asc"`          // ascending sort order
	SSHHostAlias    string `json:"ssh_host_alias"`    // optional SSH host alias for scp command helper
	SyncCwdOnQuit   bool   `json:"sync_cwd_on_quit"`  // write final cwd when --cwd-file is provided
	PreviewMaxBytes int64  `json:"preview_max_bytes"` // upper bound for text preview reading
}

// Default returns a clean, privacy-safe default configuration.
func Default() Config {
	return Config{
		Theme:           "catppuccin",
		IconMode:        "unicode",
		ShowHidden:      false,
		SortBy:          "name",
		SortAsc:         true,
		SSHHostAlias:    "",
		SyncCwdOnQuit:   true,
		PreviewMaxBytes: 512 * 1024,
	}
}

// DataDir returns the directory for Folio config and SQLite database.
// Respects FOLIO_DATA_DIR if set.
func DataDir() (string, error) {
	if custom := os.Getenv("FOLIO_DATA_DIR"); custom != "" {
		return custom, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		home, herr := os.UserHomeDir()
		if herr != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "folio"), nil
}

// ConfigPath returns the full path to config.json inside the data directory.
func ConfigPath(dataDir string) string {
	return filepath.Join(dataDir, "config.json")
}

// DatabasePath returns the full path to folio.db inside the data directory.
func DatabasePath(dataDir string) string {
	return filepath.Join(dataDir, "folio.db")
}

// Load reads config.json from dataDir, falling back to defaults when missing or partial.
func Load(dataDir string) (Config, error) {
	cfg := Default()
	path := ConfigPath(dataDir)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Default(), err
	}
	cfg.normalize()
	return cfg, nil
}

// Save atomically writes config.json to dataDir.
func Save(dataDir string, cfg Config) error {
	cfg.normalize()
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dataDir, "config-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	_ = os.Chmod(tmpPath, 0o600)
	if err := os.Rename(tmpPath, ConfigPath(dataDir)); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func (c *Config) normalize() {
	if c.Theme == "" {
		c.Theme = "catppuccin"
	}
	if c.IconMode != "unicode" && c.IconMode != "nerd" {
		c.IconMode = "unicode"
	}
	switch c.SortBy {
	case "name", "modified", "size", "type":
	default:
		c.SortBy = "name"
	}
	if c.PreviewMaxBytes <= 0 {
		c.PreviewMaxBytes = 512 * 1024
	}
}

// IsSSHSession returns true when Folio appears to be running inside an SSH session.
func IsSSHSession() bool {
	return os.Getenv("SSH_CONNECTION") != "" ||
		os.Getenv("SSH_CLIENT") != "" ||
		os.Getenv("SSH_TTY") != ""
}
