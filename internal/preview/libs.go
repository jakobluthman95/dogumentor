package preview

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// FlagLib marks an element from a package whose cited code doesn't back up
// what the preview shows.
const FlagLib = "lib"

const maxLibSpan = 20000

// Lib is an element a package draws in its built code. The agent cites
// where in the installed package the element is created, and Dogumentor
// checks the claim against that code, which it can read but not run.
type Lib struct {
	ID      string `json:"id" jsonschema:"what pv-lib on the element in the markup refers to"`
	Package string `json:"package" jsonschema:"the package name, such as @scope/name"`
	// File is the package file that creates the element, repo-relative and
	// inside node_modules/<package>/.
	File string `json:"file,omitempty"`
	// Line and EndLine (1-based), or At and Until (byte offsets, for
	// minified code), give the stretch of code that creates the element.
	Line    int      `json:"line,omitempty"`
	EndLine int      `json:"endLine,omitempty"`
	At      int      `json:"at,omitempty"`
	Until   int      `json:"until,omitempty"`
	Tag     string   `json:"tag" jsonschema:"the element the code creates, such as button"`
	Attrs   []string `json:"attrs,omitempty" jsonschema:"the role, aria-* and data-* attributes the code always sets on it"`
	// Optional are attributes the code sets only in some states (open,
	// disabled, with a value), so the element may leave them out.
	Optional []string `json:"optional,omitempty" jsonschema:"attributes the code sets only in some states; the element may leave them out"`
}

// LibView is what the dialog shows about an element from a package.
type LibView struct {
	ID      string `json:"id"`
	Package string `json:"package"`
	File    string `json:"file"`
	Tag     string `json:"tag"`
	Checked bool   `json:"checked"`
}

var (
	elementCall = regexp.MustCompile(`\b_?(?:h|createElementVNode|createElementBlock|createBaseVNode|createVNode|createElement|jsxs?|jsxDEV|element|svg_element)\(\s*["'\x60]([a-z][a-z0-9-]*)["'\x60]`)
	attrKey     = regexp.MustCompile(`(?:^|[^\w$-])["']?((?:aria|data)-[a-z][a-z0-9-]*|role)["']?\s*[:,=]`)
)

func libSpan(root string, l Lib) (string, error) {
	abs, ok := inside(root, l.File)
	if !ok {
		return "", fmt.Errorf("%s is outside the repo", l.File)
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		return "", fmt.Errorf("%s can't be read: %v", l.File, err)
	}
	s := string(b)
	from, to := 0, len(s)
	switch {
	case l.Line > 0:
		lines := strings.SplitAfter(s, "\n")
		end := l.EndLine
		if end < l.Line {
			end = l.Line
		}
		if l.Line > len(lines) {
			return "", fmt.Errorf("%s has %d lines, not %d", l.File, len(lines), l.Line)
		}
		if end > len(lines) {
			end = len(lines)
		}
		for i := 0; i < l.Line-1; i++ {
			from += len(lines[i])
		}
		to = from
		for i := l.Line - 1; i < end; i++ {
			to += len(lines[i])
		}
	case l.Until > l.At:
		if l.At < 0 || l.Until > len(s) {
			return "", fmt.Errorf("%s is %d bytes, so %d–%d is outside it", l.File, len(s), l.At, l.Until)
		}
		from, to = l.At, l.Until
	default:
		return "", fmt.Errorf("say where in %s the element is created: line and endLine, or at and until (byte offsets)", l.File)
	}
	if to-from > maxLibSpan {
		return "", fmt.Errorf("the cited code is %d bytes; cite only where the element is created (at most %d)", to-from, maxLibSpan)
	}
	return s[from:to], nil
}

// inPackage reports whether a repo-relative file belongs to the package,
// also through pnpm's store (node_modules/.pnpm/…/node_modules/<pkg>/).
func inPackage(file, pkg string) bool {
	f := "/" + filepath.ToSlash(filepath.Clean(file))
	return pkg != "" && strings.Contains(f, "/node_modules/"+pkg+"/")
}

