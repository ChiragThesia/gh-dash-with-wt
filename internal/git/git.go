package git

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"

	gitm "github.com/aymanbagabas/git-module"

	"github.com/dlvhdr/gh-dash/v4/internal/utils"
)

// Extends git.Repository
type Repo struct {
	gitm.Repository
	Origin         string
	Remotes        []string
	Branches       []Branch
	HeadBranchName string
	Status         gitm.NameStatus
}

type Branch struct {
	Name          string
	LastUpdatedAt *time.Time
	CreatedAt     *time.Time
	LastCommitMsg *string
	CommitsAhead  int
	CommitsBehind int
	IsCheckedOut  bool
	Remotes       []string
}

func GetOriginUrl(dir string) (string, error) {
	repo, err := gitm.Open(dir)
	if err != nil {
		return "", err
	}
	remotes, err := repo.Remotes()
	if err != nil {
		return "", err
	}

	for _, remote := range remotes {
		if remote != "origin" {
			continue
		}

		urls, err := gitm.RemoteGetURL(dir, remote)
		if err != nil || len(urls) == 0 {
			return "", err
		}
		return urls[0], nil
	}

	return "", errors.New("no origin remote found")
}

func GetRepo(dir string) (*Repo, error) {
	repo, err := gitm.Open(dir)
	if err != nil {
		return nil, err
	}

	bNames, err := repo.Branches()
	if err != nil {
		return nil, err
	}

	headRef, err := repo.RevParse("HEAD", gitm.RevParseOptions{
		CommandOptions: gitm.CommandOptions{Args: []string{"--abbrev-ref"}},
	})
	if err != nil {
		return nil, err
	}
	status, err := getUnstagedStatus(repo)
	if err != nil {
		return nil, err
	}

	branches := make([]Branch, len(bNames))
	for i, b := range bNames {
		var updatedAt *time.Time
		var lastCommitMsg *string
		isHead := b == headRef
		commits, err := gitm.Log(dir, b, gitm.LogOptions{MaxCount: 1})
		if err == nil && len(commits) > 0 {
			updatedAt = &commits[0].Committer.When
			lastCommitMsg = utils.StringPtr(commits[0].Summary())
		}
		commitsAhead, err := repo.RevListCount([]string{fmt.Sprintf("origin/%s..%s", b, b)})
		if err != nil {
			commitsAhead = 0
		}
		commitsBehind, err := repo.RevListCount([]string{fmt.Sprintf("%s..origin/%s", b, b)})
		if err != nil {
			commitsBehind = 0
		}
		remotes, _ := repo.RemoteGetURL(b)
		branches[i] = Branch{
			Name:          b,
			LastUpdatedAt: updatedAt,
			CreatedAt:     updatedAt,
			IsCheckedOut:  isHead,
			Remotes:       remotes,
			LastCommitMsg: lastCommitMsg,
			CommitsAhead:  int(commitsAhead),
			CommitsBehind: int(commitsBehind),
		}
	}
	sort.Slice(branches, func(i, j int) bool {
		if branches[j].LastUpdatedAt == nil || branches[i].LastUpdatedAt == nil {
			return false
		}
		return branches[i].LastUpdatedAt.After(*branches[j].LastUpdatedAt)
	})

	headBranch, err := repo.SymbolicRef()
	if err != nil {
		return nil, err
	}
	headBranch, _ = strings.CutPrefix(headBranch, gitm.RefsHeads)

	remotes, err := repo.Remotes(
		gitm.RemotesOptions{CommandOptions: gitm.CommandOptions{Args: []string{"show"}}},
	)
	if err != nil {
		return nil, err
	}
	origin, err := gitm.RemoteGetURL(dir, "origin", gitm.RemoteGetURLOptions{All: true})
	if err != nil {
		return nil, err
	}

	return &Repo{
		Repository: *repo, Origin: origin[0], Remotes: remotes,
		HeadBranchName: headBranch, Branches: branches, Status: status,
	}, nil
}

func GetStatus(dir string) (gitm.NameStatus, error) {
	repo, err := gitm.Open(dir)
	if err != nil {
		return gitm.NameStatus{}, err
	}
	return getUnstagedStatus(repo)
}

