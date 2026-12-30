package git

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const maxDiffBytes = 100_000

func New(path ...string) *Client {
	c := &Client{}
	if len(path) > 0 {
		c.path = path[0]
	}

	return c
}

type Client struct {
	path string
}

func (c *Client) Commit(message string) ([]byte, error) {
	cmd := c.exec("commit", "-m", message)

	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	cmd.Stdin = os.Stdin

	if err := cmd.Run(); err != nil {
		return output.Bytes(), fmt.Errorf("commit failed: %w", err)
	}

	return output.Bytes(), nil
}

func (c *Client) GetChangedFiles() ([]string, error) {
	cmd := c.exec("diff", "--staged", "--name-only")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to get changed files: %w", err)
	}

	lines := strings.Split(strings.TrimSpace(string(out)), "\n")

	// filter empty lines
	var files []string
	for _, line := range lines {
		if line != "" {
			files = append(files, line)
		}
	}
	return files, nil
}

func (c *Client) GetStagedDiff() (string, error) {
	cmd := c.exec("diff", "--staged")
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get staged diff: %w", err)
	}

	// []byte → string (utf-8 by default in Go)
	diff := strings.TrimSpace(string(out))
	if diff == "" {
		return "", fmt.Errorf("no staged changes found. Run `git add` first.")
	}

	if len(diff) <= maxDiffBytes {
		return diff, nil
	}

	type fileDiff struct {
		header  []string
		added   int
		removed int
	}

	var files []fileDiff
	var cur *fileDiff
	inHunk := false

	for line := range strings.SplitSeq(diff, "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			if cur != nil {
				files = append(files, *cur)
			}
			cur = &fileDiff{header: []string{line}}
			inHunk = false
			continue
		}
		if cur == nil {
			continue
		}
		if !inHunk {
			cur.header = append(cur.header, line)
			if strings.HasPrefix(line, "@@ ") {
				inHunk = true
			}
			continue
		}
		switch {
		case strings.HasPrefix(line, "+"):
			cur.added++
		case strings.HasPrefix(line, "-"):
			cur.removed++
		}
	}
	if cur != nil {
		files = append(files, *cur)
	}

	var b strings.Builder
	remaining := maxDiffBytes
	for i, f := range files {
		s := fmt.Sprintf("%s\n... (truncated: %d additions, %d deletions omitted)\n", strings.Join(f.header, "\n"), f.added, f.removed)
		if len(s) > remaining {
			if i == 0 {
				b.WriteString(s[:remaining])
			} else {
				fmt.Fprintf(&b, "... (%d more files omitted)\n", len(files)-i)
			}
			break
		}
		b.WriteString(s)
		remaining -= len(s)
	}

	truncated := strings.TrimSpace(b.String())
	if truncated == "" {
		return "", fmt.Errorf("no staged changes found. Run `git add` first.")
	}
	return truncated, nil
}

func (c *Client) Tags() ([]string, error) {
	cmd := c.exec("tag", "--merged", "HEAD", "--list", "v*", "--sort=-v:refname")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to list git tags: %w", err)
	}

	if strings.TrimSpace(string(out)) == "" {
		return []string{}, nil
	}

	return strings.Fields(string(out)), nil
}

func (c *Client) Push() error {
	cmd := c.exec("push")
	cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin

	return cmd.Run()
}

func (c *Client) PushTag(tag string) error {
	// Create tag locally
	cmd := c.exec("tag", tag)
	out, err := cmd.CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if detail != "" {
			return fmt.Errorf("create tag %q: %s: %w", tag, detail, err)
		}

		return fmt.Errorf("create tag %q: %w", tag, err)
	}

	// Push tag to the origin
	cmd = c.exec("push", "origin", "refs/tags/"+tag)
	out, err = cmd.CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if detail != "" {
			return fmt.Errorf("push tag %q: %s: %w", tag, detail, err)
		}

		return fmt.Errorf("push tag %q: %w", tag, err)
	}

	return nil
}

func (c *Client) Validate() error {
	// Check if git is installed
	_, err := exec.LookPath("git")
	if err != nil {
		return fmt.Errorf("git is not installed or not in PATH.")
	}

	// Check if cwd is inside a valid git repository
	cmd := c.exec("rev-parse", "--is-inside-work-tree")
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		cwd := c.path
		if cwd == "" {
			cwd, _ = os.Getwd()
		}
		return fmt.Errorf("not a git repository: %s\n run: git init (to initialize one)", cwd)
	}

	// Check if there is at least one commit
	cmd = c.exec("rev-parse", "HEAD")
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("no commits yet in this repository")
	}

	return nil
}

func (c *Client) exec(args ...string) *exec.Cmd {
	cmd := exec.Command("git", args...)
	if c.path != "" {
		cmd.Dir = c.path
	}

	return cmd
}
