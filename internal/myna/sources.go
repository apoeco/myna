package myna

import (
	"embed"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Sources (SPEC.md section 6): where an agent finds work for the log. Each is a markdown recipe
// the agent reads and follows: how to list the user's work in a system, and how to turn each
// piece into a draft item. A few ship with myna; users add their own as files in the store, so
// any system an agent can reach can be a source without a change to myna.

//go:embed sources/*.md
var builtinSources embed.FS

type source struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Finds       string `json:"finds"`
	Needs       string `json:"needs"`
	Where       string `json:"where"` // built-in | store | client
	Path        string `json:"path,omitempty"`
	Enabled     bool   `json:"enabled"`
	body        string
}

var frontRe = regexp.MustCompile(`(?s)^---\n(.*?)\n---\n?`)
var sourceNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

func parseSource(name, text, where, path string) *source {
	s := &source{Name: name, Where: where, Path: path, body: text}
	if m := frontRe.FindStringSubmatch(text); m != nil {
		for _, line := range strings.Split(m[1], "\n") {
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			v = strings.TrimSpace(v)
			switch strings.TrimSpace(k) {
			case "description":
				s.Description = v
			case "finds":
				s.Finds = v
			case "needs":
				s.Needs = v
			}
		}
	}
	return s
}

// sourceDirs are where users keep sources, least specific first: the store, then the client.
func (e *Env) sourceDirs(c *Client) [][2]string {
	return [][2]string{{"store", filepath.Join(e.storeRoot(), "sources")}, {"client", filepath.Join(c.Dir, "sources")}}
}

// loadSources is every source this client can use, by name. A user's file replaces a built-in
// of the same name, and a client's file replaces the store's.
func (e *Env) loadSources(c *Client) map[string]*source {
	out := map[string]*source{}
	files, _ := builtinSources.ReadDir("sources")
	for _, f := range files {
		b, _ := builtinSources.ReadFile("sources/" + f.Name())
		name := strings.TrimSuffix(f.Name(), ".md")
		out[name] = parseSource(name, string(b), "built-in", "")
	}
	for _, d := range e.sourceDirs(c) {
		paths, _ := filepath.Glob(filepath.Join(d[1], "*.md"))
		for _, p := range paths {
			b, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			name := strings.TrimSuffix(filepath.Base(p), ".md")
			out[name] = parseSource(name, string(b), d[0], p)
		}
	}
	for _, name := range enabledSources(c.Conf) {
		if s := out[name]; s != nil {
			s.Enabled = true
		}
	}
	return out
}

// enabledSources is the client's `sources` setting. Left blank, it is GitHub plus the tracker.
func enabledSources(c *Conf) []string {
	if v := c.Get("sources"); v != "" {
		return list(v)
	}
	out := []string{"github"}
	if t := c.Get("tracker"); t != "none" && t != "github" {
		out = append(out, t)
	}
	return out
}

const sourceTemplate = `---
description: <one line: what work this finds, e.g. "time entries from the tracker">
finds: <the kinds it finds: shipped, built, reviewed, researched, wrote, planned, met, supported>
needs: <what the agent needs to reach it: an MCP connector, a CLI, a token in an env var>
---

# <Name>

## Find work

How to list the user's own work between <from> and <to>: the tool or command to use, the
query or filters, and how to read every page.

## Turn it into items

For each piece of work: the day it belongs to, the leading verb (it sets the kind), the project
(a tracker project if the work names a ticket, else ` + "`myna projects`" + `), the refs, and a
stable key from the system so it's never logged twice:

    myna add "<verb> <what>" <refs> -p "<project>" -d <day> --draft --source <name>:<id>

## Leave out

What isn't worth an item here.
`

func cmdSources(e *Env, args []string) int {
	o := parseFlags(args, map[string]string{"--store": "store!", "--json": "json!"})
	cx := e.context(o)
	all := e.loadSources(cx.client)
	action := ""
	if len(o.pos) > 0 {
		action = o.pos[0]
	}
	switch action {
	case "", "list":
		var names []string
		for n := range all {
			names = append(names, n)
		}
		sort.Slice(names, func(i, j int) bool {
			a, b := all[names[i]], all[names[j]]
			if a.Enabled != b.Enabled {
				return a.Enabled
			}
			return a.Name < b.Name
		})
		if o.bools["json"] {
			var list []*source
			for _, n := range names {
				list = append(list, all[n])
			}
			b, _ := json.MarshalIndent(list, "", "  ")
			e.out("%s", b)
			return 0
		}
		for _, want := range []bool{true, false} {
			if want {
				e.out("Sources for %s (sources = %s):", cx.conf.Get("name"), strings.Join(enabledSources(cx.conf), ", "))
			} else {
				e.out("\nAlso available (add one with myna config set sources ...):")
			}
			for _, n := range names {
				s := all[n]
				if s.Enabled != want {
					continue
				}
				e.out("  %-16s %-9s %s", s.Name, s.Where, s.Description)
			}
		}
		for _, n := range enabledSources(cx.conf) {
			if all[n] == nil {
				e.warn("sources names %q, but there's no such source; create it with myna sources new %s", n, n)
			}
		}
		e.out("\nRead one with myna sources show <name>. Add your own with myna sources new <name>.")
	case "show":
		if len(o.pos) != 2 {
			fail("usage: myna sources show <name>")
		}
		s := all[o.pos[1]]
		if s == nil {
			fail("no source %q (myna sources lists them)", o.pos[1])
		}
		where := "built into myna"
		if s.Path != "" {
			where = e.shown(s.Path)
		}
		e.out("<!-- source %s, from %s -->", s.Name, where)
		e.out("%s", strings.TrimRight(s.body, "\n"))
	case "new":
		if len(o.pos) != 2 || !sourceNameRe.MatchString(o.pos[1]) {
			fail("usage: myna sources new <name> [--store] (lowercase letters, digits and dashes)")
		}
		name := o.pos[1]
		dir := filepath.Join(cx.client.Dir, "sources")
		if o.bools["store"] {
			dir = filepath.Join(e.storeRoot(), "sources")
		}
		path := filepath.Join(dir, name+".md")
		if fileExists(path) {
			fail("%s already exists", path)
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fail("can't create %s: %v", dir, err)
		}
		text := strings.ReplaceAll(strings.ReplaceAll(sourceTemplate, "<Name>", strings.ToUpper(name[:1])+name[1:]), "<name>", name)
		if b, err := builtinSources.ReadFile("sources/" + name + ".md"); err == nil {
			text = string(b) // customising a built-in: start from it
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			fail("can't write %s: %v", path, err)
		}
		e.out("created %s", path)
		if en := enabledSources(cx.conf); !contains(en, name) {
			e.out("saved: %s", setConf(cx.client, "sources", "", strings.Join(append(en, name), ", ")))
		}
		e.out("next: fill it in, then run it as part of an invoice (the report skill) or on its own")
	default:
		fail("usage: myna sources [show <name> | new <name> [--store]]")
	}
	return 0
}
