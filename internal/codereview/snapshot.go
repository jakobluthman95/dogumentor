package codereview

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/setup"
)

// A folder that isn't a git repo is compared with a snapshot of it, taken
// when a plan for it is approved or when the user starts tracking it. Its
// "merge base" is SnapshotBase.
const SnapshotBase = "snapshot"

// Limits for snapshots.
const (
	MaxSnapshotFiles = 5000
	MaxSnapshotBytes = 100 << 20
)

// ErrTooLarge means a folder has more files than a snapshot takes.
var ErrTooLarge = errors.New("the folder is too large to track (more than 5,000 files or 100 MB, after skipping ignored folders)")

var skipDirs = map[string]bool{"node_modules": true, "vendor": true, "dist": true, "build": true, "target": true, "__pycache__": true}

// SnapshotInfo describes a folder's snapshot.
type SnapshotInfo struct {
	Taken time.Time `json:"taken"`
	Files int       `json:"files"`
}

type manifest struct {
	Root  string               `json:"root"`
	Taken time.Time            `json:"taken"`
	Files map[string]fileEntry `json:"files"`
}

type fileEntry struct {
	Size   int64  `json:"size"`
	Hash   string `json:"hash"`
	Binary bool   `json:"binary,omitempty"`
	Stored bool   `json:"stored,omitempty"`
}

func snapshotDir(root string) string {
	sum := sha256.Sum256([]byte(root))
	return filepath.Join(setup.ConfigDir(), "snapshots", hex.EncodeToString(sum[:8]))
}

// FolderRoot is the absolute, cleaned path of a folder to review.
func FolderRoot(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if p, err := filepath.EvalSymlinks(abs); err == nil {
		abs = p
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s isn't a folder", dir)
	}
	home, _ := os.UserHomeDir()
	if abs == "/" || abs == home {
		return "", fmt.Errorf("%s is too broad to review; pick the project's folder", abs)
	}
	return abs, nil
}

// TakeSnapshot saves the folder's current files as the baseline for code
// review, replacing an earlier snapshot.
func TakeSnapshot(root string) (SnapshotInfo, error) {
	files, err := walkFolder(root)
	if err != nil {
		return SnapshotInfo{}, err
	}
	dir := snapshotDir(root)
	tmp := dir + ".tmp"
	_ = os.RemoveAll(tmp)
	m := manifest{Root: root, Taken: time.Now().UTC(), Files: map[string]fileEntry{}}
	for _, rel := range files {
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			continue
		}
		sum := sha256.Sum256(b)
		e := fileEntry{Size: int64(len(b)), Hash: hex.EncodeToString(sum[:]), Binary: isBinary(b)}
		if !e.Binary && len(b) <= MaxFileBytes {
			p := filepath.Join(tmp, "files", rel)
			if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
				return SnapshotInfo{}, err
			}
			if err := os.WriteFile(p, b, 0o600); err != nil {
				return SnapshotInfo{}, err
			}
			e.Stored = true
		}
		m.Files[rel] = e
	}
	b, _ := json.MarshalIndent(m, "", " ")
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return SnapshotInfo{}, err
	}
	if err := os.WriteFile(filepath.Join(tmp, "manifest.json"), b, 0o600); err != nil {
		return SnapshotInfo{}, err
	}
	_ = os.RemoveAll(dir)
	if err := os.Rename(tmp, dir); err != nil {
		return SnapshotInfo{}, err
	}
	return SnapshotInfo{Taken: m.Taken, Files: len(m.Files)}, nil
}

// Snapshot returns the folder's snapshot, if it has one.
func Snapshot(root string) (SnapshotInfo, bool) {
	m, ok := loadManifest(root)
	if !ok {
		return SnapshotInfo{}, false
	}
	return SnapshotInfo{Taken: m.Taken, Files: len(m.Files)}, true
}

func loadManifest(root string) (manifest, bool) {
	var m manifest
	b, err := os.ReadFile(filepath.Join(snapshotDir(root), "manifest.json"))
	if err != nil || json.Unmarshal(b, &m) != nil || m.Root != root {
		return manifest{}, false
	}
	return m, true
}

