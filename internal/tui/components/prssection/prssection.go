package prssection

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/log/v2"

	"github.com/dlvhdr/gh-dash/v4/internal/config"
	"github.com/dlvhdr/gh-dash/v4/internal/data"
	"github.com/dlvhdr/gh-dash/v4/internal/git"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/common"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/prrow"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/section"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/table"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/components/tasks"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/constants"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/context"
	"github.com/dlvhdr/gh-dash/v4/internal/tui/keys"
	"github.com/dlvhdr/gh-dash/v4/internal/utils"
	"github.com/dlvhdr/gh-dash/v4/internal/worktree"
)

const SectionType = "pr"

type sessionsLoadedMsg struct {
	Sessions []worktree.SessionEntry
}

type Model struct {
	section.BaseModel
	Prs      []prrow.Data
	Sessions []worktree.SessionEntry
}

func NewModel(
	id int,
	ctx *context.ProgramContext,
	cfg config.PrsSectionConfig,
	lastUpdated time.Time,
	createdAt time.Time,
) Model {
	m := Model{}
	m.BaseModel = section.NewModel(
		ctx,
		section.NewSectionOptions{
			Id:          id,
			Config:      cfg.ToSectionConfig(),
			Type:        SectionType,
			Columns:     GetSectionColumns(cfg, ctx),
			Singular:    m.GetItemSingularForm(),
			Plural:      m.GetItemPluralForm(),
			LastUpdated: lastUpdated,
			CreatedAt:   createdAt,
		},
	)
	m.Prs = []prrow.Data{}

	return m
}

