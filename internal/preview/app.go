package preview

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// App is the Vite (or Nuxt) app a changed file is previewed in.
type App struct {
	Dir        string `json:"dir"`
	Kind       string `json:"kind"`
	ConfigFile string `json:"configFile"`
	Framework  string `json:"framework"`
}

// ErrNoApp is returned for a file that no Vite or Nuxt app in the repo
// builds, so there's nothing to render it with.
var ErrNoApp = errors.New("no Vite or Nuxt app in this repo builds this file")

var nuxtConfigs = []string{"nuxt.config.ts", "nuxt.config.js", "nuxt.config.mjs", "nuxt.config.mts"}
var viteConfigs = []string{"vite.config.ts", "vite.config.js", "vite.config.mjs", "vite.config.mts", "vite.config.cjs", "vite.config.cts"}

func appAt(dir string) (App, bool) {
	for _, n := range nuxtConfigs {
		if fileExists(filepath.Join(dir, n)) {
			return App{Dir: dir, Kind: "nuxt", ConfigFile: filepath.Join(dir, n)}, true
		}
	}
	for _, n := range viteConfigs {
		if fileExists(filepath.Join(dir, n)) {
			return App{Dir: dir, Kind: "vite", ConfigFile: filepath.Join(dir, n)}, true
		}
	}
	return App{}, false
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// FrameworkOf says which framework renders a file, or why none can.
func FrameworkOf(path string, deps map[string]bool) (string, string) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".vue":
		return "vue", ""
	case ".svelte":
		return "", "Svelte components can't be previewed yet"
	case ".jsx", ".tsx":
		switch {
		case deps["preact"]:
			return "", "Preact components can't be previewed yet"
		case deps["solid-js"]:
			return "", "Solid components can't be previewed yet"
		case deps["react-dom"]:
			return "react", ""
		}
		return "", "only React is supported for JSX files"
	}
	return "", "only Vue and React components can be previewed"
}

// DetectApp finds the app that builds a file: the nearest folder above it
// with a Nuxt or Vite config, or, for a file in a shared package without
// one, an app in the repo that depends on that package.
func DetectApp(root, file string) (App, error) {
	root = filepath.Clean(root)
	abs := filepath.Join(root, filepath.FromSlash(file))
	app, ok := App{}, false
	for dir := filepath.Dir(abs); ; dir = filepath.Dir(dir) {
		if a, found := appAt(dir); found {
			app, ok = a, true
			break
		}
		if dir == root || !strings.HasPrefix(dir, root) || dir == filepath.Dir(dir) {
			break
		}
	}
	if !ok {
		pkg := packageName(root, filepath.Dir(abs))
		if pkg == "" {
			return App{}, ErrNoApp
		}
		for _, a := range findApps(root) {
			if dependencies(a.Dir, a.Dir)[pkg] {
				app, ok = a, true
				break
			}
		}
		if !ok {
			return App{}, ErrNoApp
		}
	}
	fw, why := FrameworkOf(file, dependencies(app.Dir, root))
	if fw == "" {
		return App{}, errors.New(why)
	}
	app.Framework = fw
	return app, nil
}

// packageName is the name in the nearest package.json from dir up to root.
func packageName(root, dir string) string {
	for ; strings.HasPrefix(dir, root); dir = filepath.Dir(dir) {
		var p struct {
			Name string `json:"name"`
		}
		if b, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil && json.Unmarshal(b, &p) == nil {
			return p.Name
		}
		if dir == root || dir == filepath.Dir(dir) {
			break
		}
	}
	return ""
}

// dependencies lists the packages in package.json from dir up to root.
func dependencies(dir, root string) map[string]bool {
	out := map[string]bool{}
	for {
		var p struct {
			Dependencies    map[string]string `json:"dependencies"`
			DevDependencies map[string]string `json:"devDependencies"`
			Peer            map[string]string `json:"peerDependencies"`
		}
		if b, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil && json.Unmarshal(b, &p) == nil {
			for _, m := range []map[string]string{p.Dependencies, p.DevDependencies, p.Peer} {
				for k := range m {
					out[k] = true
				}
			}
		}
		if dir == root || !strings.HasPrefix(dir, root) || dir == filepath.Dir(dir) {
			return out
		}
		dir = filepath.Dir(dir)
	}
}

