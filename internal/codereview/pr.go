package codereview

import (
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/jakobluthman95/dogumentor/internal/github"
)

// PR is the open pull request for a branch.
type PR struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url"`
	Base   string `json:"base"`
	Head   string `json:"head"`
	Author string `json:"author"`
}

// FindPR returns the open PR whose head is branch, or nil.
func FindPR(owner, name, branch string) (*PR, error) {
	if branch == "" {
		return nil, nil
	}
	q := url.Values{"state": {"open"}, "head": {owner + ":" + branch}}
	raw, err := github.API(http.MethodGet, "repos/"+owner+"/"+name+"/pulls?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	var pulls []struct {
		Number  int    `json:"number"`
		Title   string `json:"title"`
		HTMLURL string `json:"html_url"`
		User    struct {
			Login string `json:"login"`
		} `json:"user"`
		Head struct {
			Ref string `json:"ref"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
	}
	if err := json.Unmarshal(raw, &pulls); err != nil {
		return nil, err
	}
	if len(pulls) == 0 {
		return nil, nil
	}
	p := pulls[0]
	return &PR{Number: p.Number, Title: p.Title, URL: p.HTMLURL, Base: p.Base.Ref, Head: p.Head.Ref, Author: p.User.Login}, nil
}

// Thread is one review conversation on a line or range of a file.
type Thread struct {
	ID        string          `json:"id"`
	Path      string          `json:"path"`
	Line      int             `json:"line"`
	StartLine int             `json:"startLine,omitempty"`
	Side      string          `json:"side"` // "new" or "old"
	Resolved  bool            `json:"resolved"`
	Outdated  bool            `json:"outdated"`
	Comments  []ThreadComment `json:"comments"`
}

type ThreadComment struct {
	Author    string `json:"author"`
	Body      string `json:"body"`
	URL       string `json:"url"`
	CreatedAt string `json:"createdAt"`
}

// ReviewSummary is a submitted review, such as "changes requested".
type ReviewSummary struct {
	Author      string `json:"author"`
	State       string `json:"state"`
	Body        string `json:"body"`
	URL         string `json:"url"`
	SubmittedAt string `json:"submittedAt"`
}

// PRFeedback is everything reviewers left on a PR.
type PRFeedback struct {
	Threads []Thread        `json:"threads"`
	Reviews []ReviewSummary `json:"reviews"`
}

const feedbackQuery = `query($owner: String!, $name: String!, $number: Int!) {
  repository(owner: $owner, name: $name) {
    pullRequest(number: $number) {
      reviewThreads(first: 100) {
        nodes {
          id path line startLine originalLine diffSide isResolved isOutdated
          comments(first: 50) { nodes { body url createdAt author { login } } }
        }
      }
      reviews(first: 50) {
        nodes { state body url submittedAt author { login } }
      }
    }
  }
}`

// Feedback reads a PR's review threads and reviews.
func Feedback(owner, name string, number int) (*PRFeedback, error) {
	var data json.RawMessage
	if err := github.GraphQL(feedbackQuery, map[string]any{"owner": owner, "name": name, "number": number}, &data); err != nil {
		return nil, err
	}
	return parseFeedback(data)
}

func parseFeedback(data []byte) (*PRFeedback, error) {
	var res struct {
		Repository struct {
			PullRequest struct {
				ReviewThreads struct {
					Nodes []struct {
						ID           string `json:"id"`
						Path         string `json:"path"`
						Line         *int   `json:"line"`
						StartLine    *int   `json:"startLine"`
						OriginalLine *int   `json:"originalLine"`
						DiffSide     string `json:"diffSide"`
						IsResolved   bool   `json:"isResolved"`
						IsOutdated   bool   `json:"isOutdated"`
						Comments     struct {
							Nodes []struct {
								Body      string `json:"body"`
								URL       string `json:"url"`
								CreatedAt string `json:"createdAt"`
								Author    *struct {
									Login string `json:"login"`
								} `json:"author"`
							} `json:"nodes"`
						} `json:"comments"`
					} `json:"nodes"`
				} `json:"reviewThreads"`
				Reviews struct {
					Nodes []struct {
						State       string `json:"state"`
						Body        string `json:"body"`
						URL         string `json:"url"`
						SubmittedAt string `json:"submittedAt"`
						Author      *struct {
							Login string `json:"login"`
						} `json:"author"`
					} `json:"nodes"`
				} `json:"reviews"`
			} `json:"pullRequest"`
		} `json:"repository"`
	}
	if err := json.Unmarshal(data, &res); err != nil {
		return nil, err
	}
	out := &PRFeedback{Threads: []Thread{}, Reviews: []ReviewSummary{}}
	pr := res.Repository.PullRequest
	for _, n := range pr.ReviewThreads.Nodes {
		t := Thread{ID: n.ID, Path: n.Path, Side: "new", Resolved: n.IsResolved, Outdated: n.IsOutdated}
		if n.DiffSide == "LEFT" {
			t.Side = "old"
		}
		switch {
		case n.Line != nil:
			t.Line = *n.Line
		case n.OriginalLine != nil:
			t.Line = *n.OriginalLine
		}
		if n.StartLine != nil {
			t.StartLine = *n.StartLine
		}
		for _, c := range n.Comments.Nodes {
			tc := ThreadComment{Body: c.Body, URL: c.URL, CreatedAt: c.CreatedAt, Author: "ghost"}
			if c.Author != nil {
				tc.Author = c.Author.Login
			}
			t.Comments = append(t.Comments, tc)
		}
		out.Threads = append(out.Threads, t)
	}
	for _, r := range pr.Reviews.Nodes {
		if r.State == "PENDING" || (r.Body == "" && r.State != "CHANGES_REQUESTED") {
			continue
		}
		s := ReviewSummary{State: r.State, Body: r.Body, URL: r.URL, SubmittedAt: r.SubmittedAt, Author: "ghost"}
		if r.Author != nil {
			s.Author = r.Author.Login
		}
		out.Reviews = append(out.Reviews, s)
	}
	return out, nil
}
