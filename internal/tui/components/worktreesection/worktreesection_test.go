package worktreesection

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/dlvhdr/gh-dash/v4/internal/config"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/prompt"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/search"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/section"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/table"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/constants"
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

// makeTable builds a minimal table.Model that doesn't panic on SetRows/Update.
func makeTable(ctx *context.ProgramContext) table.Model {
	empty := ""
	return table.NewModel(
		*ctx,
		constants.Dimensions{Width: 80, Height: 40},
		time.Now(), time.Now(),
		GetColumns(ctx),
		nil,
		"session",
		&empty,
		"Loading...",
		false,
	)
}

// newPromptModel returns a focused prompt used in Update-dispatch tests.
func newPromptModel(ctx *context.ProgramContext, action string) Model {
	m := Model{
		BaseModel: section.BaseModel{
			Ctx:                       ctx,
			IsPromptConfirmationShown: true,
			PromptConfirmationAction:  action,
			PromptConfirmationBox:     prompt.NewModel(ctx),
			SearchBar:                 search.NewModel(ctx, search.SearchOptions{}),
			Table:                     makeTable(ctx),
		},
		Sessions: []worktree.SessionEntry{newPRSession(1, "dev/dcg-core")},
		prStates: make(map[int]string),
	}
	m.PromptConfirmationBox.Focus()
	return m
}

// newKeyModel returns a model with sessions but no prompt open, for key-dispatch tests.
func newKeyModel(tasks *[]string, sessions []worktree.SessionEntry, wtCfg config.WorktreeConfig) Model {
	ctx := &context.ProgramContext{
		Config: &config.Config{Worktrees: wtCfg, Theme: &config.ThemeConfig{}},
		StartTask: func(task context.Task) tea.Cmd {
			*tasks = append(*tasks, task.Id)
			return func() tea.Msg { return nil }
		},
	}
	return Model{
		BaseModel: section.BaseModel{
			Ctx:                   ctx,
			PromptConfirmationBox: prompt.NewModel(ctx),
			SearchBar:             search.NewModel(ctx, search.SearchOptions{}),
			Table:                 makeTable(ctx),
		},
		Sessions: sessions,
		prStates: make(map[int]string),
		wtCfg:    wtCfg,
	}
}

// ---- parseNewInput ----

func TestParseNewInput_BranchOnly(t *testing.T) {
	branch, repos := parseNewInput("feat/my-feature")
	require.Equal(t, "feat/my-feature", branch)
	require.Empty(t, repos)
}

func TestParseNewInput_BranchWithRepos(t *testing.T) {
	branch, repos := parseNewInput("feat/x:dcg-core,dcg-ui")
	require.Equal(t, "feat/x", branch)
	require.Equal(t, []string{"dcg-core", "dcg-ui"}, repos)
}

func TestParseNewInput_TrimsSpaces(t *testing.T) {
	branch, repos := parseNewInput("feat/x: dcg-core , dcg-ui ")
	require.Equal(t, "feat/x", branch)
	require.Equal(t, []string{"dcg-core", "dcg-ui"}, repos)
}

func TestParseNewInput_EmptyRepoList(t *testing.T) {
	branch, repos := parseNewInput("feat/x:")
	require.Equal(t, "feat/x", branch)
	require.Empty(t, repos, "trailing colon with no repos → empty list")
}

func TestParseNewInput_OnlyFirstColonSplits(t *testing.T) {
	// "feat/x:repo:extra" — only the first colon is the separator
	branch, repos := parseNewInput("feat/x:repo:extra")
	require.Equal(t, "feat/x", branch)
	// "repo:extra" is treated as one repo name (no second split)
	require.Equal(t, []string{"repo:extra"}, repos)
}

func TestParseNewInput_EmptyBranch(t *testing.T) {
	branch, repos := parseNewInput(":dcg-core")
	require.Equal(t, "", branch)
	require.Equal(t, []string{"dcg-core"}, repos)
}

// ---- BuildRows ----

