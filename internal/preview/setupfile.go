package preview

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/setup"
)

// SetupFile is where an app's preview setup file lives: in Dogumentor's own
// folder, never in the repo. The host writes a default the first time.
func SetupFile(repo string, app App) string {
	sum := sha256.Sum256([]byte(filepath.Clean(repo)))
	rel, err := filepath.Rel(repo, app.Dir)
	if err != nil || rel == "." {
		rel = filepath.Base(app.Dir)
	}
	name := strings.NewReplacer("/", "-", string(filepath.Separator), "-").Replace(filepath.ToSlash(rel))
	ext := ".ts"
	if app.Framework == "react" {
		ext = ".tsx"
	}
	return filepath.Join(setup.ConfigDir(), "previews", "setup", filepath.Base(repo)+"-"+hex.EncodeToString(sum[:4]), name+".setup"+ext)
}

// SetupExists tells whether the setup file has been written yet.
func SetupExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
