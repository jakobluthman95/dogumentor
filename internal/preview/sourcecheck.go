package preview

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Flag is a place where the agent's markup doesn't match the source.
type Flag struct {
	Target  string `json:"target"`
	Version string `json:"version"`
	Line    int    `json:"line,omitempty"`
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

const (
	FlagClass = "class"
	FlagA11y  = "a11y"
	FlagLine  = "line"
)

var a11yAttrs = map[string]bool{
	"role": true, "alt": true, "tabindex": true, "title": true, "lang": true,
	"for": true, "type": true, "autofocus": true, "disabled": true, "scope": true,
	"headers": true, "href": true,
}

func isA11yAttr(name string) bool {
	return a11yAttrs[name] || strings.HasPrefix(name, "aria-")
}

// codeInBlocks reports whether a file keeps its code in <script> blocks,
// so only the rest counts as markup.
func codeInBlocks(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".vue", ".svelte", ".html", ".htm", ".astro":
		return true
	}
	return false
}

// Check compares each target's markup with the file's source: classes
// must occur in the source, and the elements and attributes that matter
// for accessibility must match the element on the line the markup names.
func Check(root string, d *Document, oldSrc, newSrc string) []Flag {
	var flags []Flag
	for _, t := range d.Targets {
		extra := readSources(root, t.Sources)
		for _, side := range []struct {
			name string
			v    *Version
			src  string
		}{{"old", t.Old, oldSrc}, {"new", t.New, newSrc}} {
			if side.v == nil {
				continue
			}
			markup := Tags(side.v.Markup, false)
			var pointed []string
			for _, tag := range markup {
				if file, _ := pvLine(tag); file != "" {
					pointed = append(pointed, file)
				}
			}
			corpus := side.src + "\n" + extra + "\n" + readSources(root, dedupeStrings(pointed, t.Sources)) + "\n" + libCorpus(root, t)
			for _, tag := range markup {
				_, line := pvLine(tag)
				if a, ok := tag.Attr("class"); ok {
					for _, c := range strings.Fields(a.Value) {
						if !containsToken(corpus, c) {
							flags = append(flags, Flag{t.Name, side.name, line, FlagClass,
								fmt.Sprintf("class %q isn't in the source", c)})
						}
					}
				}
			}
			srcs := newSources(root, d.Path, side.src)
			flags = append(flags, missingElements(t.Name, side.name, markup, srcs)...)
			flags = append(flags, checkA11y(t.Name, side.name, markup, srcs)...)
			flags = append(flags, missingParents(t.Name, side.name, side.v.Markup, t.Context, srcs)...)
			libFlags, _ := checkLibs(root, d, t, side.name, markup, srcs, []string{side.src, extra})
			flags = append(flags, libFlags...)
		}
		if t.New != nil {
			flags = append(flags, checkContext(root, t, t.New, newSrc, newSources(root, d.Path, newSrc))...)
		} else {
			flags = append(flags, checkContext(root, t, t.Old, oldSrc, newSources(root, d.Path, oldSrc))...)
		}
	}
	return flags
}

// missingElements flags elements of the source that lie within the lines
// a target covers, in the changed file or any file it points into, but
// that no element of the preview points to, such as an icon left out or
// a child component replaced by a plain tag. It also flags elements of the
// preview without pv-line, which can't be checked at all.
func missingElements(target, version string, markup []Tag, srcs *sources) []Flag {
	type span struct {
		lo, hi int
		used   map[int]bool
	}
	files := map[string]*span{}
	mark := func(file string, line int, widen bool) {
		sp := files[file]
		if sp == nil {
			sp = &span{used: map[int]bool{}}
			files[file] = sp
		}
		sp.used[line] = true
		if !widen {
			return
		}
		if sp.lo == 0 || line < sp.lo {
			sp.lo = line
		}
		if line > sp.hi {
			sp.hi = line
		}
	}
	var flags []Flag
	for _, m := range markup {
		if ufile, uline := pvRef(m, "pv-use"); uline > 0 {
			mark(ufile, uline, false)
		}
		file, line := pvLine(m)
		if line == 0 {
			if _, lib := m.Attr("pv-lib"); lib {
				continue
			}
			if !m.Within("svg") && !strings.EqualFold(m.Name, "svg") {
				flags = append(flags, Flag{target, version, 0, FlagLine,
					fmt.Sprintf("<%s> has no pv-line, so it can't be checked against the code", m.Name)})
			}
			continue
		}
		mark(file, line, true)
	}
	names := make([]string, 0, len(files))
	for f := range files {
		names = append(names, f)
	}
	sort.Strings(names)
	for _, file := range names {
		sp := files[file]
		if sp.hi == 0 {
			continue
		}
		tags := srcs.tagsOf(file)
		for _, t := range tags {
			if sp.used[t.Line] && t.Line >= sp.lo && t.CloseLine > sp.hi {
				sp.hi = t.CloseLine
			}
		}
		for _, t := range tags {
			if t.Line < sp.lo || t.Line > sp.hi || sp.used[t.Line] || t.Within("svg") {
				continue
			}
			switch strings.ToLower(t.Name) {
			case "template", "slot", "script", "style", "fragment", "transition", "transitiongroup", "keepalive", "client-only", "clientonly":
				continue
			}
			where := fmt.Sprintf("line %d", t.Line)
			if file != "" {
				where = fmt.Sprintf("line %d of %s", t.Line, filepath.Base(file))
			}
			flags = append(flags, Flag{target, version, t.Line, FlagLine,
				fmt.Sprintf("<%s> on %s isn't in the preview", t.Name, where)})
		}
	}
	return flags
}