func newBuildModel(sessions []worktree.SessionEntry) Model {
	ctx := &context.ProgramContext{
		Config:    &config.Config{Theme: &config.ThemeConfig{}},
		StartTask: func(task context.Task) tea.Cmd { return nil },
	}
	return Model{
		BaseModel: section.BaseModel{Ctx: ctx},
		Sessions:  sessions,
		prStates:  make(map[int]string),
	}
}

func TestBuildRows_Empty(t *testing.T) {
	m := newBuildModel(nil)
	rows := m.BuildRows()
	require.Empty(t, rows)
}

func TestBuildRows_OneSession_MissingDir(t *testing.T) {
	sess := worktree.SessionEntry{
		Session: worktree.Session{
			Name: "feat/x",
			Repos: []worktree.SessionRepo{
				{Name: "dcg-core", Worktree: "/nonexistent/path/dcg-core"},
			},
		},
	}
	m := newBuildModel([]worktree.SessionEntry{sess})
	rows := m.BuildRows()
	require.Len(t, rows, 1)
	require.Contains(t, rows[0][1], "dcg-core")
	require.Contains(t, rows[0][1], "·", "missing dir → NoWorktreeIcon")
}

func TestBuildRows_OneSession_DirExists(t *testing.T) {
	wtDir := t.TempDir()
	sess := worktree.SessionEntry{
		Session: worktree.Session{
			Name: "feat/x",
			Repos: []worktree.SessionRepo{
				{Name: "dcg-core", Worktree: wtDir},
			},
		},
	}
	m := newBuildModel([]worktree.SessionEntry{sess})
	rows := m.BuildRows()
	require.Len(t, rows, 1)
	require.Contains(t, rows[0][1], "⌂", "existing dir → WorktreeIcon")
}

func TestBuildRows_PRSession_ShowsNumber(t *testing.T) {
	num := 42
	sess := worktree.SessionEntry{
		Session: worktree.Session{
			Name:     "pr-42",
			PR:       true,
			PRNumber: &num,
			Repos:    []worktree.SessionRepo{{Name: "r", Worktree: "/missing"}},
		},
	}
	m := newBuildModel([]worktree.SessionEntry{sess})
	rows := m.BuildRows()
	require.Len(t, rows, 1)
	require.Equal(t, "#42", rows[0][2], "PR column")
}

func TestBuildRows_NonPRSession_EmptyPRColumn(t *testing.T) {
	sess := worktree.SessionEntry{
		Session: worktree.Session{
			Name:  "feat/local",
			PR:    false,
			Repos: []worktree.SessionRepo{{Name: "r", Worktree: "/missing"}},
		},
	}
	m := newBuildModel([]worktree.SessionEntry{sess})
	rows := m.BuildRows()
	require.Len(t, rows, 1)
	require.Equal(t, "", rows[0][2], "non-PR session must have empty PR column")
}

func TestBuildRows_FilterBySearch(t *testing.T) {
	sessions := []worktree.SessionEntry{
		{Session: worktree.Session{Name: "feat/abc", Repos: []worktree.SessionRepo{{Name: "r", Worktree: "/m"}}}},
		{Session: worktree.Session{Name: "feat/xyz", Repos: []worktree.SessionRepo{{Name: "r", Worktree: "/m"}}}},
	}
	ctx := &context.ProgramContext{
		Config:    &config.Config{Theme: &config.ThemeConfig{}},
		StartTask: func(task context.Task) tea.Cmd { return nil },
	}
	m := Model{
		BaseModel:   section.BaseModel{Ctx: ctx},
		Sessions:    sessions,
		prStates:    make(map[int]string),
	}
	m.SearchValue = "abc"
	rows := m.BuildRows()
	require.Len(t, rows, 1, "filter must hide non-matching sessions")
	require.Equal(t, "feat/abc", rows[0][0])
}

