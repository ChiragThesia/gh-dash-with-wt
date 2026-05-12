package worktreesection

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/dlvhdr/gh-dash/v4/internal/config"
	"github.com/dlvhdr/gh-dash/v4/internal/data"
	"github.com/dlvhdr/gh-dash/v4/internal/git"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/section"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/table"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/constants"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/context"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/keys"
	"github.com/dlvhdr/gh-dash/v4/internal/utils"
	"github.com/dlvhdr/gh-dash/v4/internal/worktree"
)

const SectionType = "worktrees"

type sessionsLoadedMsg struct {
	Sessions []worktree.SessionEntry
}

// RowData implements data.RowData for a session entry.
type RowData struct {
	Entry worktree.SessionEntry
}

func (d *RowData) GetRepoNameWithOwner() string {
	if len(d.Entry.Session.Repos) == 0 {
		return ""
	}
	return d.Entry.Session.Repos[0].Name
}
func (d *RowData) GetTitle() string     { return d.Entry.Session.Name }
func (d *RowData) GetNumber() int {
	if d.Entry.Session.PRNumber != nil {
		return *d.Entry.Session.PRNumber
	}
	return 0
}
func (d *RowData) GetUrl() string          { return "" }
func (d *RowData) GetUpdatedAt() time.Time { return d.Entry.Session.CreatedAt }

// Model is the Worktrees view section.
type Model struct {
	section.BaseModel
	Sessions []worktree.SessionEntry
	wtCfg    config.WorktreeConfig
}

func NewModel(id int, ctx *context.ProgramContext, wtCfg config.WorktreeConfig) Model {
	m := Model{}
	m.BaseModel = section.NewModel(ctx, section.NewSectionOptions{
		Id:          id,
		Config:      config.SectionConfig{Title: "Sessions"},
		Type:        SectionType,
		Columns:     GetColumns(ctx),
		Singular:    "session",
		Plural:      "sessions",
		LastUpdated: time.Now(),
	})
	m.wtCfg = wtCfg
	return m
}

func GetColumns(ctx *context.ProgramContext) []table.Column {
	return []table.Column{
		{Title: "Session", Grow: utils.BoolPtr(true)},
		{Title: "Repos", Width: utils.IntPtr(30)},
		{Title: "PR", Width: utils.IntPtr(6)},
	}
}

func (m *Model) Update(msg tea.Msg) (section.Section, tea.Cmd) {
	var cmd tea.Cmd
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		if m.IsSearchFocused() {
			switch msg.String() {
			case "ctrl+c", "esc":
				m.SearchBar.SetValue(m.SearchValue)
				return m, m.SetIsSearching(false)
			case "enter":
				m.Table.ResetCurrItem()
				m.SetIsSearching(false)
				m.SearchValue = m.SearchBar.Value()
				m.Table.SetRows(m.BuildRows())
				return m, nil
			}
			break
		}

		if m.IsPromptConfirmationFocused() {
			switch msg.String() {
			case "ctrl+c", "esc":
				m.PromptConfirmationBox.Reset()
				return m, m.SetIsPromptConfirmationShown(false)
			case "enter":
				input := m.PromptConfirmationBox.Value()
				action := m.GetPromptConfirmationAction()
				switch action {
				case "new":
					if input != "" {
						branch, repoFilter := parseNewInput(input)
						cmd = m.createSessionCmd(branch, repoFilter)
					}
				case "delete":
					if input == "" || strings.EqualFold(input, "y") {
						if entry := m.getCurrEntry(); entry != nil {
							cmd = m.deleteSessionCmd(*entry)
						}
					}
				}
				m.PromptConfirmationBox.Reset()
				blinkCmd := m.SetIsPromptConfirmationShown(false)
				return m, tea.Batch(cmd, blinkCmd)
			}
			break
		}

		switch {
		case key.Matches(msg, keys.WorktreeKeys.Open):
			if entry := m.getCurrEntry(); entry != nil {
				cmd = m.openSessionCmd(*entry)
			}
		case key.Matches(msg, keys.WorktreeKeys.Delete):
			m.SetPromptConfirmationAction("delete")
			cmd = m.SetIsPromptConfirmationShown(true)
		case key.Matches(msg, keys.WorktreeKeys.New):
			m.SetPromptConfirmationAction("new")
			cmd = m.SetIsPromptConfirmationShown(true)
		}

	case sessionsLoadedMsg:
		m.Sessions = msg.Sessions
		m.SetIsLoading(false)
		m.Table.SetRows(m.BuildRows())
	}

	search, searchCmd := m.SearchBar.Update(msg)
	cmds = append(cmds, searchCmd)
	m.SearchBar = search

	prompt, promptCmd := m.PromptConfirmationBox.Update(msg)
	cmds = append(cmds, promptCmd)
	m.PromptConfirmationBox = prompt

	m.Table.SetRows(m.BuildRows())
	tbl, tblCmd := m.Table.Update(msg)
	m.Table = tbl
	cmds = append(cmds, tblCmd, cmd)

	return m, tea.Batch(cmds...)
}

