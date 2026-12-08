package render

import (
	"bytes"
	"net/url"
	"path"
	"strings"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// AssetPrefix is the URL path under which the desktop app serves files from
// the docs folder, so relative images in a doc resolve.
const AssetPrefix = "/doc-assets/"

var htmlPolicy = func() *bluemonday.Policy {
	p := bluemonday.UGCPolicy()
	p.AllowElements("details", "summary", "ins")
	p.AllowAttrs("class").OnElements("pre", "code", "span", "div")
	p.AllowAttrs("id").OnElements("h1", "h2", "h3", "h4", "h5", "h6")
	p.AllowAttrs("type", "checked", "disabled").OnElements("input")
	p.AllowAttrs("align").OnElements("th", "td")
	return p
}()

// ToHTML renders a doc as sanitized HTML for the desktop app. rel is the doc's
// path relative to the docs folder; relative links and images resolve against
// it. Notion-flavored Markdown is converted the same way as for a gist.
func ToHTML(md []byte, rel string) ([]byte, error) {
	md = ForGist(md)
	gm := goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
			highlighting.NewHighlighting(highlighting.WithFormatOptions(chromahtml.WithClasses(true))),
		),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(),
			parser.WithASTTransformers(util.Prioritized(assetLinks{base: path.Dir(toSlash(rel))}, 100)),
		),
		goldmark.WithRendererOptions(html.WithUnsafe()),
	)
	var buf bytes.Buffer
	if err := gm.Convert(md, &buf); err != nil {
		return nil, err
	}
	return htmlPolicy.SanitizeBytes(buf.Bytes()), nil
}

// HighlightCSS returns the CSS for code highlighting: light by default, dark
// inside an element with the "dark" class. Each theme is scoped to its own
// mode so a token only one theme colours never leaks into the other.
func HighlightCSS() string {
	return themeCSS("github", ":root:not(.dark)") + "\n" + themeCSS("github-dark", ".dark")
}

func themeCSS(style, scope string) string {
	var b bytes.Buffer
	_ = chromahtml.New(chromahtml.WithClasses(true)).WriteCSS(&b, styles.Get(style))
	var out strings.Builder
	for _, line := range strings.Split(b.String(), "\n") {
		if strings.Contains(line, " .bg {") {
			continue
		}
		out.WriteString(strings.ReplaceAll(line, ".chroma", scope+" .chroma"))
		out.WriteString("\n")
	}
	return out.String()
}

func toSlash(p string) string { return strings.ReplaceAll(p, "\\", "/") }

// assetLinks points relative image sources at AssetPrefix.
type assetLinks struct{ base string }

func (a assetLinks) Transform(doc *ast.Document, _ text.Reader, _ parser.Context) {
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if img, ok := n.(*ast.Image); ok {
			if dest, ok := assetURL(a.base, string(img.Destination)); ok {
				img.Destination = []byte(dest)
			}
		}
		return ast.WalkContinue, nil
	})
}

func assetURL(base, dest string) (string, bool) {
	if dest == "" || strings.HasPrefix(dest, "/") || strings.HasPrefix(dest, "#") {
		return "", false
	}
	if u, err := url.Parse(dest); err != nil || u.Scheme != "" || u.Host != "" {
		return "", false
	}
	p := path.Clean(path.Join(base, dest))
	if p == ".." || strings.HasPrefix(p, "../") {
		return "", false
	}
	return AssetPrefix + p, true
}
