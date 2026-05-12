package worktree_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dlvhdr/gh-dash/v4/internal/worktree"
)

func TestExpandTilde(t *testing.T) {
	home, _ := os.UserHomeDir()
	cases := []struct{ in, want string }{
		{"~/foo/bar", filepath.Join(home, "foo/bar")},
		{"~", home},
		{"/abs/path", "/abs/path"},
		{"relative", "relative"},
	}
	for _, c := range cases {
		got := worktree.ExpandTilde(c.in)
		if got != c.want {
			t.Errorf("ExpandTilde(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
