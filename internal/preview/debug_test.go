//go:build !dgmdebug

package preview

import (
	"strings"
	"testing"
)

func TestReleasePreviewsHaveNoDebugScript(t *testing.T) {
	p := Page(&Version{Markup: "<p>x</p>"}, "")
	if debugScript != "" || strings.Contains(p, "pv-debug-eval") || strings.Contains(p, "unsafe-eval") {
		t.Fatal("preview pages may only take code from the debug bridge in dgmdebug builds")
	}
}
