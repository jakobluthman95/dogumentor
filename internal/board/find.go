package board

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/docs"
)

// Query narrows a board search the way dgm find narrows docs. Boards have no
// agent index, so repo and app come from the folder ({repo}/{app}/…) and the
// ticket from the file name.
type Query struct {
	Terms  []string
	Ticket string
	Repo   string
	App    string
}

// Match is one board found by Find.
type Match struct {
	Ref      string    `json:"ref" jsonschema:"pass to read_board, update_board or open_in_app"`
	Name     string    `json:"name"`
	Draft    bool      `json:"draft,omitempty" jsonschema:"not saved to the docs folder yet"`
	Modified time.Time `json:"modified"`
	Score    int       `json:"score"`
	Matched  []string  `json:"matched,omitempty"`
	Texts    []string  `json:"texts,omitempty" jsonschema:"text on the board that matched"`
}

const maxTexts = 3

// Find searches the boards in the docs folder and the unsaved drafts by their
// title, path and the text on them, best match first.
func Find(docsDir string, q Query, limit int) []Match {
	infos := List(docsDir)
	if q.Ticket == "" && q.Repo == "" && q.App == "" {
		infos = append(infos, ListDrafts()...)
	}
	var out []Match
	for _, info := range infos {
		if !q.keep(info) {
			continue
		}
		m, ok := q.match(docsDir, info)
		if !ok {
			continue
		}
		out = append(out, m)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Modified.After(out[j].Modified)
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	if out == nil {
		out = []Match{}
	}
	return out
}

func (q Query) keep(info Info) bool {
	if info.Draft {
		return true
	}
	parts := strings.Split(info.Ref, "/")
	if q.Repo != "" && (len(parts) < 2 || !strings.EqualFold(parts[0], q.Repo)) {
		return false
	}
	if q.App != "" && (len(parts) < 3 || !strings.EqualFold(parts[1], q.App)) {
		return false
	}
	if q.Ticket != "" {
		m := docs.TicketInName.FindStringSubmatch(filepath.Base(info.Ref))
		if m == nil || !strings.EqualFold(m[1], q.Ticket) {
			return false
		}
	}
	return true
}

func (q Query) match(docsDir string, info Info) (Match, bool) {
	m := Match{Ref: info.Ref, Name: info.Name, Draft: info.Draft, Modified: info.Modified}
	b, err := Load(docsDir, info.Ref)
	if err != nil {
		return m, false
	}
	sum, err := Summarize(info.Ref, b)
	if err != nil {
		return m, false
	}
	m.Name = sum.Name
	if q.Ticket != "" {
		m.Score += 100
		m.Matched = append(m.Matched, "ticket")
	}
	var texts []string
	for _, e := range sum.Elements {
		if t := strings.TrimSpace(e.Text); t != "" {
			texts = append(texts, t)
		}
	}
	seen := map[string]bool{}
	for _, t := range q.Terms {
		lt := strings.ToLower(t)
		if strings.Contains(strings.ToLower(m.Name), lt) {
			m.Score += 20
			m.Matched = append(m.Matched, "title:"+t)
		}
		if !info.Draft && strings.Contains(strings.ToLower(info.Ref), lt) {
			m.Score += 15
			m.Matched = append(m.Matched, "path:"+t)
		}
		n := 0
		for _, x := range texts {
			c := strings.Count(strings.ToLower(x), lt)
			if c == 0 {
				continue
			}
			n += c
			if !seen[x] && len(m.Texts) < maxTexts {
				seen[x] = true
				m.Texts = append(m.Texts, snippet(x))
			}
		}
		if n > 0 {
			m.Score += min(n, 5) * 2
			m.Matched = append(m.Matched, fmt.Sprintf("text:%s×%d", t, n))
		}
	}
	return m, len(q.Terms) == 0 || m.Score > 0
}

func snippet(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 80 {
		return string(r[:79]) + "…"
	}
	return s
}

// Exists reports whether ref names a board that's there.
func Exists(docsDir, ref string) bool {
	p, err := Path(docsDir, ref)
	if err != nil {
		return false
	}
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}
