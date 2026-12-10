package codereview

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFolderSnapshotChanges(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	writeFile(t, root, "keep.txt", "same\n")
	writeFile(t, root, "edit.go", "a\nb\nc\n")
	writeFile(t, root, "gone.md", "x\ny\n")
	writeFile(t, root, "img.bin", "\x00\x01")
	writeFile(t, root, "node_modules/dep/index.js", "skip")
	writeFile(t, root, ".hidden/secret", "skip")
	writeFile(t, root, "out/build.log", "skip")
	writeFile(t, root, ".gitignore", "out/\n*.log\n")

	files, err := Changes(root, SnapshotBase)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if f.Status != "added" {
			t.Fatalf("without a snapshot everything is new: %+v", f)
		}
		if strings.Contains(f.Path, "node_modules") || strings.Contains(f.Path, ".hidden") || strings.Contains(f.Path, "out/") {
			t.Fatalf("ignored file listed: %s", f.Path)
		}
	}

	if _, err := TakeSnapshot(root); err != nil {
		t.Fatal(err)
	}
	if files, _ := Changes(root, SnapshotBase); len(files) != 0 {
		t.Fatalf("right after a snapshot nothing changed: %+v", files)
	}

	writeFile(t, root, "edit.go", "a\nB\nc\nd\n")
	writeFile(t, root, "new.ts", "1\n2\n")
	writeFile(t, root, "img.bin", "\x00\x02")
	os.Remove(filepath.Join(root, "gone.md"))

	files, err = Changes(root, SnapshotBase)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]FileChange{}
	for _, f := range files {
		got[f.Path] = f
	}
	if f := got["edit.go"]; f.Status != "modified" || f.Additions != 2 || f.Deletions != 1 {
		t.Fatalf("edit.go: %+v", f)
	}
	if f := got["new.ts"]; f.Status != "added" || f.Additions != 2 {
		t.Fatalf("new.ts: %+v", f)
	}
	if f := got["gone.md"]; f.Status != "deleted" || f.Deletions != 2 {
		t.Fatalf("gone.md: %+v", f)
	}
	if f := got["img.bin"]; !f.Binary {
		t.Fatalf("img.bin should be binary: %+v", f)
	}
	if _, ok := got["keep.txt"]; ok {
		t.Fatal("unchanged files aren't listed")
	}
	old, now, err := Versions(root, SnapshotBase, got["edit.go"])
	if err != nil || old != "a\nb\nc\n" || now != "a\nB\nc\nd\n" {
		t.Fatalf("versions: %q %q %v", old, now, err)
	}
	if _, _, err := Versions(root, SnapshotBase, FileChange{Path: "../etc/passwd", Status: "modified"}); err == nil {
		t.Fatal("paths outside the folder are refused")
	}
}

func TestFolderRootRefusesHome(t *testing.T) {
	home, _ := os.UserHomeDir()
	if _, err := FolderRoot(home); err == nil {
		t.Fatal("the home folder is too broad")
	}
}

func TestSnapshotCap(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	for i := 0; i <= MaxSnapshotFiles; i++ {
		writeFile(t, root, filepath.Join("f", string(rune('a'+i%26)), "x"+strconv.Itoa(i)), "")
	}
	if _, err := TakeSnapshot(root); err != ErrTooLarge {
		t.Fatalf("want ErrTooLarge, got %v", err)
	}
}
