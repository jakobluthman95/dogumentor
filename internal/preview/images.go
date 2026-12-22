package preview

import (
	"encoding/base64"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Sample images stand in for content that comes from data at runtime,
// such as avatars and pet photos: src="pv:avatar", "pv:avatar:2",
// "pv:pet", "pv:photo" or "pv:logo".
var sampleTones = [][2]string{
	{"#F4D9C6", "#B5714B"}, {"#D7E6F4", "#4A73A8"}, {"#E3EBD5", "#6B8A3E"}, {"#EEDCEB", "#8E4F86"}, {"#F6E7C8", "#A3782A"},
}

func svgURI(svg string) string {
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
}

func sampleImage(name string) (string, bool) {
	kind, n := name, 0
	if i := strings.IndexByte(name, ':'); i >= 0 {
		kind = name[:i]
		n, _ = strconv.Atoi(name[i+1:])
	}
	if n < 1 {
		n = 1
	}
	bg, fg := sampleTones[(n-1)%len(sampleTones)][0], sampleTones[(n-1)%len(sampleTones)][1]
	switch kind {
	case "avatar":
		return svgURI(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 120" width="240" height="240">`+
			`<rect width="120" height="120" fill="%s"/>`+
			`<circle cx="60" cy="47" r="22" fill="%s"/>`+
			`<path d="M18 120c3-25 20-38 42-38s39 13 42 38z" fill="%s"/></svg>`, bg, fg, fg)), true
	case "pet":
		return svgURI(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 120" width="240" height="240">`+
			`<rect width="120" height="120" fill="%s"/>`+
			`<ellipse cx="38" cy="44" rx="12" ry="22" transform="rotate(-20 38 44)" fill="%s"/>`+
			`<ellipse cx="82" cy="44" rx="12" ry="22" transform="rotate(20 82 44)" fill="%s"/>`+
			`<circle cx="60" cy="62" r="28" fill="%s" opacity=".85"/>`+
			`<circle cx="50" cy="58" r="3.5" fill="#222"/><circle cx="70" cy="58" r="3.5" fill="#222"/>`+
			`<ellipse cx="60" cy="72" rx="6" ry="4.5" fill="#222"/>`+
			`<path d="M30 120c4-18 15-26 30-26s26 8 30 26z" fill="%s"/></svg>`, bg, fg, fg, fg, fg)), true
	case "photo":
		return svgURI(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 320 200" width="640" height="400">`+
			`<rect width="320" height="200" fill="%s"/>`+
			`<circle cx="250" cy="55" r="22" fill="#fff" opacity=".8"/>`+
			`<path d="M0 200l90-90 60 55 45-35 125 70z" fill="%s"/>`+
			`<path d="M0 200l70-50 80 50z" fill="%s" opacity=".7"/></svg>`, bg, fg, fg)), true
	case "logo":
		return svgURI(fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 160 48" width="320" height="96">`+
			`<rect x="2" y="6" width="36" height="36" rx="10" fill="%s"/>`+
			`<rect x="50" y="14" width="100" height="10" rx="5" fill="%s"/>`+
			`<rect x="50" y="30" width="64" height="7" rx="3.5" fill="%s" opacity=".5"/></svg>`, fg, fg, fg)), true
	}
	return "", false
}

var (
	srcAttrRe = regexp.MustCompile(`(?i)(\s(?:src|poster|href|xlink:href)=)(?:"([^"]*)"|'([^']*)')`)
	srcsetRe  = regexp.MustCompile(`(?i)(\ssrcset=)(?:"([^"]*)"|'([^']*)')`)
	styleRe2  = regexp.MustCompile(`(?i)(\sstyle=)(?:"([^"]*)"|'([^']*)')`)
)

// replaceAttr rewrites the value of each attribute re matches, keeping
// its quotes.
func replaceAttr(re *regexp.Regexp, m string, fn func(string) string) string {
	return re.ReplaceAllStringFunc(m, func(s string) string {
		p := re.FindStringSubmatch(s)
		if strings.HasSuffix(s, "'") && !strings.HasSuffix(s, `"`) {
			return p[1] + "'" + fn(p[3]) + "'"
		}
		return p[1] + `"` + fn(p[2]) + `"`
	})
}

