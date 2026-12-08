package notion

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/check"
	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/gitx"
	"github.com/jakobluthman95/dogumentor/internal/term"
)

// notionStateFile records every Notion page Dogumentor created. Dogumentor only ever writes to
// pages listed here, so pages it did not create are never touched.
const notionStateFile = ".notion.json"

type notionEntry struct {
	PageID   string `json:"pageId"`
	URL      string `json:"url"`
	ParentID string `json:"parentId"`
	// DataSourceID is set for entries Dogumentor created in a database (ParentID is
	// then the database ID). Its schema is used to check --prop values.
	DataSourceID   string `json:"dataSourceId,omitempty"`
	SHA256         string `json:"sha256"`
	SyncedAt       string `json:"syncedAt"`
	LastEditedTime string `json:"lastEditedTime"`
	LastEditedBy   string `json:"lastEditedBy"`
	Title          string `json:"title"`
	// Images maps an image's content hash to its (attached) Notion file upload.
	Images map[string]string `json:"images,omitempty"`
	// NotionHash fingerprints the page content as Notion returned it after the
	// last push, so edits that leave the content alone (sharing, permissions)
	// don't block the next push.
	NotionHash      string `json:"notionHash,omitempty"`
	MarkdownVersion string `json:"markdownVersion,omitempty"`
}

// State maps a doc's path relative to the docs folder to its Notion page.
type State map[string]notionEntry

type SyncState int

const (
	notUploaded SyncState = iota
	synced
	changed
)

func (s SyncState) String() string {
	switch s {
	case synced:
		return "✓ synced"
	case changed:
		return "● changed"
	}
	return "○ local"
}

func LoadState(dir string) (State, error) {
	b, err := os.ReadFile(filepath.Join(dir, notionStateFile))
	if errors.Is(err, os.ErrNotExist) {
		return State{}, nil
	}
	if err != nil {
		return nil, err
	}
	s := State{}
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", notionStateFile, err)
	}
	return s, nil
}

func (s State) save(dir string) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	p := filepath.Join(dir, notionStateFile)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func (s State) Status(dir, rel, path string) SyncState {
	e, ok := s[rel]
	if !ok {
		return notUploaded
	}
	if b, err := os.ReadFile(path); err == nil && docs.Hash(dir, path, b) == e.SHA256 {
		return synced
	}
	return changed
}

// --- commands ---

const notionUsage = `Usage:
  dgm notion status                          list docs and their Notion sync state
  dgm notion push <file.md> --parent <page>  create a Notion page under <page> (URL or ID)
  dgm notion push <file.md> --private        create a top-level private Notion page
  dgm notion push <file.md> --database <db>  add the doc as a new entry in an existing
                                             database (URL, view URL or ID)
  dgm notion push <file.md>                  update the page Dogumentor created for <file.md>
  dgm notion diff <file.md>                  show what an update would change (read-only)
  dgm notion schema <db> [--json]            list a database's properties and options, and
                                             which ones --prop can set (read-only)
  dgm notion info <page> [--json]            show a page's title, parent, last edit and
                                             whether Dogumentor created it (read-only)

  --title <title>  page title (a leading emoji becomes the icon). New pages
                   suggest the doc's H1 (or file name) and ask for a title.
                   Updates keep the title from the last push unless given.
  --prop Name=value  set a database property (repeatable). Supports select,
                   multi_select (comma-separated), status, date, text, number,
                   checkbox, url, email, phone and one-way relations (page URLs
                   or IDs). Option values must already exist in the database.
                   Works on new entries and on updates of entries Dogumentor created.
  --yes            skip the prompts (the suggested title is used)

Updates show a diff against the last pushed version before asking.
Local images (![alt](relative/path.png) inside the docs folder) are uploaded to
Notion and placed where they appear in the doc; unchanged images are reused.
push asks for confirmation unless --yes is given. It only updates pages it
created (recorded in <docs>/.notion.json), and refuses if a page was edited in
Notion since the last push. In a database it only adds entries: it never
creates or changes databases, their properties or their options, and never
sets two-way relations (they would change the linked pages too).

Uses NOTION_API_TOKEN (direct API) when set, otherwise the ntn CLI and its
ntn login. See .env.example and dgm doctor.`

