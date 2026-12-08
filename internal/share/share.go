package share

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/check"
	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/gitx"
	"github.com/jakobluthman95/dogumentor/internal/history"
	"github.com/jakobluthman95/dogumentor/internal/render"
	"github.com/jakobluthman95/dogumentor/internal/term"
)

// Sharing publishes a doc as a secret (unlisted) GitHub gist through the gh
// CLI: anyone with the link can read it, nobody else can find it. Local images
// are committed into the gist's git repo and the uploaded copy of the doc links
// to their raw URLs. The local doc is never changed.

// shareStateFile records every gist Dogumentor created. Dogumentor only ever updates or
// deletes gists listed here.
const shareStateFile = ".share.json"

type shareEntry struct {
	GistID   string `json:"gistId"`
	URL      string `json:"url"`
	Owner    string `json:"owner"`
	File     string `json:"file"` // the doc's file name inside the gist
	Title    string `json:"title"`
	SHA256   string `json:"sha256"`
	SharedAt string `json:"sharedAt"`
	// Images maps an image's content hash to its file name inside the gist.
	Images map[string]string `json:"images,omitempty"`
}

type shareState map[string]shareEntry

func loadShareState(dir string) (shareState, error) {
	b, err := os.ReadFile(filepath.Join(dir, shareStateFile))
	if errors.Is(err, os.ErrNotExist) {
		return shareState{}, nil
	}
	if err != nil {
		return nil, err
	}
	s := shareState{}
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", shareStateFile, err)
	}
	return s, nil
}

func (s shareState) save(dir string) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	p := filepath.Join(dir, shareStateFile)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

const shareUsage = `Usage:
  dgm share <file.md>      share a doc as a secret GitHub gist (only people with
                           the link can open it); updates the same gist if the
                           doc was shared before
  dgm share status         list shared docs and whether they changed since
  dgm share rm <file.md>   delete the gist and forget it

  --yes  skip the confirmation prompt

Gists are created with GITHUB_TOKEN if set (see .env.example), otherwise with
the gh CLI, on the account the token or gh belongs to. Local
images (![alt](relative/path.png) inside the docs folder) are uploaded into the
gist and linked by URL in the shared copy; your doc is never changed. Shares are
recorded in <docs>/.share.json, and Dogumentor only touches gists listed there.`

func Run(dir string, args []string) error {
	if len(args) == 0 {
		fmt.Println(shareUsage)
		return nil
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Println(shareUsage)
		return nil
	case "status":
		return shareStatusCmd(dir)
	case "rm":
		return shareRmCmd(dir, args[1:])
	}
	return shareCmd(dir, args)
}

func shareStatusCmd(dir string) error {
	state, err := loadShareState(dir)
	if err != nil {
		return err
	}
	fmt.Println(term.DimStyle.Render("Using " + githubBackendName()))
	if len(state) == 0 {
		fmt.Println("No shared docs yet (dgm share <file.md>).")
		return nil
	}
	rels := make([]string, 0, len(state))
	for rel := range state {
		rels = append(rels, rel)
	}
	sort.Strings(rels)
	for _, rel := range rels {
		e := state[rel]
		status := "✓ shared"
		if b, err := os.ReadFile(filepath.Join(dir, rel)); err != nil {
			status = "✗ missing"
		} else if docs.Hash(dir, filepath.Join(dir, rel), b) != e.SHA256 {
			status = "● changed"
		}
		fmt.Printf("%-10s %s  %s\n", status, rel, term.DimStyle.Render(term.Link(e.URL)))
	}
	return nil
}

func shareCmd(dir string, args []string) error {
	fs := flag.NewFlagSet("share", flag.ContinueOnError)
	yes := fs.Bool("yes", false, "skip the confirmation prompt")
	arg, err := term.ParseFileArgs(fs, args)
	if err != nil {
		return fmt.Errorf("share %w", err)
	}
	if path, _, err := docs.ResolveDoc(dir, arg); err == nil {
		check.Warnings(path)
	}
	plan, err := PlanShare(dir, arg)
	if err != nil {
		return err
	}
	if plan.Kind == ShareUnchanged {
		fmt.Println("Unchanged:", term.Link(plan.URL))
		return nil
	}
	if err := term.Confirm(plan.Question(), *yes); err != nil {
		return err
	}
	res, err := ApplyShare(dir, plan)
	if res != nil {
		for _, problem := range res.Problems {
			fmt.Fprintln(os.Stderr, "dgm:", problem)
		}
	}
	if err != nil {
		return err
	}
	if plan.Kind == ShareUpdate {
		fmt.Println("Updated:", term.Link(res.URL))
	} else {
		fmt.Println("Shared:", term.Link(res.URL))
	}
	return nil
}