func (m *Model) View() string {
	if len(m.Sessions) == 0 && !m.IsLoading {
		d := m.GetDimensions()
		return m.Ctx.Styles.Section.ContainerStyle.Render(
			lipgloss.Place(d.Width, d.Height, lipgloss.Center, lipgloss.Center,
				"No worktree sessions.\n\nPress n to create one.",
			),
		)
	}
	return m.Ctx.Styles.Section.ContainerStyle.Render(
		lipgloss.JoinVertical(lipgloss.Left, m.SearchBar.View(m.Ctx), m.Table.View()),
	)
}

func (m Model) BuildRows() []table.Row {
	var rows []table.Row
	currItem := m.Table.GetCurrItem()
	filtered := m.getFiltered()
	for i, entry := range filtered {
		sess := entry.Session
		repoNames := make([]string, len(sess.Repos))
		for j, r := range sess.Repos {
			repoNames[j] = r.Name
		}

		prStr := ""
		if sess.PR && sess.PRNumber != nil {
			prStr = fmt.Sprintf("#%d", *sess.PRNumber)
		}

		_ = currItem == i
		rows = append(rows, table.Row{
			sess.Name,
			strings.Join(repoNames, ", "),
			prStr,
		})
	}
	if rows == nil {
		rows = []table.Row{}
	}
	return rows
}

func (m *Model) getFiltered() []worktree.SessionEntry {
	if m.SearchValue == "" {
		return m.Sessions
	}
	var out []worktree.SessionEntry
	for _, e := range m.Sessions {
		if strings.Contains(e.Session.Name, m.SearchValue) {
			out = append(out, e)
		}
	}
	return out
}

func (m *Model) getCurrEntry() *worktree.SessionEntry {
	filtered := m.getFiltered()
	idx := m.Table.GetCurrItem()
	if idx < 0 || idx >= len(filtered) {
		return nil
	}
	return &filtered[idx]
}

func (m *Model) GetCurrRow() data.RowData {
	e := m.getCurrEntry()
	if e == nil {
		return nil
	}
	return &RowData{Entry: *e}
}

func (m *Model) NumRows() int         { return len(m.Sessions) }
func (m *Model) GetTotalCount() int   { return len(m.Sessions) }
func (m Model) GetItemSingularForm() string { return "Session" }
func (m Model) GetItemPluralForm() string   { return "Sessions" }
func (m *Model) SetIsLoading(val bool) {
	m.IsLoading = val
	m.Table.SetIsLoading(val)
}
func (m *Model) GetPagerContent() string { return "" }
func (m *Model) ResetRows()              { m.Sessions = nil }