func (m *Model) Update(msg tea.Msg) (section.Section, tea.Cmd) {
	var cmd tea.Cmd
	var err error

	switch msg := msg.(type) {
	case tea.KeyMsg:

		if m.IsSearchFocused() {
			switch msg.String() {
			case "ctrl+c", "esc":
				m.SearchBar.SetValue(m.SearchValue)
				blinkCmd := m.SetIsSearching(false)
				return m, blinkCmd

			case "enter":
				m.SearchValue = m.SearchBar.Value()
				m.SyncSmartFilterWithSearchValue()
				m.SetIsSearching(false)
				m.ResetRows()
				return m, tea.Batch(m.FetchNextPageSectionRows()...)
			}

			break
		}

		if m.IsPromptConfirmationFocused() {
			switch msg.String() {
			case "ctrl+c", "esc":
				m.PromptConfirmationBox.Reset()
				cmd = m.SetIsPromptConfirmationShown(false)
				return m, cmd

			case "enter":
				input := m.PromptConfirmationBox.Value()
				action := m.GetPromptConfirmationAction()
				pr := m.GetCurrRow()
				sid := tasks.SectionIdentifier{Id: m.Id, Type: SectionType}
				if (action == "add-repo" || action == "remove-repo") && input != "" {
					if prData, ok := pr.(*prrow.Data); ok && prData.Primary != nil {
						if s := worktree.FindByBranch(m.Sessions, prData.Primary.HeadRefName, prData.Primary.Number); s != nil {
							var repoNames []string
							for _, r := range strings.Split(input, ",") {
								r = strings.TrimSpace(r)
								if r != "" {
									repoNames = append(repoNames, r)
								}
							}
							if len(repoNames) > 0 {
								if action == "add-repo" {
									cmd = m.addReposCmd(*s, repoNames)
								} else {
									cmd = m.removeReposCmd(*s, repoNames)
								}
							}
						}
					}
				} else if input == "" || input == "Y" || input == "y" {
					switch action {
					case "close":
						cmd = tasks.ClosePR(m.Ctx, sid, pr)
					case "reopen":
						cmd = tasks.ReopenPR(m.Ctx, sid, pr)
					case "ready":
						cmd = tasks.PRReady(m.Ctx, sid, pr)
					case "merge":
						cmd = tasks.MergePR(m.Ctx, sid, pr)
					case "update":
						cmd = tasks.UpdatePR(m.Ctx, sid, pr)
					case "approveWorkflows":
						cmd = tasks.ApproveWorkflows(m.Ctx, sid, pr)
					}
				}

				m.PromptConfirmationBox.Reset()
				blinkCmd := m.SetIsPromptConfirmationShown(false)

				return m, tea.Batch(cmd, blinkCmd)
			}

			break
		}

		switch {
		case key.Matches(msg, keys.PRKeys.Diff):
			cmd = m.diff()

		case key.Matches(msg, keys.PRKeys.ToggleSmartFiltering):
			before := m.IsFilteredByCurrentRemote

			// If we're filtering by the current repo - we want to remove it
			// If there's no repo filter we want to add the current repo filter.
			if m.HasCurrentRepoNameInConfiguredFilter() || !m.HasRepoNameInConfiguredFilter() {
				m.IsFilteredByCurrentRemote = !before
			}
			log.Debug(
				"toggled smart filtering",
				"before",
				before,
				"after",
				m.IsFilteredByCurrentRemote,
			)
			searchValue := m.GetSearchValue()
			if m.SearchValue != searchValue {
				m.SearchValue = searchValue
				m.SearchBar.SetValue(searchValue)
				m.SetIsSearching(false)
				m.ResetRows()
				return m, tea.Batch(m.FetchNextPageSectionRows()...)
			}

		case key.Matches(msg, keys.PRKeys.Checkout):
			cmd, err = m.checkout()
			if err != nil {
				m.Ctx.Error = err
			}

		case key.Matches(msg, keys.PRKeys.WatchChecks):
			cmd = m.watchChecks()

		case key.Matches(msg, keys.PRKeys.Worktree):
			cmd = m.worktreeToggleCmd()

		case key.Matches(msg, keys.PRKeys.WorktreeDelete):
			cmd = m.worktreeDeleteCurrentCmd()

		case key.Matches(msg, keys.PRKeys.WorktreeAddRepo):
			if row := m.GetCurrRow(); row != nil {
				if prData, ok := row.(*prrow.Data); ok && prData.Primary != nil {
					if worktree.FindByBranch(m.Sessions, prData.Primary.HeadRefName, prData.Primary.Number) != nil {
						m.SetPromptConfirmationAction("add-repo")
						cmd = m.SetIsPromptConfirmationShown(true)
					}
				}
			}

		case key.Matches(msg, keys.PRKeys.WorktreeRemoveRepo):
			if row := m.GetCurrRow(); row != nil {
				if prData, ok := row.(*prrow.Data); ok && prData.Primary != nil {
					if worktree.FindByBranch(m.Sessions, prData.Primary.HeadRefName, prData.Primary.Number) != nil {
						m.SetPromptConfirmationAction("remove-repo")
						cmd = m.SetIsPromptConfirmationShown(true)
					}
				}
			}
		}

	case tasks.UpdatePRMsg:
		for i, currPr := range m.Prs {
			if currPr.Primary.Number != msg.PrNumber {
				continue
			}

			if msg.IsClosed != nil {
				if *msg.IsClosed {
					currPr.Primary.State = "CLOSED"
				} else {
					currPr.Primary.State = "OPEN"
				}
			}
			if msg.NewComment != nil {
				currPr.Enriched.Comments.Nodes = append(
					currPr.Enriched.Comments.Nodes, *msg.NewComment)
			}
			if msg.AddedAssignees != nil {
				currPr.Primary.Assignees.Nodes = addAssignees(
					currPr.Primary.Assignees.Nodes, msg.AddedAssignees.Nodes)
			}
			if msg.RemovedAssignees != nil {
				currPr.Primary.Assignees.Nodes = removeAssignees(
					currPr.Primary.Assignees.Nodes, msg.RemovedAssignees.Nodes)
			}
			if msg.Labels != nil {
				currPr.Primary.Labels.Nodes = msg.Labels.Nodes
			}
			if msg.ReadyForReview != nil && *msg.ReadyForReview {
				currPr.Primary.IsDraft = false
			}
			if msg.IsMerged != nil && *msg.IsMerged {
				currPr.Primary.State = "MERGED"
				currPr.Primary.Mergeable = ""
			}
			m.Prs[i] = currPr
			m.SetIsLoading(false)
			m.Table.SetRows(m.BuildRows())
			// Auto-cleanup worktree when PR merges or closes via UI action
			isNowTerminal := (msg.IsMerged != nil && *msg.IsMerged) || (msg.IsClosed != nil && *msg.IsClosed)
			if isNowTerminal {
				if s := worktree.FindByBranch(m.Sessions, currPr.Primary.HeadRefName, currPr.Primary.Number); s != nil {
					cmd = tea.Batch(cmd, m.deleteWorktreeCmd(*s), m.loadSessionsCmd())
				}
			}
			break
		}

	case SectionPullRequestsFetchedMsg:
		if m.LastFetchTaskId == msg.TaskId {
			prevPrs := m.Prs
			if m.PageInfo != nil {
				m.Prs = append(m.Prs, msg.Prs...)
			} else {
				m.Prs = msg.Prs
			}
			m.TotalCount = msg.TotalCount
			m.PageInfo = &msg.PageInfo
			m.SetIsLoading(false)
			m.Table.SetRows(m.BuildRows())
			m.Table.UpdateLastUpdated(time.Now())
			m.UpdateTotalItemsCount(m.TotalCount)
			for _, deleteCmd := range m.cleanupTransitionedPRWorktrees(prevPrs, msg.Prs) {
				cmd = tea.Batch(cmd, deleteCmd)
			}
			cmd = tea.Batch(cmd, m.loadSessionsCmd())
		}

	case sessionsLoadedMsg:
		m.Sessions = msg.Sessions
		m.Table.SetRows(m.BuildRows())
	}

	search, searchCmd := m.SearchBar.Update(msg)
	m.Table.SetRows(m.BuildRows())
	m.SearchBar = search

	prompt, promptCmd := m.PromptConfirmationBox.Update(msg)
	m.PromptConfirmationBox = prompt

	table, tableCmd := m.Table.Update(msg)
	m.Table = table

	return m, tea.Batch(cmd, searchCmd, promptCmd, tableCmd)
}

