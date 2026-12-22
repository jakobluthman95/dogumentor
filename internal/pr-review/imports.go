package prreview

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/ghcli"
	"github.com/jakobluthman95/dogumentor/internal/gitx"
	"github.com/jakobluthman95/dogumentor/internal/setup"
)

// Imported is a pull request checked out in a worktree of its own, made
// from a local clone of its repo, so the user's own checkout isn't touched.
type Imported struct {
	Request
	// Source is the local clone the worktree was made from.
	Source   string    `json:"source"`
	Worktree string    `json:"worktree"`
	Branch   string    `json:"branch"`
	Commit   string    `json:"commit"`
	Imported time.Time `json:"imported"`
}

var importsMu sync.Mutex

func importsFile() string { return filepath.Join(setup.ConfigDir(), "pr-imports.json") }

// WorktreesDir holds the worktrees of imported pull requests.
func WorktreesDir() string { return filepath.Join(setup.ConfigDir(), "pr-worktrees") }

func loadImports() map[string]*Imported {
	m := map[string]*Imported{}
	if b, err := os.ReadFile(importsFile()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

// Imports lists the imported pull requests whose worktree still exists.
func Imports() []*Imported {
	importsMu.Lock()
	defer importsMu.Unlock()
	out := []*Imported{}
	for _, imp := range loadImports() {
		if _, err := os.Stat(imp.Worktree); err == nil {
			out = append(out, imp)
		}
	}
	return out
}

// ImportedAt returns the imported pull request whose worktree is root.
func ImportedAt(root string) *Imported {
	if root == "" || !strings.HasPrefix(filepath.Clean(root), WorktreesDir()+string(filepath.Separator)) {
		return nil
	}
	importsMu.Lock()
	defer importsMu.Unlock()
	for _, imp := range loadImports() {
		if filepath.Clean(imp.Worktree) == filepath.Clean(root) {
			return imp
		}
	}
	return nil
}

// FindClone returns the first of roots whose origin is repo on GitHub.
func FindClone(roots []string, repo string) (string, error) {
	for _, root := range roots {
		if strings.HasPrefix(root, WorktreesDir()) || !codereview.IsRepo(root) {
			continue
		}
		owner, name, err := codereview.GitHubRepo(root)
		if err == nil && strings.EqualFold(owner+"/"+name, repo) {
			return root, nil
		}
	}
	return "", fmt.Errorf("there's no local clone of %s under Projects: add one first (Dogumentor makes a separate worktree from it, so your own checkout isn't touched)", repo)
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func branchFor(number int) string { return "dogumentor/pr-" + strconv.Itoa(number) }
func refFor(number int) string    { return "refs/dogumentor/pr/" + strconv.Itoa(number) }

// Import checks out a pull request in a worktree of source, a local clone
// of its repo, and remembers its base branch for code review. Importing it
// again updates it (see Update).
func Import(ctx context.Context, source string, r Request) (*Imported, error) {
	if r.Number <= 0 || r.Base == "" {
		return nil, errors.New("that pull request has no number or base branch")
	}
	if imp := findImport(r.Repo, r.Number); imp != nil {
		if _, err := os.Stat(imp.Worktree); err == nil {
			return Update(ctx, imp.Repo, imp.Number, false)
		}
	}
	if err := fetch(source, r.Number, r.Base); err != nil {
		return nil, err
	}
	name := filepath.Base(source)
	wt := filepath.Join(WorktreesDir(), unsafeName.ReplaceAllString(name, "-")+"-pr-"+strconv.Itoa(r.Number))
	if err := os.MkdirAll(WorktreesDir(), 0o755); err != nil {
		return nil, err
	}
	_, _ = gitx.Git(source, "worktree", "prune")
	if _, err := gitx.Git(source, "worktree", "add", "-B", branchFor(r.Number), wt, refFor(r.Number)); err != nil {
		return nil, err
	}
	if err := codereview.RememberBase(wt, branchFor(r.Number), "origin/"+r.Base); err != nil {
		return nil, err
	}
	commit, _ := gitx.Git(wt, "rev-parse", "HEAD")
	imp := &Imported{Request: r, Source: source, Worktree: wt, Branch: branchFor(r.Number),
		Commit: strings.TrimSpace(string(commit)), Imported: time.Now()}
	return imp, saveImport(imp)
}

// RequestFor looks a pull request up by its repo and number, for importing
// one that isn't among the review requests.
func RequestFor(ctx context.Context, repo string, number int) (Request, error) {
	out, err := ghcli.Run(ctx, nil, "pr", "view", strconv.Itoa(number), "--repo", repo, "--json",
		"number,title,url,isDraft,baseRefName,headRefName,additions,deletions,changedFiles,createdAt,updatedAt,author")
	if err != nil {
		return Request{}, err
	}
	var p struct {
		Number       int       `json:"number"`
		Title        string    `json:"title"`
		URL          string    `json:"url"`
		IsDraft      bool      `json:"isDraft"`
		BaseRefName  string    `json:"baseRefName"`
		HeadRefName  string    `json:"headRefName"`
		Additions    int       `json:"additions"`
		Deletions    int       `json:"deletions"`
		ChangedFiles int       `json:"changedFiles"`
		CreatedAt    time.Time `json:"createdAt"`
		UpdatedAt    time.Time `json:"updatedAt"`
		Author       struct {
			Login string `json:"login"`
		} `json:"author"`
	}
	if err := json.Unmarshal(out, &p); err != nil {
		return Request{}, err
	}
	return Request{Repo: repo, Number: p.Number, Title: p.Title, URL: p.URL, Draft: p.IsDraft, Base: p.BaseRefName,
		Head: p.HeadRefName, Additions: p.Additions, Deletions: p.Deletions, Files: p.ChangedFiles,
		Created: p.CreatedAt, Updated: p.UpdatedAt, Author: p.Author.Login}, nil
}

var prURL = regexp.MustCompile(`github\.com/([^/\s]+/[^/\s]+)/pull/(\d+)`)

// ParseRef reads "owner/name#123" or a pull request's GitHub URL.
func ParseRef(s string) (repo string, number int, err error) {
	s = strings.TrimSpace(s)
	if m := prURL.FindStringSubmatch(s); m != nil {
		n, _ := strconv.Atoi(m[2])
		return m[1], n, nil
	}
	if r, n, ok := strings.Cut(s, "#"); ok && strings.Count(r, "/") == 1 {
		if num, err := strconv.Atoi(n); err == nil && num > 0 {
			return r, num, nil
		}
	}
	return "", 0, errors.New("give a pull request link, or owner/name#number")
}

func fetch(source string, number int, base string) error {
	_, err := gitx.Git(source, "fetch", "--no-tags", "origin",
		"+refs/pull/"+strconv.Itoa(number)+"/head:"+refFor(number),
		"+refs/heads/"+base+":refs/remotes/origin/"+base)
	return err
}

// Update fetches the pull request again and moves its worktree to the new
// head. A worktree with local changes (such as applied suggestions) is only
// reset when discard is set.
func Update(_ context.Context, repo string, number int, discard bool) (*Imported, error) {
	imp := findImport(repo, number)
	if imp == nil {
		return nil, fmt.Errorf("%s#%d isn't imported", repo, number)
	}
	if !discard {
		if st, err := gitx.Git(imp.Worktree, "status", "--porcelain"); err == nil && strings.TrimSpace(string(st)) != "" {
			return nil, errors.New("the worktree has local changes, such as applied suggestions; discard them to update")
		}
	}
	if err := fetch(imp.Source, number, imp.Base); err != nil {
		return nil, err
	}
	if _, err := gitx.Git(imp.Worktree, "reset", "--hard", refFor(number)); err != nil {
		return nil, err
	}
	_, _ = gitx.Git(imp.Worktree, "clean", "-fd")
	commit, _ := gitx.Git(imp.Worktree, "rev-parse", "HEAD")
	imp.Commit = strings.TrimSpace(string(commit))
	imp.Imported = time.Now()
	return imp, saveImport(imp)
}

// Remove deletes an imported pull request's worktree, branch and ref.
// Nothing in the user's own checkout changes.
func Remove(repo string, number int) error {
	imp := findImport(repo, number)
	if imp == nil {
		return nil
	}
	if _, err := gitx.Git(imp.Source, "worktree", "remove", "--force", imp.Worktree); err != nil {
		if _, statErr := os.Stat(imp.Worktree); statErr == nil {
			return err
		}
	}
	_, _ = gitx.Git(imp.Source, "worktree", "prune")
	_, _ = gitx.Git(imp.Source, "branch", "-D", imp.Branch)
	_, _ = gitx.Git(imp.Source, "update-ref", "-d", refFor(number))
	importsMu.Lock()
	defer importsMu.Unlock()
	m := loadImports()
	delete(m, Key(repo, number))
	return writeJSON(importsFile(), m)
}

func findImport(repo string, number int) *Imported {
	importsMu.Lock()
	defer importsMu.Unlock()
	return loadImports()[Key(repo, number)]
}

func saveImport(imp *Imported) error {
	importsMu.Lock()
	defer importsMu.Unlock()
	m := loadImports()
	m[imp.Key()] = imp
	return writeJSON(importsFile(), m)
}
