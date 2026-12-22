package preview

import (
	"encoding/base64"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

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

// imageResolver turns image references in preview markup into data URIs,
// for image files from the repo. Anything else, such as a URL on the internet, is left as is and won't load.
type imageResolver struct {
	root, file string
	total      int
}

func (r *imageResolver) resolve(ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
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