func (m *Model) EnrichPR(data data.EnrichedPullRequestData) {
	for i, currPr := range m.Prs {
		if currPr.Primary.Number != data.Number {
			continue
		}

		m.Prs[i].IsEnriched = true
		m.Prs[i].Enriched = data
	}
}

func GetSectionColumns(
	cfg config.PrsSectionConfig,
	ctx *context.ProgramContext,
) []table.Column {
	dLayout := ctx.Config.Defaults.Layout.Prs
	sLayout := cfg.Layout

	updatedAtLayout := config.MergeColumnConfigs(
		dLayout.UpdatedAt,
		sLayout.UpdatedAt,
	)
	createdAtLayout := config.MergeColumnConfigs(
		dLayout.CreatedAt,
		sLayout.CreatedAt,
	)
	repoLayout := config.MergeColumnConfigs(dLayout.Repo, sLayout.Repo)
	titleLayout := config.MergeColumnConfigs(dLayout.Title, sLayout.Title)
	authorLayout := config.MergeColumnConfigs(dLayout.Author, sLayout.Author)
	assigneesLayout := config.MergeColumnConfigs(
		dLayout.Assignees,
		sLayout.Assignees,
	)
	baseLayout := config.MergeColumnConfigs(dLayout.Base, sLayout.Base)
	numCommentsLayout := config.MergeColumnConfigs(
		dLayout.NumComments,
		sLayout.NumComments,
	)
	reviewStatusLayout := config.MergeColumnConfigs(
		dLayout.ReviewStatus,
		sLayout.ReviewStatus,
	)
	stateLayout := config.MergeColumnConfigs(dLayout.State, sLayout.State)
	ciLayout := config.MergeColumnConfigs(dLayout.Ci, sLayout.Ci)
	labelsLayout := config.MergeColumnConfigs(dLayout.Labels, sLayout.Labels)
	linesLayout := config.MergeColumnConfigs(dLayout.Lines, sLayout.Lines)

	if !ctx.Config.Theme.Ui.Table.Compact {
		return []table.Column{
			{
				Title:  "",
				Width:  utils.IntPtr(3),
				Hidden: stateLayout.Hidden,
			},
			{
				Title:  "Title",
				Grow:   utils.BoolPtr(true),
				Hidden: titleLayout.Hidden,
			},
			{
				Title:  constants.LabelsIcon,
				Width:  labelsLayout.Width,
				Hidden: labelsLayout.Hidden,
			},
			{
				Title:  "Assignees",
				Width:  assigneesLayout.Width,
				Hidden: assigneesLayout.Hidden,
			},
			{
				Title:  "Base",
				Width:  baseLayout.Width,
				Hidden: baseLayout.Hidden,
			},
			{
				Title:  constants.CommentsIcon,
				Width:  utils.IntPtr(4),
				Hidden: numCommentsLayout.Hidden,
			},
			{
				Title:  "󰯢",
				Width:  utils.IntPtr(4),
				Hidden: reviewStatusLayout.Hidden,
			},
			{
				Title:  "",
				Width:  &ctx.Styles.PrSection.CiCellWidth,
				Grow:   new(bool),
				Hidden: ciLayout.Hidden,
			},
			{
				Title:  "",
				Width:  linesLayout.Width,
				Hidden: linesLayout.Hidden,
			},
			{
				Title:  "󱦻",
				Width:  updatedAtLayout.Width,
				Hidden: updatedAtLayout.Hidden,
			},
			{
				Title:  "󱡢",
				Width:  createdAtLayout.Width,
				Hidden: createdAtLayout.Hidden,
			},
			{
				Title: constants.WorktreeIcon,
				Width: utils.IntPtr(3),
			},
		}
	}

	return []table.Column{
		{
			Title:  "",
			Width:  utils.IntPtr(3),
			Hidden: stateLayout.Hidden,
		},
		{
			Title:  "",
			Width:  repoLayout.Width,
			Hidden: repoLayout.Hidden,
		},
		{
			Title:  "Title",
			Grow:   utils.BoolPtr(true),
			Hidden: titleLayout.Hidden,
		},
		{
			Title:  "Author",
			Width:  authorLayout.Width,
			Hidden: authorLayout.Hidden,
		},
		{
			Title:  constants.LabelsIcon,
			Width:  labelsLayout.Width,
			Hidden: labelsLayout.Hidden,
		},
		{
			Title:  "Assignees",
			Width:  assigneesLayout.Width,
			Hidden: assigneesLayout.Hidden,
		},
		{
			Title:  "Base",
			Width:  baseLayout.Width,
			Hidden: baseLayout.Hidden,
		},
		{
			Title:  constants.CommentsIcon,
			Width:  utils.IntPtr(4),
			Hidden: numCommentsLayout.Hidden,
		},
		{
			Title:  "󰯢",
			Width:  utils.IntPtr(4),
			Hidden: reviewStatusLayout.Hidden,
		},
		{
			Title:  "",
			Width:  &ctx.Styles.PrSection.CiCellWidth,
			Grow:   new(bool),
			Hidden: ciLayout.Hidden,
		},
		{
			Title:  "",
			Width:  linesLayout.Width,
			Hidden: linesLayout.Hidden,
		},
		{
			Title:  "󱦻",
			Width:  updatedAtLayout.Width,
			Hidden: updatedAtLayout.Hidden,
		},
		{
			Title:  "󱡢",
			Width:  createdAtLayout.Width,
			Hidden: createdAtLayout.Hidden,
		},
		{
			Title: constants.WorktreeIcon,
			Width: utils.IntPtr(3),
		},
	}
}

