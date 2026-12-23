package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/history"
	"github.com/jakobluthman95/dogumentor/internal/review"
)

// Out is what agents get back for a board.
type Out struct {
	Ref      string           `json:"ref"`
	Name     string           `json:"name"`
	Hash     string           `json:"hash"`
	Elements []Element        `json:"elements"`
	Raw      []map[string]any `json:"raw,omitempty"`
	Images   int              `json:"images,omitempty"`
	Note     string           `json:"note,omitempty"`
	PNG      []byte           `json:"-"`
}

const callTimeout = 45 * time.Second

func ask(docsDir string, req Request) (Result, error) {
	var res Result
	err := review.Call(docsDir, "/boards", req, &res, callTimeout)
	return res, err
}

// Editable says why an agent may not change a board, if it may not.
func Editable(docsDir, ref string) error {
	if IsDraft(ref) {
		return nil
	}
	rel, err := CleanRel(ref)
	if err != nil {
		return err
	}
	if !docs.IsCreated(docsDir, rel) {
		return fmt.Errorf("%s wasn't made through Dogumentor, so it may belong to someone else; ask the user before changing it", ref)
	}
	return nil
}

func out(docsDir, ref string, full bool) (Out, error) {
	b, err := Load(docsDir, ref)
	if err != nil {
		return Out{}, err
	}
	sum, err := Summarize(ref, b)
	if err != nil {
		return Out{}, err
	}
	o := Out{Ref: ref, Name: sum.Name, Hash: docs.HashBytes(b), Elements: sum.Elements, Images: sum.Images}
	saveBase(o.Hash, b)
	if full {
		s, _ := parse(b)
		for _, e := range s.Elements {
			if !deleted(e) {
				o.Raw = append(o.Raw, e)
			}
		}
	}
	return o, nil
}

func (o *Out) image(docsDir string) {
	res, err := ask(docsDir, Request{Kind: KindRender, Ref: o.Ref, Image: true})
	if err != nil {
		o.Note = joinNote(o.Note, "No image: "+err.Error())
		return
	}
	o.PNG = res.PNG
}

// NewBoard makes a board in the docs folder (path) or as a draft, optionally
// from Mermaid or element skeletons.
func NewBoard(docsDir, path, name, mermaid string, elements []map[string]any, by string, image bool) (Out, error) {
	ref := DraftPrefix + NewDraftID()
	if strings.TrimSpace(path) != "" {
		rel, err := CleanRel(path)
		if err != nil {
			return Out{}, err
		}
		ref = filepath.ToSlash(rel)
	}
	if name == "" && !IsDraft(ref) {
		name = docs.TitleFromFile(ref)
	}
	if err := Create(docsDir, ref, Empty(name)); err != nil {
		return Out{}, err
	}
	if !IsDraft(ref) {
		if err := docs.MarkCreated(docsDir, ref, by); err != nil {
			return Out{}, err
		}
	}
	if mermaid != "" || len(elements) > 0 {
		res, err := ask(docsDir, Request{Kind: KindApply, Ref: ref, Ops: []Op{{Op: "add", Mermaid: mermaid, Elements: elements}}, Image: image})
		if err != nil {
			return Out{}, fmt.Errorf("made %s, but couldn't draw on it: %w", ref, err)
		}
		o, err := out(docsDir, ref, false)
		o.PNG = res.PNG
		recordHistory(docsDir, ref)
		return o, err
	}
	o, err := out(docsDir, ref, false)
	if err == nil && image {
		o.image(docsDir)
	}
	recordHistory(docsDir, ref)
	return o, err
}

// Read returns a board's elements, and an image of it.
func Read(docsDir, ref string, full, image bool) (Out, error) {
	o, err := out(docsDir, ref, full)
	if err == nil && image {
		o.image(docsDir)
	}
	if err == nil && Editable(docsDir, ref) != nil {
		o.Note = joinNote(o.Note, "This board wasn't made through Dogumentor: read it, but ask the user before changing it.")
	}
	return o, err
}

// Update applies ops to a board the agent may change, if it hasn't changed
// since baseHash.
func Update(docsDir, ref, baseHash string, ops []Op, image bool) (Out, error) {
	if err := Editable(docsDir, ref); err != nil {
		return Out{}, err
	}
	if len(ops) == 0 {
		return Out{}, errors.New("no ops")
	}
	for i, op := range ops {
		switch op.Op {
		case "add", "replace_all":
			if op.Mermaid == "" && len(op.Elements) == 0 && op.Op == "add" {
				return Out{}, fmt.Errorf("op %d: add needs elements or mermaid", i+1)
			}
		case "update":
			if len(op.IDs) == 0 || len(op.Set) == 0 {
				return Out{}, fmt.Errorf("op %d: update needs ids and set", i+1)
			}
		case "delete":
			if len(op.IDs) == 0 {
				return Out{}, fmt.Errorf("op %d: delete needs ids", i+1)
			}
		default:
			return Out{}, fmt.Errorf("op %d: unknown op %q (add, update, delete or replace_all)", i+1, op.Op)
		}
	}
	b, err := Load(docsDir, ref)
	if err != nil {
		return Out{}, err
	}
	note, err := checkBase(ref, baseHash, b, ops)
	if err != nil {
		return Out{}, err
	}
	res, err := ask(docsDir, Request{Kind: KindApply, Ref: ref, Ops: ops, Image: image})
	if err != nil {
		return Out{}, err
	}
	o, err := out(docsDir, ref, false)
	o.PNG = res.PNG
	o.Note = joinNote(note, o.Note)
	recordHistory(docsDir, ref)
	return o, err
}

