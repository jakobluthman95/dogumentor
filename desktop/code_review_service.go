package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/pr-review"
	"github.com/jakobluthman95/dogumentor/internal/preview"
	"github.com/jakobluthman95/dogumentor/internal/review"
	"github.com/jakobluthman95/dogumentor/internal/settings"
)

// CodeReviewService backs code review in the app: which repos are listed,
// what changed against the base branch, the open PR's comments, and code
// reviews started here. It only reads the repos.
type CodeReviewService struct {
	dir     string
	reviews *ReviewService

	hostsOnce sync.Once
	hosts     *preview.Hosts
}

// RepoStatus is a listed repo as the sidebar shows it.
type RepoStatus struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	Branch  string `json:"branch"`
	Base    string `json:"base"`
	Changed int    `json:"changed"`
	Error   string `json:"error,omitempty"`
	Waiting bool   `json:"waiting"`
	Folder  bool   `json:"folder"`
}

// CodeSession is what the code review view needs to show a repo.
type CodeSession struct {
	Root       string                  `json:"root"`
	Name       string                  `json:"name"`
	Branch     string                  `json:"branch"`
	Base       codereview.BaseChoice   `json:"base"`
	Candidates []string                `json:"candidates"`
	MergeBase  string                  `json:"mergeBase"`
	Files      []codereview.FileChange `json:"files"`
	// Folder: not a git repo, compared with Snapshot (nil: none yet).
	Folder   bool                     `json:"folder"`
	Snapshot *codereview.SnapshotInfo `json:"snapshot"`
}

// FileVersions are both sides of one file.
type FileVersions struct {
	Old   string `json:"old"`
	New   string `json:"new"`
	Error string `json:"error,omitempty"`
}

// PRInfo is the open PR and its feedback, if any.
type PRInfo struct {
	PR       *codereview.PR         `json:"pr"`
	Feedback *codereview.PRFeedback `json:"feedback"`
}

func rulesFor(root string) []codereview.Rule {
	s, err := settings.Load()
	if err != nil {
		return nil
	}
	return s.BaseRules[root]
}

// Repos lists the repos added for code review, with their branch and the
// number of changed files.
func (s *CodeReviewService) Repos() []RepoStatus {
	st, _ := settings.Load()
	out := []RepoStatus{}
	if st == nil {
		return out
	}
	waiting := map[string]bool{}
	for _, r := range s.reviews.Pending() {
		if r.Kind == review.Code {
			waiting[r.Repo] = true
		}
	}
	for _, p := range st.Repos {
		rs := RepoStatus{Path: p, Name: filepath.Base(p), Waiting: waiting[p]}
		if !codereview.IsRepo(p) {
			if info, err := os.Stat(p); err != nil || !info.IsDir() {
				rs.Error = "not found"
			} else {
				rs.Folder = true
				if files, err := codereview.Changes(p, codereview.SnapshotBase); err == nil {
					rs.Changed = len(files)
				}
			}
			out = append(out, rs)
			continue
		}
		rs.Branch = codereview.Branch(p)
		base := codereview.DetectBase(p, rs.Branch, nil, st.BaseRules[p])
		rs.Base = base.Ref
		if mb, err := codereview.MergeBase(p, base.Ref); err == nil {
			if files, err := codereview.Changes(p, mb); err == nil {
				rs.Changed = len(files)
			}
		}
		out = append(out, rs)
	}
	return out
}

// listRoot is the repo containing dir, or dir itself when it's a plain folder.
func listRoot(dir string) (string, error) {
	if root, err := codereview.Root(dir); err == nil {
		return root, nil
	}
	return codereview.FolderRoot(dir)
}

// Suggested lists folders agents have worked in recently that aren't listed
// yet: recent agent sessions and connected MCP agents.
func (s *CodeReviewService) Suggested() []string {
	st, _ := settings.Load()
	listed := map[string]bool{}
	if st != nil {
		for _, p := range st.Repos {
			listed[p] = true
		}
	}
	var dirs []string
	for _, ss := range review.RecentSessions(s.dir, 14*24*time.Hour) {
		dirs = append(dirs, ss.Cwd)
	}
	dirs = append(dirs, s.reviews.AgentDirs()...)
	out := []string{}
	for _, d := range dirs {
		if d == "" {
			continue
		}
		root, err := listRoot(d)
		if err != nil || listed[root] || slices.Contains(out, root) {
			continue
		}
		out = append(out, root)
	}
	return out
}

