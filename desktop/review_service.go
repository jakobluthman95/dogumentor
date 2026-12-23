package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jakobluthman95/dogumentor/internal/agents"
	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/docs"
	prreview "github.com/jakobluthman95/dogumentor/internal/pr-review"
	"github.com/jakobluthman95/dogumentor/internal/review"
)

const EventReviewChanged = "review:changed"

// ReviewService serves review requests from agents (agent hooks, the
// Dogumentor CLI and the MCP server) on a unix socket, and lets the UI comment on
// and decide reviews.
type ReviewService struct {
	dir string
	win *application.WebviewWindow

	mu       sync.Mutex
	decided  map[string]chan struct{}
	blocking map[string]bool
	agents   map[string]*liveAgent
	srv      *http.Server
	boards   *BoardService
}

type liveAgent struct {
	info  review.AgentInfo
	conns int
	since time.Time
}

// Target is somewhere a review started in the app can go. Label names it,
// Detail tells it apart from others with the same name, and Running says the
// agent is open now.
type Target struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Detail   string `json:"detail"`
	Running  bool   `json:"running"`
	Delivery string `json:"delivery"`
}

// SubmitResult is a decided review plus a note on how it travels.
type SubmitResult struct {
	Review *review.Review `json:"review"`
	Note   string         `json:"note"`
}

func newReviewService(dir string) *ReviewService {
	return &ReviewService{
		dir:      dir,
		decided:  map[string]chan struct{}{},
		blocking: map[string]bool{},
		agents:   map[string]*liveAgent{},
	}
}

func (s *ReviewService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.closeAbandoned()
	sock := review.SocketPath(s.dir)
	if review.Running(s.dir) {
		log.Printf("dgm: another Dogumentor app is already serving reviews on %s", sock)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(sock), 0o755); err != nil {
		return err
	}
	_ = os.Remove(sock)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		log.Printf("dgm: review socket: %v", err)
		return nil
	}
	_ = os.Chmod(sock, 0o600)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ping", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("POST /reviews", s.handleRequest)
	mux.HandleFunc("GET /reviews/{id}/wait", s.handleWait)
	mux.HandleFunc("POST /agents", s.handleAgent)
	mux.HandleFunc("POST /open", s.handleOpen)
	if s.boards != nil {
		mux.HandleFunc("POST /boards", s.boards.handleBoard)
	}
	if debugRoutes != nil {
		debugRoutes(mux)
	}
	s.srv = &http.Server{Handler: mux}
	go func() {
		if err := s.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("dgm: review socket: %v", err)
		}
	}()
	return nil
}

func (s *ReviewService) ServiceShutdown() error {
	if s.srv != nil {
		_ = s.srv.Close()
		_ = os.Remove(review.SocketPath(s.dir))
	}
	return nil
}

// closeAbandoned dismisses agents' reviews left open by an earlier run:
// nobody is waiting for them any more.
func (s *ReviewService) closeAbandoned() {
	all, _ := review.List(s.dir)
	for _, r := range all {
		if r.Origin == review.FromAgent && r.Decision == review.Open {
			s.dismiss(r)
		}
	}
}

func (s *ReviewService) dismiss(r *review.Review) {
	r.Decision = review.Dismissed
	r.Decided = time.Now()
	_ = review.Save(s.dir, r)
	s.signal(r.ID)
}

func (s *ReviewService) decidedCh(id string) chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch, ok := s.decided[id]
	if !ok {
		ch = make(chan struct{})
		s.decided[id] = ch
	}
	return ch
}

func (s *ReviewService) signal(id string) {
	s.mu.Lock()
	if ch, ok := s.decided[id]; ok {
		close(ch)
		delete(s.decided, id)
	}
	s.mu.Unlock()
	s.changed(id)
}

