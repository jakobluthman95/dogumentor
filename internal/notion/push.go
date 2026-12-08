package notion

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/history"
	"github.com/jakobluthman95/dogumentor/internal/term"
)

// A push is split into PlanPush, which runs every check and works out what
// would change without writing anything, and ApplyPush, which writes. Callers
// confirm in between: the CLI with a prompt, the desktop app with a dialog.
// ApplyPush repeats the checks that guard Notion, so a plan that went stale
// while it waited for confirmation is refused rather than applied.

type PushOptions struct {
	Parent   string
	Private  bool
	Database string
	Title    string
	Props    []string
}

type PushKind int

const (
	PushUpToDate PushKind = iota
	PushCreate
	PushContent
	PushProps
)

type Warning = notionWarning

type PushPlan struct {
	Rel  string
	Kind PushKind
	// URL is the existing page's URL; empty for new pages.
	URL string
	// Title is the page title. For new pages it is a suggestion the caller
	// may replace before ApplyPush.
	Title string
	// Where describes where a new page goes.
	Where string
	// Diff is the unified content diff of an update, with image changes.
	Diff string
	// Old and New are the two sides of an update's content diff.
	Old, New    string
	Notes       []string
	PropSummary []string

	path           string
	hash           string
	content, body  []byte
	icon           string
	images         []docs.Image
	uploads        map[string]string
	previousImages map[string]string
	props          map[string]any
	entry          notionEntry
	parentID       string
	dataSourceID   string
}

type PushResult struct {
	URL      string
	Warnings []Warning
	// Problems are failures after the content was written, which the push
	// survives.
	Problems []string
}

// Question is the confirmation shown before ApplyPush.
func (p *PushPlan) Question() string {
	switch p.Kind {
	case PushContent:
		return fmt.Sprintf("Replace the content of %s (%q) with %s%s%s?", term.Link(p.URL), p.Title, p.Rel, imageSummary(p.images, p.uploads), propsSummary(p.PropSummary))
	case PushProps:
		return fmt.Sprintf("Update the properties of %s (%q)%s?", term.Link(p.URL), p.Title, propsSummary(p.PropSummary))
	case PushCreate:
		what := "page"
		if p.dataSourceID != "" {
			what = "entry"
		}
		return fmt.Sprintf("Create a new %s %q from %s%s%s in %s?", what, p.Title, p.Rel, imageSummary(p.images, p.uploads), propsSummary(p.PropSummary), p.Where)
	}
	return ""
}

func PlanPush(dir, arg string, opts PushOptions) (*PushPlan, error) {
	path, rel, err := docs.ResolveDoc(dir, arg)
	if err != nil {
		return nil, err
	}
	content, err := docs.ReadDocBody(path)
	if err != nil {
		return nil, err
	}
	icon, title, body := docs.SplitTitle(content)
	images, err := docs.LocalImages(dir, path, content)
	if err != nil {
		return nil, err
	}
	body = docs.WithPlaceholders(body)
	state, err := LoadState(dir)
	if err != nil {
		return nil, err
	}

	p := &PushPlan{
		Rel: rel, path: path, hash: docs.Hash(dir, path, content),
		content: content, body: body, icon: icon, images: images,
		uploads: map[string]string{},
	}
	if e, ok := state[rel]; ok {
		if opts.Parent != "" || opts.Private || opts.Database != "" {
			return nil, fmt.Errorf("%s is already in Notion (%s); --parent, --private and --database only apply to new pages", rel, e.URL)
		}
		if len(opts.Props) > 0 && e.DataSourceID == "" {
			return nil, fmt.Errorf("%s is not a database entry; --prop only applies to pages Dogumentor created in a database", rel)
		}
		p.entry, p.URL = e, e.URL
		p.parentID, p.dataSourceID = e.ParentID, e.DataSourceID
		contentChanged := state.Status(dir, rel, path) != synced
		if !contentChanged && len(opts.Props) == 0 {
			seedSnapshot(dir, e.PageID, content)
			p.Kind = PushUpToDate
			return p, nil
		}
		note, err := checkNotEdited(rel, e)
		if err != nil {
			return nil, err
		}
		if note != "" {
			p.Notes = append(p.Notes, note)
		}
		switch {
		case opts.Title != "":
			title = opts.Title
		case e.Title != "":
			title = e.Title
		}
		p.Title = title
		if len(opts.Props) > 0 {
			ds, err := getDataSource(e.DataSourceID)
			if err != nil {
				return nil, fmt.Errorf("cannot read the database of %s: %w", rel, err)
			}
			if p.props, p.PropSummary, err = buildProps(ds, opts.Props, getPage); err != nil {
				return nil, err
			}
		}
		p.previousImages = e.Images
		for sha, id := range e.Images {
			p.uploads[sha] = id
		}
		if !contentChanged {
			p.Kind = PushProps
			return p, nil
		}
		p.Kind = PushContent
		old, cur, diffNote, err := diffSides(dir, e, content, body)
		if err != nil {
			return nil, err
		}
		p.Old, p.New = string(old), string(cur)
		diff, err := renderDiff(rel, old, cur, diffNote)
		if err != nil {
			return nil, err
		}
		p.Diff = diff + imageChanges(e, images)
		return p, nil
	}

	targets := 0
	for _, set := range []bool{opts.Parent != "", opts.Private, opts.Database != ""} {
		if set {
			targets++
		}
	}
	if targets != 1 {
		return nil, fmt.Errorf("%s is not in Notion yet; pass one of --parent <page URL or ID>, --database <database URL or ID> or --private", rel)
	}
	if len(opts.Props) > 0 && opts.Database == "" {
		return nil, errors.New("--prop only applies to database entries (--database)")
	}
	p.Kind = PushCreate
	p.Where = "your private pages"
	switch {
	case opts.Database != "":
		ds, err := resolveDataSource(opts.Database)
		if err != nil {
			return nil, err
		}
		if p.props, p.PropSummary, err = buildProps(ds, opts.Props, getPage); err != nil {
			return nil, err
		}
		p.parentID, p.dataSourceID = ds.Parent.DatabaseID, ds.ID
		p.Where = fmt.Sprintf("the database %q", ds.name())
		if ds.DatabaseURL != "" {
			p.Where += " (" + term.Link(ds.DatabaseURL) + ")"
		}
	case !opts.Private:
		if p.parentID, err = parsePageID(opts.Parent); err != nil {
			return nil, err
		}
		parent, err := getPage(p.parentID)
		if err != nil {
			return nil, fmt.Errorf("cannot read parent page: %w", err)
		}
		p.Where = fmt.Sprintf("%q (%s)", parent.title(), term.Link(parent.URL))
	}
	p.Title = opts.Title
	if p.Title == "" {
		p.Title = strings.TrimSpace(icon + " " + title)
	}
	if p.Title == "" {
		p.Title = docs.TitleFromFile(rel)
	}
	return p, nil
}

