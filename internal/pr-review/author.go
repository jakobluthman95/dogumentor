package prreview

import (
	"path/filepath"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/gitx"
)

// MayHaveWritten says whether an agent working in folder may have written
// the changes in root: it's in the same checkout, or in another worktree of
// the same repo. An imported pull request only counts its own worktree,
// since it's usually someone else's work.
func MayHaveWritten(root, folder string) bool {
	if root == "" || folder == "" {
		return false
	}
	at, err := codereview.Root(root)
	if err != nil {
		return false
	}
	other, err := codereview.Root(folder)
	if err != nil {
		return false
	}
	if at == other {
		return true
	}
	if ImportedAt(root) != nil {
		return false
	}
	a, b := commonDir(at), commonDir(other)
	return a != "" && a == b
}

// RepoFolder is the name of the folder of root's main worktree.
func RepoFolder(root string) string {
	d := commonDir(root)
	if d == "" {
		return ""
	}
	return filepath.Base(filepath.Dir(d))
}

func commonDir(root string) string {
	out, err := gitx.Git(root, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
