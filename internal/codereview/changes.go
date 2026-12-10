package codereview

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/gitx"
)

// MaxFileBytes is the largest file the review loads.
const MaxFileBytes = 1 << 20

// FileChange is one changed file between the merge base and the working tree.
type FileChange struct {
	Path      string `json:"path"`
	OldPath   string `json:"oldPath,omitempty"`
	Status    string `json:"status"` // added, modified, deleted, renamed, untracked
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Binary    bool   `json:"binary"`
}

// MergeBase is where the branch left base, as a PR compares it.
func MergeBase(root, base string) (string, error) {
	mb, err := git(root, "merge-base", base, "HEAD")
	if err != nil || mb == "" {
		return "", fmt.Errorf("can't find where this branch left %s", base)
	}
	return mb, nil
}

// Changes lists every file that differs between mergeBase and the working
// tree: commits, uncommitted edits and untracked files.
func Changes(root, mergeBase string) ([]FileChange, error) {
	if mergeBase == SnapshotBase {
		return folderChanges(root)
	}
	status, err := gitx.Git(root, "diff", "--name-status", "-M", "-z", mergeBase)
	if err != nil {
		return nil, err
	}
	numstat, err := gitx.Git(root, "diff", "--numstat", "-M", "-z", mergeBase)
	if err != nil {
		return nil, err
	}
	files := parseNameStatus(status)
	counts := parseNumstat(numstat)
	for i := range files {
		if c, ok := counts[files[i].Path]; ok {
			files[i].Additions, files[i].Deletions, files[i].Binary = c.add, c.del, c.binary
		}
	}
	untracked, err := gitx.Git(root, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	for _, p := range splitZ(untracked) {
		f := FileChange{Path: p, Status: "untracked"}
		if b, err := os.ReadFile(filepath.Join(root, p)); err == nil {
			if isBinary(b) {
				f.Binary = true
			} else {
				f.Additions = lineCount(b)
			}
		}
		files = append(files, f)
	}
	return files, nil
}

func splitZ(b []byte) []string {
	var out []string
	for _, p := range strings.Split(string(b), "\x00") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseNameStatus(b []byte) []FileChange {
	parts := splitZ(b)
	var out []FileChange
	for i := 0; i < len(parts); i++ {
		code := parts[i]
		switch {
		case strings.HasPrefix(code, "R") || strings.HasPrefix(code, "C"):
			if i+2 >= len(parts) {
				return out
			}
			out = append(out, FileChange{OldPath: parts[i+1], Path: parts[i+2], Status: "renamed"})
			i += 2
		default:
			if i+1 >= len(parts) {
				return out
			}
			status := map[byte]string{'A': "added", 'D': "deleted"}[code[0]]
			if status == "" {
				status = "modified"
			}
			out = append(out, FileChange{Path: parts[i+1], Status: status})
			i++
		}
	}
	return out
}

type count struct {
	add, del int
	binary   bool
}

// parseNumstat reads `git diff --numstat -z`: "add\tdel\tpath\0", or for
// renames "add\tdel\t\0old\0new\0".
func parseNumstat(b []byte) map[string]count {
	out := map[string]count{}
	rest := string(b)
	for rest != "" {
		rec, after, _ := strings.Cut(rest, "\x00")
		rest = after
		fields := strings.SplitN(rec, "\t", 3)
		if len(fields) != 3 {
			continue
		}
		c := count{binary: fields[0] == "-"}
		c.add, _ = strconv.Atoi(fields[0])
		c.del, _ = strconv.Atoi(fields[1])
		path := fields[2]
		if path == "" {
			_, after, _ = strings.Cut(rest, "\x00")
			path, rest, _ = strings.Cut(after, "\x00")
		}
		out[path] = c
	}
	return out
}

func isBinary(b []byte) bool {
	n := min(len(b), 8000)
	return bytes.IndexByte(b[:n], 0) >= 0
}

func lineCount(b []byte) int {
	if len(b) == 0 {
		return 0
	}
	n := bytes.Count(b, []byte("\n"))
	if b[len(b)-1] != '\n' {
		n++
	}
	return n
}

// ErrNotLoaded means a file is binary or too large to show.
var ErrNotLoaded = errors.New("binary or larger than 1 MB, so it isn't shown")

// Versions returns a file at the merge base (old) and in the working tree
// (new). Either is "" when the file doesn't exist on that side.
func Versions(root, mergeBase string, f FileChange) (old, new string, err error) {
	if err := checkPath(root, f.Path); err != nil {
		return "", "", err
	}
	if mergeBase == SnapshotBase {
		return folderVersions(root, f)
	}
	if f.Binary {
		return "", "", ErrNotLoaded
	}
	if f.Status != "added" && f.Status != "untracked" {
		from := f.Path
		if f.OldPath != "" {
			if err := checkPath(root, f.OldPath); err != nil {
				return "", "", err
			}
			from = f.OldPath
		}
		b, err := gitx.Git(root, "show", mergeBase+":"+from)
		if err != nil {
			return "", "", fmt.Errorf("reading %s at the base: %w", from, err)
		}
		if len(b) > MaxFileBytes || isBinary(b) {
			return "", "", ErrNotLoaded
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

// checkPath refuses paths that would leave the repo.
func checkPath(root, p string) error {
	if p == "" || filepath.IsAbs(p) {
		return fmt.Errorf("invalid path %q", p)
	}
	clean := filepath.Clean(filepath.FromSlash(p))
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%s is outside the repo", p)
	}
	full := filepath.Join(root, clean)
	if resolved, err := filepath.EvalSymlinks(full); err == nil {
		rootResolved, _ := filepath.EvalSymlinks(root)
		if rel, err := filepath.Rel(rootResolved, resolved); err != nil || strings.HasPrefix(rel, "..") {
			return fmt.Errorf("%s points outside the repo", p)
		}
	}
	return nil
}
