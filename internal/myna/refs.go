package myna

import (
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// ---- hours ----

var durationRe = regexp.MustCompile(`^(?:(\d+(?:\.\d+)?)h)?(?:(\d+)m)?$`)

// parseHours reads 8h, 7.5h, 7h30m or 45m.
func parseHours(token string) (float64, bool) {
	m := durationRe.FindStringSubmatch(token)
	if m == nil || (m[1] == "" && m[2] == "") || (strings.Contains(m[1], ".") && m[2] != "") {
		return 0, false
	}
	h, _ := strconv.ParseFloat(orZero(m[1]), 64)
	mins, _ := strconv.ParseFloat(orZero(m[2]), 64)
	return h + mins/60, true
}

func orZero(s string) string {
	if s == "" {
		return "0"
	}
	return s
}

func formatHours(h float64) string {
	return strconv.FormatFloat(math.Round(h*100)/100, 'f', -1, 64) + "h"
}

// hoursArg reads hours from the command line, where a bare number means hours.
func hoursArg(s string) float64 {
	if n, err := strconv.ParseFloat(s, 64); err == nil && n >= 0 && n <= 24 && !strings.ContainsAny(s, "eE+-") {
		return n
	}
	h, ok := parseHours(s)
	if !ok || h > 24 {
		fail("bad hours %q (want 8h, 7.5h, 7h30m, 45m or 3)", s)
	}
	return h
}

// ---- refs (SPEC.md, Refs) ----

var (
	urlRe    = regexp.MustCompile(`^https?://\S+$`)
	prRe     = regexp.MustCompile(`^[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)?#\d+$`)
	ticketRe = regexp.MustCompile(`^[A-Z][A-Z0-9]*-\d+$`)
	bareRe   = regexp.MustCompile(`^#\d+$`)
	schemeRe = regexp.MustCompile(`^[a-z][a-z0-9-]*:[^\s:/]\S*$`)
)

// refKind is "url", "pr", "ticket", "bare", "scheme", or "" when the token isn't a ref.
func refKind(token string) string {
	switch {
	case urlRe.MatchString(token):
		return "url"
	case prRe.MatchString(token):
		return "pr"
	case ticketRe.MatchString(token):
		return "ticket"
	case bareRe.MatchString(token):
		return "bare"
	case schemeRe.MatchString(token):
		return "scheme"
	}
	return ""
}

// splitRefs splits "text  ref ref" into text and refs. The refs are everything after the last
// two-space gap, but only when every token there is a ref; otherwise it's all text.
func splitRefs(body string) (string, []string) {
	if gap := strings.LastIndex(body, "  "); gap != -1 {
		tail := strings.Fields(body[gap:])
		if len(tail) > 0 && all(tail, func(t string) bool { return refKind(t) != "" }) {
			return strings.TrimRight(body[:gap], " \t"), tail
		}
	}
	return strings.TrimSpace(body), nil
}

// Ref is a ref resolved against a client: what reports link to and what they call the link.
type Ref struct {
	Ref   string `json:"ref"`
	Kind  string `json:"kind"`
	URL   string `json:"url"`
	Label string `json:"label"`
}

var hostLabels = []struct {
	re    *regexp.Regexp
	label string
}{
	{regexp.MustCompile(`(^|\.)notion\.(so|site)$`), "Notion"},
	{regexp.MustCompile(`^docs\.google\.com$`), "Google Docs"},
	{regexp.MustCompile(`(^|\.)figma\.com$`), "Figma"},
	{regexp.MustCompile(`(^|\.)atlassian\.net$`), "Confluence"},
	{regexp.MustCompile(`(^|\.)slack\.com$`), "Slack"},
	{regexp.MustCompile(`(^|\.)loom\.com$`), "Loom"},
	{regexp.MustCompile(`^linear\.app$`), "Linear"},
	{regexp.MustCompile(`^github\.com$`), "GitHub"},
}

func hostOf(u string) string {
	p, err := url.Parse(u)
	if err != nil {
		return ""
	}
	return p.Host
}

func hostLabel(host string) string {
	for _, h := range hostLabels {
		if h.re.MatchString(host) {
			return h.label
		}
	}
	return strings.TrimPrefix(host, "www.")
}

func resolveRef(token string, c *Conf) Ref {
	kind := refKind(token)
	r := Ref{Ref: token, Kind: kind, Label: token}
	if kind == "" {
		r.Kind = "unknown"
	}
	switch kind {
	case "url":
		r.URL, r.Label = token, hostLabel(hostOf(token))
	case "scheme":
		scheme, id, _ := strings.Cut(token, ":")
		if t, ok := c.Links[scheme]; ok {
			r.URL = strings.Replace(t, "{}", id, 1)
		}
		r.Label = strings.ToUpper(scheme[:1]) + scheme[1:]
	case "ticket":
		if c.Get("tracker") == "linear" && c.Get("linear-workspace") != "" {
			r.URL = fmt.Sprintf("https://linear.app/%s/issue/%s", c.Get("linear-workspace"), token)
		} else if c.Get("tracker") == "jira" && c.Get("jira-site") != "" {
			r.URL = fmt.Sprintf("https://%s/browse/%s", c.Get("jira-site"), token)
		}
	case "pr":
		repo, n, _ := strings.Cut(token, "#")
		full := repo
		if v, ok := c.repo(repo); ok {
			full = v
		}
		slug := ""
		if strings.Contains(full, "/") {
			slug = full
		} else if org := c.Get("github-org"); org != "" {
			slug = org + "/" + full
		}
		if slug != "" {
			r.URL = fmt.Sprintf("https://github.com/%s/pull/%s", slug, n)
		}
	}
	return r
}

// prKey is a PR ref's identity across spellings (web#1, storefront#1, acme-co/storefront#1).
func prKey(ref string, c *Conf) string {
	if refKind(ref) != "pr" {
		return ""
	}
	if u := resolveRef(ref, c).URL; u != "" {
		return strings.ToLower(u)
	}
	return ref
}

func allowedHosts(c *Conf) []string {
	hosts := []string{"github.com", "linear.app"}
	if s := c.Get("jira-site"); s != "" {
		hosts = append(hosts, s)
	}
	for _, t := range c.Links {
		hosts = append(hosts, hostOf(strings.Replace(t, "{}", "x", 1)))
	}
	return append(hosts, list(c.Get("link-hosts"))...)
}

type problem struct {
	err bool
	msg string
}

// refProblems are the problems with one ref, for check.
func refProblems(token string, c *Conf) []problem {
	kind := refKind(token)
	bad := func(format string, args ...any) []problem { return []problem{{true, fmt.Sprintf(format, args...)}} }
	switch kind {
	case "bare":
		return bad("%s needs its repo, e.g. web%s", token, token)
	case "scheme":
		scheme, _, _ := strings.Cut(token, ":")
		if _, ok := c.Links[scheme]; !ok {
			return bad("%s: no link rule for %q; add link %s = https://.../{} to client.conf", token, scheme+":", scheme)
		}
	case "ticket":
		keys := list(c.Get("ticket-keys"))
		key, _, _ := strings.Cut(token, "-")
		if len(keys) > 0 && !contains(keys, key) {
			return bad("%s: %s isn't one of the ticket keys (%s)", token, key, strings.Join(keys, ", "))
		}
	case "url":
		if host := hostOf(token); !contains(allowedHosts(c), host) {
			return bad("%s: %s isn't one of the client's systems; add it to link-hosts if the client should see it", token, host)
		}
	}
	// A ref that can't become a link is still a valid ref, so this one only warns.
	if resolveRef(token, c).URL == "" {
		what := "the tracker and its workspace"
		if kind == "pr" {
			what = "github-org or a repo alias"
		}
		return []problem{{false, fmt.Sprintf("%s can't be linked yet; set %s in client.conf", token, what)}}
	}
	return nil
}

// ---- small helpers ----

func all[T any](xs []T, f func(T) bool) bool {
	for _, x := range xs {
		if !f(x) {
			return false
		}
	}
	return true
}

func some[T any](xs []T, f func(T) bool) bool {
	for _, x := range xs {
		if f(x) {
			return true
		}
	}
	return false
}

func contains[T comparable](xs []T, x T) bool { return some(xs, func(y T) bool { return y == x }) }

func uniq(xs []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func list(s string) []string {
	out := []string{}
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func plural(n int, w string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, w)
	}
	return fmt.Sprintf("%d %ss", n, w)
}
