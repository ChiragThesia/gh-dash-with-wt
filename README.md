# gh-dash + Worktrees

A fork of [dlvhdr/gh-dash](https://github.com/dlvhdr/gh-dash) with native git worktree management built in.

> **Credit:** All core functionality is from the excellent [gh-dash](https://github.com/dlvhdr/gh-dash) project by [@dlvhdr](https://github.com/dlvhdr). This fork adds worktree management on top — nothing else is changed.

---

## What's added

### PR view — worktree indicator

Every PR row shows a worktree status indicator alongside the existing CI/review columns:

- `⌂` — a local worktree session exists for this PR
- `·` — no local session

**Keys in PR view:**

| Key | Action |
|-----|--------|
| `z` | Create worktree for this PR (or open it if it already exists) |
| `Z` | Delete the worktree for this PR |
| `n` | New standalone worktree (jumps to Worktrees tab) |

Worktrees are **automatically deleted** when a PR merges or closes.

### Worktrees tab (5th view)

Press `s` to cycle views: **PRs → Issues → Worktrees → Notifications**

The Worktrees tab lists all sessions — PR-linked and standalone:

| Key | Action |
|-----|--------|
| `z` | Open session in iTerm2 |
| `Z` | Delete session and all its worktrees |
| `n` | New session (`branch` or `branch:repo1,repo2`) |
| `s` | Cycle back to PRs view |

Selecting a session shows a sidebar with: branch, repos, PR link, created date.

### iTerm2 integration

When opening a worktree session:
- Automatically targets the first **non-hotkey** iTerm2 window (skips floating panels)
- Left pane: `claude` at session root with `--add-dir` for all repos
- Right pane: `nvim .` (or configured IDE)
- Switches to an existing tab if the session is already open

---

## Setup

### Prerequisites

- [gh CLI](https://cli.github.com/) installed and authenticated
- Go 1.21+
- iTerm2 (for pane management)

### Install

```bash
git clone git@code.devsnc.com:chirag-thesia/gh-dash-with-wt.git
cd gh-dash-with-wt
go build .
gh ext remove dash 2>/dev/null
gh ext install .
```

### Setup for code.devsnc.com

1. Authenticate gh CLI with code.devsnc.com:

```bash
gh auth login --hostname code.devsnc.com
```

2. Add an alias in your `.zshrc` so `gh-dash` always uses code.devsnc.com and your config:

```bash
alias gh-dash='GH_HOST=code.devsnc.com GH_DASH_CONFIG=~/.config/gh-dash/config.yml gh dash'
```

3. Reload:

```bash
source ~/.zshrc
```

4. Run from your home directory (not inside this repo) to avoid loading the local `.gh-dash.yml`):

```bash
cd ~ && gh-dash
```

### Config

Add a `worktrees:` block to `~/.config/gh-dash/config.yml`:

```yaml
worktrees:
  store: ~/path/to/your/worktree/store   # where sessions are saved on disk
  ide: nvim                              # nvim | vscode | cursor | zed | none
  repos:
    dcg-ui: ~/Desktop/sn-dev/dcg/dcg-ui
    dcg-core: ~/Desktop/sn-dev/dcg/dcg-core
    # add all repos you work across

repoPaths:
  dev/dcg-ui: ~/Desktop/sn-dev/dcg/dcg-ui
  dev/dcg-core: ~/Desktop/sn-dev/dcg/dcg-core
  # format: org/repo: local/path
  # used by z key to find the local repo for a given PR
```

> The `store` path is compatible with the [wt CLI](https://github.com/your-org/wt) — point both at the same directory and sessions are shared between the two tools.

### iTerm2 floating window

If you run `gh-dash` inside a tmux session in an iTerm2 hotkey window, set your profile command to:

```
/bin/zsh -i -c '/opt/homebrew/bin/tmux new-session \; split-window -h \; send-keys -t 0 "taskwarrior-tui" Enter \; send-keys -t 1 "gh-dash" Enter'
```

The worktree open command always targets the first **non-hotkey** window, so new sessions open in your main dev window regardless of where `gh-dash` is running.

---

## Creating worktrees

**From PR view** — press `z` on any PR:
- Fetches the PR branch
- Creates a worktree in the matching repo (via `repoPaths`)
- Also creates worktrees in any other repos from `Worktrees.Repos` where the branch exists
- Opens the session in iTerm2

**From Worktrees tab** — press `n`:
```
branch name:    feat/my-feature
                feat/my-feature:dcg-core,dcg-ui   # specific repos only
```

Empty repo list = creates in all repos from `Worktrees.Repos`.

---

## Under the hood

All original gh-dash internals unchanged. Additions:

- `internal/worktree/` — session manifest CRUD, config loading, iTerm2 AppleScript
- `internal/git/git.go` — extended with worktree ops (`AddWorktree`, `RemoveWorktree`, `FetchPRRef`, etc.)
- `internal/tui/components/worktreesection/` — the Worktrees tab component
- `internal/tui/components/prssection/` — session cross-reference, lifecycle hooks
- `internal/tui/components/prrow/` — `⌂` indicator column
- `internal/config/parser.go` — `WorktreeConfig` struct

---

## Credits

- [dlvhdr/gh-dash](https://github.com/dlvhdr/gh-dash) — the entire foundation. Go support the original project.
- Built with [bubbletea](https://github.com/charmbracelet/bubbletea), [lipgloss](https://github.com/charmbracelet/lipgloss), [gh CLI](https://github.com/cli/cli)