// checkNotEdited refuses a page that is in the trash or whose content was
// edited in Notion since the last push. Edits that leave the content alone
// (sharing, permissions) only return a note.
func checkNotEdited(rel string, e notionEntry) (string, error) {
	page, err := getPage(e.PageID)
	if err != nil {
		return "", err
	}
	if page.InTrash {
		return "", fmt.Errorf("the Notion page for %s is in the trash; restore it or remove its entry from %s", rel, notionStateFile)
	}
	if page.LastEditedTime == e.LastEditedTime && page.LastEditedBy.ID == e.LastEditedBy {
		return "", nil
	}
	if e.NotionHash == "" {
		return "", fmt.Errorf("%s was edited in Notion since the last push (%s); not overwriting", e.URL, page.LastEditedTime)
	}
	current, err := pageContentHash(e.PageID, e.markdownVersion())
	if err != nil {
		return "", err
	}
	if current != e.NotionHash {
		return "", fmt.Errorf("the content of %s was edited in Notion since the last push (%s); not overwriting", e.URL, page.LastEditedTime)
	}
	return "The page changed in Notion since the last push, but not its content (for example sharing or permissions).", nil
}

func ApplyPush(dir string, p *PushPlan) (*PushResult, error) {
	if p.Kind == PushUpToDate {
		return &PushResult{URL: p.URL}, nil
	}
	content, err := docs.ReadDocBody(p.path)
	if err != nil {
		return nil, err
	}
	if docs.Hash(dir, p.path, content) != p.hash {
		return nil, fmt.Errorf("%s changed since the push was reviewed; review it again", p.Rel)
	}
	state, err := LoadState(dir)
	if err != nil {
		return nil, err
	}
	e, inState := state[p.Rel]
	if p.Kind == PushCreate {
		if inState {
			return nil, fmt.Errorf("%s was pushed to Notion in the meantime (%s); review it again", p.Rel, e.URL)
		}
		if strings.TrimSpace(p.Title) == "" {
			return nil, errors.New("new pages need a title")
		}
	} else {
		if !inState || e.PageID != p.entry.PageID || e.LastEditedTime != p.entry.LastEditedTime {
			return nil, fmt.Errorf("the Notion record for %s changed since the push was reviewed; review it again", p.Rel)
		}
		if _, err := checkNotEdited(p.Rel, e); err != nil {
			return nil, err
		}
	}

	res := &PushResult{}
	pageID := p.entry.PageID
	switch p.Kind {
	case PushContent:
		if err := uploadImages(p.images, p.uploads); err != nil {
			return nil, err
		}
		if res.Warnings, err = editPage(pageID, p.body); err != nil {
			return nil, err
		}
	case PushCreate:
		// Upload first: a failed upload leaves Notion untouched
		if err := uploadImages(p.images, p.uploads); err != nil {
			return nil, err
		}
		if pageID, res.Warnings, err = createPage(p.parentID, p.dataSourceID, p.Title, p.body, p.props); err != nil {
			return nil, err
		}
	}
	contentWritten := p.Kind != PushProps

	icon, title := p.icon, p.Title
	if head, tail, ok := strings.Cut(title, " "); ok && docs.IsEmoji(head) {
		icon, title = head, strings.TrimSpace(tail)
	}
	if err := setTitleIcon(pageID, title, icon, p.props); err != nil {
		res.Problems = append(res.Problems, fmt.Sprint("content pushed, but setting the title/icon/properties failed: ", err))
	}
	// The page is written either way: record it, but leave it "changed" when
	// images failed so the next push retries
	var imageErr error
	if contentWritten {
		imageErr = attachImages(pageID, p.images, p.uploads)
	}
	hash, attached := p.hash, map[string]string{}
	for _, image := range p.images {
		attached[image.SHA] = p.uploads[image.SHA]
	}
	if imageErr != nil {
		hash, attached = "", p.previousImages
	}

	// Read the page back so the next push can tell whether anyone else edited it.
	notionHash, err := pageContentHash(pageID, markdownVersion)
	if err != nil {
		res.Problems = append(res.Problems, fmt.Sprint("pushed, but could not fingerprint the page content: ", err))
	}
	page, err := getPage(pageID)
	if err != nil {
		return res, fmt.Errorf("page written but could not be read back: %w", err)
	}
	res.URL = page.URL
	state[p.Rel] = notionEntry{
		PageID:          page.ID,
		URL:             page.URL,
		ParentID:        p.parentID,
		DataSourceID:    p.dataSourceID,
		SHA256:          hash,
		SyncedAt:        time.Now().UTC().Format(time.RFC3339),
		LastEditedTime:  page.LastEditedTime,
		LastEditedBy:    page.LastEditedBy.ID,
		Title:           strings.TrimSpace(icon + " " + title),
		Images:          attached,
		NotionHash:      notionHash,
		MarkdownVersion: markdownVersion,
	}
	if err := state.save(dir); err != nil {
		return res, err
	}
	if err := saveSnapshot(dir, page.ID, content); err != nil {
		res.Problems = append(res.Problems, fmt.Sprint("pushed, but saving the snapshot for the next diff failed: ", err))
	}
	if contentWritten {
		history.RecordFile(dir, p.Rel, history.NotionPush)
	}
	if imageErr != nil {
		return res, fmt.Errorf("page pushed (%s), but images failed: %w; push again to retry", page.URL, imageErr)
	}
	return res, nil
}

