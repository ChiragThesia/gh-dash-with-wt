package worktree_test

import (
	"encoding/json"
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

func TestWriteSession_CreatesParentDir(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "nested", "session")
	sess := &worktree.Session{Name: "x", Branch: "x", CreatedAt: time.Now()}
	if err := worktree.WriteSession(dir, sess); err != nil {
		t.Fatalf("WriteSession must create parent dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, worktree.ManifestName)); err != nil {
		t.Error("manifest not written")
	}
}

func TestReadSession_MissingFile(t *testing.T) {
	_, err := worktree.ReadSession(t.TempDir())
	if err == nil {
		t.Error("expected error for missing manifest")
	}
}

func TestReadSession_InvalidJSON(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, worktree.ManifestName), []byte("{bad json"), 0o644) //nolint:errcheck
	_, err := worktree.ReadSession(dir)
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestWriteReadSession_PRFields(t *testing.T) {
	dir := t.TempDir()
	num := 99
	title := "My PR"
	sess := &worktree.Session{
		Name:      "pr-99",
		Branch:    "feat/pr-99",
		CreatedAt: time.Now().UTC().Truncate(time.Second),
		PR:        true,
		PRNumber:  &num,
		PRTitle:   &title,
		PRRepo:    "dev/dcg-core",
		PRState:   "OPEN",
	}
	if err := worktree.WriteSession(dir, sess); err != nil {
		t.Fatal(err)
	}
	got, err := worktree.ReadSession(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !got.PR {
		t.Error("PR flag not round-tripped")
	}
	if got.PRNumber == nil || *got.PRNumber != 99 {
		t.Errorf("PRNumber = %v, want 99", got.PRNumber)
	}
	if got.PRTitle == nil || *got.PRTitle != title {
		t.Errorf("PRTitle = %v, want %q", got.PRTitle, title)
	}
	if got.PRRepo != "dev/dcg-core" {
		t.Errorf("PRRepo = %q, want %q", got.PRRepo, "dev/dcg-core")
	}
	if got.PRState != "OPEN" {
		t.Errorf("PRState = %q, want OPEN", got.PRState)
	}
}

func TestWriteSession_InvalidPath(t *testing.T) {
	// Writing to a file path (not a dir) should fail.
	f, err := os.CreateTemp(t.TempDir(), "notadir")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	// Try to write inside the file as if it were a dir — must error.
	err = worktree.WriteSession(filepath.Join(f.Name(), "sub"), &worktree.Session{Name: "x"})
	if err == nil {
		t.Error("expected error when writing into a file path")
	}
}

func TestWriteSession_ManifestJSON(t *testing.T) {
	dir := t.TempDir()
	sess := &worktree.Session{
		Name:   "feat/abc",
		Branch: "feat/abc",
		Repos: []worktree.SessionRepo{
			{Name: "r1", Root: "/root/r1", Worktree: "/store/feat-abc/r1"},
		},
		CreatedAt: time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC),
	}
	worktree.WriteSession(dir, sess) //nolint:errcheck
	data, err := os.ReadFile(filepath.Join(dir, worktree.ManifestName))
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("manifest is not valid JSON: %v", err)
	}
	if raw["name"] != "feat/abc" {
		t.Errorf("name in JSON = %v, want feat/abc", raw["name"])
	}
	repos, _ := raw["repos"].([]interface{})
	if len(repos) != 1 {
		t.Errorf("repos len = %d, want 1", len(repos))
	}
}

func TestListSessions_SkipsFiles(t *testing.T) {
	store := t.TempDir()
	// Valid session dir
	d := filepath.Join(store, "good")
	os.MkdirAll(d, 0o755)                                                       //nolint:errcheck
	worktree.WriteSession(d, &worktree.Session{Name: "good", Branch: "good"})   //nolint:errcheck
	// Plain file at top level — must be skipped
	os.WriteFile(filepath.Join(store, "file.txt"), []byte("x"), 0o644)          //nolint:errcheck

	entries := worktree.ListSessions(store)
	if len(entries) != 1 {
		t.Errorf("len(entries) = %d, want 1 (file must be skipped)", len(entries))
	}
}

func TestListSessions_SkipsEmptyDirs(t *testing.T) {
	store := t.TempDir()
	os.MkdirAll(filepath.Join(store, "empty"), 0o755) //nolint:errcheck
	d := filepath.Join(store, "real")
	os.MkdirAll(d, 0o755)                                                     //nolint:errcheck
	worktree.WriteSession(d, &worktree.Session{Name: "real", Branch: "real"}) //nolint:errcheck

	entries := worktree.ListSessions(store)
	if len(entries) != 1 {
		t.Errorf("len(entries) = %d, want 1 (empty dir must be skipped)", len(entries))
	}
	if entries[0].Session.Name != "real" {
		t.Errorf("got session %q, want real", entries[0].Session.Name)
	}
}

func TestListSessions_ReturnsDir(t *testing.T) {
	store := t.TempDir()
	d := filepath.Join(store, "feat-x")
	os.MkdirAll(d, 0o755)                                                     //nolint:errcheck
	worktree.WriteSession(d, &worktree.Session{Name: "feat/x", Branch: "feat/x"}) //nolint:errcheck

	entries := worktree.ListSessions(store)
	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}
	if entries[0].Dir != d {
		t.Errorf("Dir = %q, want %q", entries[0].Dir, d)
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

func TestFindByBranch_EmptySlice(t *testing.T) {
	got := worktree.FindByBranch(nil, "feat/x", 1)
	if got != nil {
		t.Error("expected nil for empty slice")
	}
}

func TestFindByBranch_NilPRNumber(t *testing.T) {
	// Session with no PRNumber must not panic when searching by PR number.
	sessions := []worktree.SessionEntry{
		{Session: worktree.Session{Name: "x", Branch: "x", PRNumber: nil}},
	}
	got := worktree.FindByBranch(sessions, "missing", 42)
	if got != nil {
		t.Error("expected nil when session has no PR number")
	}
}

func TestFindByBranch_BranchMatchBeforePR(t *testing.T) {
	num := 5
	sessions := []worktree.SessionEntry{
		{Dir: "/a", Session: worktree.Session{Name: "a", Branch: "shared", PRNumber: &num}},
		{Dir: "/b", Session: worktree.Session{Name: "b", Branch: "other", PRNumber: &num}},
	}
	// Both have the same PR number; first has exact branch match — must return first.
	got := worktree.FindByBranch(sessions, "shared", 5)
	if got == nil || got.Dir != "/a" {
		t.Errorf("expected /a (branch match wins), got %v", got)
	}
}