func (m *Model) FetchNextPageSectionRows() []tea.Cmd {
	if m == nil {
		return nil
	}
	// Sessions are local — no pagination, no spinner, silent reload
	return []tea.Cmd{m.loadSessionsCmd()}
}

func (m *Model) resolveStore() string {
	if m.Ctx.Config.Worktrees.Store != "" {
		return worktree.ExpandTilde(m.Ctx.Config.Worktrees.Store)
	}
	if cfg, err := worktree.LoadWtConfig(); err == nil && cfg.Store != "" {
		return cfg.Store
	}
	return worktree.DefaultStore()
}

func (m *Model) loadSessionsCmd() tea.Cmd {
	store := m.resolveStore()
	return func() tea.Msg {
		return sessionsLoadedMsg{Sessions: worktree.ListSessions(store)}
	}
}

func (m *Model) openSessionCmd(entry worktree.SessionEntry) tea.Cmd {
	wtCfg := m.Ctx.Config.Worktrees
	taskId := fmt.Sprintf("wt_open_%s", entry.Session.Name)
	startCmd := m.Ctx.StartTask(context.Task{
		Id:           taskId,
		StartText:    fmt.Sprintf("Opening %s...", entry.Session.Name),
		FinishedText: fmt.Sprintf("Opened %s", entry.Session.Name),
		State:        context.TaskStart,
	})
	return tea.Batch(startCmd, func() tea.Msg {
		repoPaths := make([]string, len(entry.Session.Repos))
		for i, r := range entry.Session.Repos {
			repoPaths[i] = r.Worktree
		}
		cfg := worktree.PaneConfig{
			SessionDir:  entry.Dir,
			RepoPaths:   repoPaths,
			SessionName: entry.Session.Name,
			IDE:         wtCfg.IDE,
			IdeCmd:      wtCfg.IdeCmd,
		}
		if err := worktree.OpenInITerm2(cfg); err != nil {
			return constants.TaskFinishedMsg{SectionId: m.Id, SectionType: SectionType, TaskId: taskId, Err: err}
		}
		return constants.TaskFinishedMsg{SectionId: m.Id, SectionType: SectionType, TaskId: taskId}
	})
}

func (m *Model) deleteSessionCmd(entry worktree.SessionEntry) tea.Cmd {
	store := m.resolveStore()
	taskId := fmt.Sprintf("wt_delete_%s", entry.Session.Name)
	startCmd := m.Ctx.StartTask(context.Task{
		Id:           taskId,
		StartText:    fmt.Sprintf("Deleting %s...", entry.Session.Name),
		FinishedText: fmt.Sprintf("Deleted %s", entry.Session.Name),
		State:        context.TaskStart,
	})
	return tea.Batch(startCmd, func() tea.Msg {
		for _, repo := range entry.Session.Repos {
			git.RemoveWorktree(repo.Root, repo.Worktree) //nolint:errcheck
			git.PruneWorktrees(repo.Root)
		}
		os.RemoveAll(entry.Dir) //nolint:errcheck
		return constants.TaskFinishedMsg{
			SectionId:   m.Id,
			SectionType: SectionType,
			TaskId:      taskId,
			Msg:         sessionsLoadedMsg{Sessions: worktree.ListSessions(store)},
		}
	})
}

// parseNewInput parses "branch" or "branch:repo1,repo2" input.
func parseNewInput(input string) (branch string, repos []string) {
	parts := strings.SplitN(input, ":", 2)
	branch = strings.TrimSpace(parts[0])
	if len(parts) == 2 {
		for _, r := range strings.Split(parts[1], ",") {
			r = strings.TrimSpace(r)
			if r != "" {
				repos = append(repos, r)
			}
		}
	}
	return
}

