// Package a11y checks the changed lines of UI templates for accessibility
// problems, on the code itself: no browser, no CSS and no agent.
package a11y

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/preview"
)

// Finding is one problem on a line of the new version.
type Finding struct {
	Rule     string `json:"rule"`
	Line     int    `json:"line"`
	EndLine  int    `json:"endLine"`
	Element  string `json:"element"`
	Message  string `json:"message"`
	Impact   string `json:"impact"`
	Existing bool   `json:"existing"`
	sig      string
}

// Rule describes one rule of the code check, for the app's settings.
type Rule struct {
	ID     string `json:"id"`
	Help   string `json:"help"`
	Impact string `json:"impact"`
}

// Rules lists the code check's rules.
var Rules = []Rule{
	{"static-img-alt", "Images need alt text (alt=\"\" for decoration)", "critical"},
	{"static-click-no-key", "Elements with a click handler must be reachable and usable with the keyboard", "serious"},
	{"static-control-label", "Form fields need a label", "critical"},
	{"static-button-name", "Buttons and links need an accessible name", "critical"},
	{"static-aria-unknown", "ARIA attributes must exist", "critical"},
	{"static-role-unknown", "Roles must be valid ARIA roles", "critical"},
	{"static-aria-hidden-focusable", "Focusable elements must not be hidden from assistive tech", "serious"},
	{"static-positive-tabindex", "A positive tabindex changes the focus order", "serious"},
	{"static-autofocus", "autofocus moves focus without the user asking", "moderate"},
	{"static-iframe-title", "Frames need a title", "serious"},
}

// Checkable reports whether a file has a template the checks can read.
func Checkable(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".vue", ".svelte", ".jsx", ".tsx", ".astro", ".html", ".htm":
		return true
	}
	return false
}

func codeInBlocks(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".vue", ".svelte", ".html", ".htm", ".astro":
		return true
	}
	return false
}

// Check returns the problems on the changed lines of a file's new version.
// A problem the old version already had is marked Existing.
func Check(path, oldSrc, newSrc string) []Finding {
	if !Checkable(path) || newSrc == "" {
		return nil
	}
	code := codeInBlocks(path)
	changed := changedLines(oldSrc, newSrc)
	before := map[string]int{}
	if oldSrc != "" {
		for _, f := range checkAll(preview.Tags(oldSrc, code)) {
			before[f.key()]++
		}
	}
	all := checkAll(preview.Tags(newSrc, code))
	touched := func(f Finding) bool {
		for l := f.Line; l <= f.EndLine; l++ {
			if changed[l] {
				return true
			}
		}
		return false
	}
	for _, f := range all {
		if !touched(f) && before[f.key()] > 0 {
			before[f.key()]--
		}
	}
	var out []Finding
	for _, f := range all {
		if !touched(f) {
			continue
		}
		if before[f.key()] > 0 {
			before[f.key()]--
			f.Existing = true
		}
		out = append(out, f)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Line < out[j].Line })
	return out
}

func (f Finding) key() string { return f.Rule + "\x00" + f.sig + "\x00" + f.Message }

func signature(t preview.Tag) string {
	parts := []string{t.Name}
	for _, a := range t.Attrs {
		parts = append(parts, a.Name+"="+a.Value)
	}
	sort.Strings(parts[1:])
	return strings.Join(parts, " ")
}

var interactive = map[string]bool{"button": true, "input": true, "select": true, "textarea": true, "summary": true, "details": true, "option": true}

func isFocusable(t preview.Tag) bool {
	name := strings.ToLower(t.Name)
	if interactive[name] {
		return true
	}
	if name == "a" || name == "area" {
		_, ok := t.Attr("href")
		return ok
	}
	if a, ok := t.Attr("tabindex"); ok {
		if a.Bound {
			return true
		}
		n, err := strconv.Atoi(strings.TrimSpace(a.Value))
		return err == nil && n >= 0
	}
	_, ok := t.Attr("contenteditable")
	return ok
}

