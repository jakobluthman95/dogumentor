package board

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jakobluthman95/dogumentor/internal/docs"
)

func elements(t *testing.T, b string) []map[string]any {
	t.Helper()
	s, err := parse([]byte(b))
	if err != nil {
		t.Fatal(err)
	}
	return s.Elements
}

func edit(t *testing.T, fn func(map[string]map[string]any)) string {
	t.Helper()
	var s map[string]any
	if err := json.Unmarshal([]byte(sample), &s); err != nil {
		t.Fatal(err)
	}
	m := map[string]map[string]any{}
	for _, e := range s["elements"].([]any) {
		el := e.(map[string]any)
		m[el["id"].(string)] = el
	}
	fn(m)
	b, _ := json.Marshal(s)
	return string(b)
}

func TestChangedSinceIgnoresRemeasuring(t *testing.T) {
	cur := edit(t, func(m map[string]map[string]any) {
		m["t"]["width"], m["t"]["height"], m["t"]["x"], m["t"]["y"] = 92.5, 24.3, 4.0, 13.0
		m["a"]["version"], m["a"]["versionNonce"], m["a"]["updated"] = 7.0, 123.0, 99.0
		m["a"]["boundElements"] = []any{map[string]any{"type": "text", "id": "t"}}
	})
	if got := changedSince(elements(t, sample), elements(t, cur)); len(got) != 0 {
		t.Fatalf("changed = %v, want nothing: only sizes the app measures and version counters differ", got)
	}
}

func TestChangedSinceRealEdits(t *testing.T) {
	cur := edit(t, func(m map[string]map[string]any) {
		m["t"]["text"], m["t"]["originalText"] = "Sign in", "Sign in"
		m["b"]["x"] = 250.0
		m["r"]["isDeleted"] = true
	})
	cur = strings.Replace(cur, `"elements":[`, `"elements":[{"id":"new","type":"diamond","x":0,"y":0,"width":5,"height":5},`, 1)
	got := changedSince(elements(t, sample), elements(t, cur))
	for _, id := range []string{"t", "a", "b", "r", "new"} {
		if !got[id] {
			t.Errorf("%s not marked changed (got %v)", id, got)
		}
	}
	if got["img"] {
		t.Errorf("img marked changed")
	}
}

func TestConflicts(t *testing.T) {
	cur := edit(t, func(m map[string]map[string]any) {
		m["b"]["x"] = 250.0
		m["img"]["isDeleted"] = true
	})
	els := elements(t, cur)
	changed := changedSince(elements(t, sample), els)
	cases := []struct {
		name string
		ops  []Op
		want string
	}{
		{"update elsewhere", []Op{{Op: "update", IDs: []string{"a"}, Set: map[string]any{"text": "x"}}}, ""},
		{"update the moved one", []Op{{Op: "update", IDs: []string{"a", "b"}, Set: map[string]any{"x": 1}}}, "b"},
		{"delete the moved one", []Op{{Op: "delete", IDs: []string{"b"}}}, "b"},
		{"arrow to a moved shape", []Op{{Op: "add", Elements: []map[string]any{{"type": "arrow", "start": map[string]any{"id": "a"}, "end": map[string]any{"id": "b"}}}}}, ""},
		{"arrow to a deleted shape", []Op{{Op: "add", Elements: []map[string]any{{"type": "arrow", "start": map[string]any{"id": "img"}}}}}, "img"},
		{"replace everything", []Op{{Op: "replace_all", Mermaid: "flowchart LR\nA-->B"}}, "b,img"},
	}
	for _, c := range cases {
		if got := strings.Join(conflicts(c.ops, changed, els), ","); got != c.want {
			t.Errorf("%s: conflicts = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestCheckBase(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	base := docs.HashBytes([]byte(sample))
	saveBase(base, []byte(sample))
	ops := []Op{{Op: "update", IDs: []string{"a"}, Set: map[string]any{"backgroundColor": "#fff"}}}

	if note, err := checkBase("x.excalidraw", base, []byte(sample), ops); err != nil || note != "" {
		t.Fatalf("unchanged: note %q, err %v", note, err)
	}
	remeasured := edit(t, func(m map[string]map[string]any) { m["t"]["width"] = 99.0 })
	if note, err := checkBase("x.excalidraw", base, []byte(remeasured), ops); err != nil || note != "" {
		t.Fatalf("remeasured: note %q, err %v", note, err)
	}
	moved := edit(t, func(m map[string]map[string]any) { m["b"]["x"] = 300.0 })
	note, err := checkBase("x.excalidraw", base, []byte(moved), ops)
	if err != nil || !strings.Contains(note, "(b)") {
		t.Fatalf("edit elsewhere: note %q, err %v", note, err)
	}
	if _, err := checkBase("x.excalidraw", base, []byte(moved), []Op{{Op: "delete", IDs: []string{"b"}}}); err == nil || !strings.Contains(err.Error(), "(b)") {
		t.Fatalf("edit on the same element: err %v", err)
	}
	if _, err := checkBase("x.excalidraw", strings.Repeat("0", 64), []byte(moved), ops); err == nil {
		t.Fatal("unknown base: want an error")
	}
	if _, err := checkBase("x.excalidraw", "", []byte(sample), ops); err == nil {
		t.Fatal("missing base_hash: want an error")
	}
}
