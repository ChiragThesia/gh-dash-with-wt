package prssection

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/dlvhdr/gh-dash/v4/internal/config"
	"github.com/dlvhdr/gh-dash/v4/internal/data"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/prompt"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/prrow"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/section"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/context"
	"github.com/dlvhdr/gh-dash/v4/internal/worktree"
)

// newTestModel creates a minimal Model with the prompt confirmation box
// focused and a single PR row so that GetCurrRow returns non-nil.
func newTestModel(action string) Model {
	ctx := &context.ProgramContext{
		StartTask: func(task context.Task) tea.Cmd {
			return func() tea.Msg { return nil }
		},
	}
	m := Model{
		BaseModel: section.BaseModel{
			Ctx:                       ctx,
			IsPromptConfirmationShown: true,
			PromptConfirmationAction:  action,
			PromptConfirmationBox:     prompt.NewModel(ctx),
		},
		Prs: []prrow.Data{
			{Primary: &data.PullRequestData{Number: 42}},
		},
	}
	m.PromptConfirmationBox.Focus()
	return m
}

func TestConfirmation_AcceptWithEmptyInput(t *testing.T) {
	// Pressing Enter without typing anything should confirm, since the
	// prompt says (Y/n) indicating Y is the default.
	m := newTestModel("close")

	msg := tea.KeyPressMsg{Code: tea.KeyEnter}
	_, cmd := m.Update(msg)

	require.NotNil(t, cmd, "empty input (default Y) should execute the action")
	require.False(t, m.IsPromptConfirmationShown,
		"confirmation prompt should be dismissed")
}

func TestConfirmation_AcceptWithLowercaseY(t *testing.T) {
	m := newTestModel("merge")
	m.PromptConfirmationBox.SetValue("y")

	msg := tea.KeyPressMsg{Code: tea.KeyEnter}
	_, cmd := m.Update(msg)

	require.NotNil(t, cmd, "lowercase y should execute the action")
}

func TestConfirmation_AcceptWithUppercaseY(t *testing.T) {
	m := newTestModel("reopen")
	m.PromptConfirmationBox.SetValue("Y")

	msg := tea.KeyPressMsg{Code: tea.KeyEnter}
	_, cmd := m.Update(msg)

	require.NotNil(t, cmd, "uppercase Y should execute the action")
}

func TestConfirmation_RejectWithN(t *testing.T) {
	m := newTestModel("close")
	m.PromptConfirmationBox.SetValue("n")

	msg := tea.KeyPressMsg{Code: tea.KeyEnter}
	_, cmd := m.Update(msg)

	// cmd is a batch of (nil, blinkCmd) -- the nil means no action was taken.
	// We verify the prompt is dismissed regardless.
	require.False(t, m.IsPromptConfirmationShown,
		"confirmation prompt should be dismissed on rejection")
	_ = cmd
}

func TestConfirmation_CancelWithEsc(t *testing.T) {
	m := newTestModel("merge")

	msg := tea.KeyPressMsg{Code: tea.KeyEsc}
	_, cmd := m.Update(msg)

	require.False(t, m.IsPromptConfirmationShown,
		"Esc should dismiss the confirmation prompt")
	_ = cmd
}

func TestConfirmation_CancelWithCtrlC(t *testing.T) {
	m := newTestModel("update")

	msg := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	_, cmd := m.Update(msg)

	require.False(t, m.IsPromptConfirmationShown,
		"Ctrl+C should dismiss the confirmation prompt")
	_ = cmd
}

func TestConfirmation_AllActions(t *testing.T) {
	actions := []string{"close", "reopen", "ready", "merge", "update", "approveWorkflows"}

	for _, action := range actions {
		t.Run(action+"_empty_input", func(t *testing.T) {
			m := newTestModel(action)

			msg := tea.KeyPressMsg{Code: tea.KeyEnter}
			_, cmd := m.Update(msg)

			require.NotNil(t, cmd,
				"empty input should confirm for action %q", action)
		})

		t.Run(action+"_explicit_y", func(t *testing.T) {
			m := newTestModel(action)
			m.PromptConfirmationBox.SetValue("y")

			msg := tea.KeyPressMsg{Code: tea.KeyEnter}
			_, cmd := m.Update(msg)

			require.NotNil(t, cmd,
				"explicit y should confirm for action %q", action)
		})
	}
}

// ---- Regression: SectionPullRequestsFetchedMsg must never delete worktrees
// for PRs that are simply absent from the section's filtered results.
// Each section only sees its own filter subset; absent ≠ closed.

func newMinimalModel(tasks *[]string, sessions []worktree.SessionEntry) Model {
	ctx := &context.ProgramContext{
		Config: &config.Config{},
		StartTask: func(task context.Task) tea.Cmd {
			*tasks = append(*tasks, task.Id)
			return func() tea.Msg { return nil }
		},
	}
	return Model{
		BaseModel: section.BaseModel{Ctx: ctx, PromptConfirmationBox: prompt.NewModel(ctx)},
		Sessions:  sessions,
	}
}

func TestTransitionCleanup_NeverFiresForAbsentPR(t *testing.T) {
	// PR #999 session exists. newPrs only contains #100 (OPEN).
	// #999 is absent — not present as CLOSED/MERGED, it's just filtered out.
	// cleanupTransitionedPRWorktrees must return nothing.
	prNum := 999
	var tasks []string
	m := newMinimalModel(&tasks, []worktree.SessionEntry{{
		Dir: "/store/feat-999",
		Session: worktree.Session{
			Name: "feat/pr-999", Branch: "feat/pr-999",
			PR: true, PRNumber: &prNum,
			Repos: []worktree.SessionRepo{
				{Name: "dcg-core", Root: "/repos/dcg-core", Worktree: "/store/feat-999/dcg-core"},
			},
		},
	}})

	prevPrs := []prrow.Data{
		{Primary: &data.PullRequestData{Number: 100, State: "OPEN"}},
	}
	newPrs := []prrow.Data{
		{Primary: &data.PullRequestData{Number: 100, State: "OPEN"}},
		// #999 simply absent — not present as terminal
	}

	cmds := m.cleanupTransitionedPRWorktrees(prevPrs, newPrs)

	require.Empty(t, cmds, "must not queue deletion for PR absent from results")
	for _, id := range tasks {
		require.False(t, strings.HasPrefix(id, "worktree_delete_"),
			"must not start delete task for absent PR; got: %s", id)
	}
}

func TestTransitionCleanup_NeverFiresOnFirstLoad(t *testing.T) {
	// prevPrs == nil means first load — no prior state to compare against.
	// Must never clean up regardless of what newPrs contains.
	prNum := 123
	var tasks []string
	m := newMinimalModel(&tasks, []worktree.SessionEntry{{
		Dir: "/store/feat",
		Session: worktree.Session{
			Name: "feat", Branch: "feat",
			PR: true, PRNumber: &prNum,
			Repos: []worktree.SessionRepo{
				{Name: "dcg-core", Root: "/repos/dcg-core", Worktree: "/store/feat/dcg-core"},
			},
		},
	}})

	cmds := m.cleanupTransitionedPRWorktrees(nil, []prrow.Data{
		{Primary: &data.PullRequestData{Number: 123, State: "MERGED", HeadRefName: "feat"}},
	})

	require.Empty(t, cmds, "must not clean up on first load (prevPrs == nil)")
}
