package preview

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"regexp"
	"strings"
)

//go:embed runtime.js
var runtimeJS string

// debugScript is only set in local builds with the dgmdebug tag
// (debug_dgmdebug.go): it lets the app's debug bridge run code inside
// preview pages. Release builds never have it.
var debugScript string

// Version is an HTML file's body and own CSS in one version.
type Version struct {
	Markup string
	CSS    string
}

// Page is one version of an HTML file: a full document for a sandboxed
// iframe. Only Dogumentor's runtime may run in it.
func Page(v *Version, css string) string {
	if v == nil {
		return ""
	}
	nonce := newNonce()
	var b strings.Builder
	b.WriteString("<!doctype html><html><head><meta charset=\"utf-8\">")
	b.WriteString(`<meta name="viewport" content="width=device-width, initial-scale=1">`)
	scriptSrc := "'nonce-" + nonce + "'"
	if debugScript != "" {
		scriptSrc += " 'unsafe-eval'"
	}
	b.WriteString(`<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:; font-src data:; script-src ` + scriptSrc + `">`)
	b.WriteString("<style>")
	b.WriteString(safeStyle(css))
	b.WriteString("\n")
	b.WriteString(safeStyle(v.CSS))
	b.WriteString("\n#pv-root{padding:16px}</style></head><body><div id=\"pv-root\">")
	b.WriteString(stripScripts(v.Markup))
	b.WriteString(`</div><script type="application/json" id="pv-cases">`)
	b.WriteString(`[{"name":"default"}]</script><script nonce="` + nonce + `">`)
	b.WriteString(runtimeJS)
	if debugScript != "" {
		b.WriteString("</script><script nonce=\"" + nonce + "\">")
		b.WriteString(debugScript)
	}
	b.WriteString("</script></body></html>")
	return b.String()
}

var scriptRe = regexp.MustCompile(`(?is)<script\b.*?</script\s*>`)

func stripScripts(s string) string { return scriptRe.ReplaceAllString(s, "") }

func safeStyle(css string) string {
	return strings.ReplaceAll(css, "</style", `<\/style`)
}

func newNonce() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

var bodyRe = regexp.MustCompile(`(?is)<body[^>]*>(.*)</body>`)

// htmlVersion takes the body and styles from an HTML file's source.
func htmlVersion(src string) *Version {
	if src == "" {
		return nil
	}
	body := src
	if m := bodyRe.FindStringSubmatch(src); m != nil {
		body = m[1]
	}
	return &Version{Markup: body, CSS: inlineStyles(src)}
}

var styleRe = regexp.MustCompile(`(?is)<style[^>]*>(.*?)</style>`)

func inlineStyles(src string) string {
	var out []string
	for _, m := range styleRe.FindAllStringSubmatch(src, -1) {
		out = append(out, m[1])
	}
	return strings.Join(out, "\n")
}