func TestBuildRows_MultipleRepos(t *testing.T) {
	dir1 := t.TempDir()
	sess := worktree.SessionEntry{
		Session: worktree.Session{
			Name: "feat/multi",
			Repos: []worktree.SessionRepo{
				{Name: "dcg-core", Worktree: dir1},
				{Name: "dcg-ui", Worktree: "/nonexistent"},
			},
		},
	}
	m := newBuildModel([]worktree.SessionEntry{sess})
	rows := m.BuildRows()
	require.Len(t, rows, 1)
	require.Contains(t, rows[0][1], "dcg-core")
	require.Contains(t, rows[0][1], "dcg-ui")
	require.Contains(t, rows[0][1], "⌂", "first repo exists → WorktreeIcon")
	require.Contains(t, rows[0][1], "·", "second repo missing → NoWorktreeIcon")
}

// ---- GetPromptConfirmation ----

func TestGetPromptConfirmation_HiddenReturnsEmpty(t *testing.T) {
	ctx := &context.ProgramContext{Config: &config.Config{}}
	m := Model{
		BaseModel: section.BaseModel{
			Ctx:                       ctx,
			IsPromptConfirmationShown: false,
			PromptConfirmationBox:     prompt.NewModel(ctx),
		},
	}
	require.Equal(t, "", m.GetPromptConfirmation())
}

func TestGetPromptConfirmation_New(t *testing.T) {
	ctx := &context.ProgramContext{Config: &config.Config{}}
	m := Model{
		BaseModel: section.BaseModel{
			Ctx:                       ctx,
			IsPromptConfirmationShown: true,
			PromptConfirmationAction:  "new",
			PromptConfirmationBox:     prompt.NewModel(ctx),
		},
	}
	got := m.GetPromptConfirmation()
	require.Contains(t, got, "branch", "new prompt should mention branch")
}

func TestGetPromptConfirmation_Delete(t *testing.T) {
	ctx := &context.ProgramContext{Config: &config.Config{}}
	m := Model{
		BaseModel: section.BaseModel{
			Ctx:                       ctx,
			IsPromptConfirmationShown: true,
			PromptConfirmationAction:  "delete",
			PromptConfirmationBox:     prompt.NewModel(ctx),
		},
	}
	got := m.GetPromptConfirmation()
	require.Contains(t, got, "Delete", "delete prompt")
}

func TestGetPromptConfirmation_AddRepo(t *testing.T) {
	ctx := &context.ProgramContext{Config: &config.Config{}}
	m := Model{
		BaseModel: section.BaseModel{
			Ctx:                       ctx,
			IsPromptConfirmationShown: true,
			PromptConfirmationAction:  "add-repo",
			PromptConfirmationBox:     prompt.NewModel(ctx),
		},
	}
	got := m.GetPromptConfirmation()
	require.Contains(t, got, "repos to add", "add-repo prompt")
}

// ---- resolveStore ----

func TestResolveStore_FromWorktreesConfig(t *testing.T) {
	ctx := &context.ProgramContext{
		Config: &config.Config{
			Worktrees: config.WorktreeConfig{Store: "/custom/store"},
		},
	}
	m := Model{BaseModel: section.BaseModel{Ctx: ctx}, prStates: make(map[int]string)}
	require.Equal(t, "/custom/store", m.resolveStore())
}

func TestResolveStore_DefaultWhenEmpty(t *testing.T) {
	ctx := &context.ProgramContext{
		Config: &config.Config{
			Worktrees: config.WorktreeConfig{Store: ""},
		},
	}
	m := Model{BaseModel: section.BaseModel{Ctx: ctx}, prStates: make(map[int]string)}
	got := m.resolveStore()
	// must fall back to something (wt config or ~/.wt)
	require.NotEmpty(t, got)
}

func TestResolveStore_TildeExpanded(t *testing.T) {
	ctx := &context.ProgramContext{
		Config: &config.Config{
			Worktrees: config.WorktreeConfig{Store: "~/Desktop/store"},
		},
	}
	m := Model{BaseModel: section.BaseModel{Ctx: ctx}, prStates: make(map[int]string)}
	got := m.resolveStore()
	require.False(t, strings.HasPrefix(got, "~"), "tilde must be expanded")
}

