package preview

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/setup"
)

// PreviewCase is a named starting state for a component's preview: the
// route the app is on and the props the component gets.
type PreviewCase struct {
	Name  string         `json:"name"`
	Route string         `json:"route,omitempty"`
	Props map[string]any `json:"props,omitempty"`
	// Fill stretches the component to the frame's height, as a full-height
	// parent does in the app.
	Fill bool `json:"fill,omitempty"`
	// Steps run after the component starts, so the preview and its
	// accessibility check show the state they reach, such as another tab.
	Steps []PreviewStep `json:"steps,omitempty"`
}

// PreviewStep is one recorded click in a case.
type PreviewStep struct {
	Action string     `json:"action"`
	Label  string     `json:"label"`
	Target StepTarget `json:"target"`
}

// StepTarget finds a step's element again: its tag and accessible name,
// the source line it came from, and which of the matches it was.
type StepTarget struct {
	Tag  string `json:"tag"`
	Name string `json:"name"`
	Src  string `json:"src,omitempty"`
	Nth  int    `json:"nth"`
}

func casesFile(root, path string) string {
	return filepath.Join(setup.ConfigDir(), "previews", "cases", key(root, filepath.ToSlash(filepath.Clean(path)))+".json")
}

// LoadCases returns the saved cases of a file, or one empty default case.
func LoadCases(root, path string) []PreviewCase {
	var out []PreviewCase
	if b, err := os.ReadFile(casesFile(root, path)); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	if len(out) == 0 {
		out = []PreviewCase{{Name: "default"}}
	}
	return out
}

// SaveCases stores a file's cases. Names must be unique and routes start
// with a slash.
func SaveCases(root, path string, cases []PreviewCase) error {
	seen := map[string]bool{}
	for i := range cases {
		c := &cases[i]
		c.Name = strings.TrimSpace(c.Name)
		c.Route = strings.TrimSpace(c.Route)
		if c.Name == "" {
			return errors.New("every case needs a name")
		}
		if seen[c.Name] {
			return errors.New("two cases are called " + c.Name)
		}
		seen[c.Name] = true
		if c.Route != "" && !strings.HasPrefix(c.Route, "/") {
			return errors.New("the route of " + c.Name + " must start with /")
		}
	}
	b, err := json.MarshalIndent(cases, "", "  ")
	if err != nil {
		return err
	}
	f := casesFile(root, path)
	if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
		return err
	}
	tmp := f + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, f)
}

// CasesKey is what a component's cases are saved under: the file, and the
// export when it isn't the default one.
func CasesKey(path, export string) string {
	if export == "" || export == "default" {
		return path
	}
	return path + "#" + export
}
