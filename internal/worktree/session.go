package worktree

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const ManifestName = ".wt-session"

// SessionRepo is one repo entry within a session manifest.
type SessionRepo struct {
	Name     string `json:"name"`
	Root     string `json:"root"`
	Worktree string `json:"worktree"`
}

// Session is the parsed content of a .wt-session file.
type Session struct {
	Name      string        `json:"name"`
	Branch    string        `json:"branch"`
	Repos     []SessionRepo `json:"repos"`
	CreatedAt time.Time     `json:"created_at"`
	PR        bool          `json:"pr"`
	PRNumber  *int          `json:"prNumber,omitempty"`
	PRTitle   *string       `json:"prTitle,omitempty"`
	PRRepo    string        `json:"prRepo,omitempty"`  // "owner/repo" for gh CLI lookups
	PRState   string        `json:"prState,omitempty"` // "OPEN" / "MERGED" / "CLOSED"
}

// LookupPRByBranch finds an open PR for branch in prRepo via the gh CLI.
// Returns number, title, state and found=true on success.
// Intentionally returns found=false for non-OPEN PRs — callers should not
// backfill sessions for merged/closed PRs to avoid accidental auto-deletion.
func LookupPRByBranch(branch, prRepo string) (number int, title, state string, found bool) {
	if branch == "" || prRepo == "" {
		return
	}
	out, err := exec.Command(
		"gh", "pr", "view", branch,
		"--repo", prRepo,
		"--json", "number,title,state",
	).Output()
	if err != nil {
		return
	}
	var payload struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
		State  string `json:"state"`
	}
	if err := json.Unmarshal(out, &payload); err != nil {
		return
	}
	if payload.State != "OPEN" {
		return
	}
	return payload.Number, payload.Title, payload.State, true
}

// FetchPRState queries the live state of a PR via the gh CLI.
// Returns empty string when prRepo is blank or the command fails.
func FetchPRState(prNumber int, prRepo string) string {
	if prRepo == "" {
		return ""
	}
	out, err := exec.Command(
		"gh", "pr", "view", strconv.Itoa(prNumber),
		"--repo", prRepo,
		"--json", "state", "--jq", ".state",
	).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// SessionEntry pairs a parsed session with its directory on disk.
type SessionEntry struct {
	Dir     string
	Session Session
}

// ListSessions reads all .wt-session manifests under storeDir.
// Directories without a manifest are silently skipped.
func ListSessions(storeDir string) []SessionEntry {
	entries, err := os.ReadDir(storeDir)
	if err != nil {
		return nil
	}
	var result []SessionEntry
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(storeDir, e.Name())
		sess, err := ReadSession(dir)
		if err != nil {
			continue
		}
		result = append(result, SessionEntry{Dir: dir, Session: *sess})
	}
	return result
}

// ReadSession parses the .wt-session manifest inside dir.
func ReadSession(dir string) (*Session, error) {
	data, err := os.ReadFile(filepath.Join(dir, ManifestName))
	if err != nil {
		return nil, err
	}
	var sess Session
	if err := json.Unmarshal(data, &sess); err != nil {
		return nil, err
	}
	return &sess, nil
}

// WriteSession writes a .wt-session manifest to dir, creating it if needed.
func WriteSession(dir string, sess *Session) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, ManifestName), data, 0o644)
}

// FindByBranch returns the first session whose branch matches headRefName,
// or whose PRNumber matches prNumber. Returns nil when not found.
func FindByBranch(sessions []SessionEntry, headRefName string, prNumber int) *SessionEntry {
	for i := range sessions {
		s := &sessions[i]
		if s.Session.Branch == headRefName {
			return s
		}
		if s.Session.PRNumber != nil && *s.Session.PRNumber == prNumber {
			return s
		}
	}
	return nil
}