// pvLine reads pv-line="42" (a line in the changed file) or
// pv-line="path/to/Child.vue:12" (a line in another file of the repo).
func pvLine(t Tag) (string, int) { return pvRef(t, "pv-line") }

// pvRef reads a file:line reference such as pv-line or pv-use.
func pvRef(t Tag, name string) (string, int) {
	a, ok := t.Attr(name)
	if !ok {
		return "", 0
	}
	v := strings.TrimSpace(a.Value)
	file := ""
	if i := strings.LastIndexByte(v, ':'); i >= 0 {
		file, v = v[:i], v[i+1:]
	}
	n, _ := strconv.Atoi(v)
	return file, n
}

// sources reads the files markup points into: "" is the changed file in
// the version being checked.
type sources struct {
	root  string
	raw   map[string]string
	tags  map[string][]Tag
	paths map[string]string
}

func newSources(root, path, src string) *sources {
	return &sources{root: root, raw: map[string]string{"": src}, tags: map[string][]Tag{}, paths: map[string]string{"": path}}
}

func (s *sources) text(file string) string {
	if t, ok := s.raw[file]; ok {
		return t
	}
	t := ""
	if abs, ok := inside(s.root, file); ok {
		if b, err := os.ReadFile(abs); err == nil {
			t = string(b)
		}
	}
	s.raw[file] = t
	s.paths[file] = file
	return t
}

func (s *sources) tagsOf(file string) []Tag {
	if t, ok := s.tags[file]; ok {
		return t
	}
	t := Tags(s.text(file), codeInBlocks(s.paths[file]))
	s.tags[file] = t
	return t
}

var propDecl = regexp.MustCompile(`(?s)defineProps\s*(?:<\s*\{(.*?)\}\s*>|\(\s*\{(.*?)\}\s*\)|\(\s*\[(.*?)\]\s*\))|props\s*:\s*(?:\{(.*?)\}|\[(.*?)\])|\(\s*\{([^}]*)\}\s*(?::[^)]*)?\)\s*=>|function\s+[A-Z]\w*\s*\(\s*\{([^}]*)\}`)

// declaresProp reports whether a component's source declares a prop
// (defineProps, props:, or destructured props in JSX), which it consumes
// instead of passing it on to its root element.
func declaresProp(src, name string) bool {
	word := regexp.MustCompile(`(?:^|[^\w-])['"]?` + regexp.QuoteMeta(name) + `['"]?\s*[?:,=}\]\n]`)
	for _, m := range propDecl.FindAllStringSubmatch(src, -1) {
		for _, g := range m[1:] {
			if g != "" && word.MatchString(g+"\n") {
				return true
			}
		}
	}
	return false
}

func checkA11y(target, version string, markup []Tag, srcs *sources) []Flag {
	source := srcs.tagsOf
	var flags []Flag
	for _, m := range markup {
		file, line := pvLine(m)
		if line == 0 {
			continue
		}
		var cands []Tag
		for _, t := range source(file) {
			if t.Line == line {
				cands = append(cands, t)
			}
		}
		if len(cands) == 0 {
			flags = append(flags, Flag{target, version, line, FlagLine,
				fmt.Sprintf("<%s> says it comes from line %d, but no element starts there", m.Name, line)})
			continue
		}
		src, ok := matchTag(m, cands)
		if !ok {
			if allComponents(cands) {
				flags = append(flags, passedOn(target, version, line, m, cands[0])...)
				continue
			}
			flags = append(flags, Flag{target, version, line, FlagA11y,
				fmt.Sprintf("<%s> in the preview is <%s> in the source", m.Name, cands[0].Name)})
			continue
		}
		var use Tag
		if ufile, uline := pvRef(m, "pv-use"); uline > 0 {
			for _, t := range source(ufile) {
				if t.Line == uline && IsComponent(t.Name) {
					use = t
					break
				}
			}
			if use.Name == "" {
				flags = append(flags, Flag{target, version, line, FlagLine,
					fmt.Sprintf("<%s> says it's used on line %d, but no component starts there", m.Name, uline)})
			} else {
				use = withoutProps(use, srcs.text(file))
				flags = append(flags, passedOn(target, version, line, m, use)...)
			}
		}
		flags = append(flags, compareAttrs(target, version, line, m, src, use)...)
		if strings.EqualFold(m.Name, "svg") && m.Closed && src.Closed {
			if got, want := shapes(m.Inner), shapes(src.Inner); got != want {
				flags = append(flags, Flag{target, version, line, FlagLine,
					fmt.Sprintf("the <svg> draws %s, but the source draws %s; copy its content from the source", orNothing(got), orNothing(want))})
			}
		}
	}
	return flags
}

