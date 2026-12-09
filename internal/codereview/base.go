package codereview

import (
	"encoding/json"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jakobluthman95/dogumentor/internal/github"
)

// Rule sends branches whose name matches Pattern (a glob such as
// "*auth-client*") to Base (a branch name such as "auth/staging").
type Rule struct {
	Pattern string `json:"pattern"`
	Base    string `json:"base"`
	Seen    int    `json:"seen,omitempty"`
}

// BaseChoice is the base branch picked for a review, and why.
type BaseChoice struct {
	Ref    string `json:"ref"`
	Reason string `json:"reason"`
}

const rememberKey = "dogumentorBase"

// RememberBase stores the base for a branch in the repo's local git config.
func RememberBase(root, branch, base string) error {
	if branch == "" {
		return nil
	}
	_, err := git(root, "config", "--local", "branch."+branch+"."+rememberKey, base)
	return err
}

func rememberedBase(root, branch string) string {
	if branch == "" {
		return ""
	}
	b, _ := git(root, "config", "--local", "--get", "branch."+branch+"."+rememberKey)
	return b
}

// remoteRef turns a branch name into the ref to compare with, preferring
// the remote's copy.
func remoteRef(root, base string) string {
	if strings.HasPrefix(base, "origin/") {
		return base
	}
	if refExists(root, "origin/"+base) {
		return "origin/" + base
	}
	return base
}

// DetectBase picks the base branch in this order: the open PR's base, the
// base remembered for the branch, the first matching rule, and finally the
// closest of the default branch and the rules' bases.
func DetectBase(root, branch string, pr *PR, rules []Rule) BaseChoice {
	if pr != nil && pr.Base != "" {
		return BaseChoice{Ref: remoteRef(root, pr.Base), Reason: "from PR #" + strconv.Itoa(pr.Number)}
	}
	if b := rememberedBase(root, branch); b != "" {
		return BaseChoice{Ref: b, Reason: "remembered for this branch"}
	}
	for _, r := range rules {
		if ok, _ := path.Match(r.Pattern, branch); ok && refExists(root, remoteRef(root, r.Base)) {
			return BaseChoice{Ref: remoteRef(root, r.Base), Reason: "rule: " + describeRule(r.Pattern)}
		}
	}
	def := DefaultBranch(root)
	candidates := []string{def}
	for _, r := range rules {
		if ref := remoteRef(root, r.Base); ref != def && refExists(root, ref) {
			candidates = append(candidates, ref)
		}
	}
	best, bestAhead := def, aheadOf(root, def)
	for _, c := range candidates[1:] {
		if n := aheadOf(root, c); n >= 0 && (bestAhead < 0 || n < bestAhead) {
			best, bestAhead = c, n
		}
	}
	if best == def {
		return BaseChoice{Ref: def, Reason: "the default branch"}
	}
	return BaseChoice{Ref: best, Reason: "closest branch"}
}

// aheadOf counts the branch's commits that base doesn't have, or -1.
func aheadOf(root, base string) int {
	out, err := git(root, "rev-list", "--count", base+"..HEAD")
	if err != nil {
		return -1
	}
	n, err := strconv.Atoi(out)
	if err != nil {
		return -1
	}
	return n
}

// Candidates lists bases worth offering: the default branch, the bases
// rules point at, and the remote's long-lived branches.
func Candidates(root string, rules []Rule) []string {
	seen := map[string]bool{}
	var out []string
	add := func(ref string) {
		if ref != "" && !seen[ref] && refExists(root, ref) {
			seen[ref] = true
			out = append(out, ref)
		}
	}
	add(DefaultBranch(root))
	for _, r := range rules {
		add(remoteRef(root, r.Base))
	}
	if refs, err := git(root, "for-each-ref", "--format=%(refname:short)", "refs/remotes/origin"); err == nil {
		for _, ref := range strings.Split(refs, "\n") {
			name := strings.TrimPrefix(ref, "origin/")
			if name == "main" || name == "master" || name == "develop" || strings.Contains(name, "staging") || strings.HasPrefix(name, "release") {
				add(ref)
			}
		}
	}
	return out
}

var branchWord = regexp.MustCompile(`[a-z][a-z0-9]{3,}`)

// LearnRules suggests rules from the repo's recently merged PRs. In a
// monorepo, branch names usually carry the app's folder name, so app and
// package names that went to one non-default base become rules first. Other
// words only count when most branches to that base contain them.
func LearnRules(root, owner, name string) ([]Rule, error) {
	raw, err := github.API(http.MethodGet, "repos/"+owner+"/"+name+"/pulls?state=closed&per_page=100", nil)
	if err != nil {
		return nil, err
	}
	var pulls []struct {
		MergedAt *string `json:"merged_at"`
		Head     struct {
			Ref string `json:"ref"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
	}
	if err := json.Unmarshal(raw, &pulls); err != nil {
		return nil, err
	}
	var merged [][2]string
	for _, p := range pulls {
		if p.MergedAt != nil {
			merged = append(merged, [2]string{p.Head.Ref, p.Base.Ref})
		}
	}
	return learn(merged, strings.TrimPrefix(DefaultBranch(root), "origin/"), appNames(root)), nil
}

// appNames are the folder names under apps/ and packages/.
func appNames(root string) []string {
	var out []string
	for _, dir := range []string{"apps", "packages"} {
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && len(e.Name()) >= 3 {
				out = append(out, strings.ToLower(e.Name()))
			}
		}
	}
	return out
}

func learn(merged [][2]string, defaultBase string, apps []string) []Rule {
	perBase := map[string]int{}
	for _, m := range merged {
		perBase[m[1]]++
	}
	countFor := func(contains func(head string) bool) map[string]int {
		c := map[string]int{}
		for _, m := range merged {
			if contains(strings.ToLower(m[0])) {
				c[m[1]]++
			}
		}
		return c
	}
	var rules []Rule
	taken := map[string]bool{}
	for _, app := range apps {
		c := countFor(func(h string) bool { return strings.Contains(h, app) })
		for base, n := range c {
			total := 0
			for _, v := range c {
				total += v
			}
			if base != defaultBase && n >= 2 && n*5 >= total*4 {
				rules = append(rules, Rule{Pattern: "*" + app + "*", Base: base, Seen: n})
				taken[base] = true
			}
		}
	}
	words := map[string]bool{}
	for _, m := range merged {
		for _, w := range branchWord.FindAllString(strings.ToLower(m[0]), -1) {
			words[w] = true
		}
	}
	for w := range words {
		c := countFor(func(h string) bool { return strings.Contains(h, w) })
		if len(c) != 1 {
			continue
		}
		for base, n := range c {
			if base != defaultBase && !taken[base] && n >= 2 && n*2 >= perBase[base] {
				rules = append(rules, Rule{Pattern: "*" + w + "*", Base: base, Seen: n})
			}
		}
	}
	sort.Slice(rules, func(i, j int) bool {
		if rules[i].Seen != rules[j].Seen {
			return rules[i].Seen > rules[j].Seen
		}
		return rules[i].Pattern < rules[j].Pattern
	})
	return rules
}

// describeRule reads "*auth-client*" as "branch name contains auth-client".
func describeRule(pattern string) string {
	inner := strings.TrimSuffix(strings.TrimPrefix(pattern, "*"), "*")
	if len(pattern) > 2 && strings.HasPrefix(pattern, "*") && strings.HasSuffix(pattern, "*") && !strings.ContainsAny(inner, "*?[") {
		return "branch name contains " + inner
	}
	return "branch name matches " + pattern
}