// ---- cleanupTerminalSessions additions ----

func TestCleanup_SkipsNonPRSession(t *testing.T) {
	// Session without a PR must never be deleted regardless of state map.
	var tasks []string
	sess := worktree.SessionEntry{
		Dir:     "/store/local",
		Session: worktree.Session{Name: "local", Branch: "local", PR: false},
	}
	m := newCleanupModel(&tasks, []worktree.SessionEntry{sess})
	m.cleanupTerminalSessions(map[int]string{0: "MERGED"})
	require.False(t, taskStartedWithPrefix(tasks, "wt_delete_"),
		"non-PR session must never be deleted")
}

func TestCleanup_MultipleSessionsMixedStates(t *testing.T) {
	openNum := 10
	mergedNum := 20
	closedNum := 30
	var tasks []string
	sessions := []worktree.SessionEntry{
		newPRSession(openNum, "dev/r"),
		newPRSession(mergedNum, "dev/r"),
		newPRSession(closedNum, "dev/r"),
	}
	m := newCleanupModel(&tasks, sessions)
	m.cleanupTerminalSessions(map[int]string{
		openNum:   "OPEN",
		mergedNum: "MERGED",
		closedNum: "CLOSED",
	})
	// Only MERGED and CLOSED sessions deleted → 2 delete tasks
	count := 0
	for _, id := range tasks {
		if strings.HasPrefix(id, "wt_delete_") {
			count++
		}
	}
	require.Equal(t, 2, count, "expected 2 delete tasks (MERGED + CLOSED)")
}

func TestCleanup_PRNotInStateMap_Skipped(t *testing.T) {
	var tasks []string
	m := newCleanupModel(&tasks, []worktree.SessionEntry{newPRSession(55, "dev/r")})
	// State map is empty — PR 55 has no entry → must not be deleted
	m.cleanupTerminalSessions(map[int]string{})
	require.False(t, taskStartedWithPrefix(tasks, "wt_delete_"),
		"PR absent from state map must not be deleted")
}

// ---- Update: key dispatch for new/delete/add-repo ----

func TestUpdate_NewKey_ShowsPrompt(t *testing.T) {
	var tasks []string
	m := newKeyModel(&tasks, []worktree.SessionEntry{newPRSession(1, "dev/r")}, config.WorktreeConfig{})
	msg := tea.KeyPressMsg{Code: 'n'}
	m.Update(msg)
	require.True(t, m.IsPromptConfirmationShown, "n key must open prompt")
	require.Equal(t, "new", m.PromptConfirmationAction)
}

func TestUpdate_DeleteKey_ShowsPrompt(t *testing.T) {
	var tasks []string
	m := newKeyModel(&tasks, []worktree.SessionEntry{newPRSession(1, "dev/r")}, config.WorktreeConfig{})
	msg := tea.KeyPressMsg{Code: 'Z'}
	m.Update(msg)
	require.True(t, m.IsPromptConfirmationShown)
	require.Equal(t, "delete", m.PromptConfirmationAction)
}

func TestUpdate_AddRepoKey_WithSession_ShowsPrompt(t *testing.T) {
	var tasks []string
	m := newKeyModel(&tasks, []worktree.SessionEntry{newPRSession(1, "dev/r")}, config.WorktreeConfig{})
	msg := tea.KeyPressMsg{Code: 'a'}
	m.Update(msg)
	require.True(t, m.IsPromptConfirmationShown)
	require.Equal(t, "add-repo", m.PromptConfirmationAction)
}

func TestUpdate_AddRepoKey_NoSessions_NoPrompt(t *testing.T) {
	var tasks []string
	m := newKeyModel(&tasks, nil, config.WorktreeConfig{})
	msg := tea.KeyPressMsg{Code: 'a'}
	m.Update(msg)
	require.False(t, m.IsPromptConfirmationShown,
		"a with no selected session must not open prompt")
}

