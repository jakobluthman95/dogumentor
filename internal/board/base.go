package board

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/setup"
)

// Bases keep the elements of every board version an agent was given a hash
// for, so an update made from an older read can be checked against what
// actually changed since, rather than refused for any change at all.
func basesDir() string { return filepath.Join(setup.ConfigDir(), "boards", "bases") }

const basesKeep = 200

func basePath(hash string) (string, error) {
	if len(hash) != 64 || strings.Trim(hash, "0123456789abcdef") != "" {
		return "", errors.New("invalid board hash")
	}
	return filepath.Join(basesDir(), hash+".json"), nil
}

func saveBase(hash string, b []byte) {
	p, err := basePath(hash)
	if err != nil {
		return
	}
	if _, err := os.Stat(p); err == nil {
		now := time.Now()
		_ = os.Chtimes(p, now, now)
		return
	}
	s, err := parse(b)
	if err != nil {
		return
	}
	els, err := json.Marshal(s.Elements)
	if err != nil {
		return
	}
	if writeAtomic(p, els, 0o600, 0o700) == nil {
		pruneDir(basesDir(), basesKeep)
	}
}

func loadBase(hash string) ([]map[string]any, bool) {
	p, err := basePath(hash)
	if err != nil {
		return nil, false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, false
	}
	var els []map[string]any
	if json.Unmarshal(b, &els) != nil {
		return nil, false
	}
	return els, true
}

// noise is what Excalidraw rewrites without anyone changing the drawing:
// version counters, and the order index.
var noise = []string{"version", "versionNonce", "updated", "seed", "index"}

// measured is what the app works out from the font when it opens a board:
// a text's size, and where text inside a shape sits.
var measured = []string{"width", "height", "baseline", "lineHeight"}

func signature(e map[string]any) string {
	if e == nil || deleted(e) {
		return ""
	}
	c := make(map[string]any, len(e))
	for k, v := range e {
		c[k] = v
	}
	for _, k := range noise {
		delete(c, k)
	}
	if str(e, "type") == "text" {
		for _, k := range measured {
			delete(c, k)
		}
		if str(e, "containerId") != "" {
			delete(c, "x")
			delete(c, "y")
		}
	}
	if be, ok := c["boundElements"].([]any); ok {
		ids := make([]string, 0, len(be))
		for _, x := range be {
			if m, ok := x.(map[string]any); ok {
				ids = append(ids, str(m, "type")+":"+str(m, "id"))
			}
		}
		sort.Strings(ids)
		c["boundElements"] = ids
	}
	b, _ := json.Marshal(c)
	return string(b)
}

func byID(els []map[string]any) map[string]map[string]any {
	m := make(map[string]map[string]any, len(els))
	for _, e := range els {
		if id := str(e, "id"); id != "" {
			m[id] = e
		}
	}
	return m
}

// changedSince lists the elements that differ between base and cur, other
// than in noise and measured text sizes. A change to text inside a shape
// counts as a change to the shape.
func changedSince(base, cur []map[string]any) map[string]bool {
	b, c := byID(base), byID(cur)
	out := map[string]bool{}
	mark := func(id string) {
		out[id] = true
		for _, m := range []map[string]map[string]any{b, c} {
			if e := m[id]; e != nil && str(e, "containerId") != "" {
				out[str(e, "containerId")] = true
			}
		}
	}
	for id, e := range b {
		if signature(e) != signature(c[id]) {
			mark(id)
		}
	}
	for id, e := range c {
		if _, ok := b[id]; !ok && !deleted(e) {
			mark(id)
		}
	}
	return out
}

// conflicts returns the elements ops touch that changed since the agent's
// read: updated or deleted elements, ids that now exist for elements the
// agent adds, and elements an added one points to that are gone.
func conflicts(ops []Op, changed map[string]bool, cur []map[string]any) []string {
	live := map[string]bool{}
	for _, e := range cur {
		if !deleted(e) {
			live[str(e, "id")] = true
		}
	}
	hit := map[string]bool{}
	for _, op := range ops {
		switch op.Op {
		case "replace_all":
			for id := range changed {
				hit[id] = true
			}
		case "update", "delete":
			for _, id := range op.IDs {
				if changed[id] {
					hit[id] = true
				}
			}
		case "add":
			for _, e := range op.Elements {
				if id := str(e, "id"); id != "" && changed[id] && live[id] {
					hit[id] = true
				}
				for _, ref := range references(e) {
					if changed[ref] && !live[ref] {
						hit[ref] = true
					}
				}
			}
		}
	}
	out := make([]string, 0, len(hit))
	for id := range hit {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func references(e map[string]any) []string {
	var out []string
	for _, k := range []string{"start", "end"} {
		if m, ok := e[k].(map[string]any); ok {
			if id := str(m, "id"); id != "" {
				out = append(out, id)
			}
		}
	}
	if id := str(e, "frameId"); id != "" {
		out = append(out, id)
	}
	if ch, ok := e["children"].([]any); ok {
		for _, x := range ch {
			if id, ok := x.(string); ok {
				out = append(out, id)
			}
		}
	}
	return out
}
