package docs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// createdFile lists the docs created through Dogumentor (dgm new, the
// new_doc tool) or claimed with dgm docs own. Agents may only update these
// through the MCP tools.
const createdFile = "created.json"

type CreatedEntry struct {
	By      string    `json:"by"`
	Created time.Time `json:"created"`
}

var createdMu sync.Mutex

func createdPath(dir string) string { return filepath.Join(dir, ".dogumentor", createdFile) }

func loadCreated(dir string) map[string]CreatedEntry {
	m := map[string]CreatedEntry{}
	if b, err := os.ReadFile(createdPath(dir)); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

// MarkCreated records that rel was created through Dogumentor.
func MarkCreated(dir, rel, by string) error {
	createdMu.Lock()
	defer createdMu.Unlock()
	m := loadCreated(dir)
	rel = filepath.ToSlash(filepath.Clean(rel))
	if _, ok := m[rel]; ok {
		return nil
	}
	m[rel] = CreatedEntry{By: by, Created: time.Now().UTC()}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	p := createdPath(dir)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// IsCreated reports whether rel was created through Dogumentor.
func IsCreated(dir, rel string) bool {
	_, ok := loadCreated(dir)[filepath.ToSlash(filepath.Clean(rel))]
	return ok
}