func (s *ReviewService) handleRequest(w http.ResponseWriter, req *http.Request) {
	var r review.Review
	if err := json.NewDecoder(req.Body).Decode(&r); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if r.Kind != review.Plan && r.Kind != review.Doc && r.Kind != review.Code {
		http.Error(w, "unknown review kind", http.StatusBadRequest)
		return
	}
	async := req.URL.Query().Get("async") == "1"
	if async && !s.agentConnected(r.Agent) {
		http.Error(w, "an async review needs a connected agent", http.StatusBadRequest)
		return
	}
	r.ID = review.NewID()
	r.Origin = review.FromAgent
	r.Decision = review.Open
	r.Created = time.Now()
	if r.Kind == review.Code {
		if draft := review.DraftCode(s.dir, r.Repo); draft != nil {
			r.Comments, r.Note = draft.Comments, draft.Note
			_ = review.Delete(s.dir, draft.ID)
		}
	}
	if r.Kind == review.Doc {
		if draft := review.Draft(s.dir, r.Rel); draft != nil {
			r.Comments, r.Note = draft.Comments, draft.Note
			_ = review.Delete(s.dir, draft.ID)
		}
	}
	if !async {
		s.mu.Lock()
		s.blocking[r.ID] = true
		s.mu.Unlock()
	}
	if err := review.Save(s.dir, &r); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	done := s.decidedCh(r.ID)
	s.changed(r.ID)
	s.focus()

	if async {
		writeJSON(w, &r)
		return
	}
	select {
	case <-done:
	case <-req.Context().Done():
		s.mu.Lock()
		delete(s.blocking, r.ID)
		s.mu.Unlock()
		if cur, err := review.Load(s.dir, r.ID); err == nil && cur.Decision == review.Open {
			s.dismiss(cur)
		}
		return
	}
	s.mu.Lock()
	delete(s.blocking, r.ID)
	s.mu.Unlock()
	cur, err := review.Load(s.dir, r.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, cur)
}

