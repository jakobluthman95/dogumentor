package preview

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
)

//go:embed runtime.js
var runtimeJS string

// debugScript is only set in local builds with the dgmdebug tag
// (debug_dgmdebug.go): it lets the app's debug bridge run code inside
// preview pages. Release builds never have it.
var debugScript string

// Page is one rendered version of a target: a full HTML document for a
// sandboxed iframe. Only Dogumentor's runtime may run in it.
func Page(t Target, v *Version, css string, withContext bool) string {
	if v == nil {
		return ""
	}
	nonce := newNonce()
	markup := v.Markup
	if withContext && t.Context != "" {
		markup = strings.Replace(t.Context, "{target}", markup, 1)
	}
	cases := t.Cases
	if len(cases) == 0 {
		cases = []Case{{Name: "default"}}
	}
	data, _ := json.Marshal(cases)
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
	b.WriteString(stripScripts(markup))
	b.WriteString(`</div><script type="application/json" id="pv-cases">`)
	b.WriteString(strings.ReplaceAll(string(data), "</", `<\/`))
	b.WriteString(`</script><script nonce="` + nonce + `">`)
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

// HTMLDocument turns a plain .html file into a document with one target,
// for previews that need no agent.
func HTMLDocument(path, oldSrc, newSrc string) *Document {
	pick := func(src string) *Version {
		if src == "" {
			return nil
		}
		body := src
		if m := bodyRe.FindStringSubmatch(src); m != nil {
			body = m[1]
		}
		return &Version{Markup: body, CSS: inlineStyles(src)}
	}
	return &Document{Path: path, Targets: []Target{{Name: "Page", Old: pick(oldSrc), New: pick(newSrc)}}}
}

var styleRe = regexp.MustCompile(`(?is)<style[^>]*>(.*?)</style>`)

func inlineStyles(src string) string {
	var out []string
	for _, m := range styleRe.FindAllStringSubmatch(src, -1) {
		out = append(out, m[1])
	}
	return strings.Join(out, "\n")
}