var skipDirs = map[string]bool{"node_modules": true, ".git": true, ".nuxt": true, ".output": true, "dist": true, "build": true, ".next": true, ".svelte-kit": true}

// findApps lists the Nuxt and Vite apps up to four folders below root.
func findApps(root string) []App {
	var out []App
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if skipDirs[d.Name()] || strings.Count(strings.TrimPrefix(p, root), string(filepath.Separator)) > 4 {
			return filepath.SkipDir
		}
		if a, ok := appAt(p); ok {
			out = append(out, a)
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Dir < out[j].Dir })
	return out
}

var cssEntry = regexp.MustCompile(`@tailwind\s+(base|utilities)|@import\s+["']tailwindcss`)

// FindGlobalCSS finds an app's main stylesheet: the file with the Tailwind
// directives. It's a fallback for apps whose entry imports none.
func FindGlobalCSS(dir string) string {
	var found string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || found != "" {
			return filepath.SkipDir
		}
		if d.IsDir() {
			if skipDirs[d.Name()] || strings.Count(strings.TrimPrefix(p, dir), string(filepath.Separator)) > 4 {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(p, ".css") {
			if b, err := os.ReadFile(p); err == nil && cssEntry.Match(b) {
				found = p
			}
		}
		return nil
	})
	return found
}

// Export is a component a file exports: its export name and the name shown.
type Export struct {
	Name  string
	Label string
}

var (
	jsxDefaultNamed = regexp.MustCompile(`(?m)^export\s+default\s+(?:async\s+)?(?:function|class)\s+([A-Z]\w*)`)
	jsxDefaultRef   = regexp.MustCompile(`(?m)^export\s+default\s+(?:memo\(|forwardRef\()?([A-Z]\w*)\)?\s*;?\s*$`)
	jsxDefaultAny   = regexp.MustCompile(`(?m)^export\s+default\b`)
	jsxNamed        = regexp.MustCompile(`(?m)^export\s+(?:async\s+)?(?:function\*?|class|const|let|var)\s+([A-Z]\w*)`)
	jsxList         = regexp.MustCompile(`(?m)^export\s*\{([^}]*)\}`)
)

// Exports lists the components a file exports, the one named like the
// file first. Vue and Svelte files have one, their default export.
func Exports(path, src, framework string) []Export {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if framework != "react" {
		return []Export{{Name: "default", Label: base}}
	}
	var out []Export
	seen := map[string]bool{}
	add := func(name, label string) {
		if name != "default" && strings.ToUpper(name) == name {
			return
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, Export{Name: name, Label: label})
		}
	}
	if m := jsxDefaultNamed.FindStringSubmatch(src); m != nil {
		add("default", m[1])
	} else if m := jsxDefaultRef.FindStringSubmatch(src); m != nil {
		add("default", m[1])
	} else if jsxDefaultAny.MatchString(src) {
		add("default", base)
	}
	for _, m := range jsxNamed.FindAllStringSubmatch(src, -1) {
		add(m[1], m[1])
	}
	for _, m := range jsxList.FindAllStringSubmatch(src, -1) {
		for _, part := range strings.Split(m[1], ",") {
			f := strings.Fields(strings.TrimPrefix(strings.TrimSpace(part), "type "))
			if len(f) == 0 || strings.TrimSpace(part) != strings.TrimPrefix(strings.TrimSpace(part), "type ") {
				continue
			}
			name := f[len(f)-1]
			if name == "default" {
				add("default", f[0])
			} else if name[0] >= 'A' && name[0] <= 'Z' {
				add(name, name)
			}
		}
	}
	want := strings.ToLower(strings.NewReplacer("-", "", "_", "", ".", "").Replace(base))
	for i, e := range out {
		if strings.ToLower(e.Label) == want && i > 0 {
			out = append([]Export{e}, append(out[:i:i], out[i+1:]...)...)
			break
		}
	}
	return out
}
