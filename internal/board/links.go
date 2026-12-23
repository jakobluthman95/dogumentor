package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/jakobluthman95/dogumentor/internal/setup"
)

// Link is an image of a board placed in a doc. It's exported again when the
// board changes.
type Link struct {
	Doc    string `json:"doc"`
	Image  string `json:"image"`
	Format string `json:"format"`
	Hash   string `json:"hash,omitempty"`
}

var linksMu sync.Mutex

func linksPath(docsDir string) string { return filepath.Join(docsDir, ".dogumentor", "boards.json") }

func loadLinks(docsDir string) map[string][]Link {
	m := map[string][]Link{}
	if b, err := os.ReadFile(linksPath(docsDir)); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

func saveLinks(docsDir string, m map[string][]Link) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(linksPath(docsDir), append(b, '\n'), 0o644, 0o755)
}

// Links returns the images of a board placed in docs, dropping those whose
// image or doc is gone.
func Links(docsDir, ref string) []Link {
	linksMu.Lock()
	defer linksMu.Unlock()
	m := loadLinks(docsDir)
	var out []Link
	for _, l := range m[ref] {
		if _, err := os.Stat(filepath.Join(docsDir, filepath.FromSlash(l.Doc))); err != nil {
			continue
		}
		out = append(out, l)
	}
	return out
}

// AddLink records an image of a board placed in a doc.
func AddLink(docsDir, ref string, l Link) error {
	linksMu.Lock()
	defer linksMu.Unlock()
	m := loadLinks(docsDir)
	list := m[ref][:0:0]
	for _, x := range m[ref] {
		if x.Image != l.Image {
			list = append(list, x)
		}
	}
	m[ref] = append(list, l)
	return saveLinks(docsDir, m)
}

// SetLinkHash records which board version an image shows.
func SetLinkHash(docsDir, ref, image, hash string) error {
	linksMu.Lock()
	defer linksMu.Unlock()
	m := loadLinks(docsDir)
	for i := range m[ref] {
		if m[ref][i].Image == image {
			m[ref][i].Hash = hash
		}
	}
	return saveLinks(docsDir, m)
}

// RenameLinks moves a board's links when it's moved or renamed.
func RenameLinks(docsDir, from, to string) error {
	linksMu.Lock()
	defer linksMu.Unlock()
	m := loadLinks(docsDir)
	if l, ok := m[from]; ok {
		delete(m, from)
		m[to] = l
		return saveLinks(docsDir, m)
	}
	return nil
}

// ImagePath is where an image of a board goes for a doc: in the folder named
// after the doc, next to it.
func ImagePath(doc, boardRef, format string) (string, error) {
	if format != "png" && format != "svg" {
		return "", fmt.Errorf("format must be png or svg, not %q", format)
	}
	doc = filepath.ToSlash(filepath.Clean(filepath.FromSlash(doc)))
	stem := strings.TrimSuffix(doc, filepath.Ext(doc))
	name := strings.TrimSuffix(filepath.Base(strings.TrimPrefix(boardRef, DraftPrefix)), Ext)
	return stem + "/" + name + "." + format, nil
}

// WriteImage writes an exported image inside the docs folder.
func WriteImage(docsDir, rel string, data []byte) error {
	clean := filepath.Clean(filepath.FromSlash(rel))
	if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return fmt.Errorf("%q must be inside the docs folder", rel)
	}
	for _, part := range strings.Split(clean, string(filepath.Separator)) {
		if strings.HasPrefix(part, ".") {
			return fmt.Errorf("%q is in a hidden folder", rel)
		}
	}
	ext := strings.ToLower(filepath.Ext(clean))
	if ext != ".png" && ext != ".svg" {
		return fmt.Errorf("%q must be a .png or .svg", rel)
	}
	return writeAtomic(filepath.Join(docsDir, clean), data, 0o644, 0o755)
}

// Embed adds an image line to a doc, at the end, unless the doc already
// shows that image.
func Embed(doc []byte, alt, image, docRel string) []byte {
	ref := relFromDoc(docRel, image)
	if strings.Contains(string(doc), "]("+ref+")") {
		return doc
	}
	s := strings.TrimRight(string(doc), "\n")
	return []byte(s + "\n\n![" + alt + "](" + ref + ")\n")
}

func relFromDoc(docRel, image string) string {
	r, err := filepath.Rel(filepath.Dir(filepath.FromSlash(docRel)), filepath.FromSlash(image))
	if err != nil {
		return image
	}
	return filepath.ToSlash(r)
}

// The image cache keeps PNGs of boards by content hash, for agents and for
// thumbnails in the board list.
func cacheDir() string { return filepath.Join(setup.ConfigDir(), "boards", "cache") }

const cacheKeep = 300

func cachePath(hash, kind string) (string, error) {
	if len(hash) != 64 || strings.Trim(hash, "0123456789abcdef") != "" {
		return "", errors.New("invalid board hash")
	}
	if kind != "agent" && kind != "thumb" {
		return "", errors.New("invalid image kind")
	}
	return filepath.Join(cacheDir(), hash+"-"+kind+".png"), nil
}

// Cached returns a cached PNG of the board version hash.
func Cached(hash, kind string) ([]byte, bool) {
	p, err := cachePath(hash, kind)
	if err != nil {
		return nil, false
	}
	b, err := os.ReadFile(p)
	return b, err == nil
}

// Cache stores a PNG of the board version hash and keeps the cache small.
func Cache(hash, kind string, png []byte) error {
	p, err := cachePath(hash, kind)
	if err != nil {
		return err
	}
	if err := writeAtomic(p, png, 0o600, 0o700); err != nil {
		return err
	}
	pruneDir(cacheDir(), cacheKeep)
	return nil
}

// pruneDir keeps the keep most recently changed files in dir.
func pruneDir(dir string, keep int) {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) <= keep {
		return
	}
	type f struct {
		name string
		info fs.FileInfo
	}
	var files []f
	for _, e := range entries {
		if info, err := e.Info(); err == nil {
			files = append(files, f{e.Name(), info})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].info.ModTime().After(files[j].info.ModTime()) })
	for _, x := range files[keep:] {
		_ = os.Remove(filepath.Join(dir, x.name))
	}
}