func TestUpdate_EscDismissesPrompt(t *testing.T) {
	ctx := &context.ProgramContext{Config: &config.Config{Theme: &config.ThemeConfig{}}, StartTask: func(task context.Task) tea.Cmd { return nil }}
	m := newPromptModel(ctx, "new")
	msg := tea.KeyPressMsg{Code: tea.KeyEsc}
	m.Update(msg)
	require.False(t, m.IsPromptConfirmationShown)
}

func TestUpdate_CtrlCDismissesPrompt(t *testing.T) {
	ctx := &context.ProgramContext{Config: &config.Config{Theme: &config.ThemeConfig{}}, StartTask: func(task context.Task) tea.Cmd { return nil }}
	m := newPromptModel(ctx, "delete")
	msg := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	m.Update(msg)
	require.False(t, m.IsPromptConfirmationShown)
}

// ---- Update: prompt confirmation dispatch ----

func TestUpdate_NewConfirm_EmptyInput_NoTask(t *testing.T) {
	var tasks []string
	ctx := &context.ProgramContext{
		Config:    &config.Config{Theme: &config.ThemeConfig{}},
		StartTask: func(task context.Task) tea.Cmd { tasks = append(tasks, task.Id); return func() tea.Msg { return nil } },
	}
	m := newPromptModel(ctx, "new")
	// empty input → createSessionCmd not called
	msg := tea.KeyPressMsg{Code: tea.KeyEnter}
	m.Update(msg)
	require.False(t, taskStartedWithPrefix(tasks, "wt_create_"),
		"empty branch input must not create a session")
}

func TestUpdate_NewConfirm_WithBranch_StartsTask(t *testing.T) {
	var tasks []string
	ctx := &context.ProgramContext{
		Config:    &config.Config{Worktrees: config.WorktreeConfig{Repos: map[string]string{}}, Theme: &config.ThemeConfig{}},
		StartTask: func(task context.Task) tea.Cmd { tasks = append(tasks, task.Id); return func() tea.Msg { return nil } },
	}
	m := newPromptModel(ctx, "new")
	m.wtCfg = ctx.Config.Worktrees
	m.PromptConfirmationBox.SetValue("feat/new-branch")
	msg := tea.KeyPressMsg{Code: tea.KeyEnter}
	m.Update(msg)
	require.True(t, taskStartedWithPrefix(tasks, "wt_create_"),
		"non-empty branch must start create task")
}

func TestUpdate_DeleteConfirm_EmptyInput_StartsTask(t *testing.T) {
	var tasks []string
	ctx := &context.ProgramContext{
		Config:    &config.Config{Theme: &config.ThemeConfig{}},
		StartTask: func(task context.Task) tea.Cmd { tasks = append(tasks, task.Id); return func() tea.Msg { return nil } },
	}
	m := newPromptModel(ctx, "delete")
	// empty = default Y
	msg := tea.KeyPressMsg{Code: tea.KeyEnter}
	m.Update(msg)
	require.True(t, taskStartedWithPrefix(tasks, "wt_delete_"),
		"empty input (default Y) must delete")
}

func TestUpdate_DeleteConfirm_N_NoTask(t *testing.T) {
	var tasks []string
	ctx := &context.ProgramContext{
		Config:    &config.Config{Theme: &config.ThemeConfig{}},
		StartTask: func(task context.Task) tea.Cmd { tasks = append(tasks, task.Id); return func() tea.Msg { return nil } },
	}
	m := newPromptModel(ctx, "delete")
	m.PromptConfirmationBox.SetValue("n")
	msg := tea.KeyPressMsg{Code: tea.KeyEnter}
	m.Update(msg)
	require.False(t, taskStartedWithPrefix(tasks, "wt_delete_"),
		"n input must NOT delete")
}

