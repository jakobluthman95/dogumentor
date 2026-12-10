package mcpserve

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/check"
	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/history"
	"github.com/jakobluthman95/dogumentor/internal/setup"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type NewDocIn struct {
	Type     string            `json:"type" jsonschema:"investigation, plan, summary, bug, how-to or reference"`
	Slug     string            `json:"slug" jsonschema:"short kebab-case name, such as fetch-header-bug"`
	Ticket   string            `json:"ticket,omitempty" jsonschema:"ticket key such as TAP-1234"`
	Repo     string            `json:"repo" jsonschema:"the repo's folder name, such as web-monorepo"`
	App      string            `json:"app,omitempty" jsonschema:"app or package within a monorepo"`
	Branch   string            `json:"branch,omitempty"`
	Title    string            `json:"title,omitempty" jsonschema:"H1 title (default: from the slug)"`
	Summary  string            `json:"summary" jsonschema:"1-3 sentences: what was done or found, and how"`
	Keywords []string          `json:"keywords" jsonschema:"terms someone would search for"`
	Sections map[string]string `json:"sections,omitempty" jsonschema:"Markdown for the template's sections, by heading (without ##)"`
}

type DocOut struct {
	Path   string        `json:"path"`
	Hash   string        `json:"hash"`
	Issues []check.Issue `json:"issues,omitempty" jsonschema:"dgm check results; fix errors with update_doc"`
	Note   string        `json:"note,omitempty"`
}

type UpdateDocIn struct {
	Path     string `json:"path" jsonschema:"the doc, relative to the docs folder"`
	Content  string `json:"content" jsonschema:"the whole new file, agent index included"`
	BaseHash string `json:"base_hash" jsonschema:"the hash read_doc (or new_doc) returned; the update is refused if the file changed since"`
}

type CheckIn struct {
	Path string `json:"path" jsonschema:"the doc, relative to the docs folder"`
}

type CheckOut struct {
	Path   string        `json:"path"`
	Issues []check.Issue `json:"issues"`
	OK     bool          `json:"ok" jsonschema:"true when there are no errors"`
}

func (s *Server) registerDocTools(srv *mcp.Server) {
	mcp.AddTool(srv, &mcp.Tool{
		Name: "new_doc",
		Description: "Start a doc in the user's docs folder from the template for its type, with the agent index " +
			"filled in, the same as dgm new. Never overwrites a doc. Returns the path, a hash for update_doc and the " +
			"dgm check results. Use this instead of writing files in the docs folder yourself.",
	}, learn(s, s.newDoc))
	mcp.AddTool(srv, &mcp.Tool{
		Name: "update_doc",
		Description: "Replace a doc's content. Only for docs created through Dogumentor (new_doc or dgm new); other " +
			"docs belong to someone else and are refused. Pass the hash from read_doc so changes made since aren't lost.",
	}, learn(s, s.updateDoc))
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "check_doc",
		Description: "Check a doc against the agent-index and template rules, the same as dgm check. Read-only.",
	}, learn(s, s.checkDoc))
}

func (s *Server) newDoc(_ context.Context, _ *mcp.CallToolRequest, in NewDocIn) (*mcp.CallToolResult, DocOut, error) {
	if strings.TrimSpace(in.Summary) == "" {
		return nil, DocOut{}, errors.New("summary is required: 1-3 sentences on what was done or found, and how")
	}
	d, err := setup.Draft(setup.NewDoc{
		Type: in.Type, Slug: in.Slug, Ticket: in.Ticket, Repo: in.Repo, App: in.App, Branch: in.Branch,
		Title: in.Title, Summary: in.Summary, Keywords: in.Keywords, Sections: in.Sections,
	})
	if err != nil {
		return nil, DocOut{}, err
	}
	by := "new_doc"
	if c := s.info().Client; c != "" {
		by += " (" + c + ")"
	}
	if _, err := setup.WriteNew(s.dir, d, by); err != nil {
		return nil, DocOut{}, err
	}
	rel := filepath.ToSlash(d.Rel)
	history.RecordFile(s.dir, d.Rel, history.Edit)
	return nil, DocOut{
		Path:   rel,
		Hash:   docs.HashBytes([]byte(d.Content)),
		Issues: check.Doc([]byte(d.Content), time.Now()),
		Note:   joinNotes("Fill in the remaining sections with update_doc.", s.note()),
	}, nil
}

func (s *Server) updateDoc(_ context.Context, _ *mcp.CallToolRequest, in UpdateDocIn) (*mcp.CallToolResult, DocOut, error) {
	path, rel, err := s.docPath(in.Path)
	if err != nil {
		return nil, DocOut{}, err
	}
	if !docs.IsCreated(s.dir, rel) {
		return nil, DocOut{}, fmt.Errorf("%s wasn't created through Dogumentor, so it may belong to someone else; "+
			"ask the user before changing it (they can allow it with dgm docs own %s)", rel, rel)
	}
	if strings.TrimSpace(in.Content) == "" {
		return nil, DocOut{}, errors.New("the content is empty")
	}
	if len(in.Content) > maxDocBytes {
		return nil, DocOut{}, fmt.Errorf("the content is larger than %d KB", maxDocBytes>>10)
	}
	cur, err := os.ReadFile(path)
	if err != nil {
		return nil, DocOut{}, err
	}
	if in.BaseHash == "" || docs.HashBytes(cur) != in.BaseHash {
		return nil, DocOut{}, fmt.Errorf("%s changed since you read it (or base_hash is missing); call read_doc again and apply your change to the current content", rel)
	}
	tmp := path + ".dogumentor-tmp"
	if err := os.WriteFile(tmp, []byte(in.Content), 0o644); err != nil {
		return nil, DocOut{}, err
	}
	if err := os.Rename(tmp, path); err != nil {
		return nil, DocOut{}, err
	}
	history.RecordFile(s.dir, rel, history.Edit)
	return nil, DocOut{
		Path:   rel,
		Hash:   docs.HashBytes([]byte(in.Content)),
		Issues: check.Doc([]byte(in.Content), time.Now()),
		Note:   s.note(),
	}, nil
}

func (s *Server) checkDoc(_ context.Context, _ *mcp.CallToolRequest, in CheckIn) (*mcp.CallToolResult, CheckOut, error) {
	path, rel, err := s.docPath(in.Path)
	if err != nil {
		return nil, CheckOut{}, err
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, CheckOut{}, err
	}
	issues := check.Doc(content, time.Now())
	ok := true
	for _, i := range issues {
		if i.Level == "error" {
			ok = false
		}
	}
	return nil, CheckOut{Path: rel, Issues: issues, OK: ok}, nil
}
