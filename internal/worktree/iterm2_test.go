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

func TestBuildOpenScript_NoIDE_DefaultsToNvim(t *testing.T) {
	// Empty IDE defaults to nvim — a terminal editor — so the pane splits.
	cfg := worktree.PaneConfig{
		SessionDir: "/store/s",
		RepoPaths:  []string{"/repos/r"},
		IDE:        "",
	}
	script := worktree.BuildOpenScript(cfg)
	if !strings.Contains(script, "nvim .") {
		t.Error("empty IDE must default to nvim")
	}
	if !strings.Contains(script, "split vertically") {
		t.Error("nvim default must split the pane")
	}
	if !strings.Contains(script, "claude") {
		t.Error("expected claude cmd in pane block")
	}
}

func TestBuildOpenScript_CustomIdeCmd(t *testing.T) {
	cfg := worktree.PaneConfig{
		SessionDir: "/store/s",
		RepoPaths:  []string{"/repos/r"},
		IDE:        "custom",
		IdeCmd:     "zellij --layout dev",
	}
	script := worktree.BuildOpenScript(cfg)
	if !strings.Contains(script, "zellij --layout dev") {
		t.Error("expected custom ideCmd in script")
	}
	if !strings.Contains(script, "split vertically") {
		t.Error("custom terminal IDE must split")
	}
}

func TestBuildOpenScript_ZedGUI_NoSplit(t *testing.T) {
	cfg := worktree.PaneConfig{
		SessionDir: "/store/s",
		RepoPaths:  []string{"/repos/r"},
		IDE:        "zed",
	}
	script := worktree.BuildOpenScript(cfg)
	if strings.Contains(script, "split vertically") {
		t.Error("GUI editor (zed) must not split terminal pane")
	}
}

func TestBuildOpenScript_VSCodeGUI_NoSplit(t *testing.T) {
	cfg := worktree.PaneConfig{
		SessionDir: "/store/s",
		RepoPaths:  []string{"/repos/r"},
		IDE:        "vscode",
	}
	script := worktree.BuildOpenScript(cfg)
	if strings.Contains(script, "split vertically") {
		t.Error("GUI editor (vscode) must not split terminal pane")
	}
}

func TestBuildOpenScript_SingleRepo_EditorUsesRepoDir(t *testing.T) {
	cfg := worktree.PaneConfig{
		SessionDir: "/store/s",
		RepoPaths:  []string{"/repos/only-repo"},
		IDE:        "nvim",
	}
	script := worktree.BuildOpenScript(cfg)
	// With a single repo the editor should cd into the repo dir, not the session dir.
	if !strings.Contains(script, "/repos/only-repo") {
		t.Error("single-repo editor must use repo dir")
	}
}

func TestBuildOpenScript_MultiRepo_EditorUsesSessionDir(t *testing.T) {
	cfg := worktree.PaneConfig{
		SessionDir: "/store/multi",
		RepoPaths:  []string{"/repos/r1", "/repos/r2"},
		IDE:        "nvim",
	}
	script := worktree.BuildOpenScript(cfg)
	// With multiple repos editor must land at session root.
	if !strings.Contains(script, "/store/multi") {
		t.Error("multi-repo editor must use session dir")
	}
}

func TestBuildOpenScript_SwitchesToExistingTab(t *testing.T) {
	cfg := worktree.PaneConfig{
		SessionDir: "/store/feat-switch",
		RepoPaths:  []string{"/repos/r"},
		IDE:        "nvim",
	}
	script := worktree.BuildOpenScript(cfg)
	// The script must detect an existing tab by path and close it before opening fresh.
	if !strings.Contains(script, "foundTab") {
		t.Error("script must check for existing tab before opening new one")
	}
	if !strings.Contains(script, "close current tab") {
		t.Error("script must close existing tab before reopening")
	}
}

func TestBuildOpenScript_HexEditor(t *testing.T) {
	cfg := worktree.PaneConfig{
		SessionDir: "/store/s",
		RepoPaths:  []string{"/repos/r"},
		IDE:        "hx",
	}
	script := worktree.BuildOpenScript(cfg)
	if !strings.Contains(script, "hx .") {
		t.Error("expected hx command")
	}
	if !strings.Contains(script, "split vertically") {
		t.Error("hx is terminal editor — must split")
	}
}