var widgetRoles = map[string]bool{
	"button": true, "link": true, "checkbox": true, "radio": true, "switch": true, "tab": true,
	"menuitem": true, "menuitemcheckbox": true, "menuitemradio": true, "option": true, "slider": true,
	"spinbutton": true, "textbox": true, "combobox": true, "searchbox": true, "treeitem": true, "gridcell": true,
}

func checkAll(tags []preview.Tag) []Finding {
	labelFor := map[string]bool{}
	for _, t := range tags {
		if strings.EqualFold(t.Name, "label") {
			if a, ok := t.Attr("for"); ok && !a.Bound {
				labelFor[a.Value] = true
			}
		}
	}
	var out []Finding
	for _, t := range tags {
		if preview.IsComponent(t.Name) {
			continue
		}
		name := strings.ToLower(t.Name)
		el := "<" + t.Name + ">"
		add := func(rule, impact, msg string) {
			out = append(out, Finding{Rule: rule, Line: t.Line, EndLine: max(t.Line, t.EndLine), Element: el, Message: msg, Impact: impact, sig: signature(t)})
		}
		hidden := false
		if a, ok := t.Attr("aria-hidden"); ok && !a.Bound && a.Value == "true" {
			hidden = true
		}
		_, labelled := firstAttr(t, "aria-label", "aria-labelledby", "title")

		if name == "img" && !hidden && !t.Spread {
			if _, ok := t.Attr("alt"); !ok && !roleIs(t, "presentation", "none") {
				add("static-img-alt", "critical", "<img> has no alt. Describe the image, or use alt=\"\" if it's decoration.")
			}
		}

		if _, click := t.Attr("on:click"); click && !isFocusable(t) {
			role, _ := t.Attr("role")
			if !widgetRoles[strings.TrimSpace(role.Value)] || role.Bound {
				add("static-click-no-key", "serious", el+" has a click handler but no role, so keyboard and screen-reader users can't use it. Use a <button>, or add a role, tabindex=\"0\" and a key handler.")
			} else {
				add("static-click-no-key", "serious", el+" has a click handler and a role, but no tabindex, so it can't be reached with the keyboard.")
			}
		} else if click && !interactive[name] && name != "a" {
			if _, key := firstAttr(t, "on:keydown", "on:keyup", "on:keypress"); !key {
				add("static-click-no-key", "serious", el+" responds to clicks but not to the keyboard. Handle Enter and Space too, or use a <button>.")
			}
		}

		if a, ok := t.Attr("tabindex"); ok && !a.Bound {
			if n, err := strconv.Atoi(strings.TrimSpace(a.Value)); err == nil && n > 0 {
				add("static-positive-tabindex", "serious", fmt.Sprintf("tabindex=\"%d\" puts %s ahead of the normal focus order. Use 0 or -1.", n, el))
			}
		}
		if _, ok := t.Attr("autofocus"); ok {
			add("static-autofocus", "moderate", el+" has autofocus, which moves focus and the screen reader without the user asking.")
		}

		for _, a := range t.Attrs {
			if strings.HasPrefix(a.Name, "aria-") && !ariaAttrs[a.Name] {
				add("static-aria-unknown", "critical", fmt.Sprintf("%s isn't an ARIA attribute, so assistive tech ignores it.", a.Name))
			}
		}
		if a, ok := t.Attr("role"); ok && !a.Bound {
			for _, r := range strings.Fields(a.Value) {
				if !ariaRoles[r] {
					add("static-role-unknown", "critical", fmt.Sprintf("role=%q isn't an ARIA role.", r))
				}
			}
		}
		if hidden && isFocusable(t) {
			add("static-aria-hidden-focusable", "serious", el+" can be focused but is aria-hidden, so keyboard users reach something screen readers don't announce.")
		}

		if (name == "input" || name == "select" || name == "textarea") && !hidden {
			typ, _ := t.Attr("type")
			switch strings.ToLower(typ.Value) {
			case "hidden", "submit", "button", "reset", "image":
			default:
				id, hasID := t.Attr("id")
				byFor := hasID && (id.Bound || labelFor[id.Value])
				_, placeholderOnly := t.Attr("placeholder")
				if !labelled && !byFor && !t.Within("label") && !t.Spread {
					msg := el + " has no label. Wrap it in a <label>, point a <label for> at its id, or add aria-label."
					if placeholderOnly {
						msg = el + " only has a placeholder, which disappears while typing and isn't a label. Add a <label> or aria-label."
					}
					add("static-control-label", "critical", msg)
				}
			}
		}

		isButton := name == "button" || roleIs(t, "button", "link") || (name == "a" && hasAttr(t, "href"))
		if isButton && !labelled && !hidden && t.Closed && !t.Spread && !hasName(t.Inner) {
			add("static-button-name", "critical", el+" has no text, aria-label or aria-labelledby, so screen readers announce it without a name.")
		}

		if name == "iframe" {
			if _, ok := t.Attr("title"); !ok && !labelled {
				add("static-iframe-title", "serious", "<iframe> has no title describing what's in it.")
			}
		}
	}
	return out
}

