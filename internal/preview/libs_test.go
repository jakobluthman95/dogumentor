package preview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const libCode = `import { h, defineComponent } from "vue";
export const Trigger = defineComponent({ setup(props, { slots }) { return () => h("button", { type: "button", role: "combobox", "aria-expanded": open.value, "aria-controls": id, "data-state": open.value ? "open" : "closed" }, slots.default?.()) } });
export const Content = defineComponent({ setup() { return () => h("div", { role: "listbox" }, [h("span", { class: "sr-only" }, "Options")]) } });
`

const libApp = `<template>
  <SelectTrigger class="w-full" />
</template>
<script setup>
import { Trigger as SelectTrigger } from "pkg-x";
</script>
`

func libRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("package.json", `{"dependencies":{"pkg-auto":"1.0.0"}}`)
	write("node_modules/pkg-x/package.json", `{"name":"pkg-x"}`)
	write("node_modules/pkg-x/dist/index.js", libCode)
	write("node_modules/pkg-auto/package.json", `{"name":"pkg-auto"}`)
	write("node_modules/.pnpm/pkg-x@1.0.0/node_modules/pkg-x/dist/min.js", `var a=1;function r(){return h("button",{role:"combobox","aria-expanded":o})}`)
	write("App.vue", libApp)
	return root
}

const goodTrigger = `<button pv-lib="t" pv-use="2" type="button" role="combobox" aria-expanded="false" aria-controls="lb" data-state="closed" class="w-full">Pick</button>`

func triggerLib() Lib {
	return Lib{ID: "t", Package: "pkg-x", File: "node_modules/pkg-x/dist/index.js", Line: 2, Tag: "button",
		Attrs: []string{"role", "aria-expanded", "aria-controls", "data-state"}}
}

func libFlags(root string, markup string, libs ...Lib) []Flag {
	d := &Document{Path: "App.vue", Targets: []Target{{Name: "Select", New: &Version{Markup: markup}, Libs: libs}}}
	src, _ := os.ReadFile(filepath.Join(root, "App.vue"))
	var out []Flag
	for _, f := range Check(root, d, "", string(src)) {
		if f.Kind == FlagLib || strings.Contains(f.Message, "pv-line") {
			out = append(out, f)
		}
	}
	return out
}

func wantFlag(t *testing.T, flags []Flag, part string) {
	t.Helper()
	for _, f := range flags {
		if strings.Contains(f.Message, part) {
			return
		}
	}
	t.Errorf("no flag with %q in %v", part, flags)
}

func TestLibBackedByPackageCode(t *testing.T) {
	root := libRepo(t)
	if flags := libFlags(root, goodTrigger, triggerLib()); len(flags) != 0 {
		t.Fatalf("an element matching the cited code shouldn't be flagged: %v", flags)
	}
	d := &Document{Path: "App.vue", Targets: []Target{{Name: "Select", New: &Version{Markup: goodTrigger}, Libs: []Lib{triggerLib()}}}}
	v := LibViews(root, d, d.Targets[0], "", libApp)
	if len(v) != 1 || !v[0].Checked || v[0].Package != "pkg-x" {
		t.Errorf("views = %+v", v)
	}
}

func TestLibLeavingOutWhatTheCodeSets(t *testing.T) {
	root := libRepo(t)
	l := triggerLib()
	l.Attrs = []string{"role", "aria-expanded"}
	flags := libFlags(root, strings.Replace(goodTrigger, ` aria-controls="lb" data-state="closed"`, "", 1), l)
	wantFlag(t, flags, "also sets aria-controls")
	wantFlag(t, flags, "also sets data-state")
}

func TestLibClaimsTheCodeDoesntBackUp(t *testing.T) {
	root := libRepo(t)
	wantFlag(t, libFlags(root, strings.Replace(strings.Replace(goodTrigger, "<button", "<div", 1), "</button>", "</div>", 1), triggerLib()), "should be <button>")

	l := triggerLib()
	l.Tag, l.Attrs = "a", append(l.Attrs, "aria-haspopup")
	flags := libFlags(root, strings.Replace(strings.Replace(goodTrigger, "<button", `<a aria-haspopup="listbox"`, 1), "</button>", "</a>", 1), l)
	wantFlag(t, flags, "doesn't create a <a>")
	wantFlag(t, flags, "doesn't set aria-haspopup")

	missing := triggerLib()
	wantFlag(t, libFlags(root, strings.Replace(goodTrigger, ` aria-controls="lb"`, "", 1), missing), "leaves out aria-controls, which pkg-x sets")

	d := &Document{Path: "App.vue", Targets: []Target{{Name: "Select", New: &Version{Markup: strings.Replace(goodTrigger, ` aria-controls="lb"`, "", 1)}, Libs: []Lib{missing}}}}
	if v := LibViews(root, d, d.Targets[0], "", libApp); v[0].Checked {
		t.Error("a flagged element shouldn't show as checked")
	}
}