func (m Model) BuildRows() []table.Row {
	var rows []table.Row
	currItem := m.Table.GetCurrItem()
	for i, currPr := range m.Prs {
		hasWorktree := false
		if currPr.Primary != nil {
			hasWorktree = worktree.FindByBranch(m.Sessions, currPr.Primary.HeadRefName, currPr.Primary.Number) != nil
		}
		prModel := prrow.PullRequest{
			Ctx:            m.Ctx,
			Data:           &currPr,
			Columns:        m.Table.Columns,
			ShowAuthorIcon: m.ShowAuthorIcon,
			HasWorktree:    hasWorktree,
		}
		rows = append(
			rows,
			prModel.ToTableRow(currItem == i),
		)
	}

	if rows == nil {
		rows = []table.Row{}
	}

	return rows
}

func (m *Model) NumRows() int {
	return len(m.Prs)
}

type SectionPullRequestsFetchedMsg struct {
	Prs        []prrow.Data
	TotalCount int
	PageInfo   data.PageInfo
	TaskId     string
}

func (m *Model) GetCurrRow() data.RowData {
	idx := m.Table.GetCurrItem()
	if idx < 0 || idx >= len(m.Prs) {
		return nil
	}
	pr := m.Prs[idx]
	return &pr
}

func (m *Model) FetchNextPageSectionRows() []tea.Cmd {
	if m == nil {
		return nil
	}

	if m.PageInfo != nil && !m.PageInfo.HasNextPage {
		return nil
	}

	var cmds []tea.Cmd

	startCursor := time.Now().String()
	if m.PageInfo != nil {
		startCursor = m.PageInfo.StartCursor
	}
	taskId := fmt.Sprintf("fetching_prs_%d_%s", m.Id, startCursor)
	isFirstFetch := m.LastFetchTaskId == ""
	m.LastFetchTaskId = taskId
	task := context.Task{
		Id:        taskId,
		StartText: fmt.Sprintf(`Fetching PRs for "%s"`, m.Config.Title),
		FinishedText: fmt.Sprintf(
			`PRs for "%s" have been fetched`,
			m.Config.Title,
		),
		State: context.TaskStart,
		Error: nil,
	}
	startCmd := m.Ctx.StartTask(task)
	cmds = append(cmds, startCmd)

	fetchCmd := func() tea.Msg {
		limit := m.Config.Limit
		if limit == nil {
			limit = &m.Ctx.Config.Defaults.PrsLimit
		}

		res, err := data.FetchPullRequests(m.GetFilters(), *limit, m.PageInfo)
		if err != nil {
			return constants.TaskFinishedMsg{
				SectionId:   m.Id,
				SectionType: m.Type,
				TaskId:      taskId,
				Err:         err,
			}
		}

		prs := make([]prrow.Data, 0)
		for _, pr := range res.Prs {
			prs = append(prs, prrow.Data{Primary: &pr})
		}
		return constants.TaskFinishedMsg{
			SectionId:   m.Id,
			SectionType: m.Type,
			TaskId:      taskId,
			Msg: SectionPullRequestsFetchedMsg{
				Prs:        prs,
				TotalCount: res.TotalCount,
				PageInfo:   res.PageInfo,
				TaskId:     taskId,
			},
		}
	}
	cmds = append(cmds, fetchCmd)
	cmds = append(cmds, m.loadSessionsCmd())

	m.IsLoading = true
	if isFirstFetch {
		m.SetIsLoading(true)
		cmds = append(cmds, m.Table.StartLoadingSpinner())
	}

	return cmds
}

