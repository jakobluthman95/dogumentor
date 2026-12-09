// Package codereview reads what a code review needs from a git repo: the
// changed files against a base branch, both versions of a file, the base
// branch itself and the pull request's comments. It never writes to the repo
// beyond remembering a branch's base in its local git config.
package codereview

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/gitx"
)

func git(root string, args ...string) (string, error) {
	out, err := gitx.Git(root, args...)
	return strings.TrimSpace(string(out)), err
}

// Root is the top folder of the git repo containing dir.
func Root(dir string) (string, error) {
	root, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("%s is not inside a git repo", dir)
	}
	return root, nil
}

// IsRepo reports whether dir is the top of a git repo or worktree.
func IsRepo(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

// Branch is the current branch, or "" on a detached HEAD.
func Branch(root string) string {
	b, err := git(root, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil || b == "HEAD" {
		return ""
	}
	return b
}

// DefaultBranch is the remote's default branch, such as origin/main.
func DefaultBranch(root string) string {
	if ref, err := git(root, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); err == nil && ref != "" {
		return ref
	}
	for _, ref := range []string{"origin/main", "origin/master", "origin/develop", "main", "master"} {
		if refExists(root, ref) {
			return ref
		}
	}
	return "HEAD"
}

func refExists(root, ref string) bool {
	_, err := git(root, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	return err == nil
}

var remotePattern = regexp.MustCompile(`github\.com[:/]([^/]+)/([^/]+?)(\.git)?/?$`)

// GitHubRepo is the owner and name of the repo's origin on GitHub.
func GitHubRepo(root string) (owner, name string, err error) {
	url, err := git(root, "remote", "get-url", "origin")
	if err != nil {
		return "", "", errors.New("the repo has no origin remote")
	}
	m := remotePattern.FindStringSubmatch(url)
	if m == nil {
		return "", "", fmt.Errorf("origin isn't on GitHub (%s)", url)
	}
	return m[1], m[2], nil
}

// Worktrees lists the repo's other worktrees.
func Worktrees(root string) []string {
	out, err := git(root, "worktree", "list", "--porcelain")
	if err != nil {
		return nil
	}
	var paths []string
	for _, line := range strings.Split(out, "\n") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok && p != root {
			paths = append(paths, p)
		}
	}
	return paths
}

// FindRepos looks for git repos at dir or up to depth folders below it,
// skipping hidden folders and node_modules.
func FindRepos(dir string, depth int) []string {
	if IsRepo(dir) {
		return []string{dir}
	}
	if depth == 0 {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || strings.HasPrefix(name, ".") || name == "node_modules" {
			continue
		}
		out = append(out, FindRepos(filepath.Join(dir, name), depth-1)...)
	}
	return out
}