// DiffSides returns what is on a doc's Notion page and what a push would put
// there. note explains a comparison against Notion's own export.
func DiffSides(dir, arg string) (old, cur []byte, note string, err error) {
	path, rel, err := docs.ResolveDoc(dir, arg)
	if err != nil {
		return nil, nil, "", err
	}
	state, err := LoadState(dir)
	if err != nil {
		return nil, nil, "", err
	}
	e, ok := state[rel]
	if !ok {
		return nil, nil, "", fmt.Errorf("%s is not in Notion yet", rel)
	}
	content, err := docs.ReadDocBody(path)
	if err != nil {
		return nil, nil, "", err
	}
	_, _, body := docs.SplitTitle(content)
	return diffSides(dir, e, content, docs.WithPlaceholders(body))
}

func printPushResult(res *PushResult) {
	if res == nil {
		return
	}
	printNotionWarnings(res.Warnings)
	for _, problem := range res.Problems {
		fmt.Fprintln(os.Stderr, "dgm:", problem)
	}
}

// PageStatus is a doc's Notion page as the desktop app shows it. State is
// "synced", "changed" or "missing" (the doc is gone); docs without a page are
// not listed.
type PageStatus struct {
	State    string `json:"state"`
	PageID   string `json:"pageId"`
	URL      string `json:"url"`
	Title    string `json:"title"`
	SyncedAt string `json:"syncedAt"`
}

func Statuses(dir string) (map[string]PageStatus, error) {
	state, err := LoadState(dir)
	if err != nil {
		return nil, err
	}
	out := make(map[string]PageStatus, len(state))
	for rel, e := range state {
		s := PageStatus{PageID: e.PageID, URL: e.URL, Title: e.Title, SyncedAt: e.SyncedAt, State: "changed"}
		path := filepath.Join(dir, rel)
		if _, err := os.Stat(path); err != nil {
			s.State = "missing"
		} else if state.Status(dir, rel, path) == synced {
			s.State = "synced"
		}
		out[rel] = s
	}
	return out, nil
}

// SnapshotPath is where the last pushed content of a page is kept.
func SnapshotPath(dir, pageID string) string { return snapshotPath(dir, pageID) }
