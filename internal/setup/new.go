package setup

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/gitx"
)

const newUsage = `Usage:
  dgm new <type> [TICKET] <slug> [flags]   start a doc from the template for <type>

  types: investigation, plan, summary, bug, how-to, reference

  --repo <R>    repo folder name (default: the git repo you're in)
  --app <A>     app or package (default: from apps/<A> or packages/<A> if you're in one)
  --title <T>   H1 title (default: from the slug)
  --print       print the doc instead of writing it

Writes {docs}/{repo}/[{app}/]TICKET-slug.md with an agent index (ticket, repo,
app, branch and dates filled in) and the sections for <type>. It never
overwrites an existing file. Fill it in, then run dgm check on it.`

func New(dir string, args []string) error {
	fs := flag.NewFlagSet("new", flag.ContinueOnError)
	repo := fs.String("repo", "", "repo")
	app := fs.String("app", "", "app or package")
	title := fs.String("title", "", "title")
	printOnly := fs.Bool("print", false, "print instead of writing")
	fs.Usage = func() { fmt.Println(newUsage) }
	var pos []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(pos) < 2 || len(pos) > 3 {
		return errors.New("new needs <type> [TICKET] <slug> (see dgm new --help)")
	}
	t, ok := docs.LookupType(pos[0])
	if !ok {
		return fmt.Errorf("unknown type %q; use one of: %s", pos[0], strings.Join(docs.TypeNames(), ", "))
	}
	ticket, slug := "", pos[len(pos)-1]
	if len(pos) == 3 {
		ticket = strings.ToUpper(pos[1])
	} else if m := docs.TicketInName.FindStringSubmatch(slug); m != nil && m[0] == slug {
		return errors.New("new needs a slug after the ticket, e.g. dgm new summary TAP-123 fetch-header-bug")
	}
	slug = kebab(slug)
	if slug == "" {
		return errors.New("the slug is empty")
	}

	gitRepo, gitApp, branch := gitx.Context()
	if *repo == "" {
		*repo = gitRepo
		if *app == "" {
			*app = gitApp
		}
	}
	if *repo == "" {
		return errors.New("not in a git repo; pass --repo (and --app for a monorepo app)")
	}
	d, err := Draft(NewDoc{Type: t.Name, Ticket: ticket, Slug: slug, Repo: *repo, App: *app, Branch: branch, Title: *title})
	if err != nil {
		return err
	}
	if *printOnly {
		fmt.Print(d.Content)
		return nil
	}
	path, err := WriteNew(dir, d, "dgm new")
	if err != nil {
		return err
	}
	fmt.Println("Created", path)
	return nil
}

// NewDoc describes a doc to start from a template.
type NewDoc struct {
	Type     string
	Ticket   string
	Slug     string
	Repo     string
	App      string
	Branch   string
	Title    string
	Summary  string
	Keywords []string
	// Sections fills the template's sections by heading.
	Sections map[string]string
}

// Drafted is a new doc, not written yet.
type Drafted struct {
	Rel     string
	Content string
}

// Draft builds a new doc from its template, with the agent index filled in.
func Draft(n NewDoc) (Drafted, error) {
	t, ok := docs.LookupType(n.Type)
	if !ok {
		return Drafted{}, fmt.Errorf("unknown type %q; use one of: %s", n.Type, strings.Join(docs.TypeNames(), ", "))
	}
	slug := kebab(n.Slug)
	if slug == "" {
		return Drafted{}, errors.New("the slug is empty")
	}
	repo := strings.TrimSpace(n.Repo)
	if repo == "" || strings.ContainsAny(repo, `/\`) || strings.HasPrefix(repo, ".") {
		return Drafted{}, errors.New("repo must be the repo's folder name, such as web-monorepo")
	}
	app := strings.TrimSpace(n.App)
	if strings.ContainsAny(app, `/\`) || strings.HasPrefix(app, ".") {
		return Drafted{}, errors.New("app must be a folder name, such as auth-client")
	}
	ticket := strings.ToUpper(strings.TrimSpace(n.Ticket))
	title := n.Title
	if title == "" {
		title = humanize(slug)
	}
	name := slug + ".md"
	if ticket != "" {
		name = ticket + "-" + name
	}
	content := newDocContent(t, ticket, repo, app, n.Branch, title, time.Now().Format("2006-01-02"))
	if n.Summary != "" {
		q, _ := json.Marshal(strings.TrimSpace(n.Summary))
		content = strings.Replace(content, "summary: \"\"\n", "summary: "+string(q)+"\n", 1)
	}
	if len(n.Keywords) > 0 {
		q, _ := json.Marshal(n.Keywords)
		content = strings.Replace(content, "keywords: []\n", "keywords: "+string(q)+"\n", 1)
	}
	if len(n.Sections) > 0 {
		var err error
		if content, err = fillSections(content, t, n.Sections); err != nil {
			return Drafted{}, err
		}
	}
	return Drafted{Rel: filepath.Join(repo, app, name), Content: content}, nil
}

func fillSections(content string, t docs.Type, sections map[string]string) (string, error) {
	known := map[string]bool{}
	for _, s := range t.Sections {
		known[s] = true
	}
	for h := range sections {
		if !known[h] {
			return "", fmt.Errorf("%q isn't a section of a %s doc; its sections are: %s", h, t.Name, strings.Join(t.Sections, ", "))
		}
	}
	for _, s := range t.Sections {
		body, ok := sections[s]
		if !ok || strings.TrimSpace(body) == "" {
			continue
		}
		content = strings.Replace(content, "\n## "+s+"\n", "\n## "+s+"\n\n"+strings.TrimSpace(body)+"\n", 1)
	}
	return content, nil
}

// WriteNew writes a drafted doc, never over an existing file, and records
// that Dogumentor created it.
func WriteNew(dir string, d Drafted, by string) (string, error) {
	path := filepath.Join(dir, d.Rel)
	if _, err := os.Stat(path); err == nil {
		return "", fmt.Errorf("%s already exists; update it instead of starting a new doc", filepath.ToSlash(d.Rel))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString(d.Content); err != nil {
		f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return path, docs.MarkCreated(dir, d.Rel, by)
}

func newDocContent(t docs.Type, ticket, repo, app, branch, title, today string) string {
	var b strings.Builder
	b.WriteString("---\n")
	if ticket != "" {
		fmt.Fprintf(&b, "ticket: %s\n", ticket)
	}
	fmt.Fprintf(&b, "repo: %s\n", repo)
	if app != "" {
		fmt.Fprintf(&b, "apps: [%s]\n", app)
	}
	fmt.Fprintf(&b, "type: %s\nstatus: in-progress\nsummary: \"\"\nkeywords: []\npaths: []\n", t.Name)
	if branch != "" {
		fmt.Fprintf(&b, "branch: %s\n", branch)
	}
	fmt.Fprintf(&b, "pr:\ncaveats: []\nrelated: []\nbuilds_on: []\nmerged:\nverification: []\ncreated: %s\nupdated: %s\n---\n", today, today)
	h1 := title
	if ticket != "" {
		h1 = ticket + ": " + title
	}
	fmt.Fprintf(&b, "# %s %s\n", t.Emoji, h1)
	for _, s := range t.Sections {
		fmt.Fprintf(&b, "\n## %s\n", s)
	}
	return b.String()
}

func kebab(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSuffix(s, ".md")) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func humanize(slug string) string {
	s := strings.ReplaceAll(slug, "-", " ")
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
