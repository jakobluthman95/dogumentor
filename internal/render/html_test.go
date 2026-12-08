package render

import (
	"strings"
	"testing"
)

func TestToHTML(t *testing.T) {
	md := "# Title\n\n<toggle>\nMore\n\nHidden\n</toggle>\n\n<callout icon=\"💡\">\nTip\n</callout>\n\n- [x] done\n\n![shot](img/a.png)\n![web](https://x.io/b.png)\n![up](../../etc/passwd)\n\n<script>alert(1)</script>\n\n```go\nfunc main() {}\n```\n"
	out, err := ToHTML([]byte(md), "web/doc.md")
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	for _, want := range []string{
		`<h1 id="title">Title</h1>`,
		"<details><summary>More</summary>",
		"<blockquote>",
		`type="checkbox"`,
		`src="/doc-assets/web/img/a.png"`,
		`src="https://x.io/b.png"`,
		`class="chroma"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
	for _, bad := range []string{"<script", "/doc-assets/../", "/doc-assets/etc"} {
		if strings.Contains(got, bad) {
			t.Errorf("contains %s:\n%s", bad, got)
		}
	}
}

func TestHighlightCSSScopesBothThemes(t *testing.T) {
	css := HighlightCSS()
	for _, line := range strings.Split(css, "\n") {
		if strings.Contains(line, ".chroma") && !strings.Contains(line, ":root:not(.dark) .chroma") && !strings.Contains(line, ".dark .chroma") {
			t.Errorf("unscoped rule: %s", line)
		}
	}
	if !strings.Contains(css, ":root:not(.dark) .chroma .nx") {
		t.Error("light theme rules missing")
	}
}
