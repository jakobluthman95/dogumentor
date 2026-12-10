package review

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/gitx"
	"github.com/jakobluthman95/dogumentor/internal/settings"
)

const (
	maxSnapshotFile  = 200 << 10
	maxSnapshotTotal = 5 << 20
)

// NewCodeReview prepares a review of the changes in the repo containing dir,
// compared with base (detected when empty). Only reads the repo.
func NewCodeReview(dir, base string) (*Review, error) {
	root, err := codereview.Root(dir)
	if err != nil {
		return NewFolderReview(dir)
	}
	branch := codereview.Branch(root)
	var pr *codereview.PR
	if owner, name, err := codereview.GitHubRepo(root); err == nil {
		pr, _ = codereview.FindPR(owner, name, branch)
	}
	if base == "" {
		var rules []codereview.Rule
		if s, err := settings.Load(); err == nil {
			rules = s.BaseRules[root]
		}
		base = codereview.DetectBase(root, branch, pr, rules).Ref
	}
	mb, err := codereview.MergeBase(root, base)
	if err != nil {
		return nil, err
	}
	head, _ := gitx.Git(root, "rev-parse", "HEAD")
	r := &Review{
		Kind:  Code,
		Title: filepath.Base(root),
		Repo:  root,
		Base:  base,
		Head:  strings.TrimSpace(string(head)),
		Cwd:   root,
		Files: Snapshot(root, mb),
	}
	if branch != "" {
		r.Title += " · " + branch
	}
	if pr != nil {
		r.PR = pr.Number
	}
	return r, nil
}

// NewFolderReview prepares a review of a folder that isn't a git repo,
// compared with its snapshot (or, without one, showing every file as new).
func NewFolderReview(dir string) (*Review, error) {
	root, err := codereview.FolderRoot(dir)
	if err != nil {
		return nil, err
	}
	r := &Review{Kind: Code, Title: filepath.Base(root), Repo: root, Cwd: root, Folder: true}
	if info, ok := codereview.Snapshot(root); ok {
		r.Base = "the snapshot from " + info.Taken.Local().Format("2006-01-02 15:04")
	} else {
		r.Base = "nothing (no snapshot yet, so every file is new)"
	}
	r.Files = Snapshot(root, codereview.SnapshotBase)
	return r, nil
}

// Snapshot keeps the new side of each changed text file, within limits, so
// a later round can show what changed since.
func Snapshot(root, mergeBase string) map[string]string {
	files, err := codereview.Changes(root, mergeBase)
	if err != nil {
		return nil
	}
	out := map[string]string{}
	total := 0
	for _, f := range files {
		if f.Binary || f.Status == "deleted" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, f.Path))
		if err != nil || len(b) > maxSnapshotFile || total+len(b) > maxSnapshotTotal {
			continue
		}
		total += len(b)
		out[f.Path] = string(b)
	}
	return out
}

// LastCode returns the newest code review of a repo, or nil.
func LastCode(docsDir, repo string) *Review {
	all, _ := List(docsDir)
	for _, r := range all {
		if r.Kind == Code && r.Repo == repo {
			return r
		}
	}
	return nil
}

// DraftCode returns the open code review of a repo started in the app.
func DraftCode(docsDir, repo string) *Review {
	all, _ := List(docsDir)
	for _, r := range all {
		if r.Kind == Code && r.Origin == FromApp && r.Repo == repo && r.Decision == Open {
			return r
		}
	}
	return nil
}