// checkBase lets an update through when the board is unchanged since the
// agent's read, or changed only in elements the ops don't touch.
func checkBase(ref, baseHash string, cur []byte, ops []Op) (string, error) {
	if baseHash == "" {
		return "", errors.New("base_hash is missing: pass the hash from read_board (or new_board, or your last update_board)")
	}
	if docs.HashBytes(cur) == baseHash {
		return "", nil
	}
	reread := fmt.Errorf("%s changed since you read it; call read_board again and apply your change to the current board", ref)
	base, ok := loadBase(baseHash)
	if !ok {
		return "", reread
	}
	s, err := parse(cur)
	if err != nil {
		return "", err
	}
	changed := changedSince(base, s.Elements)
	if hit := conflicts(ops, changed, s.Elements); len(hit) > 0 {
		return "", fmt.Errorf("%s changed since you read it, in elements your change touches (%s); call read_board again and apply your change to the current board", ref, strings.Join(hit, ", "))
	}
	if len(changed) == 0 {
		return "", nil
	}
	ids := make([]string, 0, len(changed))
	for id := range changed {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(ids) > 10 {
		ids = append(ids[:10], "…")
	}
	return fmt.Sprintf("The board changed since your read (%s), so your change was applied on top; the elements above are the current board.", strings.Join(ids, ", ")), nil
}

func recordHistory(docsDir, ref string) {
	if !IsDraft(ref) {
		history.RecordFile(docsDir, filepath.FromSlash(ref), history.Edit)
	}
}

type ExportOut struct {
	Ref    string `json:"ref"`
	Format string `json:"format"`
	File   string `json:"file,omitempty"`
	Image  string `json:"image,omitempty" jsonschema:"the image in the docs folder, when added to a doc"`
	Added  bool   `json:"added,omitempty"`
	Note   string `json:"note,omitempty"`
}

// Export writes a board as PNG, SVG or .excalidraw to a file, or adds an
// image of it to a doc.
func Export(docsDir, ref, format, file, doc string) (ExportOut, error) {
	format = strings.ToLower(strings.TrimPrefix(format, "."))
	if format == "" {
		format = "png"
	}
	o := ExportOut{Ref: ref, Format: format}
	b, err := Load(docsDir, ref)
	if err != nil {
		return o, err
	}
	hash := docs.HashBytes(b)
	if (file == "") == (doc == "") {
		return o, errors.New("give either a file to write or a doc to add the image to")
	}
	if doc != "" && format != "png" && format != "svg" {
		return o, errors.New("a doc can show a png or svg")
	}
	var data []byte
	switch format {
	case "excalidraw", "json":
		o.Format = "excalidraw"
		data = b
	case "png", "svg":
		res, err := ask(docsDir, Request{Kind: KindExport, Ref: ref, Format: format})
		if err != nil {
			return o, err
		}
		data = res.Data
	default:
		return o, fmt.Errorf("unknown format %q: png, svg or excalidraw", format)
	}
	if doc != "" {
		res, err := EmbedInDoc(docsDir, ref, doc, format, data, hash, false)
		if err != nil {
			return o, err
		}
		o.Image, o.Added = res.Image, res.Added
		o.Note = "The image is exported again whenever the board changes while the Dogumentor app is open."
		return o, nil
	}
	p, err := docs.ExpandPath(file)
	if err != nil {
		return o, err
	}
	if !filepath.IsAbs(p) {
		if p, err = filepath.Abs(p); err != nil {
			return o, err
		}
	}
	if rel, err := filepath.Rel(docsDir, p); err == nil && !strings.HasPrefix(rel, "..") {
		return o, errors.New("to put an image in the docs folder, add it to a doc with doc")
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		return o, err
	}
	o.File = p
	return o, nil
}

func joinNote(a, b string) string {
	if a == "" {
		return b
	}
	if b == "" {
		return a
	}
	return a + " " + b
}

// ParseOps reads ops as a JSON list, or an object with "ops".
func ParseOps(b []byte) ([]Op, error) {
	var ops []Op
	if err := json.Unmarshal(b, &ops); err == nil {
		return ops, nil
	}
	var w struct {
		Ops []Op `json:"ops"`
	}
	if err := json.Unmarshal(b, &w); err != nil {
		return nil, fmt.Errorf("ops must be a JSON list: %w", err)
	}
	return w.Ops, nil
}