// test
func getUnstagedStatus(repo *gitm.Repository) (gitm.NameStatus, error) {
	cmd := gitm.NewCommand("diff", "HEAD", "--name-status")
	stdout, err := cmd.RunInDir(repo.Path())
	if err != nil {
		return gitm.NameStatus{}, err
	}
	status := gitm.NameStatus{}
	scanner := bufio.NewScanner(bytes.NewReader(stdout))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}

		switch fields[0][0] {
		case 'A':
			status.Added = append(status.Added, fields[1])
		case 'D':
			status.Removed = append(status.Removed, fields[1])
		case 'M':
			status.Modified = append(status.Modified, fields[1])
		}
	}
	return status, err
}

func FetchRepo(dir string) (*Repo, error) {
	repo, err := gitm.Open(dir)
	if err != nil {
		return nil, err
	}
	err = repo.Fetch(
		gitm.FetchOptions{CommandOptions: gitm.CommandOptions{Args: []string{"--all"}}},
	)
	if err != nil {
		return nil, err
	}
	return GetRepo(dir)
}

func GetRepoInPwd() (*gitm.Repository, error) {
	return gitm.Open(".")
}

func GetRepoShortName(url string) string {
	r, _ := strings.CutPrefix(url, "https://github.com/")
	r, _ = strings.CutSuffix(r, ".git")
	return r
}

// runGitCmd runs a git command in dir and returns combined output + error.
// Used for worktree operations not covered by the gitm library.
func runGitCmd(dir string, args ...string) (string, error) {
	cmdArgs := append([]string{"-C", dir}, args...)
	out, err := exec.Command("git", cmdArgs...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// GetDefaultBranch returns the default branch for the repo at dir by reading
// origin/HEAD, falling back to main → master → develop.
func GetDefaultBranch(dir string) string {
	out, err := runGitCmd(dir, "symbolic-ref", "refs/remotes/origin/HEAD")
	if err == nil && out != "" {
		parts := strings.Split(out, "/")
		return parts[len(parts)-1]
	}
	for _, b := range []string{"main", "master", "develop"} {
		if _, err := runGitCmd(dir, "rev-parse", "--verify", "refs/heads/"+b); err == nil {
			return b
		}
	}
	return "main"
}

// BranchExists reports whether a local branch exists in the repo at dir.
func BranchExists(dir, branch string) bool {
	_, err := runGitCmd(dir, "rev-parse", "--verify", "refs/heads/"+branch)
	return err == nil
}

// FetchBranch fetches a single branch from origin.
func FetchBranch(dir, branch string) error {
	_, err := runGitCmd(dir, "fetch", "origin", branch, "--quiet")
	return err
}

// FetchPRRef fetches a GitHub PR ref into FETCH_HEAD only (no local branch created).
func FetchPRRef(dir string, prNumber int) error {
	ref := fmt.Sprintf("pull/%d/head", prNumber)
	_, err := runGitCmd(dir, "fetch", "origin", ref)
	return err
}

// AddWorktree creates a new branch from FETCH_HEAD and adds a worktree at path.
func AddWorktree(repoDir, worktreePath, branch string) error {
	out, err := runGitCmd(repoDir, "worktree", "add", "-b", branch, worktreePath, "FETCH_HEAD")
	if err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	return nil
}

// AddExistingWorktree adds a worktree for an existing local branch.
// --force allows checkout even if branch is already checked out in the main worktree.
func AddExistingWorktree(repoDir, worktreePath, branch string) error {
	out, err := runGitCmd(repoDir, "worktree", "add", "--force", worktreePath, branch)
	if err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	return nil
}

// RemoveWorktree force-removes a worktree.
func RemoveWorktree(repoDir, worktreePath string) error {
	_, err := runGitCmd(repoDir, "worktree", "remove", "--force", worktreePath)
	return err
}

// PruneWorktrees removes stale worktree admin files from the repo.
func PruneWorktrees(repoDir string) {
	runGitCmd(repoDir, "worktree", "prune") //nolint:errcheck
}

// WorktreeDirtyCount returns the number of modified/untracked lines in the worktree.
func WorktreeDirtyCount(worktreeDir string) int {
	out, err := runGitCmd(worktreeDir, "status", "--porcelain")
	if err != nil || strings.TrimSpace(out) == "" {
		return 0
	}
	return len(strings.Split(strings.TrimSpace(out), "\n"))
}
