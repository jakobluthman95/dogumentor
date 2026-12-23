// Package board keeps whiteboards: Excalidraw files (.excalidraw) in the docs
// folder, and drafts that were never saved in the config folder.
package board

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/setup"
)

const (
	Ext         = ".excalidraw"
	MaxBytes    = 5 << 20
	DraftPrefix = "draft:"
	DraftMaxAge = 30 * 24 * time.Hour
)

func IsBoard(p string) bool { return strings.EqualFold(filepath.Ext(p), Ext) }

// Empty is a blank board.
func Empty(name string) []byte {
	b, _ := json.MarshalIndent(map[string]any{
		"type":     "excalidraw",
		"version":  2,
		"source":   "dogumentor",
		"elements": []any{},
		"appState": map[string]any{"name": name, "viewBackgroundColor": "#ffffff"},
		"files":    map[string]any{},
	}, "", "  ")
	return b
}

type scene struct {
	Type     string                     `json:"type"`
	Elements []map[string]any           `json:"elements"`
	AppState map[string]any             `json:"appState"`
	Files    map[string]json.RawMessage `json:"files"`
}

func parse(b []byte) (*scene, error) {
	if len(b) > MaxBytes {
		return nil, fmt.Errorf("the board is larger than %d MB", MaxBytes>>20)
	}
	var s scene
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, fmt.Errorf("not an Excalidraw board: %w", err)
	}
	if s.Type != "excalidraw" {
		return nil, errors.New(`not an Excalidraw board: "type" isn't "excalidraw"`)
	}
	if s.Elements == nil {
		s.Elements = []map[string]any{}
	}
	return &s, nil
}

// Validate checks that b is an Excalidraw board within the size limit.
func Validate(b []byte) error {
	_, err := parse(b)
	return err
}

// Name is the board's title: appState.name, or one made from the file name.
func Name(ref string, b []byte) string {
	var s struct {
		AppState struct {
			Name string `json:"name"`
		} `json:"appState"`
	}
	if json.Unmarshal(b, &s) == nil && strings.TrimSpace(s.AppState.Name) != "" {
		return strings.TrimSpace(s.AppState.Name)
	}
	if IsDraft(ref) {
		return "Untitled board"
	}
	return docs.TitleFromFile(ref)
}

// Element is what agents see of one element.
type Element struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Text     string   `json:"text,omitempty"`
	X        float64  `json:"x"`
	Y        float64  `json:"y"`
	Width    float64  `json:"width"`
	Height   float64  `json:"height"`
	Start    string   `json:"start,omitempty"`
	End      string   `json:"end,omitempty"`
	Frame    string   `json:"frame,omitempty"`
	Groups   []string `json:"groups,omitempty"`
	Color    string   `json:"color,omitempty"`
	Fill     string   `json:"fill,omitempty"`
	Link     string   `json:"link,omitempty"`
	ImageRef string   `json:"image,omitempty"`
}

type Summary struct {
	Name     string    `json:"name"`
	Elements []Element `json:"elements"`
	Images   int       `json:"images,omitempty"`
}

// Summarize lists the board's live elements. Text bound to a shape or arrow
// is shown as that element's text rather than as its own element.
func Summarize(ref string, b []byte) (Summary, error) {
	s, err := parse(b)
	if err != nil {
		return Summary{}, err
	}
	bound := map[string]string{}
	for _, e := range s.Elements {
		if deleted(e) || str(e, "type") != "text" {
			continue
		}
		if c := str(e, "containerId"); c != "" {
			bound[c] = strings.TrimSpace(text(e))
		}
	}
	out := Summary{Name: Name(ref, b), Elements: []Element{}, Images: len(s.Files)}
	for _, e := range s.Elements {
		if deleted(e) {
			continue
		}
		typ := str(e, "type")
		if typ == "text" && str(e, "containerId") != "" {
			continue
		}
		el := Element{
			ID: str(e, "id"), Type: typ,
			X: num(e, "x"), Y: num(e, "y"), Width: num(e, "width"), Height: num(e, "height"),
			Frame: str(e, "frameId"), Link: str(e, "link"), ImageRef: str(e, "fileId"),
		}
		if c := str(e, "strokeColor"); c != "" && c != "#1e1e1e" && c != "#000000" {
			el.Color = c
		}
		if f := str(e, "backgroundColor"); f != "" && f != "transparent" {
			el.Fill = f
		}
		if typ == "text" {
			el.Text = strings.TrimSpace(text(e))
		} else if t, ok := bound[el.ID]; ok {
			el.Text = t
		} else if typ == "frame" || typ == "magicframe" {
			el.Text = str(e, "name")
		}
		el.Start = binding(e, "startBinding")
		el.End = binding(e, "endBinding")
		if g, ok := e["groupIds"].([]any); ok {
			for _, id := range g {
				if s, ok := id.(string); ok {
					el.Groups = append(el.Groups, s)
				}
			}
		}
		out.Elements = append(out.Elements, el)
	}
	return out, nil
}

