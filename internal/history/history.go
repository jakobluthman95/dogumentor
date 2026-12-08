// Package history keeps snapshots of docs in <docs>/.dogumentor/history/<rel>/, one
// file per version, named <UTC time>-<reason>.md. The docs folder is not a git
// repository, so this is where Dogumentor remembers earlier versions.
package history

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Reason string

const (
	Edit       Reason = "edit"
	NotionPush Reason = "notion-push"
	Share      Reason = "share"
	Seed       Reason = "seed"
)

const (
	// KeepAll is how long every version is kept; older ones are thinned to
	// the newest per day.
	KeepAll = 7 * 24 * time.Hour
	// MaxVersions caps the versions kept per doc.
	MaxVersions = 200
	timeLayout  = "20060102T150405.000Z"
)

type Version struct {
	ID     string
	Time   time.Time
	Reason Reason
	Size   int64
}

// DataDir is the hidden folder in the docs folder where Dogumentor keeps its
// own data: history and reviews.
const DataDir = ".dogumentor"

// LegacyDataDir is where mdv, Dogumentor's old name, kept the same data.
const LegacyDataDir = ".mdv"

func root(docsDir string) string { return filepath.Join(docsDir, DataDir, "history") }

func docDir(docsDir, rel string) (string, error) {
	clean := filepath.Clean(rel)
	if filepath.IsAbs(clean) || clean == "." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || clean == ".." {
		return "", fmt.Errorf("invalid doc path %q", rel)
	}
	return filepath.Join(root(docsDir), clean), nil
}

// Record saves content as a new version of rel unless it matches the newest
// version. It reports whether a version was written.
func Record(docsDir, rel string, content []byte, reason Reason, now time.Time) (bool, error) {
	d, err := docDir(docsDir, rel)
	if err != nil {
		return false, err
	}
	versions, err := List(docsDir, rel)
	if err != nil {
		return false, err
	}
	if len(versions) > 0 {
		if latest, err := os.ReadFile(filepath.Join(d, versions[0].ID+".md")); err == nil && bytes.Equal(latest, content) {
			return false, nil
		}
	}
	if err := os.MkdirAll(d, 0o755); err != nil {
		return false, err
	}
	id := now.UTC().Format(timeLayout) + "-" + string(reason)
	if len(versions) > 0 && versions[0].ID >= id {
		id = versions[0].Time.Add(time.Millisecond).UTC().Format(timeLayout) + "-" + string(reason)
	}
	tmp := filepath.Join(d, id+".md.tmp")
	if err := os.WriteFile(tmp, content, 0o644); err != nil {
		return false, err
	}
	if err := os.Rename(tmp, filepath.Join(d, id+".md")); err != nil {
		return false, err
	}
	return true, Prune(docsDir, rel, now)
}

// List returns the versions of rel, newest first.
func List(docsDir, rel string) ([]Version, error) {
	d, err := docDir(docsDir, rel)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(d)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Version
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".md") {
			continue
		}
		id := strings.TrimSuffix(name, ".md")
		v, ok := parseID(id)
		if !ok {
			continue
		}
		if info, err := e.Info(); err == nil {
			v.Size = info.Size()
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

func parseID(id string) (Version, bool) {
	stamp, reason, ok := strings.Cut(id, "-")
	if !ok {
		return Version{}, false
	}
	t, err := time.Parse(timeLayout, stamp)
	if err != nil {
		return Version{}, false
	}
	return Version{ID: id, Time: t, Reason: Reason(reason)}, true
}

// Get returns the content of one version.
func Get(docsDir, rel, id string) ([]byte, error) {
	d, err := docDir(docsDir, rel)
	if err != nil {
		return nil, err
	}
	if _, ok := parseID(id); !ok || strings.ContainsAny(id, `/\`) {
		return nil, fmt.Errorf("invalid version %q", id)
	}
	return os.ReadFile(filepath.Join(d, id+".md"))
}

// Prune keeps every version from the last KeepAll, the newest version of
// each earlier day, and at most MaxVersions in total.
func Prune(docsDir, rel string, now time.Time) error {
	d, err := docDir(docsDir, rel)
	if err != nil {
		return err
	}
	versions, err := List(docsDir, rel)
	if err != nil {
		return err
	}
	seenDay := map[string]bool{}
	kept := 0
	for _, v := range versions {
		keep := kept < MaxVersions
		if keep && now.Sub(v.Time) > KeepAll {
			day := v.Time.UTC().Format("2006-01-02")
			keep = !seenDay[day]
			seenDay[day] = true
		}
		if keep {
			kept++
			continue
		}
		if err := os.Remove(filepath.Join(d, v.ID+".md")); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// RecordFile records the doc at docsDir/rel as it is on disk now. Errors are
// ignored: history is a convenience and never blocks the caller.
func RecordFile(docsDir, rel string, reason Reason) {
	b, err := os.ReadFile(filepath.Join(docsDir, rel))
	if err != nil {
		return
	}
	_, _ = Record(docsDir, rel, b, reason, time.Now())
}