var shapeNames = map[string]bool{"path": true, "rect": true, "circle": true, "ellipse": true, "line": true, "polygon": true, "polyline": true, "text": true, "image": true, "use": true}

// shapes summarises what an SVG draws, such as "1 circle, 2 path".
func shapes(inner string) string {
	count := map[string]int{}
	for _, t := range Tags(inner, false) {
		if n := strings.ToLower(t.Name); shapeNames[n] && !t.Within("defs") && !t.Within("clipPath") && !t.Within("mask") {
			count[n]++
		}
	}
	var parts []string
	for _, n := range []string{"circle", "ellipse", "image", "line", "path", "polygon", "polyline", "rect", "text", "use"} {
		if count[n] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", count[n], n))
		}
	}
	return strings.Join(parts, ", ")
}

func orNothing(s string) string {
	if s == "" {
		return "nothing"
	}
	return s
}

func matchTag(m Tag, cands []Tag) (Tag, bool) {
	for _, c := range cands {
		if strings.EqualFold(c.Name, m.Name) {
			return c, true
		}
	}
	return Tag{}, false
}

func allComponents(ts []Tag) bool {
	for _, t := range ts {
		if !IsComponent(t.Name) {
			return false
		}
	}
	return true
}

// passedOn checks the attributes a component's use sets, which end up on
// the element it renders. The component may add its own, so extras pass.
func passedOn(target, version string, line int, m, use Tag) []Flag {
	var flags []Flag
	for _, a := range use.Attrs {
		if !isA11yAttr(a.Name) {
			continue
		}
		got, ok := m.Attr(a.Name)
		switch {
		case !ok:
			flags = append(flags, Flag{target, version, line, FlagA11y,
				fmt.Sprintf("<%s> is missing %s, which <%s> sets", m.Name, a.Name, use.Name)})
		case !a.Bound && got.Value != a.Value:
			flags = append(flags, Flag{target, version, line, FlagA11y,
				fmt.Sprintf("<%s> has %s=%q, but <%s> sets %q", m.Name, a.Name, got.Value, use.Name, a.Value)})
		}
	}
	return flags
}

// compareAttrs compares an element with its source tag. use is the
// component use whose attributes reach the element, if any.
// withoutProps drops the attributes of a component's use that the
// component declares as props, since those don't reach its root element.
func withoutProps(use Tag, componentSrc string) Tag {
	var keep []Attr
	for _, a := range use.Attrs {
		if !declaresProp(componentSrc, a.Name) {
			keep = append(keep, a)
		}
	}
	use.Attrs = keep
	return use
}

func compareAttrs(target, version string, line int, m, src, use Tag) []Flag {
	var flags []Flag
	for _, a := range src.Attrs {
		if !isA11yAttr(a.Name) {
			continue
		}
		got, ok := m.Attr(a.Name)
		switch {
		case !ok:
			flags = append(flags, Flag{target, version, line, FlagA11y,
				fmt.Sprintf("<%s> is missing %s, which the source sets", m.Name, a.Name)})
		case !a.Bound && got.Value != a.Value:
			flags = append(flags, Flag{target, version, line, FlagA11y,
				fmt.Sprintf("<%s> has %s=%q, but the source has %q", m.Name, a.Name, got.Value, a.Value)})
		}
	}
	if src.Spread {
		return flags
	}
	for _, a := range m.Attrs {
		if !isA11yAttr(a.Name) {
			continue
		}
		_, inSrc := src.Attr(a.Name)
		_, inUse := use.Attr(a.Name)
		if !inSrc && !inUse {
			flags = append(flags, Flag{target, version, line, FlagA11y,
				fmt.Sprintf("<%s> has %s, which the source doesn't set", m.Name, a.Name)})
		}
	}
	return flags
}

func containsToken(corpus, tok string) bool {
	for from := 0; ; {
		i := strings.Index(corpus[from:], tok)
		if i < 0 {
			return false
		}
		i += from
		end := i + len(tok)
		if (i == 0 || !isClassChar(corpus[i-1])) && (end >= len(corpus) || !isClassChar(corpus[end])) {
			return true
		}
		from = i + 1
	}
}

func isClassChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_'
}

func readSources(root string, paths []string) string {
	var b strings.Builder
	for _, p := range paths {
		abs, ok := inside(root, p)
		if !ok {
			continue
		}
		if data, err := os.ReadFile(abs); err == nil && len(data) < 1<<20 {
			b.Write(data)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func inside(root, rel string) (string, bool) {
	abs := filepath.Clean(filepath.Join(root, rel))
	r, err := filepath.Rel(filepath.Clean(root), abs)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return "", false
	}
	return abs, true
}

// dedupeStrings returns the items of list that aren't in skip, once each.
func dedupeStrings(list, skip []string) []string {
	seen := map[string]bool{}
	for _, s := range skip {
		seen[s] = true
	}
	var out []string
	for _, s := range list {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