func (m *Model) createSessionCmd(name string, repoFilter []string) tea.Cmd {
	store := m.resolveStore()
	wtCfg := m.Ctx.Config.Worktrees
	taskId := fmt.Sprintf("wt_create_%s", name)
	startCmd := m.Ctx.StartTask(context.Task{
		Id:           taskId,
		StartText:    fmt.Sprintf("Creating worktree %s...", name),
		FinishedText: fmt.Sprintf("Created worktree %s", name),
		State:        context.TaskStart,
	})

	// Build set of repos to use — empty filter means all repos
	allowedRepos := make(map[string]bool, len(repoFilter))
	for _, r := range repoFilter {
		allowedRepos[r] = true
	}

	return tea.Batch(startCmd, func() tea.Msg {
		slug := strings.NewReplacer("/", "-", " ", "-").Replace(name)
		sessionDir := filepath.Join(store, slug)
		var sessionRepos []worktree.SessionRepo
		repoPaths := []string{}

		for alias, rp := range wtCfg.Repos {
			if len(allowedRepos) > 0 && !allowedRepos[alias] {
				continue
			}
			repoPath := worktree.ExpandTilde(rp)
			wtPath := filepath.Join(sessionDir, alias)
			base := git.GetDefaultBranch(repoPath)
			git.FetchBranch(repoPath, base) //nolint:errcheck

			var addErr error
			if git.BranchExists(repoPath, name) {
				addErr = git.AddExistingWorktree(repoPath, wtPath, name)
			} else {
				git.FetchBranch(repoPath, base) //nolint:errcheck
				addErr = git.AddWorktree(repoPath, wtPath, name)
			}
			if addErr != nil {
				continue
			}
			sessionRepos = append(sessionRepos, worktree.SessionRepo{
				Name:     alias,
				Root:     repoPath,
				Worktree: wtPath,
			})
			repoPaths = append(repoPaths, wtPath)
		}

		if len(sessionRepos) == 0 {
			return constants.TaskFinishedMsg{
				SectionId:   m.Id,
				SectionType: SectionType,
				TaskId:      taskId,
				Err:         fmt.Errorf("failed to create worktree in any repo — check Worktrees.Repos config"),
			}
		}

		sess := &worktree.Session{
			Name:      name,
			Branch:    name,
			CreatedAt: time.Now(),
			Repos:     sessionRepos,
		}
		if err := worktree.WriteSession(sessionDir, sess); err != nil {
			return constants.TaskFinishedMsg{SectionId: m.Id, SectionType: SectionType, TaskId: taskId, Err: err}
		}

		worktree.OpenInITerm2(worktree.PaneConfig{ //nolint:errcheck
			SessionDir:  sessionDir,
			RepoPaths:   repoPaths,
			SessionName: name,
			IDE:         wtCfg.IDE,
			IdeCmd:      wtCfg.IdeCmd,
		})

		return constants.TaskFinishedMsg{
			SectionId:   m.Id,
			SectionType: SectionType,
			TaskId:      taskId,
			Msg:         sessionsLoadedMsg{Sessions: worktree.ListSessions(store)},
		}
	})
}

func (m *Model) GetPromptConfirmation() string {
	if !m.IsPromptConfirmationShown {
		return ""
	}
	var prompt string
	switch m.PromptConfirmationAction {
	case "new":
		prompt = "branch[:repo1,repo2] (empty repos = all): "
	case "delete":
		prompt = "Delete session and worktrees? (Y/n) "
	}
	m.PromptConfirmationBox.SetPrompt(prompt)
	return m.Ctx.Styles.ListViewPort.PagerStyle.Render(m.PromptConfirmationBox.View())
}

// FetchAllSections creates the single worktrees section and triggers a load.
func FetchAllSections(ctx *context.ProgramContext) ([]section.Section, tea.Cmd) {
	wtCfg := config.WorktreeConfig{}
	if ctx.Config != nil {
		wtCfg = ctx.Config.Worktrees
	}
	m := NewModel(0, ctx, wtCfg)
	m.SetIsLoading(true)
	return []section.Section{&m}, m.loadSessionsCmd()
}
