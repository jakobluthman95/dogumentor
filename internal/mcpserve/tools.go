package mcpserve

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jakobluthman95/dogumentor/internal/board"
	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/preview"
	"github.com/jakobluthman95/dogumentor/internal/review"
	"github.com/jakobluthman95/dogumentor/internal/search"
)

const maxDocBytes = 512 << 10

type ReviewDocIn struct {
	Path string `json:"path" jsonschema:"the doc, relative to the docs folder (as find_docs returns it)"`
}

type ReviewPlanIn struct {
	Markdown         string `json:"markdown" jsonschema:"the whole plan as Markdown"`
	Title            string `json:"title,omitempty" jsonschema:"short title; defaults to the plan's first heading"`
	PreviousReviewID string `json:"previous_review_id,omitempty" jsonschema:"the review of the previous version, after the user requested changes"`
}

type ReviewCodeIn struct {
	Repo string `json:"repo,omitempty" jsonschema:"a folder inside the git repo to review; defaults to the folder the agent runs in"`
	Base string `json:"base,omitempty" jsonschema:"the branch to compare with, such as main or mobile/develop; detected when empty (the open PR's base, a remembered base or a rule)"`
}

type PreviewIn struct {
	Repo     string           `json:"repo,omitempty" jsonschema:"a folder inside the repo the file belongs to; defaults to the folder the agent runs in"`
	Document preview.Document `json:"document" jsonschema:"the preview document: path, then targets (name, reason, old/new markup with pv-line, cases, context, sources), or skipped with a reason"`
}

type PreviewOut struct {
	Saved bool     `json:"saved"`
	Flags []string `json:"flags,omitempty"`
	Note  string   `json:"note,omitempty"`
}

type StartedOut struct {
	ReviewID string `json:"review_id"`
	Status   string `json:"status"`
	Note     string `json:"note,omitempty"`
}

type WaitIn struct {
	ReviewID    string `json:"review_id"`
	WaitSeconds int    `json:"wait_seconds,omitempty" jsonschema:"how long to wait for a decision, 1 to 55 seconds (default 45)"`
}

type WaitOut struct {
	ReviewID string `json:"review_id"`
	Status   string `json:"status" jsonschema:"waiting, approved, changes or dismissed"`
	Feedback string `json:"feedback,omitempty" jsonschema:"the user's comments, each with the passage it refers to"`
	Mode     string `json:"mode,omitempty" jsonschema:"for an approved plan: the permission mode the user picked (default or acceptEdits), if any"`
	Note     string `json:"note,omitempty"`
}

type PendingOut struct {
	Count   int    `json:"count"`
	Reviews string `json:"reviews,omitempty" jsonschema:"the reviews' feedback; address each comment"`
}

type FindIn struct {
	Query  string `json:"query,omitempty" jsonschema:"2-4 key terms"`
	Ticket string `json:"ticket,omitempty" jsonschema:"ticket key such as ABC-1234"`
	Repo   string `json:"repo,omitempty"`
	App    string `json:"app,omitempty" jsonschema:"app or package within the repo"`
	Status string `json:"status,omitempty"`
	Path   string `json:"path,omitempty" jsonschema:"a folder or file in the repo that the work touches"`
	Limit  int    `json:"limit,omitempty" jsonschema:"max results (default 10)"`
}

type FindOut struct {
	Results []search.Result `json:"results"`
	Boards  []board.Match   `json:"boards" jsonschema:"whiteboards that match, by title, path and the text on them"`
	Note    string          `json:"note,omitempty"`
}

type ReadIn struct {
	Path string `json:"path" jsonschema:"the doc, relative to the docs folder"`
}

type ReadOut struct {
	Path     string `json:"path"`
	Title    string `json:"title"`
	Content  string `json:"content" jsonschema:"the whole file, agent index (frontmatter) included"`
	Hash     string `json:"hash" jsonschema:"pass to update_doc as base_hash"`
	Editable bool   `json:"editable" jsonschema:"whether update_doc accepts this doc (created through Dogumentor)"`
	Note     string `json:"note,omitempty"`
}

type Empty struct{}