func TestUpdate_AddRepoConfirm_EmptyInput_NoTask(t *testing.T) {
	var tasks []string
	ctx := &context.ProgramContext{
		Config:    &config.Config{Theme: &config.ThemeConfig{}},
		StartTask: func(task context.Task) tea.Cmd { tasks = append(tasks, task.Id); return func() tea.Msg { return nil } },
	}
	m := newPromptModel(ctx, "add-repo")
	// empty → no repo names → no task
	msg := tea.KeyPressMsg{Code: tea.KeyEnter}
	m.Update(msg)
	require.False(t, taskStartedWithPrefix(tasks, "wt_addrepo_"),
		"empty input must not start add-repo task")
}

func TestUpdate_AddRepoConfirm_WithRepos_StartsTask(t *testing.T) {
	var tasks []string
	ctx := &context.ProgramContext{
		Config: &config.Config{
			Theme: &config.ThemeConfig{},
			Worktrees: config.WorktreeConfig{
				Repos: map[string]string{"dcg-core": "/repos/dcg-core"},
			},
		},
		StartTask: func(task context.Task) tea.Cmd { tasks = append(tasks, task.Id); return func() tea.Msg { return nil } },
	}
	m := newPromptModel(ctx, "add-repo")
	m.wtCfg = ctx.Config.Worktrees
	m.PromptConfirmationBox.SetValue("dcg-core")
	msg := tea.KeyPressMsg{Code: tea.KeyEnter}
	m.Update(msg)
	require.True(t, taskStartedWithPrefix(tasks, "wt_addrepo_"),
		"valid repo input must start add-repo task")
}

// ---- addReposCmd: integration against a real git repo ----

// driveCmd executes a Cmd returned by addReposCmd / createSessionCmd.
// tea.Batch in v2 is lazy: calling cmd() returns a BatchMsg([]Cmd).
// This helper recursively executes all sub-cmds until no more cmds remain,
// simulating what the bubbletea runtime would do.
func driveCmd(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		return
	}
	msg := cmd()
	switch m := msg.(type) {
	case tea.BatchMsg:
		for _, sub := range m {
			driveCmd(t, sub)
		}
	}
}

func initGitRepo(t *testing.T, branch string) string {
	t.Helper()
	if testing.Short() {
		t.Skip("requires git binary")
	}
	dir := t.TempDir()
	cmds := [][]string{
		{"init", "-b", branch},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "Test"},
		{"commit", "--allow-empty", "-m", "init"},
	}
	for _, args := range cmds {
		out, err := runGit(dir, args...)
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	return dir
}