func Run(dir string, args []string) error {
	if len(args) == 0 {
		fmt.Println(notionUsage)
		return nil
	}
	switch args[0] {
	case "status":
		return notionStatusCmd(dir)
	case "push":
		return notionPushCmd(dir, args[1:])
	case "diff":
		return notionDiffCmd(dir, args[1:])
	case "schema":
		return notionSchemaCmd(args[1:])
	case "info":
		return notionInfoCmd(dir, args[1:])
	case "-h", "--help", "help":
		fmt.Println(notionUsage)
		return nil
	}
	return fmt.Errorf("unknown notion command %q (see dgm notion --help)", args[0])
}

func notionStatusCmd(dir string) error {
	state, err := LoadState(dir)
	if err != nil {
		return err
	}
	fmt.Println(term.DimStyle.Render("Using " + notionBackendName()))
	files := docs.MarkdownFiles(dir)
	sort.Slice(files, func(i, j int) bool { return files[i].Rel < files[j].Rel })
	seen := map[string]bool{}
	for _, f := range files {
		seen[f.Rel] = true
		line := fmt.Sprintf("%-10s %s", state.Status(dir, f.Rel, f.Path), f.Rel)
		if e, ok := state[f.Rel]; ok {
			line += "  " + term.DimStyle.Render(term.Link(e.URL))
		}
		fmt.Println(line)
	}
	for rel, e := range state {
		if !seen[rel] {
			fmt.Printf("%-10s %s  %s\n", "✗ missing", rel, term.DimStyle.Render(term.Link(e.URL)))
		}
	}
	return nil
}

func notionPushCmd(dir string, args []string) error {
	fs := flag.NewFlagSet("push", flag.ContinueOnError)
	parent := fs.String("parent", "", "parent page URL or ID (new pages only)")
	private := fs.Bool("private", false, "create a top-level private page instead (new pages only)")
	database := fs.String("database", "", "database URL or ID to add a new entry to (new pages only)")
	var rawProps propFlags
	fs.Var(&rawProps, "prop", "database property Name=value (repeatable)")
	yes := fs.Bool("yes", false, "skip the prompts")
	titleFlag := fs.String("title", "", "page title")
	// Allow flags before and after the file argument.
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return errors.New("push needs a file (see dgm notion --help)")
	}
	arg := fs.Arg(0)
	if err := fs.Parse(fs.Args()[1:]); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return errors.New("push takes exactly one file")
	}

	if path, _, err := docs.ResolveDoc(dir, arg); err == nil {
		check.Warnings(path)
	}
	plan, err := PlanPush(dir, arg, PushOptions{
		Parent: *parent, Private: *private, Database: *database,
		Title: *titleFlag, Props: rawProps,
	})
	if err != nil {
		return err
	}
	for _, note := range plan.Notes {
		fmt.Println(term.DimStyle.Render(note))
	}
	switch plan.Kind {
	case PushUpToDate:
		fmt.Println("Up to date:", term.Link(plan.URL))
		return nil
	case PushContent:
		fmt.Print(plan.Diff)
	case PushCreate:
		if plan.Title, err = term.AskTitle(plan.Title, *yes); err != nil {
			return err
		}
	}
	if err := term.Confirm(plan.Question(), *yes); err != nil {
		return err
	}
	res, err := ApplyPush(dir, plan)
	printPushResult(res)
	if err != nil {
		return err
	}
	fmt.Println("Pushed:", term.Link(res.URL))
	return nil
}

// propsSummary lists the properties a push sets, for the confirmation.
func propsSummary(summary []string) string {
	if len(summary) == 0 {
		return ""
	}
	return " setting " + strings.Join(summary, "; ")
}

// imageSummary describes the images a push includes, for the confirmation.
func imageSummary(images []docs.Image, uploads map[string]string) string {
	if len(images) == 0 {
		return ""
	}
	pending := map[string]bool{}
	for _, image := range images {
		if _, ok := uploads[image.SHA]; !ok {
			pending[image.SHA] = true
		}
	}
	return fmt.Sprintf(" with %d images (%d to upload)", len(images), len(pending))
}

func notionDiffCmd(dir string, args []string) error {
	if len(args) != 1 {
		return errors.New("diff takes exactly one file")
	}
	path, rel, err := docs.ResolveDoc(dir, args[0])
	if err != nil {
		return err
	}
	state, err := LoadState(dir)
	if err != nil {
		return err
	}
	e, ok := state[rel]
	if !ok {
		return fmt.Errorf("%s is not in Notion yet", rel)
	}
	content, err := docs.ReadDocBody(path)
	if err != nil {
		return err
	}
	if state.Status(dir, rel, path) == synced {
		seedSnapshot(dir, e.PageID, content)
		fmt.Println("No changes since the last push:", term.Link(e.URL))
		return nil
	}
	images, err := docs.LocalImages(dir, path, content)
	if err != nil {
		return err
	}
	_, _, body := docs.SplitTitle(content)
	diff, err := pageDiff(dir, rel, e, content, docs.WithPlaceholders(body))
	if err != nil {
		return err
	}
	fmt.Print(diff + imageChanges(e, images))
	return nil
}

