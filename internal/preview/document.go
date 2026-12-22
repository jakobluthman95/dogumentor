// Package preview renders changed UI components from a framework-free
// preview document an agent writes, with the reviewed project's own CSS.
package preview

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/setup"
)

// Document is what an agent writes for one changed file: the pieces worth
// previewing, each as plain markup for the old and the new version.
type Document struct {
	Path    string   `json:"path"`
	Skipped string   `json:"skipped,omitempty"`
	Targets []Target `json:"targets,omitempty"`
	// GlobalCSS is the project's main stylesheet (repo-relative), such as
	// the file with the @tailwind directives or @import "tailwindcss".
	GlobalCSS string `json:"globalCss,omitempty"`
	// App is the folder whose Tailwind setup applies, for files in shared
	// packages that have none of their own (such as apps/web).
	App string `json:"app,omitempty"`

	Root    string    `json:"root,omitempty"`
	NewHash string    `json:"newHash,omitempty"`
	Saved   time.Time `json:"saved,omitempty"`
	Agent   string    `json:"agent,omitempty"`
}

// Target is one changed piece: a component, or one use of it.
type Target struct {
	Name    string   `json:"name"`
	Reason  string   `json:"reason,omitempty"`
	Old     *Version `json:"old,omitempty"`
	New     *Version `json:"new,omitempty"`
	Cases   []Case   `json:"cases,omitempty"`
	Context string   `json:"context,omitempty"`
	// Sources are repo-relative files whose classes the markup may use,
	// such as the child component a changed usage renders.
	Sources []string `json:"sources,omitempty"`
	// Libs are elements packages draw in their built code, with where in
	// the installed package each is created.
	Libs []Lib `json:"libs,omitempty"`
}

// Version is a target's markup in one version of the file.
type Version struct {
	Markup string `json:"markup"`
	CSS    string `json:"css,omitempty"`
}

// Case is a named starting state.
type Case struct {
	Name    string            `json:"name"`
	State   map[string]any    `json:"state,omitempty"`
	Storage map[string]string `json:"storage,omitempty"`
}

// Hash is the content hash used to tell whether a document is current.
func Hash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:8])
}

func dir() string { return filepath.Join(setup.ConfigDir(), "previews") }

func key(root, path string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(root) + "\x00" + filepath.ToSlash(path)))
	return hex.EncodeToString(sum[:12])
}

func docFile(root, path string) string { return filepath.Join(dir(), key(root, path)+".json") }

// Validate checks a document's shape before it's saved.
func (d *Document) Validate() error {
	if strings.TrimSpace(d.Path) == "" {
		return errors.New("path is required")
	}
	if filepath.IsAbs(d.Path) || strings.HasPrefix(filepath.Clean(d.Path), "..") {
		return fmt.Errorf("path %q must be relative to the repo", d.Path)
	}
	if d.Skipped == "" && len(d.Targets) == 0 {
		return errors.New("give at least one target, or say why the file needs no preview in skipped")
	}
	for i, t := range d.Targets {
		if strings.TrimSpace(t.Name) == "" {
			return fmt.Errorf("target %d needs a name", i+1)
		}
		if t.Old == nil && t.New == nil {
			return fmt.Errorf("target %q needs old or new markup", t.Name)
		}
		ids := map[string]bool{}
		for _, l := range t.Libs {
			if strings.TrimSpace(l.ID) == "" || strings.TrimSpace(l.Package) == "" || strings.TrimSpace(l.Tag) == "" {
				return fmt.Errorf("target %q: every lib needs an id, a package and a tag", t.Name)
			}
			if ids[l.ID] {
				return fmt.Errorf("target %q: lib id %q is used twice", t.Name, l.ID)
			}
			ids[l.ID] = true
		}
		if t.Context != "" && !strings.Contains(t.Context, "{target}") {
			return fmt.Errorf("target %q: context must contain {target}", t.Name)
		}
	}
	return nil
}

// Save stores a document for a file in root, stamped with the hash of the
// file as it is now, so a later edit marks it out of date.
func Save(root string, d *Document, now time.Time) error {
	if err := d.Validate(); err != nil {
		return err
	}
	if !Requested(root, d.Path, now) {
		return ErrNotRequested
	}
	d.Path = filepath.ToSlash(filepath.Clean(d.Path))
	d.Root = filepath.Clean(root)
	d.Saved = now
	if b, err := os.ReadFile(filepath.Join(root, d.Path)); err == nil {
		d.NewHash = Hash(string(b))
	} else {
		d.NewHash = ""
	}
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir(), 0o700); err != nil {
		return err
	}
	tmp := docFile(root, d.Path) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, docFile(root, d.Path))
}

// Load returns the saved document for a file, if any.
func Load(root, path string) (*Document, error) {
	b, err := os.ReadFile(docFile(root, path))
	if err != nil {
		return nil, err
	}
	var d Document
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, err
	}
	return &d, nil
}

// Current reports whether the document was written for the file as it is now.
func (d *Document) Current(newContent string) bool {
	if newContent == "" {
		return d.NewHash == ""
	}
	return d.NewHash == Hash(newContent)
}
