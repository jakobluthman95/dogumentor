// Package mcpserve is Dogumentor's MCP server: any MCP-capable agent can ask for
// reviews in the desktop app, pick up reviews sent from it, and search and
// read the docs folder. It never writes to Notion or gists.
package mcpserve

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/jakobluthman95/dogumentor/internal/agents"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/review"
)

const instructions = `Dogumentor keeps the user's Markdown docs (one docs folder) and a desktop app where the user reviews docs and plans by commenting on selected passages.

- At the start of a task, call pending_reviews: the user may have sent you review comments from the app.
- Before starting work on a plan that isn't trivial, call review_plan with the plan's Markdown, then call wait_for_review with the review ID until its status is no longer "waiting". On "changes", revise the plan to address every comment and call review_plan again with previous_review_id. On "approved", go ahead. On "dismissed", ask the user how to continue. (If your agent has Dogumentor's plan hook set up, plans already open in the app when you leave plan mode; don't also call review_plan for them.)
- When the user asks for a review of a doc, call review_doc, then wait_for_review the same way.
- When the user asks to review your code changes (or before you open a pull request, if they want that), call review_code, then wait_for_review. On "changes", fix every comment, then call review_code again for the next round.
- When Dogumentor sends you an agent PR review request (it has a review id starting with ar-), call start_review first: it returns the instructions for the review in the order to follow them. Then follow the review guide (code-review.md in its context folder): report each step with review_progress, call it with phase verdict when you start the verdict, and finish with submit_verdict. Don't change files or post on GitHub.
- Only when the user asks for a component preview with Generate preview in the app (Dogumentor sends you a request message), describe what changed with preview_document; never make previews on your own: the component that changed, whole, with the change in place, its final classes, and every element and accessibility attribute exactly as in the source.
- Before working on a ticket or change, find earlier docs with find_docs and read the relevant ones with read_doc. find_docs also lists matching whiteboards under boards.
- To write documentation, use new_doc (it starts the doc from its template, with the agent index) and update_doc (with the hash from read_doc). Don't write files in the docs folder yourself. update_doc only accepts docs created through Dogumentor; for any other doc, ask the user first.
- When the user asks for a drawing, diagram or whiteboard, or sends you one from the app, use the board tools: new_board (from Mermaid for flowcharts and sequences, from element skeletons for free layouts), read_board to look at one, update_board with the hash from your last read_board, new_board or update_board, and export_board for a PNG, SVG or a doc. Look at the PNG each tool returns and fix what's off. update_board only changes boards made through Dogumentor; ask the user before changing any other.
- When you've made or changed a doc or a board the user is waiting to look at, or they ask to see it, show it with open_in_app.
- Tool results may say that reviews are waiting; call pending_reviews then.`

// Server is one MCP session: one agent.
type Server struct {
	dir     string
	version string
	agentID string
	cwd     string

	mu        sync.Mutex
	client    string
	connected bool
	wake      chan struct{}
	attach    sync.Once
	connWait  chan struct{}
	attachCtx context.Context
}

// New builds the MCP server for a docs folder.
func New(ctx context.Context, dir, version string) (*mcp.Server, *Server) {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	cwd, _ := os.Getwd()
	s := &Server{
		dir:       dir,
		version:   version,
		agentID:   hex.EncodeToString(b),
		cwd:       cwd,
		wake:      make(chan struct{}, 1),
		connWait:  make(chan struct{}),
		attachCtx: ctx,
	}
	srv := mcp.NewServer(&mcp.Implementation{Name: "dogumentor", Title: "Dogumentor docs and reviews", Version: version}, &mcp.ServerOptions{
		Instructions: instructions,
		InitializedHandler: func(_ context.Context, req *mcp.InitializedRequest) {
			if ci := req.ClientInfo(); ci != nil {
				s.setClient(ClientLabel(ci.Name, ci.Title))
			}
			s.startAttach()
		},
	})
	s.register(srv)
	return srv, s
}

// Serve runs the server over stdin and stdout until the client disconnects.
func Serve(dir, version string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv, _ := New(ctx, dir, version)
	return srv.Run(ctx, &mcp.StdioTransport{})
}

// ClientLabel turns an MCP client's name into the label shown in the app.
func ClientLabel(name, title string) string {
	if a, ok := agents.ByClient(name); ok {
		return a.Label
	}
	if title != "" {
		return title
	}
	return name
}

func (s *Server) setClient(c string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client == "" {
		s.client = c
	}
}

func (s *Server) info() review.AgentInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return review.AgentInfo{ID: s.agentID, Client: s.client, Cwd: s.cwd}
}

func (s *Server) startAttach() {
	s.attach.Do(func() {
		go review.Attach(s.attachCtx, s.dir, s.info(), s.wake, func(up bool) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if up && !s.connected {
				close(s.connWait)
			}
			if !up && s.connected {
				s.connWait = make(chan struct{})
			}
			s.connected = up
		})
	})
}

// ensureConnected starts the app if needed and waits until it lists this
// agent, so the app knows the agent is waiting for its reviews.
func (s *Server) ensureConnected(ctx context.Context) error {
	if err := review.EnsureApp(s.dir); err != nil {
		return err
	}
	s.startAttach()
	s.mu.Lock()
	up, ch := s.connected, s.connWait
	s.mu.Unlock()
	if up {
		return nil
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
	select {
	case <-ch:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(15 * time.Second):
		return errors.New("the Dogumentor desktop app didn't accept this agent; is it running?")
	}
}

// note says when reviews from the app are waiting for this agent.
func (s *Server) note() string {
	n := review.Waiting(s.dir, []string{review.TargetAgent + s.agentID})
	switch n {
	case 0:
		return ""
	case 1:
		return "1 review from the Dogumentor app is waiting; call pending_reviews."
	default:
		return fmt.Sprintf("%d reviews from the Dogumentor app are waiting; call pending_reviews.", n)
	}
}

func (s *Server) docPath(arg string) (path, rel string, err error) {
	path, rel, err = docs.ResolveDoc(s.dir, arg)
	if err != nil {
		return "", "", err
	}
	return path, filepath.ToSlash(rel), nil
}

func status(d review.Decision) string {
	switch d {
	case review.Open:
		return "waiting"
	case review.Approved:
		return "approved"
	case review.Changes:
		return "changes"
	default:
		return "dismissed"
	}
}
