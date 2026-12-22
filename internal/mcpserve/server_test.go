package mcpserve

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/jakobluthman95/dogumentor/internal/review"
)

func connect(t *testing.T, dir string) (*mcp.ClientSession, *Server) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	srv, s := New(ctx, dir, "test")
	st, ct := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "cursor-vscode", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs, s
}

func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any, out any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	if out != nil && !res.IsError {
		b, _ := json.Marshal(res.StructuredContent)
		if err := json.Unmarshal(b, out); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	return res
}

func docsDir(t *testing.T) string {
	dir := t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("web/TAP-1-fetch-headers.md", "---\nticket: TAP-1\nsummary: Fetch headers moved to ofetch hooks\n---\n# Fetch headers\n\nInterceptors moved.\n")
	write("notes/other.md", "# Other\n\nNothing here.\n")
	return dir
}

func TestToolsAreListedWithInstructions(t *testing.T) {
	cs, s := connect(t, docsDir(t))
	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	want := "review_doc review_plan review_code preview_document wait_for_review pending_reviews find_docs read_doc"
	for _, n := range strings.Fields(want) {
		if !strings.Contains(" "+strings.Join(names, " ")+" ", " "+n+" ") {
			t.Errorf("tool %s missing from %v", n, names)
		}
	}
	if !strings.Contains(cs.InitializeResult().Instructions, "pending_reviews") {
		t.Error("instructions should mention pending_reviews")
	}
	call(t, cs, "find_docs", map[string]any{"query": "x"}, nil)
	deadline := time.Now().Add(2 * time.Second)
	for s.info().Client != "Cursor" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := s.info().Client; got != "Cursor" {
		t.Errorf("client label = %q, want Cursor", got)
	}
}

func TestFindAndReadDocs(t *testing.T) {
	cs, _ := connect(t, docsDir(t))
	var found FindOut
	call(t, cs, "find_docs", map[string]any{"ticket": "TAP-1"}, &found)
	if len(found.Results) != 1 || !strings.Contains(found.Results[0].Path, "TAP-1-fetch-headers.md") {
		t.Fatalf("find_docs = %+v", found.Results)
	}
	var doc ReadOut
	call(t, cs, "read_doc", map[string]any{"path": "web/TAP-1-fetch-headers.md"}, &doc)
	if !strings.Contains(doc.Content, "Interceptors moved.") || doc.Path != "web/TAP-1-fetch-headers.md" {
		t.Fatalf("read_doc = %+v", doc)
	}
	res := call(t, cs, "read_doc", map[string]any{"path": "../../etc/passwd"}, nil)
	if !res.IsError {
		t.Fatal("read_doc should refuse paths outside the docs folder")
	}
}

func TestPendingReviewsAndHint(t *testing.T) {
	dir := docsDir(t)
	cs, s := connect(t, dir)
	now := time.Now()
	for _, r := range []*review.Review{
		{ID: "mine", Kind: review.Doc, Origin: review.FromApp, Rel: "notes/other.md", Decision: review.Changes,
			Target: review.TargetAgent + s.agentID, Created: now, Comments: []review.Comment{{Quote: "Nothing", Body: "Say more"}}},
		{ID: "theirs", Kind: review.Doc, Origin: review.FromApp, Rel: "notes/other.md", Decision: review.Changes,
			Target: review.TargetAgent + "someone-else", Created: now},
	} {
		if err := review.Save(dir, r); err != nil {
			t.Fatal(err)
		}
	}
	var found FindOut
	call(t, cs, "find_docs", map[string]any{"query": "headers"}, &found)
	if !strings.Contains(found.Note, "1 review") {
		t.Fatalf("find_docs should hint at the waiting review, note = %q", found.Note)
	}
	var got PendingOut
	call(t, cs, "pending_reviews", nil, &got)
	if got.Count != 1 || !strings.Contains(got.Reviews, "Say more") {
		t.Fatalf("pending_reviews = %+v", got)
	}
	call(t, cs, "pending_reviews", nil, &got)
	if got.Count != 0 {
		t.Fatalf("a review should be delivered once, got %+v", got)
	}
}

func TestReviewPlanRejectsUnknownPrevious(t *testing.T) {
	cs, _ := connect(t, docsDir(t))
	res := call(t, cs, "review_plan", map[string]any{"markdown": "# P", "previous_review_id": "nope"}, nil)
	if !res.IsError {
		t.Fatal("expected an error for an unknown previous review")
	}
}
