package preview

import (
	"fmt"
	"sort"
	"strings"
)

const FlagContext = "context"

// checkContext checks a target's page context against the code: its
// classes must come from the source, and the elements around the target
// in the changed file must be in it with their classes, so the component
// gets the width, spacing and inherited styles it has on the page.
func checkContext(root string, t Target, v *Version, src string, srcs *sources) []Flag {
	if v == nil {
		return nil
	}
	ctxTags := Tags(strings.Replace(t.Context, "{target}", "", 1), false)
	have := map[string]bool{}
	var pointed []string
	for _, tag := range ctxTags {
		if file, _ := pvLine(tag); file != "" {
			pointed = append(pointed, file)
		}
		if a, ok := tag.Attr("class"); ok {
			for _, c := range strings.Fields(a.Value) {
				have[c] = true
			}
		}
	}
	var flags []Flag
	if len(have) > 0 {
		corpus := src + "\n" + readSources(root, dedupeStrings(append(pointed, t.Sources...), nil))
		var missing []string
		for c := range have {
			if !containsToken(corpus, c) {
				missing = append(missing, c)
			}
		}
		sort.Strings(missing)
		for _, c := range missing {
			flags = append(flags, Flag{t.Name, "context", 0, FlagContext,
				fmt.Sprintf("class %q in the context isn't in the source; take the context from the real parents and list their files in sources", c)})
		}
	}

	srcTags := srcs.tagsOf("")
	seen := map[int]bool{}
	for _, tag := range Tags(v.Markup, false) {
		if tag.Parent >= 0 {
			continue
		}
		line := 0
		if file, n := pvRef(tag, "pv-use"); file == "" && n > 0 {
			line = n
		} else if file, n := pvLine(tag); file == "" {
			line = n
		}
		if line == 0 {
			continue
		}
		at := -1
		for i, st := range srcTags {
			if st.Line == line {
				at = i
				break
			}
		}
		if at < 0 {
			continue
		}
		for p := srcTags[at].Parent; p >= 0; p = srcTags[p].Parent {
			pt := srcTags[p]
			name := pt.Name
			if IsComponent(name) {
				if a, ok := pt.Attr("as"); ok && !a.Bound && a.Value != "" {
					name = a.Value
				} else if a, ok := pt.Attr("tag"); ok && !a.Bound && a.Value != "" {
					name = a.Value
				} else {
					break
				}
			}
			lower := strings.ToLower(name)
			if lower == "template" || lower == "slot" {
				continue
			}
			if seen[p] {
				continue
			}
			seen[p] = true
			a, ok := pt.Attr("class")
			if !ok || a.Bound {
				continue
			}
			var missing []string
			for _, c := range strings.Fields(a.Value) {
				if !have[c] {
					missing = append(missing, c)
				}
			}
			if len(missing) > 0 {
				flags = append(flags, Flag{t.Name, "context", pt.Line, FlagContext,
					fmt.Sprintf("the <%s> around the component on line %d has %s, which the context leaves out; add the element with its classes to context, so the component gets the width and spacing it has on the page",
						name, pt.Line, quoteList(missing))})
			}
		}
	}
	return flags
}

func quoteList(items []string) string {
	q := make([]string, len(items))
	for i, s := range items {
		q[i] = fmt.Sprintf("%q", s)
	}
	return strings.Join(q, ", ")
}
