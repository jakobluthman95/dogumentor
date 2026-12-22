package preview

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTagsAcrossFormats(t *testing.T) {
	vue := `<script setup>
const a = 1 < 2
</script>
<template>
  <button :aria-label="label" @click="go" class="px-4" type="button">
    <img src="x.png" alt="Dog" />
  </button>
  <BaseButton v-bind="$attrs" />
</template>`
	tags := Tags(vue, true)
	var names []string
	for _, tg := range tags {
		names = append(names, tg.Name)
	}
	if strings.Join(names, ",") != "script,template,button,img,BaseButton" {
		t.Fatalf("tags %v", names)
	}
	btn := tags[2]
	if btn.Line != 5 {
		t.Fatalf("button line %d", btn.Line)
	}
	if a, _ := btn.Attr("aria-label"); !a.Bound {
		t.Fatal(":aria-label should be bound")
	}
	if _, ok := btn.Attr("on:click"); !ok {
		t.Fatal("@click should read as on:click")
	}
	if !tags[4].Spread {
		t.Fatal("v-bind spreads attributes")
	}

	jsx := `export const B = ({label}) => (
  <button aria-label={label} className="px-4" onClick={() => go()} {...rest}>
    {label}
  </button>
)`
	jt := Tags(jsx, false)
	if len(jt) != 1 || jt[0].Name != "button" || !jt[0].Spread {
		t.Fatalf("jsx tags %+v", jt)
	}
	if a, _ := jt[0].Attr("class"); a.Value != "px-4" {
		t.Fatalf("className should read as class, got %+v", jt[0].Attrs)
	}
}

func TestCheckFlagsInventedClassesAndA11yChanges(t *testing.T) {
	src := `<template>
  <div class="card">
    <button class="rounded px-4" aria-label="Book" type="button">Book</button>
    <img :alt="pet.name" :src="pet.photo" />
  </div>
</template>`
	d := &Document{Path: "Card.vue", Targets: []Target{{
		Name: "Card",
		New: &Version{Markup: `<div pv-line="2" class="card">
  <div pv-line="3" class="rounded px-4 shadow-xl" aria-label="Book">Book</div>
  <img pv-line="4" src="data:," role="presentation">
</div>`},
	}}}
	flags := Check(t.TempDir(), d, "", src)
	want := []string{`class "shadow-xl" isn't in the source`, "<div> in the preview is <button> in the source", "<img> is missing alt", "<img> has role"}
	got := ""
	for _, f := range flags {
		got += f.Message + "\n"
	}
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("missing flag %q in:\n%s", w, got)
		}
	}
}

func TestCheckAcceptsClassesFromSourcesAndComponents(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "ui"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "ui", "BaseButton.vue"), []byte(`<template><button :class="colors[variant]" type="button"><slot/></button></template>
<script setup>const colors = { primary: 'bg-buttons/primary/fill/default text-white' }</script>`), 0o644)
	page := `<template>
  <BaseButton variant="primary">Book</BaseButton>
</template>`
	d := &Document{Path: "Home.vue", Targets: []Target{{
		Name:    "Book button",
		Sources: []string{"ui/BaseButton.vue"},
		New:     &Version{Markup: `<button pv-line="2" class="bg-buttons/primary/fill/default text-white" type="button">Book</button>`},
	}}}
	if flags := Check(root, d, "", page); len(flags) != 0 {
		t.Fatalf("unexpected flags %+v", flags)
	}
	d.Targets[0].New.Markup = `<button pv-line="ui/BaseButton.vue:1" class="bg-buttons/primary/fill/default text-white">Book</button>`
	flags := Check(root, d, "", page)
	if len(flags) != 1 || !strings.Contains(flags[0].Message, "missing type") {
		t.Fatalf("want the missing type from BaseButton.vue, got %+v", flags)
	}
}

