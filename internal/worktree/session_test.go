package worktree_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dlvhdr/gh-dash/v4/internal/worktree"
)

func TestWriteReadSession(t *testing.T) {
	dir := t.TempDir()
	sess := &worktree.Session{
		Name:      "feat/my-feature",
		Branch:    "feat/my-feature",
		CreatedAt: time.Now().UTC().Truncate(time.Second),
		Repos: []worktree.SessionRepo{
			{Name: "dcg-core", Root: "/repos/dcg-core", Worktree: dir + "/dcg-core"},
		},
	}
	if err := worktree.WriteSession(dir, sess); err != nil {
		t.Fatal(err)
	}
	got, err := worktree.ReadSession(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != sess.Name {
		t.Errorf("Name = %q, want %q", got.Name, sess.Name)
	}
	if len(got.Repos) != 1 || got.Repos[0].Name != "dcg-core" {
		t.Errorf("Repos = %v", got.Repos)
	}
}

func TestListSessions(t *testing.T) {
	store := t.TempDir()
	for _, name := range []string{"feat-a", "feat-b"} {
		d := filepath.Join(store, name)
		os.MkdirAll(d, 0o755)
		worktree.WriteSession(d, &worktree.Session{
			Name: name, Branch: name, CreatedAt: time.Now(),
		})
	}
	os.MkdirAll(filepath.Join(store, "not-a-session"), 0o755)

	entries := worktree.ListSessions(store)
	if len(entries) != 2 {
		t.Errorf("len(entries) = %d, want 2", len(entries))
	}
}

func TestListSessionsEmptyStore(t *testing.T) {
	if worktree.ListSessions("/nonexistent/path") != nil {
		t.Error("expected nil for missing store")
	}
}

func TestFindByBranch(t *testing.T) {
	num := 42
	sessions := []worktree.SessionEntry{
		{Dir: "/store/feat-a", Session: worktree.Session{Name: "feat/a", Branch: "feat/a"}},
		{Dir: "/store/feat-b", Session: worktree.Session{Name: "feat/b", Branch: "feat/b", PRNumber: &num}},
	}

	got := worktree.FindByBranch(sessions, "feat/a", 0)
	if got == nil || got.Session.Branch != "feat/a" {
		t.Error("expected to find feat/a by branch name")
	}

	got = worktree.FindByBranch(sessions, "nonexistent", 42)
	if got == nil || got.Session.Branch != "feat/b" {
		t.Error("expected to find feat/b by PR number")
	}

	got = worktree.FindByBranch(sessions, "nonexistent", 99)
	if got != nil {
		t.Error("expected nil for no match")
	}
}