func (m *Model) ResetRows() {
	m.Prs = nil
	m.BaseModel.ResetRows()
}

func FetchAllSections(
	ctx *context.ProgramContext,
	prs []section.Section,
) (sections []section.Section, fetchAllCmd tea.Cmd) {
	fetchPRsCmds := make([]tea.Cmd, 0, len(ctx.Config.PRSections))
	sections = make([]section.Section, 0, len(ctx.Config.PRSections))
	for i, sectionConfig := range ctx.Config.PRSections {
		sectionModel := NewModel(
			i+1, // 0 is the search section
			ctx,
			sectionConfig,
			time.Now(),
			time.Now(),
		)
		if len(prs) > 0 && len(prs) >= i+1 && prs[i+1] != nil {
			oldSection := prs[i+1].(*Model)
			sectionModel.Prs = oldSection.Prs
			sectionModel.LastFetchTaskId = oldSection.LastFetchTaskId
		}
		if sectionConfig.Layout.AuthorIcon.Hidden != nil {
			sectionModel.ShowAuthorIcon = !*sectionConfig.Layout.AuthorIcon.Hidden
		}
		sections = append(sections, &sectionModel)
		fetchPRsCmds = append(
			fetchPRsCmds,
			sectionModel.FetchNextPageSectionRows()...)
	}
	return sections, tea.Batch(fetchPRsCmds...)
}

func addAssignees(assignees, addedAssignees []data.Assignee) []data.Assignee {
	newAssignees := assignees
	for _, assignee := range addedAssignees {
		if !assigneesContains(newAssignees, assignee) {
			newAssignees = append(newAssignees, assignee)
		}
	}

	return newAssignees
}

func removeAssignees(
	assignees, removedAssignees []data.Assignee,
) []data.Assignee {
	newAssignees := []data.Assignee{}
	for _, assignee := range assignees {
		if !assigneesContains(removedAssignees, assignee) {
			newAssignees = append(newAssignees, assignee)
		}
	}

	return newAssignees
}

func assigneesContains(assignees []data.Assignee, assignee data.Assignee) bool {
	return slices.Contains(assignees, assignee)
}

func (m Model) GetItemSingularForm() string {
	return "PR"
}

func (m Model) GetItemPluralForm() string {
	return "PRs"
}

func (m Model) GetTotalCount() int {
	return m.TotalCount
}

