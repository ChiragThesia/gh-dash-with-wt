package worktreesection

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/dlvhdr/gh-dash/v4/internal/config"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/section"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/context"
	"github.com/dlvhdr/gh-dash/v4/internal/worktree"
)

var _ tea.Cmd // keep tea import

// newCleanupModel builds the minimal Model needed to test cleanupTerminalSessions.
// Avoids the full table/style initialization chain.
func newCleanupModel(tasks *[]string, sessions []worktree.SessionEntry) Model {
	ctx := &context.ProgramContext{
		Config: &config.Config{},
		StartTask: func(task context.Task) tea.Cmd {
			*tasks = append(*tasks, task.Id)
			return func() tea.Msg { return nil }
		},
	}
	return Model{
		BaseModel: section.BaseModel{Ctx: ctx},
		Sessions:  sessions,
		prStates:  make(map[int]string),
	}
}

// ---- repoFromURL ----

func TestRepoFromURL_HTTPS(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"https://code.devsnc.com/dev/dcg-core.git", "dev/dcg-core"},
		{"https://github.com/owner/repo.git", "owner/repo"},
		{"https://github.com/owner/repo", "owner/repo"},
		{"https://host/only", "only"},
	}
	for _, c := range cases {
		got := repoFromURL(c.input)
		require.Equal(t, c.want, got, "input: %s", c.input)
	}
}

func TestRepoFromURL_SSH(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"git@code.devsnc.com:dev/dcg-core.git", "dev/dcg-core"},
		{"git@github.com:owner/repo.git", "owner/repo"},
		{"git@github.com:owner/repo", "owner/repo"},
	}
	for _, c := range cases {
		got := repoFromURL(c.input)
		require.Equal(t, c.want, got, "input: %s", c.input)
	}
}

func TestRepoFromURL_Empty(t *testing.T) {
	require.Equal(t, "", repoFromURL(""))
}

// ---- cleanupTerminalSessions ----

func newPRSession(prNumber int, prRepo string) worktree.SessionEntry {
	num := prNumber
	return worktree.SessionEntry{
		Dir: "/store/branch",
		Session: worktree.Session{
			Name:     "feat/branch",
			Branch:   "feat/branch",
			PR:       true,
			PRNumber: &num,
			PRRepo:   prRepo,
			Repos: []worktree.SessionRepo{
				{Name: "dcg-core", Root: "/repos/dcg-core", Worktree: "/store/branch/dcg-core"},
			},
		},
	}
}

func TestCleanup_DeletesMergedSession(t *testing.T) {
	var tasks []string
	m := newCleanupModel(&tasks, []worktree.SessionEntry{newPRSession(123, "dev/dcg-core")})

	m.cleanupTerminalSessions(map[int]string{123: "MERGED"})

	require.True(t, taskStartedWithPrefix(tasks, "wt_delete_"),
		"expected wt_delete_ task for MERGED PR, got: %v", tasks)
}

func TestCleanup_DeletesClosedSession(t *testing.T) {
	var tasks []string
	m := newCleanupModel(&tasks, []worktree.SessionEntry{newPRSession(456, "dev/dcg-core")})

	m.cleanupTerminalSessions(map[int]string{456: "CLOSED"})

	require.True(t, taskStartedWithPrefix(tasks, "wt_delete_"),
		"expected wt_delete_ task for CLOSED PR, got: %v", tasks)
}

func TestCleanup_KeepsOpenSession(t *testing.T) {
	var tasks []string
	m := newCleanupModel(&tasks, []worktree.SessionEntry{newPRSession(789, "dev/dcg-core")})

	m.cleanupTerminalSessions(map[int]string{789: "OPEN"})

	require.False(t, taskStartedWithPrefix(tasks, "wt_delete_"),
		"must NOT delete worktree for OPEN PR")
}

func taskStartedWithPrefix(tasks []string, prefix string) bool {
	for _, t := range tasks {
		if len(t) >= len(prefix) && t[:len(prefix)] == prefix {
			return true
		}
	}
	return false
}
