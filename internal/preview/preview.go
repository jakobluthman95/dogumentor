package preview

import (
	"context"
	"path/filepath"
	"strings"
)

// Rendered is a document ready for the preview dialog.
type Rendered struct {
	Targets []TargetView `json:"targets"`
	Flags   []Flag       `json:"flags"`
	// StyleNote says where the CSS came from, or why there is none.
	StyleNote string `json:"styleNote"`
	// NoStyles is set when the project uses Tailwind but its CSS couldn't
	// be built, so the preview shows browser defaults.
	NoStyles bool `json:"noStyles"`
	// Routes are the app's page routes, offered for a case's route.
	Routes []string `json:"routes,omitempty"`
	// SetupFile is the app's preview setup file, for editing.
	SetupFile string `json:"setupFile,omitempty"`
}

// TargetView is one target's two pages ("" when that version has none).
type TargetView struct {
	Name       string   `json:"name"`
	Export     string   `json:"export,omitempty"`
	Reason     string   `json:"reason"`
	Old        string   `json:"old"`
	New        string   `json:"new"`
	Cases      []string `json:"cases"`
	HasContext bool     `json:"hasContext"`
	// Context is the wrapper the agent took from the page, for showing.
	Context string `json:"context"`
	// Libs are the target's elements from packages, and whether the cited
	// package code backs each one up.
	Libs []LibView `json:"libs"`
}

// Renderable lists the file types a preview is offered for.
func Renderable(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".vue", ".svelte", ".jsx", ".tsx", ".astro", ".html", ".htm", ".hbs", ".njk", ".erb", ".blade.php", ".twig", ".liquid":
		return true
	}
	return strings.HasSuffix(strings.ToLower(path), ".blade.php")
}

// Render builds both versions of every target with the project's CSS.
func Render(ctx context.Context, root string, d *Document, oldSrc, newSrc string, withContext bool) (*Rendered, error) {
	out := &Rendered{Flags: Check(root, d, oldSrc, newSrc)}
	var pages []string
	for _, t := range d.Targets {
		for _, v := range []*Version{t.Old, t.New} {
			if v != nil {
				pages = append(pages, v.Markup)
			}
		}
		if t.Context != "" {
			pages = append(pages, t.Context)
		}
	}
	css := ""
	st, err := FindStyles(root, d.Path, d.App, d.GlobalCSS)
	switch {
	case err != nil:
		out.StyleNote, out.NoStyles = err.Error(), true
	case st == nil:
		out.StyleNote = "No Tailwind setup found for this file, so only its own CSS is used."
	default:
		css, err = BuildCSS(ctx, root, st, pages)
		if err != nil {
			out.StyleNote, out.NoStyles = err.Error(), true
		} else {
			rel, _ := filepath.Rel(root, st.ConfigDir)
			out.StyleNote = "Styles from Tailwind " + st.Version + " in " + filepath.ToSlash(rel)
			if st.GlobalCSS != "" {
				g, _ := filepath.Rel(root, st.GlobalCSS)
				out.StyleNote += ", with " + filepath.ToSlash(g)
			}
			out.StyleNote += "."
		}
	}
	images := &imageResolver{root: root, file: d.Path}
	withImages := func(v *Version) *Version {
		if v == nil {
			return nil
		}
		return &Version{Markup: images.markup(v.Markup), CSS: images.css(v.CSS)}
	}
	for _, t := range d.Targets {
		shown := t
		shown.Context = images.markup(t.Context)
		view := TargetView{Name: t.Name, Reason: t.Reason, HasContext: t.Context != "", Context: t.Context, Libs: LibViews(root, d, t, oldSrc, newSrc)}
		for _, c := range t.Cases {
			view.Cases = append(view.Cases, c.Name)
		}
		if len(view.Cases) == 0 {
			view.Cases = []string{"default"}
		}
		view.Old = Page(shown, withImages(t.Old), css, withContext)
		view.New = Page(shown, withImages(t.New), css, withContext)
		out.Targets = append(out.Targets, view)
	}
	return out, nil
}