func TestPageIsSandboxed(t *testing.T) {
	p := Page(Target{Name: "x", Context: `<div class="max-w-md">{target}</div>`, Cases: []Case{{Name: "open", State: map[string]any{"open": true}}}},
		&Version{Markup: `<button onclick="steal()">x</button><script>alert(1)</script>`}, ".a{color:red}</style><script>", true)
	if strings.Contains(p, "alert(1)") {
		t.Fatal("scripts in markup must be removed")
	}
	if !strings.Contains(p, "script-src 'nonce-") || strings.Contains(p, "</style><script>") {
		t.Fatal("CSP nonce missing or style not escaped")
	}
	if !strings.Contains(p, `<div class="max-w-md"><button`) || !strings.Contains(p, `"open":true`) {
		t.Fatal("context or cases missing")
	}
}

func TestSaveLoadAndCurrent(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, "a.vue"), []byte("v1"), 0o644)
	d := &Document{Path: "a.vue", Skipped: "logic only"}
	if err := Save(root, d, time.Now()); !errors.Is(err, ErrNotRequested) {
		t.Fatalf("saved without a request: %v", err)
	}
	if err := Request(root, "a.vue", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := Save(root, d, time.Now().Add(3*time.Hour)); !errors.Is(err, ErrNotRequested) {
		t.Fatalf("saved after the request closed: %v", err)
	}
	if err := Save(root, d, time.Now()); err != nil {
		t.Fatal(err)
	}
	got, err := Load(root, "a.vue")
	if err != nil || got.Skipped != "logic only" || !got.Current("v1") || got.Current("v2") {
		t.Fatalf("got %+v, %v", got, err)
	}
	if err := Save(root, &Document{Path: "../x.vue", Skipped: "x"}, time.Now()); err == nil {
		t.Fatal("paths outside the repo must be refused")
	}
}

func TestInlineURLs(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "app", "fonts"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "app", "fonts", "a.woff2"), []byte("FONT"), 0o644)
	css := `@font-face{src:url('../fonts/a.woff2') format('woff2'), url("https://x/y.woff")}`
	out := InlineURLs(css, filepath.Join(root, "app", "css"), filepath.Join(root, "public"), root)
	if !strings.Contains(out, "data:font/woff2;base64,Rk9OVA==") || !strings.Contains(out, "https://x/y.woff") {
		t.Fatalf("got %s", out)
	}
}

