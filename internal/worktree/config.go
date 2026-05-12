package worktree

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// WtConfig mirrors the ~/.wt/config.json schema used by the wt CLI.
type WtConfig struct {
	Store  string            `json:"store"`
	Repos  map[string]string `json:"repos"`
	IDE    string            `json:"ide"`
	IdeCmd string            `json:"ideCmd,omitempty"`
}

// ExpandTilde replaces a leading ~/ or lone ~ with the user home directory.
func ExpandTilde(path string) string {
	if path == "~" {
		home, _ := os.UserHomeDir()
		return home
	}
	if strings.HasPrefix(path, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, path[2:])
	}
	return path
}

// DefaultStore returns ~/.wt (the wt CLI default).
func DefaultStore() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".wt")
}

// LoadWtConfig reads ~/.wt/config.json and returns it with all paths expanded.
// Returns nil, err when the file does not exist or cannot be parsed.
func LoadWtConfig() (*WtConfig, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(home, ".wt", "config.json"))
	if err != nil {
		return nil, err
	}
	var cfg WtConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	cfg.Store = ExpandTilde(cfg.Store)
	for k, v := range cfg.Repos {
		cfg.Repos[k] = ExpandTilde(v)
	}
	return &cfg, nil
}
