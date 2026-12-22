package preview

import (
	"fmt"
	"strings"
)

const FlagParent = "parent"

type parentRule struct {
	want   string
	direct bool
	names  []string
	roles  []string
}

var elementParents = map[string]parentRule{
	"li":       {"a <ul> or <ol>", true, []string{"ul", "ol", "menu"}, []string{"list"}},
	"dt":       {"a <dl>", true, []string{"dl", "div"}, nil},
	"dd":       {"a <dl>", true, []string{"dl", "div"}, nil},
	"tr":       {"a <table>", true, []string{"table", "thead", "tbody", "tfoot"}, nil},
	"td":       {"a <tr>", true, []string{"tr"}, nil},
	"th":       {"a <tr>", true, []string{"tr"}, nil},
	"thead":    {"a <table>", true, []string{"table"}, nil},
	"tbody":    {"a <table>", true, []string{"table"}, nil},
	"tfoot":    {"a <table>", true, []string{"table"}, nil},
	"caption":  {"a <table>", true, []string{"table"}, nil},
	"option":   {"a <select> or <datalist>", true, []string{"select", "datalist", "optgroup"}, nil},
	"optgroup": {"a <select>", true, []string{"select"}, nil},
}

var roleParents = map[string]parentRule{
	"tab":              {`an element with role="tablist"`, false, nil, []string{"tablist"}},
	"option":           {`an element with role="listbox"`, false, []string{"select", "datalist"}, []string{"listbox", "group"}},
	"listitem":         {`a list (<ul>, <ol> or role="list")`, false, []string{"ul", "ol"}, []string{"list", "group"}},
	"row":              {`a table (<table> or role="table", "grid" or "treegrid")`, false, []string{"table", "thead", "tbody", "tfoot"}, []string{"table", "grid", "treegrid", "rowgroup"}},
	"cell":             {`a row (<tr> or role="row")`, false, []string{"tr"}, []string{"row"}},
	"gridcell":         {`a row (<tr> or role="row")`, false, []string{"tr"}, []string{"row"}},
	"columnheader":     {`a row (<tr> or role="row")`, false, []string{"tr"}, []string{"row"}},
	"rowheader":        {`a row (<tr> or role="row")`, false, []string{"tr"}, []string{"row"}},
	"menuitem":         {`a menu (role="menu" or "menubar")`, false, []string{"menu"}, []string{"menu", "menubar", "group"}},
	"menuitemcheckbox": {`a menu (role="menu" or "menubar")`, false, []string{"menu"}, []string{"menu", "menubar", "group"}},
	"menuitemradio":    {`a menu (role="menu" or "menubar")`, false, []string{"menu"}, []string{"menu", "menubar", "group"}},
	"treeitem":         {`a tree (role="tree")`, false, nil, []string{"tree", "group"}},
}

func ruleFor(t Tag) (parentRule, string, bool) {
	if a, ok := t.Attr("role"); ok && !a.Bound {
		role := strings.ToLower(strings.TrimSpace(a.Value))
		if r, ok := roleParents[role]; ok {
			return r, fmt.Sprintf(`<%s role="%s">`, t.Name, role), true
		}
		if role != "" {
			return parentRule{}, "", false
		}
	}
	if r, ok := elementParents[strings.ToLower(t.Name)]; ok {
		return r, "<" + t.Name + ">", true
	}
	return parentRule{}, "", false
}

func (r parentRule) fits(t Tag) bool {
	if a, ok := t.Attr("role"); ok && !a.Bound {
		role := strings.ToLower(strings.TrimSpace(a.Value))
		for _, w := range r.roles {
			if role == w {
				return true
			}
		}
		if role != "" && role != "presentation" && role != "none" {
			return false
		}
	}
	for _, n := range r.names {
		if strings.EqualFold(t.Name, n) {
			return true
		}
	}
	return false
}

type parentFound int

const (
	parentPresent parentFound = iota
	parentWrong
	parentUnknown
)

// findParent looks up the tag's ancestors for the parent its rule needs.
// In source code, templates and components can stand between the two,
// so those make the answer unknown rather than wrong.
func findParent(tags []Tag, i int, r parentRule, source bool) parentFound {
	for p := tags[i].Parent; p >= 0; p = tags[p].Parent {
		pt := tags[p]
		if source && IsComponent(pt.Name) {
			for _, n := range []string{"as", "tag"} {
				if a, ok := pt.Attr(n); ok && !a.Bound && a.Value != "" {
					pt.Name = a.Value
				}
			}
		}
		lower := strings.ToLower(pt.Name)
		if source && lower == "template" && pt.Parent >= 0 {
			continue
		}
		if source && (lower == "template" || lower == "slot" || IsComponent(pt.Name)) {
			return parentUnknown
		}
		if r.fits(pt) {
			return parentPresent
		}
		if r.direct {
			return parentWrong
		}
	}
	if source {
		return parentUnknown
	}
	return parentWrong
}

// missingParents flags list items, rows, options and tabs that the
// preview shows without the parent they need. When the code has no such
// parent either, the problem is real and is left to the accessibility
// checks; when the parent lies outside the file, the agent is asked to
// bring it in or say that the code lacks it.
func missingParents(target, version, markup, context string, srcs *sources) []Flag {
	page := markup
	if strings.Contains(context, "{target}") {
		page = strings.Replace(context, "{target}", markup, 1)
	}
	tags := Tags(page, false)
	var flags []Flag
	for i, t := range tags {
		_, lined := t.Attr("pv-line")
		_, lib := t.Attr("pv-lib")
		if !lined && !lib {
			continue
		}
		r, what, ok := ruleFor(t)
		if !ok || findParent(tags, i, r, false) == parentPresent {
			continue
		}
		file, line := pvLine(t)
		where := "the changed file"
		if file != "" {
			where = file
		}
		switch sourceParent(srcs, file, line, t.Name, r) {
		case parentPresent:
			flags = append(flags, Flag{target, version, line, FlagParent,
				fmt.Sprintf("%s needs %s around it. The code has one (around line %d of %s) but the preview doesn't; add it to context", what, r.want, line, where)})
		case parentUnknown:
			flags = append(flags, Flag{target, version, line, FlagParent,
				fmt.Sprintf("%s needs %s around it, and the preview has none. Add the parent from where the component is used to context. If the code has none there either, that's a real accessibility problem: keep the markup as it is and say so in the target's reason", what, r.want)})
		}
	}
	return flags
}

func sourceParent(srcs *sources, file string, line int, name string, r parentRule) parentFound {
	if line == 0 {
		return parentUnknown
	}
	tags := srcs.tagsOf(file)
	for i, t := range tags {
		if t.Line == line && strings.EqualFold(t.Name, name) {
			return findParent(tags, i, r, true)
		}
	}
	return parentUnknown
}