func firstAttr(t preview.Tag, names ...string) (preview.Attr, bool) {
	for _, n := range names {
		if a, ok := t.Attr(n); ok && (a.Bound || strings.TrimSpace(a.Value) != "") {
			return a, true
		}
	}
	return preview.Attr{}, false
}

func hasAttr(t preview.Tag, name string) bool {
	_, ok := t.Attr(name)
	return ok
}

func roleIs(t preview.Tag, roles ...string) bool {
	a, ok := t.Attr("role")
	if !ok || a.Bound {
		return false
	}
	for _, r := range roles {
		if strings.TrimSpace(a.Value) == r {
			return true
		}
	}
	return false
}

var tagRe = regexp.MustCompile(`(?s)<[^>]*>`)

// hasName reports whether an element's content gives it a name: text,
// an interpolation, a slot or child component (which may hold text), or
// an image with alt text.
func hasName(inner string) bool {
	if strings.Contains(inner, "{{") || strings.Contains(inner, "{") || strings.Contains(inner, "<slot") {
		return true
	}
	for _, t := range preview.Tags(inner, false) {
		if preview.IsComponent(t.Name) && !strings.HasSuffix(t.Name, "Icon") {
			return true
		}
		if a, ok := t.Attr("alt"); ok && (a.Bound || strings.TrimSpace(a.Value) != "") {
			return true
		}
		if _, ok := firstAttr(t, "aria-label", "aria-labelledby", "title"); ok {
			return true
		}
		if strings.EqualFold(t.Name, "title") {
			return true
		}
	}
	return strings.TrimSpace(tagRe.ReplaceAllString(inner, "")) != ""
}

func changedLines(oldSrc, newSrc string) map[int]bool {
	a := strings.Split(oldSrc, "\n")
	b := strings.Split(newSrc, "\n")
	out := map[int]bool{}
	if oldSrc == "" {
		for i := range b {
			out[i+1] = true
		}
		return out
	}
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	am, bm := a[pre:len(a)-suf], b[pre:len(b)-suf]
	if len(am)*len(bm) > 4_000_000 {
		for i := range bm {
			out[pre+i+1] = true
		}
		return out
	}
	lcs := make([][]int32, len(am)+1)
	for i := range lcs {
		lcs[i] = make([]int32, len(bm)+1)
	}
	for i := len(am) - 1; i >= 0; i-- {
		for j := len(bm) - 1; j >= 0; j-- {
			if am[i] == bm[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for j < len(bm) {
		switch {
		case i < len(am) && am[i] == bm[j]:
			i++
			j++
		case i < len(am) && lcs[i+1][j] >= lcs[i][j+1]:
			i++
		default:
			out[pre+j+1] = true
			j++
		}
	}
	return out
}