func runGit(dir string, args ...string) (string, error) {
	full := append([]string{"-C", dir}, args...)
	out, err := exec.Command("git", full...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func TestAddReposCmd_Integration_AddsWorktreeAndUpdatesManifest(t *testing.T) {
	if testing.Short() {
		t.Skip("requires git binary")
	}
	repoDir := initGitRepo(t, "main")
	// Create the feature branch locally
	if out, err := runGit(repoDir, "checkout", "-b", "feat/integration"); err != nil {
		t.Fatalf("create branch: %v: %s", err, out)
	}
	if out, err := runGit(repoDir, "checkout", "main"); err != nil {
		t.Fatalf("checkout main: %v: %s", err, out)
	}

	store := t.TempDir()
	sessionDir := filepath.Join(store, "feat-integration")
	sess := &worktree.Session{
		Name:      "feat/integration",
		Branch:    "feat/integration",
		CreatedAt: time.Now(),
		Repos:     []worktree.SessionRepo{},
	}
	require.NoError(t, worktree.WriteSession(sessionDir, sess))
	entry := worktree.SessionEntry{Dir: sessionDir, Session: *sess}

	var tasks []string
	wtCfg := config.WorktreeConfig{
		Repos: map[string]string{"myrepo": repoDir},
	}
	ctx := &context.ProgramContext{
		Config:    &config.Config{Worktrees: wtCfg, Theme: &config.ThemeConfig{}},
		StartTask: func(task context.Task) tea.Cmd { tasks = append(tasks, task.Id); return func() tea.Msg { return nil } },
	}
	m := Model{
		BaseModel: section.BaseModel{Ctx: ctx},
		Sessions:  []worktree.SessionEntry{entry},
		prStates:  make(map[int]string),
		wtCfg:     wtCfg,
	}

	cmd := m.addReposCmd(entry, []string{"myrepo"})
	require.NotNil(t, cmd, "addReposCmd must return a non-nil Cmd")
	require.True(t, taskStartedWithPrefix(tasks, "wt_addrepo_"))

	// tea.Batch in v2 is lazy — it returns a BatchMsg([]Cmd) not results.
	// Drive the batch manually: call the batch Cmd to get the BatchMsg,
	// then execute each sub-cmd (the worker) synchronously.
	driveCmd(t, cmd)

	// Verify manifest updated
	updated, err := worktree.ReadSession(sessionDir)
	require.NoError(t, err)
	require.Len(t, updated.Repos, 1, "manifest must contain the newly added repo")
	require.Equal(t, "myrepo", updated.Repos[0].Name)

	// Verify worktree dir was created on disk
	wtPath := filepath.Join(sessionDir, "myrepo")
	_, statErr := os.Stat(wtPath)
	require.NoError(t, statErr, "worktree dir must exist on disk")
}

func TestAddReposCmd_SkipsDuplicateRepos(t *testing.T) {
	var tasks []string
	existingRepo := worktree.SessionRepo{Name: "dcg-core", Root: "/repos/r", Worktree: "/store/s/dcg-core"}
	entry := worktree.SessionEntry{
		Dir: t.TempDir(),
		Session: worktree.Session{
			Name:   "feat/x",
			Branch: "feat/x",
			Repos:  []worktree.SessionRepo{existingRepo},
		},
	}
	require.NoError(t, worktree.WriteSession(entry.Dir, &entry.Session))

	wtCfg := config.WorktreeConfig{Repos: map[string]string{"dcg-core": "/repos/r"}}
	ctx := &context.ProgramContext{
		Config:    &config.Config{Worktrees: wtCfg, Theme: &config.ThemeConfig{}},
		StartTask: func(task context.Task) tea.Cmd { tasks = append(tasks, task.Id); return func() tea.Msg { return nil } },
	}
	m := Model{
		BaseModel: section.BaseModel{Ctx: ctx},
		prStates:  make(map[int]string),
		wtCfg:     wtCfg,
	}

	// dcg-core is already in the session — it must be skipped (no duplicate worktree creation).
	// The task IS started but the worker skips git ops for dcg-core.
	cmd := m.addReposCmd(entry, []string{"dcg-core"})
	require.NotNil(t, cmd)

	// After running, the manifest must still show only 1 repo (dcg-core not duplicated).
	driveCmd(t, cmd)
	updated, err := worktree.ReadSession(entry.Dir)
	require.NoError(t, err)
	require.Len(t, updated.Repos, 1, "duplicate must not be added to manifest")
}

func TestAddReposCmd_SkipsUnknownRepo(t *testing.T) {
	entry := worktree.SessionEntry{
		Dir:     t.TempDir(),
		Session: worktree.Session{Name: "feat/x", Branch: "feat/x", Repos: nil},
	}
	require.NoError(t, worktree.WriteSession(entry.Dir, &entry.Session))

	wtCfg := config.WorktreeConfig{Repos: map[string]string{}} // no repos configured
	ctx := &context.ProgramContext{
		Config:    &config.Config{Worktrees: wtCfg, Theme: &config.ThemeConfig{}},
		StartTask: func(task context.Task) tea.Cmd { return func() tea.Msg { return nil } },
	}
	m := Model{
		BaseModel: section.BaseModel{Ctx: ctx},
		prStates:  make(map[int]string),
		wtCfg:     wtCfg,
	}

	cmd := m.addReposCmd(entry, []string{"nonexistent-repo"})
	require.NotNil(t, cmd)

	driveCmd(t, cmd)

	updated, err := worktree.ReadSession(entry.Dir)
	require.NoError(t, err)
	require.Empty(t, updated.Repos, "unknown repo alias must not be added")
}
