package board

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/jakobluthman95/dogumentor/internal/docs"
)

// ErrNotOurs is returned for docs that weren't created through Dogumentor,
// which only change after the user agrees.
var ErrNotOurs = errors.New("not-ours: this doc wasn't created through Dogumentor, so ask the user before adding the board to it")

type EmbedResult struct {
	Image string `json:"image"`
	Added bool   `json:"added"`
}

// EmbedInDoc writes an image of a board in the folder named after the doc,
// adds it at the end of the doc (unless it's there already) and records the
// link, so the image is exported again when the board changes.
func EmbedInDoc(docsDir, ref, doc, format string, data []byte, hash string, confirmed bool) (EmbedResult, error) {
	path, rel, err := docs.ResolveDoc(docsDir, filepath.FromSlash(doc))
	if err != nil {
		return EmbedResult{}, err
	}
	rel = filepath.ToSlash(rel)
	if !docs.IsCreated(docsDir, rel) && !confirmed {
		return EmbedResult{}, ErrNotOurs
	}
	image, err := ImagePath(rel, ref, format)
	if err != nil {
		return EmbedResult{}, err
	}
	if err := WriteImage(docsDir, image, data); err != nil {
		return EmbedResult{}, err
	}
	cur, err := os.ReadFile(path)
	if err != nil {
		return EmbedResult{}, err
	}
	name := "Whiteboard"
	if b, err := Load(docsDir, ref); err == nil {
		name = Name(ref, b)
	}
	next := Embed(cur, name, image, rel)
	added := string(next) != string(cur)
	if added {
		if err := os.WriteFile(path, next, 0o644); err != nil {
			return EmbedResult{}, err
		}
	}
	if err := AddLink(docsDir, ref, Link{Doc: rel, Image: image, Format: format, Hash: hash}); err != nil {
		return EmbedResult{}, err
	}
	return EmbedResult{Image: image, Added: added}, nil
}
