package worktree_test

import (
	"strings"
	"testing"

	"github.com/dlvhdr/gh-dash/v4/internal/worktree"
)

func TestBuildOpenScript_TerminalEditor_Splits(t *testing.T) {
	cfg := worktree.PaneConfig{
		SessionDir:  "/store/feat-foo",
		RepoPaths:   []string{"/repos/dcg-core"},
		SessionName: "feat/foo",
		IDE:         "nvim",
	}
	script := worktree.BuildOpenScript(cfg)
	if !strings.Contains(script, "iTerm2") {
		t.Error("expected iTerm2 in script")
	}
	if !strings.Contains(script, "is hotkey window") {
		t.Error("expected hotkey window detection")
	}
	if !strings.Contains(script, "split vertically") {
		t.Error("expected split for terminal editor")
	}
	if !strings.Contains(script, "nvim .") {
		t.Error("expected nvim command")
	}
}

func TestBuildOpenScript_MultiRepo_AddsFlag(t *testing.T) {
	cfg := worktree.PaneConfig{
		SessionDir: "/store/feat-foo",
		RepoPaths:  []string{"/repos/dcg-core", "/repos/dcg-ui"},
		IDE:        "nvim",
	}
	if !strings.Contains(worktree.BuildOpenScript(cfg), "--add-dir") {
		t.Error("expected --add-dir for second repo")
	}
}

func TestBuildOpenScript_GUIEditor_NoSplit(t *testing.T) {
	cfg := worktree.PaneConfig{
		SessionDir: "/store/feat-foo",
		RepoPaths:  []string{"/repos/dcg-core"},
		IDE:        "cursor",
	}
	if strings.Contains(worktree.BuildOpenScript(cfg), "split vertically") {
		t.Error("GUI editor must not split terminal pane")
	}
}

func TestBuildOpenScript_ContainsSessionDir(t *testing.T) {
	cfg := worktree.PaneConfig{
		SessionDir: "/store/my-session",
		RepoPaths:  []string{"/repos/dcg-core"},
		IDE:        "nvim",
	}
	script := worktree.BuildOpenScript(cfg)
	if !strings.Contains(script, "/store/my-session") {
		t.Error("expected session dir in script for tab detection")
	}
}
