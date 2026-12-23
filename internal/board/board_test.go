package board

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/docs"
)

const sample = `{"type":"excalidraw","version":2,"elements":[
 {"id":"a","type":"rectangle","x":0,"y":0,"width":100,"height":50,"boundElements":[{"id":"t","type":"text"}],"backgroundColor":"#a5d8ff","strokeColor":"#1e1e1e"},
 {"id":"t","type":"text","x":10,"y":10,"width":80,"height":20,"text":"Login","originalText":"Login","containerId":"a"},
 {"id":"b","type":"ellipse","x":200,"y":0,"width":80,"height":80},
 {"id":"r","type":"arrow","x":100,"y":25,"width":100,"height":0,"startBinding":{"elementId":"a"},"endBinding":{"elementId":"b"}},
 {"id":"gone","type":"rectangle","x":0,"y":0,"width":1,"height":1,"isDeleted":true},
 {"id":"img","type":"image","x":0,"y":100,"width":10,"height":10,"fileId":"f1"}
],"appState":{"name":"Auth flow"},"files":{"f1":{"id":"f1","dataURL":"data:image/png;base64,AAAA"},"old":{"id":"old"}}}`

func TestSummarize(t *testing.T) {
	s, err := Summarize("x.excalidraw", []byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "Auth flow" {
		t.Errorf("name = %q", s.Name)
	}
	ids := []string{}
	for _, e := range s.Elements {
		ids = append(ids, e.ID)
	}
	if strings.Join(ids, ",") != "a,b,r,img" {
		t.Fatalf("elements = %v (bound text and deleted elements should be left out)", ids)
	}
	if s.Elements[0].Text != "Login" || s.Elements[0].Fill != "#a5d8ff" || s.Elements[0].Color != "" {
		t.Errorf("rectangle = %+v", s.Elements[0])
	}
	if s.Elements[2].Start != "a" || s.Elements[2].End != "b" {
		t.Errorf("arrow = %+v", s.Elements[2])
	}
	if s.Elements[3].ImageRef != "f1" {
		t.Errorf("image = %+v", s.Elements[3])
	}
}

func TestValidateAndLimit(t *testing.T) {
	if Validate([]byte(`{"type":"other"}`)) == nil {
		t.Error("non-Excalidraw JSON should be refused")
	}
	if Validate(Empty("x")) != nil {
		t.Error("an empty board should be valid")
	}
	big := `{"type":"excalidraw","elements":[],"pad":"` + strings.Repeat("x", MaxBytes) + `"}`
	if Validate([]byte(big)) == nil {
		t.Error("a board over the limit should be refused")
	}
}

func TestPaths(t *testing.T) {
	for _, bad := range []string{"../x.excalidraw", "/abs.excalidraw", ".dogumentor/x.excalidraw", "a/x.md", "draft:../x", "draft:A B"} {
		if _, err := Path("/docs", bad); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
	if p, err := Path("/docs", "repo/flow.excalidraw"); err != nil || p != "/docs/repo/flow.excalidraw" {
		t.Errorf("path = %q, %v", p, err)
	}
}

func TestMergeKeepsFilesInUse(t *testing.T) {
	cur := []byte(sample)
	next := []byte(`{"type":"excalidraw","elements":[{"id":"img","type":"image","fileId":"f1"},{"id":"n","type":"image","fileId":"f2"}],"appState":{}}`)
	out, err := Merge(cur, next, map[string]json.RawMessage{"f2": json.RawMessage(`{"id":"f2"}`)})
	if err != nil {
		t.Fatal(err)
	}
	var s scene
	if err := json.Unmarshal(out, &s); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Files["f1"]; !ok {
		t.Error("files on disk should be kept")
	}
	if _, ok := s.Files["f2"]; !ok {
		t.Error("new files should be added")
	}
	if _, ok := s.Files["old"]; ok {
		t.Error("files no element uses should be dropped")
	}
	if Name("x.excalidraw", out) != "Auth flow" {
		t.Errorf("the title should be kept when the editor leaves it out, got %q", Name("x.excalidraw", out))
	}
}

func TestDraftLifecycle(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	docsDir := t.TempDir()
	ref := DraftPrefix + NewDraftID()
	if err := Create(docsDir, ref, Empty("Sketch")); err != nil {
		t.Fatal(err)
	}
	if err := Create(docsDir, ref, Empty("")); err == nil {
		t.Error("Create should never overwrite")
	}
	p, _ := Path(docsDir, ref)
	if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
		t.Errorf("draft mode = %v", info.Mode().Perm())
	}
	drafts := ListDrafts()
	if len(drafts) != 1 || drafts[0].Name != "Sketch" || !drafts[0].Draft {
		t.Fatalf("drafts = %+v", drafts)
	}
	if err := Move(docsDir, ref, "repo/sketch.excalidraw"); err != nil {
		t.Fatal(err)
	}
	if len(ListDrafts()) != 0 {
		t.Error("the draft should be gone after Move")
	}
	if l := List(docsDir); len(l) != 1 || l[0].Ref != "repo/sketch.excalidraw" {
		t.Errorf("boards = %+v", l)
	}

	old := DraftPrefix + NewDraftID() + "x"
	_ = Create(docsDir, old, Empty(""))
	op, _ := Path(docsDir, old)
	past := time.Now().Add(-31 * 24 * time.Hour)
	_ = os.Chtimes(op, past, past)
	fresh := DraftPrefix + NewDraftID() + "y"
	_ = Create(docsDir, fresh, Empty(""))
	if n := PruneDrafts(time.Now(), DraftMaxAge); n != 1 {
		t.Errorf("pruned %d drafts, want 1", n)
	}
	if _, err := os.Stat(op); err == nil {
		t.Error("the old draft should be pruned")
	}
}

func TestEditableAndStaleHash(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	docsDir := t.TempDir()
	if err := Create(docsDir, "theirs.excalidraw", []byte(sample)); err != nil {
		t.Fatal(err)
	}
	if _, err := Update(docsDir, "theirs.excalidraw", docs.HashBytes([]byte(sample)), []Op{{Op: "delete", IDs: []string{"a"}}}, false); err == nil || !strings.Contains(err.Error(), "wasn't made through Dogumentor") {
		t.Errorf("boards we didn't make should be refused, got %v", err)
	}
	_ = Create(docsDir, "ours.excalidraw", []byte(sample))
	_ = docs.MarkCreated(docsDir, "ours.excalidraw", "test")
	if _, err := Update(docsDir, "ours.excalidraw", "stale", []Op{{Op: "delete", IDs: []string{"a"}}}, false); err == nil || !strings.Contains(err.Error(), "changed since you read it") {
		t.Errorf("a stale hash should be refused, got %v", err)
	}
	if _, err := Update(docsDir, "ours.excalidraw", "x", []Op{{Op: "explode"}}, false); err == nil || !strings.Contains(err.Error(), "unknown op") {
		t.Errorf("unknown ops should be refused, got %v", err)
	}
}

func TestEmbedInDoc(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	docsDir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(docsDir, "repo"), 0o755)
	doc := filepath.Join(docsDir, "repo", "plan.md")
	_ = os.WriteFile(doc, []byte("# Plan\n"), 0o644)
	_ = Create(docsDir, "repo/flow.excalidraw", []byte(sample))
	if _, err := EmbedInDoc(docsDir, "repo/flow.excalidraw", "repo/plan.md", "png", []byte("png"), "h1", false); err != ErrNotOurs {
		t.Fatalf("docs we didn't create need confirming, got %v", err)
	}
	_ = docs.MarkCreated(docsDir, "repo/plan.md", "test")
	res, err := EmbedInDoc(docsDir, "repo/flow.excalidraw", "repo/plan.md", "png", []byte("png"), "h1", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Image != "repo/plan/flow.png" || !res.Added {
		t.Errorf("result = %+v", res)
	}
	b, _ := os.ReadFile(doc)
	if !strings.Contains(string(b), "![Auth flow](plan/flow.png)") {
		t.Errorf("doc = %q", b)
	}
	again, _ := EmbedInDoc(docsDir, "repo/flow.excalidraw", "repo/plan.md", "png", []byte("png2"), "h2", false)
	if again.Added {
		t.Error("the image line should be added once")
	}
	links := Links(docsDir, "repo/flow.excalidraw")
	if len(links) != 1 || links[0].Hash != "h2" {
		t.Errorf("links = %+v", links)
	}
	if err := RenameLinks(docsDir, "repo/flow.excalidraw", "repo/auth.excalidraw"); err != nil || len(Links(docsDir, "repo/auth.excalidraw")) != 1 {
		t.Errorf("links should move with the board: %v", err)
	}
}

func TestParseOps(t *testing.T) {
	for _, in := range []string{`[{"op":"delete","ids":["a"]}]`, `{"ops":[{"op":"delete","ids":["a"]}]}`} {
		ops, err := ParseOps([]byte(in))
		if err != nil || len(ops) != 1 || ops[0].IDs[0] != "a" {
			t.Errorf("%s: %v %v", in, ops, err)
		}
	}
}