func (s *Server) register(srv *mcp.Server) {
	mcp.AddTool(srv, &mcp.Tool{
		Name: "review_doc",
		Description: "Open a doc in the Dogumentor desktop app for the user to review. Returns a review ID at once; " +
			"call wait_for_review to get the decision and comments.",
	}, learn(s, s.reviewDoc))
	mcp.AddTool(srv, &mcp.Tool{
		Name: "review_plan",
		Description: "Show a plan in the Dogumentor desktop app for the user to approve or comment on, before you start " +
			"the work. Returns a review ID at once; call wait_for_review to get the decision.",
	}, learn(s, s.reviewPlan))
	mcp.AddTool(srv, &mcp.Tool{
		Name: "wait_for_review",
		Description: "Wait up to wait_seconds for the user's decision on a review. While the status is \"waiting\", " +
			"call it again. Reviews can take the user many minutes.",
	}, learn(s, s.waitForReview))
	mcp.AddTool(srv, &mcp.Tool{
		Name: "review_code",
		Description: "Open your code changes (the working tree compared with the base branch, like a pull request; a folder " +
			"that isn't a git repo is compared with the snapshot taken when its plan was approved) in the " +
			"Dogumentor app for the user to review line by line. Returns a review ID at once; call wait_for_review " +
			"for the decision and the comments, each with file, lines and the code it refers to.",
	}, learn(s, s.reviewCode))
	mcp.AddTool(srv, &mcp.Tool{
		Name: "preview_document",
		Description: "Save a component preview the user asked for with Generate preview in the Dogumentor app (Dogumentor " +
			"sends you a request message); only files with an open request are accepted, so never call it on your own. " +
			"Dogumentor renders it side by side (old and new) in code review with the project's own CSS. Preview the component that changed, whole: the component or " +
			"self-contained block (card, form row, dialog) that contains each change, with the change in place, not the " +
			"page around it. Markup is plain HTML with the final classes worked out; keep " +
			"every element, role, ARIA and alt attribute exactly as the source has it, and mark each element with " +
			"pv-line. Elements a package draws in its own built code get pv-lib instead, with an entry in the target's libs citing where the installed package in node_modules creates them, so Dogumentor can check them against that code. Text from translation keys must be the value in the project's translation files (English when there is English, else the only language); other data may be made up. Classes and CSS must come from the code. Returns the places " +
			"where the markup doesn't match the source.",
	}, learn(s, s.previewDocument))
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "pending_reviews",
		Description: "Get the reviews the user sent from the Dogumentor desktop app to you (or to any agent), and mark them delivered.",
	}, learn(s, s.pendingReviews))
	mcp.AddTool(srv, &mcp.Tool{
		Name: "find_docs",
		Description: "Search the user's docs folder, the same as dgm find: ranked results with why they matched, " +
			"and each doc's summary, status, PR and caveats. Whiteboards that match, by title, path and the text on " +
			"them, come under boards (left out when filtering by status or path). Read-only.",
	}, learn(s, s.findDocs))
	mcp.AddTool(srv, &mcp.Tool{
		Name: "read_doc",
		Description: "Read one doc from the docs folder. Read-only; paths outside the docs folder are refused. " +
			"Returns a hash to pass to update_doc, and whether update_doc accepts the doc.",
	}, learn(s, s.readDoc))
	mcp.AddTool(srv, &mcp.Tool{
		Name: "open_in_app",
		Description: "Show a doc or a whiteboard in the Dogumentor desktop app and bring its window to the front, " +
			"starting the app if it isn't running. Use it when you've written or changed something the user should " +
			"look at, or when they ask to see it. Changes nothing.",
	}, learn(s, s.openInApp))
	s.registerDocTools(srv)
	s.registerBoardTools(srv)
	s.registerPRTools(srv)
}

type OpenIn struct {
	Path string `json:"path" jsonschema:"a doc or a board (.excalidraw) relative to the docs folder, or a board's draft:<id>"`
}

type OpenOut struct {
	Kind string `json:"kind" jsonschema:"doc or board"`
	Ref  string `json:"ref"`
}

func (s *Server) openInApp(_ context.Context, _ *mcp.CallToolRequest, in OpenIn) (*mcp.CallToolResult, OpenOut, error) {
	ref := strings.TrimSpace(in.Path)
	if board.IsDraft(ref) || board.IsBoard(ref) {
		if !board.IsDraft(ref) {
			rel, err := board.CleanRel(ref)
			if err != nil {
				return nil, OpenOut{}, err
			}
			ref = filepath.ToSlash(rel)
		}
		if !board.Exists(s.dir, ref) {
			return nil, OpenOut{}, fmt.Errorf("no board at %s", ref)
		}
		if err := review.OpenInApp(s.dir, review.OpenBoard, ref); err != nil {
			return nil, OpenOut{}, err
		}
		return nil, OpenOut{Kind: review.OpenBoard, Ref: ref}, nil
	}
	_, rel, err := s.docPath(ref)
	if err != nil {
		return nil, OpenOut{}, err
	}
	if !strings.EqualFold(filepath.Ext(rel), ".md") || strings.HasPrefix(rel, ".") || strings.Contains(rel, "/.") {
		return nil, OpenOut{}, fmt.Errorf("%s isn't a doc the app shows: give a Markdown doc or a board", rel)
	}
	if err := review.OpenInApp(s.dir, review.OpenDoc, rel); err != nil {
		return nil, OpenOut{}, err
	}
	return nil, OpenOut{Kind: review.OpenDoc, Ref: rel}, nil
}