func (m *Model) SetIsLoading(val bool) {
	m.IsLoading = val
	m.Table.SetIsLoading(val)
}

func (m Model) GetPagerContent() string {
	pagerContent := ""
	timeElapsed := utils.TimeElapsed(m.LastUpdated())
	if timeElapsed == "now" {
		timeElapsed = "just now"
	} else {
		timeElapsed = fmt.Sprintf("~%v ago", timeElapsed)
	}
	if m.TotalCount > 0 {
		pagerContent = fmt.Sprintf(
			"%v Updated %v • %v %v/%v (fetched %v)",
			constants.WaitingIcon,
			timeElapsed,
			m.SingularForm,
			m.Table.GetCurrItem()+1,
			m.TotalCount,
			len(m.Table.Rows),
		)
	}
	pager := m.Ctx.Styles.ListViewPort.PagerStyle.Render(pagerContent)
	return pager
}

// resolveStore returns the worktree store path from config, falling back to
// ~/.wt/config.json, then ~/.wt.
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

// worktreeToggleCmd creates a worktree for the current PR if none exists,
// or opens the existing one in iTerm2.
func (m *Model) worktreeToggleCmd() tea.Cmd {
	row := m.GetCurrRow()
	if row == nil {
		return nil
	}
	prData, ok := row.(*prrow.Data)
	if !ok || prData.Primary == nil {
		return nil
	}
	pr := prData.Primary
	if s := worktree.FindByBranch(m.Sessions, pr.HeadRefName, pr.Number); s != nil {
		return m.openWorktreeCmd(*s)
	}
	return m.createWorktreeCmd(pr)
}