type ShareKind int

const (
	ShareUnchanged ShareKind = iota
	ShareCreate
	ShareUpdate
)

// SharePlan is what sharing a doc would do. PlanShare writes nothing;
// ApplyShare writes after the caller confirmed, and refuses if the doc or its
// share changed in between.
type SharePlan struct {
	Rel       string
	Kind      ShareKind
	URL       string
	NewImages []string

	path    string
	hash    string
	title   string
	content []byte
	images  []docs.Image
	entry   shareEntry
}

type ShareResult struct {
	URL      string
	Problems []string
}

func (p *SharePlan) Question() string {
	summary := ""
	if len(p.NewImages) > 0 {
		summary = fmt.Sprintf(" (uploading %d image(s): %s)", len(p.NewImages), strings.Join(p.NewImages, ", "))
	}
	if p.Kind == ShareUpdate {
		return fmt.Sprintf("Update the shared gist %s with %s%s?", term.Link(p.URL), p.Rel, summary)
	}
	return fmt.Sprintf("Share %s as a secret gist (anyone with the link can read it)%s?", p.Rel, summary)
}

func PlanShare(dir, arg string) (*SharePlan, error) {
	path, rel, err := docs.ResolveDoc(dir, arg)
	if err != nil {
		return nil, err
	}
	content, err := docs.ReadDocBody(path)
	if err != nil {
		return nil, err
	}
	images, err := docs.LocalImages(dir, path, content)
	if err != nil {
		return nil, err
	}
	state, err := loadShareState(dir)
	if err != nil {
		return nil, err
	}
	p := &SharePlan{
		Rel: rel, path: path, hash: docs.Hash(dir, path, content),
		title: docs.Title(rel, content), content: content, images: images,
		Kind: ShareCreate,
	}
	e, exists := state[rel]
	if exists {
		p.entry, p.URL, p.Kind = e, e.URL, ShareUpdate
		if e.SHA256 == p.hash {
			p.Kind = ShareUnchanged
			return p, nil
		}
	}
	for _, image := range images {
		if _, ok := e.Images[image.SHA]; !ok {
			p.NewImages = append(p.NewImages, image.Ref)
		}
	}
	return p, nil
}

func ApplyShare(dir string, p *SharePlan) (*ShareResult, error) {
	if p.Kind == ShareUnchanged {
		return &ShareResult{URL: p.URL}, nil
	}
	content, err := docs.ReadDocBody(p.path)
	if err != nil {
		return nil, err
	}
	if docs.Hash(dir, p.path, content) != p.hash {
		return nil, fmt.Errorf("%s changed since the share was reviewed; review it again", p.Rel)
	}
	state, err := loadShareState(dir)
	if err != nil {
		return nil, err
	}
	e, exists := state[p.Rel]
	switch {
	case p.Kind == ShareCreate && exists:
		return nil, fmt.Errorf("%s was shared in the meantime (%s); review it again", p.Rel, e.URL)
	case p.Kind == ShareUpdate && (!exists || e.GistID != p.entry.GistID || e.SHA256 != p.entry.SHA256):
		return nil, fmt.Errorf("the share of %s changed since it was reviewed; review it again", p.Rel)
	}

	res := &ShareResult{}
	if p.Kind == ShareCreate {
		// Create the gist first: its ID is needed for the image URLs. It starts
		// with image placeholders and gets the real links in the push below.
		if e, err = createGist(filepath.Base(p.Rel), p.title, docs.WithPlaceholders(content)); err != nil {
			return nil, err
		}
		// Record it right away so a failure below retries as an update
		// instead of creating a second gist.
		state[p.Rel] = e
		if err := state.save(dir); err != nil {
			return nil, err
		}
	}
	res.URL = e.URL

	if e.Title != p.title {
		if err := setGistDescription(e.GistID, p.title); err != nil {
			res.Problems = append(res.Problems, fmt.Sprint("could not update the gist description: ", err))
		} else {
			e.Title = p.title
		}
	}
	files, err := pushToGist(e, content, p.images)
	if err != nil {
		state[p.Rel] = e
		_ = state.save(dir)
		return res, fmt.Errorf("%s: %w; run dgm share again to retry", e.URL, err)
	}
	e.SHA256 = p.hash
	e.SharedAt = time.Now().UTC().Format(time.RFC3339)
	e.Images = files
	state[p.Rel] = e
	if err := state.save(dir); err != nil {
		return res, err
	}
	history.RecordFile(dir, p.Rel, history.Share)
	return res, nil
}