func TestLibCitingTheWrongPlace(t *testing.T) {
	root := libRepo(t)
	outside := triggerLib()
	outside.File = "App.vue"
	wantFlag(t, libFlags(root, goodTrigger, outside), "isn't a file of pkg-x")

	none := triggerLib()
	none.File, none.Line = "", 0
	wantFlag(t, libFlags(root, goodTrigger, none), "cite where pkg-x creates it")

	gone := triggerLib()
	gone.Package, gone.File, gone.Line = "pkg-missing", "", 0
	flags := libFlags(root, goodTrigger, gone)
	wantFlag(t, flags, "pkg-missing isn't installed")
	wantFlag(t, flags, "doesn't import pkg-missing")

	wide := Lib{ID: "t", Package: "pkg-x", File: "node_modules/pkg-x/dist/index.js", Line: 3, Tag: "div", Attrs: []string{"role"}}
	wantFlag(t, libFlags(root, `<div pv-lib="t" role="listbox"></div>`, wide), "also creates a <span>")

	wantFlag(t, libFlags(root, `<button pv-lib="nope">x</button>`, triggerLib()), `the target's libs have no "nope"`)
	wantFlag(t, libFlags(root, `<button pv-line="2">x</button>`, triggerLib()), `lib "t" isn't used`)
}

func TestLibMinifiedPnpmAndAutoRegistered(t *testing.T) {
	root := libRepo(t)
	code := `var a=1;function r(){return h("button",{role:"combobox","aria-expanded":o})}`
	min := Lib{ID: "t", Package: "pkg-x", File: "node_modules/.pnpm/pkg-x@1.0.0/node_modules/pkg-x/dist/min.js",
		At: strings.Index(code, "h("), Until: len(code), Tag: "button", Attrs: []string{"role", "aria-expanded"}}
	if flags := libFlags(root, `<button pv-lib="t" role="combobox" aria-expanded="false">x</button>`, min); len(flags) != 0 {
		t.Errorf("minified code in pnpm's store should be checked by byte offsets: %v", flags)
	}
	auto := Lib{ID: "t", Package: "pkg-auto", Tag: "button"}
	for _, f := range libFlags(root, `<button pv-lib="t">x</button>`, auto) {
		if strings.Contains(f.Message, "doesn't import") {
			t.Errorf("a package the project depends on counts, for components it registers itself: %v", f)
		}
	}
}

func TestValidateLibs(t *testing.T) {
	d := &Document{Path: "App.vue", Targets: []Target{{Name: "x", New: &Version{Markup: "<b></b>"}, Libs: []Lib{{ID: "a", Package: "p", Tag: "b"}, {ID: "a", Package: "p", Tag: "b"}}}}}
	if err := d.Validate(); err == nil || !strings.Contains(err.Error(), "used twice") {
		t.Errorf("duplicate lib ids should be refused, got %v", err)
	}
	d.Targets[0].Libs = []Lib{{ID: "a"}}
	if err := d.Validate(); err == nil {
		t.Error("a lib without package and tag should be refused")
	}
}

func TestLibOptionalAttrs(t *testing.T) {
	root := libRepo(t)
	l := triggerLib()
	l.Attrs = []string{"role", "aria-expanded", "data-state"}
	l.Optional = []string{"aria-controls"}
	if flags := libFlags(root, strings.Replace(goodTrigger, ` aria-controls="lb"`, "", 1), l); len(flags) != 0 {
		t.Errorf("an attribute the code sets only in some states may be left out: %v", flags)
	}
	l.Optional = []string{"aria-controls", "aria-busy"}
	wantFlag(t, libFlags(root, goodTrigger, l), "doesn't set aria-busy")
}
