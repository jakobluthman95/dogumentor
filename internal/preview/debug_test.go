//go:build !dgmdebug

package preview

import (
	"strings"
	"testing"
)

func TestReleasePreviewsHaveNoDebugScript(t *testing.T) {
	p := Page(Target{Name: "x"}, &Version{Markup: "<p>x</p>"}, "", false)
	if debugScript != "" || strings.Contains(p, "pv-debug-eval") || strings.Contains(p, "unsafe-eval") {
		t.Fatal("preview pages may only take code from the debug bridge in dgmdebug builds")
	}
}
