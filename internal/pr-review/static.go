package prreview

import (
	"bufio"
	"bytes"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/a11y"
	"github.com/jakobluthman95/dogumentor/internal/codereview"
	"github.com/jakobluthman95/dogumentor/internal/gitx"
)

// StaticFinding is something Dogumentor's own checks found in the added
// lines, before any agent looks. The agent confirms or dismisses each one.
type StaticFinding struct {
	ID       string `json:"id"`
	Rule     string `json:"rule"`
	Severity string `json:"severity" jsonschema:"problem, warning or info"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Message  string `json:"message"`
	Code     string `json:"code,omitempty"`
}

// AddedLine is one line the change adds, with its line number in the new file.
type AddedLine struct {
	File string
	Line int
	Text string
}

type lineRule struct {
	id, severity, message string
	pattern               *regexp.Regexp
	exts                  []string
	skipTests             bool
}

var lineRules = []lineRule{
	{id: "conflict-marker", severity: "problem", message: "Merge conflict marker left in the file",
		pattern: regexp.MustCompile(`^(<{7}|={7}|>{7})( |$)`)},
	{id: "private-key", severity: "problem", message: "Looks like a private key",
		pattern: regexp.MustCompile(`-----BEGIN ([A-Z]+ )?PRIVATE KEY-----`)},
	{id: "secret", severity: "problem", message: "Looks like a credential (cloud key or access token)",
		pattern: regexp.MustCompile(`AKIA[0-9A-Z]{16}|gh[pousr]_[A-Za-z0-9]{36,}|xox[baprs]-[A-Za-z0-9-]{10,}|sk_live_[0-9A-Za-z]{24,}|AIza[0-9A-Za-z_-]{35}`)},
	{id: "hardcoded-secret", severity: "warning", message: "A secret-looking value is assigned in code; secrets belong in config or the environment",
		pattern: regexp.MustCompile(`(?i)\b(api[_-]?key|secret|passw(or)?d|access[_-]?token|auth[_-]?token)\b["']?\s*[:=]\s*["'][^"'\s]{12,}["']`)},
	{id: "focused-test", severity: "problem", message: "Focused test: the rest of the suite won't run",
		pattern: regexp.MustCompile(`\b(it|describe|test|context)\.only\s*\(|\bf(it|describe)\s*\(`)},
	{id: "debugger", severity: "warning", message: "Debugger statement",
		pattern: regexp.MustCompile(`^\s*debugger\s*;?\s*$`), exts: []string{".js", ".jsx", ".ts", ".tsx", ".vue", ".svelte", ".mjs", ".cjs"}},
	{id: "console", severity: "warning", message: "Console output left in",
		pattern: regexp.MustCompile(`\bconsole\.(log|debug|trace|dir)\s*\(`), exts: []string{".js", ".jsx", ".ts", ".tsx", ".vue", ".svelte", ".mjs", ".cjs"}, skipTests: true},
	{id: "php-dump", severity: "warning", message: "Debug dump left in",
		pattern: regexp.MustCompile(`\b(var_dump|dd|dump|print_r)\s*\(`), exts: []string{".php"}, skipTests: true},
	{id: "type-escape", severity: "info", message: "Type checking is switched off here",
		pattern: regexp.MustCompile(`@ts-ignore|@ts-nocheck|\bas any\b|:\s*any\b`), exts: []string{".ts", ".tsx", ".vue"}},
	{id: "lint-disable", severity: "info", message: "A lint rule is switched off",
		pattern: regexp.MustCompile(`eslint-disable|phpcs:ignore|nolint|noqa`)},
	{id: "todo", severity: "info", message: "New TODO or FIXME",
		pattern: regexp.MustCompile(`\b(TODO|FIXME|HACK|XXX)\b`)},
}

func isTestFile(p string) bool {
	l := strings.ToLower(filepath.ToSlash(p))
	return strings.Contains(l, "/test/") || strings.Contains(l, "/tests/") || strings.Contains(l, "__tests__") ||
		strings.Contains(l, ".test.") || strings.Contains(l, ".spec.") || strings.HasSuffix(l, "_test.go") ||
		strings.HasSuffix(l, "test.php") || strings.Contains(l, "/e2e/") || strings.Contains(l, "-e2e/")
}

var codeExts = map[string]bool{".go": true, ".js": true, ".jsx": true, ".ts": true, ".tsx": true, ".vue": true,
	".svelte": true, ".php": true, ".py": true, ".rb": true, ".java": true, ".kt": true, ".swift": true, ".cs": true}

var lockFiles = map[string]bool{"package-lock.json": true, "pnpm-lock.yaml": true, "yarn.lock": true,
	"composer.lock": true, "go.sum": true, "Gemfile.lock": true, "bun.lockb": true}

// AddedLines parses a unified diff with no context into the lines it adds.
func AddedLines(diff []byte) []AddedLine {
	var out []AddedLine
	file, line := "", 0
	sc := bufio.NewScanner(bytes.NewReader(diff))
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		t := sc.Text()
		switch {
		case strings.HasPrefix(t, "+++ "):
			file = strings.TrimPrefix(strings.TrimPrefix(t, "+++ "), "b/")
			if file == "/dev/null" {
				file = ""
			}
		case strings.HasPrefix(t, "@@ "):
			line = hunkStart(t)
		case strings.HasPrefix(t, "+") && file != "":
			out = append(out, AddedLine{File: file, Line: line, Text: t[1:]})
			line++
		}
	}
	return out
}

