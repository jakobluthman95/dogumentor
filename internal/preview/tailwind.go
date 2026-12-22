package preview

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Styles describes where a file's CSS comes from in its project.
type Styles struct {
	ConfigDir string // the folder with the Tailwind config (or package.json for v4)
	Config    string
	GlobalCSS string
	CLI       string // the Tailwind CLI script inside the project's node_modules
	Compiler  string // @tailwindcss/node, used for Tailwind 4 when there is no CLI
	Oxide     string // @tailwindcss/oxide, the scanner that goes with Compiler
	Major     int
	Version   string
}

var configNames = []string{"tailwind.config.ts", "tailwind.config.js", "tailwind.config.cjs", "tailwind.config.mjs", "tailwind.config.mts", "tailwind.config.cts"}

// FindStyles walks up from the changed file (or from app, the folder
// whose styles apply, for shared packages) to the repo root and finds the
// Tailwind setup that applies to it.
func FindStyles(root, file, app, globalCSS string) (*Styles, error) {
	root = filepath.Clean(root)
	dir := filepath.Dir(filepath.Join(root, file))
	if app != "" {
		if abs, ok := inside(root, app); ok {
			dir = abs
		}
	}
	for {
		st := &Styles{ConfigDir: dir}
		for _, n := range configNames {
			if _, err := os.Stat(filepath.Join(dir, n)); err == nil {
				st.Config = filepath.Join(dir, n)
				break
			}
		}
		pkg, version := findPackage(dir, root, "tailwindcss")
		if st.Config != "" || (pkg != "" && hasPackageJSON(dir) && major(version) >= 4) {
			if pkg == "" {
				return nil, fmt.Errorf("found %s but no tailwindcss in node_modules; install the project's dependencies first", filepath.Base(st.Config))
			}
			st.Version, st.Major = version, major(version)
			if st.Major >= 4 {
				if cli, _ := findPackage(dir, root, "@tailwindcss/cli"); cli != "" {
					st.CLI = filepath.Join(cli, "dist", "index.mjs")
				} else if st.Compiler, st.Oxide = findCompiler(dir, root); st.Compiler == "" {
					return nil, errors.New("this project uses Tailwind 4 without @tailwindcss/cli, @tailwindcss/vite or @tailwindcss/postcss installed, so previews can't build its styles")
				}
			} else {
				st.CLI = filepath.Join(pkg, "lib", "cli.js")
			}
			if globalCSS != "" {
				if abs, ok := inside(root, globalCSS); ok {
					st.GlobalCSS = abs
				}
			}
			if st.GlobalCSS == "" {
				st.GlobalCSS = findGlobalCSS(dir)
			}
			return st, nil
		}
		if dir == root || len(dir) <= len(root) {
			return nil, nil
		}
		dir = filepath.Dir(dir)
	}
}

func findCompiler(dir, root string) (string, string) {
	for _, from := range []string{"", "@tailwindcss/vite", "@tailwindcss/postcss"} {
		base := dir
		if from != "" {
			p, _ := findPackage(dir, root, from)
			if p == "" {
				continue
			}
			base = p
		}
		node, _ := findPackage(base, root, "@tailwindcss/node")
		oxide, _ := findPackage(base, root, "@tailwindcss/oxide")
		if node != "" && oxide != "" {
			return node, oxide
		}
	}
	return "", ""
}

func hasPackageJSON(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "package.json"))
	return err == nil
}

func findPackage(dir, root, name string) (string, string) {
	for d := dir; ; d = filepath.Dir(d) {
		p := filepath.Join(d, "node_modules", filepath.FromSlash(name))
		if b, err := os.ReadFile(filepath.Join(p, "package.json")); err == nil {
			var meta struct {
				Version string `json:"version"`
			}
			_ = json.Unmarshal(b, &meta)
			if real, err := filepath.EvalSymlinks(p); err == nil {
				p = real
			}
			return p, meta.Version
		}
		if d == root || len(d) <= len(root) || d == filepath.Dir(d) {
			return "", ""
		}
	}
}