// learn records which client calls, for newer clients that send it with
// each request instead of at the handshake.
func learn[In, Out any](s *Server, h mcp.ToolHandlerFor[In, Out]) mcp.ToolHandlerFor[In, Out] {
	return func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		if ci := req.ClientInfo(); ci != nil {
			s.setClient(ClientLabel(ci.Name, ci.Title))
		}
		s.startAttach()
		return h(ctx, req, in)
	}
}

func (s *Server) reviewDoc(ctx context.Context, _ *mcp.CallToolRequest, in ReviewDocIn) (*mcp.CallToolResult, StartedOut, error) {
	path, rel, err := s.docPath(in.Path)
	if err != nil {
		return nil, StartedOut{}, err
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, StartedOut{}, err
	}
	return s.start(ctx, &review.Review{
		Kind:    review.Doc,
		Rel:     rel,
		Title:   docs.Title(rel, content),
		Content: string(content),
	})
}

func (s *Server) reviewPlan(ctx context.Context, _ *mcp.CallToolRequest, in ReviewPlanIn) (*mcp.CallToolResult, StartedOut, error) {
	if strings.TrimSpace(in.Markdown) == "" {
		return nil, StartedOut{}, errors.New("the plan is empty")
	}
	r := &review.Review{
		Kind:    review.Plan,
		Title:   in.Title,
		Content: in.Markdown,
		Round:   1,
	}
	if r.Title == "" {
		r.Title = review.PlanTitle(in.Markdown)
	}
	if in.PreviousReviewID != "" {
		prev, err := review.Load(s.dir, in.PreviousReviewID)
		if err != nil || prev.Kind != review.Plan {
			return nil, StartedOut{}, fmt.Errorf("no plan review %s", in.PreviousReviewID)
		}
		r.Previous = prev.Content
		r.PrevID = prev.ID
		r.Round = max(prev.Round, 1) + 1
	} else {
		info := s.info()
		r.Agent, r.Client, r.Cwd = info.ID, info.Client, info.Cwd
		review.LinkPlan(s.dir, r, time.Now())
	}
	return s.start(ctx, r)
}

func (s *Server) reviewCode(ctx context.Context, _ *mcp.CallToolRequest, in ReviewCodeIn) (*mcp.CallToolResult, StartedOut, error) {
	repo := in.Repo
	if repo == "" {
		repo = s.cwd
	}
	r, err := review.NewCodeReview(repo, in.Base)
	if err != nil {
		return nil, StartedOut{}, err
	}
	review.LinkRound(s.dir, r)
	res, out, err := s.start(ctx, r)
	if err == nil && r.Folder {
		out.Note = joinNotes("This folder isn't a git repo, so it's compared with "+r.Base+".", out.Note)
	}
	return res, out, err
}

func (s *Server) previewDocument(_ context.Context, _ *mcp.CallToolRequest, in PreviewIn) (*mcp.CallToolResult, PreviewOut, error) {
	repo := in.Repo
	if repo == "" {
		repo = s.cwd
	}
	flags, err := s.savePreview(repo, &in.Document)
	if err != nil {
		return nil, PreviewOut{}, err
	}
	out := PreviewOut{Saved: true, Note: joinNotes("Saved. The user can open it with View preview in code review.", s.note())}
	for _, f := range flags {
		out.Flags = append(out.Flags, fmt.Sprintf("%s (%s, line %d): %s", f.Target, f.Version, f.Line, f.Message))
	}
	if len(out.Flags) > 0 {
		out.Note = joinNotes("The new version's markup or the page context doesn't match the source in the places listed under flags; fix them and call preview_document again.", out.Note)
	}
	return nil, out, nil
}

// savePreview stores a document for the repo that holds dir, and checks
// the new version's markup against the file as it is now.
func (s *Server) savePreview(dir string, d *preview.Document) ([]preview.Flag, error) {
	root, err := codereview.Root(dir)
	if err != nil {
		if root, err = codereview.FolderRoot(dir); err != nil {
			return nil, err
		}
	}
	d.Agent = s.info().Client
	if err := preview.Save(root, d, time.Now()); err != nil {
		return nil, err
	}
	cur, _ := os.ReadFile(filepath.Join(root, d.Path))
	var flags []preview.Flag
	for _, f := range preview.Check(root, d, "", string(cur)) {
		if f.Version == "new" || f.Version == "context" {
			flags = append(flags, f)
		}
	}
	return flags, nil
}

