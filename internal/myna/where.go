package myna

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Which client a folder belongs to (SPEC.md section 4), and which repo it's in.

func runCommand(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stderr = nil
	out, err := cmd.Output()
	return string(out), err
}

func (e *Env) git(dir string, args ...string) string {
	out, err := e.Exec(dir, "git", append([]string{"-C", dir}, args...)...)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

type remote struct{ Owner, Name string }

type gitInfo struct {
	Top    string
	Remote *remote
	Email  string
}

var remoteRe = regexp.MustCompile(`github\.com[:/]+([^/]+)/([^/]+?)(?:\.git)?/?$`)

func parseRemote(u string) *remote {
	m := remoteRe.FindStringSubmatch(strings.TrimSpace(u))
	if m == nil {
		return nil
	}
	return &remote{m[1], m[2]}
}

func (e *Env) gitInfo(dir string) *gitInfo {
	top := e.git(dir, "rev-parse", "--show-toplevel")
	if top == "" {
		return nil
	}
	return &gitInfo{Top: top, Remote: parseRemote(e.git(dir, "remote", "get-url", "origin")), Email: e.git(dir, "config", "user.email")}
}

// tokenFor is how a repo is written in refs: its alias, its name when it's in github-org, else owner/name.
func tokenFor(owner, name string, c *Conf) string {
	inOrg := c.Get("github-org") != "" && strings.EqualFold(c.Get("github-org"), owner)
	for _, r := range c.Repos {
		if strings.EqualFold(r.Value, owner+"/"+name) || (inOrg && r.Value == name) {
			return r.Name
		}
	}
	if inOrg {
		return name
	}
	return owner + "/" + name
}

func repoToken(info *gitInfo, c *Conf) string {
	if info == nil || info.Remote == nil {
		return ""
	}
	return tokenFor(info.Remote.Owner, info.Remote.Name, c)
}

func realPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	abs, _ := filepath.Abs(p)
	return abs
}

type rule struct {
	client     *Client
	typ, value string
	raw, dir   string
}

// resolveClient picks the client for a folder. Rules are tried in tiers: path (longest wins),
// then GitHub org, then email domain. Two clients in one tier is ambiguous, and nothing
// matching is an error, so the caller asks rather than guesses.
func (e *Env) resolveClient(flag string) (*Client, string) {
	root := e.storeRoot()
	if flag != "" {
		return loadClient(root, flag), "--client"
	}
	if m := e.Getenv("MYNA_CLIENT"); m != "" {
		return loadClient(root, m), "MYNA_CLIENT"
	}
	slugs := clientSlugs(root)
	if len(slugs) == 0 {
		fail("no clients in %s yet. Create one with: myna init <slug>", root)
	}
	here := realPath(e.Cwd)
	var rules []rule
	for _, s := range slugs {
		c := loadClient(root, s)
		for _, r := range list(c.Conf.Get("match")) {
			typ, value, _ := strings.Cut(r, ":")
			rules = append(rules, rule{client: c, typ: typ, value: value, raw: r})
		}
	}
	pick := func(hits []rule, what string) (*Client, string) {
		var names []string
		for _, h := range hits {
			names = append(names, h.client.Slug)
		}
		if names = uniq(names); len(names) > 1 {
			fail("%s matches more than one client (%s). Pass --client, or narrow their match rules", what, strings.Join(names, ", "))
		}
		if len(hits) == 0 {
			return nil, ""
		}
		return hits[0].client, "match " + hits[0].raw
	}

	var paths []rule
	longest := 0
	for _, r := range rules {
		if r.typ != "path" {
			continue
		}
		r.dir = realPath(e.expandHome(r.value))
		if here == r.dir || strings.HasPrefix(here, r.dir+string(os.PathSeparator)) {
			paths = append(paths, r)
			longest = max(longest, len(r.dir))
		}
	}
	if len(paths) > 0 {
		var best []rule
		for _, r := range paths {
			if len(r.dir) == longest {
				best = append(best, r)
			}
		}
		return pick(best, "this folder")
	}
	info := e.gitInfo(e.Cwd)
	if info != nil && info.Remote != nil {
		var hits []rule
		for _, r := range rules {
			if r.typ == "github" && strings.EqualFold(r.value, info.Remote.Owner) {
				hits = append(hits, r)
			}
		}
		if c, how := pick(hits, "this repo's GitHub org"); c != nil {
			return c, how
		}
	}
	if info != nil && info.Email != "" {
		var hits []rule
		for _, r := range rules {
			if r.typ == "email" && strings.HasSuffix(strings.ToLower(info.Email), strings.ToLower(r.value)) {
				hits = append(hits, r)
			}
		}
		if c, how := pick(hits, "this repo's git email"); c != nil {
			return c, how
		}
	}
	fail("no client matches %s. Pass --client <slug> (%s), or save this folder to one: myna where --save <slug>", here, strings.Join(slugs, ", "))
	return nil, ""
}
