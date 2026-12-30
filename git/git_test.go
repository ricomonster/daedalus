package git_test

import (
	"os/exec"
	"testing"

	"github.com/ricomonster/daedalus/git"
)

func newTestRepo(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	runGit(t, dir, "init", "-q", "-b", "main")
	return dir
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()

	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func commit(t *testing.T, dir, message string) {
	t.Helper()

	runGit(t, dir, "-c", "user.email=test@example.com", "-c", "user.name=test", "commit", "-q", "--allow-empty", "-m", message)
}

func TestTags(t *testing.T) {
	t.Run("lists only tags reachable from HEAD", func(t *testing.T) {
		dir := newTestRepo(t)
		commit(t, dir, "one")
		runGit(t, dir, "tag", "v0.1.0")
		commit(t, dir, "two")
		runGit(t, dir, "checkout", "-q", "-b", "side", "HEAD~1")
		commit(t, dir, "side work")
		runGit(t, dir, "tag", "v0.2.0")
		runGit(t, dir, "checkout", "-q", "main")

		tags, err := git.New(dir).Tags()
		if err != nil {
			t.Fatalf("Tags: %v", err)
		}
		if len(tags) != 1 || tags[0] != "v0.1.0" {
			t.Errorf("tags = %v, want [v0.1.0]", tags)
		}
	})

	t.Run("no tags returns empty slice", func(t *testing.T) {
		dir := newTestRepo(t)
		commit(t, dir, "one")

		tags, err := git.New(dir).Tags()
		if err != nil {
			t.Fatalf("Tags: %v", err)
		}
		if len(tags) != 0 {
			t.Errorf("tags = %v, want empty", tags)
		}
	})
}
