package setup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/history"
	"github.com/jakobluthman95/dogumentor/internal/term"
)

// Dogumentor was called mdv. These moves carry an mdv setup over once: they
// only run when the old location exists and the new one doesn't, and never
// overwrite anything.

var legacyEnvKey = regexp.MustCompile(`(?m)^(\s*(?:export\s+)?)MDV_`)

// MigrateConfig moves mdv's settings file (~/.config/mdv/.env) to
// Dogumentor's, renaming its MDV_ settings to DGM_. Call it before loading
// the settings file.
func MigrateConfig() []string {
	base := configBase()
	if base == "" || EnvFileExplicit() {
		return nil
	}
	oldFile := filepath.Join(base, "mdv", ".env")
	newFile := ConfigEnvFile()
	b, err := os.ReadFile(oldFile)
	if err != nil || exists(newFile) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(newFile), 0o700); err != nil {
		return []string{"couldn't move mdv's settings: " + err.Error()}
	}
	if err := os.WriteFile(newFile, legacyEnvKey.ReplaceAll(b, []byte("${1}DGM_")), 0o600); err != nil {
		return []string{"couldn't move mdv's settings: " + err.Error()}
	}
	_ = os.Remove(oldFile)
	removeIfEmpty(filepath.Dir(oldFile))
	return []string{fmt.Sprintf("moved mdv's settings from %s to %s", term.Tildify(oldFile), term.Tildify(newFile))}
}

// MigrateDocsDir moves mdv's data folder in the docs folder (.mdv: history
// and reviews) to Dogumentor's. Old sockets are dropped.
func MigrateDocsDir(docsDir string) []string {
	oldDir := filepath.Join(docsDir, history.LegacyDataDir)
	newDir := filepath.Join(docsDir, history.DataDir)
	entries, err := os.ReadDir(oldDir)
	if err != nil || exists(newDir) {
		return nil
	}
	if err := os.MkdirAll(newDir, 0o755); err != nil {
		return []string{"couldn't move mdv's data: " + err.Error()}
	}
	var failed []string
	for _, e := range entries {
		from := filepath.Join(oldDir, e.Name())
		if strings.HasSuffix(e.Name(), ".sock") || e.Type()&os.ModeSocket != 0 {
			_ = os.Remove(from)
			continue
		}
		if err := os.Rename(from, filepath.Join(newDir, e.Name())); err != nil {
			failed = append(failed, e.Name())
		}
	}
	removeIfEmpty(oldDir)
	if len(failed) > 0 {
		return []string{fmt.Sprintf("moved mdv's data to %s, except %s (still in %s)",
			term.Tildify(newDir), strings.Join(failed, ", "), term.Tildify(oldDir))}
	}
	return []string{fmt.Sprintf("moved mdv's data (history, reviews) from %s to %s", term.Tildify(oldDir), term.Tildify(newDir))}
}

// LegacyEnvVars lists MDV_ variables still set, with what replaced them.
func LegacyEnvVars() []string {
	var out []string
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(key, "MDV_") {
			out = append(out, key+" (now DGM_"+strings.TrimPrefix(key, "MDV_")+")")
		}
	}
	return out
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return !errors.Is(err, os.ErrNotExist)
}

func removeIfEmpty(dir string) {
	if entries, err := os.ReadDir(dir); err == nil && len(entries) == 0 {
		_ = os.Remove(dir)
	}
}
