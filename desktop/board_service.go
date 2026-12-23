package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jakobluthman95/dogumentor/internal/board"
	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/history"
	"github.com/jakobluthman95/dogumentor/internal/review"
)

const (
	EventBoardsChanged = "boards:changed"
	EventBoardRequest  = "boards:request"
	snapshotEvery      = 5 * time.Minute
	agentTimeout       = 30 * time.Second
)

// BoardService keeps whiteboards for the UI, and applies the changes agents
// ask for through the app, which runs Excalidraw.
type BoardService struct {
	dir     string
	reviews *ReviewService

	mu       sync.Mutex
	waiting  map[string]chan board.Result
	written  map[string]string
	snapshot map[string]time.Time
}

func newBoardService(dir string, reviews *ReviewService) *BoardService {
	s := &BoardService{
		dir:      dir,
		reviews:  reviews,
		waiting:  map[string]chan board.Result{},
		written:  map[string]string{},
		snapshot: map[string]time.Time{},
	}
	go board.PruneDrafts(time.Now(), board.DraftMaxAge)
	return s
}

type BoardList struct {
	Boards []board.Info `json:"boards"`
	Drafts []board.Info `json:"drafts"`
}

func (s *BoardService) List() BoardList {
	return BoardList{Boards: orEmpty(board.List(s.dir)), Drafts: orEmpty(board.ListDrafts())}
}

func orEmpty(l []board.Info) []board.Info {
	if l == nil {
		return []board.Info{}
	}
	return l
}

