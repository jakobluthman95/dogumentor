package preview

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/setup"
)

// Hash is a short hash of content, to tell whether it changed.
func Hash(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:8])
}

func dir() string { return filepath.Join(setup.ConfigDir(), "previews") }

func key(root, path string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(root) + "\x00" + filepath.ToSlash(path)))
	return hex.EncodeToString(sum[:12])
}

func inside(root, rel string) (string, bool) {
	abs := filepath.Clean(filepath.Join(root, rel))
	r, err := filepath.Rel(filepath.Clean(root), abs)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", false
	}
	return abs, true
}