// folderChanges compares a folder with its snapshot. Without one, every
// file counts as added.
func folderChanges(root string) ([]FileChange, error) {
	files, err := walkFolder(root)
	if err != nil {
		return nil, err
	}
	m, _ := loadManifest(root)
	seen := map[string]bool{}
	var out []FileChange
	for _, rel := range files {
		seen[rel] = true
		b, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			continue
		}
		e, existed := m.Files[rel]
		sum := sha256.Sum256(b)
		if existed && e.Hash == hex.EncodeToString(sum[:]) {
			continue
		}
		f := FileChange{Path: rel, Status: "added", Binary: isBinary(b) || (existed && e.Binary)}
		if existed {
			f.Status = "modified"
		}
		if !f.Binary {
			old := ""
			if existed && e.Stored {
				o, _ := os.ReadFile(filepath.Join(snapshotDir(root), "files", rel))
				old = string(o)
			}
			f.Additions, f.Deletions = lineCounts(old, string(b))
		}
		out = append(out, f)
	}
	for rel, e := range m.Files {
		if seen[rel] {
			continue
		}
		f := FileChange{Path: rel, Status: "deleted", Binary: e.Binary}
		if e.Stored {
			o, _ := os.ReadFile(filepath.Join(snapshotDir(root), "files", rel))
			f.Deletions = lineCount(o)
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func folderVersions(root string, f FileChange) (old, new string, err error) {
	if f.Binary {
		return "", "", ErrNotLoaded
	}
	if f.Status != "added" {
		m, _ := loadManifest(root)
		e, ok := m.Files[f.Path]
		if !ok || !e.Stored {
			return "", "", ErrNotLoaded
		}
		b, err := os.ReadFile(filepath.Join(snapshotDir(root), "files", f.Path))
		if err != nil {
			return "", "", err
		}
		old = string(b)
	}
	if f.Status != "deleted" {
		b, err := os.ReadFile(filepath.Join(root, f.Path))
		if err != nil {
			return "", "", err
		}
		if len(b) > MaxFileBytes || isBinary(b) {
			return "", "", ErrNotLoaded
		}
		new = string(b)
	}
	return old, new, nil
}

// walkFolder lists the files a snapshot covers, relative to root.
func walkFolder(root string) ([]string, error) {
	ign := loadIgnores(root)
	var out []string
	var total int64
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == root {
				return err
			}
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		name := d.Name()
		if d.IsDir() {
			if strings.HasPrefix(name, ".") || skipDirs[name] || ign.match(rel, true) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || strings.HasPrefix(name, ".DS_Store") || ign.match(rel, false) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		total += info.Size()
		out = append(out, rel)
		if len(out) > MaxSnapshotFiles || total > MaxSnapshotBytes {
			return ErrTooLarge
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

type ignores []string

func loadIgnores(root string) ignores {
	var out ignores
	for _, name := range []string{".gitignore", ".dogumentorignore"} {
		f, err := os.Open(filepath.Join(root, name))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			l := strings.TrimSpace(sc.Text())
			if l == "" || strings.HasPrefix(l, "#") || strings.HasPrefix(l, "!") {
				continue
			}
			out = append(out, l)
		}
		f.Close()
	}
	return out
}

// match supports the common .gitignore forms: names and globs anywhere,
// "dir/" for folders only, and "/path" anchored at the root.
func (ig ignores) match(rel string, isDir bool) bool {
	base := filepath.Base(rel)
	for _, pat := range ig {
		dirOnly := strings.HasSuffix(pat, "/")
		p := strings.TrimSuffix(pat, "/")
		if dirOnly && !isDir {
			continue
		}
		if strings.HasPrefix(p, "/") || strings.Contains(p, "/") {
			if ok, _ := filepath.Match(strings.TrimPrefix(p, "/"), rel); ok {
				return true
			}
			continue
		}
		if ok, _ := filepath.Match(p, base); ok {
			return true
		}
	}
	return false
}

// lineCounts returns how many lines were added and removed between a and
// b, from their longest common subsequence (or a rough count for big files).
func lineCounts(a, b string) (add, del int) {
	x, y := splitLines(a), splitLines(b)
	if len(x) == 0 {
		return len(y), 0
	}
	if len(x)*len(y) > 4_000_000 {
		return len(y), len(x)
	}
	prev := make([]int, len(y)+1)
	cur := make([]int, len(y)+1)
	for i := 1; i <= len(x); i++ {
		for j := 1; j <= len(y); j++ {
			if x[i-1] == y[j-1] {
				cur[j] = prev[j-1] + 1
			} else {
				cur[j] = max(prev[j], cur[j-1])
			}
		}
		prev, cur = cur, prev
	}
	common := prev[len(y)]
	return len(y) - common, len(x) - common
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}