type BoardFile struct {
	Ref     string `json:"ref"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Hash    string `json:"hash"`
	Draft   bool   `json:"draft"`
}

func (s *BoardService) Read(ref string) (BoardFile, error) {
	b, err := board.Load(s.dir, ref)
	if err != nil {
		return BoardFile{}, err
	}
	board.Touch(ref)
	return BoardFile{Ref: ref, Name: board.Name(ref, b), Content: string(b), Hash: docs.HashBytes(b), Draft: board.IsDraft(ref)}, nil
}

// New starts a blank draft.
func (s *BoardService) New() (BoardFile, error) {
	ref := board.DraftPrefix + board.NewDraftID()
	if err := board.Create(s.dir, ref, board.Empty("")); err != nil {
		return BoardFile{}, err
	}
	return s.Read(ref)
}

// Save writes the board as the editor has it. Files are only the pasted
// images that are new since the last save; the rest are kept from disk.
func (s *BoardService) Save(ref, content string, files map[string]json.RawMessage) (string, error) {
	var cur []byte
	if b, err := board.Load(s.dir, ref); err == nil {
		cur = b
	}
	next, err := board.Merge(cur, []byte(content), files)
	if err != nil {
		return "", err
	}
	hash := docs.HashBytes(next)
	if cur != nil && docs.HashBytes(cur) == hash {
		return hash, nil
	}
	s.mu.Lock()
	s.written[ref] = hash
	s.mu.Unlock()
	if err := board.Save(s.dir, ref, next); err != nil {
		return "", err
	}
	if !board.IsDraft(ref) {
		s.maybeSnapshot(ref, false)
	}
	return hash, nil
}

func (s *BoardService) maybeSnapshot(ref string, now bool) {
	s.mu.Lock()
	last := s.snapshot[ref]
	due := now || time.Since(last) >= snapshotEvery
	if due {
		s.snapshot[ref] = time.Now()
	}
	s.mu.Unlock()
	if due {
		rel, err := board.CleanRel(ref)
		if err == nil {
			history.RecordFile(s.dir, rel, history.Edit)
		}
	}
}

// Close is called when the editor leaves a board: it takes a snapshot.
func (s *BoardService) Close(ref string) {
	if !board.IsDraft(ref) {
		s.maybeSnapshot(ref, true)
	}
}

// OwnWrite reports whether the board on disk is the version the app wrote
// last, so the editor doesn't reload its own saves.
func (s *BoardService) OwnWrite(ref string) bool {
	b, err := board.Load(s.dir, ref)
	if err != nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.written[ref] == docs.HashBytes(b)
}

// Move saves a draft into the docs folder.
func (s *BoardService) Move(draft, rel string) (string, error) {
	clean, err := board.CleanRel(rel)
	if err != nil {
		return "", err
	}
	rel = filepath.ToSlash(clean)
	if err := board.Move(s.dir, draft, rel); err != nil {
		return "", err
	}
	_ = board.RenameLinks(s.dir, draft, rel)
	if err := docs.MarkCreated(s.dir, rel, "Dogumentor app"); err != nil {
		log.Println("dgm: recording board:", err)
	}
	history.RecordFile(s.dir, clean, history.Edit)
	return rel, nil
}

// Rename moves a saved board within the docs folder.
func (s *BoardService) Rename(ref, rel string) (string, error) {
	if board.IsDraft(ref) {
		return s.Move(ref, rel)
	}
	from, err := board.Path(s.dir, ref)
	if err != nil {
		return "", err
	}
	clean, err := board.CleanRel(rel)
	if err != nil {
		return "", err
	}
	to := filepath.Join(s.dir, clean)
	if _, err := os.Stat(to); err == nil {
		return "", fmt.Errorf("%s already exists", rel)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(from, to); err != nil {
		return "", err
	}
	rel = filepath.ToSlash(clean)
	_ = board.RenameLinks(s.dir, ref, rel)
	if docs.IsCreated(s.dir, ref) {
		_ = docs.MarkCreated(s.dir, rel, "Dogumentor app")
	}
	return rel, nil
}

// SetName changes a board's title.
func (s *BoardService) SetName(ref, name string) (string, error) {
	if err := board.SetName(s.dir, ref, name); err != nil {
		return "", err
	}
	b, err := board.Load(s.dir, ref)
	if err != nil {
		return "", err
	}
	hash := docs.HashBytes(b)
	s.mu.Lock()
	s.written[ref] = hash
	s.mu.Unlock()
	return hash, nil
}

func (s *BoardService) Discard(ref string) error { return board.Discard(s.dir, ref) }

func (s *BoardService) Reveal(ref string) error {
	p, err := board.Path(s.dir, ref)
	if err != nil {
		return err
	}
	return exec.Command("open", "-R", p).Run()
}

// Export saves an export where the user picks. Data is base64 for images
// and the board's JSON for .excalidraw.
func (s *BoardService) Export(ref, format, data string) (string, error) {
	var b []byte
	var filter string
	switch format {
	case "png":
		raw, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			return "", err
		}
		b, filter = raw, "*.png"
	case "svg":
		b, filter = []byte(data), "*.svg"
	case "excalidraw":
		cur, err := board.Load(s.dir, ref)
		if err != nil {
			return "", err
		}
		b, filter = cur, "*.excalidraw"
	default:
		return "", fmt.Errorf("unknown format %q", format)
	}
	app := application.Get()
	if app == nil {
		return "", errors.New("no app")
	}
	name := strings.TrimSuffix(filepath.Base(strings.TrimPrefix(ref, board.DraftPrefix)), board.Ext)
	if cur, err := board.Load(s.dir, ref); err == nil && board.IsDraft(ref) {
		name = slug(board.Name(ref, cur))
	}
	home, _ := os.UserHomeDir()
	p, err := app.Dialog.SaveFile().
		SetFilename(name+"."+format).
		SetDirectory(filepath.Join(home, "Downloads")).
		AddFilter(strings.ToUpper(format), filter).
		CanCreateDirectories(true).
		PromptForSingleSelection()
	if err != nil || p == "" {
		return "", err
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		return "", err
	}
	return p, nil
}

func slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "board"
	}
	return out
}

// Embed writes an image of the board next to a doc and adds it to the end
// of the doc. Docs we didn't create need confirmed, after the user agreed.
func (s *BoardService) Embed(ref, doc, format, data, hash string, confirmed bool) (board.EmbedResult, error) {
	b, err := decodeImage(format, data)
	if err != nil {
		return board.EmbedResult{}, err
	}
	return board.EmbedInDoc(s.dir, ref, doc, format, b, hash, confirmed)
}

func decodeImage(format, data string) ([]byte, error) {
	if format == "png" {
		return base64.StdEncoding.DecodeString(data)
	}
	return []byte(data), nil
}

// Links lists the images of a board placed in docs.
func (s *BoardService) Links(ref string) []board.Link {
	l := board.Links(s.dir, ref)
	if l == nil {
		return []board.Link{}
	}
	return l
}

// UpdateLinked writes new images of the board for the docs that show it.
// Images holds the export per format.
func (s *BoardService) UpdateLinked(ref, hash string, images map[string]string) error {
	for _, l := range board.Links(s.dir, ref) {
		if l.Hash == hash {
			continue
		}
		data, ok := images[l.Format]
		if !ok {
			continue
		}
		b, err := decodeImage(l.Format, data)
		if err != nil {
			return err
		}
		if err := board.WriteImage(s.dir, l.Image, b); err != nil {
			return err
		}
		_ = board.SetLinkHash(s.dir, ref, l.Image, hash)
	}
	return nil
}

// Thumb returns the cached thumbnail of a board as it is now, as a data
// URL, or "" when there is none yet.
func (s *BoardService) Thumb(ref string) string {
	b, err := board.Load(s.dir, ref)
	if err != nil {
		return ""
	}
	png, ok := board.Cached(docs.HashBytes(b), "thumb")
	if !ok {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
}

// SaveThumb caches a thumbnail (base64 PNG) for a board version.
func (s *BoardService) SaveThumb(hash, data string) error {
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return err
	}
	return board.Cache(hash, "thumb", b)
}

// Send gives the board to an agent, with what the user asks of it.
func (s *BoardService) Send(ref, note, target string) (*SubmitResult, error) {
	b, err := board.Load(s.dir, ref)
	if err != nil {
		return nil, err
	}
	rel := ref
	if strings.TrimSpace(note) == "" {
		note = "Have a look at this board."
	}
	r := &review.Review{
		ID:      review.NewID(),
		Kind:    review.Board,
		Origin:  review.FromApp,
		Rel:     rel,
		Title:   board.Name(ref, b),
		Note:    note,
		Created: time.Now(),
	}
	if err := review.Save(s.dir, r); err != nil {
		return nil, err
	}
	return s.reviews.Submit(r.ID, review.Changes, "", target)
}

type boardRequestEvent struct {
	ID      string        `json:"id"`
	Request board.Request `json:"request"`
}

// Reply is the frontend's answer to a request from an agent.
func (s *BoardService) Reply(id string, res board.Result) {
	s.mu.Lock()
	ch, ok := s.waiting[id]
	delete(s.waiting, id)
	s.mu.Unlock()
	if ok {
		ch <- res
	}
}

func (s *BoardService) ask(req board.Request) (board.Result, error) {
	app := application.Get()
	if app == nil {
		return board.Result{}, errors.New("the app isn't ready")
	}
	id := review.NewID()
	ch := make(chan board.Result, 1)
	s.mu.Lock()
	s.waiting[id] = ch
	s.mu.Unlock()
	b, _ := json.Marshal(boardRequestEvent{ID: id, Request: req})
	app.Event.Emit(EventBoardRequest, string(b))
	select {
	case res := <-ch:
		if res.Error != "" {
			return res, errors.New(res.Error)
		}
		return res, nil
	case <-time.After(agentTimeout):
		s.mu.Lock()
		delete(s.waiting, id)
		s.mu.Unlock()
		return board.Result{}, errors.New("the Dogumentor app didn't answer in time; is its window open?")
	}
}

// handleBoard serves agents' board requests on the socket.
func (s *BoardService) handleBoard(w http.ResponseWriter, req *http.Request) {
	var in board.Request
	if err := json.NewDecoder(http.MaxBytesReader(w, req.Body, 8<<20)).Decode(&in); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if _, err := board.Path(s.dir, in.Ref); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if in.Kind == board.KindRender {
		if b, err := board.Load(s.dir, in.Ref); err == nil {
			hash := docs.HashBytes(b)
			if png, ok := board.Cached(hash, "agent"); ok {
				writeJSON(w, board.Result{Hash: hash, PNG: png})
				return
			}
		}
	}
	res, err := s.ask(in)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	if len(res.PNG) > 0 && res.Hash != "" {
		_ = board.Cache(res.Hash, "agent", res.PNG)
	}
	writeJSON(w, res)
}