func createGist(file, title string, content []byte) (shareEntry, error) {
	var g struct {
		ID      string `json:"id"`
		HTMLURL string `json:"html_url"`
		Owner   struct {
			Login string `json:"login"`
		} `json:"owner"`
	}
	if githubToken() != "" {
		body, _ := json.Marshal(map[string]any{
			"description": title,
			"public":      false,
			"files":       map[string]any{file: map[string]string{"content": string(content)}},
		})
		out, err := githubAPI(http.MethodPost, "gists", body)
		if err != nil {
			return shareEntry{}, err
		}
		if err := json.Unmarshal(out, &g); err != nil {
			return shareEntry{}, err
		}
	} else {
		out, err := gitx.GH(content, "gist", "create", "--filename", file, "--desc", title, "-")
		if err != nil {
			return shareEntry{}, err
		}
		u := strings.TrimSpace(string(out))
		g.ID = u[strings.LastIndex(u, "/")+1:]
		if g.ID == "" {
			return shareEntry{}, fmt.Errorf("unexpected gh gist create output %q", u)
		}
		meta, err := gitx.GH(nil, "api", "gists/"+g.ID)
		if err != nil {
			return shareEntry{}, err
		}
		if err := json.Unmarshal(meta, &g); err != nil {
			return shareEntry{}, err
		}
	}
	if g.ID == "" || g.Owner.Login == "" {
		return shareEntry{}, errors.New("creating the gist returned no ID or owner")
	}
	return shareEntry{GistID: g.ID, URL: g.HTMLURL, Owner: g.Owner.Login, File: file, Title: title}, nil
}

func setGistDescription(id, title string) error {
	if githubToken() != "" {
		body, _ := json.Marshal(map[string]string{"description": title})
		_, err := githubAPI(http.MethodPatch, "gists/"+id, body)
		return err
	}
	_, err := gitx.GH(nil, "gist", "edit", id, "--desc", title)
	return err
}

// deleteGist deletes a gist. A gist that is already gone is not an error.
func deleteGist(id string) (alreadyGone bool, err error) {
	if githubToken() != "" {
		_, err = githubAPI(http.MethodDelete, "gists/"+id, nil)
	} else {
		_, err = gitx.GH(nil, "gist", "delete", id, "--yes")
	}
	if err != nil && (strings.Contains(strings.ToLower(err.Error()), "not found") || strings.Contains(err.Error(), "404")) {
		return true, nil
	}
	return false, err
}

// pushToGist clones the gist, writes the doc with its local images linked to
// their raw gist URLs, adds the images, drops images the doc no longer uses
// and pushes. It returns the image files now in the gist, by content hash.
func pushToGist(e shareEntry, content []byte, images []docs.Image) (map[string]string, error) {
	tmp, err := os.MkdirTemp("", "dgm-share-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	repo := filepath.Join(tmp, "gist")
	// HTTPS with the token (or gh) as the credential helper: works without SSH
	// keys or known_hosts entries for gist.github.com.
	if _, err := gitx.Git(tmp, append(gitCredentials(), "clone", "--quiet", "https://gist.github.com/"+e.GistID+".git", repo)...); err != nil {
		return nil, err
	}

	files := map[string]string{}
	urls := map[string]string{}
	for _, image := range images {
		// "zz-" sorts images after the doc, so the gist page shows the doc first.
		name := "zz-image-" + image.SHA[:12] + strings.ToLower(filepath.Ext(image.Path))
		files[image.SHA] = name
		urls[image.Ref] = fmt.Sprintf("https://gist.githubusercontent.com/%s/%s/raw/%s", e.Owner, e.GistID, name)
		if _, err := os.Stat(filepath.Join(repo, name)); err == nil {
			continue
		}
		b, err := os.ReadFile(image.Path)
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(repo, name), b, 0o644); err != nil {
			return nil, err
		}
	}
	// Remove images the doc no longer references.
	entries, err := os.ReadDir(repo)
	if err != nil {
		return nil, err
	}
	keep := map[string]bool{e.File: true}
	for _, name := range files {
		keep[name] = true
	}
	for _, d := range entries {
		if !d.IsDir() && !keep[d.Name()] {
			if err := os.Remove(filepath.Join(repo, d.Name())); err != nil {
				return nil, err
			}
		}
	}
	if err := os.WriteFile(filepath.Join(repo, e.File), render.ForGist(docs.WithRawURLs(content, urls)), 0o644); err != nil {
		return nil, err
	}

	if _, err := gitx.Git(repo, "add", "-A"); err != nil {
		return nil, err
	}
	if out, err := gitx.Git(repo, "status", "--porcelain"); err != nil {
		return nil, err
	} else if len(bytes.TrimSpace(out)) == 0 {
		return files, nil
	}
	if _, err := gitx.Git(repo, "commit", "--quiet", "-m", "dgm share"); err != nil {
		return nil, err
	}
	if _, err := gitx.Git(repo, append(gitCredentials(), "push", "--quiet")...); err != nil {
		return nil, err
	}
	return files, nil
}

