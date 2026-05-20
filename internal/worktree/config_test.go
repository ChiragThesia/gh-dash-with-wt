package worktree_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/dlvhdr/gh-dash/v4/internal/worktree"
)

func TestExpandTilde(t *testing.T) {
	home, _ := os.UserHomeDir()
	cases := []struct{ in, want string }{
		{"~/foo/bar", filepath.Join(home, "foo/bar")},
		{"~", home},
		{"/abs/path", "/abs/path"},
		{"relative", "relative"},
	}
	for _, c := range cases {
		got := worktree.ExpandTilde(c.in)
		if got != c.want {
			t.Errorf("ExpandTilde(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// ---- LoadWtConfig ----

// writeWtConfig writes a config.json into a temp ~/.wt-like dir and returns
// the path so we can override HOME for the duration of the test.
func writeWtConfig(t *testing.T, data interface{}) string {
	t.Helper()
	home := t.TempDir()
	wtDir := filepath.Join(home, ".wt")
	os.MkdirAll(wtDir, 0o755) //nolint:errcheck
	b, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(wtDir, "config.json"), b, 0o644) //nolint:errcheck
	return home
}

func withHome(t *testing.T, home string) {
	t.Helper()
	orig := os.Getenv("HOME")
	os.Setenv("HOME", home) //nolint:errcheck
	t.Cleanup(func() { os.Setenv("HOME", orig) }) //nolint:errcheck
}

func TestLoadWtConfig_ValidFile(t *testing.T) {
	payload := map[string]interface{}{
		"store": "~/Desktop/store",
		"repos": map[string]string{"dcg-core": "~/Desktop/dcg/dcg-core"},
		"ide":   "nvim",
	}
	home := writeWtConfig(t, payload)
	withHome(t, home)

	cfg, err := worktree.LoadWtConfig()
	if err != nil {
		t.Fatalf("LoadWtConfig: %v", err)
	}
	if cfg.IDE != "nvim" {
		t.Errorf("IDE = %q, want nvim", cfg.IDE)
	}
	if _, ok := cfg.Repos["dcg-core"]; !ok {
		t.Error("expected dcg-core in Repos")
	}
}

func TestLoadWtConfig_TildeExpanded(t *testing.T) {
	home := t.TempDir()
	payload := map[string]interface{}{
		"store": "~/my-store",
		"repos": map[string]string{"r": "~/repos/r"},
	}
	wtDir := filepath.Join(home, ".wt")
	os.MkdirAll(wtDir, 0o755) //nolint:errcheck
	b, _ := json.Marshal(payload)
	os.WriteFile(filepath.Join(wtDir, "config.json"), b, 0o644) //nolint:errcheck
	withHome(t, home)

	cfg, err := worktree.LoadWtConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Store == "~/my-store" {
		t.Error("Store tilde was not expanded")
	}
	if cfg.Repos["r"] == "~/repos/r" {
		t.Error("Repos tilde was not expanded")
	}
}

func TestLoadWtConfig_MissingFile(t *testing.T) {
	home := t.TempDir() // no .wt/config.json inside
	withHome(t, home)
	_, err := worktree.LoadWtConfig()
	if err == nil {
		t.Error("expected error for missing config file")
	}
}

func TestLoadWtConfig_InvalidJSON(t *testing.T) {
	home := t.TempDir()
	wtDir := filepath.Join(home, ".wt")
	os.MkdirAll(wtDir, 0o755)                                                  //nolint:errcheck
	os.WriteFile(filepath.Join(wtDir, "config.json"), []byte("{bad"), 0o644)   //nolint:errcheck
	withHome(t, home)
	_, err := worktree.LoadWtConfig()
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestDefaultStore(t *testing.T) {
	home, _ := os.UserHomeDir()
	want := filepath.Join(home, ".wt")
	if got := worktree.DefaultStore(); got != want {
		t.Errorf("DefaultStore() = %q, want %q", got, want)
	}
}
