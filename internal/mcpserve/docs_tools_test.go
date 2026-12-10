package mcpserve

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakobluthman95/dogumentor/internal/docs"
)

func TestNewAndUpdateDoc(t *testing.T) {
	dir := t.TempDir()
	cs, _ := connect(t, dir)
	var out DocOut
	res := call(t, cs, "new_doc", map[string]any{
		"type": "summary", "slug": "Header bug", "ticket": "tap-12", "repo": "web-monorepo", "app": "web-app",
		"summary": "Fixed the header.", "keywords": []string{"header"},
		"sections": map[string]string{"What changed": "- Moved the header"},
	}, &out)
	if res.IsError {
		t.Fatalf("new_doc failed: %+v", res.Content)
	}
	if out.Path != "web-monorepo/web-app/TAP-12-header-bug.md" {
		t.Fatalf("path = %s", out.Path)
	}
	b, _ := os.ReadFile(filepath.Join(dir, out.Path))
	for _, want := range []string{"summary: \"Fixed the header.\"", "keywords: [\"header\"]", "## What changed\n\n- Moved the header\n"} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("doc lacks %q:\n%s", want, b)
		}
	}
	if !docs.IsCreated(dir, out.Path) {
		t.Fatal("new_doc should record the doc as created through Dogumentor")
	}
	if res := call(t, cs, "new_doc", map[string]any{"type": "summary", "slug": "header-bug", "ticket": "TAP-12",
		"repo": "web-monorepo", "app": "web-app", "summary": "x"}, nil); !res.IsError {
		t.Fatal("new_doc must never overwrite")
	}

	var read ReadOut
	call(t, cs, "read_doc", map[string]any{"path": out.Path}, &read)
	if !read.Editable || read.Hash != out.Hash {
		t.Fatalf("read_doc: editable=%v hash match=%v", read.Editable, read.Hash == out.Hash)
	}
	updated := read.Content + "\nMore.\n"
	var up DocOut
	if res := call(t, cs, "update_doc", map[string]any{"path": out.Path, "content": updated, "base_hash": read.Hash}, &up); res.IsError {
		t.Fatalf("update_doc failed: %+v", res.Content)
	}
	if res := call(t, cs, "update_doc", map[string]any{"path": out.Path, "content": "stale", "base_hash": read.Hash}, nil); !res.IsError {
		t.Fatal("a stale hash must be refused")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, out.Path)); string(b) != updated {
		t.Fatal("the refused update must not change the file")
	}
}

func TestUpdateDocRefusesOthersDocs(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "theirs.md")
	if err := os.WriteFile(p, []byte("# Theirs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cs, _ := connect(t, dir)
	var read ReadOut
	call(t, cs, "read_doc", map[string]any{"path": "theirs.md"}, &read)
	if read.Editable {
		t.Fatal("a doc not created through Dogumentor isn't editable")
	}
	if res := call(t, cs, "update_doc", map[string]any{"path": "theirs.md", "content": "x", "base_hash": read.Hash}, nil); !res.IsError {
		t.Fatal("update_doc must refuse docs Dogumentor didn't create")
	}
	if res := call(t, cs, "new_doc", map[string]any{"type": "summary", "slug": "x", "repo": "../escape", "summary": "x"}, nil); !res.IsError {
		t.Fatal("repo must be a folder name")
	}
	if res := call(t, cs, "new_doc", map[string]any{"type": "summary", "slug": "x", "repo": "r", "summary": "x",
		"sections": map[string]string{"Nope": "x"}}, nil); !res.IsError {
		t.Fatal("unknown sections are refused")
	}
}