func deleted(e map[string]any) bool { v, _ := e["isDeleted"].(bool); return v }

func str(e map[string]any, k string) string { v, _ := e[k].(string); return v }

func num(e map[string]any, k string) float64 { v, _ := e[k].(float64); return v }

func text(e map[string]any) string {
	if t := str(e, "originalText"); t != "" {
		return t
	}
	return str(e, "text")
}

func binding(e map[string]any, k string) string {
	if m, ok := e[k].(map[string]any); ok {
		return str(m, "elementId")
	}
	return ""
}

// Ref is a board: a path relative to the docs folder, or "draft:<id>".
func IsDraft(ref string) bool { return strings.HasPrefix(ref, DraftPrefix) }

func DraftsDir() string { return filepath.Join(setup.ConfigDir(), "boards", "drafts") }

func NewDraftID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return time.Now().UTC().Format("20060102-150405") + "-" + hex.EncodeToString(b)
}

func validDraftID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r == '-') {
			return false
		}
	}
	return true
}

// Path resolves a ref to a file. Board paths must stay inside the docs folder
// and outside its hidden folders.
func Path(docsDir, ref string) (string, error) {
	if IsDraft(ref) {
		id := strings.TrimPrefix(ref, DraftPrefix)
		if !validDraftID(id) {
			return "", fmt.Errorf("invalid draft %q", ref)
		}
		return filepath.Join(DraftsDir(), id+Ext), nil
	}
	rel, err := CleanRel(ref)
	if err != nil {
		return "", err
	}
	return filepath.Join(docsDir, rel), nil
}

// CleanRel checks a board path relative to the docs folder.
func CleanRel(ref string) (string, error) {
	rel := filepath.Clean(filepath.FromSlash(strings.TrimSpace(ref)))
	if filepath.IsAbs(rel) || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%q must be a path inside the docs folder", ref)
	}
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if strings.HasPrefix(part, ".") {
			return "", fmt.Errorf("%q is in a hidden folder", ref)
		}
	}
	if !IsBoard(rel) {
		return "", fmt.Errorf("%q must end in %s", ref, Ext)
	}
	return rel, nil
}

// Load reads a board.
func Load(docsDir, ref string) ([]byte, error) {
	p, err := Path(docsDir, ref)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("no board %s", ref)
		}
		return nil, err
	}
	if info.Size() > MaxBytes {
		return nil, fmt.Errorf("the board is larger than %d MB", MaxBytes>>20)
	}
	return os.ReadFile(p)
}

// Save writes a board atomically. Drafts are private to the user.
func Save(docsDir, ref string, b []byte) error {
	if err := Validate(b); err != nil {
		return err
	}
	p, err := Path(docsDir, ref)
	if err != nil {
		return err
	}
	mode, dirMode := fs.FileMode(0o644), fs.FileMode(0o755)
	if IsDraft(ref) {
		mode, dirMode = 0o600, 0o700
	}
	return writeAtomic(p, b, mode, dirMode)
}

func writeAtomic(p string, b []byte, mode, dirMode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(p), dirMode); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".board-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Create writes a new board and never overwrites one.
func Create(docsDir, ref string, b []byte) error {
	p, err := Path(docsDir, ref)
	if err != nil {
		return err
	}
	if _, err := os.Stat(p); err == nil {
		return fmt.Errorf("%s already exists", ref)
	}
	return Save(docsDir, ref, b)
}