// installed reports whether the package is installed for the changed file:
// in a node_modules folder from its folder up to the repo root.
func installed(root, path, pkg string) bool {
	dir := filepath.Dir(filepath.Join(root, path))
	for {
		if _, err := os.Stat(filepath.Join(dir, "node_modules", pkg, "package.json")); err == nil {
			return true
		}
		if filepath.Clean(dir) == filepath.Clean(root) || dir == filepath.Dir(dir) {
			return false
		}
		dir = filepath.Dir(dir)
	}
}

// usesPackage reports whether the changed file (or one of the target's
// sources) imports the package, or the project lists it as a dependency,
// for packages that register components by themselves.
func usesPackage(root, path, pkg string, texts ...string) bool {
	imp := regexp.MustCompile(`(?:from\s*|import\s*\(?\s*|require\s*\(\s*)["']` + regexp.QuoteMeta(pkg) + `(?:/[^"']*)?["']`)
	for _, t := range texts {
		if imp.MatchString(t) {
			return true
		}
	}
	dir := filepath.Dir(filepath.Join(root, path))
	for {
		if b, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
			var p map[string]json.RawMessage
			if json.Unmarshal(b, &p) == nil {
				for _, k := range []string{"dependencies", "devDependencies", "peerDependencies", "optionalDependencies"} {
					var deps map[string]any
					if json.Unmarshal(p[k], &deps) == nil {
						if _, ok := deps[pkg]; ok {
							return true
						}
					}
				}
			}
		}
		if filepath.Clean(dir) == filepath.Clean(root) || dir == filepath.Dir(dir) {
			return false
		}
		dir = filepath.Dir(dir)
	}
}

func literal(code, s string) bool {
	return regexp.MustCompile(`["'\x60]` + regexp.QuoteMeta(s) + `["'\x60]`).MatchString(code)
}

func setsAttr(code, name string) bool {
	return regexp.MustCompile(`(?:^|[^\w$-])["']?` + regexp.QuoteMeta(name) + `["']?\s*[:,=]`).MatchString(code)
}