// PickFolder asks for a folder with the system's folder picker.
func (s *CodeReviewService) PickFolder() (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New("no app")
	}
	home, _ := os.UserHomeDir()
	return app.Dialog.OpenFile().
		CanChooseDirectories(true).
		CanChooseFiles(false).
		SetTitle("Choose a project folder or repo, or a folder that contains repos").
		SetDirectory(home).
		PromptForSingleSelection()
}

// FindRepos returns dir if it's a repo, or the repos up to two levels below.
func (s *CodeReviewService) FindRepos(dir string) []string {
	out := codereview.FindRepos(dir, 2)
	if out == nil {
		out = []string{}
	}
	return out
}

// AddRepos adds repos (or plain folders) to the list.
func (s *CodeReviewService) AddRepos(paths []string) error {
	var roots []string
	for _, p := range paths {
		root, err := listRoot(p)
		if err != nil {
			return err
		}
		roots = append(roots, root)
	}
	if _, err := settings.Update(func(st *settings.Settings) { st.Repos = append(st.Repos, roots...) }); err != nil {
		return err
	}
	for _, root := range roots {
		if codereview.IsRepo(root) {
			continue
		}
		if _, ok := codereview.Snapshot(root); !ok {
			if _, err := codereview.TakeSnapshot(root); err != nil {
				return fmt.Errorf("added %s, but couldn't start tracking it: %w", filepath.Base(root), err)
			}
		}
	}
	return nil
}

// RemoveRepo takes a repo off the list; nothing on disk changes.
func (s *CodeReviewService) RemoveRepo(path string) error {
	_, err := settings.Update(func(st *settings.Settings) {
		st.Repos = slices.DeleteFunc(st.Repos, func(p string) bool { return p == path })
	})
	return err
}

// Open compares a repo with base, detecting the base when it's empty.
func (s *CodeReviewService) Open(path, base string) (*CodeSession, error) {
	root, err := codereview.Root(path)
	if err != nil {
		return s.openFolder(path)
	}
	branch := codereview.Branch(root)
	rules := rulesFor(root)
	choice := codereview.BaseChoice{Ref: base, Reason: "chosen"}
	if base == "" {
		var pr *codereview.PR
		if imp := prreview.ImportedAt(root); imp != nil {
			pr = importedPR(imp)
		} else if owner, name, err := codereview.GitHubRepo(root); err == nil {
			pr, _ = codereview.FindPR(owner, name, branch)
		}
		choice = codereview.DetectBase(root, branch, pr, rules)
	}
	mb, err := codereview.MergeBase(root, choice.Ref)
	if err != nil {
		return nil, err
	}
	files, err := codereview.Changes(root, mb)
	if err != nil {
		return nil, err
	}
	if files == nil {
		files = []codereview.FileChange{}
	}
	return &CodeSession{
		Root: root, Name: filepath.Base(root), Branch: branch, Base: choice,
		Candidates: codereview.Candidates(root, rules), MergeBase: mb, Files: files,
	}, nil
}

// Versions returns both sides of a changed file.
func (s *CodeReviewService) Versions(root, mergeBase string, f codereview.FileChange) FileVersions {
	old, now, err := codereview.Versions(root, mergeBase, f)
	if err != nil {
		return FileVersions{Error: err.Error()}
	}
	return FileVersions{Old: old, New: now}
}

// Previous returns the new side of a file as an earlier review showed it.
func (s *CodeReviewService) Previous(reviewID, path string) (string, bool) {
	r, err := review.Load(s.dir, reviewID)
	if err != nil || r.Files == nil {
		return "", false
	}
	content, ok := r.Files[path]
	return content, ok
}

func importedPR(imp *prreview.Imported) *codereview.PR {
	return &codereview.PR{Number: imp.Number, Title: imp.Title, URL: imp.URL, Base: imp.Base, Head: imp.Head, Author: imp.Author}
}

