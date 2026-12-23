package preview

import (
	"strings"
	"unicode"
)

// Tag is one opening tag found in markup or a component's source.
type Tag struct {
	Name  string
	Line  int
	Attrs []Attr
	// Spread is set when the tag passes attributes on in bulk
	// (v-bind="…", {...props}), so missing ones can't be judged.
	Spread bool
	// EndLine is the line the opening tag ends on.
	EndLine int
	// Inside lists the open elements around the tag, outermost first.
	Inside []string
	// Inner is the raw text between the opening and the closing tag, set
	// once the closing tag is found. Closed tells whether it was.
	Inner  string
	Closed bool
	// CloseLine is the line of the closing tag (or EndLine when there is none).
	CloseLine int
	// Parent is the index of the element around the tag in the list Tags
	// returns, or -1 at the top.
	Parent int
}

func (t Tag) Within(name string) bool {
	for _, n := range t.Inside {
		if strings.EqualFold(n, name) {
			return true
		}
	}
	return false
}

var voidElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true,
	"input": true, "link": true, "meta": true, "source": true, "track": true, "wbr": true,
}

// Attr is one attribute. Bound attributes take their value from code
// (:aria-label="…", aria-label={…}); Value is then the expression.
type Attr struct {
	Name  string
	Value string
	Bound bool
}

func (t Tag) Attr(name string) (Attr, bool) {
	for _, a := range t.Attrs {
		if a.Name == name {
			return a, true
		}
	}
	return Attr{}, false
}

// Tags scans HTML-like text for opening tags: HTML, the preview markup,
// and the templates of Vue, Svelte, Astro and JSX. It never fails; text
// that isn't a tag is skipped. skipCode skips <script> and <style> bodies,
// for files where code lives in those blocks.
func Tags(src string, skipCode bool) []Tag {
	var out []Tag
	var open []int
	starts := map[int]int{}
	line := 1
	i := 0
	n := len(src)
	advance := func(to int) {
		line += strings.Count(src[i:to], "\n")
		i = to
	}
	for i < n {
		lt := strings.IndexByte(src[i:], '<')
		if lt < 0 {
			break
		}
		advance(i + lt)
		if strings.HasPrefix(src[i:], "<!--") {
			end := strings.Index(src[i:], "-->")
			if end < 0 {
				break
			}
			advance(i + end + 3)
			continue
		}
		if strings.HasPrefix(src[i:], "</") {
			j := i + 2
			for j < n && isNameChar(src[j]) {
				j++
			}
			name := src[i+2 : j]
			if gt := strings.IndexByte(src[j:], '>'); name != "" && gt >= 0 {
				for k := len(open) - 1; k >= 0; k-- {
					if out[open[k]].Name == name || strings.EqualFold(out[open[k]].Name, name) && !IsComponent(name) {
						for _, idx := range open[k:] {
							if idx == open[k] {
								out[idx].Inner = src[starts[idx]:i]
								out[idx].Closed = true
								out[idx].CloseLine = line
							}
						}
						open = open[:k]
						break
					}
				}
				advance(j + gt + 1)
				continue
			}
		}
		if i+1 >= n || !isNameStart(src[i+1]) {
			advance(i + 1)
			continue
		}
		start := line
		j := i + 1
		for j < n && isNameChar(src[j]) {
			j++
		}
		tag := Tag{Name: src[i+1 : j], Line: start}
		j, ok := parseAttrs(src, j, &tag)
		if !ok {
			advance(i + 1)
			continue
		}
		selfClosing := j >= 2 && src[j-2] == '/'
		advance(j)
		tag.EndLine = line
		tag.CloseLine = line
		tag.Parent = -1
		for _, idx := range open {
			tag.Inside = append(tag.Inside, out[idx].Name)
			tag.Parent = idx
		}
		out = append(out, tag)
		if !selfClosing && !voidElements[strings.ToLower(tag.Name)] {
			open = append(open, len(out)-1)
			starts[len(out)-1] = j
		}
		if skipCode {
			lower := strings.ToLower(tag.Name)
			if lower == "script" || lower == "style" {
				end := strings.Index(strings.ToLower(src[i:]), "</"+lower)
				if end < 0 {
					break
				}
				advance(i + end)
			}
		}
	}
	return out
}

