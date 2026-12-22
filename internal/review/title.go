package review

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/agents"
)

const maxTitle = 80

// SessionTitle names a session by its title, or its latest message, read
// from the end of its transcript. used is false when the agent keeps
// transcripts and has none for this session: nothing was ever sent in it.
func SessionTitle(s Session) (title string, used bool) {
	a, ok := agents.Find(s.Agent)
	if ok && a.Sessions != nil {
		return shorten(storedTitle(a.Sessions, s.ID)), true
	}
	if !ok || a.Transcripts == "" || s.ID == "" || strings.ContainsAny(s.ID, `/\*?[`) {
		return "", true
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", true
	}
	files, _ := filepath.Glob(filepath.Join(home, filepath.FromSlash(strings.ReplaceAll(a.Transcripts, "{id}", s.ID))))
	for _, f := range files {
		for _, size := range []int64{256 << 10, 4 << 20} {
			if t := titleIn(tail(f, size), a.TitleKeys); t != "" {
				return shorten(t), true
			}
		}
	}
	return "", len(files) > 0
}

func shorten(t string) string {
	if r := []rune(t); len(r) > maxTitle {
		return strings.TrimSpace(string(r[:maxTitle])) + "…"
	}
	return t
}

func tail(path string, size int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	if info, err := f.Stat(); err == nil && info.Size() > size {
		_, _ = f.Seek(-size, io.SeekEnd)
	}
	b, _ := io.ReadAll(io.LimitReader(f, size))
	return string(b)
}

// titleIn returns the last title among JSON lines, for the first key that
// has one.
func titleIn(text string, keys []string) string {
	found := make([]string, len(keys))
	for _, line := range strings.Split(text, "\n") {
		for i, k := range keys {
			if !strings.Contains(line, `"`+k+`"`) {
				continue
			}
			var m map[string]any
			if json.Unmarshal([]byte(line), &m) != nil {
				break
			}
			if t, ok := m[k].(string); ok {
				found[i] = strings.Join(strings.Fields(t), " ")
			}
		}
	}
	for _, t := range found {
		if t != "" {
			return t
		}
	}
	return ""
}