func (m *Model) openWorktreeCmd(entry worktree.SessionEntry) tea.Cmd {
	wtCfg := m.Ctx.Config.Worktrees
	taskId := fmt.Sprintf("worktree_open_%s", entry.Session.Name)
	startCmd := m.Ctx.StartTask(context.Task{
		Id:           taskId,
		StartText:    fmt.Sprintf("Opening worktree for %s...", entry.Session.Name),
		FinishedText: fmt.Sprintf("Opened worktree for %s", entry.Session.Name),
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

func (m *Model) createWorktreeCmd(pr *data.PullRequestData) tea.Cmd {
	wtCfg := m.Ctx.Config.Worktrees
	store := m.resolveStore()
	repoPaths := m.Ctx.Config.RepoPaths
	taskId := fmt.Sprintf("worktree_create_%d", pr.Number)
	startCmd := m.Ctx.StartTask(context.Task{
		Id:           taskId,
		StartText:    fmt.Sprintf("Creating worktree for #%d %s...", pr.Number, pr.HeadRefName),
		FinishedText: fmt.Sprintf("Worktree created for #%d %s", pr.Number, pr.HeadRefName),
		State:        context.TaskStart,
	})

	return tea.Batch(startCmd, func() tea.Msg {
		repoName := pr.Repository.NameWithOwner
		repoPath, ok := common.GetRepoLocalPath(repoName, repoPaths)
		if !ok {
			return constants.ErrMsg{Err: fmt.Errorf(
				"no local path for %s — add it under repoPaths in config", repoName,
			)}
		}
		repoPath = worktree.ExpandTilde(repoPath)

		branchSlug := strings.NewReplacer("/", "-", " ", "-").Replace(pr.HeadRefName)
		sessionDir := filepath.Join(store, branchSlug)
		worktreePath := filepath.Join(sessionDir, filepath.Base(repoPath))

		fetchErr := git.FetchPRRef(repoPath, pr.Number)
		if fetchErr != nil {
			if fallbackErr := git.FetchBranch(repoPath, pr.HeadRefName); fallbackErr != nil {
				return constants.TaskFinishedMsg{SectionId: m.Id, SectionType: SectionType, TaskId: taskId,
					Err: fmt.Errorf("fetch failed: %w / %w", fetchErr, fallbackErr)}
			}
		}

		var addErr error
		if git.BranchExists(repoPath, pr.HeadRefName) {
			addErr = git.AddExistingWorktree(repoPath, worktreePath, pr.HeadRefName)
		} else {
			addErr = git.AddWorktree(repoPath, worktreePath, pr.HeadRefName)
		}
		if addErr != nil {
			return constants.TaskFinishedMsg{SectionId: m.Id, SectionType: SectionType, TaskId: taskId,
				Err: fmt.Errorf("git worktree add: %w", addErr)}
		}

		prNum := pr.Number
		prTitle := pr.Title
		sess := &worktree.Session{
			Name:      pr.HeadRefName,
			Branch:    pr.HeadRefName,
			CreatedAt: time.Now(),
			PR:        true,
			PRNumber:  &prNum,
			PRTitle:   &prTitle,
			PRRepo:    pr.Repository.NameWithOwner,
			PRState:   "OPEN",
			Repos: []worktree.SessionRepo{
				{Name: filepath.Base(repoPath), Root: repoPath, Worktree: worktreePath},
			},
		}

		repoPaths2 := []string{worktreePath}
		for alias, rp := range wtCfg.Repos {
			expanded := worktree.ExpandTilde(rp)
			if expanded == repoPath {
				continue
			}
			aliasWt := filepath.Join(sessionDir, alias)
			if git.BranchExists(expanded, pr.HeadRefName) {
				if err := git.AddExistingWorktree(expanded, aliasWt, pr.HeadRefName); err == nil {
					sess.Repos = append(sess.Repos, worktree.SessionRepo{
						Name: alias, Root: expanded, Worktree: aliasWt,
					})
					repoPaths2 = append(repoPaths2, aliasWt)
				}
			}
		}

		if err := worktree.WriteSession(sessionDir, sess); err != nil {
			return constants.TaskFinishedMsg{SectionId: m.Id, SectionType: SectionType, TaskId: taskId,
				Err: fmt.Errorf("write session: %w", err)}
		}

		paneCfg := worktree.PaneConfig{
			SessionDir:  sessionDir,
			RepoPaths:   repoPaths2,
			SessionName: pr.HeadRefName,
			IDE:         wtCfg.IDE,
			IdeCmd:      wtCfg.IdeCmd,
		}
		worktree.OpenInITerm2(paneCfg) //nolint:errcheck

		worktree.ListSessions(store) // reload sessions via separate msg
		return constants.TaskFinishedMsg{
			SectionId:   m.Id,
			SectionType: SectionType,
			TaskId:      taskId,
			Msg:         sessionsLoadedMsg{Sessions: worktree.ListSessions(store)},
		}
	})
}

func (m *Model) worktreeDeleteCurrentCmd() tea.Cmd {
	row := m.GetCurrRow()
	if row == nil {
		return nil
	}
	prData, ok := row.(*prrow.Data)
	if !ok || prData.Primary == nil {
		return nil
	}
	pr := prData.Primary
	s := worktree.FindByBranch(m.Sessions, pr.HeadRefName, pr.Number)
	if s == nil {
		return nil
	}
	return m.deleteWorktreeCmd(*s)
}

// cleanupTransitionedPRWorktrees returns delete commands for sessions whose PRs
// transitioned from OPEN to MERGED/CLOSED within the same in-memory list.
// Requires prevPrs to be non-nil (populated from a prior fetch), so it never
// fires on a fresh load. Safe because it only acts on PRs explicitly present
// in both lists — absent PRs are ignored (absent ≠ closed).
func (m *Model) cleanupTransitionedPRWorktrees(prevPrs, newPrs []prrow.Data) []tea.Cmd {
	if prevPrs == nil {
		return nil
	}
	var cmds []tea.Cmd
	for _, newPr := range newPrs {
		if newPr.Primary == nil {
			continue
		}
		isTerminal := newPr.Primary.State == "MERGED" || newPr.Primary.State == "CLOSED"
		if !isTerminal {
			continue
		}
		for _, old := range prevPrs {
			if old.Primary == nil || old.Primary.Number != newPr.Primary.Number {
				continue
			}
			if old.Primary.State == "OPEN" {
				if s := worktree.FindByBranch(m.Sessions, newPr.Primary.HeadRefName, newPr.Primary.Number); s != nil {
					cmds = append(cmds, m.deleteWorktreeCmd(*s))
				}
			}
		}
	}
	return cmds
}

func (m *Model) addReposCmd(entry worktree.SessionEntry, repoNames []string) tea.Cmd {
	store := m.resolveStore()
	wtCfg := m.Ctx.Config.Worktrees
	taskId := fmt.Sprintf("wt_addrepo_%s", entry.Session.Name)
	startCmd := m.Ctx.StartTask(context.Task{
		Id:           taskId,
		StartText:    fmt.Sprintf("Adding repos to %s...", entry.Session.Name),
		FinishedText: fmt.Sprintf("Added repos to %s", entry.Session.Name),
		State:        context.TaskStart,
	})
	existing := make(map[string]bool, len(entry.Session.Repos))
	for _, r := range entry.Session.Repos {
		existing[r.Name] = true
	}
	return tea.Batch(startCmd, func() tea.Msg {
		branch := entry.Session.Branch
		sess := entry.Session
		var added []string
		for _, alias := range repoNames {
			if existing[alias] {
				continue
			}
			rp, ok := wtCfg.Repos[alias]
			if !ok {
				continue
			}
			repoPath := worktree.ExpandTilde(rp)
			wtPath := filepath.Join(entry.Dir, alias)
			base := git.GetDefaultBranch(repoPath)
			git.FetchBranch(repoPath, base) //nolint:errcheck
			var addErr error
			if git.BranchExists(repoPath, branch) {
				addErr = git.AddExistingWorktree(repoPath, wtPath, branch)
			} else {
				addErr = git.AddWorktree(repoPath, wtPath, branch)
			}
			if addErr != nil {
				continue
			}
			sess.Repos = append(sess.Repos, worktree.SessionRepo{
				Name:     alias,
				Root:     repoPath,
				Worktree: wtPath,
			})
			added = append(added, wtPath)
		}
		if len(added) > 0 {
			if err := worktree.WriteSession(entry.Dir, &sess); err != nil {
				return constants.TaskFinishedMsg{SectionId: m.Id, SectionType: SectionType, TaskId: taskId, Err: err}
			}
			repoPaths := make([]string, len(sess.Repos))
			for i, r := range sess.Repos {
				repoPaths[i] = r.Worktree
			}
			worktree.OpenInITerm2(worktree.PaneConfig{ //nolint:errcheck
				SessionDir:  entry.Dir,
				RepoPaths:   repoPaths,
				SessionName: sess.Name,
				IDE:         wtCfg.IDE,
				IdeCmd:      wtCfg.IdeCmd,
			})
		}
		return constants.TaskFinishedMsg{
			SectionId:   m.Id,
			SectionType: SectionType,
			TaskId:      taskId,
			Msg:         sessionsLoadedMsg{Sessions: worktree.ListSessions(store)},
		}
	})
}

func (m *Model) removeReposCmd(entry worktree.SessionEntry, repoNames []string) tea.Cmd {
	store := m.resolveStore()
	taskId := fmt.Sprintf("wt_removerepo_%s", entry.Session.Name)
	startCmd := m.Ctx.StartTask(context.Task{
		Id:           taskId,
		StartText:    fmt.Sprintf("Removing repos from %s...", entry.Session.Name),
		FinishedText: fmt.Sprintf("Removed repos from %s", entry.Session.Name),
		State:        context.TaskStart,
	})
	toRemove := make(map[string]bool, len(repoNames))
	for _, r := range repoNames {
		toRemove[r] = true
	}
	return tea.Batch(startCmd, func() tea.Msg {
		sess := entry.Session
		var kept []worktree.SessionRepo
		for _, r := range sess.Repos {
			if toRemove[r.Name] {
				git.RemoveWorktree(r.Root, r.Worktree) //nolint:errcheck
				git.PruneWorktrees(r.Root)
			} else {
				kept = append(kept, r)
			}
		}
		sess.Repos = kept
		worktree.WriteSession(entry.Dir, &sess) //nolint:errcheck
		return constants.TaskFinishedMsg{
			SectionId:   m.Id,
			SectionType: SectionType,
			TaskId:      taskId,
			Msg:         sessionsLoadedMsg{Sessions: worktree.ListSessions(store)},
		}
	})
}

func (m *Model) deleteWorktreeCmd(entry worktree.SessionEntry) tea.Cmd {
	store := m.resolveStore()
	taskId := fmt.Sprintf("worktree_delete_%s", entry.Session.Name)
	startCmd := m.Ctx.StartTask(context.Task{
		Id:           taskId,
		StartText:    fmt.Sprintf("Deleting worktree for %s...", entry.Session.Name),
		FinishedText: fmt.Sprintf("Worktree deleted for %s", entry.Session.Name),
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