// checkLibs checks the elements the markup says come from packages
// against the code the agent cited in the installed package, both ways:
// the cited code creates what the preview shows, and the preview leaves
// out nothing that code sets.
func checkLibs(root string, d *Document, t Target, version string, markup []Tag, srcs *sources, texts []string) ([]Flag, map[string]bool) {
	byID := map[string]Lib{}
	for _, l := range t.Libs {
		byID[l.ID] = l
	}
	used := map[string]bool{}
	bad := map[string]bool{}
	var flags []Flag
	cur := ""
	add := func(msg string, args ...any) {
		flags = append(flags, Flag{t.Name, version, 0, FlagLib, fmt.Sprintf(msg, args...)})
		if cur != "" {
			bad[cur] = true
		}
	}
	for _, m := range markup {
		a, ok := m.Attr("pv-lib")
		if !ok {
			continue
		}
		id := strings.TrimSpace(a.Value)
		cur = id
		l, ok := byID[id]
		if !ok {
			add("<%s> says pv-lib=%q, but the target's libs have no %q", m.Name, id, id)
			continue
		}
		used[id] = true
		if !strings.EqualFold(m.Name, l.Tag) {
			add("<%s> (pv-lib %q) should be <%s>, the element %s creates", m.Name, id, l.Tag, l.Package)
		}
		for _, attr := range l.Attrs {
			if _, ok := m.Attr(attr); !ok {
				add("<%s> (pv-lib %q) leaves out %s, which %s sets", m.Name, id, attr, l.Package)
			}
		}
		if ufile, uline := pvRef(m, "pv-use"); uline > 0 {
			var use Tag
			for _, s := range srcs.tagsOf(ufile) {
				if s.Line == uline && IsComponent(s.Name) {
					use = s
					break
				}
			}
			if use.Name == "" {
				add("<%s> (pv-lib %q) says it's used on line %d, but no component starts there", m.Name, id, uline)
			} else {
				flags = append(flags, passedOn(t.Name, version, uline, m, withoutProps(use, srcs.text(ufile)))...)
			}
		}
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		l := byID[id]
		cur = id
		if !used[id] {
			add("lib %q isn't used: put pv-lib=%q on the element it is", id, id)
			continue
		}
		if !usesPackage(root, d.Path, l.Package, texts...) {
			add("the file doesn't import %s and the project doesn't list it as a dependency", l.Package)
		}
		if l.File == "" {
			if installed(root, d.Path, l.Package) {
				add("<%s> (pv-lib %q): cite where %s creates it, with file and line or at, so it can be checked", l.Tag, id, l.Package)
			} else {
				add("<%s> (pv-lib %q) can't be checked: %s isn't installed; install the project's packages and make the preview again", l.Tag, id, l.Package)
			}
			continue
		}
		if !inPackage(l.File, l.Package) {
			add("%s isn't a file of %s (it should be in node_modules/%s/)", l.File, l.Package, l.Package)
			continue
		}
		code, err := libSpan(root, l)
		if err != nil {
			add("<%s> (pv-lib %q): %v", l.Tag, id, err)
			continue
		}
		if !literal(code, l.Tag) {
			add("the cited code in %s doesn't create a <%s>; cite where %s creates it", filepath.Base(l.File), l.Tag, l.Package)
		}
		claimed := map[string]bool{}
		for _, attr := range append(append([]string{}, l.Attrs...), l.Optional...) {
			claimed[attr] = true
			if !setsAttr(code, attr) {
				add("the cited code in %s doesn't set %s", filepath.Base(l.File), attr)
			}
		}
		seen := map[string]bool{}
		for _, m := range attrKey.FindAllStringSubmatch(code, -1) {
			name := m[1]
			if claimed[name] || seen[name] || strings.HasPrefix(name, "data-v-") || strings.HasPrefix(name, "data-pv") {
				continue
			}
			seen[name] = true
			add("the cited code in %s also sets %s, which <%s> (pv-lib %q) leaves out", filepath.Base(l.File), name, l.Tag, id)
		}
		others := map[string]bool{}
		for _, m := range elementCall.FindAllStringSubmatch(code, -1) {
			if tag := m[1]; !strings.EqualFold(tag, l.Tag) && !others[tag] {
				others[tag] = true
				add("the cited code in %s also creates a <%s>; add it with its own pv-lib, or cite less code", filepath.Base(l.File), tag)
			}
		}
	}
	return flags, bad
}

// libCorpus is the cited code of a target's libs, so classes and
// attributes a package sets count as found in the source.
func libCorpus(root string, t Target) string {
	var b strings.Builder
	for _, l := range t.Libs {
		if l.File == "" || !inPackage(l.File, l.Package) {
			continue
		}
		if code, err := libSpan(root, l); err == nil {
			b.WriteString(code)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// LibViews lists a target's elements from packages, each marked checked
// when the cited code backs up what the preview shows.
func LibViews(root string, d *Document, t Target, oldSrc, newSrc string) []LibView {
	bad := map[string]bool{}
	for _, side := range []struct {
		v   *Version
		src string
	}{{t.Old, oldSrc}, {t.New, newSrc}} {
		if side.v == nil {
			continue
		}
		_, b := checkLibs(root, d, t, "", Tags(side.v.Markup, false), newSources(root, d.Path, side.src), append([]string{side.src}, readSources(root, t.Sources)))
		for id := range b {
			bad[id] = true
		}
	}
	out := []LibView{}
	for _, l := range t.Libs {
		out = append(out, LibView{ID: l.ID, Package: l.Package, File: l.File, Tag: l.Tag, Checked: l.File != "" && !bad[l.ID]})
	}
	return out
}