func TestBuildCSSOnRealRepo(t *testing.T) {
	root := os.Getenv("DGM_PREVIEW_REPO")
	if root == "" {
		t.Skip("set DGM_PREVIEW_REPO to a repo with Tailwind installed")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	st, err := FindStyles(root, os.Getenv("DGM_PREVIEW_FILE"), os.Getenv("DGM_PREVIEW_APP"), "")
	if err != nil || st == nil {
		t.Fatalf("styles: %+v %v", st, err)
	}
	t.Logf("tailwind %s, config %s, css %s", st.Version, st.Config, st.GlobalCSS)
	start := time.Now()
	css, err := BuildCSS(t.Context(), root, st, []string{`<button class="rounded-full bg-buttons/primary/fill/default px-4 font-maison">Book</button>`})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("built %d bytes in %s", len(css), time.Since(start))
	if !strings.Contains(css, "bg-buttons\\/primary\\/fill\\/default") {
		t.Fatalf("theme class missing from CSS")
	}
	if !strings.Contains(css, "data:font/woff2") {
		t.Errorf("fonts weren't inlined")
	}
}

func TestCheckComponentUsePassesAttributesOn(t *testing.T) {
	page := `<template>
  <CheckIcon class="size-6" aria-hidden="true" />
</template>`
	d := &Document{Path: "Page.vue", Targets: []Target{{Name: "x", New: &Version{Markup: `<svg pv-line="2" class="size-6"></svg>`}}}}
	flags := Check(t.TempDir(), d, "", page)
	if len(flags) != 1 || !strings.Contains(flags[0].Message, "missing aria-hidden, which <CheckIcon> sets") {
		t.Fatalf("got %+v", flags)
	}
	d.Targets[0].New.Markup = `<svg pv-line="2" class="size-6" aria-hidden="true" role="img"></svg>`
	if flags := Check(t.TempDir(), d, "", page); len(flags) != 0 {
		t.Fatalf("extras from the component itself should pass: %+v", flags)
	}
}

func TestRenderSavedOnRealRepo(t *testing.T) {
	root, path := os.Getenv("DGM_PREVIEW_REPO"), os.Getenv("DGM_PREVIEW_DOC")
	if root == "" || path == "" {
		t.Skip("set DGM_PREVIEW_REPO and DGM_PREVIEW_DOC")
	}
	d, err := Load(root, path)
	if err != nil {
		t.Fatal(err)
	}
	cur, _ := os.ReadFile(filepath.Join(root, path))
	r, err := Render(t.Context(), root, d, "", string(cur), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(r.StyleNote)
	for _, f := range r.Flags {
		t.Logf("flag: %+v", f)
	}
	if out := os.Getenv("DGM_PREVIEW_OUT"); out != "" {
		_ = os.WriteFile(filepath.Join(out, "new.html"), []byte(r.Targets[0].New), 0o644)
		_ = os.WriteFile(filepath.Join(out, "old.html"), []byte(r.Targets[0].Old), 0o644)
	}
	if !strings.Contains(r.Targets[0].New, "text-text\\/success") {
		t.Fatal("the new version's classes should be in the CSS")
	}
}

func TestCheckFlagsElementsLeftOut(t *testing.T) {
	src := `<template>
  <p class="flex">
    <CheckIcon v-if="ok" class="size-6" />
    <PinIcon v-else class="size-6" />
    <span>{{ label }}</span>
  </p>
</template>`
	d := &Document{Path: "Label.vue", Targets: []Target{{Name: "x", New: &Version{Markup: `<p pv-line="2" class="flex">
  <svg pv-line="3" class="size-6"></svg>
  <span pv-show="!ok">PIN</span>
  <span pv-line="5">Licensed</span>
</p>`}}}}
	got := ""
	for _, f := range Check(t.TempDir(), d, "", src) {
		got += f.Message + "\n"
	}
	if !strings.Contains(got, "<PinIcon> on line 4 isn't in the preview") || !strings.Contains(got, "<span> has no pv-line") {
		t.Fatalf("got %s", got)
	}
}

func TestContextToggleChangesPage(t *testing.T) {
	tg := Target{Name: "x", Context: `<div class="max-w-md border">{target}</div>`}
	v := &Version{Markup: `<button class="w-full">x</button>`}
	if on, off := Page(tg, v, "", true), Page(tg, v, "", false); !strings.Contains(on, "max-w-md") || strings.Contains(off, "max-w-md") {
		t.Fatal("context should only wrap the markup when asked")
	}
}

func TestTagsNesting(t *testing.T) {
	src := `<template>
  <label>Email <input v-model="email" /></label>
  <button @click="go"><CloseIcon /></button>
  <img src="a.png">
  <p>after</p>
</template>`
	tags := Tags(src, true)
	byName := map[string]Tag{}
	for _, tg := range tags {
		byName[tg.Name] = tg
	}
	if !byName["input"].Within("label") || byName["p"].Within("label") {
		t.Fatalf("nesting wrong: %+v", tags)
	}
	if b := byName["button"]; !b.Closed || !strings.Contains(b.Inner, "CloseIcon") {
		t.Fatalf("button inner %+v", b)
	}
	if byName["p"].Within("img") {
		t.Fatal("void elements don't contain anything")
	}
}

func TestImagesInMarkup(t *testing.T) {
	root := t.TempDir()
	for _, f := range []string{"apps/web/app/assets/images/logo.svg", "apps/web/public/img/hero.png", "apps/web/app/components/pic.png"} {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(root, f)), 0o755)
		_ = os.WriteFile(filepath.Join(root, f), []byte("IMG"), 0o644)
	}
	r := &imageResolver{root: root, file: "apps/web/app/components/Card.vue"}
	got := r.markup(`<img src="pv:avatar:2" alt=""><img src="~/assets/images/logo.svg" alt="Logo">` +
		`<img src='/img/hero.png' alt=""><img src="./pic.png" alt=""><img src="https://cdn.example/x.png" alt="">` +
		`<div style="background-image:url('../../public/img/hero.png')"></div><img src="../../../../../etc/passwd.png" alt="">`)
	for _, want := range []string{`src="data:image/svg+xml;base64,`, `src='data:image/png;base64,SU1H'`, `src="https://cdn.example/x.png"`, `url(data:image/png;base64,SU1H)`, `src="../../../../../etc/passwd.png"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
	if strings.Count(got, "data:") != 5 {
		t.Errorf("want 5 embedded images (sample, alias, public, relative, style), and none from the internet or outside the repo:\n%s", got)
	}
}

func TestCheckComparesSVGShapes(t *testing.T) {
	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, "Placeholder.vue"), []byte(`<template>
  <svg class="h-16 w-auto" viewBox="0 0 56 56">
    <g clip-path="url(#c)"><rect width="56" height="56" rx="12" /><path d="M0 0L56 56" /></g>
    <defs><clipPath id="c"><rect width="56" height="56" rx="12" /></clipPath></defs>
  </svg>
</template>`), 0o644)
	d := &Document{Path: "Card.vue", Targets: []Target{{Name: "x", New: &Version{Markup: `<svg pv-line="Placeholder.vue:2" class="h-16 w-auto" viewBox="0 0 56 56"><circle cx="28" cy="28" r="28" /></svg>`}}}}
	flags := Check(root, d, "", "<template></template>")
	if len(flags) != 1 || !strings.Contains(flags[0].Message, "draws 1 circle, but the source draws 1 path, 1 rect") {
		t.Fatalf("got %+v", flags)
	}
	d.Targets[0].New.Markup = `<svg pv-line="Placeholder.vue:2" class="h-16 w-auto" viewBox="0 0 56 56"><g><rect width="56" height="56" rx="12" /><path d="M0 0L56 56" /></g></svg>`
	if flags := Check(root, d, "", "<template></template>"); len(flags) != 0 {
		t.Fatalf("a copied drawing should pass: %+v", flags)
	}
}

func TestCheckPvUse(t *testing.T) {
	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, "Placeholder.vue"), []byte("<template>\n  <svg class=\"h-16\" :alt=\"alt\"><rect /></svg>\n</template>"), 0o644)
	page := "<template>\n  <Placeholder aria-hidden=\"true\" />\n</template>"
	mk := func(attrs string) *Document {
		return &Document{Path: "Card.vue", Targets: []Target{{Name: "x", New: &Version{Markup: `<svg pv-line="Placeholder.vue:2" pv-use="2" class="h-16" ` + attrs + `><rect /></svg>`}}}}
	}
	if flags := Check(root, mk(`alt="" aria-hidden="true"`), "", page); len(flags) != 0 {
		t.Fatalf("attributes from the use should be expected: %+v", flags)
	}
	flags := Check(root, mk(`alt=""`), "", page)
	if len(flags) != 1 || !strings.Contains(flags[0].Message, "missing aria-hidden, which <Placeholder> sets") {
		t.Fatalf("got %+v", flags)
	}
}

func TestDeclaresProp(t *testing.T) {
	cases := []struct {
		src, name string
		want      bool
	}{
		{"const p = defineProps<{\n  src: string;\n  alt?: string;\n}>()", "alt", true},
		{"const p = defineProps<{ src: string }>()", "alt", false},
		{"defineProps({ alt: String, size: { type: String } })", "alt", true},
		{"export default { props: ['alt', 'src'] }", "alt", true},
		{"export const Img = ({ src, alt }: Props) => <img src={src} alt={alt} />", "alt", true},
		{"export function Img({ src }) { return <img /> }", "alt", false},
		{"defineProps<{ ariaLabel: string }>()", "aria-label", false},
	}
	for _, c := range cases {
		if got := declaresProp(c.src, c.name); got != c.want {
			t.Errorf("declaresProp(%q, %q) = %v", c.src, c.name, got)
		}
	}
}

func TestCheckFlagsChildComponentsLeftOut(t *testing.T) {
	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, "Langs.vue"), []byte(`<template>
  <div>
    <div class="text-sm">Also speaks</div>
    <div class="flex">
      <TagPill v-for="l in langs">{{ l }}</TagPill>
    </div>
  </div>
</template>`), 0o644)
	page := "<template>\n  <Langs :langs=\"x\" />\n</template>"
	d := &Document{Path: "Page.vue", Targets: []Target{{Name: "x", New: &Version{Markup: `<div pv-line="Langs.vue:2" pv-use="2"><div pv-line="Langs.vue:3" class="text-sm">Also speaks</div><div pv-line="Langs.vue:4" class="flex"><span>Spanish</span></div></div>`}}}}
	got := ""
	for _, f := range Check(root, d, "", page) {
		got += f.Message + "\n"
	}
	for _, want := range []string{"<span> has no pv-line", "<TagPill> on line 5 of Langs.vue isn't in the preview"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestCheckFlagsMissingParents(t *testing.T) {
	parentFlags := func(src, markup, context string) []string {
		d := &Document{Path: "a.vue", Targets: []Target{{Name: "t", New: &Version{Markup: markup}, Context: context}}}
		var out []string
		for _, f := range Check(t.TempDir(), d, "", src) {
			if f.Kind == FlagParent {
				out = append(out, f.Message)
			}
		}
		return out
	}
	inList := "<template>\n  <ul class=\"x\">\n    <li class=\"y\">A</li>\n  </ul>\n</template>"
	if got := parentFlags(inList, `<li pv-line="3" class="y">A</li>`, ""); len(got) != 1 || !strings.Contains(got[0], "The code has one") {
		t.Fatalf("li without its ul: %v", got)
	}
	if got := parentFlags(inList, `<li pv-line="3" class="y">A</li>`, `<ul class="x">{target}</ul>`); len(got) != 0 {
		t.Fatalf("li inside ul from context: %v", got)
	}
	atRoot := "<template>\n  <li class=\"y\">A</li>\n</template>"
	if got := parentFlags(atRoot, `<li pv-line="2" class="y">A</li>`, ""); len(got) != 1 || !strings.Contains(got[0], "where the component is used") {
		t.Fatalf("li at the component's root: %v", got)
	}
	realBug := "<template>\n  <div class=\"x\">\n    <li class=\"y\">A</li>\n  </div>\n</template>"
	if got := parentFlags(realBug, `<div pv-line="2" class="x"><li pv-line="3" class="y">A</li></div>`, ""); len(got) != 0 {
		t.Fatalf("li in a div in the code too is a real problem, not the preview's: %v", got)
	}
	rendersAs := "<template>\n  <TransitionRoot as=\"ul\" :show=\"true\">\n    <li class=\"y\">A</li>\n  </TransitionRoot>\n</template>"
	if got := parentFlags(rendersAs, `<li pv-line="3" class="y">A</li>`, ""); len(got) != 1 || !strings.Contains(got[0], "The code has one") {
		t.Fatalf("li in a component that renders as ul: %v", got)
	}
	tabs := "<template>\n  <div role=\"tablist\">\n    <button role=\"tab\">A</button>\n  </div>\n</template>"
	if got := parentFlags(tabs, `<button pv-line="3" role="tab">A</button>`, ""); len(got) != 1 || !strings.Contains(got[0], "tablist") {
		t.Fatalf("tab without its tablist: %v", got)
	}
}

func TestCheckContextAgainstTheCode(t *testing.T) {
	src := "<template>\n  <div class=\"pb-6 max-w-md\">\n    <TransitionRoot as=\"ul\" class=\"divide-y\">\n      <li class=\"y\">A</li>\n    </TransitionRoot>\n  </div>\n</template>"
	contextFlags := func(context string) []string {
		d := &Document{Path: "a.vue", Targets: []Target{{Name: "t", New: &Version{Markup: `<li pv-line="4" class="y">A</li>`}, Context: context}}}
		var out []string
		for _, f := range Check(t.TempDir(), d, "", src) {
			if f.Kind == FlagContext {
				out = append(out, f.Message)
			}
		}
		return out
	}
	if got := contextFlags(""); len(got) != 2 || !strings.Contains(got[0], `"divide-y"`) || !strings.Contains(got[1], `"pb-6", "max-w-md"`) {
		t.Fatalf("no context: %v", got)
	}
	if got := contextFlags(`<div class="pb-6 max-w-md"><ul class="divide-y">{target}</ul></div>`); len(got) != 0 {
		t.Fatalf("full context: %v", got)
	}
	if got := contextFlags(`<div class="pb-6 max-w-md max-w-screen-xl"><ul class="divide-y">{target}</ul></div>`); len(got) != 1 || !strings.Contains(got[0], `"max-w-screen-xl" in the context isn't in the source`) {
		t.Fatalf("made-up class: %v", got)
	}
}