// Snapshots of the last pushed content live in <docs>/.notion/<page ID>.md.
// Dogumentor refuses to push over edits made in Notion, so a snapshot always matches
// what is on the page.
func snapshotPath(dir, pageID string) string {
	return filepath.Join(dir, ".notion", pageID+".md")
}

func saveSnapshot(dir, pageID string, content []byte) error {
	p := snapshotPath(dir, pageID)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, content, 0o644)
}

// seedSnapshot saves a missing snapshot for a synced doc: its content is
// exactly what was last pushed.
func seedSnapshot(dir, pageID string, content []byte) {
	if _, err := os.Stat(snapshotPath(dir, pageID)); errors.Is(err, os.ErrNotExist) {
		_ = saveSnapshot(dir, pageID, content)
	}
}

// diffSides returns the last pushed content and the content to push. Without a
// snapshot (pages pushed before snapshots existed) it compares the body with
// Notion's own Markdown export, which also shows formatting differences.
func diffSides(dir string, e notionEntry, content, body []byte) (old, cur []byte, note string, err error) {
	old, err = os.ReadFile(snapshotPath(dir, e.PageID))
	if errors.Is(err, os.ErrNotExist) {
		if old, err = getMarkdown(e.PageID, markdownVersion); err != nil {
			return nil, nil, "", err
		}
		return old, body, "No snapshot from an earlier push: comparing with Notion's Markdown export, so formatting differences show too.", nil
	}
	if err != nil {
		return nil, nil, "", err
	}
	return old, content, "", nil
}

// pageDiff shows what pushing content would change on the page.
func pageDiff(dir, rel string, e notionEntry, content, body []byte) (string, error) {
	old, cur, note, err := diffSides(dir, e, content, body)
	if err != nil {
		return "", err
	}
	return renderDiff(rel, old, cur, note)
}

func renderDiff(rel string, old, cur []byte, note string) (string, error) {
	diff, err := gitx.Diff("notion", "local", rel, old, cur)
	if err != nil || diff == "" {
		return "", err
	}
	if note != "" {
		note = term.DimStyle.Render(note) + "\n"
	}
	return note + diff, nil
}

// parsePageID accepts a page ID (with or without dashes) or a Notion page URL.
func parsePageID(s string) (string, error) {
	s, _, _ = strings.Cut(s, "?")
	s, _, _ = strings.Cut(s, "#")
	s = strings.ReplaceAll(s, "-", "")
	if len(s) >= 32 {
		id := strings.ToLower(s[len(s)-32:])
		if _, err := hex.DecodeString(id); err == nil {
			return id[:8] + "-" + id[8:12] + "-" + id[12:16] + "-" + id[16:20] + "-" + id[20:], nil
		}
	}
	return "", fmt.Errorf("cannot find a Notion page ID in %q", s)
}

// --- Notion API (see notionapi.go for the backends) ---

type notionPage struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	InTrash bool   `json:"in_trash"`
	Parent  struct {
		Type         string `json:"type"`
		PageID       string `json:"page_id"`
		DatabaseID   string `json:"database_id"`
		DataSourceID string `json:"data_source_id"`
	} `json:"parent"`
	LastEditedTime string `json:"last_edited_time"`
	LastEditedBy   struct {
		ID string `json:"id"`
	} `json:"last_edited_by"`
	Properties map[string]struct {
		Type  string `json:"type"`
		Title []struct {
			PlainText string `json:"plain_text"`
		} `json:"title"`
	} `json:"properties"`
}

func (p notionPage) title() string {
	for _, prop := range p.Properties {
		if prop.Type == "title" {
			var b strings.Builder
			for _, t := range prop.Title {
				b.WriteString(t.PlainText)
			}
			if b.Len() > 0 {
				return b.String()
			}
		}
	}
	return "Untitled"
}

func ntn(stdin []byte, args ...string) ([]byte, error) {
	cmd := exec.Command("ntn", args...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return nil, fmt.Errorf("ntn %s: %s", args[0], msg)
		}
		return nil, fmt.Errorf("ntn %s: %w", args[0], err)
	}
	return out, nil
}

const markdownVersion = "v2"

func (e notionEntry) markdownVersion() string {
	if e.MarkdownVersion == "" {
		return "v1"
	}
	return e.MarkdownVersion
}