func (s *ReviewService) handleWait(w http.ResponseWriter, req *http.Request) {
	id := req.PathValue("id")
	secs, _ := strconv.Atoi(req.URL.Query().Get("timeout"))
	secs = max(1, min(secs, 55))
	r, err := review.Load(s.dir, id)
	if err != nil {
		http.Error(w, "no such review", http.StatusNotFound)
		return
	}
	if r.Decision == review.Open {
		select {
		case <-s.decidedCh(id):
		case <-time.After(time.Duration(secs) * time.Second):
		case <-req.Context().Done():
			return
		}
		if r, err = review.Load(s.dir, id); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	writeJSON(w, r)
}

// handleAgent keeps an MCP server registered while its request is open.
func (s *ReviewService) handleAgent(w http.ResponseWriter, req *http.Request) {
	var info review.AgentInfo
	if err := json.NewDecoder(req.Body).Decode(&info); err != nil || info.ID == "" {
		http.Error(w, "bad agent", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	a, ok := s.agents[info.ID]
	if !ok {
		a = &liveAgent{info: info, since: time.Now()}
		s.agents[info.ID] = a
	}
	a.conns++
	s.mu.Unlock()
	s.changed("")
	w.WriteHeader(http.StatusOK)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	<-req.Context().Done()

	s.mu.Lock()
	a.conns--
	gone := a.conns == 0
	if gone {
		delete(s.agents, info.ID)
	}
	s.mu.Unlock()
	if !gone {
		return
	}
	all, _ := review.List(s.dir)
	for _, r := range all {
		if r.Agent == info.ID && r.Origin == review.FromAgent && r.Decision == review.Open {
			s.dismiss(r)
		}
	}
	s.changed("")
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func (s *ReviewService) focus() {
	if application.Get() == nil {
		return
	}
	application.InvokeAsync(func() {
		if app := application.Get(); app != nil {
			app.Show()
		}
		if s.win != nil {
			s.win.Show()
			s.win.UnMinimise()
			s.win.Focus()
		}
	})
}

func (s *ReviewService) changed(id string) {
	if app := application.Get(); app != nil {
		app.Event.Emit(EventReviewChanged, id)
	}
}

func (s *ReviewService) agentConnected(id string) bool {
	if id == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.agents[id]
	return ok
}

// AgentDirs lists the folders connected MCP agents run in.
func (s *ReviewService) AgentDirs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, a := range s.agents {
		out = append(out, a.info.Cwd)
	}
	return out
}

// isWaiting reports whether an agent is still waiting for a review.
func (s *ReviewService) isWaiting(r *review.Review) bool {
	s.mu.Lock()
	blocking := s.blocking[r.ID]
	s.mu.Unlock()
	return blocking || s.agentConnected(r.Agent)
}

// Pending lists the reviews agents are waiting for, oldest first.
func (s *ReviewService) Pending() []*review.Review {
	all, _ := review.List(s.dir)
	out := []*review.Review{}
	for i := len(all) - 1; i >= 0; i-- {
		if r := all[i]; r.Origin == review.FromAgent && r.Decision == review.Open && s.isWaiting(r) {
			out = append(out, r)
		}
	}
	return out
}

// Recent lists the plan reviews, and the doc reviews agents asked for, from
// the last week, newest first.
func (s *ReviewService) Recent() []*review.Review {
	all, _ := review.List(s.dir)
	cutoff := time.Now().Add(-7 * 24 * time.Hour)
	out := []*review.Review{}
	for _, r := range all {
		if !r.Created.After(cutoff) {
			continue
		}
		if r.Kind == review.Plan || (r.Kind == review.Doc && r.Origin != review.FromApp && r.Rel != "") {
			out = append(out, r)
		}
	}
	return out
}

func (s *ReviewService) Get(id string) (*review.Review, error) { return review.Load(s.dir, id) }

// Rounds returns a plan's rounds, oldest first, ending with the plan itself.
func (s *ReviewService) Rounds(id string) ([]*review.Review, error) {
	r, err := review.Load(s.dir, id)
	if err != nil {
		return nil, err
	}
	out := []*review.Review{r}
	seen := map[string]bool{r.ID: true}
	for cur := r; cur.PrevID != "" && len(out) < 50; {
		prev, err := review.Load(s.dir, cur.PrevID)
		if err != nil || seen[prev.ID] {
			break
		}
		seen[prev.ID] = true
		out = append([]*review.Review{prev}, out...)
		cur = prev
	}
	return out, nil
}

// Earlier lists recent plans that could be the round before a plan: from
// the same folder (or any, when it has none), older, and not yet followed
// by another round.
func (s *ReviewService) Earlier(id string) ([]*review.Review, error) {
	r, err := review.Load(s.dir, id)
	if err != nil {
		return nil, err
	}
	all, _ := review.List(s.dir)
	followed := map[string]bool{}
	for _, x := range all {
		if x.PrevID != "" {
			followed[x.PrevID] = true
		}
	}
	cutoff := r.Created.Add(-7 * 24 * time.Hour)
	out := []*review.Review{}
	for _, x := range all {
		if x.Kind != review.Plan || x.ID == r.ID || followed[x.ID] || !x.Created.Before(r.Created) || x.Created.Before(cutoff) {
			continue
		}
		if r.Cwd != "" && x.Cwd != "" && x.Cwd != r.Cwd {
			continue
		}
		out = append(out, x)
	}
	return out, nil
}

// LinkPrevious makes prevID the round before plan id, so the app shows
// what changed between them.
func (s *ReviewService) LinkPrevious(id, prevID string) (*review.Review, error) {
	r, err := review.Load(s.dir, id)
	if err != nil {
		return nil, err
	}
	prev, err := review.Load(s.dir, prevID)
	if err != nil || prev.Kind != review.Plan || r.Kind != review.Plan || prev.ID == r.ID {
		return nil, errors.New("that isn't an earlier plan")
	}
	r.PrevID, r.Previous, r.Round = prev.ID, prev.Content, max(prev.Round, 1)+1
	if err := review.Save(s.dir, r); err != nil {
		return nil, err
	}
	s.signal(id)
	return r, nil
}

// Active returns the open review of a doc: one an agent is waiting for, else
// a draft started in the app. Nil when there is none.
func (s *ReviewService) Active(rel string) *review.Review {
	for _, r := range s.Pending() {
		if r.Kind == review.Doc && r.Rel == rel {
			return r
		}
	}
	return review.Draft(s.dir, rel)
}

// LastSent returns the newest review of a doc that was sent to an agent,
// so the app can show what changed since. Nil when there is none.
func (s *ReviewService) LastSent(rel string) *review.Review {
	all, _ := review.List(s.dir)
	for _, r := range all {
		if r.Kind == review.Doc && r.Rel == rel && r.Decision == review.Changes {
			return r
		}
	}
	return nil
}

// Start opens a review of a doc in the app, or returns the open one.
func (s *ReviewService) Start(rel string) (*review.Review, error) {
	if r := s.Active(rel); r != nil {
		return r, nil
	}
	path, rel, err := docs.ResolveDoc(s.dir, rel)
	if err != nil {
		return nil, err
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	r := &review.Review{
		ID:      review.NewID(),
		Kind:    review.Doc,
		Origin:  review.FromApp,
		Rel:     filepath.ToSlash(rel),
		Title:   docs.Title(rel, content),
		Content: string(content),
		Created: time.Now(),
	}
	if err := review.Save(s.dir, r); err != nil {
		return nil, err
	}
	return r, nil
}

func (s *ReviewService) open(id string) (*review.Review, error) {
	r, err := review.Load(s.dir, id)
	if err != nil {
		return nil, err
	}
	if r.Decision != review.Open {
		return nil, errors.New("this review is already closed")
	}
	if r.Origin == review.FromAgent && !s.isWaiting(r) {
		return nil, errors.New("the agent is no longer waiting for this review")
	}
	return r, nil
}

// Update saves the comments and overall note of an open review.
func (s *ReviewService) Update(id string, comments []review.Comment, note string) error {
	r, err := s.open(id)
	if err != nil {
		return err
	}
	r.Comments, r.Note = comments, note
	if err := review.Save(s.dir, r); err != nil {
		return err
	}
	review.PruneAttachments(s.dir, r)
	return nil
}

// AddImage stores an image (base64, as pasted) for a comment of an open
// review; the comment refers to it once the review is updated.
func (s *ReviewService) AddImage(id, name, data string) (review.Attachment, error) {
	if _, err := s.open(id); err != nil {
		return review.Attachment{}, err
	}
	if i := strings.Index(data, ","); strings.HasPrefix(data, "data:") && i > 0 {
		data = data[i+1:]
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return review.Attachment{}, errors.New("couldn't read the image")
	}
	return review.SaveAttachment(s.dir, id, name, b)
}

// PickImages asks for image files with the system's file picker and stores
// them for a comment of an open review.
func (s *ReviewService) PickImages(id string) ([]review.Attachment, error) {
	if _, err := s.open(id); err != nil {
		return nil, err
	}
	app := application.Get()
	if app == nil {
		return nil, errors.New("no app")
	}
	paths, err := app.Dialog.OpenFile().
		CanChooseFiles(true).
		CanChooseDirectories(false).
		SetTitle("Attach images").
		AddFilter("Images", "*.png;*.jpg;*.jpeg;*.gif;*.webp").
		PromptForMultipleSelection()
	if err != nil {
		return nil, err
	}
	out := []review.Attachment{}
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return out, err
		}
		if info.Size() > review.MaxImageBytes {
			return out, fmt.Errorf("%s is larger than 5 MB", filepath.Base(p))
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return out, err
		}
		a, err := review.SaveAttachment(s.dir, id, filepath.Base(p), b)
		if err != nil {
			return out, err
		}
		out = append(out, a)
	}
	return out, nil
}

// Image returns an attached image as a data URL, for showing it.
func (s *ReviewService) Image(id, file string) (string, error) {
	b, typ, err := review.ReadAttachment(s.dir, id, file)
	if err != nil {
		return "", err
	}
	return "data:" + typ + ";base64," + base64.StdEncoding.EncodeToString(b), nil
}

// Submit decides a review. An agent's review goes straight back to the
// waiting agent. A review started in the app goes to target: an Orca agent
// gets it at once; any other target picks it up from the inbox.
func (s *ReviewService) Submit(id string, decision review.Decision, mode, target string) (*SubmitResult, error) {
	r, err := s.open(id)
	if err != nil {
		return nil, err
	}
	switch decision {
	case review.Approved, review.Changes, review.Dismissed:
	default:
		return nil, fmt.Errorf("unknown decision %q", decision)
	}
	if decision == review.Changes && len(r.Comments) == 0 && strings.TrimSpace(r.Note) == "" {
		return nil, errors.New("add a comment or an overall note first")
	}
	if r.Origin == review.FromApp && decision != review.Changes {
		return nil, errors.New("a review started here can only be sent or discarded")
	}
	r.Decision = decision
	r.Decided = time.Now()
	if mode == "default" || mode == "acceptEdits" {
		r.Mode = mode
	}
	res := &SubmitResult{Review: r}
	if r.Origin == review.FromApp {
		r.Target = target
		if handle, ok := strings.CutPrefix(target, review.TargetOrca); ok {
			if err := review.OrcaDeliver(context.Background(), handle, r); err != nil {
				r.Target = ""
				res.Note = "Orca couldn't deliver it (" + err.Error() + "), so any agent can pick it up instead."
			} else {
				r.Sent = time.Now()
				res.Note = "Delivered to the agent in Orca."
			}
		}
	}
	if err := review.Save(s.dir, r); err != nil {
		return nil, err
	}
	if sid, ok := strings.CutPrefix(r.Target, review.TargetSession); ok && r.Origin == review.FromApp && r.Sent.IsZero() {
		res.Note = deliverToSession(s.dir, sid, r)
	}
	if r.Kind == review.Plan && decision == review.Approved && r.Cwd != "" {
		if note := snapshotForPlan(r.Cwd); note != "" {
			res.Note = note
		}
	}
	s.signal(id)
	return res, nil
}

// deliverToSession posts the review into the running session, which then
// starts working on it. If it isn't running it waits for the next message.
func deliverToSession(dir, sessionID string, r *review.Review) string {
	if !review.SessionOpen(sessionID) {
		return "Queued: it arrives with your next message in that session."
	}
	r.Sent = time.Now()
	if err := review.Save(dir, r); err != nil {
		return "Queued: " + err.Error()
	}
	if err := review.SessionSend(context.Background(), sessionID, review.InboxText([]*review.Review{r})); err != nil {
		r.Sent = time.Time{}
		_ = review.Save(dir, r)
		return "Queued: the session couldn't take it right now (" + err.Error() + "), so it arrives with your next message there."
	}
	return "Delivered: the session starts on it right away (if it asks you to allow the message, allow it there)."
}

// snapshotForPlan saves a plain folder's files when its plan is approved,
// so the code review afterwards shows only what the agent changed.
func snapshotForPlan(cwd string) string {
	if _, err := codereview.Root(cwd); err == nil {
		return ""
	}
	root, err := codereview.FolderRoot(cwd)
	if err != nil {
		return ""
	}
	if _, err := codereview.TakeSnapshot(root); err != nil {
		return "Couldn't save a snapshot of " + filepath.Base(root) + " for code review: " + err.Error()
	}
	return "Saved a snapshot of " + filepath.Base(root) + ", so its code review will show only the changes from here on."
}

// Discard deletes a draft started in the app.
func (s *ReviewService) Discard(id string) error {
	r, err := review.Load(s.dir, id)
	if err != nil {
		return err
	}
	if r.Origin != review.FromApp || r.Decision != review.Open {
		return errors.New("only an unsent review started here can be discarded")
	}
	return review.Delete(s.dir, id)
}

// Targets lists where a review started in the app can be sent, with how it
// arrives there.
func (s *ReviewService) Targets() []Target {
	out := []Target{{ID: "", Label: "Any agent", Delivery: "when an agent next checks for reviews"}}
	for _, o := range review.OrcaAgentsCached() {
		out = append(out, Target{
			ID:       review.TargetOrca + o.Handle,
			Label:    orDefault(strings.TrimSpace(o.Title), orDefault(o.Agent, "Agent")),
			Detail:   joinLabel(filepath.Base(o.Repo), o.Agent, "in Orca"),
			Running:  true,
			Delivery: "delivered now",
		})
	}
	s.mu.Lock()
	for id, a := range s.agents {
		out = append(out, Target{
			ID:       review.TargetAgent + id,
			Label:    orDefault(a.info.Client, "MCP agent"),
			Detail:   joinLabel(filepath.Base(a.info.Cwd), "connected "+ago(a.since)),
			Running:  true,
			Delivery: "when the agent next checks for reviews",
		})
	}
	s.mu.Unlock()
	var fresh, running, earlier []Target
	for _, ss := range review.RecentSessions(s.dir, 72*time.Hour) {
		title, used := review.SessionTitle(ss)
		live := review.SessionOpen(ss.ID)
		if !used && !live {
			continue
		}
		if !used {
			title = "New session"
		}
		label := orDefault(orDefault(ss.Client, agents.Label(ss.Agent)), "Agent session")
		t := Target{
			ID:       review.TargetSession + ss.ID,
			Label:    orDefault(title, "Untitled session"),
			Detail:   joinLabel(filepath.Base(ss.Cwd), label, "active "+ago(ss.LastSeen)),
			Delivery: "with your next message in that session",
		}
		if live {
			t.Delivery, t.Running = "right away", true
			if used {
				running = append(running, t)
			} else {
				fresh = append(fresh, t)
			}
			continue
		}
		if a, ok := agents.Find(ss.Agent); ok && a.Delivery == agents.DeliverSession {
			t.Delivery = "when a new " + a.Label + " session starts"
		}
		earlier = append(earlier, t)
	}
	return slices.Concat(out[:1], fresh, out[1:], running, earlier)
}

// LikelyAuthors lists the targets that work in root's repo, so they may
// have written the changes there. A session nothing was sent in yet hasn't.
func (s *ReviewService) LikelyAuthors(root string) []string {
	out := []string{}
	seen := map[string]bool{}
	wrote := func(folder string) bool {
		w, ok := seen[folder]
		if !ok {
			w = prreview.MayHaveWritten(root, folder)
			seen[folder] = w
		}
		return w
	}
	name := prreview.RepoFolder(root)
	imported := prreview.ImportedAt(root) != nil
	for _, o := range review.OrcaAgentsCached() {
		if filepath.IsAbs(o.Workspace) && wrote(o.Workspace) || !imported && name != "" && filepath.Base(o.Repo) == name {
			out = append(out, review.TargetOrca+o.Handle)
		}
	}
	for _, ss := range review.RecentSessions(s.dir, 72*time.Hour) {
		if _, used := review.SessionTitle(ss); used && wrote(ss.Cwd) {
			out = append(out, review.TargetSession+ss.ID)
		}
	}
	return out
}

// Feedback is the text the agent gets for a review, for copying.
func (s *ReviewService) Feedback(id string) (string, error) {
	r, err := review.Load(s.dir, id)
	if err != nil {
		return "", err
	}
	if r.Decision == review.Open {
		r.Decision = review.Changes
	}
	return review.Feedback(r), nil
}

func joinLabel(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" && p != "." && p != "/" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " · ")
}

func orDefault(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func ago(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}