func shareRmCmd(dir string, args []string) error {
	fs := flag.NewFlagSet("rm", flag.ContinueOnError)
	yes := fs.Bool("yes", false, "skip the confirmation prompt")
	arg, err := term.ParseFileArgs(fs, args)
	if err != nil {
		return fmt.Errorf("share rm %w", err)
	}
	rel, err := shareRel(dir, arg)
	if err != nil {
		return err
	}
	state, err := loadShareState(dir)
	if err != nil {
		return err
	}
	e, ok := state[rel]
	if !ok {
		return fmt.Errorf("%s is not shared (see dgm share status)", rel)
	}
	if err := term.Confirm(fmt.Sprintf("Delete the gist %s for %s? The link stops working for everyone.", term.Link(e.URL), rel), *yes); err != nil {
		return err
	}
	gone, err := Unshare(dir, rel, e.GistID)
	if err != nil {
		return err
	}
	if gone {
		fmt.Println(term.DimStyle.Render("The gist was already gone."))
	}
	fmt.Println("Deleted the share for", rel)
	return nil
}

// shareRel looks a doc up by its path relative to the docs folder: the doc
// itself may be gone already.
func shareRel(dir, arg string) (string, error) {
	rel := arg
	if filepath.IsAbs(arg) || strings.HasPrefix(arg, "~") {
		p, err := docs.ExpandPath(arg)
		if err != nil {
			return "", err
		}
		if rel, err = filepath.Rel(dir, p); err != nil {
			return "", err
		}
	}
	return filepath.Clean(rel), nil
}

// Unshare deletes the gist recorded for rel and forgets it. gistID is the gist
// the caller confirmed; a different recorded gist is refused.
func Unshare(dir, rel, gistID string) (alreadyGone bool, err error) {
	state, err := loadShareState(dir)
	if err != nil {
		return false, err
	}
	e, ok := state[rel]
	if !ok {
		return false, fmt.Errorf("%s is not shared (see dgm share status)", rel)
	}
	if e.GistID != gistID {
		return false, fmt.Errorf("the share of %s changed since it was reviewed; review it again", rel)
	}
	if alreadyGone, err = deleteGist(e.GistID); err != nil {
		return false, err
	}
	delete(state, rel)
	return alreadyGone, state.save(dir)
}

// Entry is a doc's share as the desktop app shows it.
type Entry struct {
	GistID   string `json:"gistId"`
	URL      string `json:"url"`
	Title    string `json:"title"`
	SharedAt string `json:"sharedAt"`
	Changed  bool   `json:"changed"`
	Missing  bool   `json:"missing"`
}

// Status lists every shared doc by its path relative to the docs folder.
func Status(dir string) (map[string]Entry, error) {
	state, err := loadShareState(dir)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Entry, len(state))
	for rel, e := range state {
		entry := Entry{GistID: e.GistID, URL: e.URL, Title: e.Title, SharedAt: e.SharedAt}
		if b, err := os.ReadFile(filepath.Join(dir, rel)); err != nil {
			entry.Missing = true
		} else if docs.Hash(dir, filepath.Join(dir, rel), b) != e.SHA256 {
			entry.Changed = true
		}
		out[rel] = entry
	}
	return out, nil
}

// gitCredentials makes git authenticate with GITHUB_TOKEN, or with gh's login
// when no token is set, and with nothing else. The token is read from the
// environment by the helper, so it never appears on a command line.
func gitCredentials() []string {
	helper := "!gh auth git-credential"
	if githubToken() != "" {
		helper = `!f() { test "$1" = get && echo username=x-access-token && echo "password=$GITHUB_TOKEN"; }; f`
	}
	return []string{"-c", "credential.helper=", "-c", "credential.helper=" + helper}
}

var httpClient = &http.Client{Timeout: 60 * time.Second}

func githubToken() string { return os.Getenv("GITHUB_TOKEN") }

func githubBackendName() string {
	if githubToken() != "" {
		return "GitHub API (GITHUB_TOKEN)"
	}
	return "gh CLI (gh auth login)"
}

func githubAPI(method, path string, body []byte) ([]byte, error) {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, "https://api.github.com/"+path, r)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+githubToken())
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("github %s %s: %w", method, path, err)
	}
	defer res.Body.Close()
	out, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 {
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(out, &e)
		return nil, fmt.Errorf("github %s %s: %s (HTTP %d)", method, path, e.Message, res.StatusCode)
	}
	return out, nil
}