func getMarkdown(id, version string) ([]byte, error) {
	out, err := notionRequest("GET", "v1/pages/"+id+"/markdown", url.Values{"markdown_version": {version}}, nil)
	if err != nil {
		return nil, err
	}
	var res struct {
		Markdown string `json:"markdown"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return nil, err
	}
	md := res.Markdown
	if md != "" && !strings.HasSuffix(md, "\n") {
		md += "\n"
	}
	return []byte(md), nil
}

// pageContentHash fingerprints a page's content. Image links are left out:
// Notion returns a new signed URL for every read.
func pageContentHash(id, version string) (string, error) {
	md, err := getMarkdown(id, version)
	if err != nil {
		return "", err
	}
	md = imageURLs.ReplaceAll(md, []byte("![$1]()"))
	md = sourceURLs.ReplaceAll(md, []byte(`source=""`))
	return docs.HashBytes(md), nil
}

var (
	imageURLs  = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	sourceURLs = regexp.MustCompile(`source="[^"]*"`)
)

func getPage(id string) (notionPage, error) {
	var p notionPage
	out, err := notionRequest("GET", "v1/pages/"+id, nil, nil)
	if err != nil {
		return p, err
	}
	return p, json.Unmarshal(out, &p)
}

// createPage creates a new entry in a data source when dataSourceID is set,
// otherwise a page under parentID, or a top-level private page when both are
// empty. It never creates databases. "title" is the ID of the title property
// in every database, whatever its name.
func createPage(parentID, dataSourceID, title string, body []byte, props map[string]any) (string, []notionWarning, error) {
	req := map[string]any{"markdown": string(body), "markdown_version": markdownVersion}
	switch {
	case dataSourceID != "":
		req["parent"] = map[string]string{"data_source_id": dataSourceID}
	case parentID != "":
		req["parent"] = map[string]string{"page_id": parentID}
	}
	properties := map[string]any{}
	for k, v := range props {
		properties[k] = v
	}
	if title != "" {
		properties["title"] = map[string]any{"title": []any{map[string]any{"type": "text", "text": map[string]string{"content": title}}}}
	}
	if len(properties) > 0 {
		req["properties"] = properties
	}
	payload, _ := json.Marshal(req)
	out, err := notionRequest("POST", "v1/pages", nil, payload)
	if err != nil {
		return "", nil, err
	}
	var res struct {
		ID       string          `json:"id"`
		Warnings []notionWarning `json:"warnings"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return "", nil, err
	}
	if res.ID == "" {
		return "", nil, fmt.Errorf("creating the page returned no page ID: %.200s", out)
	}
	return res.ID, res.Warnings, nil
}

// editPage replaces a page's content. It never deletes child pages or databases.
func editPage(id string, body []byte) ([]notionWarning, error) {
	payload, _ := json.Marshal(map[string]any{
		"type":             "replace_content",
		"replace_content":  map[string]string{"new_str": string(body)},
		"markdown_version": markdownVersion,
	})
	out, err := notionRequest("PATCH", "v1/pages/"+id+"/markdown", nil, payload)
	if err != nil {
		return nil, err
	}
	var res struct {
		Warnings []notionWarning `json:"warnings"`
	}
	_ = json.Unmarshal(out, &res)
	return res.Warnings, nil
}

type notionWarning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func printNotionWarnings(warnings []notionWarning) {
	for _, w := range warnings {
		fmt.Fprintf(os.Stderr, "⚠️ Notion: %s: %s\n", w.Code, w.Message)
	}
	if len(warnings) > 0 {
		fmt.Fprintln(os.Stderr, "Some content may not look as intended in Notion; see skills/dogumentor/notion-markdown.md.")
	}
}

// setTitleIcon sets the title, icon and any database properties of a page Dogumentor
// created.
func setTitleIcon(id, title, icon string, extra map[string]any) error {
	req := map[string]any{}
	properties := map[string]any{}
	for k, v := range extra {
		properties[k] = v
	}
	if title != "" {
		properties["title"] = map[string]any{"title": []any{map[string]any{"text": map[string]string{"content": title}}}}
	}
	if len(properties) > 0 {
		req["properties"] = properties
	}
	if icon != "" {
		req["icon"] = map[string]string{"type": "emoji", "emoji": icon}
	}
	if len(req) == 0 {
		return nil
	}
	body, _ := json.Marshal(req)
	_, err := notionRequest("PATCH", "v1/pages/"+id, nil, body)
	return err
}
