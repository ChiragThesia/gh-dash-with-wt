package worktree

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// PaneConfig describes how to lay out iTerm2 panes for a session.
type PaneConfig struct {
	SessionDir  string
	RepoPaths   []string
	SessionName string
	IDE         string
	IdeCmd      string
}

// IsITerm2 reports whether the process is running inside iTerm2.
func IsITerm2() bool {
	return os.Getenv("TERM_PROGRAM") == "iTerm.app"
}

var terminalEditors = map[string]bool{
	"nvim": true, "vim": true, "vi": true,
	"hx": true, "emacs": true, "nano": true, "micro": true,
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func appleScriptEsc(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `"`, `\"`)
}

func buildClaudeCmd(cfg PaneConfig) string {
	primary := cfg.SessionDir
	if len(cfg.RepoPaths) > 0 {
		primary = cfg.RepoPaths[0]
	}
	parts := []string{"claude"}
	for _, p := range cfg.RepoPaths[1:] {
		parts = append(parts, "--add-dir "+shellQuote(p))
	}
	return fmt.Sprintf("cd %s && %s", shellQuote(primary), strings.Join(parts, " "))
}

func buildEditorCmd(cfg PaneConfig) string {
	ide := cfg.IDE
	if ide == "" {
		ide = "nvim"
	}
	if !terminalEditors[ide] && ide != "custom" {
		return ""
	}
	dir := cfg.SessionDir
	if len(cfg.RepoPaths) == 1 {
		dir = cfg.RepoPaths[0]
	}
	if ide == "custom" && cfg.IdeCmd != "" {
		return fmt.Sprintf("cd %s && %s", shellQuote(dir), cfg.IdeCmd)
	}
	return fmt.Sprintf("cd %s && %s .", shellQuote(dir), ide)
}

func buildGUICmd(cfg PaneConfig) string {
	dir := cfg.SessionDir
	if len(cfg.RepoPaths) == 1 {
		dir = cfg.RepoPaths[0]
	}
	switch cfg.IDE {
	case "vscode":
		return "code " + shellQuote(dir)
	case "cursor":
		return "cursor " + shellQuote(dir)
	case "zed":
		return "zed " + shellQuote(dir)
	}
	return ""
}

// BuildOpenScript generates the AppleScript that switches to or opens a new
// tab in the first non-hotkey iTerm2 window (falls back to current window).
// Splits the pane vertically when using a terminal editor.
func BuildOpenScript(cfg PaneConfig) string {
	dirExact := appleScriptEsc(cfg.SessionDir)
	dirPrefix := appleScriptEsc(cfg.SessionDir + "/")
	leftCmd := appleScriptEsc(buildClaudeCmd(cfg))

	var paneBlock string
	if ec := buildEditorCmd(cfg); ec != "" {
		paneBlock = fmt.Sprintf(`
    tell current tab of targetWin
      set leftSess to current session
      set rightSess to (split vertically with default profile of leftSess)
      tell leftSess
        write text "%s"
      end tell
      delay 0.3
      tell rightSess
        write text "%s"
      end tell
    end tell`, leftCmd, appleScriptEsc(ec))
	} else {
		paneBlock = fmt.Sprintf(`
    tell current tab of targetWin
      set leftSess to current session
      tell leftSess
        write text "%s"
      end tell
    end tell`, leftCmd)
	}

	return fmt.Sprintf(`tell application "iTerm2"
  activate

  -- Find first non-hotkey window (the main dev window, not floating panels)
  set targetWin to missing value
  repeat with w in windows
    if (is hotkey window of w) is false then
      set targetWin to w
      exit repeat
    end if
  end repeat
  if targetWin is missing value then
    set targetWin to current window
  end if

  -- Switch to existing tab for this session if one is open
  set foundTab to false
  repeat with t in tabs of targetWin
    repeat with s in sessions of t
      try
        set sp to path of s
        if sp is "%s" or sp starts with "%s" then
          tell targetWin to select t
          select targetWin
          set foundTab to true
          exit repeat
        end if
      end try
    end repeat
    if foundTab then exit repeat
  end repeat

  if foundTab then
    tell targetWin
      close current tab
    end tell
  end if

  tell targetWin
    create tab with default profile%s
  end tell
end tell
`, dirExact, dirPrefix, paneBlock)
}

// OpenInITerm2 executes the AppleScript and opens GUI editors separately.
func OpenInITerm2(cfg PaneConfig) error {
	script := BuildOpenScript(cfg)
	tmp, err := os.CreateTemp("", "gh-dash-wt-*.scpt")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(script); err != nil {
		tmp.Close()
		return err
	}
	tmp.Close()
	if out, err := exec.Command("osascript", tmp.Name()).CombinedOutput(); err != nil {
		return fmt.Errorf("osascript: %w: %s", err, out)
	}
	if gc := buildGUICmd(cfg); gc != "" {
		exec.Command("sh", "-c", gc).Start() //nolint:errcheck
	}
	return nil
}
