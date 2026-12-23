// Package prreview is review requests: pull requests the user is asked to
// review, found with the GitHub CLI; importing one into a worktree of its
// own; static checks on its changes; and agent reviews, which an agent
// reports on step by step and closes with a verdict.
package prreview

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/ghcli"
	"github.com/jakobluthman95/dogumentor/internal/settings"
	"github.com/jakobluthman95/dogumentor/internal/setup"
)

// Request is an open pull request the user is asked to review.
type Request struct {
	Repo      string    `json:"repo"`
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	URL       string    `json:"url"`
	Author    string    `json:"author"`
	Base      string    `json:"base"`
	Head      string    `json:"head"`
	Draft     bool      `json:"draft"`
	Additions int       `json:"additions"`
	Deletions int       `json:"deletions"`
	Files     int       `json:"files"`
	Created   time.Time `json:"created"`
	Updated   time.Time `json:"updated"`
}

// Key names a pull request across repos.
func (r Request) Key() string { return Key(r.Repo, r.Number) }

func Key(repo string, number int) string { return fmt.Sprintf("%s#%d", strings.ToLower(repo), number) }

const searchQuery = `query($q: String!) {
  search(query: $q, type: ISSUE, first: 50) {
    nodes {
      ... on PullRequest {
        number title url isDraft baseRefName headRefName additions deletions changedFiles createdAt updatedAt
        author { login }
        repository { nameWithOwner }
      }
    }
  }
}`

// SearchQuery is the GitHub search for open PRs that ask the user for a
// review in the watched repos.
func SearchQuery(w settings.PRWatch) string {
	q := []string{"is:pr", "is:open", "archived:false", "review-requested:@me"}
	for _, r := range w.Repos {
		if repo := strings.TrimSpace(r.Repo); repo != "" {
			q = append(q, "repo:"+repo)
		}
	}
	return strings.Join(q, " ")
}

// Fetch asks GitHub, through gh, for the open PRs waiting for the user's
// review in the watched repos, keeping those whose base branch matches.
func Fetch(ctx context.Context, w settings.PRWatch) ([]Request, error) {
	if len(w.Repos) == 0 {
		return []Request{}, nil
	}
	out, err := ghcli.Run(ctx, nil, "api", "graphql", "-f", "query="+searchQuery, "-f", "q="+SearchQuery(w))
	if err != nil {
		return nil, err
	}
	reqs, err := parseSearch(out)
	if err != nil {
		return nil, err
	}
	return Filter(reqs, w), nil
}

func parseSearch(raw []byte) ([]Request, error) {
	var res struct {
		Data struct {
			Search struct {
				Nodes []struct {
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
					Author       *struct {
						Login string `json:"login"`
					} `json:"author"`
					Repository struct {
						NameWithOwner string `json:"nameWithOwner"`
					} `json:"repository"`
				} `json:"nodes"`
			} `json:"search"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, err
	}
	if len(res.Errors) > 0 {
		return nil, fmt.Errorf("github: %s", res.Errors[0].Message)
	}
	out := []Request{}
	for _, n := range res.Data.Search.Nodes {
		if n.Number == 0 {
			continue
		}
		r := Request{
			Repo: n.Repository.NameWithOwner, Number: n.Number, Title: n.Title, URL: n.URL, Draft: n.IsDraft,
			Base: n.BaseRefName, Head: n.HeadRefName, Additions: n.Additions, Deletions: n.Deletions,
			Files: n.ChangedFiles, Created: n.CreatedAt, Updated: n.UpdatedAt, Author: "ghost",
		}
		if n.Author != nil {
			r.Author = n.Author.Login
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated.After(out[j].Updated) })
	return out, nil
}

// Filter keeps the requests in a watched repo whose base branch matches
// one of that repo's branches (any branch when it lists none).
func Filter(reqs []Request, w settings.PRWatch) []Request {
	out := []Request{}
	for _, r := range reqs {
		if Watched(w, r.Repo, r.Base) {
			out = append(out, r)
		}
	}
	return out
}

// Watched reports whether a PR into base in repo is one the user watches.
func Watched(w settings.PRWatch, repo, base string) bool {
	for _, wr := range w.Repos {
		if !strings.EqualFold(strings.TrimSpace(wr.Repo), repo) {
			continue
		}
		if len(wr.Bases) == 0 {
			return true
		}
		for _, b := range wr.Bases {
			b = strings.TrimSpace(b)
			if b == "" {
				continue
			}
			if ok, _ := path.Match(b, base); ok || b == base {
				return true
			}
		}
	}
	return false
}

// State is what the app remembers between checks: the requests last seen
// and which ones the user has already been told about.
type State struct {
	Requests []Request            `json:"requests"`
	Notified map[string]time.Time `json:"notified"`
	Checked  time.Time            `json:"checked,omitzero"`
	Error    string               `json:"error,omitempty"`
}

var stateMu sync.Mutex

func stateFile() string { return filepath.Join(setup.ConfigDir(), "pr-requests.json") }

// LoadState reads the remembered requests.
func LoadState() State {
	stateMu.Lock()
	defer stateMu.Unlock()
	return loadState()
}

func loadState() State {
	s := State{Requests: []Request{}, Notified: map[string]time.Time{}}
	if b, err := os.ReadFile(stateFile()); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	if s.Requests == nil {
		s.Requests = []Request{}
	}
	if s.Notified == nil {
		s.Notified = map[string]time.Time{}
	}
	return s
}

// Record stores the result of a check and returns the requests that are
// new since the user was last told about them. Requests no longer waiting
// are forgotten, so one asked again later is new again.
func Record(reqs []Request, checkErr error, now time.Time) (State, []Request) {
	stateMu.Lock()
	defer stateMu.Unlock()
	s := loadState()
	s.Checked = now
	if checkErr != nil {
		s.Error = checkErr.Error()
		_ = writeJSON(stateFile(), s)
		return s, nil
	}
	s.Error = ""
	s.Requests = reqs
	var fresh []Request
	keep := map[string]time.Time{}
	for _, r := range reqs {
		if t, ok := s.Notified[r.Key()]; ok {
			keep[r.Key()] = t
			continue
		}
		keep[r.Key()] = now
		fresh = append(fresh, r)
	}
	s.Notified = keep
	_ = writeJSON(stateFile(), s)
	return s, fresh
}

func writeJSON(file string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(file), ".tmp-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	tmp.Close()
	if err := os.Rename(tmp.Name(), file); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}