func hunkStart(h string) int {
	i := strings.Index(h, "+")
	if i < 0 {
		return 0
	}
	rest := h[i+1:]
	end := strings.IndexAny(rest, ", ")
	if end >= 0 {
		rest = rest[:end]
	}
	n, _ := strconv.Atoi(rest)
	return n
}

// Static runs Dogumentor's own checks on what changed since mergeBase.
func Static(root, mergeBase string, files []codereview.FileChange) []StaticFinding {
	diff, _ := gitx.Git(root, "diff", "-U0", "--no-color", "--no-ext-diff", mergeBase, "--")
	out := CheckLines(AddedLines(diff))
	out = append(out, checkFiles(files)...)
	for _, f := range files {
		if f.Binary || f.Status == "deleted" || !a11y.Checkable(f.Path) {
			continue
		}
		old, now, err := codereview.Versions(root, mergeBase, f)
		if err != nil {
			continue
		}
		for _, a := range a11y.Check(f.Path, old, now) {
			if a.Existing {
				continue
			}
			sev := "warning"
			if a.Impact == "critical" || a.Impact == "serious" {
				sev = "problem"
			}
			out = append(out, StaticFinding{Rule: "a11y/" + a.Rule, Severity: sev, File: f.Path, Line: a.Line,
				Message: a.Message, Code: a.Element})
		}
	}
	rank := map[string]int{"problem": 0, "warning": 1, "info": 2}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if rank[a.Severity] != rank[b.Severity] {
			return rank[a.Severity] < rank[b.Severity]
		}
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Line < b.Line
	})
	for i := range out {
		out[i].ID = "S" + strconv.Itoa(i+1)
	}
	return out
}

// CheckLines runs the line rules over added lines. Each rule reports at
// most five places per file, so a pattern repeated everywhere stays one
// readable group.
func CheckLines(lines []AddedLine) []StaticFinding {
	var out []StaticFinding
	count := map[string]int{}
	for _, l := range lines {
		ext := strings.ToLower(filepath.Ext(l.File))
		base := filepath.Base(l.File)
		if lockFiles[base] || strings.HasSuffix(base, ".min.js") || strings.HasSuffix(base, ".snap") {
			continue
		}
		for _, r := range lineRules {
			if len(r.exts) > 0 && !contains(r.exts, ext) {
				continue
			}
			if r.skipTests && isTestFile(l.File) {
				continue
			}
			if r.id == "todo" && (ext == ".md" || ext == ".txt") {
				continue
			}
			if !r.pattern.MatchString(l.Text) {
				continue
			}
			k := r.id + "\x00" + l.File
			count[k]++
			if count[k] > 5 {
				continue
			}
			code := strings.TrimSpace(l.Text)
			if r.id == "secret" || r.id == "private-key" || r.id == "hardcoded-secret" {
				code = redact(code)
			}
			out = append(out, StaticFinding{Rule: r.id, Severity: r.severity, File: l.File, Line: l.Line, Message: r.message, Code: code})
		}
	}
	return out
}

func redact(s string) string {
	if len(s) <= 12 {
		return strings.Repeat("•", len(s))
	}
	return s[:8] + "…(hidden)"
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func checkFiles(files []codereview.FileChange) []StaticFinding {
	var out []StaticFinding
	code, tests := 0, 0
	manifests, locks := map[string]string{}, map[string]bool{}
	for _, f := range files {
		base := filepath.Base(f.Path)
		dir := filepath.Dir(f.Path)
		if f.Status != "deleted" && (base == ".env" || strings.HasPrefix(base, ".env.")) &&
			!strings.Contains(base, "example") && !strings.Contains(base, "sample") && !strings.Contains(base, "template") {
			out = append(out, StaticFinding{Rule: "env-file", Severity: "problem", File: f.Path,
				Message: "An environment file is part of the change; these usually hold secrets and are kept out of git"})
		}
		if !lockFiles[base] && f.Additions > 600 {
			out = append(out, StaticFinding{Rule: "large-file", Severity: "info", File: f.Path,
				Message: fmt.Sprintf("%d lines added to one file; consider whether it can be split or reviewed in parts", f.Additions)})
		}
		switch {
		case base == "package.json" || base == "composer.json" || base == "go.mod":
			manifests[dir] = f.Path
		case lockFiles[base]:
			locks[dir] = true
		}
		if f.Status == "deleted" {
			continue
		}
		if isTestFile(f.Path) {
			tests++
		} else if codeExts[strings.ToLower(filepath.Ext(f.Path))] {
			code++
		}
	}
	for dir, manifest := range manifests {
		if !locks[dir] && !locks["."] {
			out = append(out, StaticFinding{Rule: "lockfile", Severity: "info", File: manifest,
				Message: "A dependency manifest changed but no lock file did; if dependencies changed, the lock file should too"})
		}
	}
	if code > 0 && tests == 0 {
		out = append(out, StaticFinding{Rule: "no-tests", Severity: "info",
			Message: fmt.Sprintf("%d code files changed and no test files did", code)})
	}
	return out
}