// Merge returns next with the files (pasted images) of the board on disk
// added, so the app only has to send files that are new.
func Merge(cur, next []byte, newFiles map[string]json.RawMessage) ([]byte, error) {
	var out map[string]json.RawMessage
	if err := json.Unmarshal(next, &out); err != nil {
		return nil, err
	}
	files := map[string]json.RawMessage{}
	if cur != nil {
		if s, err := parse(cur); err == nil {
			for k, v := range s.Files {
				files[k] = v
			}
			if name, _ := s.AppState["name"].(string); name != "" {
				var app map[string]any
				_ = json.Unmarshal(out["appState"], &app)
				if app == nil {
					app = map[string]any{}
				}
				if n, _ := app["name"].(string); n == "" {
					app["name"] = name
					if b, err := json.Marshal(app); err == nil {
						out["appState"] = b
					}
				}
			}
		}
	}
	if raw, ok := out["files"]; ok {
		var given map[string]json.RawMessage
		if json.Unmarshal(raw, &given) == nil {
			for k, v := range given {
				files[k] = v
			}
		}
	}
	for k, v := range newFiles {
		files[k] = v
	}
	used := map[string]bool{}
	var els []map[string]any
	if raw, ok := out["elements"]; ok {
		_ = json.Unmarshal(raw, &els)
	}
	for _, e := range els {
		if id := str(e, "fileId"); id != "" {
			used[id] = true
		}
	}
	for k := range files {
		if !used[k] {
			delete(files, k)
		}
	}
	fb, err := json.Marshal(files)
	if err != nil {
		return nil, err
	}
	out["files"] = fb
	return json.Marshal(out)
}

// SetName changes the board's title.
func SetName(docsDir, ref, name string) error {
	b, err := Load(docsDir, ref)
	if err != nil {
		return err
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	var app map[string]any
	_ = json.Unmarshal(out["appState"], &app)
	if app == nil {
		app = map[string]any{}
	}
	app["name"] = strings.TrimSpace(name)
	ab, err := json.Marshal(app)
	if err != nil {
		return err
	}
	out["appState"] = ab
	next, err := json.Marshal(out)
	if err != nil {
		return err
	}
	return Save(docsDir, ref, next)
}

// Move saves a draft as a board in the docs folder and deletes the draft.
func Move(docsDir, draft, rel string) error {
	if !IsDraft(draft) {
		return fmt.Errorf("%s isn't a draft", draft)
	}
	b, err := Load(docsDir, draft)
	if err != nil {
		return err
	}
	if err := Create(docsDir, rel, b); err != nil {
		return err
	}
	p, _ := Path(docsDir, draft)
	return os.Remove(p)
}

// Discard deletes a draft.
func Discard(docsDir, draft string) error {
	if !IsDraft(draft) {
		return fmt.Errorf("%s isn't a draft", draft)
	}
	p, err := Path(docsDir, draft)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

type Info struct {
	Ref      string    `json:"ref"`
	Name     string    `json:"name"`
	Modified time.Time `json:"modified"`
	Draft    bool      `json:"draft"`
}

// List returns the boards in the docs folder, by path.
func List(docsDir string) []Info {
	var out []Info
	_ = filepath.WalkDir(docsDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && p != docsDir && strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}
		if d.IsDir() || !IsBoard(p) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(docsDir, p)
		rel = filepath.ToSlash(rel)
		out = append(out, Info{Ref: rel, Name: docs.TitleFromFile(rel), Modified: info.ModTime()})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Ref < out[j].Ref })
	return out
}

// ListDrafts returns the drafts, newest first. Names come from the start of
// each file, so large drafts aren't read in full.
func ListDrafts() []Info {
	entries, err := os.ReadDir(DraftsDir())
	if err != nil {
		return nil
	}
	var out []Info
	for _, e := range entries {
		if e.IsDir() || !IsBoard(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		ref := DraftPrefix + strings.TrimSuffix(e.Name(), Ext)
		out = append(out, Info{Ref: ref, Name: draftName(filepath.Join(DraftsDir(), e.Name())), Modified: info.ModTime(), Draft: true})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Modified.After(out[j].Modified) })
	return out
}

func draftName(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return "Untitled board"
	}
	return Name(DraftPrefix, b)
}

// PruneDrafts deletes drafts not changed or opened for maxAge.
func PruneDrafts(now time.Time, maxAge time.Duration) int {
	n := 0
	for _, d := range ListDrafts() {
		if now.Sub(d.Modified) > maxAge {
			if p, err := Path("", d.Ref); err == nil && os.Remove(p) == nil {
				n++
			}
		}
	}
	return n
}

// Touch marks a draft as opened, so it isn't pruned.
func Touch(ref string) {
	if !IsDraft(ref) {
		return
	}
	if p, err := Path("", ref); err == nil {
		now := time.Now()
		_ = os.Chtimes(p, now, now)
	}
}