// imageResolver turns image references in preview markup into data URIs:
// sample images (pv:…) and image files from the repo. Anything else,
// such as a URL on the internet, is left as is and won't load.
type imageResolver struct {
	root, file string
	total      int
}

func (r *imageResolver) resolve(ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
	if name, ok := strings.CutPrefix(ref, "pv:"); ok {
		return sampleImage(name)
	}
	if ref == "" || strings.HasPrefix(ref, "data:") || strings.Contains(ref, "://") || strings.HasPrefix(ref, "#") || strings.HasPrefix(ref, "//") {
		return "", false
	}
	ref = strings.SplitN(strings.SplitN(ref, "?", 2)[0], "#", 2)[0]
	if !isImage(ref) {
		return "", false
	}
	for _, cand := range r.candidates(ref) {
		abs, ok := inside(r.root, cand)
		if !ok {
			continue
		}
		b, err := os.ReadFile(abs)
		if err != nil || len(b) > maxInline || r.total+len(b) > 4*maxInline {
			continue
		}
		r.total += len(b)
		typ := mime.TypeByExtension(strings.ToLower(filepath.Ext(abs)))
		if strings.EqualFold(filepath.Ext(abs), ".svg") {
			typ = "image/svg+xml"
		}
		return "data:" + typ + ";base64," + base64.StdEncoding.EncodeToString(b), true
	}
	return "", false
}

func isImage(ref string) bool {
	switch strings.ToLower(filepath.Ext(ref)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif", ".svg", ".ico", ".bmp":
		return true
	}
	return false
}

// candidates lists repo-relative paths a reference may point to: relative
// to the file, an alias (~/, @/, ~~/, @@/) from one of its parent
// folders, or a public folder for /paths.
func (r *imageResolver) candidates(ref string) []string {
	dir := filepath.Dir(filepath.FromSlash(r.file))
	var ancestors []string
	for d := dir; ; d = filepath.Dir(d) {
		ancestors = append(ancestors, d)
		if d == "." || d == string(filepath.Separator) {
			break
		}
	}
	var out []string
	switch {
	case strings.HasPrefix(ref, "/"):
		for _, d := range ancestors {
			out = append(out, filepath.Join(d, "public", ref), filepath.Join(d, "static", ref))
		}
		out = append(out, ref)
	case strings.HasPrefix(ref, "~~/"), strings.HasPrefix(ref, "@@/"), strings.HasPrefix(ref, "~/"), strings.HasPrefix(ref, "@/"):
		rest := ref[strings.IndexByte(ref, '/')+1:]
		for _, d := range ancestors {
			out = append(out, filepath.Join(d, rest), filepath.Join(d, "app", rest), filepath.Join(d, "src", rest))
		}
	default:
		out = append(out, filepath.Join(dir, ref))
	}
	return out
}

func (r *imageResolver) markup(m string) string {
	m = replaceAttr(srcAttrRe, m, func(v string) string {
		if uri, ok := r.resolve(v); ok {
			return uri
		}
		return v
	})
	m = replaceAttr(srcsetRe, m, func(v string) string {
		parts := strings.Split(v, ",")
		for i, part := range parts {
			f := strings.Fields(part)
			if len(f) == 0 {
				continue
			}
			if uri, ok := r.resolve(f[0]); ok {
				f[0] = uri
				parts[i] = strings.Join(f, " ")
			}
		}
		return strings.Join(parts, ", ")
	})
	return replaceAttr(styleRe2, m, r.css)
}

func (r *imageResolver) css(css string) string {
	return urlRe.ReplaceAllStringFunc(css, func(s string) string {
		p := urlRe.FindStringSubmatch(s)
		if uri, ok := r.resolve(p[2]); ok {
			return "url(" + uri + ")"
		}
		return s
	})
}
