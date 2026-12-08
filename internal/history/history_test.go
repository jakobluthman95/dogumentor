package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRecordDedupesAndLists(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	if ok, err := Record(dir, "a/doc.md", []byte("one"), Seed, now); err != nil || !ok {
		t.Fatalf("first record = %v, %v", ok, err)
	}
	if ok, _ := Record(dir, "a/doc.md", []byte("one"), Edit, now.Add(time.Second)); ok {
		t.Error("recorded identical content twice")
	}
	if ok, _ := Record(dir, "a/doc.md", []byte("two"), NotionPush, now); !ok {
		t.Error("did not record a change at the same instant")
	}
	versions, err := List(dir, "a/doc.md")
	if err != nil || len(versions) != 2 {
		t.Fatalf("versions = %v, %v", versions, err)
	}
	if versions[0].Reason != NotionPush || versions[1].Reason != Seed {
		t.Errorf("order/reasons = %+v", versions)
	}
	b, err := Get(dir, "a/doc.md", versions[0].ID)
	if err != nil || string(b) != "two" {
		t.Errorf("Get = %q, %v", b, err)
	}
}

func TestPruneThinsOldVersions(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	old := now.Add(-10 * 24 * time.Hour)
	for i, content := range []string{"a", "b", "c"} {
		if _, err := Record(dir, "doc.md", []byte(content), Edit, old.Add(time.Duration(i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	for i, content := range []string{"d", "e"} {
		if _, err := Record(dir, "doc.md", []byte(content), Edit, now.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	versions, _ := List(dir, "doc.md")
	if len(versions) != 3 {
		t.Fatalf("want 2 recent + newest of the old day, got %+v", versions)
	}
	if b, _ := Get(dir, "doc.md", versions[2].ID); string(b) != "c" {
		t.Errorf("kept the wrong old version: %q", b)
	}
}

func TestRejectsEscapingPaths(t *testing.T) {
	dir := t.TempDir()
	if _, err := Record(dir, "../outside.md", []byte("x"), Edit, time.Now()); err == nil {
		t.Error("recorded outside the history folder")
	}
	if _, err := Get(dir, "doc.md", "../../x"); err == nil {
		t.Error("Get accepted a path as version")
	}
	if _, err := os.Stat(filepath.Join(dir, ".dogumentor")); err == nil {
		t.Error("created history for a rejected path")
	}
}