func (s *Server) start(ctx context.Context, r *review.Review) (*mcp.CallToolResult, StartedOut, error) {
	if err := s.ensureConnected(ctx); err != nil {
		return nil, StartedOut{}, err
	}
	info := s.info()
	r.Agent, r.Client, r.Cwd = info.ID, info.Client, info.Cwd
	got, err := review.Submit(s.dir, r)
	if err != nil {
		return nil, StartedOut{}, err
	}
	return nil, StartedOut{
		ReviewID: got.ID,
		Status:   "waiting",
		Note:     joinNotes("The review is open in the Dogumentor app. Call wait_for_review with this review_id.", s.note()),
	}, nil
}

func (s *Server) waitForReview(ctx context.Context, _ *mcp.CallToolRequest, in WaitIn) (*mcp.CallToolResult, WaitOut, error) {
	secs := in.WaitSeconds
	if secs <= 0 {
		secs = 45
	}
	secs = min(secs, 55)
	r, err := review.Wait(s.dir, in.ReviewID, time.Duration(secs)*time.Second)
	if err != nil {
		return nil, WaitOut{}, err
	}
	out := WaitOut{ReviewID: r.ID, Status: status(r.Decision), Mode: r.Mode, Note: s.note()}
	switch r.Decision {
	case review.Open:
		out.Note = joinNotes("The user hasn't decided yet. Call wait_for_review again.", out.Note)
	default:
		out.Feedback = review.Feedback(r)
		if r.Decision == review.Changes {
			out.Note = joinNotes(acknowledge+" "+nextRound(r), out.Note)
		}
	}
	return withImages(s.dir, out, r), out, nil
}

const acknowledge = "Before you change anything, tell the user in a sentence or two that you got their comments and what you'll change."

func nextRound(r *review.Review) string {
	switch r.Kind {
	case review.Plan:
		return "Then revise the plan and call review_plan with previous_review_id: \"" + r.ID + "\" so the user sees what changed."
	case review.Code:
		return "Then fix each comment and call review_code again so the user sees what changed."
	default:
		return "Then address each comment."
	}
}

func (s *Server) pendingReviews(_ context.Context, _ *mcp.CallToolRequest, _ Empty) (*mcp.CallToolResult, PendingOut, error) {
	got := review.TakeInbox(s.dir, []string{review.TargetAgent + s.agentID}, time.Now())
	out := PendingOut{Count: len(got), Reviews: review.InboxText(got)}
	return withImages(s.dir, out, got...), out, nil
}

func (s *Server) findDocs(_ context.Context, _ *mcp.CallToolRequest, in FindIn) (*mcp.CallToolResult, FindOut, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = 10
	}
	res := search.Find(s.dir, search.Query{
		Terms:  strings.Fields(in.Query),
		Ticket: in.Ticket,
		Repo:   in.Repo,
		App:    in.App,
		Status: in.Status,
		Path:   in.Path,
	}, limit)
	boards := []board.Match{}
	if in.Status == "" && in.Path == "" {
		boards = board.Find(s.dir, board.Query{Terms: strings.Fields(in.Query), Ticket: in.Ticket, Repo: in.Repo, App: in.App}, limit)
	}
	return nil, FindOut{Results: res, Boards: boards, Note: s.note()}, nil
}

func (s *Server) readDoc(_ context.Context, _ *mcp.CallToolRequest, in ReadIn) (*mcp.CallToolResult, ReadOut, error) {
	path, rel, err := s.docPath(in.Path)
	if err != nil {
		return nil, ReadOut{}, err
	}
	fi, err := os.Stat(path)
	if err != nil {
		return nil, ReadOut{}, err
	}
	if fi.Size() > maxDocBytes {
		return nil, ReadOut{}, fmt.Errorf("%s is larger than %d KB", rel, maxDocBytes>>10)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, ReadOut{}, err
	}
	return nil, ReadOut{Path: rel, Title: docs.Title(rel, content), Content: string(content),
		Hash: docs.HashBytes(content), Editable: docs.IsCreated(s.dir, rel), Note: s.note()}, nil
}

func joinNotes(notes ...string) string {
	var out []string
	for _, n := range notes {
		if n != "" {
			out = append(out, n)
		}
	}
	return strings.Join(out, " ")
}

// withImages returns a result carrying the images attached to the reviews'
// comments, next to the usual JSON text, so agents see them without file
// access. Nil when there are none.
func withImages(dir string, out any, reviews ...*review.Review) *mcp.CallToolResult {
	var images []mcp.Content
	total := 0
	for _, r := range reviews {
		for _, a := range review.Images(r) {
			b, typ, err := review.ReadAttachment(dir, r.ID, a.File)
			if err != nil || total+len(b) > 20<<20 {
				continue
			}
			total += len(b)
			images = append(images, &mcp.ImageContent{Data: b, MIMEType: typ})
		}
	}
	if len(images) == 0 {
		return nil
	}
	text, _ := json.Marshal(out)
	return &mcp.CallToolResult{Content: append([]mcp.Content{&mcp.TextContent{Text: string(text)}}, images...)}
}