// PullRequest returns the branch's open PR and its review threads. An
// imported PR's worktree has a branch of its own, so it's looked up by number.
func (s *CodeReviewService) PullRequest(root string) (*PRInfo, error) {
	if imp := prreview.ImportedAt(root); imp != nil {
		owner, name, _ := strings.Cut(imp.Repo, "/")
		fb, err := codereview.Feedback(owner, name, imp.Number)
		if err != nil {
			return nil, err
		}
		return &PRInfo{PR: importedPR(imp), Feedback: fb}, nil
	}
	owner, name, err := codereview.GitHubRepo(root)
	if err != nil {
		return nil, err
	}
	pr, err := codereview.FindPR(owner, name, codereview.Branch(root))
	if err != nil || pr == nil {
		return &PRInfo{}, err
	}
	fb, err := codereview.Feedback(owner, name, pr.Number)
	if err != nil {
		return nil, err
	}
	return &PRInfo{PR: pr, Feedback: fb}, nil
}

// RememberBase stores the chosen base for the repo's current branch.
func (s *CodeReviewService) RememberBase(root, base string) error {
	return codereview.RememberBase(root, codereview.Branch(root), base)
}

// Rules returns a repo's base-branch rules.
func (s *CodeReviewService) Rules(root string) []codereview.Rule {
	r := rulesFor(root)
	if r == nil {
		r = []codereview.Rule{}
	}
	return r
}

// SuggestRules learns rules from the repo's merged PRs, without saving.
func (s *CodeReviewService) SuggestRules(root string) ([]codereview.Rule, error) {
	owner, name, err := codereview.GitHubRepo(root)
	if err != nil {
		return nil, err
	}
	r, err := codereview.LearnRules(root, owner, name)
	if r == nil {
		r = []codereview.Rule{}
	}
	return r, err
}

// SaveRules replaces a repo's base-branch rules.
func (s *CodeReviewService) SaveRules(root string, rules []codereview.Rule) error {
	_, err := settings.Update(func(st *settings.Settings) {
		if len(rules) == 0 {
			delete(st.BaseRules, root)
			return
		}
		st.BaseRules[root] = rules
	})
	return err
}

// Active returns the open code review of a repo: one an agent is waiting
// for, else a draft started here. Nil when there is none.
func (s *CodeReviewService) Active(root string) *review.Review {
	for _, r := range s.reviews.Pending() {
		if r.Kind == review.Code && r.Repo == root {
			return r
		}
	}
	return review.DraftCode(s.dir, root)
}

// Start opens a code review of a repo against base, or returns the open one.
func (s *CodeReviewService) Start(root, base string) (*review.Review, error) {
	if r := s.Active(root); r != nil {
		return r, nil
	}
	r, err := review.NewCodeReview(root, base)
	if err != nil {
		return nil, err
	}
	r.ID = review.NewID()
	r.Origin = review.FromApp
	r.Created = time.Now()
	review.LinkRound(s.dir, r)
	if err := review.Save(s.dir, r); err != nil {
		return nil, err
	}
	return r, nil
}

func (s *CodeReviewService) openFolder(path string) (*CodeSession, error) {
	root, err := codereview.FolderRoot(path)
	if err != nil {
		return nil, err
	}
	files, err := codereview.Changes(root, codereview.SnapshotBase)
	if err != nil {
		return nil, err
	}
	if files == nil {
		files = []codereview.FileChange{}
	}
	cs := &CodeSession{Root: root, Name: filepath.Base(root), Folder: true, MergeBase: codereview.SnapshotBase,
		Files: files, Candidates: []string{}}
	if info, ok := codereview.Snapshot(root); ok {
		cs.Snapshot = &info
	}
	return cs, nil
}

// TakeSnapshot makes the folder's current files the baseline its code
// review compares with.
func (s *CodeReviewService) TakeSnapshot(root string) (codereview.SnapshotInfo, error) {
	r, err := codereview.FolderRoot(root)
	if err != nil {
		return codereview.SnapshotInfo{}, err
	}
	return codereview.TakeSnapshot(r)
}