func major(v string) int {
	n := 0
	for _, c := range v {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}

var tailwindEntry = regexp.MustCompile(`@tailwind\s+(base|utilities)|@import\s+["']tailwindcss`)

func findGlobalCSS(dir string) string {
	skip := map[string]bool{"node_modules": true, ".nuxt": true, ".output": true, "dist": true, "build": true, ".git": true, ".next": true}
	var found string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || found != "" {
			return filepath.SkipDir
		}
		if d.IsDir() {
			if skip[d.Name()] || strings.Count(strings.TrimPrefix(p, dir), string(filepath.Separator)) > 4 {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(p, ".css") {
			if b, err := os.ReadFile(p); err == nil && tailwindEntry.Match(b) {
				found = p
			}
		}
		return nil
	})
	return found
}

// BuildCSS runs the project's own Tailwind over the given pages and
// returns the CSS, with local fonts and images inlined.
func BuildCSS(ctx context.Context, root string, st *Styles, pages []string) (string, error) {
	node, err := exec.LookPath("node")
	if err != nil {
		return "", errors.New("node isn't on PATH, and the project's Tailwind needs it")
	}
	input := ""
	if st.GlobalCSS != "" {
		b, _ := os.ReadFile(st.GlobalCSS)
		input = string(b)
	}
	cfg := ""
	if st.Config != "" {
		b, _ := os.ReadFile(st.Config)
		cfg = string(b)
	}
	sum := sha256.Sum256([]byte(st.Version + "\x00" + st.CLI + st.Compiler + "\x00" + cfg + "\x00" + input + "\x00" + strings.Join(pages, "\x00")))
	cacheFile := filepath.Join(dir(), "css", hex.EncodeToString(sum[:12])+".css")
	if b, err := os.ReadFile(cacheFile); err == nil {
		return string(b), nil
	}

	work, err := os.MkdirTemp("", "dgm-preview-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)
	for i, p := range pages {
		if err := os.WriteFile(filepath.Join(work, fmt.Sprintf("page%d.html", i)), []byte(p), 0o600); err != nil {
			return "", err
		}
	}
	out := filepath.Join(work, "out.css")
	var args []string
	cwd := st.ConfigDir
	if st.Major >= 4 {
		entry := filepath.Join(work, "input.css")
		var in strings.Builder
		if st.GlobalCSS != "" {
			fmt.Fprintf(&in, "@import %q;\n", st.GlobalCSS)
		} else {
			pkg, _ := findPackage(st.ConfigDir, root, "tailwindcss")
			fmt.Fprintf(&in, "@import %q;\n", filepath.Join(pkg, "index.css"))
		}
		fmt.Fprintf(&in, "@source %q;\n", filepath.Join(work, "*.html"))
		if err := os.WriteFile(entry, []byte(in.String()), 0o600); err != nil {
			return "", err
		}
		args = []string{st.CLI, "-i", entry, "-o", out}
		if st.CLI == "" {
			script := filepath.Join(work, "build.mjs")
			if err := os.WriteFile(script, []byte(compileScript), 0o600); err != nil {
				return "", err
			}
			base := work
			if st.GlobalCSS != "" {
				base = filepath.Dir(st.GlobalCSS)
			}
			args = []string{script, filepath.Join(st.Compiler, "dist", "index.mjs"), st.Oxide, entry, base, work, out}
		}
		cwd = work
	} else {
		entry := st.GlobalCSS
		if entry == "" {
			entry = filepath.Join(work, "input.css")
			if err := os.WriteFile(entry, []byte("@tailwind base;\n@tailwind components;\n@tailwind utilities;\n"), 0o600); err != nil {
				return "", err
			}
		}
		args = []string{st.CLI, "-i", entry, "-o", out, "--content", filepath.Join(work, "*.html")}
		if st.Config != "" {
			args = append(args, "-c", st.Config)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, args...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), "NODE_ENV=development", "BROWSERSLIST_IGNORE_OLD_DATA=1")
	if msg, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("the project's Tailwind failed: %v: %s", err, lastLines(string(msg), 6))
	}
	b, err := os.ReadFile(out)
	if err != nil {
		return "", err
	}
	base := st.ConfigDir
	if st.GlobalCSS != "" {
		base = filepath.Dir(st.GlobalCSS)
	}
	css := InlineURLs(preferWoff2(string(b)), base, filepath.Join(st.ConfigDir, "public"), root)
	_ = os.MkdirAll(filepath.Dir(cacheFile), 0o700)
	_ = os.WriteFile(cacheFile, []byte(css), 0o600)
	return css, nil
}

const compileScript = `import { readFileSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { pathToFileURL } from "node:url";
const [compilerFile, oxideDir, entry, base, work, out] = process.argv.slice(2);
const { compile } = await import(pathToFileURL(compilerFile).href);
const { Scanner } = createRequire(import.meta.url)(oxideDir);
const compiler = await compile(readFileSync(entry, "utf8"), { base, from: entry, onDependency() {}, shouldRewriteUrls: true });
const root = compiler.root === "none" ? [] : [{ base: work, pattern: "*.html", negated: false }];
const scanner = new Scanner({ sources: root.concat(compiler.sources) });
writeFileSync(out, compiler.build(scanner.scan()));
`

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

var fontSrcRe = regexp.MustCompile(`(?s)src\s*:\s*([^;}]+)`)

// preferWoff2 keeps only the woff2 files in a font's src list when it has
// any: every browser the app runs in reads them, and the rest is weight.
func preferWoff2(css string) string {
	return fontSrcRe.ReplaceAllStringFunc(css, func(m string) string {
		decl := fontSrcRe.FindStringSubmatch(m)[1]
		if !strings.Contains(decl, ".woff2") {
			return m
		}
		var keep []string
		for _, part := range strings.Split(decl, ",") {
			if strings.Contains(part, ".woff2") || strings.Contains(part, "local(") {
				keep = append(keep, strings.TrimSpace(part))
			}
		}
		return "src: " + strings.Join(keep, ", ")
	})
}

var urlRe = regexp.MustCompile(`url\(\s*(['"]?)([^'")]+)(['"]?)\s*\)`)

const maxInline = 2 << 20

// InlineURLs replaces url() references to files inside root with data
// URIs, since the preview has no network. Anything else is left as is.
func InlineURLs(css, base, public, root string) string {
	total := 0
	return urlRe.ReplaceAllStringFunc(css, func(m string) string {
		parts := urlRe.FindStringSubmatch(m)
		ref := parts[2]
		if strings.HasPrefix(ref, "data:") || strings.Contains(ref, "://") || strings.HasPrefix(ref, "#") {
			return m
		}
		ref = strings.SplitN(strings.SplitN(ref, "?", 2)[0], "#", 2)[0]
		abs := filepath.Join(base, ref)
		if strings.HasPrefix(ref, "/") {
			abs = filepath.Join(public, ref)
		}
		rel, err := filepath.Rel(root, abs)
		if err != nil || strings.HasPrefix(rel, "..") {
			return m
		}
		b, err := os.ReadFile(abs)
		if err != nil || len(b) > maxInline || total+len(b) > 4*maxInline {
			return m
		}
		total += len(b)
		typ := mime.TypeByExtension(filepath.Ext(abs))
		switch filepath.Ext(abs) {
		case ".woff2":
			typ = "font/woff2"
		case ".woff":
			typ = "font/woff"
		case ".ttf":
			typ = "font/ttf"
		case ".otf":
			typ = "font/otf"
		case ".svg":
			typ = "image/svg+xml"
		}
		if typ == "" {
			typ = "application/octet-stream"
		}
		return "url(data:" + typ + ";base64," + base64.StdEncoding.EncodeToString(b) + ")"
	})
}