func parseAttrs(src string, j int, tag *Tag) (int, bool) {
	n := len(src)
	for j < n {
		for j < n && isSpace(src[j]) {
			j++
		}
		if j >= n {
			return j, false
		}
		switch {
		case src[j] == '>':
			return j + 1, true
		case strings.HasPrefix(src[j:], "/>"):
			return j + 2, true
		case src[j] == '{':
			end, ok := skipBraces(src, j)
			if !ok {
				return j, false
			}
			if strings.HasPrefix(strings.TrimSpace(src[j+1:end]), "...") {
				tag.Spread = true
			}
			j = end + 1
			continue
		case src[j] == '<':
			return j, false
		}
		k := j
		for k < n && !isSpace(src[k]) && src[k] != '=' && src[k] != '>' && !strings.HasPrefix(src[k:], "/>") {
			k++
		}
		if k == j {
			return j, false
		}
		a := normalizeAttr(src[j:k])
		j = k
		for j < n && isSpace(src[j]) {
			j++
		}
		if j < n && src[j] == '=' {
			j++
			for j < n && isSpace(src[j]) {
				j++
			}
			if j >= n {
				return j, false
			}
			switch src[j] {
			case '"', '\'':
				q := src[j]
				end := strings.IndexByte(src[j+1:], q)
				if end < 0 {
					return j, false
				}
				a.Value = src[j+1 : j+1+end]
				j = j + 2 + end
			case '{':
				end, ok := skipBraces(src, j)
				if !ok {
					return j, false
				}
				a.Value = src[j+1 : end]
				a.Bound = true
				j = end + 1
			default:
				k := j
				for k < n && !isSpace(src[k]) && src[k] != '>' {
					k++
				}
				a.Value = src[j:k]
				j = k
			}
			if strings.Contains(a.Value, "{{") || strings.Contains(a.Value, "${") ||
				(strings.HasPrefix(a.Value, "{") && strings.HasSuffix(a.Value, "}")) {
				a.Bound = true
			}
		}
		if a.Name == "v-bind" {
			tag.Spread = true
			continue
		}
		tag.Attrs = append(tag.Attrs, a)
	}
	return j, false
}

func normalizeAttr(name string) Attr {
	switch {
	case strings.HasPrefix(name, "v-bind:"):
		return Attr{Name: name[len("v-bind:"):], Bound: true}
	case strings.HasPrefix(name, ":"):
		return Attr{Name: name[1:], Bound: true}
	case strings.HasPrefix(name, "@"):
		return Attr{Name: "on:" + strings.SplitN(name[1:], ".", 2)[0], Bound: true}
	case strings.HasPrefix(name, "v-on:"):
		return Attr{Name: "on:" + strings.SplitN(name[len("v-on:"):], ".", 2)[0], Bound: true}
	case strings.HasPrefix(name, "on:"):
		return Attr{Name: "on:" + strings.SplitN(name[3:], "|", 2)[0], Bound: true}
	case len(name) > 2 && strings.HasPrefix(name, "on") && unicode.IsUpper(rune(name[2])):
		return Attr{Name: "on:" + strings.ToLower(name[2:]), Bound: true}
	case name == "className":
		return Attr{Name: "class"}
	case name == "htmlFor":
		return Attr{Name: "for"}
	case name == "tabIndex":
		return Attr{Name: "tabindex"}
	}
	return Attr{Name: name}
}

func skipBraces(src string, j int) (int, bool) {
	depth := 0
	var quote byte
	for k := j; k < len(src); k++ {
		c := src[k]
		if quote != 0 {
			if c == '\\' {
				k++
			} else if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'', '`':
			quote = c
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return k, true
			}
		}
	}
	return 0, false
}

func isNameStart(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isNameChar(c byte) bool {
	return isNameStart(c) || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' || c == ':'
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

// IsComponent reports whether a tag name is a framework component rather
// than an HTML element.
func IsComponent(name string) bool {
	if name == "" {
		return false
	}
	return unicode.IsUpper(rune(name[0])) || strings.ContainsAny(name, ".:") ||
		(strings.Contains(name, "-") && !strings.HasPrefix(name, "pv-"))
}
