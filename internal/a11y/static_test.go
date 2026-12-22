package a11y

import (
	"strings"
	"testing"
)

func rules(fs []Finding) string {
	var out []string
	for _, f := range fs {
		s := f.Rule
		if f.Existing {
			s += "(existing)"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func TestStaticRules(t *testing.T) {
	src := `<template>
  <img src="a.png">
  <img src="b.png" alt="">
  <div @click="open">Open</div>
  <div role="button" tabindex="0" @click="open">Open</div>
  <button tabindex="3">Go</button>
  <input placeholder="Email">
  <label>Name <input v-model="name"></label>
  <label for="age">Age</label><input id="age">
  <button @click="close"><CloseIcon /></button>
  <button aria-label="Close" @click="close"><CloseIcon /></button>
  <button>{{ label }}</button>
  <span aria-lable="x" role="buton">x</span>
  <a href="/x" aria-hidden="true">x</a>
  <iframe src="x"></iframe>
  <BaseButton @click="go" />
</template>`
	got := rules(Check("A.vue", "", src))
	want := "static-img-alt static-click-no-key static-click-no-key static-positive-tabindex static-control-label " +
		"static-button-name static-aria-unknown static-role-unknown static-aria-hidden-focusable static-iframe-title"
	if got != want {
		t.Fatalf("\n got: %s\nwant: %s", got, want)
	}
}

func TestOnlyChangedLinesAndExisting(t *testing.T) {
	old := `<template>
  <img src="a.png">
  <p>text</p>
</template>`
	now := `<template>
  <img src="a.png">
  <p>text</p>
  <img src="b.png">
</template>`
	fs := Check("A.vue", old, now)
	if len(fs) != 1 || fs[0].Line != 4 || fs[0].Existing {
		t.Fatalf("only the new image should be reported: %+v", fs)
	}
	moved := `<template>
  <p>text</p>
  <div><img src="a.png"></div>
</template>`
	fs = Check("A.vue", old, moved)
	if rules(fs) != "static-img-alt(existing)" {
		t.Fatalf("a moved image keeps its old problem: %+v", fs)
	}
}

func TestJSX(t *testing.T) {
	src := `export const X = () => (
  <div onClick={go} className="p-4">
    <img src={a} />
  </div>
)`
	if got := rules(Check("X.tsx", "", src)); got != "static-click-no-key static-img-alt" {
		t.Fatalf("got %s", got)
	}
}

func TestSpreadAttributesMaySupplyTheName(t *testing.T) {
	src := `<template>
  <input v-bind="$attrs" />
  <img v-bind="{ ...$attrs }" :src="src">
</template>`
	if got := rules(Check("A.vue", "", src)); got != "" {
		t.Fatalf("attributes passed on in bulk may hold the label: %s", got)
	}
}

func TestEveryRuleIsListed(t *testing.T) {
	listed := map[string]bool{}
	for _, r := range Rules {
		listed[r.ID] = true
	}
	src := `<template><img><div @click="a"></div><input><button></button><span aria-x="1" role="x"></span><a href="/" aria-hidden="true">x</a><b tabindex="2" autofocus></b><iframe></iframe></template>`
	for _, f := range Check("A.vue", "", src) {
		if !listed[f.Rule] {
			t.Errorf("rule %s isn't in Rules", f.Rule)
		}
	}
}
