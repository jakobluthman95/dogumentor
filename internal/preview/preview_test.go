package preview

import (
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
	st, err := FindStyles(root, os.Getenv("DGM_PREVIEW_FILE"))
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
	got := r.markup(`<img src="~/assets/images/logo.svg" alt="Logo">` +
		`<img src='/img/hero.png' alt=""><img src="./pic.png" alt=""><img src="https://cdn.example/x.png" alt="">` +
		`<div style="background-image:url('../../public/img/hero.png')"></div><img src="../../../../../etc/passwd.png" alt="">`)
	for _, want := range []string{`src="data:image/svg+xml;base64,`, `src='data:image/png;base64,SU1H'`, `src="https://cdn.example/x.png"`, `url(data:image/png;base64,SU1H)`, `src="../../../../../etc/passwd.png"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
	if strings.Count(got, "data:") != 4 {
		t.Errorf("want 4 embedded images (alias, public, relative, style), and none from the internet or outside the repo:\n%s", got)
	}
}

func TestHTMLPagesAreSandboxed(t *testing.T) {
	r := RenderHTML(t.Context(), t.TempDir(), "a.html", "",
		`<html><head><style>.a{color:red}</style></head><body><button onclick="steal()">x</button><script>alert(1)</script></body></html>`)
	if len(r.Targets) != 1 || r.Targets[0].Old != "" {
		t.Fatalf("a new file has no old page: %+v", r.Targets)
	}
	p := r.Targets[0].New
	if strings.Contains(p, "alert(1)") || !strings.Contains(p, "script-src 'nonce-") {
		t.Fatal("scripts in the file must not run")
	}
	if !strings.Contains(p, "<button") || !strings.Contains(p, ".a{color:red}") || !strings.Contains(p, `[{"name":"default"}]`) {
		t.Fatalf("the body, styles or case are missing:\n%s", p)
	}
	if strings.Contains(Page(&Version{}, "</style><script>"), "</style><script>") {
		t.Fatal("CSS must be escaped")
	}
}

func TestFrameworkOf(t *testing.T) {
	react := map[string]bool{"react-dom": true}
	for file, want := range map[string]string{"A.vue": "vue", "A.tsx": "react", "A.svelte": "", "A.astro": ""} {
		if fw, why := FrameworkOf(file, react); fw != want || (fw == "") != (why != "") {
			t.Errorf("%s: %q, %q", file, fw, why)
		}
	}
}
